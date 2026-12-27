//go:build js && wasm

package main

import (
	"errors"
	"slices"
	"syscall/js"
	"testing"
	"time"
)

// No window or existing profile. Exercise the actual syscall/js boundary
// against a private Storage-shaped object owned by this test alone.
func TestDraftBoxWebStorage(t *testing.T) {
	storage := js.Global().Get("Object").New()
	saved := draftBrowserStorage
	draftBrowserStorage = func() js.Value { return storage }
	defer func() { draftBrowserStorage = saved }()
	data := map[string]string{storeKey: "workspace", "unrelated": "untouched"}
	order := []string{storeKey, "unrelated"}
	storage.Set("length", len(order))
	method := func(key string, run func([]js.Value) any) {
		fn := js.FuncOf(func(_ js.Value, args []js.Value) any { return run(args) })
		storage.Set(key, fn)
		t.Cleanup(fn.Release)
	}
	method("key", func(args []js.Value) any { return order[args[0].Int()] })
	method("getItem", func(args []js.Value) any {
		if value, ok := data[args[0].String()]; ok {
			return value
		}
		return nil
	})
	method("setItem", func(args []js.Value) any {
		key := args[0].String()
		if _, ok := data[key]; !ok {
			order = append(order, key)
		}
		data[key] = args[1].String()
		storage.Set("length", len(order))
		return nil
	})
	method("removeItem", func(args []js.Value) any {
		key := args[0].String()
		delete(data, key)
		order = slices.DeleteFunc(order, func(s string) bool { return s == key })
		storage.Set("length", len(order))
		return nil
	})
	preference, err := setLocalDraftPreference(true)
	if err != nil {
		t.Fatal(err)
	}
	record := localDraft{Version: localDraftVersion, ID: draftUniqueID(), Updated: time.Now(), Draft: draftContent{
		Mode: "week", Period: "week/2026-12-21", Name: "示例", Sheets: []draftSheet{{ID: "outlook", Text: "跨年 🐾"}, {ID: "reflection", Text: "回顾"}},
	}}
	first, err := storeLocalDraft(record, nil, preference.Epoch)
	if err != nil {
		t.Fatal(err)
	}
	rows, bad, err := listLocalDrafts()
	if err != nil || bad != 0 || len(rows) != 1 || rows[0].Draft.Sheets[0].Text != "跨年 🐾" {
		t.Fatal(rows, bad, err)
	}
	if _, err = storeLocalDraft(record, nil, preference.Epoch); !errors.Is(err, errDraftChanged) {
		t.Fatal("second session overwrote first", err)
	}
	if err = changeLocalDraft(record.ID, first.raw, nil, preference.Epoch); err != nil {
		t.Fatal(err)
	}
	if data[storeKey] != "workspace" || data["unrelated"] != "untouched" || len(data) != 3 {
		t.Fatal("wrong namespace", data)
	}
	a := fresh(now)
	a.persist = true
	a.initVersionHistory()
	if err := a.saveVersionPreference(true, defaultVersionCapacity); err != nil {
		t.Fatal(err)
	}
	next := a.field.clone()
	next.entry("mini").Note = "浏览器版本 🐾"
	a.versionTransition(next, "手动编辑")
	catalog := a.loadVersionCatalog("entry/mini", false)
	if got := catalog.points["entry/mini"]; len(got) != 2 || got[0].Doc.Entry.Note != "浏览器版本 🐾" {
		t.Fatal(got, a.versions.warning.Peek())
	}
	if rows, _, err := listLocalDrafts(); err != nil || len(rows) != 0 {
		t.Fatal("version leaked into draft box", err)
	}
	if data[storeKey] != "workspace" || data["unrelated"] != "untouched" {
		t.Fatal("history changed workspace")
	}
	storage.Set("setItem", js.Undefined())
	if _, err = storeLocalDraft(record, nil, preference.Epoch); err == nil {
		t.Fatal("storage rejection was swallowed")
	}
}
