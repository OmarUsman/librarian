package main

// Libraries work like Obsidian vaults: any folder can be a library. Its
// database and caches live inside it, in .librarian/, so the folder can move
// between computers (or sit on an external drive used by a Mac and a PC).
// Each computer remembers the libraries it has opened in its own config file.

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const dataDirName = ".librarian"

// ---------- per-computer settings ----------

type Config struct {
	Last       string   `json:"last"`                  // library to open on launch ("" shows the welcome screen)
	Recent     []string `json:"recent"`                // most recent first
	LastSource string   `json:"last_source,omitempty"` // last folder imported from
}

func configDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, appName)
}

func loadConfig() *Config {
	c := &Config{}
	if b, err := os.ReadFile(filepath.Join(configDir(), "config.json")); err == nil {
		_ = json.Unmarshal(b, c)
	}
	return c
}

func (c *Config) save() error {
	dir := configDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "config.json.tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "config.json"))
}

func (c *Config) remember(path string) {
	c.Last = path
	out := []string{path}
	for _, p := range c.Recent {
		if !samePath(p, path) && len(out) < 12 {
			out = append(out, p)
		}
	}
	c.Recent = out
}

func (c *Config) forget(path string) {
	var out []string
	for _, p := range c.Recent {
		if !samePath(p, path) {
			out = append(out, p)
		}
	}
	c.Recent = out
	if samePath(c.Last, path) {
		c.Last = ""
	}
}

func samePath(a, b string) bool {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// ---------- opening a library ----------

func openLibrary(lib, appDir string) (*App, error) {
	lib, err := filepath.Abs(lib)
	if err != nil {
		return nil, err
	}
	if !isDir(lib) {
		return nil, fmt.Errorf("there is no folder at %s", lib)
	}
	data := filepath.Join(lib, dataDirName)
	if err := os.MkdirAll(data, 0o755); err != nil {
		return nil, fmt.Errorf("can't write to %s: %w", lib, err)
	}
	hideDir(data)
	db, err := OpenDB(filepath.Join(data, "library.db"))
	if err != nil {
		return nil, fmt.Errorf("opening the library's database: %w", err)
	}
	a := &App{AppDir: appDir, Library: lib, Data: data, DB: db, Jobs: NewJobs(), Media: NewMedia(appDir, data)}
	a.handler = a.routes()
	return a, nil
}

// cacheKey goes in thumbnail URLs so the browser cache can't mix up libraries,
// and changes when the cache is emptied.
func (a *App) cacheKey() string {
	h := fnv.New32a()
	h.Write([]byte(a.Library))
	gen, _ := os.ReadFile(filepath.Join(a.Data, "cache-generation"))
	return fmt.Sprintf("%x-%s", h.Sum32(), strings.TrimSpace(string(gen)))
}

// ClearCache deletes thumbnails and previews and starts rebuilding thumbnails.
// Media files and the database are not touched.
func (a *App) ClearCache() error {
	m := a.Media
	m.mu.Lock()
	busy := len(m.progress) > 0
	m.mu.Unlock()
	if busy {
		return errors.New("a video preview is being made; try again when it's done")
	}
	for _, d := range []string{m.thumbDir, m.prvDir} {
		if filepath.Dir(d) != a.Data { // only ever inside .librarian
			return errors.New("unexpected cache folder")
		}
		if err := os.RemoveAll(d); err != nil {
			return err
		}
	}
	m.mu.Lock()
	m.failed = map[string]string{}
	m.mu.Unlock()
	genPath := filepath.Join(a.Data, "cache-generation")
	b, _ := os.ReadFile(genPath)
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	if err := os.WriteFile(genPath, []byte(strconv.Itoa(n+1)), 0o644); err != nil {
		return err
	}
	go a.WarmThumbs()
	return nil
}

// Close stops background work and closes the database.
func (a *App) Close() {
	defer stopOllama()
	a.stop.Store(true)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		busy := false
		for _, s := range a.Jobs.Snapshot() {
			busy = busy || s.Running
		}
		if !busy {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = a.DB.Close()
}

// ---------- the host: serves the UI and whichever library is open ----------

type Host struct {
	mu     sync.Mutex
	app    *App
	cfg    *Config
	appDir string
}

func newHost(appDir string, cfg *Config) *Host { return &Host{appDir: appDir, cfg: cfg} }

func (h *Host) current() *App {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.app
}

// Open makes lib the open library, remembering it for next launch.
func (h *Host) Open(lib string) error {
	lib, err := filepath.Abs(strings.TrimSpace(lib))
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.app != nil && samePath(h.app.Library, lib) {
		h.cfg.remember(h.app.Library)
		return h.cfg.save()
	}
	if h.app != nil && h.app.Jobs.Snapshot()["import"].Running {
		return errors.New("an import is still running; wait for it to finish first")
	}
	na, err := openLibrary(lib, h.appDir)
	if err != nil {
		return err
	}
	na.onSource = h.setSource
	old := h.app
	h.app = na
	h.cfg.remember(na.Library)
	if err := h.cfg.save(); err != nil {
		log.Println("saving settings:", err)
	}
	log.Println("opened library", na.Library)
	if old != nil {
		go old.Close()
	}
	go func() {
		if _, err := na.Scan(); err != nil {
			log.Println("scan:", err)
		}
		go func() { na.FillDetails(); na.InferLocations() }()
		go na.followTagBatches()
		na.WarmThumbs()
	}()
	return nil
}

// CloseLibrary closes the open library and shows the welcome screen next launch.
func (h *Host) CloseLibrary() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.app != nil && h.app.Jobs.Snapshot()["import"].Running {
		return errors.New("an import is still running; wait for it to finish first")
	}
	if h.app != nil {
		go h.app.Close()
	}
	h.app = nil
	h.cfg.Last = ""
	return h.cfg.save()
}

// Shutdown closes the open library on quit.
func (h *Host) Shutdown() {
	h.mu.Lock()
	a := h.app
	h.mu.Unlock()
	if a != nil {
		a.Close()
	}
}

func (h *Host) importing() bool {
	a := h.current()
	return a != nil && a.Jobs.Snapshot()["import"].Running
}

func (h *Host) setSource(src string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cfg.LastSource = src
	_ = h.cfg.save()
}

func (h *Host) routes(web http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", web) // the file server itself refuses anything but GET/HEAD
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"app": appID})
	})
	mux.HandleFunc("GET /api/config", h.hConfig)
	mux.HandleFunc("GET /api/libraries", h.hLibraries)
	mux.HandleFunc("POST /api/libraries/open", h.hOpen)
	mux.HandleFunc("POST /api/libraries/create", h.hCreate)
	mux.HandleFunc("POST /api/libraries/forget", h.hForget)
	mux.HandleFunc("POST /api/libraries/close", h.hClose)
	mux.HandleFunc("POST /api/libraries/reveal", h.hReveal)
	mux.HandleFunc("POST /api/pick-folder", hPickFolder)
	lib := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := h.current()
		if a == nil {
			http.Error(w, "no library is open", http.StatusConflict)
			return
		}
		a.handler.ServeHTTP(w, r)
	})
	mux.Handle("/api/", lib)
	mux.Handle("/thumb/", lib)
	mux.Handle("/media/", lib)
	mux.Handle("/preview/", lib)
	mux.Handle("/stream/", lib)
	return guard(mux)
}

