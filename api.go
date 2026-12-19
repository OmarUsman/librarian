package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// webHandler serves the UI files.
func webHandler() http.Handler {
	web, _ := fs.Sub(webFS, "web")
	if dir := os.Getenv("LIBRARIAN_WEB"); dir != "" { // development: serve UI files from disk
		web = os.DirFS(dir)
	}
	return http.FileServerFS(web)
}

// routes are the endpoints for one open library; Host.routes sends requests here.
func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/files", a.hFiles)
	mux.HandleFunc("GET /api/tags", a.hTags)
	mux.HandleFunc("GET /api/status", a.hStatus)
	mux.HandleFunc("GET /api/phone", a.hPhone)
	mux.HandleFunc("POST /api/phone/delete", a.hPhoneDelete)
	mux.HandleFunc("POST /api/tags/apply", a.hApplyTags)
	mux.HandleFunc("POST /api/tags/rename", a.hRenameTag)
	mux.HandleFunc("POST /api/tags/delete", a.hDeleteTag)
	mux.HandleFunc("POST /api/trash", a.hTrash)
	mux.HandleFunc("POST /api/trash/empty", a.hEmptyTrash)
	mux.HandleFunc("GET /api/smart", a.hSmartList)
	mux.HandleFunc("POST /api/smart/save", a.hSmartSave)
	mux.HandleFunc("POST /api/smart/delete", a.hSmartDelete)
	mux.HandleFunc("POST /api/files/update", a.hUpdateFiles)
	mux.HandleFunc("GET /api/tracks", a.hTracks)
	mux.HandleFunc("GET /api/autotag", a.hTagStatus)
	mux.HandleFunc("GET /api/similar", a.hSimilar)
	mux.HandleFunc("POST /api/cull", a.hCull)
	mux.HandleFunc("GET /api/shot/{id}", a.hShot)
	mux.HandleFunc("POST /api/autotag", a.hAutoTag)
	mux.HandleFunc("POST /api/tracks", a.hAddTracks)
	mux.HandleFunc("POST /api/tracks/delete", a.hDeleteTrack)
	mux.HandleFunc("POST /api/opened", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID int64 `json:"id"`
		}
		if err := readJSON(r, &req); err != nil {
			httpErr(w, err, 400)
			return
		}
		if err := a.DB.Touch([]int64{req.ID}, "opened"); err != nil {
			httpErr(w, err, 500)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/scan", a.hScan)
	mux.HandleFunc("POST /api/import", a.hImport)
	mux.HandleFunc("POST /api/reveal", a.hReveal)
	mux.HandleFunc("POST /api/cache/clear", func(w http.ResponseWriter, r *http.Request) {
		if err := a.ClearCache(); err != nil {
			httpErr(w, err, 409)
			return
		}
		writeJSON(w, map[string]string{"cache": a.cacheKey()})
	})
	mux.HandleFunc("POST /api/video-preview/{id}", a.hVideoPreview)
	mux.HandleFunc("GET /thumb/{id}", a.hThumb)
	mux.HandleFunc("GET /media/{id}", a.hMedia)
	mux.HandleFunc("GET /stream/{id}", a.hStream)
	mux.HandleFunc("GET /preview/{id}", a.hPreview)
	return mux
}

// guard only answers requests addressed to this machine, and only accepts
// JSON posts, so other websites open in the browser can't drive the app.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "expected JSON", http.StatusUnsupportedMediaType)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func httpErr(w http.ResponseWriter, err error, code int) {
	http.Error(w, err.Error(), code)
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4<<20))
	return dec.Decode(v)
}

func (a *App) fileFromPath(w http.ResponseWriter, r *http.Request) (*FileRow, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return nil, false
	}
	f, err := a.DB.GetFile(id)
	if err != nil {
		http.NotFound(w, r)
		return nil, false
	}
	return f, true
}

func (a *App) hFiles(w http.ResponseWriter, r *http.Request) {
	files, err := a.DB.ListFiles()
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	writeJSON(w, files)
}

func (a *App) hTags(w http.ResponseWriter, r *http.Request) {
	tags, err := a.DB.ListTags()
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	writeJSON(w, tags)
}

func (a *App) hStatus(w http.ResponseWriter, r *http.Request) {
	var tagging int
	_ = a.DB.db.QueryRow(`SELECT COALESCE(SUM(files),0) FROM tag_batches`).Scan(&tagging)
	writeJSON(w, map[string]any{"jobs": a.Jobs.Snapshot(), "ffmpeg": a.Media.Available(), "free": diskFree(a.Library), "tagging": tagging, "devices": deviceBriefs()})
}

