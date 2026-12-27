package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The calendar sits between the field and a writing sheet. The field is
// never remounted when entering it. Opening a document from the calendar
// keeps that calendar drawn underneath until the document slides back.
type calendarScene struct {
	route  *ui.Memo[*agendaState]
	active *ui.Memo[bool]
	travel *ui.Animated
	panel  ui.Element
	pivot  Pt
}

func newCalendarScene(a *state) *calendarScene {
	c := &calendarScene{}
	c.active = ui.NewMemo(func() bool { return a.modal.Get() == "agenda" })
	c.route = ui.NewMemo(func() *agendaState {
		mode := a.modal.Get()
		if mode == "agenda" || mode != "" && a.agenda != nil && a.agenda.returning {
			return a.agenda
		}
		return nil
	})
	c.travel = ui.NewAnimated(0, ui.Animation{Spring: ui.SpringOptions{Duration: 348 * time.Millisecond, Precision: .006}})
	return c
}

func (a *state) calendarAnchor(m *agendaState) Pt {
	// Expand toward the chosen day on the home strip. Keyboard navigation
	// and the toolbar have a stable fallback even before the first layout.
	anchor := Pt{-22, -26}
	if a.size.X <= 0 || a.size.Y <= 0 {
		return anchor
	}
	for _, item := range a.hits {
		if item.cmd != "selectDate" || item.id == "" || parseDay(item.id).Weekday() != m.date.Weekday() {
			continue
		}
		pt := mid(item.rect)
		anchor.X = max(-42, min(42, 100*(pt.X/a.size.X-.5)))
		anchor.Y = max(-42, min(42, 100*(pt.Y/a.size.Y-.5)))
		break
	}
	return anchor
}

func (c *calendarScene) position() float32 { return unit(c.travel.Get()) }
func (c *calendarScene) pose(sheet float32) s.Transform {
	away := 1 - c.position()
	// Position the scaled rectangle about the chosen day, not about the
	// desktop centre. Translation follows the window's current dimensions.
	return s.Transform{Scale: 1 - .24*away - .028*sheet,
		XPercent: c.pivot.X*.24*away - 6*sheet, YPercent: c.pivot.Y * .24 * away,
		Y: 12 * away}
}

func (c *calendarScene) mount(a *state, w *writingScene) {
	ui.Watch(c.route.Get, func(next, prev *agendaState) {
		if next != nil && prev == nil {
			c.pivot = a.calendarAnchor(next)
		}
		if next == nil && prev != nil {
			if c.travel.Peek() == 1 {
				c.pivot = a.calendarAnchor(prev)
			}
			ui.Current().Post(func() {
				if a.area.Valid() && a.modal.Peek() == "" && !a.typing.Peek() {
					a.area.Focus()
				}
			})
		}
		to := float32(0)
		if next != nil {
			to = 1
		}
		if a.field.Settings.ReducedMotion || ui.Untrack(ui.Current().Preferences).ReduceMotion {
			c.travel.Jump(to)
		} else {
			c.travel.Set(to)
		}
		a.area.Repaint()
	})
	ui.Show(func() bool { return !c.travel.Settled() || c.travel.Get() > 0 }, func() {
		fill := agendaFill()
		ui.Box().IgnoreInput(true).Style(fill, s.Background(black), ui.LiveOpacity(func() float32 { return .37 * c.position() }))
		pose := func() s.Transform { return c.pose(w.position()) }
		mask := func() s.Inset { return revealPaper(c.pivot, c.position()) }
		ui.Box().Style(fill, s.ClipInset(pageClip(pose, mask))).Children(func() {
			c.panel = ui.Column().Style(fill, s.Background(paper), ui.LivePose(pose),
				ui.LiveOpacity(func() float32 { return smooth(c.position() / .22) })).
				IgnoreInput(func() bool { return !c.active.Get() }).AccessHidden(func() bool { return !c.active.Get() })
			movingContent(c.panel, w.movingPages).Children(func() {
				ui.DynamicOn(c.route.Get, func(m *agendaState) {
					if m == nil {
						return
					}
					// Release shortcuts immediately. Only the painted content
					// follows the reverse spring when the calendar closes.
					ui.Box().Style(fill, s.Background(paper),
						ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: sceneMotion, Ease: ui.EaseIn}}),
						s.Exit(s.Opacity(0))).Children(a.agendaPage)
				})
			})
		})
	})
}

func (w *writingScene) covered() bool { return w.open.Get() || w.calendar.route.Get() != nil }
func (a *state) calendarReturnToField() {
	m := a.agenda
	if m == nil || a.modal.Peek() != "agenda" || a.v.Page != "field" || a.origin != nil {
		return
	}
	week := monday(m.date)
	if a.v.Week != week {
		// A plain round trip can reuse the home projections. Mutations and
		// the minute clock already invalidate them independently.
		a.blocksCache = nil
		a.work.book.offset = 0
		a.v.Scroll = 0
	}
	a.v.Week = week
	// A day that was inspected stays selected, while a broad view returns
	// to the weekly overview instead of opening a new detail pane.
	if a.v.Day != "" || m.view == "day" {
		a.v.Day = day(m.date)
	}
}
