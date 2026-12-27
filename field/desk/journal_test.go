//go:build !js

package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestJournalDates(t *testing.T) {
	for _, tc := range []struct{ unit, day, title, dates string }{
		{"week", "2026-12-26", "2026 年第 52 周", "12 月 21 日  –  12 月 27 日"},
		{"week", "2027-01-01", "2026 年第 53 周", "2026 年 12 月 28 日  –  2027 年 1 月 3 日"},
		{"month", "2028-02-09", "2028 年 2 月", "2 月 1 日  –  2 月 29 日"},
		{"year", "2027-11-14", "2027 年", "1 月 1 日  –  12 月 31 日"},
	} {
		title, dates := journalHeading(span(tc.unit, parseDay(tc.day)))
		if title != tc.title || dates != tc.dates {
			t.Errorf("%s: %q / %q", tc.day, title, dates)
		}
	}
}

func journalRig(t *testing.T, unit, pivot string) harness {
	t.Helper()
	h := setup(t)
	h.v.Period = unit
	h.v.Pivot = parseDay(pivot)
	delete(h.field.Board.Periods, h.period().key())
	h.field.Tray = []string{"mini", "os"}
	h.open("week")
	h.settle()
	if !h.tt.Focused("展望") || h.hasDraft() {
		t.Fatal("opening must focus a clean outlook", h.tt.Texts())
	}
	return h
}

func TestJournalReadingAndUndo(t *testing.T) {
	h := journalRig(t, "week", "2026-12-25")
	h.shot("journal-empty")
	h.tt.Type("Mini-KV 的下一步")
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Key(ui.Cmd, ui.KeyB)
	h.settle()
	if !h.hasDraft() || h.input.Peek() != "**Mini-KV 的下一步**" {
		t.Fatal("formatting", h.input.Peek())
	}
	h.tt.Key(ui.Cmd, ui.KeyRight)
	h.tt.Type("\n\n想弄清楚一次读取会经过哪些层。")
	h.key(ui.KeyTab)
	if !h.tt.Focused("周报") {
		t.Fatal("tab did not reach the reflection")
	}
	h.tt.Type("把问题拆成两部分，留给下周。")
	raw := h.body.Peek()
	h.btn("带入暂存的 2 条")
	after := h.body.Peek()
	if after != raw+"\n· "+h.field.entry("mini").Title+"\n· "+h.field.entry("os").Title || !h.tt.Focused("周报") {
		t.Fatal(after)
	}
	h.shot("journal-week")
	h.btn("带入暂存的 2 条")
	if h.body.Peek() != after {
		t.Fatal("duplicated tray")
	}
	h.btn("阅读预览")
	h.shot("journal-reading")
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyR)
	h.settle()
	if !h.tt.Focused("周报") {
		t.Fatal("preview lost focus", h.tt.Texts())
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.body.Peek() != raw {
		t.Fatal("tray undo should be atomic", h.body.Peek())
	}
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	h.settle()
	h.btn("阅读预览")
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	saved := h.field.Board.Periods[h.period().key()]
	if h.hasDraft() || saved.Outlook != h.input.Peek() || saved.Reflection != after || len(h.undo) != 1 || h.modal.Peek() != "" {
		t.Fatal(saved, h.modal.Peek())
	}
}

func TestJournalReflow(t *testing.T) {
	h := journalRig(t, "month", "2028-02-13")
	h.tt.Resize(375, 730)
	h.settle()
	h.tt.Type("围绕一个问题读完这一章。")
	h.key(ui.KeyTab)
	h.tt.Type("整理了一组练习。")
	h.settle()
	h.shot("journal-month")
	h.tt.Resize(320, 525)
	h.settle()
	if !h.tt.Focused("月报") {
		t.Fatal("resizing moved the caret")
	}
	h.tt.Type(strings.Repeat("\n下一段。", 35))
	h.settle()
	if r, ok := h.tt.TextCaret(); !ok || r.Y < 44 || r.Y+r.H > 500 {
		t.Fatal("caret is outside page", r)
	}
	h.shot("journal-long")
	h.btn("跳到展望")
	if r, ok := h.tt.TextCaret(); !ok || r.Y < 44 || r.Y+r.H > 500 || !h.tt.Focused("展望") {
		t.Fatal("cannot navigate a long journal", r)
	}
	h.tt.Resize(940, 700)
	h.settle()
	h.btn("跳到月报")
	h.btn("保存手记")
	if !strings.HasSuffix(h.field.Board.Periods["month/2028-02-01"].Reflection, "下一段。") {
		t.Fatal("wrong month")
	}
}

func TestJournalGuard(t *testing.T) {
	h := journalRig(t, "year", "2027-01-01")
	h.tt.Type("还没想好")
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.hasDraft() {
		t.Fatal("native undo left a phantom draft", h.input.Peek())
	}
	h.tt.Type("我希望给写作留出一些时间。")
	h.key(ui.KeyTab)
	h.tt.Type("今年的尝试")
	h.settle()
	h.shot("journal-year")
	h.key(ui.KeyEscape)
	if !h.hasDraft() || h.modal.Peek() != "discard" {
		t.Fatal("no discard guard")
	}
	h.btn("继续编辑")
	if h.body.Peek() != "今年的尝试" || h.input.Peek() != "我希望给写作留出一些时间。" {
		t.Fatal("discard prompt dropped words")
	}
	h.btn("关闭")
	h.btn("放弃")
	if _, exists := h.field.Board.Periods["year/2027-01-01"]; exists || len(h.undo) > 0 || h.hasDraft() {
		t.Fatal("discard published journal")
	}
}

func TestJournalWriteFailure(t *testing.T) {
	h := journalRig(t, "week", "2027-01-01")
	h.tt.Resize(320, 530)
	h.settle()
	h.tt.Type("跨年整理")
	h.key(ui.KeyTab)
	h.tt.Type("一起做了回顾")
	h.readErr = "存档已改变，请复制当前草稿。"
	h.btn("保存手记")
	if h.modal.Peek() != "week" || !h.hasDraft() || len(h.undo) != 0 || !h.tt.HasText(h.readErr) {
		t.Fatal(h.modal.Peek(), h.tt.Texts())
	}
	h.shot("journal-failure")
	h.btn("复制草稿")
	if copy := h.tt.Clipboard(); !strings.Contains(copy, "跨年整理") || !strings.Contains(copy, "一起做了回顾") || !strings.Contains(copy, "2027 年 1 月 3 日") {
		t.Fatal(copy)
	}
	h.readErr = ""
	h.tt.Key(ui.Ctrl, ui.KeyS)
	h.settle()
	if h.modal.Peek() != "" || h.field.Board.Periods["week/2026-12-28"].Reflection != "一起做了回顾" {
		t.Fatal("could not retry")
	}
}
