package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCalendarSpringReturnsToDate(t *testing.T) {
	h := canvasRig(t)
	const chosen = "2026-12-23"
	h.do("selectDate", chosen)
	p := h.pos("selectDate", chosen)
	h.tt.ClickAt(p)
	h.tt.Advance(65 * time.Millisecond)
	c := h.scene.calendar
	fraction := unit(c.travel.Peek())
	rect, layout := c.panel.Bounds(), c.panel.LayoutBounds()
	scale := 1 - .24*(1-fraction)
	if !(fraction > 0 && fraction < 1) || h.agenda.view != "day" || day(h.agenda.date) != chosen ||
		abs(rect.W-layout.W*scale) > .1 || abs(rect.X-p.X*(1-scale)) > .15 || h.area.Bounds().W >= layout.W {
		t.Fatal("calendar did not expand around the selected date", p, fraction, c.pivot, rect, layout)
	}
	h.shot("calendar-entering")
	h.settle()
	if c.panel.Bounds() != layout || c.travel.Peek() != 1 {
		t.Fatal(c.panel.Bounds(), layout)
	}
	h.key(ui.KeyRight)
	if day(h.agenda.date) != "2026-12-24" {
		t.Fatal(h.agenda.date)
	}
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Advance(80 * time.Millisecond)
	if c.travel.Peek() <= 0 || c.travel.Peek() >= 1 || h.v.Day != "2026-12-24" {
		t.Fatal(h.v, c.travel.Peek())
	}
	h.shot("calendar-leaving")
	h.settle()
	if c.panel.Valid() || h.area.Bounds() != layout || !h.tt.Focused("calx 原野") {
		t.Fatal("field not restored")
	}
	h.do("agenda", "")
	h.btn("下一天")
	h.key(ui.KeyW)
	h.btn("下一周")
	h.key(ui.KeyEscape)
	if day(h.v.Week) != "2026-12-28" || h.v.Day != "2027-01-01" || h.work.book.week.dayIndex(h.v.Day) < 0 {
		t.Fatal(h.v)
	}
}

func TestCalendarSpringRetainsCalendarDuringWriting(t *testing.T) {
	h := canvasRig(t)
	h.tt.ClickAt(h.pos("agenda", ""))
	h.tt.Advance(78 * time.Millisecond)
	c := h.scene.calendar
	first := c.panel
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Advance(37 * time.Millisecond)
	before := c.travel.Peek()
	h.tt.Key(ui.Cmd, ui.Key1)
	h.tt.Frame()
	if first != c.panel || before <= 0 || before >= 1 || abs(before-c.travel.Peek()) > .26 {
		t.Fatal("calendar jumped", before, c.travel.Peek())
	}
	h.settle()
	m := h.agenda
	h.tt.Key(0, ui.KeyN)
	h.tt.Advance(96 * time.Millisecond)
	if h.modal.Peek() != "schedule" || m != h.agenda || c.panel != first || c.panel.Bounds().X >= 0 || !m.returning {
		t.Fatal("lost calendar under editor", h.modal.Peek(), c.panel.Bounds())
	}
	h.shot("calendar-editor-entry")
	h.settle()
	h.key(ui.KeyEscape)
	if c.panel != first || c.panel.Bounds() != c.panel.LayoutBounds() || m.returning || h.modal.Peek() != "agenda" {
		t.Fatal("calendar was recreated", h.modal.Peek())
	}
	h.key(ui.KeyM)
	if m.view != "month" {
		t.Fatal("keyboard focus did not return")
	}
}

func TestDirectionFocusTransition(t *testing.T) {
	h := canvasRig(t)
	p := h.pos("directions", "direction")
	h.tt.ClickAt(p)
	h.tt.Advance(72 * time.Millisecond)
	w := h.scene
	bounds := w.sheet.Bounds()
	f := smooth(w.travel.Peek())
	scale := 1 - .29*(1-f)
	if !w.anchored || !(f > 0 && f < 1) || abs(bounds.X-p.X*(1-scale)) > .1 || abs(bounds.Y-p.Y*(1-scale)) > .1 || abs(bounds.W-h.size.X*scale) > .1 {
		t.Fatal(w.anchored, f, bounds, p)
	}
	h.shot("goals-entering")
	h.settle()
	h.shot("goals-focused")
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Advance(77 * time.Millisecond)
	if w.travel.Peek() <= 0 || w.travel.Peek() >= 1 || h.modal.Peek() != "" {
		t.Fatal(w.travel.Peek(), h.modal.Peek())
	}
	h.shot("goals-leaving")
	h.settle()
	if !h.tt.Focused("calx 原野") || w.sheet.Valid() {
		t.Fatal("field not restored")
	}
}

func TestCalendarAndDirectionsReduceMotion(t *testing.T) {
	for _, system := range []bool{true, false} {
		h := canvasRig(t)
		h.tt.SetReduceMotion(system)
		h.field.Settings.ReducedMotion = !system
		h.tt.ClickAt(h.pos("directions", "direction"))
		h.tt.Frame()
		if h.scene.travel.Peek() != 1 {
			t.Fatal("goal entrance", system)
		}
		h.tt.Key(0, ui.KeyEscape)
		h.tt.Frame()
		if h.scene.travel.Peek() != 0 || h.scene.sheet.Valid() {
			t.Fatal("goal return", system)
		}
		h.tt.ClickAt(h.pos("agenda", ""))
		h.tt.Frame()
		c := h.scene.calendar
		if c.travel.Peek() != 1 || !c.panel.Valid() {
			t.Fatal("calendar entrance", system)
		}
		h.tt.Key(0, ui.KeyEscape)
		h.tt.Frame()
		if c.travel.Peek() != 0 || c.panel.Valid() {
			t.Fatal("calendar return", system)
		}
	}
}
