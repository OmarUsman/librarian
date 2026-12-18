//go:build darwin

package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdlib.h>

void runApp(const char *url);
void quitApp(void);
*/
import "C"

import (
	"os"
	"os/exec"
	"runtime"
	"unsafe"
)

// Cocoa must run on the process's main thread.
func init() { runtime.LockOSThread() }

var (
	windowApp    *App
	shutdownHook func()
)

//export goBusy
func goBusy() C.int {
	if windowApp != nil && windowApp.Jobs.Snapshot()["import"].Running {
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
	if windowApp != nil {
		_ = exec.Command("open", windowApp.Library).Start()
	}
}

// runWindow shows Librarian in a native window. It does not return: quitting
// the app runs shutdown (the hook) and exits the process.
func runWindow(app *App, url string, sig <-chan os.Signal, shutdown func()) {
	windowApp = app
	shutdownHook = shutdown
	go func() {
		<-sig
		C.quitApp()
	}()
	curl := C.CString(url)
	defer C.free(unsafe.Pointer(curl))
	C.runApp(curl)
}

// alert shows a native dialog; used when there is no terminal to print to.
func alert(title, msg string) {
	script := `on run argv
display alert (item 1 of argv) message (item 2 of argv) as critical buttons {"OK"} default button "OK"
end run`
	_ = exec.Command("osascript", "-e", script, title, msg).Run()
}
