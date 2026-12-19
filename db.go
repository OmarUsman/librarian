package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS files (
  id          INTEGER PRIMARY KEY,
  path        TEXT NOT NULL UNIQUE,      -- relative to library/, forward slashes
  name        TEXT NOT NULL,
  kind        TEXT NOT NULL,             -- photo | video | proxy
  size        INTEGER NOT NULL,
  mtime       INTEGER NOT NULL,
  md5         TEXT NOT NULL DEFAULT '',
  day         TEXT NOT NULL DEFAULT '',  -- YYYY-MM-DD, camera-local
  taken       TEXT NOT NULL DEFAULT '',  -- full timestamp when known
  width       INTEGER NOT NULL DEFAULT 0,
  height      INTEGER NOT NULL DEFAULT 0,
  duration    REAL NOT NULL DEFAULT 0,
  vcodec      TEXT NOT NULL DEFAULT '',
  pixfmt      TEXT NOT NULL DEFAULT '',
  acodec      TEXT NOT NULL DEFAULT '',
  orientation INTEGER NOT NULL DEFAULT 0,
  rating      INTEGER NOT NULL DEFAULT 0,
  note        TEXT NOT NULL DEFAULT '',
  missing     INTEGER NOT NULL DEFAULT 0,
  added       INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS files_size ON files(size);
CREATE INDEX IF NOT EXISTS files_name ON files(name);
CREATE TABLE IF NOT EXISTS tags (
  id   INTEGER PRIMARY KEY,
  name TEXT NOT NULL UNIQUE COLLATE NOCASE,
  kind TEXT NOT NULL DEFAULT 'tag'       -- tag | trip
);
CREATE TABLE IF NOT EXISTS file_tags (
  file_id INTEGER NOT NULL REFERENCES files(id) ON DELETE CASCADE,
  tag_id  INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
  PRIMARY KEY (file_id, tag_id)
);
CREATE INDEX IF NOT EXISTS file_tags_tag ON file_tags(tag_id);
CREATE TABLE IF NOT EXISTS smart_folders (
  id    INTEGER PRIMARY KEY,
  name  TEXT NOT NULL,
  rules TEXT NOT NULL DEFAULT '{}'      -- JSON, interpreted by the UI
);
`

// migrations bring older databases up to date. Each is safe to run again.
var migrations = []string{
	`ALTER TABLE files ADD COLUMN trashed INTEGER NOT NULL DEFAULT 0`,  // unix time it was moved to Trash
	`UPDATE tags SET kind='tag' WHERE kind != 'tag'`,                   // trips are plain tags now
	`ALTER TABLE files ADD COLUMN opened INTEGER NOT NULL DEFAULT 0`,   // unix time last opened in the viewer
	`ALTER TABLE files ADD COLUMN changed INTEGER NOT NULL DEFAULT 0`,  // unix time its tags, caption or trash state last changed by hand
	`ALTER TABLE files ADD COLUMN meta TEXT NOT NULL DEFAULT ''`,       // JSON camera/location details; '' means not read yet
	`UPDATE files SET meta='' WHERE meta LIKE '{"make":"Sony","fps"%'`, // re-read Sony clips read before the model was found
	`ALTER TABLE files ADD COLUMN tagged INTEGER NOT NULL DEFAULT 0`,   // unix time Claude tagged it; negative: Claude declined
	`ALTER TABLE file_tags ADD COLUMN auto INTEGER NOT NULL DEFAULT 0`, // 1: added by auto-tagging, not by hand
	`ALTER TABLE files ADD COLUMN phash INTEGER`,                       // perceptual hash of the thumbnail (phash.go)
}

type DB struct{ db *sql.DB }

type FileRow struct {
	ID                     int64
	Path, Name, Kind       string
	Size, Mtime            int64
	MD5, Day, Taken        string
	Width, Height          int
	Duration               float64
	VCodec, PixFmt, ACodec string
	Orientation, Rating    int
	Note                   string
	Missing                bool
	Meta                   string // JSON details (see Meta); only set by describe
}

const fileCols = `id,path,name,kind,size,mtime,md5,day,taken,width,height,duration,vcodec,pixfmt,acodec,orientation,rating,note,missing`

type rowScanner interface{ Scan(...any) error }

func scanFileRow(sc rowScanner) (*FileRow, error) {
	f := &FileRow{}
	var missing int
	err := sc.Scan(&f.ID, &f.Path, &f.Name, &f.Kind, &f.Size, &f.Mtime, &f.MD5, &f.Day, &f.Taken,
		&f.Width, &f.Height, &f.Duration, &f.VCodec, &f.PixFmt, &f.ACodec, &f.Orientation, &f.Rating, &f.Note, &missing)
	f.Missing = missing != 0
	return f, err
}

func OpenDB(path string) (*DB, error) {
	d, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)&_pragma=journal_mode(DELETE)&_pragma=synchronous(FULL)")
	if err != nil {
		return nil, err
	}
	// One connection: SQLite has a single writer, and this keeps
	// statements strictly ordered. Never run a query while iterating rows.
	d.SetMaxOpenConns(1)
	if _, err := d.Exec(schema + tracksSchema + autotagSchema + settingsSchema + cullSchema); err != nil {
		d.Close()
		return nil, err
	}
	for _, m := range migrations {
		if _, err := d.Exec(m); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			d.Close()
			return nil, fmt.Errorf("updating database: %w", err)
		}
	}
	return &DB{db: d}, nil
}

func (d *DB) Close() error { return d.db.Close() }

type querier interface {
	Exec(string, ...any) (sql.Result, error)
	QueryRow(string, ...any) *sql.Row
}

// --- scanning ---------------------------------------------------------------

type scanEntry struct {
	ID          int64
	Size, Mtime int64
	Missing     bool
}

func (d *DB) ScanIndex() (map[string]scanEntry, error) {
	rows, err := d.db.Query(`SELECT id, path, size, mtime, missing FROM files`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]scanEntry{}
	for rows.Next() {
		var e scanEntry
		var p string
		var missing int
		if err := rows.Scan(&e.ID, &p, &e.Size, &e.Mtime, &missing); err != nil {
			return nil, err
		}
		e.Missing = missing != 0
		out[p] = e
	}
	return out, rows.Err()
}

func (d *DB) InsertFile(f *FileRow) (int64, error) {
	res, err := d.db.Exec(`INSERT INTO files(path,name,kind,size,mtime,md5,day,taken,width,height,duration,vcodec,pixfmt,acodec,orientation,added,meta)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		f.Path, f.Name, f.Kind, f.Size, f.Mtime, f.MD5, f.Day, f.Taken, f.Width, f.Height, f.Duration,
		f.VCodec, f.PixFmt, f.ACodec, f.Orientation, time.Now().Unix(), f.Meta)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateScanned refreshes a row from disk (also used to re-link a moved file).
