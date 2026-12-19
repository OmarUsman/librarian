package main

// Auto-tagging with Claude. Each photo is sent as its grid thumbnail and each
// video as one picture of six frames from across the clip, with its date,
// camera and location as text. Requests go through the Message Batches API
// (half price; usually done within the hour). Tags Claude adds are marked
// auto, so they can be told apart from (and never replace) the user's own.

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const (
	tagModel     = "claude-opus-5-5" // the default; the "tagmodel" setting can name another
	tagBatchSize = 500               // requests per batch
	tagDirectMax = 25                // this many or fewer go through the normal API (faster, full price)
)

// Prices per million tokens (input, output) on the normal API; batches cost half.
var tagPrices = map[string][2]float64{"claude-opus-5-5": {4, 20}, "claude-haiku-5-5": {0.10, 0.50}, localModel: {0, 0}}

func (a *App) tagModel() string {
	if m := a.DB.Setting("tagmodel"); m != "" {
		return m
	}
	return tagModel
}

var errNoKey = errors.New("no Anthropic API key: set ANTHROPIC_API_KEY, or put it in a .env file next to the app")

const autotagSchema = `
CREATE TABLE IF NOT EXISTS tag_batches (
  id      TEXT PRIMARY KEY,           -- Anthropic batch id
  created INTEGER NOT NULL,
  files   INTEGER NOT NULL            -- how many requests it holds
);`

// apiKey finds the Anthropic key: the environment first, then a .env file in
// the current folder, next to the app, or in the source folder beside it.
func apiKey(appDir string) string {
	if k := strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")); k != "" {
		return k
	}
	wd, _ := os.Getwd()
	for _, dir := range []string{wd, appDir, filepath.Join(appDir, "src")} {
		f, err := os.Open(filepath.Join(dir, ".env"))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(sc.Text()), "export "))
			if v, ok := strings.CutPrefix(line, "ANTHROPIC_API_KEY="); ok {
				f.Close()
				return strings.Trim(strings.TrimSpace(v), `"'`)
			}
		}
		f.Close()
	}
	return ""
}

func (a *App) claude() (anthropic.Client, error) {
	k := apiKey(a.AppDir)
	if k == "" {
		return anthropic.Client{}, errNoKey
	}
	return anthropic.NewClient(option.WithAPIKey(k)), nil
}

// TagStatus is what the app shows about auto-tagging.
type TagStatus struct {
	HasKey  bool        `json:"has_key"`
	Untaged int         `json:"untagged"` // items never sent
	Tagged  int         `json:"tagged"`
	Pending int         `json:"pending"` // items in batches still running
	Batches int         `json:"batches"`
	Auto    bool        `json:"auto"` // tag new imports automatically
	Model   string      `json:"model"`
	Local   LocalStatus `json:"local"`
}

func (a *App) TagStatus() TagStatus {
	s := TagStatus{HasKey: apiKey(a.AppDir) != "", Model: a.tagModel(), Auto: a.DB.Setting("autotag") == "1", Local: a.localStatus()}
	_ = a.DB.db.QueryRow(`SELECT COUNT(*) FROM files WHERE tagged = 0 AND trashed = 0 AND missing = 0 AND kind IN ('photo','video')`).Scan(&s.Untaged)
	for id := range a.DB.liveClips() { // a Live Photo's motion isn't tagged on its own
		var tagged int
		if a.DB.db.QueryRow(`SELECT tagged FROM files WHERE id = ? AND trashed = 0`, id).Scan(&tagged) == nil && tagged == 0 {
			s.Untaged--
		}
	}
	_ = a.DB.db.QueryRow(`SELECT COUNT(*) FROM files WHERE tagged > 0`).Scan(&s.Tagged)
	_ = a.DB.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(files),0) FROM tag_batches`).Scan(&s.Batches, &s.Pending)
	return s
}

const tagPrompt = `You tag photos and videos in a personal travel and vlog library so they can be found by search later.

