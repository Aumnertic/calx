package main

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type scheduleTarget struct {
	el     ui.Element
	date   time.Time
	minute int
}

type scheduleGhost struct {
	label string
	rect  box
}

func (m *agendaState) dropTarget(p ui.Point) (scheduleTarget, bool) {
	at := Pt{p.X, p.Y}
	// Timed slots may be scrolled under the fixed day header. Only
	// accept them where the ScrollView still shows the time axis.
	for _, slot := range m.targets {
		if !slot.el.Valid() || !inside(slot.el.Bounds(), at) {
			continue
		}
		if (slot.minute >= 0 || m.view == "week" || m.view == "month") && (!m.timeView.Valid() || !inside(m.timeView.Bounds(), at)) {
			continue
		}
		return slot, true
	}
	return scheduleTarget{}, false
}

func (m *agendaState) showDrag() {
	size := ui.Current().Size()
	ui.Dynamic(func() {
		ghost := m.drag.Get()
		if ghost.label == "" {
			return
		}
		rects := m.rangeCells
		if len(rects) == 0 {
			rects = []box{ghost.rect}
		}
		for _, r := range rects {
			ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(s.Px(r.X)), s.Top(s.Px(r.Y)), s.Width(s.Px(r.W)), s.Height(s.Px(r.H)),
				s.Background(violet.Alpha(.18)), s.BorderWidth(1), s.BorderColor(deep), s.Radius(6))
		}
		// Keep the duration beside the selection, including when the grid
		// is scrolled or the pointer is close to an edge of the window.
		at := dragCaption(size.Get(), ghost.rect)
		ui.Row().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(s.Px(at.X)), s.Top(s.Px(at.Y)), s.Width(s.Px(at.W)),
			s.Height(s.Px(at.H)), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Background(insetColor), s.BorderWidth(1), s.BorderColor(violet.Alpha(.65)), s.Padding(7, 12),
				s.MaxWidth(s.Px(at.W)), s.Radius(9), s.Shadow(s.BoxShadow{Y: 3, Blur: 10, Color: black.Alpha(.11)})).
				Children(func() { agendaLine(ghost.label, 13, ink, s.Medium) })
		})
	})
}

func dragCaption(view ui.Size, selected box) box {
	const pad, height = 8, 36
	width := max(0, min(352, view.Width-2*pad))
	x := max(pad, min(selected.X+(selected.W-width)/2, view.Width-width-pad))
	y := selected.Y - height - pad
	if y < pad {
		y = selected.Y + selected.H + pad
	}
	return box{X: x, Y: max(pad, min(y, view.Height-height-pad)), W: width, H: height}
}

// Pressing an appointment still previews it. A deliberate drag instead
// opens a draft with a proposed start and keeps the original untouched
// until saved. A moved occurrence defaults to changing only that date.
func (a *state) dragAgendaItem(button ui.Element, it agendaItem) {
	if it.kind != agendaEvent {
		return
	}
	m := a.agenda
	var anchor ui.Point
	var moving bool
	button.OnClick(func() {
		if !moving && a.modal.Peek() == "agenda" {
			m.inspect(it)
		}
		moving = false
	})
	button.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			anchor = ev.Window
			moving = false
		case ui.PointerMove:
			if !moving && math.Hypot(float64(anchor.X-ev.Window.X), float64(anchor.Y-ev.Window.Y)) < 7 {
				return
			}
			moving = true
			target, ok := m.dropTarget(ev.Window)
			if !ok {
				m.drag.Set(scheduleGhost{})
				return
			}
			text := day(target.date)
			if target.minute >= 0 {
				text += "  " + agendaClock(target.minute)
			}
			m.drag.Set(scheduleGhost{label: "改至  " + text, rect: target.el.Bounds()})
		case ui.PointerCancel:
			moving = false
			m.drag.Set(scheduleGhost{})
		case ui.PointerRelease:
			m.drag.Set(scheduleGhost{})
			if !moving {
				return
			}
			target, ok := m.dropTarget(ev.Window)
			if !ok || target.date == it.date && (target.minute == it.minute || target.minute < 0) {
				return
			}
			a.moveAppointment(it, target)
		}
	})
}

func (a *state) moveAppointment(it agendaItem, to scheduleTarget) {
	scope := scheduleSeries
	if a.field.Schedules[it.id].Rule.Frequency != "" {
		scope = scheduleOne
	}
	d := newScheduleEditor(&a.field, scope, it, "")
	current, err := parseSchedule(d.start.Peek(), d.end.Peek(), d.zone.Peek())
	if err != nil {
		a.openSchedule(d)
		a.formError.Set(err.Error())
		return
	}
	local := current.start.In(time.Local)
	// Moving a continuation keeps the selected segment on the target
	// date rather than shifting a multi-day appointment an extra day.
	date := to.date.AddDate(0, 0, -civilDays(local, it.date))
	text := day(date)
	if to.minute >= 0 {
		text += "T" + agendaClock(to.minute)
	} else if !current.allDay {
		text += "T" + local.Format("15:04:05.999999999")
	}
	start, err := scheduleParse(text, time.Local)
	if err != nil {
		a.openSchedule(d)
		a.formError.Set(fmt.Sprintf("不能拖到这个时刻，%v", err))
		return
	}
	v := current.starting(start.In(current.start.Location()))
	if to.minute >= 0 && current.allDay {
		v.allDay = false
	}
	d.allDay.Set(v.allDay)
	d.start.Set(scheduleClockText(scheduleStamp(v.start, v.allDay)))
	d.end.Set(scheduleClockText(scheduleStamp(v.end, v.allDay)))
	a.openSchedule(d)
}