func (a *App) hApplyTags(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs    []int64  `json:"ids"`
		Add    []string `json:"add"`
		Remove []int64  `json:"remove"`
	}
	if err := readJSON(r, &req); err != nil {
		httpErr(w, err, 400)
		return
	}
	req.IDs = a.DB.withLive(req.IDs)
	if err := a.DB.ApplyTags(req.IDs, req.Add, req.Remove); err != nil {
		httpErr(w, err, 409)
		return
	}
	a.touchChanged(req.IDs)
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *App) hRenameTag(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	if err := readJSON(r, &req); err != nil {
		httpErr(w, err, 400)
		return
	}
	if err := a.DB.RenameTag(req.ID, req.Name); err != nil {
		httpErr(w, err, 409)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *App) hDeleteTag(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID  int64   `json:"id"`
		IDs []int64 `json:"ids"` // several at once
	}
	if err := readJSON(r, &req); err != nil {
		httpErr(w, err, 400)
		return
	}
	if req.ID != 0 {
		req.IDs = append(req.IDs, req.ID)
	}
	for _, id := range req.IDs {
		if err := a.DB.DeleteTag(id); err != nil {
			httpErr(w, err, 500)
			return
		}
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *App) hTrash(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int64 `json:"ids"`
		On  bool    `json:"on"`
	}
	if err := readJSON(r, &req); err != nil {
		httpErr(w, err, 400)
		return
	}
	req.IDs = a.DB.withLive(req.IDs)
	if err := a.DB.SetTrashed(req.IDs, req.On); err != nil {
		httpErr(w, err, 500)
		return
	}
	a.touchChanged(req.IDs)
	writeJSON(w, map[string]bool{"ok": true})
}

// hEmptyTrash removes the files in Trash from the library: on a Mac they go
// to the system Trash (so they can still be recovered there); elsewhere they
// are deleted.
func (a *App) hEmptyTrash(w http.ResponseWriter, r *http.Request) {
	if a.Jobs.Snapshot()["import"].Running {
		httpErr(w, errBusy, 409)
		return
	}
	files, err := a.DB.TrashedFiles()
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	removed, failed := 0, []string{}
	for _, f := range files {
		p := a.abs(f.Path)
		if err := systemTrash(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			failed = append(failed, f.Name+": "+err.Error())
			continue
		}
		_ = os.Remove(a.Media.ThumbPath(f))
		if err := a.DB.DeleteFileRow(f.ID); err != nil {
			failed = append(failed, f.Name+": "+err.Error())
			continue
		}
		removed++
	}
	writeJSON(w, map[string]any{"removed": removed, "errors": failed})
}

func (a *App) hSmartList(w http.ResponseWriter, r *http.Request) {
	list, err := a.DB.ListSmartFolders()
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	writeJSON(w, list)
}

func (a *App) hSmartSave(w http.ResponseWriter, r *http.Request) {
	var f SmartFolder
	if err := readJSON(r, &f); err != nil {
		httpErr(w, err, 400)
		return
	}
	if err := a.DB.SaveSmartFolder(&f); err != nil {
		httpErr(w, err, 400)
		return
	}
	writeJSON(w, f)
}

