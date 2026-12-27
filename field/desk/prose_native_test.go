//go:build !js

package main

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestProseConflictDoesNotOpenDeskOrLoseDraft(t *testing.T) {
	h := templateRecoveryRig(t)
	h.tt.Resize(342, 532)
	h.writeEntry("mini")
	h.settle()
	h.tt.Type(" 🐾 [[OS101]]")
	h.settle()
	p := h.textEdit.prose
	expected, err := renderTemplate("track", p.source, p.value(), false)
	if err != nil {
		t.Fatal(err)
	}
	h.tt.Key(ui.Cmd, ui.KeyEnter)
	h.settle()
	h.btn("保存并对照")
	if h.modal.Peek() != "textEntry" || !h.hasDraft() || len(h.undo) != 0 || h.readErr == "" {
		t.Fatal(h.modal.Peek(), h.tt.Texts())
	}
	h.btn("复制草稿")
	if h.tt.Clipboard() != expected {
		t.Fatal("wrong recovery document", h.tt.Clipboard())
	}
	h.tt.FailClipboard(errors.New("denied"))
	h.btn("复制草稿")
	if !h.tt.HasText("复制失败") {
		t.Fatal(h.tt.Texts())
	}
	h.shot("prose-conflict")
}
