//go:build !darwin

package main

// Apple's Vision framework is Mac only; elsewhere culling uses sharpness and
// exposure alone.
func visionAnalyze(path string) VisionResult { return VisionResult{} }
