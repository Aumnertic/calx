package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Measure opening and refreshing the mounted grid, including the frame
// that receives its viewport size. Do not time the exit animation.
func BenchmarkCalendarWeek(b *testing.B) { benchmarkCalendarGrid(b, "week") }
func BenchmarkCalendarDay(b *testing.B)  { benchmarkCalendarGrid(b, "day") }

func benchmarkCalendarGrid(b *testing.B, view string) {
	for _, action := range []string{"Open", "Refresh"} {
		b.Run(action, func(b *testing.B) {
			a := fresh(now)
			tt := ui.NewTester(a.mount, 1410, 920)
			defer tt.Close()
			tt.SetReduceMotion(true)
			tt.Frame()
			open := a.openAgenda
			if view == "day" {
				open = func() { a.openAgendaAt(now) }
			}
			open()
			tt.Frame()
			tt.Frame()
			b.ReportAllocs()
			for b.Loop() {
				if action == "Open" {
					b.StopTimer()
					tt.Key(0, ui.KeyEscape)
					tt.Advance(500 * time.Millisecond)
					b.StartTimer()
					open()
				} else {
					a.agenda.refresh()
				}
				tt.Frame()
				tt.Frame()
			}
		})
	}
}

func TestWeekGridSingleMount(t *testing.T) {
	h := setup(t)
	h.tt.SetReduceMotion(true)
	h.tt.Frame()
	n := len(h.tt.Remakes())
	h.openAgenda()
	h.tt.Frame()
	m := h.agenda
	const targets = 7 * 49 // All-day slot plus 48 half hours each day.
	if len(m.targets) != targets {
		t.Fatalf("got %d week targets on first frame", len(m.targets))
	}
	last := m.targets[targets-1].el
	initial := last.LayoutBounds()
	h.settle()
	if last != m.targets[targets-1].el || initial != last.LayoutBounds() {
		t.Fatal("week grid shifted or was replaced after measurement")
	}
	for _, change := range h.tt.Remakes()[n:] {
		if change.Remade() && change.Retired >= targets {
			t.Fatalf("opening the calendar retired a full week of targets: %+v", change)
		}
	}
	for i, slot := range m.targets {
		date := monday(m.date).AddDate(0, 0, i/49)
		minute := (i%49 - 1) * 30
		at := "全天"
		if minute >= 0 {
			at = agendaClock(minute)
		}
		label := "新建 " + day(date) + " " + at + " 日程"
		bounds, ok := h.tt.Find(label)
		if !ok || bounds.Empty() || bounds != slot.el.Bounds() {
			t.Fatal("missing or misplaced slot", label, bounds, slot.el.Bounds())
		}
	}
}

func TestWeekGridShortViewport(t *testing.T) {
	h := agendaRig(t)
	m := h.agenda
	for _, width := range []float32{900, 390} {
		h.tt.Resize(width, 390)
		h.settle()
		if ui.Untrack(m.hours.MaxY) <= 0 {
			t.Fatal("short week lost scroll extent")
		}
		for _, offset := range []int{6, 0, 5} {
			date := monday(m.date).AddDate(0, 0, offset)
			m.choose(date)
			h.settle()
			viewport := m.timeView.Bounds()
			target := calendarPoint(h, "新建 "+day(date)+" 全天 日程")
			if target.Y < viewport.Y || target.Y > viewport.Y+viewport.H {
				t.Fatal("selected date outside scroll view", width, date, viewport, target)
			}
		}
	}
	h.tt.Resize(1410, 920)
	h.settle()
	if ui.Untrack(m.hours.MaxY) != 0 || ui.Untrack(m.hours.Y) != 0 || len(m.targets) != 7*49 {
		t.Fatal("large week retained scroll offset or stale targets")
	}
}
