package main

// Auto-tagging on this computer, free and offline, with a small vision model
// (Qwen 3.5 4B) run by Ollama (https://ollama.com). Librarian sends the same
// picture and instructions it would send Claude to Ollama on localhost; nothing
// leaves the machine. Ollama is started when needed if it is installed but not
// running, and the model can be downloaded from the Auto-Tag sheet.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// localModel is the on-device model offered in the Auto-Tag sheet.
const localModel = "qwen3.5:4b"

func isLocalModel(m string) bool { return m == localModel }

func ollamaURL() string {
	if h := os.Getenv("OLLAMA_HOST"); h != "" {
		if !strings.HasPrefix(h, "http") {
			h = "http://" + h
		}
		return strings.TrimRight(h, "/")
	}
	return "http://127.0.0.1:11434"
}

// ollamaBinary finds the ollama program, if it is installed.
func ollamaBinary() string {
	if p, err := exec.LookPath("ollama"); err == nil {
		return p
	}
	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		candidates = []string{"/opt/homebrew/bin/ollama", "/usr/local/bin/ollama", "/Applications/Ollama.app/Contents/Resources/ollama"}
	case "windows":
		candidates = []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Ollama", "ollama.exe")}
	default:
		candidates = []string{"/usr/local/bin/ollama", "/usr/bin/ollama"}
	}
	for _, c := range candidates {
		if fileExists(c) {
			return c
		}
	}
	return ""
}

var ollamaClient = &http.Client{Timeout: 10 * time.Minute}

func ollamaUp() bool {
	c := http.Client{Timeout: 2 * time.Second}
	r, err := c.Get(ollamaURL() + "/api/version")
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.StatusCode == 200
}

var (
	ollamaMu   sync.Mutex
	ollamaProc *exec.Cmd // an `ollama serve` Librarian started, stopped when it quits
)

// ensureOllama makes sure Ollama answers, starting it if it is installed.
func ensureOllama() error {
	if ollamaUp() {
		return nil
	}
	bin := ollamaBinary()
	if bin == "" {
		return errors.New("Ollama isn't installed. Get it from ollama.com, then try again")
	}
	ollamaMu.Lock()
	if ollamaProc == nil {
		cmd := exec.Command(bin, "serve")
		// let Ollama answer several of our requests side by side
		cmd.Env = append(os.Environ(), fmt.Sprintf("OLLAMA_NUM_PARALLEL=%d", localParallel+2), "OLLAMA_FLASH_ATTENTION=1")
		hideWindow(cmd)
		if err := cmd.Start(); err != nil {
			ollamaMu.Unlock()
			return fmt.Errorf("couldn't start Ollama: %w", err)
		}
		ollamaProc = cmd
		go func() { _ = cmd.Wait(); ollamaMu.Lock(); ollamaProc = nil; ollamaMu.Unlock() }()
		log.Println("local tagging: started ollama serve")
	}
	ollamaMu.Unlock()
	for i := 0; i < 40; i++ {
		if ollamaUp() {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("Ollama didn't start")
}

// stopOllama stops an Ollama that Librarian started itself.
func stopOllama() {
	ollamaMu.Lock()
	defer ollamaMu.Unlock()
	if ollamaProc != nil && ollamaProc.Process != nil {
		_ = ollamaProc.Process.Kill()
	}
}

// LocalStatus is shown in the Auto-Tag sheet.
type LocalStatus struct {
	Installed bool   `json:"installed"` // the ollama program was found or answers
	Running   bool   `json:"running"`
	Model     bool   `json:"model"` // the model is downloaded
	Pulling   bool   `json:"pulling"`
	Name      string `json:"name"`
}

func (a *App) localStatus() LocalStatus {
	s := LocalStatus{Name: localModel, Running: ollamaUp()}
	s.Installed = s.Running || ollamaBinary() != ""
	// with the local model picked, start Ollama now so the sheet can ask it
	if !s.Running && s.Installed && isLocalModel(a.tagModel()) && ensureOllama() == nil {
		s.Running = true
	}
	if s.Running {
		s.Model = ollamaHas(localModel)
	} else {
		s.Model = modelOnDisk(localModel)
	}
	if j, ok := a.Jobs.Get("pull"); ok {
		s.Pulling = j.Running
	}
	return s
}

// modelOnDisk checks Ollama's model folder, for when Ollama isn't running.
func modelOnDisk(model string) bool {
	dir := os.Getenv("OLLAMA_MODELS")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".ollama", "models")
	}
	name, tag, _ := strings.Cut(model, ":")
	if tag == "" {
		tag = "latest"
	}
	return fileExists(filepath.Join(dir, "manifests", "registry.ollama.ai", "library", name, tag))
}

