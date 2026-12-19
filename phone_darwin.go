//go:build darwin

package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework ImageCaptureCore
#include <stdlib.h>

void libPhoneStart(void);
long long libPhoneVersion(void);
char *libPhoneSnapshot(void);
void libPhoneDelete(const char *keys);
void libRunMainLoop(void);
void libStopMainLoop(void);
*/
import "C"

import (
	"encoding/json"
	"os"
	"unsafe"
)

const phoneSupported = true

func phoneStart() { C.libPhoneStart() }

func phoneVersion() int64 { return int64(C.libPhoneVersion()) }

func phoneSnapshotJSON() []byte {
	p := C.libPhoneSnapshot()
	defer C.free(unsafe.Pointer(p))
	return []byte(C.GoString(p))
}

func phoneDelete(keys []string) {
	b, _ := json.Marshal(keys)
	cs := C.CString(string(b))
	defer C.free(unsafe.Pointer(cs))
	C.libPhoneDelete(cs)
}

// waitMain keeps the main thread's run loop going until a signal arrives (no
// window: the phone's callbacks need it).
func waitMain(sig <-chan os.Signal) {
	go func() {
		<-sig
		C.libStopMainLoop()
	}()
	C.libRunMainLoop()
}
