package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	photoExts = map[string]bool{".jpg": true, ".jpeg": true, ".heic": true, ".heif": true, ".png": true,
		".webp": true, ".gif": true, ".dng": true, ".arw": true, ".cr2": true, ".cr3": true, ".nef": true, ".raf": true}
	videoExts = map[string]bool{".mp4": true, ".mov": true, ".m4v": true, ".mts": true, ".avi": true, ".mkv": true}
	proxyExts = map[string]bool{".lrf": true} // DJI low-res proxies: kept, hidden, used as quick previews
)

var errBusy = errors.New("another job of this kind is already running")

func kindOf(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case photoExts[ext]:
		return "photo"
	case videoExts[ext]:
		return "video"
	case proxyExts[ext]:
		return "proxy"
	}
	return ""
}

func isHEIF(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".heic" || ext == ".heif"
}

// skipEntry hides OS litter and partial copies (".name.part").
func skipEntry(name string) bool {
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~$") {
		return true
	}
	switch strings.ToLower(name) {
	case "__macosx", "$recycle.bin", "system volume information", "thumbs.db", "desktop.ini":
		return true
	}
	return false
}

func toRel(base, p string) string {
	r, err := filepath.Rel(base, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(r)
}

func (a *App) abs(rel string) string { return filepath.Join(a.Library, filepath.FromSlash(rel)) }

func validYear(y int) bool { return y >= 2005 && y <= time.Now().Year()+1 }

var djiRe = regexp.MustCompile(`^DJI_(\d{4})(\d{2})(\d{2})(\d{2})(\d{2})(\d{2})`)

type dated struct{ Day, Taken, Method string }

// pickDate decides the camera-local capture day. Order: EXIF wall-clock,
// DJI filename, QuickTime local creation date, container UTC time in loc,
// file modification time in loc.
func pickDate(name string, ex *ExifInfo, pr *Probe, loc *time.Location, mtime time.Time) dated {
	if d := ex.Day(); d != "" {
		return dated{d, ex.Taken(), "exif"}
	}
	if m := djiRe.FindStringSubmatch(name); m != nil {
		var y int
		fmt.Sscan(m[1], &y)
		if validYear(y) {
			return dated{m[1] + "-" + m[2] + "-" + m[3], fmt.Sprintf("%s-%s-%sT%s:%s:%s", m[1], m[2], m[3], m[4], m[5], m[6]), "filename"}
		}
	}
	if pr != nil {
		if s := pr.AppleCreation; len(s) >= 19 {
			var y int
			fmt.Sscan(s[:4], &y)
			if validYear(y) {
				return dated{s[:10], s, "quicktime"}
			}
		}
		if !pr.Created.IsZero() && validYear(pr.Created.Year()) {
			t := pr.Created.In(loc)
			return dated{t.Format("2006-01-02"), t.Format("2006-01-02T15:04:05-07:00"), "container"}
		}
	}
	if validYear(mtime.Year()) {
		t := mtime.In(loc)
		return dated{t.Format("2006-01-02"), t.Format("2006-01-02T15:04:05-07:00"), "mtime"}
	}
	return dated{"", "", "none"}
}

// describe reads a file's metadata and capture date.
func (a *App) describe(p string, st os.FileInfo, loc *time.Location) (*FileRow, string) {
	name := filepath.Base(p)
	r := &FileRow{Name: name, Kind: kindOf(name), Size: st.Size(), Mtime: st.ModTime().Unix()}
	var ex *ExifInfo
	var pr *Probe
	switch r.Kind {
	case "photo":
		ex, _ = readExif(p)
		if ex != nil {
			r.Width, r.Height, r.Orientation = ex.Width, ex.Height, ex.Orientation
			// EXIF sizes are as stored; orientations 5-8 display rotated 90°.
			// (Edited/cropped iPhone photos may still report the uncropped size.)
			if r.Orientation >= 5 && r.Orientation <= 8 {
				r.Width, r.Height = r.Height, r.Width
			}
		}
	case "video":
		pr, _ = a.Media.Probe(p)
		if pr != nil {
			r.Width, r.Height, r.Duration = pr.Width, pr.Height, pr.Duration
			r.VCodec, r.PixFmt, r.ACodec = pr.VCodec, pr.PixFmt, pr.ACodec
		}
	}
	d := pickDate(name, ex, pr, loc, st.ModTime())
	r.Day, r.Taken = d.Day, d.Taken
	r.Meta = metaJSON(p, ex, pr)
	return r, d.Method
}

type ScanResult struct {
	Files   int `json:"files"`
	Added   int `json:"added"`
	Updated int `json:"updated"`
	Moved   int `json:"moved"`
	Missing int `json:"missing"`
}

// Scan syncs the database with what is on disk under library/.
func (a *App) Scan() (res ScanResult, err error) {
	if !a.Jobs.Start("scan", "Scanning library") {
		return res, errBusy
	}
	defer func() { a.Jobs.Finish("scan", res, err) }()

	idx, err := a.DB.ScanIndex()
	if err != nil {
		return res, err
	}
	var paths []string
	err = filepath.WalkDir(a.Library, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return nil
		}
		if a.stop.Load() {
			return filepath.SkipAll
		}
		if p != a.Library && skipEntry(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() && kindOf(d.Name()) != "" {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return res, err
	}
	res.Files = len(paths)
	a.Jobs.SetTotal("scan", len(paths))
	seen := make(map[string]bool, len(paths))
	var fresh []string // new paths, handled after marking missing so moves can be re-linked
	for _, p := range paths {
		rel := toRel(a.Library, p)
		seen[rel] = true
		e, ok := idx[rel]
		if !ok {
			fresh = append(fresh, p)
			continue
		}
		a.Jobs.Inc("scan")
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		if e.Size == st.Size() && e.Mtime == st.ModTime().Unix() {
			if e.Missing {
				_ = a.DB.SetPresent(e.ID)
			}
			continue
		}
		row, _ := a.describe(p, st, time.Local)
		row.Path = rel
		if err := a.DB.UpdateScanned(e.ID, row); err == nil {
			res.Updated++
		}
	}
	if res.Missing, err = a.DB.MarkMissing(seen); err != nil {
		return res, err
	}
	for _, p := range fresh {
		a.Jobs.Inc("scan")
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		rel := toRel(a.Library, p)
		name := filepath.Base(p)
		if id, ok := a.DB.FindMissing(name, st.Size()); ok {
			if a.DB.RelinkMoved(id, rel, name, st.ModTime().Unix()) == nil {
				res.Moved++
				res.Missing--
				continue
			}
		}
		row, _ := a.describe(p, st, time.Local)
		row.Path = rel
		if _, err := a.DB.InsertFile(row); err == nil {
			res.Added++
		}
	}
	// New files were dated in this computer's zone; fix any that were taken elsewhere.
	if res.Added > 0 {
		if _, err := a.FixZones(false); err != nil {
			log.Println("time zones:", err)
		}
	}
	return res, nil
}

// WarmThumbs builds missing thumbnails in the background.
func (a *App) WarmThumbs() {
	if !a.Media.Available() || !a.Jobs.Start("thumbs", "Building thumbnails") {
		return
	}
	var ferr error
	defer func() { a.Jobs.Finish("thumbs", nil, ferr) }()
	ids, err := a.DB.MediaIDs()
	if err != nil {
		ferr = err
		return
	}
	var todo []*FileRow
	for _, id := range ids {
		f, err := a.DB.GetFile(id)
		if err == nil && !fileExists(a.Media.ThumbPath(f)) {
			todo = append(todo, f)
		}
	}
	a.Jobs.SetTotal("thumbs", len(todo))
	work := make(chan *FileRow)
	done := make(chan struct{})
	workers := cap(a.Media.sem)
	for i := 0; i < workers; i++ {
		go func() {
			for f := range work {
				for a.Media.interactive.Load() > 0 { // let thumbnails on screen go first
					time.Sleep(40 * time.Millisecond)
				}
				_, _ = a.Media.EnsureThumb(a.abs(f.Path), f)
				a.Jobs.Inc("thumbs")
			}
			done <- struct{}{}
		}()
	}
	for _, f := range todo {
		if a.stop.Load() {
			break
		}
		work <- f
	}
	close(work)
	for i := 0; i < workers; i++ {
		<-done
	}
	a.HashThumbs()
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// metaJSON packs the details for the info panel. It is "{}" when there are none,
// so FillDetails doesn't read the file again.
func metaJSON(path string, ex *ExifInfo, pr *Probe) string {
	name := filepath.Base(path)
	var m Meta
	brand := ""
	switch {
	case ex != nil:
		m = ex.Meta
	case pr != nil:
		m, brand = pr.Meta, pr.Brand
	}
	if m.Make == "" {
		m.Make = guessMake(name, brand)
	}
	if pr != nil && m.Make == "Sony" && m.Model == "" {
		readSonyXML(path, &m)
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// FillDetails reads camera, lens and location details for files added before
// Librarian stored them. It runs once per file, in the background.
func (a *App) FillDetails() {
	todo, err := a.DB.FilesWithoutMeta()
	if err != nil || len(todo) == 0 || !a.Jobs.Start("details", "Reading photo details") {
		return
	}
	a.Jobs.SetTotal("details", len(todo))
	work := make(chan *FileRow)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range work {
				p := a.abs(f.Path)
				if st, err := os.Stat(p); err == nil {
					r, _ := a.describe(p, st, time.Local)
					if err := a.DB.SetMeta(f.ID, r.Meta); err != nil {
						log.Printf("details %s: %v", f.Path, err)
					}
				}
				a.Jobs.Inc("details")
			}
		}()
	}
	for _, f := range todo {
		if a.stop.Load() {
			break
		}
		work <- f
	}
	close(work)
	wg.Wait()
	a.Jobs.Finish("details", nil, nil)
}
