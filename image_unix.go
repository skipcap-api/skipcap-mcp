//go:build unix

package main

import (
	"os"
	"syscall"
)

func openImageFile(target string) (*os.File, error) {
	// O_NOFOLLOW blocks a symlink swapped in between Lstat and open from
	// reaching a device with open side effects; O_NONBLOCK prevents hanging on a FIFO.
	return os.OpenFile(target, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
}
