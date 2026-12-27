//go:build js && wasm

package main

import (
	"errors"
	"os"
	"strings"
	"syscall/js"
)

const draftPrivacyLocation = "此站点的浏览器本地存储"

var draftBrowserStorage = func() js.Value { return js.Global().Get("localStorage") }

func draftWebAccess(err *error) {
	if recover() != nil {
		*err = errors.New("浏览器拒绝本地存储，请检查权限和可用空间")
	}
}

func (files localRecordStore) read(key string) (raw []byte, err error) {
	if !draftStorageKey(key) {
		return nil, errDraftKey
	}
	defer draftWebAccess(&err)
	v := draftBrowserStorage().Call("getItem", files.prefix+key)
	if v.IsNull() {
		return nil, os.ErrNotExist
	}
	return []byte(v.String()), nil
}

func (files localRecordStore) write(key string, data []byte) (err error) {
	if !draftStorageKey(key) {
		return errDraftKey
	}
	defer draftWebAccess(&err)
	store := draftBrowserStorage()
	if data == nil {
		store.Call("removeItem", files.prefix+key)
	} else {
		store.Call("setItem", files.prefix+key, string(data))
	}
	return nil
}

func (files localRecordStore) ids() (keys []string, err error) {
	defer draftWebAccess(&err)
	store := draftBrowserStorage()
	count := store.Get("length").Int()
	for i := 0; i < count; i++ {
		name := store.Call("key", i)
		if name.IsNull() {
			continue
		}
		if key, ok := strings.CutPrefix(name.String(), files.prefix); ok && draftValidID(key) {
			keys = append(keys, key)
		}
	}
	return keys, nil
}
