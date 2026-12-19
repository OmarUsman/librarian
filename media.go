package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	thumbSize   = 480  // short edge of grid thumbnails
	previewEdge = 2560 // long edge of HEIC/RAW photo previews
	videoEdge   = 1280 // long edge of converted video previews
)

var errNoFFmpeg = errors.New("ffmpeg not found")

type Probe struct {
	Duration       float64
	Width, Height  int
	VCodec, PixFmt string
	ACodec         string
	Rotation       int
	Created        time.Time // container creation_time (UTC)
	AppleCreation  string    // iPhone local time with offset, e.g. 2026-07-19T11:41:09-0400
	Meta           Meta      // location, camera and stream details, for the info panel
	Brand          string    // container major_brand, e.g. XAVC on Sony cameras
}

type Media struct {
	ffmpeg, ffprobe  string
	thumbDir, prvDir string
	sem              chan struct{} // limits concurrent thumbnail/photo jobs
	heavy            chan struct{} // one video conversion at a time

	interactive atomic.Int32 // thumbnail requests from the UI in progress; background work yields to them

	mu       sync.Mutex
	inflight map[string]*flight
	progress map[string]float64 // video conversions running, 0..1
	failed   map[string]string
}

type flight struct {
	done chan struct{}
	err  error
}

func NewMedia(appDir, dataDir string) *Media {
	n := runtime.NumCPU() / 2
	if n < 2 {
		n = 2
	}
	if n > 6 {
		n = 6
	}
	return &Media{
		ffmpeg:   findTool(appDir, "ffmpeg"),
		ffprobe:  findTool(appDir, "ffprobe"),
		thumbDir: filepath.Join(dataDir, "thumbs"),
		prvDir:   filepath.Join(dataDir, "previews"),
		sem:      make(chan struct{}, n),
		heavy:    make(chan struct{}, 1),
		inflight: map[string]*flight{},
		progress: map[string]float64{},
		failed:   map[string]string{},
	}
}

func (m *Media) Available() bool { return m.ffmpeg != "" && m.ffprobe != "" }

// findTool looks in Librarian/bin/<os>/ first (bundled), then PATH and Homebrew.
func findTool(appDir, name string) string {
	exe, sub := name, runtime.GOOS
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if runtime.GOOS == "darwin" {
		sub = "mac"
	}
	cands := []string{filepath.Join(appDir, "bin", sub, exe)}
	if p, err := exec.LookPath(exe); err == nil {
		cands = append(cands, p)
	}
	if runtime.GOOS == "darwin" {
		cands = append(cands, "/opt/homebrew/bin/"+exe, "/usr/local/bin/"+exe)
	}
	for _, c := range cands {
		if fileExists(c) {
			return c
		}
	}
	return ""
}

// once runs fn for key unless it is already running, in which case it waits for that run.
func (m *Media) once(key string, fn func() error) error {
	m.mu.Lock()
	if f, ok := m.inflight[key]; ok {
		m.mu.Unlock()
		<-f.done
		return f.err
	}
	f := &flight{done: make(chan struct{})}
	m.inflight[key] = f
	m.mu.Unlock()
	f.err = fn()
	m.mu.Lock()
	delete(m.inflight, key)
	m.mu.Unlock()
	close(f.done)
	return f.err
}

func (m *Media) run(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, m.ffmpeg, args...)
	hideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg: %v: %s", err, lastLine(stderr.String()))
	}
	return nil
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

