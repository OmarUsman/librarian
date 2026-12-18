// Librarian: a portable photo/video library browser that lives on the drive it manages.
//
// Drive layout it expects:
//
//	<drive>/library/YYYY/YYYY-MM/<files>   the media
//	<drive>/Librarian/                     this program, its ffmpeg (Windows), and data/
//	<drive>/Librarian/data/library.db      tags, trips, ratings, notes (SQLite)
//	<drive>/Librarian/data/thumbs/         cached thumbnails
//	<drive>/Librarian/data/previews/       cached HEIC/video previews
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // timezone names on Windows
)

//go:embed web
var webFS embed.FS

const (
	appName     = "Librarian"
	appID       = "librarian/1"
	defaultPort = 7419
)

type App struct {
	Root    string // drive root
	AppDir  string // <root>/Librarian
	Library string // <root>/library
	Data    string // <root>/Librarian/data
	Ingest  string // <root>/ingest (default import source)
	DB      *DB
	Media   *Media
	Jobs    *Jobs
}

var pauseOnExit bool

func main() {
	log.SetFlags(log.Ltime)
	cmd := ""
	args := os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	bundle = appBundle()
	// Started from Finder as Librarian.app: no terminal, so use the menu bar,
	// show errors as dialogs and write output to a log file.
	gui = bundle != "" && cmd == ""
	pauseOnExit = cmd == "" && !gui

	fl := flag.NewFlagSet(appName, flag.ExitOnError)
	root := fl.String("root", "", "drive root containing library/ and Librarian/ (default: the folder above this program)")
	port := fl.Int("port", defaultPort, "port for the local web UI")
	noBrowser := fl.Bool("no-browser", false, "don't open a browser window")
	source := fl.String("source", "", "import: folder to import from")
	tz := fl.String("tz", "", "import: IANA timezone the footage was shot in, e.g. Asia/Shanghai (default: this computer's)")
	trip := fl.String("trip", "", "import: trip name to tag the files with")
	tags := fl.String("tags", "", "import: comma-separated tags")
	dry := fl.Bool("dry-run", false, "import: report only, copy nothing")
	csvPath := fl.String("csv", "", "import-meta: CSV with path,day,trip columns")
	_ = fl.Parse(args)

	app, err := openApp(*root)
	if err != nil {
		fail(err)
	}
	defer app.DB.Close()
	if gui {
		redirectOutput(filepath.Join(app.Data, "librarian.log"))
	}

	switch cmd {
	case "", "serve":
		serve(app, *port, !*noBrowser)
	case "scan":
		res, err := app.Scan()
		if err != nil {
			fail(err)
		}
		fmt.Printf("scan: %+v\n", res)
	case "thumbs":
		if _, err := app.Scan(); err != nil {
			fail(err)
		}
		app.WarmThumbs()
		fmt.Println("thumbnails:", app.Jobs.Snapshot()["thumbs"])
	case "import":
		opts := ImportOptions{Source: *source, TZ: *tz, Trip: *trip, Tags: splitList(*tags), DryRun: *dry}
		res, err := app.Import(opts)
		if err != nil {
			fail(err)
		}
		printImport(res)
	case "import-meta":
		if *csvPath == "" {
			fail(errors.New("import-meta needs --csv"))
		}
		if _, err := app.Scan(); err != nil {
			fail(err)
		}
		n, err := app.ImportMeta(*csvPath)
		if err != nil {
			fail(err)
		}
		fmt.Println("import-meta: updated", n, "files")
	default:
		fail(fmt.Errorf("unknown command %q (use serve, scan, thumbs, import, import-meta)", cmd))
	}
}

var (
	bundle string // path of Librarian.app when running from inside one
	gui    bool   // running as a double-clicked app with no terminal
)

// appBundle returns the enclosing .app when the program is
// <something>.app/Contents/MacOS/<exe>, else "".
func appBundle() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	macos := filepath.Dir(exe)
	contents := filepath.Dir(macos)
	app := filepath.Dir(contents)
	if filepath.Base(macos) == "MacOS" && filepath.Base(contents) == "Contents" && strings.HasSuffix(app, ".app") {
		return app
	}
	return ""
}

