package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestAlmanacLayout(t *testing.T) {
	h := canvasRig(t)
	h.shot("home")
	h.do("selectDate", "2026-12-26")
	h.shot("picked")
	h.do("selectDate", "")
	h.do("flipWeek", "next")
	h.tt.Advance(time.Second)
	h.shot("next")
	h.do("flipWeek", "today")
	h.tt.Resize(390, 844)
	h.tt.Advance(time.Second)
	h.shot("narrow")
	h.tt.Resize(850, 660)
	h.tt.Advance(time.Second)
	h.shot("medium")
	h.tt.Resize(1290, 887)
	h.tt.Advance(time.Second)
	h.shot("desktop")
	h.do("open", "learn")
	h.shot("learn")
	h.do("row", "mini")
	h.shot("mini")
	h.tt.Key(ui.Shift, ui.KeyE)
	h.tt.Advance(time.Second)
	h.shot("write")
	h.key(ui.KeyEscape)
	h.tt.Advance(time.Second)
	if h.v.ID != "mini" {
		t.Fatal(h.v)
	}
}

func TestWeekProjectionUsesEvidence(t *testing.T) {
	f := personal()
	w := f.weekPage(now, now)
	if w.directionID != "direction" || len(w.progress) != 3 || w.days[5].activities != 3 || len(w.next) != 1 || w.next[0].id != "exchange" {
		t.Fatalf("%+v", w)
	}
	first := w.first
	f.Directions = map[string][]string{weekKey(now): {"restart"}}
	if got := f.weekPage(now, now); got.directionID != "restart" || got.direction != f.entry("restart").Title {
		t.Fatal(got.direction)
	}
	f.Board.Periods[weekKey(now)] = Journal{Outlook: "\n## 读一个模块\n不赶进度", Reflection: "暂留"}
	if got := f.weekPage(now, now); got.direction != "读一个模块" || got.directionID != "" {
		t.Fatal(got.direction)
	}
	week := f.weekPage(first.AddDate(0, 0, 7), now)
	if len(week.progress) != 0 || len(week.next) != 1 || week.days[0].reviews != 1 {
		t.Fatal("future week", week)
	}
	empty := f.weekPage(parseDay("2027-02-21"), now)
	if len(empty.next) != 0 || len(empty.progress) != 0 || empty.direction != "" {
		t.Fatal("invented progress", empty)
	}
	if got := f.weekPage(parseDay("2027-03-28"), parseDay("2027-03-28")); len(got.next) != 1 || got.next[0].id != "exchange" {
		t.Fatal("lost an overdue review")
	}
}
func TestWeekProjectionMidnightAndRecurring(t *testing.T) {
	f := scheduledField(t, "2026-12-25T22:00", Schedule{End: "2026-12-26T00:00", Rule: ScheduleRule{Frequency: "daily", Interval: 1, Count: 4}})
	before := syncFingerprint(f)
	w := f.weekPage(now, now)
	if w.days[4].scheduled != 1 || w.days[5].scheduled != 1 || w.days[6].scheduled != 1 || len(w.next) != 3 || len(w.progress) != 0 || before != syncFingerprint(f) {
		t.Fatal(w)
	}
	after := f.weekPage(now, now.Add(23*time.Hour))
	if len(after.next) != 2 || after.next[0].date != "2026-12-27" {
		t.Fatal(after.next)
	}
}
func TestCalendarLiveBoundaryProtectsDraft(t *testing.T) {
	h := setup(t)
	h.today = parseDay("2026-12-27").Add(23*time.Hour + 59*time.Minute)
	h.persist = true
	next := h.today.Add(time.Minute)
	h.calendarTick(next)
	if h.v.Week != next || h.today != next {
		t.Fatal("failed to roll over", h.v.Week, h.today)
	}
	h.openAgendaAt(next)
	h.settle()
	h.key(ui.KeyN)
	d := h.agenda.editor
	at := d.start.Peek()
	h.calendarTick(next.AddDate(0, 0, 7))
	if d.start.Peek() != at || h.v.Week != next || h.agenda.today != next.AddDate(0, 0, 7) {
		t.Fatal("date shift while writing")
	}
	h.persist = false
	h.key(ui.KeyEscape)
	if h.agenda.date != next {
		t.Fatal("overwrote selected day")
	}
}
func TestCalendarCompactSelectedMonth(t *testing.T) {
	h := agendaRig(t)
	h.tt.Resize(390, 844)
	h.key(ui.KeyY)
	h.settle()
	if pos := calendarPoint(h, "查看 2026-12-26"); pos.Y < 120 || pos.Y >= 843 {
		t.Fatal("selected day is outside the viewport", pos, ui.Untrack(h.agenda.month.Y))
	}
	h.shot("calendar-mobile-december")
}
