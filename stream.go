package main

import (
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
)

// hStream plays a video whose picture the browser can decode but whose sound
// it can't (Sony's PCM audio): the video stream is copied as is and only the
// audio is converted to AAC, on the fly, into a fragmented MP4. Playback starts
// at once and nothing is written to disk. ?t= starts at that many seconds
// (seeking restarts the stream).
func (a *App) hStream(w http.ResponseWriter, r *http.Request) {
	f, ok := a.fileFromPath(w, r)
	if !ok {
		return
	}
	if !a.Media.Available() || f.Kind != "video" {
		http.NotFound(w, r)
		return
	}
	t, _ := strconv.ParseFloat(r.URL.Query().Get("t"), 64)
	args := []string{"-v", "error", "-nostdin"}
	if t > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.3f", t))
	}
	args = append(args, "-i", a.abs(f.Path), "-map", "0:v:0", "-map", "0:a:0?", "-c:v", "copy")
	if f.VCodec == "hevc" {
		args = append(args, "-tag:v", "hvc1") // Safari and WebKit need this tag for HEVC
	}
	args = append(args, "-c:a", "aac", "-b:a", "192k", "-ac", "2",
		"-f", "mp4", "-movflags", "frag_keyframe+empty_moov+default_base_moof", "pipe:1")
	cmd := exec.CommandContext(r.Context(), a.Media.ffmpeg, args...) // stops when the player goes away
	hideWindow(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	if err := cmd.Start(); err != nil {
		httpErr(w, err, 500)
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	io.Copy(w, out)
	cmd.Wait()
}