// redirectOutput sends stdout, stderr and the log to a file, keeping it under ~2 MB.
func redirectOutput(path string) {
	if st, err := os.Stat(path); err == nil && st.Size() > 2<<20 {
		_ = os.Rename(path, path+".old")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	os.Stdout, os.Stderr = f, f
	log.SetOutput(f)
	log.SetFlags(log.LstdFlags)
	log.Println("---- Librarian started")
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "\nError:", err)
	if gui {
		alert("Librarian couldn't start", err.Error())
	}
	if pauseOnExit {
		fmt.Fprintln(os.Stderr, "\nPress Enter to close.")
		_, _ = fmt.Scanln()
	}
	os.Exit(1)
}

func openApp(rootFlag string) (*App, error) {
	root := rootFlag
	if root == "" && bundle != "" {
		// <drive>/Librarian/Librarian.app
		root = filepath.Dir(filepath.Dir(bundle))
	}
	if root == "" {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
		root = filepath.Dir(filepath.Dir(exe))
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	app := &App{
		Root:    root,
		AppDir:  filepath.Join(root, "Librarian"),
		Library: filepath.Join(root, "library"),
		Ingest:  filepath.Join(root, "ingest"),
	}
	app.Data = filepath.Join(app.AppDir, "data")
	if st, err := os.Stat(app.Library); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("no library folder at %s\n\nKeep Librarian in the Librarian folder on the drive, next to the library folder.", app.Library)
	}
	if err := os.MkdirAll(app.Data, 0o755); err != nil {
		return nil, err
	}
	db, err := OpenDB(filepath.Join(app.Data, "library.db"))
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}
	app.DB = db
	app.Jobs = NewJobs()
	app.Media = NewMedia(app.AppDir, app.Data)
	return app, nil
}

var errAlreadyRunning = errors.New("already running")

func serve(app *App, port int, openBrowser bool) {
	ln, url, err := listen(port)
	if errors.Is(err, errAlreadyRunning) {
		fmt.Println("Librarian is already running at", url)
		if gui {
			// Another copy (e.g. started from a terminal) owns the port: show it in our window.
			sig := make(chan os.Signal, 1)
			signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
			runWindow(app, url, sig, func() {})
		} else if openBrowser {
			openURL(url)
		}
		return
	}
	if err != nil {
		fail(err)
	}
	srv := &http.Server{Handler: app.routes(), ReadHeaderTimeout: 10 * time.Second}

	if gui {
		log.Printf("running at %s, library %s", url, app.Library)
	} else {
		fmt.Printf("\n  Librarian is running at %s\n  Library: %s\n\n  Keep this window open while you use it. Close it or press Ctrl+C to quit.\n\n", url, app.Library)
	}
	if !app.Media.Available() {
		fmt.Println("  Warning: ffmpeg was not found, so thumbnails and previews are off.")
		if runtime.GOOS == "darwin" {
			fmt.Println("  Install it with: brew install ffmpeg")
		}
		fmt.Println()
	}

	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Println("server:", err)
		}
	}()
	go func() {
		if _, err := app.Scan(); err != nil {
			log.Println("scan:", err)
		}
		app.WarmThumbs()
	}()
	if openBrowser && !gui {
		go func() { time.Sleep(300 * time.Millisecond); openURL(url) }()
	}

	shutdown := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		_ = app.DB.Close()
		log.Println("stopped")
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	if gui {
		runWindow(app, url, sig, shutdown) // native window; quitting the app exits
		return
	}
	<-sig
	shutdown()
}

func listen(port int) (net.Listener, string, error) {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	if ln, err := net.Listen("tcp", addr); err == nil {
		return ln, "http://" + addr, nil
	}
	c := http.Client{Timeout: 2 * time.Second}
	if resp, err := c.Get("http://" + addr + "/api/ping"); err == nil {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		resp.Body.Close()
		if strings.Contains(string(b), appID) {
			return nil, "http://" + addr, errAlreadyRunning
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", err
	}
	return ln, "http://" + ln.Addr().String(), nil
}

func openURL(u string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", u)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		c = exec.Command("xdg-open", u)
	}
	_ = c.Start()
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func printImport(r *ImportResult) {
	verb := "Imported"
	if r.DryRun {
		verb = "Would import"
	}
	fmt.Printf("%s %d files (%.1f GB). Duplicates skipped: %d. Undated: %d. Failed: %d.\n",
		verb, r.New, float64(r.NewBytes)/1e9, r.Duplicates, r.Undated, r.Failed)
	for m, n := range r.Months {
		fmt.Printf("  %s: %d\n", m, n)
	}
	for _, e := range r.Errors {
		fmt.Println("  error:", e)
	}
}
