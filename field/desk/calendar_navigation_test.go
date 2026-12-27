package main

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestCalendarFiveScales(t *testing.T) {
	h := agendaRig(t)
	m := h.agenda
	check := func(mode, date string) {
		t.Helper()
		if m.view != mode || day(m.date) != date {
			t.Fatal(m.view, m.date, "want", mode, date)
		}
	}
	h.key(ui.KeyY)
	check("year", "2026-12-26")
	h.shot("calendar-year")
	h.btn("下一年")
	h.btn("下一年")
	h.btn("查看 2028-02-29")
	check("week", "2028-02-29")
	h.key(ui.KeyBackspace)
	check("month", "2028-02-29")
	h.btn("展开 2028-02-14 这一周")
	check("week", "2028-02-15")
	h.key(ui.KeyEnter)
	check("day", "2028-02-15")
	h.key(ui.KeyBackspace)
	h.key(ui.KeyBackspace)
	h.key(ui.KeyBackspace)
	check("year", "2028-02-15")
	h.key(ui.KeyT)
	h.key(ui.KeyEnter)
	check("month", "2026-12-26")
	h.btn("查看 2026-12-24")
	check("month", "2026-12-24")
	h.key(ui.KeyEnter)
	h.key(ui.KeyDown)
	check("week", "2026-12-25")
	h.key(ui.KeyRight)
	h.key(ui.KeyEnter)
	if h.modal.Peek() != "schedule" || m.editor.start.Peek() != "2026-12-25 09:30" {
		t.Fatal("cursor", h.modal.Peek())
	}
	h.key(ui.KeyEscape)
	h.btn("日程视图")
	h.shot("calendar-list")
	check("list", "2026-12-25")
	h.btn("2026-12-26 活动 09:46 跟进开放书目的分类讨论")
	start, n := m.bounds()
	if n != 14 || day(start) != "2026-12-25" || m.date != now {
		t.Fatal(start, n, m.date)
	}
	h.key(ui.KeyEscape)
	h.btn("下两周")
	check("list", "2027-01-08")
	h.btn("上两周")
	check("list", "2026-12-25")
	h.tt.Resize(390, 844)
	h.settle()
	h.shot("calendar-list-phone")
	h.btn("年视图")
	h.shot("calendar-year-phone")
}

func TestCalendarReturnFromContext(t *testing.T) {
	h := agendaRig(t)
	m := h.agenda
	h.filterAgenda(agendaFilter{query: "开放书目"})
	h.key(ui.KeyD)
	h.btn("2026-12-26 活动 09:46 跟进开放书目的分类讨论")
	before := m.bookmark()
	h.btn("查看关系")
	h.key(ui.KeyBackspace)
	m = h.agenda
	if h.modal.Peek() != "agenda" || !m.inspecting || m.view != before.view || m.selected.id != before.selected.id || m.filter != before.filter || m.date != before.date || ui.Untrack(m.hours.Y) != before.hours {
		t.Fatalf("return %+v => %+v / %s", before, m.bookmark(), h.modal.Peek())
	}
	h.key(ui.KeyEscape)
	h.btn("查看本周回顾")
	if h.v.Page != "week" || h.modal.Peek() != "" {
		t.Fatal(h.v)
	}
	h.key(ui.KeyBackspace)
	if h.modal.Peek() != "agenda" || h.agenda.view != "day" {
		t.Fatal("lost calendar", h.v, h.modal.Peek())
	}
}
func calendarPoint(h harness, name string) ui.Point {
	h.t.Helper()
	rect, ok := h.tt.Find(name)
	if !ok {
		h.t.Fatalf("missing %q", name)
	}
	return rect.Center()
}

func TestCalendarDrawRange(t *testing.T) {
	h := agendaRig(t)
	m := h.agenda
	from := calendarPoint(h, "新建 2026-12-22 16:30 日程")
	to := calendarPoint(h, "新建 2026-12-22 13:00 日程")
	h.tt.PressButton(from, 0, 1)
	h.tt.MoveTo(to)
	h.settle()
	if m.drag.Peek().label == "" {
		t.Fatal("missing sweep preview")
	}
	h.shot("calendar-range")
	h.tt.ReleaseButton(to, 0)
	h.settle()
	verify := func(begin, end string) {
		t.Helper()
		if h.modal.Peek() != "schedule" || m.editor == nil || m.editor.start.Peek() != begin || m.editor.end.Peek() != end || len(h.undo) != 0 {
			t.Fatalf("expected a draft, got %s, %+v (%d edits)", h.modal.Peek(), m.editor, len(h.undo))
		}
		h.key(ui.KeyEscape)
	}
	verify("2026-12-22 13:00", "2026-12-22 17:00")
	h.key(ui.KeyD)
	from = calendarPoint(h, "新建 2026-12-22 10:00 日程")
	to = calendarPoint(h, "新建 2026-12-22 11:30 日程")
	h.tt.Drag(from, to)
	h.settle()
	verify("2026-12-22 10:00", "2026-12-22 12:00")
	h.key(ui.KeyM)
	from = calendarPoint(h, "新建 2026-12-30 全天 日程")
	to = calendarPoint(h, "新建 2027-01-01 全天 日程")
	h.tt.Drag(from, to)
	h.settle()
	verify("2026-12-30", "2027-01-02")
}

