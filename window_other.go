//go:build !darwin

package main

import "os"

// Only the macOS app bundle opens its own window; elsewhere gui is never set
// and the UI opens in the browser.
func runWindow(_ *Host, _ string, sig <-chan os.Signal, shutdown func()) {
	<-sig
	shutdown()
}

func alert(_, _ string) {}

// systemTrash deletes the file. (Only the Mac build can use the system Trash.)
func systemTrash(path string) error { return os.Remove(path) }
