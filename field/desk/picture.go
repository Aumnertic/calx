package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// The field records shaped text and vector primitives, not a screenshot.
// Replaying them at a different origin never scales a letter. This also
// freezes an outgoing card before its backing record or view disappears.
type canvas interface {
	Fill(box, col, float32)
	Border(box, col, float32, float32)
	Line(float32, float32, float32, float32, float32, col)
	Shadow(box, float32, float32, float32, float32, float32, col)
	Text(*ui.TextLayout, float32, float32, col)
	Icon(*ui.SVG, box, col)
	StrokeDashed(box, col, float32, float32)
	StrokePolyline([][2]float32, float32, col)
	Clip(box, float32, func())
	Transform(ui.Matrix, func())
	Now() time.Time
	AnimationFrame()
	RepaintAfter(time.Duration)
	ReduceMotion() bool
}

type picture struct {
	frame, coverage box
	ops             []paintOp
	hits            []hit
	version         uint64
	moving          bool
}

type paintOp struct {
	kind          byte
	rect          box
	color         col
	radius, width float32
	shadow        [4]float32
	text          *ui.TextLayout
	icon          *ui.SVG
	end           int
}

type recorder struct {
	canvas
	*picture
}

func (p recorder) Fill(r box, c col, radius float32) {
	p.ops = append(p.ops, paintOp{kind: 'f', rect: r, color: c, radius: radius})
}
func (p recorder) Border(r box, c col, width, radius float32) {
	p.ops = append(p.ops, paintOp{kind: 'b', rect: r, color: c, width: width, radius: radius})
}
func (p recorder) Line(x, y, x2, y2, width float32, c col) {
	p.ops = append(p.ops, paintOp{kind: 'l', rect: b(x, y, x2, y2), width: width, color: c})
}
func (p recorder) Shadow(r box, radius, x, y, blur, spread float32, c col) {
	p.ops = append(p.ops, paintOp{kind: 's', rect: r, radius: radius, color: c, shadow: [4]float32{x, y, blur, spread}})
}
func (p recorder) Text(l *ui.TextLayout, x, y float32, c col) {
	p.ops = append(p.ops, paintOp{kind: 't', rect: b(x, y, 0, 0), text: l, color: c})
}
func (p recorder) Icon(ic *ui.SVG, r box, c col) {
	p.ops = append(p.ops, paintOp{kind: 'i', rect: r, icon: ic, color: c})
}
func (p recorder) StrokeDashed(r box, c col, radius, width float32) {
	p.ops = append(p.ops, paintOp{kind: 'd', rect: r, radius: radius, width: width, color: c})
}
func (p recorder) Clip(r box, radius float32, body func()) {
	i := len(p.ops)
	p.ops = append(p.ops, paintOp{kind: 'c', rect: r, radius: radius})
	body()
	p.ops[i].end = len(p.ops) - i
}
func renderOps(to canvas, ops []paintOp, alpha float32) {
	for i := 0; i < len(ops); i++ {
		op := &ops[i]
		r, c := op.rect, op.color
		if alpha < 1 {
			c = c.Alpha(alpha)
		}
		switch op.kind {
		case 'f':
			to.Fill(r, c, op.radius)
		case 'b':
			to.Border(r, c, op.width, op.radius)
		case 'l':
			to.Line(r.X, r.Y, r.W, r.H, op.width, c)
		case 't':
			to.Text(op.text, r.X, r.Y, c)
		case 'i':
			to.Icon(op.icon, r, c)
		case 's':
			s := op.shadow
			to.Shadow(r, op.radius, s[0], s[1], s[2], s[3], c)
		case 'c':
			end := i + op.end
			to.Clip(r, op.radius, func() { renderOps(to, ops[i+1:end], alpha) })
			i = end - 1
		case 'd':
			to.StrokeDashed(r, c, op.radius, op.width)
		}
	}
}

