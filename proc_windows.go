//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// hideWindow stops ffmpeg from flashing a console window for every thumbnail.
func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
