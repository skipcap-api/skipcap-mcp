//go:build !unix

package main

import "os"

func openImageFile(target string) (*os.File, error) {
	return os.OpenFile(target, os.O_RDONLY, 0)
}