func (a *App) hSmartDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := readJSON(r, &req); err != nil {
		httpErr(w, err, 400)
		return
	}
	if err := a.DB.DeleteSmartFolder(req.ID); err != nil {
		httpErr(w, err, 500)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *App) hUpdateFiles(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs    []int64 `json:"ids"`
		Rating *int    `json:"rating"`
		Note   *string `json:"note"`
		Turn   *int    `json:"turn"` // rotate by this many degrees (a multiple of 90)
	}
	if err := readJSON(r, &req); err != nil {
		httpErr(w, err, 400)
		return
	}
	if req.Rating != nil && (*req.Rating < 0 || *req.Rating > 5) {
		httpErr(w, errors.New("rating must be 0-5"), 400)
		return
	}
	if req.Turn != nil && *req.Turn%90 != 0 {
		httpErr(w, errors.New("turn must be a multiple of 90"), 400)
		return
	}
	req.IDs = a.DB.withLive(req.IDs)
	if err := a.DB.UpdateFiles(req.IDs, req.Rating, req.Note, req.Turn); err != nil {
		httpErr(w, err, 500)
		return
	}
	a.touchChanged(req.IDs)
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *App) hScan(w http.ResponseWriter, r *http.Request) {
	go func() {
		if _, err := a.Scan(); err != nil {
			log.Println("scan:", err)
			return
		}
		a.WarmThumbs()
	}()
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *App) hImport(w http.ResponseWriter, r *http.Request) {
	var opts ImportOptions
	if err := readJSON(r, &opts); err != nil {
		httpErr(w, err, 400)
		return
	}
	if strings.TrimSpace(opts.Source) == "" {
		httpErr(w, errors.New("choose a folder to import from"), 400)
		return
	}
	if s, ok := a.Jobs.Snapshot()["import"]; ok && s.Running {
		httpErr(w, errBusy, 409)
		return
	}
	go func() {
		if _, err := a.Import(opts); err != nil {
			log.Println("import:", err)
			return
		}
		if !opts.DryRun {
			if a.onSource != nil {
				a.onSource(opts.Source)
			}
			go a.InferLocations()
			if a.DB.Setting("autotag") == "1" && apiKey(a.AppDir) != "" {
				if _, err := a.StartAutoTag(0, nil); err != nil && !errors.Is(err, errBusy) {
					log.Println("auto-tag:", err)
				}
			}
			a.WarmThumbs()
		}
	}()
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *App) hReveal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := readJSON(r, &req); err != nil {
		httpErr(w, err, 400)
		return
	}
	f, err := a.DB.GetFile(req.ID)
	if err != nil {
		httpErr(w, err, 404)
		return
	}
	p := a.abs(f.Path)
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", "-R", p)
	case "windows":
		c = exec.Command("explorer", "/select,"+p)
	default:
		c = exec.Command("xdg-open", filepath.Dir(p))
	}
	_ = c.Start()
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *App) hThumb(w http.ResponseWriter, r *http.Request) {
	f, ok := a.fileFromPath(w, r)
	if !ok {
		return
	}
	a.Media.interactive.Add(1)
	p, err := a.Media.EnsureThumb(a.abs(f.Path), f)
	a.Media.interactive.Add(-1)
	if err != nil {
		http.Error(w, "no thumbnail", http.StatusNotFound)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=604800")
	serveFile(w, r, p, "image/jpeg")
}

func (a *App) hMedia(w http.ResponseWriter, r *http.Request) {
	f, ok := a.fileFromPath(w, r)
	if !ok {
		return
	}
	serveFile(w, r, a.abs(f.Path), contentType(f.Name))
}

func (a *App) hPreview(w http.ResponseWriter, r *http.Request) {
	f, ok := a.fileFromPath(w, r)
	if !ok {
		return
	}
	src := a.abs(f.Path)
	if f.Kind == "video" {
		if lrf := LRFSibling(src); lrf != "" {
			serveFile(w, r, lrf, "video/mp4")
			return
		}
		p := a.Media.VideoPreviewPath(f)
		if !fileExists(p) {
			http.Error(w, "preview not ready", http.StatusNotFound)
			return
		}
		serveFile(w, r, p, "video/mp4")
		return
	}
	if !NeedsPhotoPreview(f.Name) {
		serveFile(w, r, src, contentType(f.Name))
		return
	}
	p, err := a.Media.EnsurePhotoPreview(src, f)
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=604800")
	serveFile(w, r, p, "image/jpeg")
}

func (a *App) hVideoPreview(w http.ResponseWriter, r *http.Request) {
	f, ok := a.fileFromPath(w, r)
	if !ok {
		return
	}
	writeJSON(w, a.Media.VideoPreview(a.abs(f.Path), f))
}

func contentType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mov", ".m4v", ".mp4", ".lrf":
		return "video/mp4" // QuickTime files play in browsers when labelled MP4
	case ".heic", ".heif":
		return "image/heic"
	}
	if t := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); t != "" {
		return t
	}
	return "application/octet-stream"
}

// serveFile streams a file with Range support (needed for video seeking).
func serveFile(w http.ResponseWriter, r *http.Request, p, ctype string) {
	f, err := os.Open(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ctype)
	http.ServeContent(w, r, "", st.ModTime(), f)
}

// touchChanged marks files as changed by hand, for Recents. Imports don't call it.
func (a *App) touchChanged(ids []int64) {
	if err := a.DB.Touch(ids, "changed"); err != nil {
		log.Printf("recents: %v", err)
	}
}

func (a *App) hTagStatus(w http.ResponseWriter, r *http.Request) { writeJSON(w, a.TagStatus()) }

// GET /api/similar: groups of near-duplicate items, best copy first.
func (a *App) hSimilar(w http.ResponseWriter, r *http.Request) {
	groups, err := a.SimilarGroups(similarBits)
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	if groups == nil {
		groups = [][]int64{}
	}
	writeJSON(w, groups)
}

// POST /api/autotag {start: true, limit} starts tagging; {auto: bool} sets "tag new imports".
func (a *App) hAutoTag(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Start  bool    `json:"start"`
		Limit  int     `json:"limit"`
		Auto   *bool   `json:"auto"`
		Model  *string `json:"model"`
		Cancel bool    `json:"cancel"`
		Pull   bool    `json:"pull"` // download the local model
		IDs    []int64 `json:"ids"`
	}
	if err := readJSON(r, &req); err != nil {
		httpErr(w, err, 400)
		return
	}
	if req.Auto != nil {
		v := "0"
		if *req.Auto {
			v = "1"
		}
		if err := a.DB.SetSetting("autotag", v); err != nil {
			httpErr(w, err, 500)
			return
		}
	}
	if req.Pull {
		if err := a.StartPull(); err != nil {
			httpErr(w, err, 409)
			return
		}
	}
	if req.Cancel {
		if err := a.CancelAutoTag(); err != nil {
			httpErr(w, err, 500)
			return
		}
	}
	if req.Model != nil {
		if _, ok := tagPrices[*req.Model]; !ok {
			httpErr(w, errors.New("unknown model"), 400)
			return
		}
		if err := a.DB.SetSetting("tagmodel", *req.Model); err != nil {
			httpErr(w, err, 500)
			return
		}
	}
	if req.Start {
		if _, err := a.StartAutoTag(req.Limit, req.IDs); err != nil {
			code := 409
			if errors.Is(err, errNoKey) {
				code = 400
			}
			httpErr(w, err, code)
			return
		}
	}
	writeJSON(w, a.TagStatus())
}