func (m *Media) Probe(path string) (*Probe, error) {
	if m.ffprobe == "" {
		return nil, errNoFFmpeg
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.ffprobe, "-v", "quiet", "-print_format", "json", "-show_format", "-show_streams", path)
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var j struct {
		Streams []struct {
			CodecType   string            `json:"codec_type"`
			CodecName   string            `json:"codec_name"`
			FrameRate   string            `json:"avg_frame_rate"`
			RFrameRate  string            `json:"r_frame_rate"`
			BitRate     string            `json:"bit_rate"`
			Transfer    string            `json:"color_transfer"`
			Bits        string            `json:"bits_per_raw_sample"`
			SampleRate  string            `json:"sample_rate"`
			Channels    int               `json:"channels"`
			Layout      string            `json:"channel_layout"`
			Width       int               `json:"width"`
			Height      int               `json:"height"`
			PixFmt      string            `json:"pix_fmt"`
			Tags        map[string]string `json:"tags"`
			Disposition map[string]int    `json:"disposition"`
			SideData    []struct {
				Type     string  `json:"side_data_type"`
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration string            `json:"duration"`
			BitRate  string            `json:"bit_rate"`
			Tags     map[string]string `json:"tags"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &j); err != nil {
		return nil, err
	}
	p := &Probe{}
	p.Duration, _ = strconv.ParseFloat(j.Format.Duration, 64)
	for _, s := range j.Streams {
		switch {
		case s.CodecType == "video" && p.VCodec == "" && s.Disposition["attached_pic"] == 0:
			p.VCodec, p.PixFmt, p.Width, p.Height = s.CodecName, s.PixFmt, s.Width, s.Height
			if r, ok := s.Tags["rotate"]; ok {
				p.Rotation, _ = strconv.Atoi(r)
			}
			for _, sd := range s.SideData {
				if sd.Rotation != 0 {
					p.Rotation = int(sd.Rotation)
				}
				if strings.Contains(sd.Type, "DOVI") {
					p.Meta.Color = "Dolby Vision"
				}
			}
			fps := fraction(s.FrameRate)
			if fps <= 0 || fps > 1000 {
				fps = fraction(s.RFrameRate)
			}
			if fps > 0 && fps < 1000 {
				p.Meta.FPS = round(fps, 2)
			}
			p.Meta.Bitrate, _ = strconv.ParseInt(s.BitRate, 10, 64)
			if p.Meta.Color == "" {
				switch s.Transfer {
				case "arib-std-b67":
					p.Meta.Color = "HDR (HLG)"
				case "smpte2084":
					p.Meta.Color = "HDR10"
				}
			}
			p.Meta.Bits, _ = strconv.Atoi(s.Bits)
			if p.Meta.Bits == 0 {
				switch {
				case strings.Contains(s.PixFmt, "10"):
					p.Meta.Bits = 10
				case strings.Contains(s.PixFmt, "12"):
					p.Meta.Bits = 12
				case s.PixFmt != "":
					p.Meta.Bits = 8
				}
			}
			if r := ((p.Rotation % 360) + 360) % 360; r == 90 || r == 270 {
				p.Width, p.Height = p.Height, p.Width
			}
		case s.CodecType == "audio" && p.ACodec == "":
			p.ACodec = s.CodecName
			var parts []string
			if hz, _ := strconv.Atoi(s.SampleRate); hz > 0 {
				parts = append(parts, strconv.FormatFloat(float64(hz)/1000, 'f', -1, 64)+" kHz")
			}
			switch {
			case s.Layout != "":
				parts = append(parts, s.Layout)
			case s.Channels == 1:
				parts = append(parts, "mono")
			case s.Channels == 2:
				parts = append(parts, "stereo")
			case s.Channels > 2:
				parts = append(parts, strconv.Itoa(s.Channels)+" channels")
			}
			p.Meta.Audio = strings.Join(parts, " · ")
		}
	}
	if p.Meta.Bitrate == 0 {
		p.Meta.Bitrate, _ = strconv.ParseInt(j.Format.BitRate, 10, 64)
	}
	for k, v := range j.Format.Tags {
		switch strings.ToLower(k) {
		case "com.apple.quicktime.location.iso6709", "location", "location-eng":
			if lat, lon, alt, ok := parseISO6709(v); ok && p.Meta.Lat == nil {
				p.Meta.SetGPS(lat, lon, alt)
			}
		case "com.apple.quicktime.make", "make":
			p.Meta.Make = strings.TrimSpace(v)
		case "com.apple.quicktime.model", "model":
			p.Meta.Model = strings.TrimSpace(v)
		case "com.apple.quicktime.software":
			p.Meta.Software = strings.TrimSpace(v)
		case "major_brand":
			p.Brand = v
		case "com.apple.quicktime.creationdate":
			p.AppleCreation = v
		case "creation_time":
			if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
				p.Created = t
			}
		}
	}
	return p, nil
}

// cacheKey changes whenever the file's path, size or mtime changes.
func cacheKey(f *FileRow) string {
	h := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%d", f.Path, f.Size, f.Mtime)))
	return hex.EncodeToString(h[:])[:24]
}

func (m *Media) ThumbPath(f *FileRow) string {
	k := cacheKey(f)
	return filepath.Join(m.thumbDir, k[:2], k+".jpg")
}

func (m *Media) previewPath(f *FileRow, ext string) string {
	k := cacheKey(f)
	return filepath.Join(m.prvDir, k[:2], k+ext)
}

// orientFilter turns EXIF orientation into ffmpeg filters (JPEGs are decoded with -noautorotate).
func orientFilter(o int) string {
	switch o {
	case 2:
		return "hflip,"
	case 3:
		return "hflip,vflip,"
	case 4:
		return "vflip,"
	case 5:
		return "transpose=0,"
	case 6:
		return "transpose=1,"
	case 7:
		return "transpose=3,"
	case 8:
		return "transpose=2,"
	}
	return ""
}

// NeedsPhotoPreview: formats browsers can't show directly.
func NeedsPhotoPreview(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		return false
	}
	return true
}

func (m *Media) EnsureThumb(src string, f *FileRow) (string, error) {
	out := m.ThumbPath(f)
	if fileExists(out) {
		return out, nil
	}
	if !m.Available() {
		return "", errNoFFmpeg
	}
	input, orient := src, f.Orientation
	if f.Kind == "photo" && NeedsPhotoPreview(f.Name) {
		p, err := m.EnsurePhotoPreview(src, f) // already upright
		if err != nil {
			return "", err
		}
		input, orient = p, 0
	}
	err := m.once("t:"+out, func() error {
		if fileExists(out) {
			return nil
		}
		m.sem <- struct{}{}
		defer func() { <-m.sem }()
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		tmp := out + ".tmp.jpg"
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		scale := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase", thumbSize, thumbSize)
		var err error
		if f.Kind == "video" {
			ss := "0"
			if f.Duration > 2 {
				ss = fmt.Sprintf("%.2f", math.Min(3, f.Duration*0.1))
			}
			err = m.run(ctx, "-v", "error", "-y", "-ss", ss, "-i", input, "-map", "0:v:0", "-frames:v", "1",
				"-vf", scale, "-q:v", "5", tmp)
		} else {
			err = m.run(ctx, "-v", "error", "-y", "-noautorotate", "-i", input, "-frames:v", "1",
				"-vf", orientFilter(orient)+scale, "-q:v", "5", tmp)
		}
		if err != nil {
			os.Remove(tmp)
			return err
		}
		return os.Rename(tmp, out)
	})
	return out, err
}

// EnsurePhotoPreview converts HEIC/RAW to a JPEG (long edge 2560) for viewing.
// HEIC tile grids are assembled by ffmpeg automatically, which can't be combined
// with scaling in one pass, so this decodes full size first and then scales.
func (m *Media) EnsurePhotoPreview(src string, f *FileRow) (string, error) {
	out := m.previewPath(f, ".jpg")
	if fileExists(out) {
		return out, nil
	}
	if !m.Available() {
		return "", errNoFFmpeg
	}
	err := m.once("p:"+out, func() error {
		if fileExists(out) {
			return nil
		}
		m.sem <- struct{}{}
		defer func() { <-m.sem }()
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		full, tmp := out+".full.jpg", out+".tmp.jpg"
		defer os.Remove(full)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := m.run(ctx, "-v", "error", "-y", "-i", src, "-frames:v", "1", "-q:v", "2", full); err != nil {
			return err
		}
		scale := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease", previewEdge, previewEdge)
		if err := m.run(ctx, "-v", "error", "-y", "-i", full, "-vf", scale, "-q:v", "3", tmp); err != nil {
			os.Remove(tmp)
			return err
		}
		return os.Rename(tmp, out)
	})
	return out, err
}

// LRFSibling returns a DJI low-res proxy next to the video, if there is one.
func LRFSibling(src string) string {
	base := strings.TrimSuffix(src, filepath.Ext(src))
	for _, ext := range []string{".LRF", ".lrf"} {
		if fileExists(base + ext) {
			return base + ext
		}
	}
	return ""
}

func (m *Media) VideoPreviewPath(f *FileRow) string { return m.previewPath(f, ".mp4") }

type VideoPreviewState struct {
	Ready   bool    `json:"ready"`
	Running bool    `json:"running"`
	Pct     float64 `json:"pct"`
	Error   string  `json:"error,omitempty"`
}

// VideoPreview reports on, and if needed starts, a browser-playable copy of a video.
func (m *Media) VideoPreview(src string, f *FileRow) VideoPreviewState {
	if LRFSibling(src) != "" || fileExists(m.VideoPreviewPath(f)) {
		return VideoPreviewState{Ready: true}
	}
	if !m.Available() {
		return VideoPreviewState{Error: errNoFFmpeg.Error()}
	}
	out := m.VideoPreviewPath(f)
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.progress[out]; ok {
		return VideoPreviewState{Running: true, Pct: p}
	}
	if e, ok := m.failed[out]; ok {
		delete(m.failed, out) // let the next request retry
		return VideoPreviewState{Error: e}
	}
	m.progress[out] = 0
	go func() {
		m.heavy <- struct{}{}
		err := m.transcode(src, out, f.Duration)
		<-m.heavy
		m.mu.Lock()
		delete(m.progress, out)
		if err != nil {
			m.failed[out] = err.Error()
		}
		m.mu.Unlock()
	}()
	return VideoPreviewState{Running: true}
}

func (m *Media) transcode(src, out string, duration float64) error {
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	tmp := out + ".part.mp4"
	scale := fmt.Sprintf("scale='if(gt(iw,ih),min(%d,iw),-2)':'if(gt(iw,ih),-2,min(%d,ih))'", videoEdge, videoEdge)
	args := []string{"-v", "error", "-y", "-i", src, "-map", "0:v:0", "-map", "0:a:0?", "-vf", scale}
	if runtime.GOOS == "darwin" {
		args = append(args, "-c:v", "h264_videotoolbox", "-b:v", "4M", "-allow_sw", "1")
	} else {
		args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "24")
	}
	args = append(args, "-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", "128k", "-ac", "2",
		"-movflags", "+faststart", "-progress", "pipe:1", "-nostats", tmp)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.ffmpeg, args...)
	hideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		line := sc.Text()
		if v, ok := strings.CutPrefix(line, "out_time_us="); ok && duration > 0 {
			if us, err := strconv.ParseFloat(v, 64); err == nil {
				m.mu.Lock()
				m.progress[out] = math.Max(0, math.Min(0.99, us/1e6/duration))
				m.mu.Unlock()
			}
		}
	}
	if err := cmd.Wait(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("%v: %s", err, lastLine(stderr.String()))
	}
	return os.Rename(tmp, out)
}

// EnsureSheet makes one picture of up to six frames from a video (320 px on
// the long side, three per row), used to describe the clip without sending every
// frame. Frames are taken where the picture changes (see sheetTimes), so a long
// static shot costs one or two frames and a busy clip gets its distinct scenes.
func (m *Media) EnsureSheet(parent context.Context, src string, f *FileRow) (string, error) {
	out := m.previewPath(f, ".sheet.jpg")
	if fileExists(out) {
		return out, nil
	}
	if !m.Available() {
		return "", errNoFFmpeg
	}
	err := m.once("s:"+out, func() error {
		if fileExists(out) {
			return nil
		}
		m.sem <- struct{}{}
		defer func() { <-m.sem }()
		dir, err := os.MkdirTemp(m.prvDir, ".sheet-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		ctx, cancel := context.WithTimeout(parent, 3*time.Minute)
		defer cancel()
		// cells keep the video's shape (320 px on the long side), so no tokens go on padding
		cw, ch := 320, 180
		if f.Width > 0 && f.Height > 0 {
			if f.Width >= f.Height {
				ch = int(math.Round(320*float64(f.Height)/float64(f.Width)/2)) * 2
			} else {
				cw, ch = int(math.Round(320*float64(f.Width)/float64(f.Height)/2))*2, 320
			}
		}
		box := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2", cw, ch, cw, ch)
		// grab the frames side by side, then number the ones that worked f0, f1...
		times := m.sheetTimes(ctx, src, f.Duration)
		var wg sync.WaitGroup
		for i, t := range times {
			wg.Add(1)
			go func() {
				defer wg.Done()
				args := append(hwDecode(), "-v", "error", "-y", "-ss", fmt.Sprintf("%.2f", t), "-i", src, "-map", "0:v:0", "-frames:v", "1", "-vf", box, "-q:v", "4", filepath.Join(dir, fmt.Sprintf("g%d.jpg", i)))
				_ = m.run(ctx, args...)
			}()
		}
		wg.Wait()
		got := 0
		for i := range times {
			if g := filepath.Join(dir, fmt.Sprintf("g%d.jpg", i)); fileExists(g) && os.Rename(g, filepath.Join(dir, fmt.Sprintf("f%d.jpg", got))) == nil {
				got++
			}
		}
		if ctx.Err() != nil {
			return ctx.Err() // stopped: keep no half-made sheet
		}
		if got == 0 {
			return errors.New("no frames could be read")
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		tmp := out + ".tmp.jpg"
		if err := m.run(ctx, "-v", "error", "-y", "-framerate", "1", "-i", filepath.Join(dir, "f%d.jpg"), "-vf", fmt.Sprintf("tile=%dx%d:color=black", sheetCols(got), (got+sheetCols(got)-1)/sheetCols(got)), "-frames:v", "1", "-q:v", "4", tmp); err != nil {
			os.Remove(tmp)
			return err
		}
		return os.Rename(tmp, out)
	})
	return out, err
}

// sheetTimes picks up to six moments to show from a video. It grabs a tiny
// grey frame every 5 seconds (at most 40, spread evenly on long clips), keeps
// those that look noticeably different from the last kept one, and if more
// than six remain, spreads the choice over the clip. A static shot gives one
// or two frames; a busy clip its distinct scenes.
func (m *Media) sheetTimes(ctx context.Context, src string, dur float64) []float64 {
	if dur < 4 {
		return []float64{dur / 2}
	}
	step := math.Max(5, dur/40)
	type sample struct {
		t   float64
		pix []byte
	}
	var samples []sample
	// one pass over the clip, decoding only keyframes (in hardware where the
	// computer has it) and keeping one tiny grey frame every step seconds.
	// For a 3:40 4K clip that is 4 s instead of 30 s of separate seeks.
	args := append(hwDecode(), "-v", "error", "-skip_frame", "nokey", "-i", src, "-map", "0:v:0",
		"-vf", fmt.Sprintf("fps=1/%.3f,scale=32:18,format=gray", step), "-f", "rawvideo", "-")
	cmd := exec.CommandContext(ctx, m.ffmpeg, args...)
	hideWindow(cmd)
	if all, err := cmd.Output(); err == nil {
		for i := 0; (i+1)*32*18 <= len(all); i++ {
			t := math.Min(math.Max(float64(i)*step, math.Min(1, dur/2)), dur-0.5)
			samples = append(samples, sample{t, all[i*32*18 : (i+1)*32*18]})
		}
	}
	// some files can't be read that way: fall back to one seek per frame
	for t := math.Min(1, dur/2); len(samples) == 0 && t < dur && ctx.Err() == nil; t += step {
		cmd := exec.CommandContext(ctx, m.ffmpeg, "-v", "error", "-ss", fmt.Sprintf("%.2f", t), "-i", src, "-map", "0:v:0",
			"-frames:v", "1", "-vf", "scale=32:18,format=gray", "-f", "rawvideo", "-")
		hideWindow(cmd)
		pix, err := cmd.Output()
		if err == nil && len(pix) == 32*18 {
			samples = append(samples, sample{t, pix})
		}
	}
	if len(samples) == 0 {
		return []float64{dur / 2}
	}
	// mean absolute difference per pixel, 0-255; ~12 is a clear change of view
	diff := func(a, b []byte) float64 {
		n := 0
		for i := range a {
			d := int(a[i]) - int(b[i])
			if d < 0 {
				d = -d
			}
			n += d
		}
		return float64(n) / float64(len(a))
	}
	kept := []sample{samples[0]}
	for _, s := range samples[1:] {
		if diff(s.pix, kept[len(kept)-1].pix) >= 12 {
			kept = append(kept, s)
		}
	}
	out := make([]float64, 0, 6)
	if len(kept) <= 6 {
		for _, s := range kept {
			out = append(out, s.t)
		}
		return out
	}
	for i := 0; i < 6; i++ {
		out = append(out, kept[i*(len(kept)-1)/5].t)
	}
	return out
}

// hwDecode asks ffmpeg to decode video in hardware: VideoToolbox on a Mac,
// whatever is available elsewhere (ffmpeg falls back to software).
func hwDecode() []string {
	if runtime.GOOS == "darwin" {
		return []string{"-hwaccel", "videotoolbox"}
	}
	return []string{"-hwaccel", "auto"}
}

// sheetCols lays out n frames with as little empty space as possible.
func sheetCols(n int) int {
	switch {
	case n <= 3:
		return n
	case n == 4:
		return 2
	default:
		return 3
	}
}
