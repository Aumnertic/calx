package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The page and the field share one position and one velocity, even if
// Escape reverses an entrance or another page opens while leaving.
type writingScene struct {
	calendar *calendarScene
	anchored bool
	lip      float32 // exposed width of the writing tab in window points
	origin   Pt
	mode     *ui.Memo[string]
	open     *ui.Memo[bool]
	travel   *ui.Animated
	sheet    ui.Element
}

func writingMode(mode string) bool {
	switch mode {
	case "textEntry", "templates", "desk", "week", "manuscript", "collection", "outline", "schedule", "periodReview", "review", "directions", "themeEdit", "file", "files", "filePack":
		return true
	}
	return false
}

func newWritingScene(a *state) *writingScene {
	w := &writingScene{calendar: newCalendarScene(a)}
	w.mode = ui.NewMemo(func() string {
		mode := a.modal.Get()
		if mode == "discard" {
			mode = a.editing
		}
		if writingMode(mode) {
			return mode
		}
		return ""
	})
	w.open = ui.NewMemo(func() bool { return w.mode.Get() != "" })
	// Duration in MyGo is the spring's period. At this precision it
	// comes to rest in 365 ms. Keep the same spring on reversal.
	w.travel = ui.NewAnimated(0, ui.Animation{Spring: ui.SpringOptions{
		Duration: 332 * time.Millisecond, Precision: .008,
	}})
	return w
}

// The canvas draws its docked page only when the live page is gone.
func (w *writingScene) moving() bool {
	return w.travel.Peek() != 0 || w.travel.Target() != 0
}

func (w *writingScene) movingPages() bool { return !w.travel.Settled() || !w.calendar.travel.Settled() }

func (w *writingScene) position() float32 {
	t := unit(w.travel.Get())
	if w.anchored {
		return smooth(t)
	}
	// Preserve the spring's pace in the middle. Only soften the last
	// few pixels at either end, where settling would leave a visible step.
	const tail = .08
	edge := func(x float32) float32 {
		v := x / tail
		return x * v * (2 - v)
	}
	if t < tail {
		return edge(t)
	}
	if t > 1-tail {
		return 1 - edge(1-t)
	}
	return t
}

func (w *writingScene) fieldPose() s.Transform {
	calendar := w.calendar.position()
	if w.anchored && w.travel.Get() > 0 {
		return s.Transform{Scale: 1 - .045*w.position(), XPercent: 2 * w.position()}
	}
	page := w.position() * (1 - calendar)
	return s.Transform{XPercent: -2.4*page - calendar*2, Scale: 1 - .04*page - .046*calendar}
}

// Unfold the paper at the originating control. The mask uncovers the
// page faster than its content settles. Very little of the two sets of
// text overlaps, and the final lines always use the full window width.
func revealPaper(at Pt, progress float32) s.Inset {
	if progress >= 1 {
		return s.Inset{}
	}
	away := 1 - unit(progress)
	inset := .93 * away * away
	return s.Inset{
		Percent: true, Radius: 18 * smooth(away/.40),
		Left: (50 + at.X) * inset, Right: (50 - at.X) * inset,
		Top: (50 + at.Y) * inset, Bottom: (50 - at.Y) * inset,
	}
}

// Keep type near its final size, even when the exposed tab is short.
// The leading edge travels with the text. The vertical clip opens faster
// so the first lines are visible before the sheet reaches the centre.
const pageShrink = float32(.16)

func (w *writingScene) pose() s.Transform {
	away := 1 - w.position()
	if w.anchored {
		return s.Transform{Scale: 1 - .29*away, XPercent: w.origin.X * .29 * away, YPercent: w.origin.Y * .29 * away}
	}
	shrink := pageShrink * away
	slide := away * (.58 + .42*away)
	return s.Transform{Scale: 1 - shrink, XPercent: 100*slide - 50*shrink, X: -w.lip * slide}
}

func (w *writingScene) paperMask() s.Inset {
	p := w.position()
	if w.anchored {
		return revealPaper(w.origin, p)
	}
	if p >= 1 {
		return s.Inset{}
	}
	away := 1 - p
	fold := away * away * away * away
	const restScale = 1 - pageShrink
	// Without a visible tab (compact windows and the calendar),
	// unfold from the right edge at a taller initial height.
	height := float32(.68)
	if w.lip > 0 {
		height = paperTabHeight
	}
	y := 50 * (1 - height/restScale) * fold
	return s.Inset{
		Percent: true,
		Top:     y, Bottom: y, Radius: 12 * smooth(away/.46) / (1 - pageShrink*away),
	}
}

