//go:build js && wasm

package main

import (
	"errors"
	"syscall/js"
	"time"
)

func saveDocument(name, mime string, data []byte) (result string, err error) {
	defer func() {
		if recover() != nil {
			result = ""
			err = errors.New("浏览器未能下载，请检查下载权限和可用空间")
		}
	}()
	g := js.Global()
	buf := g.Get("Uint8Array").New(len(data))
	if js.CopyBytesToJS(buf, data) != len(data) {
		return "", errors.New("无法创建完整的下载副本")
	}
	blob := g.Get("Blob").New([]any{buf}, map[string]any{"type": mime})
	url := g.Get("URL")
	object := url.Call("createObjectURL", blob)
	time.AfterFunc(time.Minute, func() { url.Call("revokeObjectURL", object) })
	doc := g.Get("document")
	item := doc.Call("createElement", "a")
	item.Set("download", name)
	item.Set("href", object)
	item.Set("hidden", true)
	doc.Get("body").Call("appendChild", item)
	defer item.Call("remove")
	item.Call("click")
	return "已请求下载 " + name, nil
}
