//go:build darwin

package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework Vision -framework ImageIO -framework CoreGraphics
#include <stdlib.h>

typedef struct {
	int ok;
	double aesthetic;
	int utility;
	int faces;
	double faceQuality;
	int eyesClosed;
	double minEye;
} LibVision;

LibVision libVisionAnalyze(const char *path, double closedBelow);
*/
import "C"

import "unsafe"

// eyesClosedBelow: an eye outline flatter than this (height / width) counts as closed.
const eyesClosedBelow = 0.16

func visionAnalyze(path string) VisionResult {
	cs := C.CString(path)
	defer C.free(unsafe.Pointer(cs))
	r := C.libVisionAnalyze(cs, C.double(eyesClosedBelow))
	return VisionResult{
		OK:         r.ok != 0,
		Aesthetic:  float64(r.aesthetic),
		Utility:    r.utility != 0,
		Faces:      int(r.faces),
		FaceQ:      float64(r.faceQuality),
		EyesClosed: int(r.eyesClosed),
		MinEye:     float64(r.minEye),
	}
}
