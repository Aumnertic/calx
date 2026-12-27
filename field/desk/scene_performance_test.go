package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Counting work instead of wall time makes the redraw regression test
// independent of CPU speed and the display refresh rate.
func TestCalendarEntranceReusesGrid(t *testing.T) {
	h := setup(t)
	h.tt.SetScale(2)
	h.settle()
	h.tt.Key(ui.Cmd, ui.Key1)
	h.tt.Advance(130 * time.Millisecond)
	start := h.tt.Stats()
	before := h.scene.calendar.panel.Bounds()
	for range 7 {
		h.tt.Frame()
	}
	end := h.tt.Stats()
	if h.scene.calendar.panel.Bounds().W <= before.W {
		t.Fatal("calendar stopped expanding")
	}
	// A sub-frame hover or focus change may invalidate the bitmap, but
	// the animation alone must not paint all 336 slots every frame.
	if painted := end.Painted - start.Painted; painted >= 7*48*3 {
		t.Fatalf("repainted the grid during the spring: %d nodes", painted)
	}
	h.settle()
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Advance(55 * time.Millisecond)
	h.tt.Key(ui.Cmd, ui.Key1)
	h.tt.Resize(760, 590)
	h.tt.Advance(550 * time.Millisecond)
	c := h.scene.calendar
	if !c.panel.Valid() || c.panel.Bounds() != c.panel.LayoutBounds() || h.modal.Peek() != "agenda" {
		t.Fatal("resize or reversal left a stale calendar pose")
	}
	h.btn("新建 2026-12-22 13:00 日程")
	if h.modal.Peek() != "schedule" {
		t.Fatal("stale pointer target")
	}
}

func TestCalendarGridTransition(t *testing.T) {
	h := agendaRig(t)
	m := h.agenda
	h.tt.Key(0, ui.KeyM)
	h.tt.Frame()
	month := m.timeView
	if m.view != "month" || !month.Valid() || month.Bounds().Y >= month.LayoutBounds().Y {
		t.Fatalf("month didn't slide into place: %v vs %v", month.Bounds(), month.LayoutBounds())
	}
	y := month.Bounds().Y
	h.tt.Advance(46 * time.Millisecond)
	if month.Bounds().Y <= y || month.Bounds().Y >= month.LayoutBounds().Y {
		t.Fatal("grid jumped between endpoints", y, month.Bounds(), month.LayoutBounds())
	}
	h.shot("month-motion")
	// Replace a moving grid. The retired route must release hit targets.
	h.tt.Key(0, ui.KeyW)
	h.tt.Frame()
	if month.Valid() || m.view != "week" || m.timeView.Bounds().Y <= m.timeView.LayoutBounds().Y {
		t.Fatal("week did not replace month", m.view, m.timeView.Bounds())
	}
	h.settle()
	h.tt.Key(0, ui.KeyPageDown)
	h.tt.Frame()
	if m.timeView.Bounds().X <= m.timeView.LayoutBounds().X {
		t.Fatal("next week did not move horizontally", m.timeView.Bounds(), m.timeView.LayoutBounds())
	}
	h.tt.Key(0, ui.KeyPageUp)
	h.settle()
	if m.timeView.Bounds() != m.timeView.LayoutBounds() || m.date != now {
		t.Fatal(m.date, m.timeView.Bounds())
	}
	for _, system := range []bool{true, false} {
		h.field.Settings.ReducedMotion = !system
		h.tt.SetReduceMotion(system)
		for _, key := range []ui.Key{ui.KeyM, ui.KeyW} {
			h.tt.Key(0, key)
			h.tt.Frame()
			if m.timeView.Bounds() != m.timeView.LayoutBounds() {
				t.Fatal("reduced motion was ignored")
			}
		}
	}
}

