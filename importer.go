package main

import (
	"crypto/md5"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type ImportOptions struct {
	Source string   `json:"source"`
	TZ     string   `json:"tz"`
	Trip   string   `json:"trip"`
	Tags   []string `json:"tags"`
	DryRun bool     `json:"dry_run"`
}

type ImportResult struct {
	DryRun     bool           `json:"dry_run"`
	Scanned    int            `json:"scanned"`
	New        int            `json:"new"`
	NewBytes   int64          `json:"new_bytes"`
	Duplicates int            `json:"duplicates"`
	Undated    int            `json:"undated"`
	Failed     int            `json:"failed"`
	Months     map[string]int `json:"months"`
	Methods    map[string]int `json:"methods"`
	Errors     []string       `json:"errors"`
}

func md5File(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// copyVerified copies src to dst (which must not exist) through a hidden
// temp file, keeps the modification time, and checks the copy by md5.
func copyVerified(src, dst string, mtime time.Time) (string, error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	tmp := filepath.Join(filepath.Dir(dst), "."+filepath.Base(dst)+".part")
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	h := md5.New()
	_, err = io.Copy(io.MultiWriter(out, h), in)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	_ = os.Chtimes(tmp, mtime, mtime)
	if check, err := md5File(tmp); err != nil || check != sum {
		os.Remove(tmp)
		return "", fmt.Errorf("copy of %s did not verify", filepath.Base(src))
	}
	if fileExists(dst) {
		os.Remove(tmp)
		return "", fmt.Errorf("%s already exists", dst)
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return sum, nil
}

type batchItem struct {
	path string
	sum  string
}

// Import copies new media from opts.Source into library/YYYY/YYYY-MM/.
// Source files are only read. Content already in the library is skipped.
func (a *App) Import(o ImportOptions) (res *ImportResult, err error) {
	res = &ImportResult{DryRun: o.DryRun, Months: map[string]int{}, Methods: map[string]int{}, Errors: []string{}}
	label := "Importing"
	if o.DryRun {
		label = "Checking import"
	}
	if !a.Jobs.Start("import", label) {
		return nil, errBusy
	}
	defer func() { a.Jobs.Finish("import", res, err) }()

	// With no zone given, each file's zone is worked out (see zone.go).
	var fixed *time.Location
	if o.TZ != "" {
		if fixed, err = time.LoadLocation(o.TZ); err != nil {
			return res, fmt.Errorf("unknown timezone %q", o.TZ)
		}
	}
	if strings.TrimSpace(o.Source) == "" {
		return res, errors.New("choose a folder to import from")
	}
	src, err := filepath.Abs(strings.TrimSpace(o.Source))
	if err != nil {
		return res, err
	}
	if st, err := os.Stat(src); err != nil || !st.IsDir() {
		return res, fmt.Errorf("folder not found: %s", src)
	}
	if rel, err := filepath.Rel(a.Library, src); err == nil && !strings.HasPrefix(rel, "..") {
		return res, errors.New("that folder is inside the library already")
	}

	var files []string
	_ = filepath.WalkDir(src, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return nil
		}
		if p != src && skipEntry(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() && kindOf(d.Name()) != "" {
			files = append(files, p)
		}
		return nil
	})
	res.Scanned = len(files)
	a.Jobs.SetTotal("import", len(files))

	batch := map[int64][]*batchItem{} // files accepted this run, by size
	reserved := map[string]bool{}     // destination paths claimed this run
	var tripIDs, tagIDs []int64

	fail := func(p string, e error) {
		res.Failed++
		if len(res.Errors) < 50 {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", filepath.Base(p), e))
		}
	}

	// Pass 1: skip duplicates and read each new file's date.
	type pending struct {
		path   string
		st     os.FileInfo
		row    *FileRow
		method string
	}
	var todo []*pending
	for _, p := range files {
		a.Jobs.Inc("import")
		st, err := os.Stat(p)
		if err != nil {
			fail(p, err)
			continue
		}
		size := st.Size()

		// Duplicate check by content, only hashing when sizes match.
		sum := ""
		dup := false
		cands, _ := a.DB.FilesBySize(size)
		if len(cands) > 0 || len(batch[size]) > 0 {
			if sum, err = md5File(p); err != nil {
				fail(p, err)
				continue
			}
			for _, c := range cands {
				if c.MD5 == "" {
					if s, err := md5File(a.abs(c.Path)); err == nil {
						c.MD5 = s
						_ = a.DB.SetMD5(c.ID, s)
					}
				}
				if c.MD5 == sum {
					dup = true
					break
				}
			}
			for _, b := range batch[size] {
				if dup {
					break
				}
				if b.sum == "" {
					b.sum, _ = md5File(b.path)
				}
				dup = b.sum == sum
			}
		}
		if dup {
			res.Duplicates++
			continue
		}

		row, method := a.describe(p, st, time.UTC)
		batch[size] = append(batch[size], &batchItem{path: p, sum: sum})
		todo = append(todo, &pending{p, st, row, method})
	}

	// Times known only in UTC get their zone now, when every iPhone shot in
	// this import can help.
	zones := newZoneFinder(time.Local)
	if fixed == nil {
		zones.addLibrary(a.DB)
		for _, t := range todo {
			if strings.Contains(t.row.Meta, `"make":"Apple"`) {
				zones.add(t.row.Taken)
			}
		}
		zones.sort()
	}
	for _, t := range todo {
		if t.method != "container" && t.method != "mtime" {
			continue
		}
		at, _, ok := parseTaken(t.row.Taken)
		if !ok {
			continue
		}
		loc, how := fixed, "chosen"
		if loc == nil {
			var cam *int
			if t.row.Kind == "video" {
				cam = cameraOffset(t.path)
			}
			loc, how = zones.zone(at, cam)
		}
		lt := at.In(loc)
		t.row.Day, t.row.Taken = lt.Format("2006-01-02"), lt.Format("2006-01-02T15:04:05-07:00")
		t.method += " · " + how
	}

	// Pass 2: copy into month folders. Progress counts both passes.
	if !o.DryRun {
		a.Jobs.SetTotal("import", len(files)+len(todo))
	}
	for _, t := range todo {
		p, st, row, method := t.path, t.st, t.row, t.method
		if !o.DryRun {
			a.Jobs.Inc("import")
		}
		size := st.Size()
		res.Methods[method]++
		dir := "unsorted"
		if row.Day != "" {
			dir = row.Day[:4] + "/" + row.Day[:7]
			res.Months[row.Day[:7]]++
		} else {
			res.Undated++
			res.Months["unsorted"]++
		}
		rel := a.uniqueRel(dir, row.Name, reserved)
		reserved[rel] = true
		res.New++
		res.NewBytes += size
		if o.DryRun {
			continue
		}

		got, err := copyVerified(p, a.abs(rel), st.ModTime())
		if err != nil {
			fail(p, err)
			res.New--
			res.NewBytes -= size
			continue
		}
		row.Path, row.Name, row.MD5 = rel, filepath.Base(rel), got
		if dst, err := os.Stat(a.abs(rel)); err == nil {
			row.Mtime = dst.ModTime().Unix()
		}
		id, err := a.DB.InsertFile(row)
		if err != nil {
			fail(p, err)
			continue
		}
		if row.Kind != "proxy" {
			if o.Trip != "" {
				tripIDs = append(tripIDs, id)
			}
			if len(o.Tags) > 0 {
				tagIDs = append(tagIDs, id)
			}
		}
	}

	if !o.DryRun {
		if len(tripIDs) > 0 {
			if err := a.DB.ApplyTags(tripIDs, []string{o.Trip}, nil); err != nil {
				res.Errors = append(res.Errors, "trip tag: "+err.Error())
			}
		}
		if len(tagIDs) > 0 {
			if err := a.DB.ApplyTags(tagIDs, o.Tags, nil); err != nil {
				res.Errors = append(res.Errors, "tags: "+err.Error())
			}
		}
		if runtime.GOOS == "darwin" {
			removeAppleDouble(a.Library)
		}
	}
	return res, nil
}

// uniqueRel picks dir/name, or dir/name_2 etc. if that name is taken.
func (a *App) uniqueRel(dir, name string, reserved map[string]bool) string {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	rel := dir + "/" + name
	for n := 2; reserved[rel] || fileExists(a.abs(rel)) || a.DB.PathTaken(rel); n++ {
		rel = fmt.Sprintf("%s/%s_%d%s", dir, stem, n, ext)
	}
	return rel
}

// removeAppleDouble deletes "._name" files macOS writes on exFAT drives.
func removeAppleDouble(root string) {
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasPrefix(d.Name(), "._") {
			os.Remove(p)
		}
		return nil
	})
}

// ImportMeta applies a CSV of path,day,trip (paths relative to library/) to existing rows.
func (a *App) ImportMeta(csvPath string) (int, error) {
	f, err := os.Open(csvPath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return 0, err
	}
	if len(rows) < 2 {
		return 0, nil
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	pi, ok := col["path"]
	if !ok {
		return 0, errors.New("CSV needs a path column")
	}
	di, hasDay := col["day"]
	ti, hasTrip := col["trip"]
	days := map[int64]string{}
	trips := map[string][]int64{}
	n := 0
	for _, r := range rows[1:] {
		if pi >= len(r) {
			continue
		}
		id, ok := a.DB.FileIDByPath(r[pi])
		if !ok {
			continue
		}
		n++
		if hasDay && di < len(r) {
			days[id] = r[di]
		}
		if hasTrip && ti < len(r) && strings.TrimSpace(r[ti]) != "" {
			trips[r[ti]] = append(trips[r[ti]], id)
		}
	}
	if err := a.DB.SetDays(days); err != nil {
		return n, err
	}
	for name, ids := range trips {
		if err := a.DB.ApplyTags(ids, []string{name}, nil); err != nil {
			return n, err
		}
	}
	return n, nil
}
