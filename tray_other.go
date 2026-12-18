//go:build !darwin

package main

import "os"

// Only the macOS app bundle runs as a menu bar app; elsewhere gui is never set.
func runTray(_ *App, _ string, sig <-chan os.Signal) { <-sig }

func alert(_, _ string) {}
