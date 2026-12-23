//go:build unix

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestImagePathMustBeARegularFile(t *testing.T) {
	c := connect(t, testConfig(newFakeAPI(t)), nil)
	fifo := filepath.Join(t.TempDir(), "pipe.png")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skip(err)
	}
	link := filepath.Join(t.TempDir(), "link.png")
	if err := os.Symlink(writePNG(t), link); err != nil {
		t.Fatal(err)
	}
	done := make(chan callResult)
	go func() { done <- c.call("skipcap_solve", `{"type":"image","image_path":"`+fifo+`"}`) }()
	select {
	case res := <-done:
		if res.errorCode() != "image_not_found" {
			t.Errorf("fifo: %+v", res)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a named pipe hung the call")
	}
	if res := c.call("skipcap_solve", `{"type":"image","image_path":"`+link+`"}`); res.errorCode() == "image_not_found" {
		t.Errorf("a link to a picture: %+v", res)
	}
}

func TestImagePathDeviceIsNotOpened(t *testing.T) {
	c := connect(t, testConfig(newFakeAPI(t)), nil)
	for _, path := range []string{"/dev/null", "/dev/zero"} {
		if res := c.call("skipcap_solve", `{"type":"image","image_path":"`+path+`"}`); res.errorCode() != "image_not_found" {
			t.Errorf("%s: %+v", path, res)
		}
	}
}
