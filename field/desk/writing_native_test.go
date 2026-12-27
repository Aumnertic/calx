//go:build !js

package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestWritingStaleSaveRetainsDrafts(t *testing.T) {
	syncTestHome(t)
	h := setup(t)
	h.persist = true
	h.flush()
	before := syncFingerprint(h.field)
	other := h.field.clone()
	other.entry("os").Title = "另一个窗口的修改"
	raw := syncJSON(t, other)
	if err := writeFile(raw); err != nil {
		t.Fatal(err)
	}
	h.openDesk([]string{"mini", "os"})
	h.settle()
	h.tt.Type("草稿一")
	if err := h.tt.Focus("正文 · os"); err != nil {
		t.Fatal(err)
	}
	h.tt.Type("草稿二")
	h.btn("保存并编辑条目")
	if h.modal.Peek() != "desk" || !h.dirty || h.writer.focused.id != "os" || !h.tt.Focused("正文 · os") || h.readErr == "" {
		t.Fatal("failed save dismissed draft", h.modal.Peek(), h.dirty, h.readErr)
	}
	if len(h.undo) != 0 || syncFingerprint(h.field) != before {
		t.Fatal("failed save mutated live model")
	}
	saved, err := loadFile()
	if err != nil || !bytes.Equal(saved, raw) {
		t.Fatal("other edits overwritten", err)
	}
	h.btn("复制未保存的文稿")
	copy := h.tt.Clipboard()
	if !strings.Contains(copy, "草稿一") || !strings.Contains(copy, "草稿二") || strings.Contains(copy, "另一个窗口的修改") {
		t.Fatal("incomplete recovery", copy)
	}
}
