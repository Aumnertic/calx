//go:build !js

package main

import (
	"os"
	"path/filepath"
)

func location() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Aumn Field", "field.json"), nil
}
func loadFile() ([]byte, error) {
	name, err := location()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(name)
}
func writeFile(b []byte) error {
	name, err := location()
	if err != nil {
		return err
	}
	root := filepath.Dir(name)
	if err = os.MkdirAll(root, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(root, ".field-*")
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