func ollamaHas(model string) bool {
	body, _ := json.Marshal(map[string]string{"model": model})
	r, err := http.Post(ollamaURL()+"/api/show", "application/json", bytes.NewReader(body))
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.StatusCode == 200
}

// StartPull downloads the local model in the background.
func (a *App) StartPull() error {
	if err := ensureOllama(); err != nil {
		return err
	}
	if !a.Jobs.Start("pull", "Downloading the local model") {
		return errBusy
	}
	go func() {
		err := pullModel(localModel, func(done, total int64) {
			if total > 0 {
				a.Jobs.SetTotal("pull", int(total>>20))
				a.Jobs.SetDone("pull", int(done>>20))
			}
		})
		a.Jobs.Finish("pull", nil, err)
	}()
	return nil
}

func pullModel(model string, progress func(done, total int64)) error {
	body, _ := json.Marshal(map[string]any{"model": model, "stream": true})
	r, err := (&http.Client{}).Post(ollamaURL()+"/api/pull", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer r.Body.Close()
	sc := bufio.NewScanner(r.Body)
	for sc.Scan() {
		var m struct {
			Status    string `json:"status"`
			Error     string `json:"error"`
			Total     int64  `json:"total"`
			Completed int64  `json:"completed"`
		}
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		if m.Error != "" {
			return errors.New(m.Error)
		}
		if m.Total > 0 {
			progress(m.Completed, m.Total)
		}
	}
	return sc.Err()
}

// localParallel is how many items go to the local model at once. Ollama
// answers them side by side, and pictures for the next items are prepared
// while the model works, so the GPU is never left waiting for ffmpeg.
// On an M5 MacBook: 1 at once 4.0 s an item, 4 1.26 s, 6 1.08 s, and no
// faster at 8, 12 or 16 (the GPU is full and requests just queue).
var localParallel = 6

// tagLocal tags items with the local model and saves the tags.
func (a *App) tagLocal(ids []int64) (int, error) {
	res, err := a.tagLocalRun(ids, localParallel, true)
	return len(res), err
}

// tagLocalRun tags ids with `workers` items in flight; save=false only reports.
func (a *App) tagLocalRun(ids []int64, workers int, save bool) (map[int64][]string, error) {
	if err := ensureOllama(); err != nil {
		return nil, err
	}
	if !ollamaHas(localModel) {
		return nil, fmt.Errorf("the local model isn't downloaded yet: click Download in the Auto-Tag sheet")
	}
	if save {
		a.Jobs.SetTotal("autotag", len(ids))
	}
	// small models copy whatever list they're shown, so the local model gets
	// no list of existing tags, and a reminder of what the common ones mean
	system := tagPrompt + localTagNote
	ctx := a.tagContext()
	var (
		mu       sync.Mutex
		out      = map[int64][]string{}
		firstErr error
		wg       sync.WaitGroup
	)
	work := make(chan int64)
	for w := 0; w < max(1, workers); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range work {
				req, err := a.prepareTag(id, system)
				var tags []string
				if err == nil {
					tags, err = ollamaTags(ctx, localModel, req)
				}
				if err == nil {
					tags = localFilter(cleanTags(tags), req.kind, req.meta)
					if save {
						if err = a.DB.addAutoTags(id, tags); err == nil {
							err = a.DB.markTagged(id, time.Now().Unix())
						}
					}
				}
				mu.Lock()
				if err == nil {
					out[id] = tags
				} else if firstErr == nil && ctx.Err() == nil {
					firstErr = err
					log.Println("local tagging:", err)
				}
				mu.Unlock()
				if save {
					a.Jobs.Inc("autotag")
				}
			}
		}()
	}
	for _, id := range ids {
		if a.stop.Load() || a.tagStop.Load() || ctx.Err() != nil {
			break
		}
		work <- id
	}
	close(work)
	wg.Wait()
	if len(out) > 0 {
		firstErr = nil // some items failing shouldn't hide that the rest worked
	}
	return out, firstErr
}

