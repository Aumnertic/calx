//go:build js && wasm

package main

import (
	"errors"
	"github.com/egoist/mygo/ui"
	"syscall/js"
)

// Web imports read a single file from the system picker into memory.
// Keep JS callbacks only while the chooser or FileReader is active.
func chooseICalendar(done func([]byte, error)) {
	ctx := ui.Current()
	var input, reader js.Value
	var change, cancel, load, fail js.Func
	finished := false
	finish := func(data []byte, err error) {
		if finished {
			return
		}
		finished = true
		if input.Truthy() {
			input.Set("onchange", js.Null())
			input.Set("oncancel", js.Null())
			input.Call("remove")
		}
		if reader.Truthy() {
			reader.Set("onload", js.Null())
			reader.Set("onerror", js.Null())
			reader.Set("onabort", js.Null())
		}
		for _, fn := range []js.Func{change, cancel, load, fail} {
			if fn.Value.Truthy() {
				fn.Release()
			}
		}
		ctx.Post(func() { done(data, err) })
	}
	guard := func() {
		if recover() != nil {
			finish(nil, errors.New("浏览器无法读取所选日历，请尝试粘贴内容"))
		}
	}
	defer guard()
	doc := js.Global().Get("document")
	input = doc.Call("createElement", "input")
	input.Set("type", "file")
	input.Set("accept", ".ics,text/calendar,.csv,text/csv")
	input.Set("hidden", true)
	cancel = js.FuncOf(func(js.Value, []js.Value) any { finish(nil, nil); return nil })
	change = js.FuncOf(func(js.Value, []js.Value) any {
		defer guard()
		files := input.Get("files")
		if files.Length() == 0 {
			finish(nil, nil)
			return nil
		}
		file := files.Index(0)
		if file.Get("size").Float() > icalLimit {
			finish(nil, errors.New("文件超过 12 MiB，请分批导出"))
			return nil
		}
		reader = js.Global().Get("FileReader").New()
		fail = js.FuncOf(func(js.Value, []js.Value) any {
			finish(nil, errors.New("读取文件失败，请重新选择"))
			return nil
		})
		load = js.FuncOf(func(js.Value, []js.Value) any {
			defer guard()
			view := js.Global().Get("Uint8Array").New(reader.Get("result"))
			data := make([]byte, view.Length())
			if js.CopyBytesToGo(data, view) != len(data) {
				finish(nil, errors.New("未能读取完整文件"))
				return nil
			}
			finish(data, nil)
			return nil
		})
		reader.Set("onload", load)
		reader.Set("onerror", fail)
		reader.Set("onabort", fail)
		reader.Call("readAsArrayBuffer", file)
		return nil
	})
	input.Set("onchange", change)
	input.Set("oncancel", cancel)
	doc.Get("body").Call("appendChild", input)
	input.Call("click")
}
