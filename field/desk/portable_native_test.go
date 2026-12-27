//go:build !js

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadNoClobber(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "原文.md")
	if err := writeDownload(path, []byte("行一\n")); err != nil {
		t.Fatal(err)
	}
	if err := writeDownload(path, []byte("行二\n")); err == nil {
		t.Fatal("replaced original")
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "行一\n" {
		t.Fatal(err, string(raw))
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Fatal(files)
	}
}
