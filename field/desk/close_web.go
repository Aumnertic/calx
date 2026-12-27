//go:build js && wasm

package main

import (
	"syscall/js"

	"github.com/egoist/mygo"
)

// Browsers supply their own confirmation text on refresh and tab close.
// A clean workspace, including a search in progress, never needs a prompt.
func (a *state) guardWindow(w *mygo.Window) {
	guard := js.FuncOf(func(_ js.Value, args []js.Value) any {
		_ = a.flushLocalDrafts()
		if a.hasDraft() {
			args[0].Call("preventDefault")
			args[0].Set("returnValue", true)
		}
		return nil
	})
	checkpoint := js.FuncOf(func(_ js.Value, args []js.Value) any {
		_ = a.flushLocalDrafts()
		return nil
	})
	doc := js.Global().Get("document")
	hidden := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if doc.Get("hidden").Bool() {
			_ = a.flushLocalDrafts()
		}
		return nil
	})
	doc.Call("addEventListener", "visibilitychange", hidden)
	js.Global().Call("addEventListener", "blur", checkpoint)
	js.Global().Call("addEventListener", "pagehide", checkpoint)
	js.Global().Call("addEventListener", "beforeunload", guard)
	w.OnClosed(func() {
		js.Global().Call("removeEventListener", "beforeunload", guard)
		js.Global().Call("removeEventListener", "blur", checkpoint)
		js.Global().Call("removeEventListener", "pagehide", checkpoint)
		doc.Call("removeEventListener", "visibilitychange", hidden)
		checkpoint.Release()
		hidden.Release()
		guard.Release()
	})
}