func TestCalendarDragEdges(t *testing.T) {
	a := scheduleTarget{date: parseDay("2026-12-31"), minute: 1410}
	b := a
	b.minute = 1320
	r, ok := rangeFromSlots(a, b)
	first, last := r.stamps()
	if !ok || first != "2026-12-31 22:00" || last != "2027-01-01 00:00" {
		t.Fatal(r, first, last)
	}
	b.date = parseDay("2027-01-01")
	if _, ok = rangeFromSlots(a, b); ok {
		t.Fatal("crossed rows by mistake")
	}
	b.minute = -1
	if _, ok = rangeFromSlots(a, b); ok {
		t.Fatal("mixed all-day and timed")
	}
	a.minute = -1
	r, ok = rangeFromSlots(b, a)
	first, last = r.stamps()
	if !ok || first != "2026-12-31" || last != "2027-01-02" {
		t.Fatal(r, first, last)
	}
	labels := weekLabels([]agendaItem{{minute: 0}, {minute: 400}, {minute: 1230}, {minute: 1420}, {minute: 1439}}, 200)
	if len(labels) != 3 || len(labels[2].items) != 3 {
		t.Fatal(labels)
	}
}

func TestCalendarStartupAndDefaults(t *testing.T) {
	h := setup(t)
	h.openSettings()
	h.settle()
	h.btn("日历")
	h.btn("启动时打开日历")
	h.btn("月视图")
	h.btn("14:00")
	h.btn("3 小时")
	h.shot("calendar-settings")
	h.btn("保存设置")
	a := fresh(now)
	a.field = h.field.clone()
	tt := ui.NewTester(a.mount, 1110, 820)
	defer tt.Close()
	tt.Frame()
	tt.Advance(time.Second)
	if a.modal.Peek() != "agenda" || a.agenda.view != "month" {
		t.Fatal("startup", a.field.Settings, a.modal.Peek())
	}
	if err := tt.Click("新建日程"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	d := a.agenda.editor
	if d == nil || d.start.Peek() != "2026-12-26 14:00" || d.end.Peek() != "2026-12-26 17:00" {
		t.Fatal("defaults", d)
	}
}
func TestCalendarKeyboardShortcuts(t *testing.T) {
	h := setup(t)
	for i, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5} {
		h.tt.Key(ui.Cmd, k)
		h.settle()
		if h.modal.Peek() != "agenda" || h.agenda.view != []string{"week", "month", "day", "year", "list"}[i] {
			t.Fatal(i, h.modal.Peek())
		}
	}
}

func TestCalendarCaptionFollowsDrag(t *testing.T) {
	h := agendaRig(t)
	sweep := func(start, end string, width float32, name string) {
		t.Helper()
		from := calendarPoint(h, "新建 "+start+" 日程")
		to := calendarPoint(h, "新建 "+end+" 日程")
		h.tt.PressButton(from, 0, 1)
		h.tt.MoveTo(to)
		h.settle()
		ghost := h.agenda.drag.Peek()
		r, ok := h.tt.Find(ghost.label)
		h.shot(name)
		if ghost.label == "" || !ok || r.X < 8 || r.X+r.W > width-8 || r.Y < 8 || r.Y+r.H >= ghost.rect.Y || ghost.rect.Y-r.Y-r.H > 32 {
			t.Fatalf("%s: caption %q at %+v, selection %+v", name, ghost.label, r, ghost.rect)
		}
		if width > 740 && (r.Center().X < ghost.rect.X || r.Center().X > ghost.rect.X+ghost.rect.W) {
			t.Fatalf("caption %v should follow %v", r, ghost.rect)
		}
		if len(h.agenda.rangeCells) > 1 && ghost.rect.Center() != to {
			t.Fatalf("caption did not follow last hovered date: %v, %v", ghost.rect, to)
		}
		h.tt.ReleaseButton(to, 0)
		h.settle()
		if h.modal.Peek() != "schedule" || h.agenda.drag.Peek().label != "" {
			t.Fatalf("release did not leave the drag preview: %q", h.modal.Peek())
		}
		h.key(ui.KeyEscape)
	}
	sweep("2026-12-22 13:00", "2026-12-22 16:30", 1410, "range-wide")
	h.tt.Resize(320, 810)
	h.settle()
	sweep("2026-12-22 全天", "2026-12-26 全天", 320, "range-narrow")
	view := ui.Size{Width: 320, Height: 660}
	slot := box{X: 310, Y: 19, W: 6, H: 54}
	if r := dragCaption(view, slot); r.Y < slot.Y+slot.H || r.X < 8 || r.X+r.W > view.Width-8 {
		t.Fatalf("caption at the top right should flip below the selection: %v", r)
	}
}
