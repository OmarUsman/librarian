//go:build darwin

package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit -framework AVFoundation -framework CoreMedia -framework QuartzCore
#include <stdlib.h>

void runApp(const char *url, int welcome);
char *trashFile(const char *path);
void quitApp(void);
*/
import "C"

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"runtime"
	"unsafe"
)

// Cocoa must run on the process's main thread.
func init() { runtime.LockOSThread() }

var (
	windowHost   *Host
	shutdownHook func()
)

//export goBusy
func goBusy() C.int {
	if windowHost != nil && windowHost.importing() {
		return 1
	}
	return 0
}

//export goWillTerminate
func goWillTerminate() {
	if shutdownHook != nil {
		shutdownHook()
	}
}

//export goShowLibrary
func goShowLibrary() {
	if windowHost == nil {
		return
	}
	if a := windowHost.current(); a != nil {
		_ = exec.Command("open", a.Library).Start()
	}
}

// runWindow shows Librarian in a native window. It does not return: quitting
// the app runs shutdown (the hook) and exits the process.
func runWindow(h *Host, url string, sig <-chan os.Signal, shutdown func()) {
	windowHost = h
	shutdownHook = shutdown
	go func() {
		<-sig
		C.quitApp()
	}()
	welcome := 0
	if h != nil && h.current() == nil {
		welcome = 1
	}
	curl := C.CString(url)
	defer C.free(unsafe.Pointer(curl))
	C.runApp(curl, C.int(welcome))
}

// systemTrash moves a file to the Trash, where Finder can put it back.
func systemTrash(path string) error {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	if msg := C.trashFile(cp); msg != nil {
		defer C.free(unsafe.Pointer(msg))
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return fs.ErrNotExist
		}
		return errors.New(C.GoString(msg))
	}
	return nil
}

// alert shows a native dialog; used when there is no terminal to print to.
func alert(title, msg string) {
	script := `on run argv
display alert (item 1 of argv) message (item 2 of argv) as critical buttons {"OK"} default button "OK"
end run`
	_ = exec.Command("osascript", "-e", script, title, msg).Run()
}