func (d *DB) UpdateScanned(id int64, f *FileRow) error {
	_, err := d.db.Exec(`UPDATE files SET path=?,name=?,kind=?,size=?,mtime=?,md5=?,day=?,taken=?,width=?,height=?,duration=?,
		vcodec=?,pixfmt=?,acodec=?,orientation=?,missing=0,meta=CASE WHEN ?='' THEN meta ELSE ? END WHERE id=?`,
		f.Path, f.Name, f.Kind, f.Size, f.Mtime, f.MD5, f.Day, f.Taken, f.Width, f.Height, f.Duration,
		f.VCodec, f.PixFmt, f.ACodec, f.Orientation, f.Meta, f.Meta, id)
	return err
}

// RelinkMoved points a missing row at its new path, keeping its tags, day and md5.
func (d *DB) RelinkMoved(id int64, path, name string, mtime int64) error {
	_, err := d.db.Exec(`UPDATE files SET path=?, name=?, mtime=?, missing=0 WHERE id=?`, path, name, mtime, id)
	return err
}

func (d *DB) SetPresent(id int64) error {
	_, err := d.db.Exec(`UPDATE files SET missing=0 WHERE id=?`, id)
	return err
}

// FindMissing returns a missing row with the same name and size, if any.
func (d *DB) FindMissing(name string, size int64) (int64, bool) {
	var id int64
	err := d.db.QueryRow(`SELECT id FROM files WHERE missing=1 AND name=? AND size=? LIMIT 1`, name, size).Scan(&id)
	return id, err == nil
}

