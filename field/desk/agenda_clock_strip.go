package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Minute handles share one continuous axis in the sidebar. Read the
// element's current bounds for every event so resizing does not retain a
// stale scale. Only a release commits the range to the editor's signals.
type clockSelection struct {
	from, to int
	dragging bool
}

func clockStripMinute(x, width float32) int {
	if width <= 0 {
		return 0
	}
	return max(0, min(96, int(math.Round(float64(x/width)*96)))) * 15
}

func calendarClockStrip(label string, read func() (int, int), pick func(int, int)) {
	temp := ui.NewSignal(clockSelection{})
	anchor := 0
	bar := ui.Box().Label(label).KeepFocus().Style(s.Width(s.Fill), s.Height(38), s.Radius(6), s.Background(paper), s.Cursor(s.CursorPointer), s.NoShrink(true), s.Overflow(s.Clip))
	bar.OnPointer(func(e ui.PointerEvent) {
		if e.Button != 0 {
			return
		}
		bounds := bar.Bounds()
		minute := clockStripMinute(e.Window.X-bounds.X, bounds.W)
		switch e.Kind {
		case ui.PointerPress:
			anchor = minute
			temp.Set(clockSelection{anchor, anchor, true})
		case ui.PointerMove:
			if temp.Peek().dragging {
				temp.Set(clockSelection{min(anchor, minute), max(anchor, minute), true})
			}
		case ui.PointerRelease:
			if temp.Peek().dragging {
				temp.Set(clockSelection{})
				pick(min(anchor, minute), max(anchor, minute))
			}
		case ui.PointerCancel:
			temp.Set(clockSelection{})
		}
	})
	bar.Children(func() {
		for hour := 1; hour < 24; hour++ {
			height := float32(7)
			if hour%3 == 0 {
				height = 16
			}
			ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(s.Percent(float32(hour)*100/24)), s.Top(s.Px(19-height/2)), s.Width(1), s.Height(s.Px(height)), s.Background(border))
		}
		ui.Dynamic(func() {
			a, b := read()
			selection := temp.Get()
			if selection.dragging {
				a, b = selection.from, selection.to
			}
			if a < 0 || b < 0 {
				return
			}
			paint := func(from, to int) {
				ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Top(6), s.Bottom(6), s.Left(s.Percent(float32(from)/14.4)), s.Width(s.Percent(float32(to-from)/14.4)), s.Background(whiteTint(violet, .33)), s.Radius(4))
			}
			if a <= b {
				paint(a, b)
			} else {
				paint(0, b)
				paint(a, 1440)
			}
			for _, p := range []int{a, b} {
				ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(s.Percent(float32(min(1432, p))/14.4)), s.Top(5), s.Bottom(5), s.Width(2), s.Background(deep), s.Radius(1))
			}
			if selection.dragging {
				text := agendaClock(a)
				if a != b {
					text += "–" + agendaClock(b)
				}
				ui.Box().IgnoreInput(true).Style(agendaFill(), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					agendaLine(text, 13, ink, s.Semibold).Style(s.Padding(3, 7), s.Radius(5), s.Background(page))
				})
			}
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		for i, name := range []string{"00", "06", "12", "18", "24"} {
			if i > 0 {
				settingsSpacer()
			}
			agendaLine(name, 11, gray, s.Medium)
		}
	})
}
