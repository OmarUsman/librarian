// Librarian: a portable photo/video library browser.
//
// A library is any folder; Librarian files media in it by month and keeps
// its own data inside it, so it can move between computers:
//
//	<library>/YYYY/YYYY-MM/<files>       the media
//	<library>/.librarian/library.db      tags, trips, ratings, notes (SQLite)
//	<library>/.librarian/thumbs/         cached thumbnails
//	<library>/.librarian/previews/       cached HEIC/video previews
//
// Each computer remembers its recent libraries in its user config folder.
package main

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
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

// App is one open library.
type App struct {
	AppDir  string // folder holding this program (and bin/ with ffmpeg on Windows)
	Library string // the library folder
	Data    string // <library>/.librarian
	DB      *DB
	Media   *Media
	Jobs    *Jobs

	handler  http.Handler
	stop     atomic.Bool  // set when the library is closing: background work stops early
	onSource func(string) // called with the folder after an import
	locMu    sync.Mutex   // one InferLocations at a time

	tagMu        sync.Mutex  // guards tagFollowing
	tagFollowing bool        // a followTagBatches loop is running
	tagStop      atomic.Bool // the user cancelled auto-tagging
	tagCtx       context.Context
	tagCancel    context.CancelFunc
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
	library := fl.String("library", "", "library folder to open (default: the last one opened on this computer)")
	root := fl.String("root", "", "older layout: a drive with the library in <root>/library")
	port := fl.Int("port", defaultPort, "port for the local web UI")
	noBrowser := fl.Bool("no-browser", false, "don't open a browser window")
	source := fl.String("source", "", "import: folder to import from")
	tz := fl.String("tz", "", "import: IANA timezone the footage was shot in, e.g. Asia/Shanghai (default: this computer's)")
	trip := fl.String("trip", "", "import: trip name to tag the files with")
	tags := fl.String("tags", "", "import: comma-separated tags")
	dry := fl.Bool("dry-run", false, "import: report only, copy nothing")
	csvPath := fl.String("csv", "", "import-meta: CSV with path,day,trip columns")
	_ = fl.Parse(args)

	if gui {
		_ = os.MkdirAll(configDir(), 0o755)
		redirectOutput(filepath.Join(configDir(), "librarian.log"))
	}
	cfg := loadConfig()
	lib := *library
	if lib == "" && *root != "" {
		lib = filepath.Join(*root, "library")
	}
	appDir := programDir()

	if cmd == "" || cmd == "serve" {
		serve(newHost(appDir, cfg), lib, *port, !*noBrowser)
		return
	}

	if lib == "" {
		lib = cfg.Last
	}
	if lib == "" {
		fail(errors.New("no library: pass --library <folder>, or open one in the app first"))
	}
	if cmd == "mcp" { // read-only MCP server on stdin/stdout: nothing else may print to stdout
		log.SetOutput(os.Stderr)
		if err := runMCP(lib); err != nil {
			fail(err)
		}
		return
	}
	app, err := openLibrary(lib, appDir)
	if err != nil {
		fail(err)
	}
	defer app.DB.Close()

	switch cmd {
	case "gpx": // add GPS tracks: Librarian gpx day1.gpx day2.gpx
		for _, p := range fl.Args() {
			b, err := os.ReadFile(p)
			if err != nil {
				fail(err)
			}
			t, err := app.ImportTrack(filepath.Base(p), b)
			if err != nil {
				fail(err)
			}
			fmt.Printf("added %s: %d points, %s – %s\n", t.Name, t.Points, time.Unix(t.Start, 0).Format(time.DateTime), time.Unix(t.End, 0).Format(time.DateTime))
		}
		fmt.Println("located from tracks:", app.InferLocations())
	case "autotag": // tag untagged items with the chosen model and wait for the results: Librarian autotag [max]
		limit := 0
		if fl.NArg() > 0 {
			fmt.Sscan(fl.Arg(0), &limit)
		}
		n, err := app.StartAutoTag(limit, nil)
		if err != nil {
			fail(err)
		}
		fmt.Printf("tagging %d items with %s...\n", n, app.tagModel())
		for {
			time.Sleep(5 * time.Second)
			if j := app.Jobs.Snapshot()["autotag"]; j.Running {
				continue
			}
			st := app.TagStatus()
			if st.Pending == 0 {
				fmt.Printf("done: %d tagged, %d left untagged\n", st.Tagged, st.Untaged)
				return
			}
			fmt.Printf("waiting for Claude: %d items in %d batches\n", st.Pending, st.Batches)
			time.Sleep(25 * time.Second)
		}
	case "tagcompare": // tag the same sample with Opus and Haiku, save nothing: Librarian tagcompare [n]
		n := 10
		if fl.NArg() > 0 {
			fmt.Sscan(fl.Arg(0), &n)
		}
		client, err := app.claude()
		if err != nil {
			fail(err)
		}
		// half photos, half videos, spread across the whole library
		var ids []int64
		for _, kind := range []string{"photo", "video"} {
			all, _ := app.DB.ids(`SELECT id FROM files WHERE kind = ? AND trashed = 0 AND missing = 0 ORDER BY taken`, kind)
			k := n / 2
			if kind == "video" {
				k = n - n/2
			}
			for i := 0; i < k && len(all) > 0; i++ {
				ids = append(ids, all[i*len(all)/k])
			}
		}
		var total int
		_ = app.DB.db.QueryRow(`SELECT COUNT(*) FROM files WHERE trashed = 0 AND missing = 0 AND kind IN ('photo','video')`).Scan(&total)
		results := map[string][]TagResult{}
		for _, model := range []string{"claude-opus-5-5", "claude-haiku-5-5"} {
			start := time.Now()
			res, _ := app.tagDirect(client, model, ids, false)
			results[model] = res
			var in, out int64
			for _, r := range res {
				in, out = in+r.In, out+r.Out
			}
			per := TagCost(model, in, out) / float64(len(ids))
			fmt.Printf("%s: %d items in %s, %d in / %d out tokens, $%.4f per item; whole library (%d) ~ $%.2f normal, ~ $%.2f batch\n",
				model, len(ids), time.Since(start).Round(time.Second), in, out, per, total, per*float64(total), per*float64(total)/2)
		}
		// TAGCOMPARE_DUMP=dir also writes the pictures, prompts and Claude's tags, to test other taggers on
		if dir := os.Getenv("TAGCOMPARE_DUMP"); dir != "" {
			_ = os.MkdirAll(dir, 0o755)
			system := app.tagSystem()
			var items []map[string]any
			for i, id := range ids {
				req, err := app.prepareTag(id, system)
				if err != nil {
					continue
				}
				pic, _ := base64.StdEncoding.DecodeString(req.pic)
				_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.jpg", id)), pic, 0o644)
				f, _ := app.DB.GetFile(id)
				items = append(items, map[string]any{"id": id, "name": f.Name, "kind": f.Kind, "width": f.Width, "height": f.Height,
					"text": req.text, "opus": results["claude-opus-5-5"][i].Tags, "haiku": results["claude-haiku-5-5"][i].Tags})
			}
			b, _ := json.MarshalIndent(map[string]any{"system": system, "items": items}, "", " ")
			_ = os.WriteFile(filepath.Join(dir, "items.json"), b, 0o644)
		}
		for i := range ids {
			o, h := results["claude-opus-5-5"][i], results["claude-haiku-5-5"][i]
			fmt.Printf("\n%s\n  opus:  %s%v\n  haiku: %s%v\n", o.Name, strings.Join(o.Tags, ", "), errText(o.Err), strings.Join(h.Tags, ", "), errText(h.Err))
		}
		return
	case "localbench": // time the local model on n items with k at once, saving nothing: Librarian localbench n k
		n, k := 12, localParallel
		if fl.NArg() > 0 {
			fmt.Sscan(fl.Arg(0), &n)
		}
		if fl.NArg() > 1 {
			fmt.Sscan(fl.Arg(1), &k)
		}
		ids, err := app.DB.ids(fmt.Sprintf(`SELECT id FROM files WHERE trashed = 0 AND missing = 0 AND kind IN ('photo','video') ORDER BY id LIMIT %d`, n))
		if err != nil {
			fail(err)
		}
		start := time.Now()
		res, err := app.tagLocalRun(ids, k, false)
		if err != nil {
			fail(err)
		}
		d := time.Since(start)
		for _, id := range ids {
			if f, err := app.DB.GetFile(id); err == nil {
				fmt.Printf("  %-34s %s\n", f.Name, strings.Join(res[id], ", "))
			}
		}
		fmt.Printf("%d items, %d at once: %s total, %.2fs an item\n", len(res), k, d.Round(100*time.Millisecond), d.Seconds()/float64(max(1, len(res))))
		return
	case "cull": // pick and reject photos from one day: Librarian cull YYYY-MM-DD
		ids, err := app.DB.ids(`SELECT id FROM files WHERE kind = 'photo' AND trashed = 0 AND missing = 0 AND day = ? ORDER BY taken`, fl.Arg(0))
		if err != nil {
			fail(err)
		}
		start := time.Now()
		p, r, err := app.Cull(ids, func() {})
		if err != nil {
			fail(err)
		}
		fmt.Printf("%d photos in %s: %d picks, %d rejects, %d neither\n", len(ids), time.Since(start).Round(time.Second), p, r, len(ids)-p-r)
		reasons, _ := app.DB.db.Query(`SELECT verdict, reason, COUNT(*) FROM shots JOIN files ON files.id = shots.file_id WHERE files.day = ? GROUP BY 1, 2 ORDER BY 3 DESC`, fl.Arg(0))
		for reasons.Next() {
			var v, why string
			var n int
			_ = reasons.Scan(&v, &why, &n)
			fmt.Printf("  %-7s %-40s %d\n", v, why, n)
		}
		reasons.Close()
		return
	case "shots": // measure photos and print the numbers: Librarian shots <day YYYY-MM-DD>
		ids, err := app.DB.ids(`SELECT id FROM files WHERE kind = 'photo' AND trashed = 0 AND missing = 0 AND day = ? ORDER BY taken`, fl.Arg(0))
		if err != nil {
			fail(err)
		}
		start := time.Now()
		n := 0
		if err := app.measureShots(ids, func() { n++ }); err != nil {
			fmt.Println("error:", err)
		}
		fmt.Printf("measured %d photos in %s\n", len(ids), time.Since(start).Round(time.Second))
		shots, _ := app.DB.loadShots(ids)
		fmt.Println("name\tsharp\tmean\tclipHi\tclipLo\taesthetic\tutility\tfaces\tfaceQ\teyesClosed\tminEye")
		for _, id := range ids {
			s := shots[id]
			if s == nil {
				continue
			}
			f, _ := app.DB.GetFile(id)
			v := s.Vision
			fmt.Printf("%s\t%.0f\t%.0f\t%.3f\t%.3f\t%.2f\t%v\t%d\t%.2f\t%d\t%.3f\n", f.Name, s.Sharp, s.Mean, s.ClipHi, s.ClipLo, v.Aesthetic, v.Utility, v.Faces, v.FaceQ, v.EyesClosed, v.MinEye)
		}
		return
	case "similar": // list near-duplicate groups: Librarian similar [bits]
		app.HashThumbs()
		n := similarBits
		if fl.NArg() > 0 {
			n, _ = strconv.Atoi(fl.Arg(0))
		}
		groups, err := app.SimilarGroups(n)
		if err != nil {
			fail(err)
		}
		items := 0
		for _, g := range groups {
			items += len(g)
			var names []string
			for _, id := range g {
				f, _ := app.DB.GetFile(id)
				names = append(names, f.Path)
			}
			fmt.Println(strings.Join(names, "  "))
		}
		fmt.Printf("%d groups, %d items (within %d bits)\n", len(groups), items, n)
		return
	case "sheet": // show which frames auto-tagging would send for videos: Librarian sheet a.mp4 ...
		for _, p := range fl.Args() {
			id, ok := app.DB.FileIDByPath(toRel(app.Library, p))
			if !ok {
				fmt.Println(p, "is not in the library")
				continue
			}
			f, _ := app.DB.GetFile(id)
			start := time.Now()
			ts := app.Media.sheetTimes(context.Background(), app.abs(f.Path), f.Duration)
			out, err := app.Media.EnsureSheet(context.Background(), app.abs(f.Path), f)
			fmt.Printf("%s (%.0fs): %d frames at %.1f in %s -> %s %v\n", f.Name, f.Duration, len(ts), ts, time.Since(start).Round(100*time.Millisecond), out, errText(err))
		}
		return
	case "zones": // re-zone camera videos timed in UTC: Librarian zones [apply]
		apply := fl.NArg() > 0 && fl.Arg(fl.NArg()-1) == "apply"
		ch, err := app.FixZones(!apply)
		if err != nil {
			fail(err)
		}
		how := map[string]int{}
		moved := 0
		for _, c := range ch {
			how[c.How]++
			if c.NewMonth {
				moved++
				fmt.Println("other month:", c.Path, c.From, "->", c.To)
			}
		}
		if os.Getenv("ZONES_ALL") != "" {
			for _, c := range ch {
				fmt.Println(c.Path, c.From, "->", c.To, c.How)
			}
		}
		fmt.Printf("%d to change %v, %d would be in another month; applied=%v\n", len(ch), how, moved, apply)
		return
	case "describe": // print what Librarian reads from files; changes nothing
		for _, p := range fl.Args() {
			st, err := os.Stat(p)
			if err != nil {
				fail(err)
			}
			r, method := app.describe(p, st, time.Local)
			fmt.Printf("%s\n  day %s (%s)  %dx%d  %s\n", p, r.Day, method, r.Width, r.Height, r.Meta)
		}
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
	if cmd == "import" && !*dry {
		cfg.LastSource = *source
		_ = cfg.save()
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

// programDir is the folder holding this program: next to Librarian.app, or
// the .exe's folder. Bundled tools live in its bin/ folder.
func programDir() string {
	if bundle != "" {
		return filepath.Dir(bundle)
	}
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return filepath.Dir(exe)
}

var errAlreadyRunning = errors.New("already running")

func serve(h *Host, lib string, port int, openBrowser bool) {
	ln, url, err := listen(port)
	if errors.Is(err, errAlreadyRunning) {
		fmt.Println("Librarian is already running at", url)
		if gui {
			// Another copy (e.g. started from a terminal) owns the port: show it in our window.
			sig := make(chan os.Signal, 1)
			signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
			runWindow(nil, url, sig, func() {})
		} else if openBrowser {
			openURL(url)
		}
		return
	}
	if err != nil {
		fail(err)
	}

	// Open the library given on the command line, else the last one used here.
	// With neither, the UI shows the welcome screen.
	if lib != "" {
		if err := h.Open(lib); err != nil {
			fail(err)
		}
	} else if h.cfg.Last != "" {
		if err := h.Open(h.cfg.Last); err != nil {
			log.Println("reopening last library:", err)
		}
	}

	srv := &http.Server{Handler: h.routes(webHandler()), ReadHeaderTimeout: 10 * time.Second}
	where := "no library open yet"
	if a := h.current(); a != nil {
		where = a.Library
	}
	if gui {
		log.Printf("running at %s, library: %s", url, where)
	} else {
		fmt.Printf("\n  Librarian is running at %s\n  Library: %s\n\n  Keep this window open while you use it. Close it or press Ctrl+C to quit.\n\n", url, where)
		if findTool(h.appDir, "ffmpeg") == "" {
			fmt.Println("  Warning: ffmpeg was not found, so thumbnails and previews are off.")
			if runtime.GOOS == "darwin" {
				fmt.Println("  Install it with: brew install ffmpeg")
			}
			fmt.Println()
		}
	}

	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Println("server:", err)
		}
	}()
	if openBrowser && !gui {
		go func() { time.Sleep(300 * time.Millisecond); openURL(url) }()
	}

	shutdown := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		h.Shutdown()
		log.Println("stopped")
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	phoneStart() // watch for phones and cameras plugged in over USB
	if gui {
		runWindow(h, url, sig, shutdown) // native window; quitting the app exits
		return
	}
	waitMain(sig)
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

func errText(err error) string {
	if err == nil {
		return ""
	}
	return " [error: " + err.Error() + "]"
}
