//go:build !js

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Drafts are intentionally siblings of desk.json, outside workspace backups.
// Access is confined to this directory. Do not follow symlinks to a user
// document left alongside the records or traverse an imported path.
func localDraftRoot(create bool) (*os.Root, error) { return draftFiles.root(create) }

func (files localRecordStore) root(create bool) (*os.Root, error) {
	workspace, err := deskFile()
	if err != nil {
		return nil, err
	}
	name := filepath.Join(filepath.Dir(workspace), files.folder)
	if create {
		if err = os.MkdirAll(name, 0700); err != nil {
			return nil, err
		}
	}
	info, err := os.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("记录位置不是本地目录")
	}
	return os.OpenRoot(name)
}

func (files localRecordStore) read(key string) ([]byte, error) {
	if !draftStorageKey(key) {
		return nil, errDraftKey
	}
	dir, err := files.root(false)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	file := key + ".json"
	info, err := dir.Lstat(file)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errDraftKey
	}
	return dir.ReadFile(file)
}

func (files localRecordStore) write(key string, data []byte) error {
	if !draftStorageKey(key) {
		return errDraftKey
	}
	dir, err := files.root(true)
	if err != nil {
		return err
	}
	defer dir.Close()
	file := key + ".json"
	if data == nil {
		if err = dir.Remove(file); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	name := ".pending-" + draftUniqueID()
	f, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer dir.Remove(name)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return dir.Rename(name, file)
}

func (files localRecordStore) ids() ([]string, error) {
	dir, err := files.root(false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	folder, err := dir.Open(".")
	if err != nil {
		return nil, err
	}
	defer folder.Close()
	entries, err := folder.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, entry := range entries {
		if id, ok := strings.CutSuffix(entry.Name(), ".json"); ok && draftValidID(id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

const draftPrivacyLocation = "本机 Aumn Cal Desk 的 drafts 目录"
