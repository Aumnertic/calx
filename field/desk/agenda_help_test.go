package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCalendarKeyboardHelpAndFocus(t *testing.T) {
	h := agendaRig(t)
	for _, tc := range []struct {
		key   ui.Key
		panel string
	}{
		{ui.KeyC, "calendars"}, {ui.KeyI, "ical"}, {ui.KeyR, "reminders"}, {ui.KeyZ, "zones"}, {ui.KeyP, "plans"}, {ui.KeyQ, "quick"}, {ui.KeyF, "filter"}, {ui.KeyG, "jump"}, {ui.KeyB, "free"},
	} {
		h.key(tc.key)
		if h.agenda.panel.Peek() != tc.panel {
			t.Fatalf("expected %s, got %s", tc.panel, h.agenda.panel.Peek())
		}
		h.key(ui.KeyEscape)
		if h.modal.Peek() != "agenda" || h.agenda.panel.Peek() != "" {
			t.Fatal("Escape left the calendar", tc.panel)
		}
	}
	h.tt.Key(ui.Shift, ui.KeySlash)
	h.settle()
	if h.agenda.panel.Peek() != "help" || !h.tt.HasText("日历文件 ICS / CSV") {
		t.Fatal("missing help")
	}
	h.shot("calendar-shortcuts")
	h.btn("日历与待办")
	h.shot("calendar-tools-help")
	h.btn("从帮助管理日历")
	h.btn("添加日历")
	h.tt.Type("一组字母 C R Z Q I")
	if h.agenda.panel.Peek() != "calendars" || h.agenda.nameDraft.name.Peek() != "一组字母 C R Z Q I" {
		t.Fatal("active input unexpectedly fired a shortcut")
	}
	h.key(ui.KeyEscape)
	h.key(ui.KeyEscape)
	h.tt.Key(ui.Cmd, ui.KeySlash)
	h.settle()
	if h.agenda.panel.Peek() != "help" {
		t.Fatal("shortcut after closing inline editor")
	}
	h.btn("安排日程")
	h.btn("从帮助快速录入")
	if !h.tt.Focused("日程语句") {
		t.Fatal("missing quick input")
	}
	h.key(ui.KeyEscape)
	for _, g := range calendarGestures() {
		if !slices.Contains(gestures(), g) || !strings.Contains(g.group, "日历") {
			t.Fatal("keyboard search missing gesture", g)
		}
	}
	if writes := h.tt.OwnedWrites(); len(writes) > 0 {
		t.Fatal(writes)
	}
}

func TestSchedulePreviewTracksSeriesAndChanges(t *testing.T) {
	f := empty()
	d := newScheduleEditor(&f, scheduleCreate, agendaItem{}, "2026-12-22 10:00")
	d.frequency.Set("weekly")
	d.weekdays.Set(1<<2 | 1<<4)
	d.end.Set("10:45")
	v, err := d.readClock().span()
	if err != nil {
		t.Fatal(err)
	}
	initial := f.appointmentPreview(d, v)
	if !initial.series || len(initial.current) != 2 {
		t.Fatal(initial.current)
	}
	d.toggleSkips([]time.Time{parseDay("2026-12-24")})
	if after := f.appointmentPreview(d, v); len(after.current) != 1 {
		t.Fatal("canceled day still displayed", after.current)
	}
	d.exceptions["2026-12-24"] = ScheduleException{At: "2026-12-25T11:45", Title: "移动到周五"}
	after := f.appointmentPreview(d, v)
	if len(after.current) != 2 || after.current[1].title(&f) != "移动到周五" || day(after.current[1].date) != "2026-12-25" {
		t.Fatal(after.current)
	}
	d.exceptions = nil
	if err := d.chooseLocalDay(parseDay("2026-12-23"), -1); err != nil {
		t.Fatal(err)
	}
	if d.weekdays.Peek() != 1<<3|1<<4 {
		t.Fatal("first day change lost other weekdays")
	}
}
