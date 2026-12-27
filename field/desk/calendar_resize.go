package main

import (
	"errors"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Edge drags change only one endpoint. Resolve a movement against the
// current rail, rather than the label, whose minimum size is for reading.
type appointmentEdge struct {
	item       agendaItem
	start      bool
	horizontal bool
}

func (edge appointmentEdge) editable() bool {
	it := edge.item
	if it.kind != agendaEvent || it.minute < 0 || it.done {
		return false
	}
	if it.event == nil {
		return !edge.start
	}
	if edge.start {
		return day(it.event.start.In(time.Local)) == day(it.date)
	}
	return it.event.end.IsZero() || day(it.event.end.In(time.Local).Add(-time.Nanosecond)) == day(it.date)
}
func (edge appointmentEdge) scope(f *Field) scheduleScope {
	if f.Schedules[edge.item.id].Rule.Frequency != "" {
		return scheduleOne
	}
	return scheduleSeries
}
func (edge appointmentEdge) name() string {
	if edge.start {
		return "开始"
	}
	return "结束"
}

func (edge appointmentEdge) minute(at ui.Point, target scheduleTarget) int {
	m := target.minute
	r := target.el.Bounds()
	if edge.horizontal {
		if at.X > r.X+r.W/2 {
			m += 30
		}
	} else if at.Y > r.Y+r.H/2 {
		m += 30
	}
	return m
}

func (edge appointmentEdge) proposal(f *Field, target scheduleTarget, minute int) (scheduleSpan, error) {
	it := edge.item
	reject := func(text string) (scheduleSpan, error) { return scheduleSpan{}, errors.New(text) }
	if target.date != it.date || target.minute < 0 || minute < 0 || minute > 1440 {
		return reject("请在同一天内调整端点，跨日请在编辑器修改")
	}
	var current scheduleSpan
	if it.event != nil {
		current = it.event.scheduleSpan
	} else {
		e := f.entry(it.id)
		if e == nil {
			return reject("日程已移除")
		}
		v, err := parseSchedule(e.At, "", "")
		if err != nil {
			return scheduleSpan{}, err
		}
		current = v
	}
	t, err := scheduleParse(freeStamp(it.date, minute), time.Local)
	if err != nil {
		return scheduleSpan{}, err
	}
	if edge.start {
		if current.end.IsZero() || !t.Before(current.end) {
			return reject("开始应早于结束")
		}
		current.start = t.In(current.start.Location())
	} else {
		if !t.After(current.start) {
			return reject("结束应晚于开始")
		}
		current.end = t.In(current.start.Location())
	}
	return current, nil
}

func (edge appointmentEdge) ghost(target scheduleTarget, v scheduleSpan) scheduleGhost {
	r := target.el.Bounds()
	start, end := v.start.In(time.Local), v.end.In(time.Local)
	from, to := start.Hour()*60+start.Minute(), end.Hour()*60+end.Minute()
	if day(start) != day(target.date) {
		from = 0
	}
	if day(end) != day(target.date) {
		to = 1440
	}
	axis := r.H
	if edge.horizontal {
		axis = r.W
	}
	offset := float32(from-target.minute) * axis / 30
	length := float32(to-from) * axis / 30
	if edge.horizontal {
		r.X += offset
		r.W = length
	} else {
		r.Y += offset
		r.H = length
	}
	return scheduleGhost{rect: r, label: agendaClock(from) + " – " + agendaClock(to) + "    " + scheduleLength(v)}
}

func (a *state) resizeHandle(edge appointmentEdge, style s.Attr, tone col) {
	if !edge.editable() {
		return
	}
	m := a.agenda
	hint := "拖动调整" + edge.name() + "时间"
	el := ui.Box().Role(ui.RoleButton).Label("调整"+edge.name()+" "+edge.item.label(&a.field)).
		Tooltip(hint).Style(style, s.Position(s.Absolute), s.Radius(3), s.Hover(s.Background(tone.Alpha(.43))), s.Align(s.Center), s.Justify(s.Center))
	if edge.horizontal {
		el.Style(s.Cursor(s.CursorResizeEW))
	} else {
		el.Style(s.Cursor(s.CursorResizeNS))
	}
	el.Children(func() {
		w, h := float32(20), float32(2)
		if edge.horizontal {
			w, h = 4, 6
		}
		ui.Box().IgnoreInput(true).Style(s.Width(s.Px(w)), s.Height(s.Px(h)), s.Radius(2), s.Background(tone.Alpha(.82)))
	})
	var anchor ui.Point
	var moved bool
	el.OnClick(func() {
		if !moved && a.modal.Peek() == "agenda" {
			m.inspect(edge.item)
		}
		moved = false
	})
	el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 || a.agenda != m {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			anchor = ev.Window
			moved = false
		case ui.PointerCancel:
			m.hideRange()
			moved = false
		case ui.PointerMove, ui.PointerRelease:
			if !moved && math.Hypot(float64(ev.Window.X-anchor.X), float64(ev.Window.Y-anchor.Y)) < 4 {
				return
			}
			moved = true
			target, ok := m.dropTarget(ev.Window)
			if !ok {
				m.hideRange()
				return
			}
			minute := edge.minute(ev.Window, target)
			proposal, err := edge.proposal(&a.field, target, minute)
			if err != nil {
				if ev.Kind == ui.PointerRelease {
					m.hideRange()
					return
				}
				m.drag.Set(scheduleGhost{label: err.Error(), rect: target.el.Bounds()})
				return
			}
			if ev.Kind == ui.PointerMove {
				m.drag.Set(edge.ghost(target, proposal))
				return
			}
			m.hideRange()
			if a.modal.Peek() != "agenda" {
				return
			}
			if edge.item.event != nil && edge.item.event.start.Equal(proposal.start) && edge.item.event.end.Equal(proposal.end) {
				return
			}
			d := newScheduleEditor(&a.field, edge.scope(&a.field), edge.item, "")
			d.setSpan(proposal)
			a.openSchedule(d)
		}
	})
}

func (a *state) weekResizeHandles(it agendaItem, axis float32, tone col) {
	if it.kind != agendaEvent || it.minute < 0 {
		return
	}
	// Point events also get a handle for adding an explicit end.
	first := float32(it.minute) * axis / 1440
	last := float32(max(it.minute, it.finish)) * axis / 1440
	knob := func(position float32) s.Attr {
		return s.Of(s.Left(s.Px(max(0, min(position-5, axis-10)))), s.Width(10), s.Height(12), s.Top(s.Percent(50)), s.Y(20))
	}
	if last-first > 13 {
		a.resizeHandle(appointmentEdge{it, true, true}, knob(first), tone)
	}
	a.resizeHandle(appointmentEdge{it, false, true}, knob(last), tone)
}

func (a *state) dayResizeHandles(it agendaItem, h float32) {
	if it.kind != agendaEvent || it.minute < 0 {
		return
	}
	color := it.calendarColor(&a.field)
	base := s.Of(s.Height(10), s.Left(s.Percent(25)), s.Right(s.Percent(25)))
	if h > 52 {
		a.resizeHandle(appointmentEdge{it, true, false}, s.Of(base, s.Top(0)), color)
	}
	a.resizeHandle(appointmentEdge{it, false, false}, s.Of(base, s.Bottom(0)), color)
}
