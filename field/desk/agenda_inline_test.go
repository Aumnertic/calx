package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestInlineCalendarEditingKeepsGridAndFocus(t *testing.T) {
	h := agendaRig(t)
	h.btn("管理日历")
	h.btn("添加日历")
	h.tt.Type("个人项目")
	h.btn("颜色 丁香")
	h.shot("calendar-inline-name")
	if !h.tt.Focused("日历名称") || len(h.field.Calendars) != 0 {
		t.Fatal("name focus lost or saved too early")
	}
	h.key(ui.KeyLeft)
	h.key(ui.KeyBackspace)
	if h.agenda.view != "week" || h.agenda.date != now {
		t.Fatal("background navigation was triggered")
	}
	h.key(ui.KeyEscape)
	if h.agenda.nameDraft != nil || h.agenda.panel.Peek() != "calendars" || len(h.field.Calendars) != 0 {
		t.Fatal("Escape didn't cancel just the name")
	}
	h.btn("添加日历")
	h.tt.Type("读书会")
	h.tt.Resize(390, 650)
	h.settle()
	h.shot("calendar-inline-narrow")
	h.key(ui.KeyEnter)
	if len(h.field.Calendars) != 1 || h.field.Calendars[0].Name != "读书会" || len(h.undo) != 1 {
		t.Fatal("draft lost across resize", h.field.Calendars)
	}
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "agenda" || h.agenda.panel.Peek() != "" {
		t.Fatal("left calendar instead of inline tool")
	}
}

func TestInlineTaskStripAndGrid(t *testing.T) {
	h := agendaRig(t)
	h.field.Board.Entries = append(h.field.Board.Entries, Entry{ID: "inline", Kind: "todo", Title: "日历待办", At: day(now)})
	h.agenda.reload(&h.field)
	h.showCalendarTask("inline")
	h.settle()
	h.btn("待办明天截止")
	bounds, found := h.tt.Find("待办时间轴")
	if !found {
		t.Fatal("missing strip")
	}
	pick := func(v float32) ui.Point { return ui.Point{X: bounds.X + bounds.W*v/24, Y: bounds.Center().Y} }
	h.tt.Drag(pick(9), pick(13))
	h.settle()
	d := h.agenda.taskDraft
	if d == nil || d.start.Peek() != "2026-12-27 09:00" || d.due.Peek() != "2026-12-27 13:00" || h.field.entry("inline").Due != "" {
		t.Fatal("strip selection", d.start.Peek(), d.due.Peek())
	}
	first, one := h.tt.Find("新建 2026-12-22 10:00 日程")
	last, two := h.tt.Find("新建 2026-12-22 11:00 日程")
	if !one || !two {
		t.Fatal("calendar grid unavailable")
	}
	h.tt.Drag(first.Center(), last.Center())
	h.settle()
	if d.start.Peek() != "2026-12-22 10:00" || d.due.Peek() != "2026-12-22 11:30" || h.modal.Peek() != "agenda" {
		t.Fatal("drag created unrelated event", d.start.Peek(), d.due.Peek(), h.modal.Peek())
	}
	h.btn("15 分")
	h.btn("1 小时")
	h.tt.Resize(375, 700)
	h.settle()
	h.shot("calendar-task-narrow")
	h.btn("保存待办日历")
	s := h.field.Schedules["inline"]
	if len(h.undo) != 1 || h.field.entry("inline").Due != "2026-12-22" || s.reminderText() != "60, 15" || s.Task.Due != "2026-12-22T11:30" {
		t.Fatal("lost draft", s)
	}
}

func TestInlineTaskGuardAndForeignSelection(t *testing.T) {
	e := Entry{ID: "A", Kind: "todo", Title: "检查设备时间", At: day(now)}
	f := empty()
	f.Board.Entries = []Entry{e}
	d := newTaskCalendarDraft(e, Schedule{}, now)
	d.zone.Set("America/New_York")
	d.applyLocalRange(calendarRange{now, now, 45, 120})
	if d.warning.Peek() != "" {
		t.Fatal(d.warning.Peek())
	}
	next, err := d.candidate(&f)
	if err != nil {
		t.Fatal(err)
	}
	s := next.Schedules[e.ID]
	due, err := s.taskInstant(s.Task.Due)
	if err != nil || !due.Equal(now.Add(2*time.Hour)) {
		t.Fatal("changed instant", err, due)
	}
	f.entry(e.ID).Title = "其他来源的新标题"
	if _, err = d.candidate(&f); err == nil {
		t.Fatal("stale draft overwrote external edit")
	}
}

func TestInlineRepeatDragAndRestore(t *testing.T) {
	h := agendaRig(t)
	h.btn("新建 2026-12-22 10:00 日程")
	h.tt.Type("练习")
	h.btn("重复 · 每天")
	h.btn("8 次")
	d := h.agenda.editor
	if d == nil || d.count.Peek() != "8" {
		t.Fatal("count selection missing")
	}
	at := func(key string) ui.Point {
		t.Helper()
		b, ok := h.tt.Find("跳过预览日期 " + key)
		if !ok {
			t.Fatal("missing preview", key)
		}
		return b.Center()
	}
	h.tt.Drag(at("2026-12-23"), at("2026-12-25"))
	h.settle()
	if len(d.exceptions) != 3 || !d.exceptions["2026-12-24"].Canceled {
		t.Fatal("range gesture", d.exceptions)
	}
	h.btn("恢复预览日期 2026-12-24")
	h.btn("更晚的重复日期")
	if !h.tt.HasText("12/29") {
		t.Fatal("missing occurrence on next page")
	}
	h.shot("calendar-repeat-range")
	h.btn("保存日程")
	if h.modal.Peek() != "agenda" {
		t.Fatal(h.modal.Peek())
	}
	e := h.field.Board.Entries[len(h.field.Board.Entries)-1]
	spec := h.field.Schedules[e.ID]
	if spec.Rule.Count != 8 || len(spec.Exceptions) != 2 || !spec.Exceptions["2026-12-25"].Canceled {
		t.Fatal("incorrect exceptions", spec)
	}
}

func TestInlineQuickSeedConsumed(t *testing.T) {
	h := agendaRig(t)
	h.agenda.quickSeed = "明天 16:30 读代码"
	h.openCalendarQuick()
	h.settle()
	if h.agenda.quickSeed != "" || !h.tt.HasText("16:30") || !h.tt.Focused("日程语句") {
		t.Fatal("seed not handed off")
	}
	h.key(ui.KeyEscape)
	if h.agenda.panel.Peek() != "" || h.modal.Peek() != "agenda" {
		t.Fatal("failed to dismiss")
	}
	h.key(ui.KeyQ)
	if h.agenda.panel.Peek() != "quick" || !h.tt.Focused("日程语句") {
		t.Fatalf("subsequent quick panel missing %q %v", h.agenda.panel.Peek(), h.tt.Focused("日程语句"))
	}
	if strings.Contains(strings.Join(h.tt.Texts(), ","), "明天 16:30 读代码") {
		t.Fatal("stale seed reappeared")
	}
	h.tt.Type("2026-12-29 15:00 读书会")
	h.key(ui.KeyEnter)
	if h.agenda.editor == nil || h.agenda.editor.title.Peek() != "读书会" {
		t.Fatal("input lost or background shortcut fired", h.modal.Peek(), h.agenda.panel.Peek(), h.tt.Texts())
	}
}
