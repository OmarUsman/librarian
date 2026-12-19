//go:build !darwin

package main

import "os"

// Phone access is Mac-only for now.
const phoneSupported = false

func phoneStart()                              {}
func phoneVersion() int64                      { return 1 }
func phoneSnapshotJSON() []byte                { return []byte(`{"devices":[]}`) }
func phoneDelete(device string, keys []string) {}
func waitMain(sig <-chan os.Signal)            { <-sig }