For the image you get (a photo, or for a video one frame from each of its distinct scenes), return 3 to 8 tags for what it is about, the way someone would search for it later:
- the main subject and what is happening: the place or setting, the activity, the main things in focus (e.g. "street", "airport", "beach", "skyline", "warehouse", "food", "car", "selfie", "group", "night")
- not things that merely happen to be in the frame: windows, walls, doors, floors, ceilings, lights, chairs, bags, poles, trees in the background, or a passer-by. Tag an object only if the shot is about it or it stands out (a shopping cart being pushed, a dish being eaten, a landmark)
- the city and country if the location given makes them clear, or a well-known landmark you can actually see
- "selfie", "group" or "portrait" when people are the subject; never names or guesses about who someone is
- for screenshots, documents or receipts, say so ("screenshot", "document", "receipt")

Tags are lowercase, short (1 to 3 words), singular, with no "#". Prefer a tag from the existing list when one fits, so the library stays consistent. Only tag what you can see or what the details say; no feelings or guesses.`

type tagOut struct {
	Tags []string `json:"tags"`
}

var tagFormat = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"tags": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
	},
	"required":             []string{"tags"},
	"additionalProperties": false,
}

// tagContext is the text sent with each picture.
func tagContext(f *FileRow, meta Meta) string {
	var b strings.Builder
	if f.Kind == "video" {
		fmt.Fprintf(&b, "Video, %.0f seconds. The picture shows its distinct scenes in order, left to right then top to bottom.\n", f.Duration)
	} else {
		b.WriteString("Photo.\n")
	}
	if f.Taken != "" {
		fmt.Fprintf(&b, "Taken: %s\n", f.Taken)
	}
	if meta.Make != "" || meta.Model != "" {
		fmt.Fprintf(&b, "Camera: %s %s\n", meta.Make, meta.Model)
	}
	if meta.Lens != "" {
		fmt.Fprintf(&b, "Lens: %s\n", meta.Lens)
	}
	switch {
	case meta.Lat != nil && meta.Lon != nil:
		fmt.Fprintf(&b, "Location: %.4f, %.4f\n", *meta.Lat, *meta.Lon)
	case meta.ALat != nil && meta.ALon != nil:
		fmt.Fprintf(&b, "Approximate location: %.3f, %.3f\n", *meta.ALat, *meta.ALon)
	}
	return b.String()
}

// tagPicture returns the JPEG sent for a file: the thumbnail, or a 3x2 sheet of video frames.
func (a *App) tagPicture(f *FileRow) ([]byte, error) {
	src := a.abs(f.Path)
	var p string
	var err error
	if f.Kind == "video" {
		p, err = a.Media.EnsureSheet(a.tagContext(), src, f)
	} else {
		p, err = a.Media.EnsureThumb(src, f)
	}
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}

// StartAutoTag sends every untagged item (up to limit; 0 means all) to Claude
// in batches, then follows them in the background.
// StartAutoTag tags untagged items (at most limit; 0 = all), or exactly the
// given ids, tagged before or not; new tags then replace Claude's old ones.
func (a *App) StartAutoTag(limit int, only []int64) (int, error) {
	model := a.tagModel()
	local := isLocalModel(model)
	var client anthropic.Client
	if !local {
		var err error
		if client, err = a.claude(); err != nil {
			return 0, err
		}
	}
	label := "Preparing pictures for Claude"
	if local {
		label = "Tagging on this computer"
	}
	if !a.Jobs.Start("autotag", label) {
		return 0, errBusy
	}
	a.tagStop.Store(false)
	a.tagMu.Lock()
	a.tagCtx, a.tagCancel = context.WithCancel(context.Background())
	a.tagMu.Unlock()
	q := `SELECT id FROM files WHERE tagged = 0 AND trashed = 0 AND missing = 0 AND kind IN ('photo','video') ORDER BY taken DESC`
	if limit > 0 {
		q += fmt.Sprintf(" LIMIT %d", limit)
	}
	ids, err := a.DB.ids(q)
	if len(only) > 0 {
		ids, err = only, nil
	}
	if clips := a.DB.liveClips(); len(clips) > 0 {
		keep := ids[:0:0]
		for _, id := range ids {
			if !clips[id] {
				keep = append(keep, id)
			}
		}
		ids = keep
	}
	if err != nil || len(ids) == 0 {
		a.Jobs.Finish("autotag", nil, err)
		return 0, err
	}
	go func() {
		if local {
			n, err := a.tagLocal(ids)
			a.Jobs.Finish("autotag", map[string]int{"tagged": n}, err)
			return
		}
		if len(ids) <= tagDirectMax {
			res, err := a.tagDirect(client, model, ids, true)
			a.Jobs.Finish("autotag", map[string]int{"tagged": len(res)}, err)
			return
		}
		n, err := a.submitTagBatches(client, ids)
		a.Jobs.Finish("autotag", map[string]int{"sent": n}, err)
		if err != nil {
			log.Println("auto-tag:", err)
		}
		if !a.tagStop.Load() {
			a.followTagBatches()
		}
	}()
	return len(ids), nil
}

// tagRequest is one item ready to send.
type tagRequest struct {
	id           int64
	name         string
	kind         string
	meta         Meta
	system, text string
	pic          string // base64 JPEG
}

func (a *App) tagSystem() string {
	system := tagPrompt
	if vocab := a.DB.topTags(300); len(vocab) > 0 {
		system += "\n\nExisting tags: " + strings.Join(vocab, ", ")
	}
	return system
}

func (a *App) prepareTag(id int64, system string) (*tagRequest, error) {
	f, err := a.DB.GetFile(id)
	if err != nil {
		return nil, err
	}
	_ = a.DB.db.QueryRow(`SELECT meta FROM files WHERE id = ?`, id).Scan(&f.Meta)
	pic, err := a.tagPicture(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.Path, err)
	}
	var meta Meta
	_ = json.Unmarshal([]byte(f.Meta), &meta)
	return &tagRequest{id: id, name: f.Name, kind: f.Kind, meta: meta, system: system, text: tagContext(f, meta), pic: base64.StdEncoding.EncodeToString(pic)}, nil
}

// TagResult is what one direct call returned.
type TagResult struct {
	ID      int64
	Name    string
	Tags    []string
	In, Out int64 // tokens
	Err     error
}

// tagDirect tags items with the normal Messages API, four at a time. With save,
// the tags are stored; without, they are only returned (for comparing models).
func (a *App) tagDirect(client anthropic.Client, model string, ids []int64, save bool) ([]TagResult, error) {
	a.Jobs.SetTotal("autotag", len(ids))
	system := a.tagSystem()
	out := make([]TagResult, len(ids))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem; a.Jobs.Inc("autotag") }()
			r := &out[i]
			r.ID = id
			req, err := a.prepareTag(id, system)
			if err != nil {
				r.Err = err
				return
			}
			r.Name = req.name
			params := anthropic.BetaMessageNewParams{
				Model:     model,
				MaxTokens: 4000,
				System:    []anthropic.BetaTextBlockParam{{Text: req.system}},
				OutputConfig: anthropic.BetaOutputConfigParam{
					Effort: anthropic.BetaOutputConfigEffortLow,
					Format: anthropic.BetaJSONOutputFormatParam{Schema: tagFormat},
				},
				Messages: []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(
					anthropic.NewBetaImageBlock(anthropic.BetaBase64ImageSourceParam{Data: req.pic, MediaType: "image/jpeg"}),
					anthropic.NewBetaTextBlock(req.text),
				)},
			}
			if model != "claude-haiku-5-5" { // Haiku has no server-side fallback
				params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
				params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
			}
			msg, err := client.Beta.Messages.New(context.Background(), params)
			if err != nil {
				r.Err = err
				return
			}
			r.In, r.Out = msg.Usage.InputTokens, msg.Usage.OutputTokens
			if msg.StopReason == anthropic.BetaStopReasonRefusal || msg.StopReason == anthropic.BetaStopReasonMaxTokens {
				r.Err = fmt.Errorf("stopped: %s", msg.StopReason)
				if save {
					_ = a.DB.markTagged(id, -time.Now().Unix())
				}
				return
			}
			var t tagOut
			for _, block := range msg.Content {
				if tb, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
					_ = json.Unmarshal([]byte(tb.Text), &t)
				}
			}
			r.Tags = cleanTags(t.Tags)
			if save {
				if err := a.DB.addAutoTags(id, r.Tags); err != nil {
					r.Err = err
					return
				}
				_ = a.DB.markTagged(id, time.Now().Unix())
			}
		}()
	}
	wg.Wait()
	var firstErr error
	for _, r := range out {
		if r.Err != nil {
			log.Printf("auto-tag %d: %v", r.ID, r.Err)
			if firstErr == nil {
				firstErr = r.Err
			}
		}
	}
	return out, firstErr
}

// TagCost is the normal-API price of a run in dollars.
func TagCost(model string, in, out int64) float64 {
	p := tagPrices[model]
	return (float64(in)*p[0] + float64(out)*p[1]) / 1e6
}

func (a *App) submitTagBatches(client anthropic.Client, ids []int64) (int, error) {
	a.Jobs.SetTotal("autotag", len(ids))
	system := a.tagSystem()
	model := a.tagModel()
	sent := 0
	var reqs []anthropic.MessageBatchNewParamsRequest
	flush := func() error {
		if len(reqs) == 0 || a.tagStop.Load() {
			return nil
		}
		b, err := client.Messages.Batches.New(context.Background(), anthropic.MessageBatchNewParams{Requests: reqs})
		if err != nil {
			return err
		}
		if _, err := a.DB.db.Exec(`INSERT INTO tag_batches(id, created, files) VALUES(?, ?, ?)`, b.ID, time.Now().Unix(), len(reqs)); err != nil {
			return err
		}
		sent += len(reqs)
		reqs = nil
		return nil
	}
	// pictures are made four at a time (video frame scans take a few seconds each)
	prepared := make([]*tagRequest, len(ids))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, id := range ids {
		if a.stop.Load() || a.tagStop.Load() {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; a.Jobs.Inc("autotag"); wg.Done() }()
			req, err := a.prepareTag(id, system)
			if err != nil {
				log.Println("auto-tag:", err)
				return
			}
			prepared[i] = req
		}()
	}
	wg.Wait()
	for _, req := range prepared {
		if req == nil {
			continue
		}
		reqs = append(reqs, anthropic.MessageBatchNewParamsRequest{
			CustomID: fmt.Sprintf("f%d", req.id),
			Params: anthropic.MessageBatchNewParamsRequestParams{
				Model:     model,
				MaxTokens: 4000,
				System:    []anthropic.TextBlockParam{{Text: req.system}},
				OutputConfig: anthropic.OutputConfigParam{
					Effort: anthropic.OutputConfigEffortLow,
					Format: anthropic.JSONOutputFormatParam{Schema: tagFormat},
				},
				Messages: []anthropic.MessageParam{anthropic.NewUserMessage(
					anthropic.NewImageBlockBase64("image/jpeg", req.pic),
					anthropic.NewTextBlock(req.text),
				)},
			},
		})
		if len(reqs) >= tagBatchSize {
			if err := flush(); err != nil {
				return sent, err
			}
		}
	}
	return sent, flush()
}

// followTagBatches polls open batches until they end and saves their tags.
// It runs after a submit and when a library opens, and stops with the library.
func (a *App) followTagBatches() {
	a.tagMu.Lock()
	if a.tagFollowing {
		a.tagMu.Unlock()
		return
	}
	a.tagFollowing = true
	a.tagMu.Unlock()
	defer func() { a.tagMu.Lock(); a.tagFollowing = false; a.tagMu.Unlock() }()

	client, err := a.claude()
	if err != nil {
		return
	}
	for !a.stop.Load() {
		ids, err := a.DB.strings(`SELECT id FROM tag_batches ORDER BY created`)
		if err != nil || len(ids) == 0 {
			return
		}
		for _, id := range ids {
			b, err := client.Messages.Batches.Get(context.Background(), id, anthropic.MessageBatchGetParams{})
			if err != nil {
				log.Println("auto-tag batch:", err)
				continue
			}
			if b.ProcessingStatus != anthropic.MessageBatchProcessingStatusEnded {
				continue
			}
			if err := a.saveTagResults(client, id); err != nil {
				log.Println("auto-tag results:", err)
				continue
			}
			_, _ = a.DB.db.Exec(`DELETE FROM tag_batches WHERE id = ?`, id)
		}
		for i := 0; i < 30 && !a.stop.Load(); i++ {
			time.Sleep(time.Second)
		}
	}
}

// tagContext is cancelled when the user stops auto-tagging.
func (a *App) tagContext() context.Context {
	a.tagMu.Lock()
	defer a.tagMu.Unlock()
	if a.tagCtx == nil {
		return context.Background()
	}
	return a.tagCtx
}

// CancelAutoTag stops a run that is still preparing pictures and cancels
// batches already sent. Anthropic still returns (and bills) the items a
// batch finished before the cancel; their tags are saved, the rest stay
// untagged.
func (a *App) CancelAutoTag() error {
	a.tagStop.Store(true)
	a.tagMu.Lock()
	if a.tagCancel != nil {
		a.tagCancel() // interrupts frame scans in progress
	}
	a.tagMu.Unlock()
	ids, err := a.DB.strings(`SELECT id FROM tag_batches`)
	if err != nil || len(ids) == 0 {
		return err
	}
	client, err := a.claude()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := client.Messages.Batches.Cancel(context.Background(), id, anthropic.MessageBatchCancelParams{}); err != nil {
			log.Println("auto-tag cancel:", err)
		}
	}
	go a.followTagBatches() // collects what finished once each batch ends
	return nil
}

func (a *App) saveTagResults(client anthropic.Client, batchID string) error {
	stream := client.Messages.Batches.ResultsStreaming(context.Background(), batchID, anthropic.MessageBatchResultsParams{})
	defer stream.Close()
	now := time.Now().Unix()
	for stream.Next() {
		res := stream.Current()
		var id int64
		if _, err := fmt.Sscanf(res.CustomID, "f%d", &id); err != nil {
			continue
		}
		switch r := res.Result.AsAny().(type) {
		case anthropic.MessageBatchSucceededResult:
			if r.Message.StopReason == anthropic.StopReasonRefusal || r.Message.StopReason == anthropic.StopReasonMaxTokens {
				_ = a.DB.markTagged(id, -now) // not tagged; don't send again automatically
				continue
			}
			var out tagOut
			for _, block := range r.Message.Content {
				if t, ok := block.AsAny().(anthropic.TextBlock); ok {
					_ = json.Unmarshal([]byte(t.Text), &out)
				}
			}
			if err := a.DB.addAutoTags(id, cleanTags(out.Tags)); err != nil {
				return err
			}
			_ = a.DB.markTagged(id, now)
		case anthropic.MessageBatchErroredResult, anthropic.MessageBatchExpiredResult, anthropic.MessageBatchCanceledResult:
			// left untagged, so the next run sends it again
		}
	}
	return stream.Err()
}

func cleanTags(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range in {
		t = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(t, "#")))
		if t == "" || len(t) > 40 || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
		if len(out) == 12 {
			break
		}
	}
	return out
}
