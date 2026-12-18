package main

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// pickFolder shows the system's folder dialog, for the browser version of the
// app (the Mac window has its own). It returns "" when cancelled or when this
// system has no dialog we can show.
func pickFolder(start, prompt string) string {
	if st, err := os.Stat(start); err != nil || !st.IsDir() {
		start = ""
	}
	var out []byte
	var err error
	switch runtime.GOOS {
	case "darwin":
		script := `on run argv
	set p to item 1 of argv
	set msg to item 2 of argv
	tell application "System Events" to activate
	if p is "" then
		return POSIX path of (choose folder with prompt msg)
	end if
	return POSIX path of (choose folder with prompt msg default location (POSIX file p))
end run`
		out, err = exec.Command("osascript", "-e", script, start, prompt).Output()
	case "windows":
		script := `Add-Type -AssemblyName System.Windows.Forms
$d = New-Object System.Windows.Forms.FolderBrowserDialog
$d.Description = $env:LIB_PROMPT
$d.SelectedPath = $env:LIB_START
$d.ShowNewFolderButton = $true
if ($d.ShowDialog() -eq 'OK') { [Console]::Out.Write($d.SelectedPath) }`
		cmd := exec.Command("powershell", "-NoProfile", "-STA", "-Command", script)
		cmd.Env = append(os.Environ(), "LIB_PROMPT="+prompt, "LIB_START="+start)
		hideWindow(cmd)
		out, err = cmd.Output()
	default:
		args := []string{"--file-selection", "--directory", "--title=" + prompt}
		if start != "" {
			args = append(args, "--filename="+strings.TrimSuffix(start, "/")+"/")
		}
		out, err = exec.Command("zenity", args...).Output()
	}
	if err != nil {
		return "" // cancelled, or no dialog available
	}
	p := strings.TrimSpace(string(out))
	if len(p) > 1 {
		p = strings.TrimRight(p, `/\`)
	}
	return p
}

// POST /api/pick-folder {start, prompt} -> {path}
func hPickFolder(w http.ResponseWriter, r *http.Request) {
	var body struct{ Start, Prompt string }
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Prompt == "" {
		body.Prompt = "Choose a folder"
	}
	writeJSON(w, map[string]string{"path": pickFolder(body.Start, body.Prompt)})
}
