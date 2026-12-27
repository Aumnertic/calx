//go:build js && wasm

package main

import (
	"errors"
	"os"
	"syscall/js"
)

const storeKey = "aumn.cal.desk.v1"

func loadFile() (data []byte, err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("浏览器禁止读取数据")
		}
	}()
	v := js.Global().Get("localStorage").Call("getItem", storeKey)
	if v.IsNull() {
		return nil, os.ErrNotExist
	}
	return []byte(v.String()), nil
}
func writeFile(b []byte) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("请检查本地存储权限和空间")
		}
	}()
	js.Global().Get("localStorage").Call("setItem", storeKey, string(b))
	return
}
