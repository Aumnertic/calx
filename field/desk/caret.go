package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// Geometry always comes from MyGo's live, shaped document. Only the ink
// moves. The OS text client, accessibility, selection and undo continue
// using the exact insertion point, even between two animation frames.
type writingCaret struct {
	flight
	target          ui.Rect
	last, active    time.Time
	head, anchorAt  int
	version         uint64
	shown, direct   bool
	marked, imeEdit bool
	period          time.Duration
	alpha           float32
	color           col
	front           ui.Reader[bool]
	anchor          *ui.Signal[ui.Rect]
	placed          ui.Rect
	align           *ui.FrameLoop
}

const (
	caretHold   = 450 * time.Millisecond
	caretCycle  = 1200 * time.Millisecond
	caretGlide  = 105 * time.Millisecond
	caretRapid  = 45 * time.Millisecond
	caretGentle = 160 * time.Millisecond
)

func (ed *sheetEditor) attachCaret() {
	c := &ed.caret
	c.color = writingForeground(deep, paper)
	active, hidden := ed.ctx.WindowActive(), ed.ctx.WindowHidden()
	c.front = ui.NewMemo(func() bool { return active.Get() && !hidden.Get() })
	c.anchor = ui.NewSignal(ui.Rect{})
	// Popup bindings normally run before the list has rewrapped. Recheck
	// after layout, only when a visible popup's geometry actually changed.
	c.align = ui.OnFrame(func(ui.Frame) bool {
		c.anchor.Set(c.placed)
		return false
	})
	c.align.Stop()
	ed.DrawOver(ed.paintCaret)
	ui.Effect(func() {
		ed.Focused()
		c.front.Get()
		ed.ctx.Preferences()
		ed.composition.Get()
		ed.dragging.Get()
		ed.Repaint()
	})
}

func caretShape(row ui.Rect, size float32) ui.Rect {
	height := min(row.H, max(size*1.25, row.H*.735))
	return ui.Rect{X: row.X, Y: row.Y + (row.H-height)/2 + min(1, (row.H-height)/2), W: 2, H: height}
}

// The periods control a critically damped spring, not a delay before
// entering text. Old workspaces and an unset preference use Smooth.
func caretPeriod(mode string) time.Duration {
	switch mode {
	case "gentle":
		return caretGentle
	case "fast":
		return caretRapid
	case "instant":
		return 0
	default:
		return caretGlide
	}
}

// Stop tracking subpixel changes that the insertion bar cannot show.
// The document, IME and popup geometry always have the exact new target.
func (c *writingCaret) settle() {
	axis := func(x, v *float32, to float32) {
		if abs(*x-to) <= .25 && abs(*v) <= 8 {
			*x, *v = to, 0
		}
	}
	axis(&c.rect.X, &c.velocity.X, c.target.X)
	axis(&c.rect.Y, &c.velocity.Y, c.target.Y)
	axis(&c.rect.W, &c.velocity.W, c.target.W)
	axis(&c.rect.H, &c.velocity.H, c.target.H)
}

// Rich text draws the uncommitted run without changing either the
// document version or the selection. Remember the event until paint so
// a change inside that run is distinguishable from scrolling. An end
// followed by a commit in the same frame has only one destination.
func (c *writingCaret) mark(active bool) {
	c.imeEdit = c.imeEdit || c.marked || active
	c.marked = active
}

func (c *writingCaret) observeIME(ev ui.InputEvent) bool {
	switch ev.Kind {
	case ui.InputCompose:
		c.mark(ev.Text != "")
	case ui.InputText:
		if !c.marked {
			return false
		}
		c.mark(false)
	default:
		return false
	}
	return true
}

