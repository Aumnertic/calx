package main

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// A selection includes every half hour touched by the drag. Only the
// first and last civil times are stored, so a midnight boundary does
// not move when the machine changes its daylight-saving offset.
type calendarRange struct {
	first, last time.Time
	from, until int
}

func rangeFromSlots(a, b scheduleTarget) (calendarRange, bool) {
	if (a.minute < 0) != (b.minute < 0) {
		return calendarRange{}, false
	}
	if a.minute < 0 {
		if b.date.Before(a.date) {
			a, b = b, a
		}
		return calendarRange{a.date, b.date, -1, -1}, true
	}
	if a.date != b.date {
		return calendarRange{}, false
	}
	return calendarRange{a.date, a.date, min(a.minute, b.minute), max(a.minute, b.minute) + 30}, true
}

func (r calendarRange) stamps() (string, string) {
	if r.from < 0 {
		return day(r.first), day(r.last.AddDate(0, 0, 1))
	}
	first := day(r.first) + " " + agendaClock(r.from)
	until := day(r.last.AddDate(0, 0, r.until/1440)) + " " + agendaClock(r.until%1440)
	return first, until
}

func (r calendarRange) label() string {
	if r.from < 0 {
		return fmt.Sprintf("%s  —  %s   ·   %d 天", day(r.first), day(r.last), 1+civilDays(r.first, r.last))
	}
	length := r.until - r.from
	duration := fmt.Sprintf("%d 分钟", length)
	if length%60 == 0 {
		duration = fmt.Sprintf("%d 小时", length/60)
	}
	return fmt.Sprintf("%s   %s – %s   ·   %s", day(r.first), agendaClock(r.from), agendaClock(r.until), duration)
}

func (r calendarRange) contains(slot scheduleTarget) bool {
	if r.from < 0 {
		return slot.minute < 0 && !slot.date.Before(r.first) && !slot.date.After(r.last)
	}
	return slot.date == r.first && slot.minute >= r.from && slot.minute < r.until
}

func (a *state) startRange(r calendarRange) {
	first, until := r.stamps()
	m := a.agenda
	if m.panel.Peek() == "calendarTask" && m.taskDraft != nil {
		m.taskDraft.applyLocalRange(r)
		return
	}
	m.date, m.wantedDay = r.first, r.first.Day()
	if r.from >= 0 {
		m.minute = r.from
	}
	d := newScheduleEditor(&a.field, scheduleCreate, agendaItem{}, first)
	d.end.Set(until)
	d.initial = ui.Untrack(d.read)
	a.openSchedule(d)
}

func calendarCover(a, b box) box {
	left, top := min(a.X, b.X), min(a.Y, b.Y)
	return box{X: left, Y: top, W: max(a.X+a.W, b.X+b.W) - left, H: max(a.Y+a.H, b.Y+b.H) - top}
}

func (m *agendaState) previewRange(span calendarRange, first, last scheduleTarget) {
	if span.from >= 0 {
		m.drag.Set(scheduleGhost{label: span.label(), rect: calendarCover(first.el.Bounds(), last.el.Bounds())})
		return
	}
	// Month ranges can wrap across weeks. Draw one highlight for each
	// selected cell and avoid highlighting unrelated days in between.
	var selected []box
	for _, target := range m.targets {
		if target.el.Valid() && span.contains(target) {
			selected = append(selected, target.el.Bounds())
		}
	}
	if len(selected) == 0 {
		return
	}
	m.rangeCells = selected
	m.drag.Set(scheduleGhost{label: span.label(), rect: last.el.Bounds()})
}

func (m *agendaState) hideRange() {
	m.rangeCells = nil
	m.drag.Set(scheduleGhost{})
}

// Existing appointments own their own pointer recognizer. The slot is
// underneath the label, never its parent, so an edit cannot start a range.
func (a *state) calendarSelection(slot scheduleTarget) {
	m := a.agenda
	var origin ui.Point
	var selecting bool
	slot.el.OnClick(func() {
		if !selecting && a.modal.Peek() == "agenda" {
			if m.panel.Peek() == "calendarTask" && m.taskDraft != nil {
				m.taskDraft.applyLocalRange(calendarRange{slot.date, slot.date, slot.minute, slot.minute})
				return
			}
			a.newAgendaEvent(slot.date, slot.minute)
		}
		selecting = false
	})
	slot.el.OnPointer(func(e ui.PointerEvent) {
		if e.Button != 0 || a.agenda != m {
			return
		}
		switch e.Kind {
		case ui.PointerPress:
			origin = e.Window
			selecting = false
		case ui.PointerCancel:
			selecting = false
			m.hideRange()
		case ui.PointerMove, ui.PointerRelease:
			if !selecting && math.Hypot(float64(origin.X-e.Window.X), float64(origin.Y-e.Window.Y)) < 6 {
				return
			}
			selecting = true
			target, ok := m.dropTarget(e.Window)
			if !ok {
				m.hideRange()
				return
			}
			span, ok := rangeFromSlots(slot, target)
			if !ok {
				m.hideRange()
				return
			}
			if e.Kind == ui.PointerMove {
				m.previewRange(span, slot, target)
			} else {
				m.hideRange()
				if a.modal.Peek() == "agenda" {
					a.startRange(span)
				}
			}
		}
	})
}
