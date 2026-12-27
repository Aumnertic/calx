//go:build !js

package main

import (
	"os"
	"path/filepath"
)

func deskFile() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Aumn Cal Desk", "desk.json"), nil
}
func loadFile() ([]byte, error) {
	name, err := deskFile()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(name)
}
func writeFile(b []byte) error {
	name, err := deskFile()
	if err != nil {
		return err
	}
	return atomicWrite(name, b)
}
func atomicWrite(name string, b []byte) error {
	root := filepath.Dir(name)
	var err error
	if err = os.MkdirAll(root, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(root, ".desk-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(b)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), name)
}
