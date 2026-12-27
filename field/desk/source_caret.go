package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Keep the code editor in charge of text input, wheel motion, reveal,
// search and rendering its selections. Only replace an ordinary insertion
// bar. In particular a selection head at a soft wrap can have a different
// affinity from State.Rect, which takes only a byte offset.
func (a *state) sourceEditor(doc *textBuffer, style ...s.Attr) ui.Element {
	var view ui.Element
	ui.Column().Style(style...).Children(func() {
		view = editor.View(doc.st).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0))
		layer := ui.Box().Style(agendaFill()).IgnoreInput(true)
		a.sourceCaret(doc, view, layer)
	})
	return view
}

func (a *state) sourceCaret(doc *textBuffer, view, layer ui.Element) {
	st := doc.st
	ctx := ui.Current()
	active, hidden := ctx.WindowActive(), ctx.WindowHidden()
	dragging := ui.NewSignal(false)
	var down bool
	c := writingCaret{color: st.Theme.Cursor}
	view.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			down = true
		case ui.PointerMove:
			if down {
				dragging.Set(true)
			}
		case ui.PointerRelease, ui.PointerCancel:
			down = false
			dragging.Set(false)
		}
	})
	type insertion struct {
		off            int
		version        uint64
		native, marked bool
	}
	var point insertion
	ui.Watch(func() insertion {
		sels := st.Selections()
		if len(sels) != 1 || !sels[0].Empty() || dragging.Get() ||
			a.field.Settings.ReducedMotion || ctx.Preferences().ReduceMotion {
			return insertion{native: true}
		}
		// The source buffer includes the marked run. The selection
		// head already points inside it, in UTF-8 bytes.
		return insertion{off: sels[0].Head, version: st.Buffer.Version(), marked: st.Composing()}
	}, func(next, _ insertion) {
		point = next
		c.mark(next.marked)
		shape := editor.CursorNone
		if next.native {
			shape = editor.CursorBar
		}
		if st.CursorShape != shape {
			st.CursorShape = shape
			st.Refresh()
			c.shown = false
		}
		layer.Repaint()
	})
	ui.Effect(func() { active.Get(); hidden.Get(); view.Focused(); layer.Repaint() })
	ui.OnCleanup(func() {
		if doc.mounted == view {
			st.CursorShape = editor.CursorBar
		}
	})
	// In MyGo beta.13, an application calling State.Select publishes its
	// previous selection before replacing it. Reconcile once when a new
	// editor frame is placed. Caret-only frames paint the sibling layer
	// and never trigger this check.
	var synced time.Time
	refresh := ui.OnFrame(func(f ui.Frame) bool {
		synced = f.Now
		st.Refresh()
		layer.Repaint()
		return false
	})
	view.DrawOver(func(p *ui.Painter, _ ui.Rect) {
		if view.Focused() && p.Now() != synced {
			layer.Repaint()
			refresh.Start()
		}
	})
	// State.Rect also asks MyGo for a layout pass. Cache its result so
	// breathing and every intermediate spring frame only paint.
	type placement struct {
		insertion
		width, height, textX, scrollX float32
		scrollY                       float64
	}
	var last placement
	var row ui.Rect
	layer.Draw(func(p *ui.Painter, area ui.Rect) {
		if point.native || doc.mounted != view || !view.Focused() || !active.Peek() || hidden.Peek() {
			c.shown = false
			return
		}
		at := placement{point, area.W, area.H, st.TextX(), st.ScrollX(), st.ScrollY()}
		if at != last {
			if at.width != last.width || at.height != last.height || at.scrollX != last.scrollX || at.scrollY != last.scrollY {
				c.direct = true
			}
			last = at
			row, _ = st.Rect(at.off)
		}
		if row.H <= 0 || row.Y+row.H <= 0 || row.Y >= area.H {
			c.shown = false
			return
		}
		// Both calx mount points use zero insets. Rect already includes
		// the gutter, continuation indent and current scroll. A two-DIP
		// bar is centred on the insertion edge, just as the native bar is.
		goal := caretShape(row, st.Font.Size)
		goal.X -= goal.W / 2
		c.paintWithMotion(p, area, goal, at.off, at.off, at.version, false, a.field.Settings.CaretMotion)
	})
}