func (w *writingScene) paperOrigin(a *state) {
	w.lip = 0
	if w.calendar.travel.Peek() > 0 || (a.agenda != nil && a.agenda.returning) {
		return
	}
	for _, item := range a.hits {
		if item.cmd == "paper" {
			// The hit rectangle includes a few points outside the tab.
			w.lip = max(0, item.rect.W-paperTabSlop)
			return
		}
	}
}

func (w *writingScene) mount(a *state) {
	ui.Watch(func() bool {
		a.revision.Get()
		a.modal.Get()
		return a.field.Settings.ReducedMotion || ui.Current().Preferences().ReduceMotion
	}, func(reduce, _ bool) {
		if reduce {
			w.travel.Jump(w.travel.Target())
			w.calendar.travel.Jump(w.calendar.travel.Target())
		}
	})
	ui.Watch(w.open.Get, func(open, previous bool) {
		if open == previous {
			return
		}
		var goal float32
		if open {
			if w.travel.Peek() == 0 {
				w.anchored = w.mode.Peek() == "directions"
				w.paperOrigin(a)
				if w.anchored {
					w.origin = Pt{-23, -16}
					if a.size.X > 0 && a.size.Y > 0 {
						for _, item := range a.hits {
							if item.cmd == "directions" {
								pt := mid(item.rect)
								w.origin = Pt{100 * (pt.X/a.size.X - .5), 100 * (pt.Y/a.size.Y - .5)}
								break
							}
						}
					}
				}
			}
			goal = 1
		}
		if a.field.Settings.ReducedMotion || ui.Untrack(ui.Current().Preferences).ReduceMotion {
			w.travel.Jump(goal)
		} else {
			w.travel.Set(goal)
		}
		a.area.Repaint()
	})

	w.calendar.mount(a, w)
	fill := s.Of(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0))
	// Keep the transforming frame through the return trip. The exiting
	// editor is paint-only: its shortcuts and input client go away when
	// its modal closes, not one animation later.
	ui.Show(func() bool { return !w.travel.Settled() || w.travel.Get() > 0 }, func() {
		ui.OnCleanup(a.area.Repaint)
		// Dim the window, including the strip revealed by moving the field.
		ui.Box().Style(fill, s.Background(black),
			ui.LiveOpacity(func() float32 { return .37 * w.position() })).IgnoreInput(true)
		mask := pageClip(w.pose, w.paperMask)
		frame := ui.Box().Style(fill, s.ClipInset(mask))
		// Draw the one-point rim on the separate reveal. The editor stays
		// in its own layer even as the radius and the leading edge move.
		frame.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if w.anchored || w.travel.Peek() >= 1 {
				return
			}
			in := ui.Untrack(mask)
			visible := b(r.X+in.Left, r.Y+in.Top, r.W-in.Left-in.Right, r.H-in.Top-in.Bottom)
			if !visible.Empty() {
				p.Border(visible, border.Mix(body, .14).Alpha(1-smooth(w.travel.Peek()/.9)), 1, in.Radius)
			}
		})
		frame.Children(func() {
			w.sheet = ui.Box().Style(fill, s.Background(paper), ui.LivePose(w.pose),
				ui.LiveOpacity(func() float32 {
					if w.anchored || w.lip == 0 {
						return smooth(w.position() / .22)
					}
					return 1
				}))
			movingContent(w.sheet, func() bool { return !w.travel.Settled() }).Children(func() {
				ui.DynamicOn(w.mode.Get, func(mode string) {
					if mode != "" {
						ui.Box().Style(fill, s.Background(paper),
							ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: sceneMotion, Ease: ui.EaseIn}}),
							s.Exit(s.Opacity(0))).Children(a.dialog)
					}
				})

				// There is still a page over this part of the field. A second
				// click there must not open whatever card is underneath it.
				ui.Show(func() bool { return !w.open.Get() }, func() {
					ui.Box().Style(fill).KeepFocus().OnPointer(func(ui.PointerEvent) {}).
						OnScroll(func(ui.ScrollEvent) bool { return true })
				})
			})
		})
	})

	ui.DynamicOn(a.modal.Get, func(mode string) {
		if mode == "" || mode == "agenda" || writingMode(mode) {
			return
		}
		if mode == "discard" && writingMode(a.editing) {
			// Keep the live page and its selection behind the confirmation.
			// Modal holds its shortcuts and returns focus on cancellation.
			ui.Overlay(func() {
				ui.Box().Style(fill).Modal().Children(func() {
					ui.Shortcut(0, ui.KeyEscape, a.escape)
					a.dialog()
				})
			})
			return
		}
		a.dialog()
	})
	ui.Watch(w.open.Get, func(open, prev bool) {
		if prev && !open && a.modal.Peek() == "" {
			a.area.Focus()
		}
	})
}
