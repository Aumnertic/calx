package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"
)

// Use the minute tick shared with reminders. Always sample the real wall
// clock so reopening a sleeping laptop skips missed ticks in a single update.
// Moving the "today" marker must not change the date of an open editor.
func (a *state) calendarTick(t time.Time) {
	if !a.persist || a.minuteClock == nil {
		return
	}
	before := a.today
	a.today = t
	a.minuteClock.Set(t.Truncate(time.Minute))
	mode := a.modal.Peek()
	oldDay, newDay := day(before), day(t)
	if oldDay != newDay {
		if a.atHome() && a.v.Day == "" && a.v.Week == monday(before) && (mode == "" || mode == "agenda") {
			a.v.Week = monday(t)
		}
		if m := a.agenda; m != nil {
			m.today = parseDay(newDay)
			if mode == "agenda" && m.panel.Peek() == "" {
				m.refresh()
			}
		}
		a.refresh()
		return
	}
	if a.atHome() {
		// The home view can be covered by a calendar or an editor. Only an event
		// passing its start can change the home page's next appointment.
		oldMinutes := before.Hour()*60 + before.Minute()
		nowMinutes := t.Hour()*60 + t.Minute()
		for _, it := range a.work.book.week.next {
			if it.kind != "event" || it.date != newDay || it.at == "" {
				continue
			}
			if it.at >= agendaClock(oldMinutes) && it.at < agendaClock(nowMinutes) {
				a.refresh()
				break
			}
		}
		if nowMinutes < oldMinutes {
			a.refresh()
		}
	}
}

func (a *state) timeMarker(date time.Time, axis float32, horizontal bool) {
	if a.minuteClock == nil {
		return
	}
	ui.DynamicOn(a.minuteClock.Get, func(now time.Time) {
		if day(date) != day(now) {
			return
		}
		minutes := float32(now.Hour()*60 + now.Minute())
		if horizontal {
			ui.Column().IgnoreInput(true).Style(s.Position(s.Absolute), s.Top(4), s.Bottom(3), s.Left(s.Percent(minutes/14.4)),
				s.Width(1), s.Align(s.Center), s.Background(todayInk.Alpha(.67))).Children(func() { agendaDot(todayInk, 5) })
			return
		}
		ui.Row().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(s.Px(minutes*axis/60)), s.Height(1),
			s.Align(s.Center), s.Background(todayInk)).Children(func() { agendaDot(todayInk, 5) })
	})
}

// Reveal only when the user navigates or the window changes. Toggling a
// filter, opening an inspector and scrolling should never fight each other.
func (m *agendaState) revealRow(grid ui.Element, state *ui.ScrollState, row, rowHeight int) {
	if row < 0 || rowHeight <= 0 {
		return
	}
	size := grid.Size()
	ui.Watch(size.Get, func(view, _ ui.Size) {
		if view.Height < 1 || !grid.Valid() {
			return
		}
		y := ui.Untrack(state.Y)
		top, bottom := float32(row*rowHeight), float32((row+1)*rowHeight)
		if top < y {
			state.ScrollTo(0, top)
		} else if bottom > y+view.Height {
			state.ScrollTo(0, min(top, bottom-view.Height))
		}
	})
}
