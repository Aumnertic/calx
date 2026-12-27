//go:build js && wasm

package main

import (
	"errors"
	"os"
	"strings"
	"syscall/js"
)

const syncRetention = 2
const syncStoragePrefix = storeKey + ".recovery."

func syncStorageErr(err *error) {
	if recover() != nil {
		*err = errors.New("浏览器存储空间不足或已禁用")
	}
}
func listSyncBackups() (result []string, err error) {
	defer syncStorageErr(&err)
	s := js.Global().Get("localStorage")
	for i := 0; i < s.Get("length").Int(); i++ {
		key, ok := strings.CutPrefix(s.Call("key", i).String(), syncStoragePrefix)
		if ok && syncValidKey(key) {
			result = append(result, key)
		}
	}
	return result, nil
}
func readSyncBackup(key string) (raw []byte, err error) {
	defer syncStorageErr(&err)
	if !syncValidKey(key) {
		return nil, errors.New("无效的恢复点名称")
	}
	record := js.Global().Get("localStorage").Call("getItem", syncStoragePrefix+key)
	if record.IsNull() {
		return nil, os.ErrNotExist
	}
	return []byte(record.String()), nil
}
func writeSyncBackup(key string, raw []byte) (err error) {
	defer syncStorageErr(&err)
	if !syncValidKey(key) {
		return errors.New("无效的恢复点名称")
	}
	s := js.Global().Get("localStorage")
	if !s.Call("getItem", syncStoragePrefix+key).IsNull() {
		return os.ErrExist
	}
	s.Call("setItem", syncStoragePrefix+key, string(raw))
	return nil
}
func removeSyncBackup(key string) (err error) {
	defer syncStorageErr(&err)
	if !syncValidKey(key) {
		return errors.New("无效的恢复点名称")
	}
	js.Global().Get("localStorage").Call("removeItem", syncStoragePrefix+key)
	return nil
}
