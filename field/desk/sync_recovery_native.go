//go:build !js

package main

import (
	"errors"
	"github.com/Aumnertic/calx/field/desk/internal/calfeed"
	"os"
	"path/filepath"
)

const syncRetention = 12

func syncBackupDir() (string, error) {
	path, err := deskFile()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "Recovery"), nil
}
func syncBackupPath(key string) (string, error) {
	if !syncValidKey(key) {
		return "", errors.New("恢复点名称错误")
	}
	dir, err := syncBackupDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, key), nil
}
func listSyncBackups() ([]string, error) {
	dir, err := syncBackupDir()
	if err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	keys := []string{}
	for _, f := range files {
		if f.Type().IsRegular() && syncValidKey(f.Name()) {
			keys = append(keys, f.Name())
		}
	}
	return keys, nil
}
func readSyncBackup(key string) ([]byte, error) {
	path, err := syncBackupPath(key)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > calfeed.Limit+4096 {
		return nil, errors.New("恢复点格式异常")
	}
	return os.ReadFile(path)
}
func writeSyncBackup(key string, raw []byte) error {
	path, err := syncBackupPath(key)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(raw); err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = os.Link(tmp.Name(), path); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
func removeSyncBackup(key string) error {
	path, err := syncBackupPath(key)
	if err != nil {
		return err
	}
	return os.Remove(path)
}