func (h *Host) hConfig(w http.ResponseWriter, r *http.Request) {
	a := h.current()
	h.mu.Lock()
	src := h.cfg.LastSource
	h.mu.Unlock()
	out := map[string]any{"platform": runtime.GOOS, "ingest": src, "library": "", "name": ""}
	if a != nil {
		out["library"], out["name"], out["ffmpeg"], out["cache"] = a.Library, filepath.Base(a.Library), a.Media.Available(), a.cacheKey()
	}
	writeJSON(w, out)
}

type libInfo struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Exists bool   `json:"exists"`
	Known  bool   `json:"known"` // already has a .librarian folder
}

func describe(p string) libInfo {
	return libInfo{Path: p, Name: filepath.Base(p), Exists: isDir(p), Known: isDir(filepath.Join(p, dataDirName))}
}

func (h *Host) hLibraries(w http.ResponseWriter, r *http.Request) {
	a := h.current()
	h.mu.Lock()
	recent := append([]string(nil), h.cfg.Recent...)
	h.mu.Unlock()
	out := map[string]any{"current": nil, "recent": []libInfo{}}
	if a != nil {
		out["current"] = describe(a.Library)
	}
	list := []libInfo{}
	for _, p := range recent {
		list = append(list, describe(p))
	}
	out["recent"] = list
	writeJSON(w, out)
}

func (h *Host) hOpen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.Path) == "" {
		httpErr(w, errors.New("choose a folder"), 400)
		return
	}
	if err := h.Open(req.Path); err != nil {
		httpErr(w, err, 400)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (h *Host) hCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Parent string `json:"parent"`
		Name   string `json:"name"`
	}
	if err := readJSON(r, &req); err != nil {
		httpErr(w, err, 400)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || strings.ContainsAny(name, `/\:*?"<>|`) || name == "." || name == ".." {
		httpErr(w, errors.New("give the library a name without / \\ : * ? \" < > |"), 400)
		return
	}
	if !isDir(req.Parent) {
		httpErr(w, errors.New("choose where to put the library"), 400)
		return
	}
	dir := filepath.Join(req.Parent, name)
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if !skipEntry(e.Name()) {
				httpErr(w, fmt.Errorf("%s already exists and isn't empty; use Open Folder as Library instead", dir), 400)
				return
			}
		}
	} else if err := os.Mkdir(dir, 0o755); err != nil {
		httpErr(w, err, 400)
		return
	}
	if err := h.Open(dir); err != nil {
		httpErr(w, err, 400)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (h *Host) hForget(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := readJSON(r, &req); err != nil {
		httpErr(w, err, 400)
		return
	}
	h.mu.Lock()
	if h.app != nil && samePath(h.app.Library, req.Path) {
		h.mu.Unlock()
		httpErr(w, errors.New("that library is open"), 400)
		return
	}
	h.cfg.forget(req.Path)
	err := h.cfg.save()
	h.mu.Unlock()
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (h *Host) hClose(w http.ResponseWriter, r *http.Request) {
	if err := h.CloseLibrary(); err != nil {
		httpErr(w, err, 400)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (h *Host) hReveal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := readJSON(r, &req); err != nil || !isDir(req.Path) {
		httpErr(w, errors.New("that folder isn't there"), 400)
		return
	}
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", req.Path)
	case "windows":
		c = exec.Command("explorer", req.Path)
	default:
		c = exec.Command("xdg-open", req.Path)
	}
	_ = c.Start()
	writeJSON(w, map[string]bool{"ok": true})
}
