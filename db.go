package main

import (
	"database/sql"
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
`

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
	if _, err := d.Exec(schema); err != nil {
		d.Close()
		return nil, err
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
	res, err := d.db.Exec(`INSERT INTO files(path,name,kind,size,mtime,md5,day,taken,width,height,duration,vcodec,pixfmt,acodec,orientation,added)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		f.Path, f.Name, f.Kind, f.Size, f.Mtime, f.MD5, f.Day, f.Taken, f.Width, f.Height, f.Duration,
		f.VCodec, f.PixFmt, f.ACodec, f.Orientation, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateScanned refreshes a row from disk (also used to re-link a moved file).
func (d *DB) UpdateScanned(id int64, f *FileRow) error {
	_, err := d.db.Exec(`UPDATE files SET path=?,name=?,kind=?,size=?,mtime=?,md5=?,day=?,taken=?,width=?,height=?,duration=?,
		vcodec=?,pixfmt=?,acodec=?,orientation=?,missing=0 WHERE id=?`,
		f.Path, f.Name, f.Kind, f.Size, f.Mtime, f.MD5, f.Day, f.Taken, f.Width, f.Height, f.Duration,
		f.VCodec, f.PixFmt, f.ACodec, f.Orientation, id)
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
	ID     int64   `json:"id"`
	Path   string  `json:"p"`
	Name   string  `json:"n"`
	Kind   string  `json:"k"`
	Size   int64   `json:"s"`
	Mtime  int64   `json:"m"`
	Day    string  `json:"d"`
	Taken  string  `json:"tk"`
	W      int     `json:"w"`
	H      int     `json:"h"`
	Dur    float64 `json:"du"`
	VCodec string  `json:"vc"`
	PixFmt string  `json:"pf"`
	ACodec string  `json:"ac"`
	Rating int     `json:"r"`
	Note   string  `json:"no"`
	Added  int64   `json:"a"`
	Tags   []int64 `json:"t"`
}

func (d *DB) ListFiles() ([]*FileJSON, error) {
	rows, err := d.db.Query(`SELECT id,path,name,kind,size,mtime,day,taken,width,height,duration,vcodec,pixfmt,acodec,rating,note,added
		FROM files WHERE missing=0 AND kind != 'proxy'`)
	if err != nil {
		return nil, err
	}
	out := []*FileJSON{}
	byID := map[int64]*FileJSON{}
	for rows.Next() {
		f := &FileJSON{Tags: []int64{}}
		if err := rows.Scan(&f.ID, &f.Path, &f.Name, &f.Kind, &f.Size, &f.Mtime, &f.Day, &f.Taken, &f.W, &f.H, &f.Dur,
			&f.VCodec, &f.PixFmt, &f.ACodec, &f.Rating, &f.Note, &f.Added); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, f)
		byID[f.ID] = f
	}
	rows.Close()
	trows, err := d.db.Query(`SELECT file_id, tag_id FROM file_tags`)
	if err != nil {
		return nil, err
	}
	defer trows.Close()
	for trows.Next() {
		var fid, tid int64
		if err := trows.Scan(&fid, &tid); err != nil {
			return nil, err
		}
		if f := byID[fid]; f != nil {
			f.Tags = append(f.Tags, tid)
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
		if k != kind {
			return 0, fmt.Errorf("%q is already used as a %s", name, k)
		}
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
			if _, err := tx.Exec(`INSERT OR IGNORE INTO file_tags(file_id, tag_id) VALUES(?, ?)`, id, tid); err != nil {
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

// SetTrip puts files in one trip (a file has at most one). Empty name clears it.
func (d *DB) SetTrip(ids []int64, name string) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var tid int64
	if strings.TrimSpace(name) != "" {
		if tid, err = ensureTag(tx, name, "trip"); err != nil {
			return err
		}
	}
	for _, id := range ids {
		if _, err := tx.Exec(`DELETE FROM file_tags WHERE file_id=? AND tag_id IN (SELECT id FROM tags WHERE kind='trip')`, id); err != nil {
			return err
		}
		if tid != 0 {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO file_tags(file_id, tag_id) VALUES(?, ?)`, id, tid); err != nil {
				return err
			}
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