func (g painter) record(pic *picture, r, clip box, draw func(painter)) {
	a := g.a
	prev, first := a.clip, len(a.hits)
	a.clip = clip
	pic.version = a.work.motion.version
	pic.moving = false
	pic.frame, pic.coverage = r, clip
	clear(pic.ops)
	pic.ops = pic.ops[:0]
	draw(painter{recorder{g.canvas, pic}, a})
	clear(pic.hits)
	pic.hits = append(pic.hits[:0], a.hits[first:]...)
	a.hits, a.clip = a.hits[:first], prev
}

func (g painter) show(pic *picture, x, y, alpha float32, interactive bool) {
	if alpha <= 0 || len(pic.ops) == 0 {
		return
	}
	dx, dy := x-pic.frame.X, y-pic.frame.Y
	if dx == 0 && dy == 0 {
		renderOps(g.canvas, pic.ops, alpha)
	} else {
		g.Transform(ui.Matrix{A: 1, D: 1, X: dx, Y: dy}, func() { renderOps(g.canvas, pic.ops, alpha) })
	}
	if interactive && alpha > .035 {
		for _, h := range pic.hits {
			h.rect.X += dx
			h.rect.Y += dy
			g.hit(h.rect, h.cmd, h.id, h.hint)
		}
	}
}

// Only record the visible slice of a long list, with room for the next
// scroll. The rest of the list remains data, without any paint operations.
func (g painter) cardInk(pic *picture, t tile, y float32) {
	r := t.rect
	clip := g.a.clip
	low := max(0, clip.Y-y)
	high := min(r.H, clip.Y+clip.H-y)
	if pic.version == g.a.work.motion.version && !pic.moving &&
		pic.frame.W == r.W && pic.frame.H == r.H &&
		pic.coverage.Y-pic.frame.Y <= low &&
		pic.coverage.Y+pic.coverage.H-pic.frame.Y >= high {
		return
	}
	r.Y = float32(math.Round(float64(r.Y)))
	band := b(r.X-1, r.Y+low-96, r.W+2, high-low+192)
	g.record(pic, r, band, func(pg painter) { pg.card(t, r) })
}

// Only split a card into its shell and text if both shell operations
// actually cover the frame. Lists and empty-state actions have other ink.
func (pic *picture) hasCardSurface() bool {
	return len(pic.ops) > 2 && pic.ops[0].kind == 'f' && pic.ops[1].kind == 'b' &&
		pic.ops[0].rect == pic.frame && pic.ops[1].rect == pic.frame
}

// The border follows the spring. Inside it, two native-size drawings
// dissolve without stretching their letters or their button geometry.
func (g painter) sharedCard(c *liveCard) {
	r, before, after := c.rect, c.previous, &c.image
	t := fraction(g.a.work.motion.now.Sub(c.changed), panelMotion)
	mix := smooth(t)
	color := func(i int) col {
		return before.ops[i].color.Mix(after.ops[i].color, mix).Alpha(c.alpha)
	}
	g.Fill(r, color(0), 13)
	g.Border(r, color(1), 1, 13)
	if len(after.hits) > 0 && c.alpha > .035 {
		// The card body remains usable even mid-reversal. Buttons on
		// the outgoing drawing never receive clicks.
		h := after.hits[0]
		g.hit(r, h.cmd, h.id, h.hint)
	}
	first := len(g.a.hits)
	g.Clip(r, 13, func() {
		contents := func(layer picture, opacity float32, interactive bool) {
			layer.ops = layer.ops[2:]
			if len(layer.hits) != 0 {
				layer.hits = layer.hits[1:]
			}
			y := r.Y + (r.H-layer.frame.H)*.5
			g.show(&layer, r.X, y, opacity*c.alpha, interactive)
		}
		contents(*before, 1-smooth(t/.42), false)
		contents(*after, smooth((t-.19)/.76), true)
	})
	g.a.trimHits(first, r)
}
