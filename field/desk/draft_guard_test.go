package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNestedDraftCloseGuard(t *testing.T) {
	h := canvasRig(t)
	original := h.field.entry("mini").Note
	h.editText("mini")
	h.settle()
	if h.hasDraft() {
		t.Fatal("opening a document must not create unsaved edits")
	}
	h.tt.Type(" · 笔记")
	h.settle()
	h.btn("编辑模板")
	if !h.hasDraft() || h.textEdit.dirty() {
		t.Fatal("a clean template hid the modified entity beneath it")
	}
	h.key(ui.KeyEscape)
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "discard" || !h.hasDraft() {
		t.Fatal("discard prompt should still protect the document")
	}
	h.btn("继续编辑")
	h.tt.Resize(390, 700)
	h.settle()
	h.btn("预览与字段")
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	if h.hasDraft() || h.modal.Peek() != "" || h.field.entry("mini").Note != original+" · 笔记" || len(h.undo) != 1 {
		t.Fatal("saving from preview must commit the entity exactly once", h.modal.Peek(), h.field.entry("mini").Note)
	}
}

func TestWindowGuardSettingsAndJournal(t *testing.T) {
	h := canvasRig(t)
	h.tt.Key(ui.Cmd, ui.KeyComma)
	h.settle()
	if h.hasDraft() {
		t.Fatal("clean settings")
	}
	h.btn("紧凑间距")
	if !h.hasDraft() {
		t.Fatal("unsaved settings")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.hasDraft() {
		t.Fatal("settings undo")
	}
	h.key(ui.KeyEscape)
	h.do("view", "week")
	h.do("week", "")
	h.tt.Type("周末写下展望")
	h.settle()
	if !h.hasDraft() {
		t.Fatal("unsaved journal")
	}
	h.tt.Key(ui.Ctrl, ui.KeyS)
	h.settle()
	if h.hasDraft() || h.field.Board.Periods[h.period().key()].Outlook != "周末写下展望" {
		t.Fatal("save journal by keyboard")
	}
}

func TestWindowGuardSourceFileAndDesk(t *testing.T) {
	h := canvasRig(t)
	h.createWorkspaceFile("idea")
	h.settle()
	h.tt.Type("临时想法")
	h.settle()
	if !h.hasDraft() {
		t.Fatal("new file did not warn")
	}
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	if h.hasDraft() || h.field.entry(h.v.Selected).Title != "临时想法" {
		t.Fatal("file did not save")
	}
	h.openDesk([]string{"mini", "os"})
	h.settle()
	if h.hasDraft() {
		t.Fatal("clean desk")
	}
	h.tt.Type("临时笔记")
	h.settle()
	if !h.hasDraft() {
		t.Fatal("writing desk should warn")
	}
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	if h.hasDraft() {
		t.Fatal("save all left unsaved drafts")
	}
}
