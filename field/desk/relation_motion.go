package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// Travel controls both the shared source card and its right-hand branches.
// A reversal retargets the same spring, including its instantaneous speed.
type relationMotion struct {
	at                 time.Time
	reveal, speed      float32
	flip, angularSpeed float32
	tab, verb          flight
	size               Pt
	shell              box
	layers             picture
	candidates         map[relationMotionKey]*relationArrival
}

type relationMotionKey struct {
	mode, id string
	slot     int
}
type relationArrival struct {
	flight
	focus, speed float32
	frame        uint64
	born         time.Time
}

func relationMove(x, v *float32, target float32, step springStep, m *motion) {
	if m.still {
		*x, *v = target, 0
		return
	}
	*x, *v = step.advance(*x, *v, target)
	if *x != target || *v != 0 {
		m.active = true
	}
}

func (a *state) relationFrame(m *motion) *relationPicker {
	p := a.relation
	target := float32(1)
	if p == nil {
		p = a.relationExit
		target = 0
	}
	if p == nil {
		return nil
	}
	t := &p.motion
	elapsed := max(0, m.now.Sub(t.at))
	t.at = m.now
	relationMove(&t.reveal, &t.speed, target, spring(elapsed, sceneMotion), m)
	if target == 0 && t.reveal == 0 {
		a.relationExit = nil
		return nil
	}
	reverse := float32(0)
	if p.reverse {
		reverse = 1
	}
	relationMove(&t.flip, &t.angularSpeed, reverse, spring(m.dt, controlMotion), m)
	if t.size != a.size {
		t.size = a.size
		t.candidates = make(map[relationMotionKey]*relationArrival)
		t.tab, t.verb = flight{}, flight{}
	}
	return p
}

// Keep the actual previous screen alive until covered. Only the active view
// owns pointer targets; the closing picker cannot steal a click or a key.
func (g painter) relationOverlay(p *relationPicker, r box) {
	a := g.a
	t := &p.motion
	if a.relation == p {
		a.hits = a.hits[:0]
		a.pane = box{}
	} else {
		n := len(a.hits)
		defer func() { a.hits = a.hits[:n] }()
		if a.size != p.originSize {
			if rect := a.relationSource(p.source); rect.W > 0 {
				p.origin = rect
			}
			p.originSize = a.size
		}
	}
	alpha := smooth(t.reveal / .375)
	if alpha > 0 {
		g.Fill(r, paper.Alpha(alpha), 0)
	}
	g.relationCanvas(p, r)
}

func (a *state) relationSource(id string) box {
	if a.v.Selected == id && a.pane.W > 0 {
		return b(a.pane.X+18, a.pane.Y+72, a.pane.W-36, min(182, a.pane.H*.4))
	}
	for _, h := range a.hits {
		if h.cmd == "row" && h.id == id {
			return h.rect
		}
	}
	return box{}
}

func (g painter) relationLayer(p *relationPicker, alpha float32, draw func(painter)) {
	// Recording only the primitives currently being faded lets text keep its
	// native pixel size. Never cache a premixed color across a palette change.
	if alpha >= 1 {
		draw(g)
		return
	}
	if alpha <= 0 {
		return
	}
	bounds := b(0, 0, g.a.size.X, g.a.size.Y)
	buf := &p.motion.layers
	g.record(buf, bounds, bounds, draw)
	g.show(buf, 0, 0, alpha, g.a.relation == p)
}

func (p *relationPicker) sourceAt(target box) box {
	from := p.origin
	if from.W == 0 {
		from = target
		from.X -= 32
	}
	t := smooth(p.motion.reveal / .96)
	mix := func(a, b float32) float32 { return roundPoint(a + (b-a)*t) }
	r := b(mix(from.X, target.X), mix(from.Y, target.Y), mix(from.W, target.W), mix(from.H, target.H))
	p.motion.shell = r
	return r
}

// Keep identities through a filter change. Matching rows glide to their new
// slots while new results arrive in order from the axis of the branch.
func (p *relationPicker) candidateAt(m *motion, i int, dest box, narrow bool) (box, float32, float32) {
	item := p.rows[i]
	key := relationMotionKey{p.mode, item.id, item.slot}
	card := p.motion.candidates[key]
	focus := float32(0)
	if i == p.index {
		focus = 1
	}
	if card == nil {
		card = &relationArrival{flight: flight{rect: dest}, focus: focus}
		if p.motion.reveal > .9 && !m.still {
			card.born = m.now.Add(-m.dt)
			if narrow {
				card.rect.Y -= 12
			} else {
				card.rect.X -= 24
			}
		}
		p.motion.candidates[key] = card
	}
	card.frame = m.frame
	m.move(&card.flight, dest, controlMotion)
	relationMove(&card.focus, &card.speed, focus, spring(m.dt, controlMotion), m)
	offset := .027 * float32(min(6, i-p.first))
	travel := smooth((p.motion.reveal - .30 - offset) / (.655 - offset))
	alpha := travel
	if !card.born.IsZero() {
		t := fraction(m.now.Sub(card.born), controlMotion)
		if m.still || t >= 1 {
			card.born = time.Time{}
		} else {
			m.active = true
			alpha *= glide(t)
		}
	}
	r := card.rect
	if narrow {
		r.Y -= 16 * (1 - travel)
	} else {
		r.X -= min(float32(78), dest.W*.2) * (1 - travel)
	}
	return r, alpha, unit(card.focus)
}

func (g painter) relationArrow(a, b Pt, flip, weight float32) {
	// Point along the tangent at the curve's midpoint. Half a turn is
	// continuous even if the user changes direction again before it settles.
	angle := math.Atan2(float64((b.Y-a.Y)*2), float64(b.X-a.X)) + math.Pi*float64(flip)
	sx, sy := float32(math.Cos(angle)), float32(math.Sin(angle))
	x, y := (a.X+b.X)*.5, (a.Y+b.Y)*.5
	g.dot(Pt{x, y}, 22, paper.Alpha(weight))
	vector := func(along, across float32) [2]float32 {
		return [2]float32{x + sx*along - sy*across, y + sy*along + sx*across}
	}
	g.StrokePolyline([][2]float32{vector(-5, 0), vector(5, 0), vector(.6, -4), vector(5, 0), vector(.6, 4)}, 1.4, paper.Mix(deep, weight))
}

func (p *relationPicker) placeInput(target box, alpha float32) {
	if p != p.a.relation || p.rect.Peek() == target && p.opacity.Peek() == alpha {
		return
	}
	// The native editor tracks the animated search slot, including the IME
	// candidate-window coordinates. Only publish geometry after painting.
	ui.Current().Post(func() {
		if p.a.relation == p {
			p.rect.Set(target)
			p.opacity.Set(alpha)
		}
	})
}
