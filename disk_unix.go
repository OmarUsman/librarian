//go:build !windows

package main

import "syscall"

// diskFree returns the bytes available to this user on the volume holding path, or 0.
func diskFree(path string) uint64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0
	}
	return uint64(st.Bavail) * uint64(st.Bsize)
}

// hideDir: a leading dot already hides the folder here.
func hideDir(string) {}
