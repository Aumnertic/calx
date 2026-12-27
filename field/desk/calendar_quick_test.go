//go:build !js

package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func quickRig(t *testing.T) harness {
	h := setup(t)
	h.openAgenda()
	h.settle()
	h.key(ui.KeyQ)
	if h.agenda.panel.Peek() != "quick" || !h.tt.Focused("日程语句") {
		t.Fatal(h.tt.Texts())
	}
	return h
}

func TestCalendarQuickDialog(t *testing.T) {
	h := quickRig(t)
	before := syncFingerprint(h.field)
	h.shot("quick")
	h.tt.Type("下周三下午三点到五点 换书")
	h.settle()
	h.shot("quick-preview")
	if !h.tt.HasText("2026.12.30") || !h.tt.HasText("15:00") || !h.tt.HasText("17:00") || syncFingerprint(h.field) != before {
		t.Fatal(h.tt.Texts())
	}
	h.key(ui.KeyEnter)
	editor := h.agenda.editor
	if editor == nil || h.modal.Peek() != "schedule" || editor.title.Peek() != "换书" || editor.start.Peek() != "2026-12-30 15:00" || editor.end.Peek() != "2026-12-30 17:00" {
		t.Fatal("handoff", h.modal.Peek(), h.tt.Texts())
	}
	if syncFingerprint(h.field) != before || len(h.undo) != 0 {
		t.Fatal("created an event without explicit save")
	}
	h.btn("保存日程")
	if h.modal.Peek() != "agenda" || day(h.agenda.date) != "2026-12-30" || len(h.undo) != 1 || h.field.Board.Entries[len(h.field.Board.Entries)-1].At != "2026-12-30T15:00" {
		t.Fatal(h.modal.Peek(), h.agenda.date, len(h.undo))
	}
}
func TestCalendarQuickChoice(t *testing.T) {
	h := quickRig(t)
	h.tt.Resize(375, 650)
	h.tt.Type("明天三点开会")
	h.settle()
	h.shot("quick-choice")
	h.key(ui.KeyEnter)
	if h.modal.Peek() != "agenda" || h.agenda.panel.Peek() != "quick" {
		t.Fatal("ambiguity skipped")
	}
	h.key(ui.KeyDown)
	h.key(ui.KeyDown)
	h.key(ui.KeyEnter)
	if h.modal.Peek() != "schedule" || h.agenda.editor.start.Peek() != "2026-12-27 15:00" {
		t.Fatal(h.tt.Texts())
	}
	h.key(ui.KeyEscape)
	if h.modal.Peek() == "discard" {
		h.btn("放弃")
	}
	if h.modal.Peek() != "agenda" || len(h.undo) != 0 {
		t.Fatal("cancelled editor persisted a draft")
	}
}
func TestCalendarQuickAllDay(t *testing.T) {
	h := quickRig(t)
	h.btn("12月30日 全天")
	h.btn("进入日程编辑器")
	if h.modal.Peek() != "schedule" || !h.agenda.editor.allDay.Peek() || h.agenda.editor.start.Peek() != "2026-12-30" || h.agenda.editor.title.Peek() != "" {
		t.Fatal(h.tt.Texts())
	}
	h.tt.Type("放假")
	h.btn("保存日程")
	if h.modal.Peek() != "agenda" || len(h.undo) != 1 {
		t.Fatal(h.tt.Texts())
	}
}
func TestCalendarQuickConflictAndRepeat(t *testing.T) {
	h := quickRig(t)
	h.tt.Type("明天 25:00 错误")
	h.settle()
	h.key(ui.KeyEnter)
	if !h.tt.HasText("小时") || h.modal.Peek() != "agenda" {
		t.Fatal(h.tt.Texts())
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("每周六 20:00 到 21:00 提前10分钟提醒 讨论")
	h.settle()
	h.shot("quick-repeat")
	if !h.tt.HasText("重叠") {
		t.Fatal(h.tt.Texts())
	}
	h.btn("进入日程编辑器")
	d := h.agenda.editor
	if d == nil || d.frequency.Peek() != "weekly" || d.weekdays.Peek() != 64 || d.remind.Peek() != "10" || d.title.Peek() != "讨论" {
		t.Fatal(h.tt.Texts())
	}
}