func TestHomeSurvivesCalendarRoundTrip(t *testing.T) {
	h := setup(t)
	h.field = personal()
	h.field.Board.Entries = append(h.field.Board.Entries, Entry{Kind: "event", ID: "at-noon", Title: "午间讨论", At: "2026-12-26T12:00"})
	h.refresh()
	h.settle()
	first := &h.blocksCache[0]
	positions := &h.work.layout.positions[0]
	h.do("agenda", "")
	h.key(ui.KeyEscape)
	if len(h.blocksCache) == 0 || &h.blocksCache[0] != first || &h.work.layout.positions[0] != positions {
		t.Fatal("a same-week trip rebuilt the home view")
	}
	if h.work.book.week.next[0].id != "at-noon" {
		t.Fatal("missing next event")
	}
	h.do("agenda", "")
	h.persist = true
	h.calendarTick(now.Add(13 * time.Hour))
	h.persist = false
	h.key(ui.KeyEscape)
	if len(h.work.book.week.next) != 0 && h.work.book.week.next[0].id == "at-noon" {
		t.Fatal("elapsed event stayed on the home page")
	}
	h.do("agenda", "")
	h.btn("下一周")
	h.key(ui.KeyEscape)
	if h.work.book.week.first != monday(now).AddDate(0, 0, 7) {
		t.Fatal("week projection is stale")
	}
}

// The selected date and its hit boxes must survive viewport measurement in
// both an overflowing grid and a grid that fills a large desktop.
func TestCalendarOverviewGridStable(t *testing.T) {
	h := agendaRig(t)
	for _, size := range []ui.Size{{Width: 1410, Height: 980}, {Width: 390, Height: 485}} {
		h.tt.Resize(size.Width, size.Height)
		h.settle()
		for _, key := range []ui.Key{ui.KeyY, ui.KeyM} {
			before := len(h.tt.Remakes())
			h.tt.Key(0, key)
			h.settle()
			for _, r := range h.tt.Remakes()[before:] {
				// The outer page is replaced by navigation. Its child
				// grid may update crowded cells but should not retire
				// all the day buttons on measuring the viewport.
				if r.Remade() && r.Retired >= 28 && r.Inside != "" {
					t.Fatalf("month or year grid rebuilt after layout: %+v", r)
				}
			}
			button, ok := h.tt.Find("查看 " + day(h.agenda.date))
			if !ok || button.Empty() || button.Y < 0 || button.Y+button.H > size.Height {
				t.Fatalf("date outside %v: %+v", size, button)
			}
		}
	}
}

// Measure the real click through the whole spring, including any repaint
// after it settles. Exclude app startup, image readback and the return trip.
func BenchmarkPageEntrance(b *testing.B) {
	for _, name := range []string{"agenda", "directions", "weekJournal"} {
		b.Run(name, func(b *testing.B) {
			a := fresh(now)
			tt := ui.NewTester(a.mount, 1280, 800)
			defer tt.Close()
			tt.SetScale(2)
			tt.Advance(time.Second)
			var point ui.Point
			for _, h := range a.hits {
				if h.cmd == name {
					point = h.rect.Center()
					break
				}
			}
			if point.X == 0 {
				b.Fatal(name, "not mounted")
			}

			var nodes, painted, layers, frames, shaped int
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				start := tt.Stats()
				tt.ClickAt(point)
				tt.Advance(550 * time.Millisecond)
				end := tt.Stats()
				b.StopTimer()
				if a.modal.Peek() == "" {
					b.Fatal("missed the route")
				}
				nodes += end.Made - start.Made
				painted += end.Painted - start.Painted
				layers += end.Layers - start.Layers
				frames += end.Frames - start.Frames
				shaped += end.Shaped - start.Shaped
				tt.Key(0, ui.KeyEscape)
				tt.Advance(550 * time.Millisecond)
				if a.modal.Peek() != "" {
					b.Fatalf("did not dismiss %s", a.modal.Peek())
				}
				b.StartTimer()
			}
			b.ReportMetric(float64(nodes)/float64(b.N), "nodes/open")
			b.ReportMetric(float64(painted)/float64(b.N), "painted/open")
			b.ReportMetric(float64(layers)/float64(b.N), "layers/open")
			b.ReportMetric(float64(frames)/float64(b.N), "frames/open")
			b.ReportMetric(float64(shaped)/float64(b.N), "shaped/open")
		})
	}
}