const localTagNote = `

Be literal and only tag what you can clearly see. Rules:
- Never use these words: man, woman, person, people, boy, girl, guy, face, daytime, day, outdoor, outdoors, indoor, indoors, photo, picture, image, scene, view.
- "selfie" only when the person in the picture is clearly holding the camera themselves: an arm reaching toward the lens, the face very close, or the Lens line says front camera. A photo of someone taken by another person is never a selfie.
- Don't tag how many people there are ("group", "crowd"); tag what they are doing or where they are.
- "night" only for outdoor shots where a dark sky shows it.
- One or two words per tag. Name the kind of place or thing only when it is obvious; otherwise use a broader word ("building", "street").
- Fewer, correct tags are better than many guesses: 3 to 6 tags.`

// localBanned are words the small model overuses; they are dropped whatever it says.
var localBanned = map[string]bool{"man": true, "men": true, "woman": true, "women": true, "person": true, "people": true,
	"boy": true, "girl": true, "guy": true, "face": true, "daytime": true, "day": true, "outdoor": true, "outdoors": true,
	"indoor": true, "indoors": true, "group": true, "photo": true, "picture": true, "image": true, "scene": true, "view": true, "vlog": true, "phone": true, "passenger": true, "smile": true, "smiling": true}

// localFilter drops banned and long tags, and "selfie" on photos that the
// lens says weren't taken with a front camera.
func localFilter(tags []string, kind string, meta Meta) []string {
	lens := strings.ToLower(meta.Lens + " " + meta.Make + " " + meta.Model)
	var out []string
	for _, t := range tags {
		words := strings.Fields(t)
		if len(words) == 0 || len(words) > 2 {
			continue
		}
		bad := false
		for _, w := range words {
			if localBanned[w] {
				bad = true
			}
		}
		if bad {
			continue
		}
		if t == "selfie" && kind == "photo" && !strings.Contains(lens, "front") && lens != "  " {
			continue
		}
		out = append(out, t)
	}
	return out
}

func ollamaTags(ctx context.Context, model string, req *tagRequest) ([]string, error) {
	body, _ := json.Marshal(map[string]any{
		"model": model, "stream": false, "think": false, "format": tagFormat,
		"options": map[string]any{"temperature": 0, "num_ctx": 8192},
		"messages": []map[string]any{
			{"role": "system", "content": req.system},
			{"role": "user", "content": req.text, "images": []string{req.pic}},
		},
	})
	hreq, err := http.NewRequestWithContext(ctx, "POST", ollamaURL()+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	hreq.Header.Set("Content-Type", "application/json")
	r, err := ollamaClient.Do(hreq)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	var out struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(r.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Error != "" {
		return nil, errors.New(out.Error)
	}
	var t tagOut
	if err := json.Unmarshal([]byte(out.Message.Content), &t); err != nil {
		return nil, fmt.Errorf("unreadable answer from the local model")
	}
	return t.Tags, nil
}