func (d *DB) MarkMissing(seen map[string]bool) (int, error) {
	rows, err := d.db.Query(`SELECT id, path FROM files WHERE missing=0`)
	if err != nil {
		return 0, err
	}
	var gone []int64
	for rows.Next() {
		var id int64
		var p string
		if err := rows.Scan(&id, &p); err != nil {
			rows.Close()
			return 0, err
		}
		if !seen[p] {
			gone = append(gone, id)
		}
	}
	rows.Close()
	for _, id := range gone {
		if _, err := d.db.Exec(`UPDATE files SET missing=1 WHERE id=?`, id); err != nil {
			return 0, err
		}
	}
	return len(gone), nil
}

// --- lookups ----------------------------------------------------------------

func (d *DB) GetFile(id int64) (*FileRow, error) {
	return scanFileRow(d.db.QueryRow(`SELECT `+fileCols+` FROM files WHERE id=?`, id))
}

func (d *DB) FileIDByPath(path string) (int64, bool) {
	var id int64
	err := d.db.QueryRow(`SELECT id FROM files WHERE path=?`, path).Scan(&id)
	return id, err == nil
}

func (d *DB) PathTaken(path string) bool {
	_, ok := d.FileIDByPath(path)
	return ok
}

func (d *DB) FilesBySize(size int64) ([]*FileRow, error) {
	rows, err := d.db.Query(`SELECT `+fileCols+` FROM files WHERE size=? AND missing=0`, size)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*FileRow
	for rows.Next() {
		f, err := scanFileRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (d *DB) SetMD5(id int64, sum string) error {
	_, err := d.db.Exec(`UPDATE files SET md5=? WHERE id=?`, sum, id)
	return err
}

func (d *DB) SetDays(days map[int64]string) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for id, day := range days {
		if _, err := tx.Exec(`UPDATE files SET day=? WHERE id=?`, day, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *DB) MediaIDs() ([]int64, error) {
	rows, err := d.db.Query(`SELECT id FROM files WHERE missing=0 AND kind IN ('photo','video') ORDER BY day DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// --- API views ----------------------------------------------------------------

type FileJSON struct {
	ID     int64           `json:"id"`
	Path   string          `json:"p"`
	Name   string          `json:"n"`
	Kind   string          `json:"k"`
	Size   int64           `json:"s"`
	Mtime  int64           `json:"m"`
	Day    string          `json:"d"`
	Taken  string          `json:"tk"`
	W      int             `json:"w"`
	H      int             `json:"h"`
	Dur    float64         `json:"du"`
	VCodec string          `json:"vc"`
	PixFmt string          `json:"pf"`
	ACodec string          `json:"ac"`
	Rating int             `json:"r"`
	Note   string          `json:"no"`
	Added  int64           `json:"a"`
	Trash  int64           `json:"x"` // when it was moved to Trash, 0 if not
	Opened int64           `json:"o"` // when it was last opened, 0 if never
	Change int64           `json:"c"` // when it was last changed by hand (not by an import), 0 if never
	Meta   json.RawMessage `json:"md,omitempty"`
	Tags   []int64         `json:"t"`
	Auto   []int64         `json:"at,omitempty"` // which of Tags auto-tagging added
}

func (d *DB) ListFiles() ([]*FileJSON, error) {
	rows, err := d.db.Query(`SELECT id,path,name,kind,size,mtime,day,taken,width,height,duration,vcodec,pixfmt,acodec,rating,note,added,trashed,opened,changed,meta
		FROM files WHERE missing=0 AND kind != 'proxy'`)
	if err != nil {
		return nil, err
	}
	out := []*FileJSON{}
	byID := map[int64]*FileJSON{}
	for rows.Next() {
		f := &FileJSON{Tags: []int64{}}
		var meta string
		if err := rows.Scan(&f.ID, &f.Path, &f.Name, &f.Kind, &f.Size, &f.Mtime, &f.Day, &f.Taken, &f.W, &f.H, &f.Dur,
			&f.VCodec, &f.PixFmt, &f.ACodec, &f.Rating, &f.Note, &f.Added, &f.Trash, &f.Opened, &f.Change, &meta); err != nil {
			rows.Close()
			return nil, err
		}
		if len(meta) > 2 {
			f.Meta = json.RawMessage(meta)
		}
		out = append(out, f)
		byID[f.ID] = f
	}
	rows.Close()
	trows, err := d.db.Query(`SELECT file_id, tag_id, auto FROM file_tags`)
	if err != nil {
		return nil, err
	}
	defer trows.Close()
	for trows.Next() {
		var fid, tid, auto int64
		if err := trows.Scan(&fid, &tid, &auto); err != nil {
			return nil, err
		}
		if f := byID[fid]; f != nil {
			f.Tags = append(f.Tags, tid)
			if auto == 1 {
				f.Auto = append(f.Auto, tid)
			}
		}
	}
	return out, trows.Err()
}

type TagJSON struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

func (d *DB) ListTags() ([]TagJSON, error) {
	rows, err := d.db.Query(`SELECT t.id, t.name, t.kind, COUNT(f.id)
		FROM tags t
		LEFT JOIN file_tags ft ON ft.tag_id = t.id
		LEFT JOIN files f ON f.id = ft.file_id AND f.missing = 0 AND f.kind != 'proxy'
		GROUP BY t.id ORDER BY t.kind, t.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TagJSON{}
	for rows.Next() {
		var t TagJSON
		if err := rows.Scan(&t.ID, &t.Name, &t.Kind, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// --- tag edits ----------------------------------------------------------------

func ensureTag(q querier, name, kind string) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, errors.New("empty name")
	}
	var id int64
	var k string
	err := q.QueryRow(`SELECT id, kind FROM tags WHERE name = ?`, name).Scan(&id, &k)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := q.Exec(`INSERT INTO tags(name, kind) VALUES(?, ?)`, name, kind)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (d *DB) ApplyTags(ids []int64, add []string, remove []int64) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, name := range add {
		tid, err := ensureTag(tx, name, "tag")
		if err != nil {
			return err
		}
		for _, id := range ids {
			// adding a tag by hand also keeps an auto tag as the user's own
			if _, err := tx.Exec(`INSERT INTO file_tags(file_id, tag_id) VALUES(?, ?) ON CONFLICT(file_id, tag_id) DO UPDATE SET auto = 0`, id, tid); err != nil {
				return err
			}
		}
	}
	for _, tid := range remove {
		for _, id := range ids {
			if _, err := tx.Exec(`DELETE FROM file_tags WHERE file_id=? AND tag_id=?`, id, tid); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// SetTrashed moves files to Trash (on=true) or puts them back.
func (d *DB) SetTrashed(ids []int64, on bool) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var at int64
	if on {
		at = time.Now().Unix()
	}
	for _, id := range ids {
		if _, err := tx.Exec(`UPDATE files SET trashed=? WHERE id=?`, at, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// TrashedFiles lists files in Trash (and their DJI proxies' rows are left to the next scan).
func (d *DB) TrashedFiles() ([]*FileRow, error) {
	rows, err := d.db.Query(`SELECT ` + fileCols + ` FROM files WHERE trashed != 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*FileRow
	for rows.Next() {
		f, err := scanFileRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (d *DB) DeleteFileRow(id int64) error {
	_, err := d.db.Exec(`DELETE FROM files WHERE id=?`, id)
	return err
}

// --- smart folders ------------------------------------------------------------

type SmartFolder struct {
	ID    int64           `json:"id"`
	Name  string          `json:"name"`
	Rules json.RawMessage `json:"rules"`
}

func (d *DB) ListSmartFolders() ([]SmartFolder, error) {
	rows, err := d.db.Query(`SELECT id, name, rules FROM smart_folders ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SmartFolder{}
	for rows.Next() {
		var f SmartFolder
		var rules string
		if err := rows.Scan(&f.ID, &f.Name, &rules); err != nil {
			return nil, err
		}
		f.Rules = json.RawMessage(rules)
		out = append(out, f)
	}
	return out, rows.Err()
}

func (d *DB) SaveSmartFolder(f *SmartFolder) error {
	f.Name = strings.TrimSpace(f.Name)
	if f.Name == "" {
		return errors.New("give the smart folder a name")
	}
	if !json.Valid(f.Rules) {
		return errors.New("bad rules")
	}
	if f.ID == 0 {
		res, err := d.db.Exec(`INSERT INTO smart_folders(name, rules) VALUES(?, ?)`, f.Name, string(f.Rules))
		if err != nil {
			return err
		}
		f.ID, err = res.LastInsertId()
		return err
	}
	_, err := d.db.Exec(`UPDATE smart_folders SET name=?, rules=? WHERE id=?`, f.Name, string(f.Rules), f.ID)
	return err
}

func (d *DB) DeleteSmartFolder(id int64) error {
	_, err := d.db.Exec(`DELETE FROM smart_folders WHERE id=?`, id)
	return err
}

// Touch records that files were opened ("opened") or changed by hand ("changed"), for Recents.
func (d *DB) Touch(ids []int64, column string) error {
	if column != "opened" && column != "changed" {
		return fmt.Errorf("unknown column %q", column)
	}
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	for _, id := range ids {
		if _, err := tx.Exec(`UPDATE files SET `+column+`=? WHERE id=?`, now, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *DB) UpdateFiles(ids []int64, rating *int, note *string) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		if rating != nil {
			if _, err := tx.Exec(`UPDATE files SET rating=? WHERE id=?`, *rating, id); err != nil {
				return err
			}
		}
		if note != nil {
			if _, err := tx.Exec(`UPDATE files SET note=? WHERE id=?`, *note, id); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (d *DB) RenameTag(id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("empty name")
	}
	_, err := d.db.Exec(`UPDATE tags SET name=? WHERE id=?`, name, id)
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return fmt.Errorf("%q already exists", name)
	}
	return err
}

func (d *DB) DeleteTag(id int64) error {
	_, err := d.db.Exec(`DELETE FROM tags WHERE id=?`, id)
	return err
}

// FilesWithoutMeta lists photos and videos whose details haven't been read yet.
func (d *DB) FilesWithoutMeta() ([]*FileRow, error) {
	rows, err := d.db.Query(`SELECT ` + fileCols + ` FROM files WHERE meta='' AND missing=0 AND kind IN ('photo','video')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*FileRow
	for rows.Next() {
		f, err := scanFileRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (d *DB) SetMeta(id int64, meta string) error {
	_, err := d.db.Exec(`UPDATE files SET meta=? WHERE id=?`, meta, id)
	return err
}

// --- settings and small helpers ---------------------------------------------

const settingsSchema = `
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);`

func (d *DB) Setting(key string) string {
	var v string
	_ = d.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	return v
}

func (d *DB) SetSetting(key, value string) error {
	_, err := d.db.Exec(`INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (d *DB) ids(q string, args ...any) ([]int64, error) {
	rows, err := d.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (d *DB) strings(q string, args ...any) ([]string, error) {
	rows, err := d.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// topTags lists the most used tag names, for keeping auto tags consistent.
func (d *DB) topTags(n int) []string {
	out, _ := d.strings(`SELECT t.name FROM tags t JOIN file_tags ft ON ft.tag_id = t.id GROUP BY t.id ORDER BY COUNT(*) DESC, t.name LIMIT ?`, n)
	return out
}

// addAutoTags adds tags Claude suggested; a tag the file already has stays as it is.
func (d *DB) addAutoTags(id int64, names []string) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// a new answer replaces Claude's earlier tags; tags you kept (auto = 0) stay
	var old []int64
	rows, err := tx.Query(`SELECT tag_id FROM file_tags WHERE file_id = ? AND auto = 1`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var t int64
		if rows.Scan(&t) == nil {
			old = append(old, t)
		}
	}
	rows.Close()
	if _, err := tx.Exec(`DELETE FROM file_tags WHERE file_id = ? AND auto = 1`, id); err != nil {
		return err
	}
	for _, name := range names {
		tid, err := ensureTag(tx, name, "tag")
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO file_tags(file_id, tag_id, auto) VALUES(?, ?, 1)`, id, tid); err != nil {
			return err
		}
	}
	// a tag Claude dropped that no item has any more goes away
	for _, t := range old {
		if _, err := tx.Exec(`DELETE FROM tags WHERE id = ? AND kind = 'tag' AND NOT EXISTS (SELECT 1 FROM file_tags WHERE tag_id = ?)`, t, t); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *DB) markTagged(id, when int64) error {
	_, err := d.db.Exec(`UPDATE files SET tagged = ? WHERE id = ?`, when, id)
	return err
}