// A candidate can replace a long syllable with one character while the
// bar is still accelerating. Preserve momentum toward the new endpoint,
// bounded by the fastest critically damped approach without overshoot.
func (c *writingCaret) retargetIME(target ui.Rect, period time.Duration) {
	if abs(target.Y-c.target.Y) > target.H/2 && abs(target.X-c.target.X) > 2*target.H {
		// A soft wrap jumps from one margin to the other. Never sweep
		// the insertion bar across the unrelated text between them.
		c.flight = flight{rect: target}
		return
	}
	dx := target.X - c.rect.X
	limit := float32(2*math.Pi/period.Seconds()) * dx
	c.velocity.X = min(max(c.velocity.X, min(0, limit)), max(0, limit))
}

func (c *writingCaret) step(now time.Time, target ui.Rect, anchor, head int, version uint64, snap bool, period time.Duration) bool {
	ime := c.imeEdit
	c.imeEdit = false
	changed := ime || anchor != c.anchorAt || head != c.head || version != c.version
	if !c.shown || snap || changed || c.period != period {
		c.active = now
	}
	switch {
	case !c.shown || snap || period == 0:
		c.flight = flight{rect: target}
	default:
		// Advance the previous destination up to this frame, then adopt
		// the newly shaped position with the velocity already in flight.
		// Even a slow frame or a pause between keys cannot spend time
		// travelling to a position that didn't exist yet.
		if c.rect != c.target || c.velocity != (ui.Rect{}) {
			c.move(spring(now.Sub(c.last), c.period), c.target)
		}
		if ime && target != c.target {
			c.retargetIME(target, period)
		} else if !changed && target != c.target {
			// Scroll and line reflow move the whole reference frame.
			c.rect.X += target.X - c.target.X
			c.rect.Y += target.Y - c.target.Y
			if target.H != c.target.H {
				c.flight = flight{rect: target}
			}
		}
	}
	c.last, c.period = now, period
	c.shown, c.target, c.head, c.anchorAt, c.version = true, target, head, anchor, version
	c.settle()
	return c.rect != target || c.velocity != (ui.Rect{})
}

func (ed *sheetEditor) paintCaret(p *ui.Painter, area ui.Rect) {
	c := &ed.caret
	if ed.sheet.editor != ed || !ed.Focused() || !c.front.Peek() {
		c.shown = false
		return
	}
	natural, ok := ed.page.doc.CaretRect()
	if ed.popup.bar.Peek() || ed.popup.slash.Peek() != nil || ed.links.inline.Peek() != nil {
		placed := ui.Rect{}
		if ok {
			placed = ui.Rect{X: area.X + natural.X, Y: area.Y + natural.Y, W: area.W, H: natural.H}
		}
		if placed != c.placed {
			c.placed = placed
			c.align.Start()
		}
	}
	if !ok || natural.H <= 0 {
		c.shown = false
		return
	}
	anchor, head := ed.page.doc.Selection()
	still := ed.dragging.Peek() && anchor != head || ed.links.a.field.Settings.ReducedMotion || p.ReduceMotion()
	c.paintWithMotion(p, area, caretShape(natural, ed.style.size), anchor, head, ed.page.doc.Version(), still, ed.links.a.field.Settings.CaretMotion)
}

func (c *writingCaret) paintWithMotion(p *ui.Painter, area, goal ui.Rect, anchor, head int, version uint64, still bool, mode string) {
	now := p.Now()
	moving := c.step(now, goal, anchor, head, version, c.direct || still, caretPeriod(mode))
	c.direct = false
	c.alpha = 1
	switch {
	case still:
	case moving:
		p.AnimationFrame()
	case c.marked || anchor != head:
	case now.Sub(c.active) < caretHold:
		p.RepaintAfter(caretHold - now.Sub(c.active))
	default:
		phase := (now.Sub(c.active) - caretHold) % caretCycle
		c.alpha = float32(.5 + .5*math.Cos(2*math.Pi*float64(phase)/float64(caretCycle)))
		p.AnimationFrameRate(30)
	}
	r := c.rect
	r.X += area.X
	r.Y += area.Y
	if clipped := r.Intersect(area); !clipped.Empty() && c.alpha > 0 {
		p.Fill(clipped, c.color.Alpha(c.alpha), 1)
	}
}
