package main

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

// Match Incipit's four response periods. The scene uses a critically
// damped spring, while a list change uses a short, staggered clock.
const (
	quickMotion   = 90 * time.Millisecond
	controlMotion = 200 * time.Millisecond
	panelMotion   = 280 * time.Millisecond
	sceneMotion   = 420 * time.Millisecond
)

func unit(x float32) float32                         { return min(1, max(0, x)) }
func smooth(x float32) float32                       { x = unit(x); return x * x * (3 - 2*x) }
func glide(x float32) float32                        { v := 1 - unit(x); return 1 - v*v*v }
func arrival(x float32) float32                      { v := unit(x) - 1; return 1 + v*v*(.9+1.9*v) }
func fraction(elapsed, period time.Duration) float32 { return unit(float32(elapsed) / float32(period)) }
func abs(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

// Solve the damped spring analytically. There is no fixed frame step. A
// turn only changes the destination, keeping the visible position and speed.
type springStep struct{ seconds, omega, decay float64 }

func spring(dt, period time.Duration) springStep {
	seconds := max(0, dt.Seconds())
	omega := 2 * math.Pi / period.Seconds()
	return springStep{seconds, omega, math.Exp(-seconds * omega)}
}
func (s springStep) advance(x, v, goal float32) (float32, float32) {
	if x == goal && v == 0 {
		return goal, 0
	}
	delta := float64(x) - float64(goal)
	b := float64(v) + s.omega*delta
	next := float32(float64(goal) + (delta+b*s.seconds)*s.decay)
	speed := float32((float64(v) - b*s.omega*s.seconds) * s.decay)
	if abs(next-goal) < .035 && abs(speed) < .65 {
		return goal, 0
	}
	return next, speed
}

type flight struct{ rect, velocity box }

func (f *flight) move(s springStep, dest box) bool {
	if f.rect == dest && f.velocity == (box{}) {
		return false
	}
	p, v := &f.rect, &f.velocity
	p.X, v.X = s.advance(p.X, v.X, dest.X)
	p.Y, v.Y = s.advance(p.Y, v.Y, dest.Y)
	p.W, v.W = s.advance(p.W, v.W, dest.W)
	p.H, v.H = s.advance(p.H, v.H, dest.H)
	return *p != dest || *v != (box{})
}

type cardKey struct {
	id, scope string
	list      bool
}
type liveCard struct {
	key cardKey
	flight
	image                  picture
	role                   string
	previous               *picture
	changed                time.Time
	goal                   box
	alpha, initial         float32
	since                  time.Time
	seen                   uint64
	exit, swap, navigating bool
	rank                   int
}

type motion struct {
	// revision changes on user input, never on animation ticks alone.
	version, frame              uint64
	last, requestAt, now        time.Time
	dt                          time.Duration
	still, active               bool
	where                       location
	list                        bool
	scroll                      float32
	cards                       map[cardKey]*liveCard
	order, spare                []*liveCard
	bar, width, panel           flight
	panelImage                  picture
	panelID                     string
	panelVisible                float32
	panelAt                     time.Time
	wheelOffset, wheelVelocity  float32
	wheelAt                     time.Time
	hover, prior                hit
	entered, left               time.Time
	departure, entry            float32
	toolbar, menu, shelf, cover floatingLayer
}

func (m *motion) request(at time.Time) {
	m.version++
	if m.requestAt.IsZero() {
		m.requestAt = at
	}
}
func (m *motion) cancelWheel() {
	m.wheelOffset, m.wheelVelocity = 0, 0
	m.wheelAt = time.Time{}
}
func (m *motion) begin(now time.Time, reduce bool, hover hit) {
	m.frame++
	m.now = now
	m.still = reduce || m.last.IsZero()
	start := m.last
	if !m.active && !m.requestAt.IsZero() && m.requestAt.After(start) {
		start = m.requestAt
	}
	if start.IsZero() {
		start = now
	}
	m.dt = max(0, now.Sub(start))
	m.last = now
	m.requestAt = time.Time{}
	m.active = false
	if m.cards == nil {
		m.cards = map[cardKey]*liveCard{}
	}
	if hover.cmd != m.hover.cmd || hover.id != m.hover.id {
		// Changing direction halfway through a hover should never flash
		// a fully highlighted control for a frame.
		departure := m.hoverIn(start)
		m.entry = 0
		if m.prior.cmd == hover.cmd && m.prior.id == hover.id {
			m.entry = m.hoverOut(start)
		}
		m.departure = departure
		m.prior, m.hover = m.hover, hover
		m.left, m.entered = start, start
	}
	if reduce {
		m.cancelWheel()
	}
}

func (m *motion) move(f *flight, dest box, period time.Duration) {
	if m.still || f.rect.W <= 0 {
		*f = flight{rect: dest}
	} else if f.move(spring(m.dt, period), dest) {
		m.active = true
	}
}

func (m *motion) hoverIn(at time.Time) float32 {
	return m.entry + (1-m.entry)*smooth(fraction(at.Sub(m.entered), quickMotion))
}
func (m *motion) hoverOut(at time.Time) float32 {
	return m.departure * (1 - smooth(fraction(at.Sub(m.left), controlMotion)))
}

func (g painter) hoverAmount(cmd, id string) float32 {
	m := &g.a.work.motion
	if m.still {
		if g.over(cmd, id) {
			return 1
		}
		return 0
	}
	value := float32(0)
	switch {
	case m.hover.cmd == cmd && m.hover.id == id:
		value = m.hoverIn(m.now)
		if value == 1 {
			return value
		}
	case m.prior.cmd == cmd && m.prior.id == id:
		value = m.hoverOut(m.now)
		if value == 0 {
			return value
		}
	default:
		return 0
	}
	m.active = true
	if r, ok := g.canvas.(recorder); ok {
		r.moving = true
	}
	return value
}

func (m *motion) wheel(at time.Time, delta float32) {
	if delta == 0 {
		return
	}
	m.wheelOffset += delta
	if m.wheelAt.IsZero() {
		m.wheelAt = at
	}
}
func (m *motion) offset() float32 {
	if m.wheelAt.IsZero() {
		return 0
	}
	dt := min(m.dt, max(0, m.now.Sub(m.wheelAt)))
	m.wheelOffset, m.wheelVelocity = spring(dt, controlMotion).advance(m.wheelOffset, m.wheelVelocity, 0)
	if m.wheelOffset == 0 && m.wheelVelocity == 0 {
		m.cancelWheel()
	} else {
		m.active = true
	}
	return m.wheelOffset
}

func keyFor(t tile, v location, list bool) cardKey {
	// The overview and the unfiltered search share their cards. A sheet
	// in a focused relation has a different owner even if its title repeats.
	key := cardKey{id: t.ID, list: list}
	switch t.Special {
	case "group", "groupRoot":
		key.scope = "group"
		return key
	case "member", "entityRoot":
		key.scope = "node"
		return key
	}
	switch v.Page {
	case "field", "shelf", "stars", "search":
		if v.Page == "search" && v.Query != "" {
			key.scope = "results"
		}
	case "week":
		key.scope = "week/" + v.Period + "/" + day(v.Week)
	default:
		key.scope = v.Page + "/" + v.ID
	}
	return key
}

func (m *motion) source(v location) box {
	if v.Page != "entity" && v.Page != "collection" && v.Page != "focus" {
		return box{}
	}
	for _, c := range m.order {
		if c.exit {
			continue
		}
		if v.Page == "collection" && c.key.id == v.ID {
			return c.rect
		}
		for _, h := range c.image.hits {
			if h.cmd == "row" && h.id == v.ID {
				return c.rect
			}
		}
	}
	return box{}
}

func (m *motion) destination(v location, rows []tile) box {
	if v.Page != "entity" && v.Page != "collection" && v.Page != "focus" {
		return box{}
	}
	for _, t := range rows {
		if v.Page == "collection" && t.ID == v.ID || slices.Contains(t.IDs, v.ID) {
			return t.rect
		}
	}
	return box{}
}

func scaledFrame(r box, factor float32) box { return around(mid(r), r.W*factor, r.H*factor) }
func (m *motion) retire(c *liveCard, back box, swap bool) {
	c.exit = true
	c.initial = c.alpha
	c.since = m.now.Add(-m.dt)
	c.swap = swap
	c.goal = scaledFrame(c.rect, .96)
	if back.W > 0 {
		c.goal = back
	}
	if swap {
		c.goal = c.rect
		c.goal.Y += 6
	}
}

func (m *motion) advanceCard(c *liveCard, step springStep) {
	if c.previous != nil {
		if m.still || c.exit || m.now.Sub(c.changed) >= panelMotion {
			c.previous = nil
		} else {
			m.active = true
		}
	}
	if m.still {
		c.flight = flight{rect: c.goal}
		c.swap = false
		c.alpha = 1
		if c.exit {
			c.alpha = 0
		}
		return
	}
	age := max(0, m.now.Sub(c.since))
	if c.swap {
		t := fraction(age, sceneMotion)
		if c.exit {
			k := unit(t / .30)
			c.alpha = c.initial * (1 - k) * (1 - k)
			c.rect.Y = c.goal.Y - 6*(1-k)*(1-k)
			if k < 1 {
				m.active = true
			}
			return
		}
		u := unit((t - .15 - .025*float32(min(c.rank, 12))) / .55)
		c.rect = c.goal
		c.rect.Y += 14 * (1 - arrival(u))
		c.alpha = c.initial + (1-c.initial)*glide(u)
		if u < 1 {
			m.active = true
		} else {
			c.swap = false
		}
		return
	}
	travel := c.move(step, c.goal)
	if c.exit || c.alpha < 1 {
		sec := age.Seconds() * 2 * math.Pi / sceneMotion.Seconds()
		progress := float32(1 - (1+sec)*math.Exp(-sec))
		if c.exit {
			c.alpha = c.initial * (1 - unit(progress*2))
		} else {
			c.alpha = c.initial + (1-c.initial)*unit((progress-.25)/.75)
			if c.alpha > .998 {
				c.alpha = 1
			}
		}
	}
	if c.exit && c.alpha == 0 {
		return
	}
	if travel || c.alpha < 1 {
		m.active = true
	}
}

func (m *motion) compose(a *state, layout *horizonLayout) {
	v := a.v
	modeChange := layout.list != m.list && v.Page == m.where.Page
	travel := v.Page != m.where.Page || v.ID != m.where.ID
	// Wheel and touch travel move the camera, not the cards' springs.
	offset := m.offset()
	scroll := v.Scroll - offset
	shift := float32(0)
	if !travel && !modeChange && v.Query == m.where.Query && v.Week.Equal(m.where.Week) && v.Period == m.where.Period {
		shift = m.scroll - scroll
	}
	var source, back box
	if travel {
		source = m.source(v)
		back = m.destination(m.where, layout.rows)
	}
	scene, panel := spring(m.dt, sceneMotion), spring(m.dt, panelMotion)
	live := slices.Grow(m.spare[:0], len(layout.rows))
	clip := layout.bounds
	rank := 0
	for _, t := range layout.rows {
		t.rect.Y += offset
		key := keyFor(t, v, layout.list)
		c := m.cards[key]
		if c == nil {
			r := scaledFrame(t.rect, .96)
			at := m.now.Add(-m.dt)
			// Let each branch unfold in its own lane. Collapsing every child
			// into the source would overlap text and shear the hit targets.
			if t.trail != nil && t.parent != "" {
				r = t.rect
				r.Y -= 10 + min(10, float32(t.trail.depth)*4)
				if travel && !layout.vertical {
					r.X -= 22
				}
				delay := float32(min(3, t.trail.depth))*32 + 5*float32(min(rank, 10))
				at = at.Add(time.Duration(delay) * time.Millisecond)
			} else if layout.branches && travel && t.parent != "" {
				r = t.rect
				if layout.vertical {
					r.Y -= 18
				} else {
					gap := r.X - layout.rows[0].rect.X - layout.rows[0].rect.W
					r.X -= min(84, gap*.72)
				}
				// If the selected group came from the right column, give
				// it a head start before the first child becomes visible.
				leftToClear := max(0, source.X+source.W-r.X)
				delay := 9*float32(min(rank, 6)) + min(72, leftToClear*.14)
				at = at.Add(time.Duration(delay) * time.Millisecond)
			} else if source.W > 0 {
				r = source
			} else if back.W > 0 {
				r = scaledFrame(t.rect, 1.08)
			}
			c = &liveCard{key: key, flight: flight{rect: r}, since: at, swap: modeChange, rank: rank}
			m.cards[key] = c
		} else if c.exit {
			c.exit, c.swap = false, false
			c.initial = c.alpha
			c.since = m.now.Add(-m.dt)
		} else if c.swap && (travel || modeChange) {
			c.swap = false
			c.initial = c.alpha
			c.since = m.now.Add(-m.dt)
		}
		role := t.Special
		if t.Special == "member" && t.relation != "" {
			role = t.relation
		}
		if !m.still && !layout.list && travel && c.role != role && c.image.hasCardSurface() {
			// A group or member becomes the subject without changing its
			// identity. The old drawing must not share the recorder's slices.
			prior := c.image
			c.previous, c.image = &prior, picture{}
			c.changed = m.now.Add(-m.dt)
		}
		c.role = role
		if t.rect.Y+t.rect.H >= clip.Y && t.rect.Y <= clip.Y+clip.H {
			rank++
		}
		if c.seen == 0 || travel || modeChange || m.where.Query != v.Query {
			c.navigating = true
		}
		if m.where.Selected != v.Selected && !travel || c.rect == c.goal {
			c.navigating = false
		}
		if !travel && layout.branches {
			c.rect.X += v.Pan.X - m.where.Pan.X
			c.rect.Y += v.Pan.Y - m.where.Pan.Y
		}
		if layout.branches && layout.trail == nil && !layout.vertical && (t.Special == "groupRoot" || t.Special == "entityRoot") && layout.ceiling > 0 && !travel && c.seen != 0 {
			c.rect.Y += t.rect.Y - c.goal.Y
		} else {
			c.rect.Y += shift
		}
		c.goal = t.rect
		c.seen = m.frame
		step := panel
		if c.navigating {
			step = scene
		}
		m.advanceCard(c, step)
		live = append(live, c)
	}
	for _, c := range m.order {
		if c.seen == m.frame {
			continue
		}
		if !c.exit {
			m.retire(c, back, modeChange)
		}
		m.advanceCard(c, scene)
		if c.alpha <= 0 || len(c.image.ops) == 0 {
			delete(m.cards, c.key)
		} else {
			live = append(live, c)
		}
	}
	clear(m.order)
	m.order, m.spare = live, m.order[:0]
	if offset != 0 && !layout.branches {
		layout.bar.Y = max(clip.Y+layout.above, min(layout.rawBarY+offset, clip.Y+clip.H-layout.bar.H-layout.below))
	}
	if shift != 0 {
		m.bar.rect.Y = layout.bar.Y
		m.bar.velocity.Y = 0
	}
	if layout.branches || m.where.Page == "collection" || m.where.Page == "entity" || v.Page == "focus" || m.where.Page == "focus" {
		m.bar = flight{rect: layout.bar}
	} else {
		m.move(&m.bar, layout.bar, panelMotion)
	}
	m.scroll = scroll
	m.where = v
	m.list = layout.list
}

func (g painter) drawCard(c *liveCard, t *tile) {
	a := g.a
	r := c.rect
	clip := a.clip
	if c.alpha <= 0 || r.Y > clip.Y+clip.H+10 || r.Y+r.H < clip.Y-10 || r.W <= 1 || r.H <= 1 {
		return
	}
	if t != nil {
		g.cardInk(&c.image, *t, r.Y)
		if (t.Special == "" || t.Special == "group" || t.Special == "groupRoot") && c.alpha > .035 {
			a.cardFrames[t.ID] = r
		}
	}
	img := &c.image
	if img.frame.W == 0 {
		return
	}
	if c.previous != nil && img.hasCardSurface() {
		g.sharedCard(c)
		return
	}
	// Clip content during a change in size. A proportional reduction
	// for arriving cards is limited to a few percent, never an X/Y stretch.
	scale := float32(1)
	if c.alpha < 1 && !c.swap {
		scale = max(.94, min(1, r.W/img.frame.W, r.H/img.frame.H))
	}
	x := r.X + (r.W-img.frame.W*scale)*.5
	y := r.Y
	if c.alpha < 1 && img.frame.H < clip.H {
		y += (r.H - img.frame.H*scale) * .5
	}
	if scale != 1 {
		start := len(a.hits)
		g.Clip(r, 12, func() {
			g.Transform(ui.Matrix{A: scale, D: scale, X: x - scale*img.frame.X, Y: y - scale*img.frame.Y}, func() { renderOps(g.canvas, img.ops, c.alpha) })
		})
		if !c.exit && c.alpha > .035 {
			for _, h := range img.hits {
				v := h.rect
				g.hit(b(x+(v.X-img.frame.X)*scale, y+(v.Y-img.frame.Y)*scale, v.W*scale, v.H*scale), h.cmd, h.id, h.hint)
			}
			a.trimHits(start, r)
		}
		return
	}
	if r.W < img.frame.W-.25 || r.H < img.frame.H-.25 {
		first := len(a.hits)
		g.Clip(r, 12, func() { g.show(img, x, y, c.alpha, !c.exit) })
		a.trimHits(first, r)
	} else {
		g.show(img, x, y, c.alpha, !c.exit)
	}
}

func (a *state) trimHits(first int, clip box) {
	after := a.hits[first:]
	kept := a.hits[:first]
	for _, h := range after {
		v := h.rect
		x, y := max(v.X, clip.X), max(v.Y, clip.Y)
		h.rect = b(x, y, min(v.X+v.W, clip.X+clip.W)-x, min(v.Y+v.H, clip.Y+clip.H)-y)
		if h.rect.W > 0 && h.rect.H > 0 {
			kept = append(kept, h)
		}
	}
	a.hits = kept
}

// Keep the panel drawing alive through dismissal. Only the visible,
// current panel owns hits. A new selection replaces the body in place.
func (g painter) paintPanel(view box) {
	a := g.a
	m := &a.work.motion
	open := a.pane.W > 0
	value := float32(0)
	if open {
		value = 1
	}
	if m.panel.rect.W == 0 {
		m.panel.rect = b(0, 0, 1, 1)
	}
	m.move(&m.panel, b(value*100, 0, 1, 1), panelMotion)
	m.panelVisible = unit(m.panel.rect.X / 100)
	pic := &m.panelImage
	if open {
		if a.v.Selected != m.panelID {
			if m.panelID != "" {
				m.panelAt = m.now.Add(-m.dt)
			}
			m.panelID = a.v.Selected
		}
		if pic.version != m.version || pic.frame != a.pane || pic.moving {
			g.record(pic, a.pane, view, func(pg painter) { pg.inspector(a.pane) })
		}
	}
	if m.panelVisible == 0 {
		if !open {
			m.panelImage = picture{}
			m.panelID = ""
			m.panelAt = time.Time{}
		}
		return
	}
	if view.W < 800 {
		g.Fill(view, black.Alpha(.44*m.panelVisible), 0)
		if open {
			g.hit(view, "paneClose", "", "")
		}
	}
	y := pic.frame.Y
	if !m.panelAt.IsZero() && !m.still {
		t := fraction(m.now.Sub(m.panelAt), controlMotion)
		if t < 1 {
			y += 6 * (1 - arrival(t))
			m.active = true
		}
	}
	x := pic.frame.X + (1-m.panelVisible)*(pic.frame.W+12)
	g.show(pic, x, y, m.panelVisible, open)
	if open {
		a.pane.X = x
	}
}

// Menus and shelves finish their exit using the last recorded drawing.
// An outgoing layer never keeps keyboard or pointer ownership.
type floatingLayer struct {
	image        picture
	shown        bool
	change       time.Time
	amount, from float32
	direction    Pt
}

func (g painter) popLayer(l *floatingLayer, on bool, r box, offset Pt, paint func(painter)) {
	m := &g.a.work.motion
	if on != l.shown {
		l.from = l.amount
		l.change = m.now.Add(-m.dt)
		l.shown = on
	}
	if m.still {
		l.amount = 0
		if on {
			l.amount = 1
		}
		l.change = time.Time{}
	}
	if !l.change.IsZero() {
		elapsed := m.now.Sub(l.change)
		if on {
			l.amount = l.from + (1-l.from)*glide(fraction(elapsed, controlMotion))
		} else {
			l.amount = l.from * (1 - smooth(fraction(elapsed, quickMotion)))
		}
		if l.amount > 0 && l.amount < 1 || (on && l.amount == 0) || (!on && l.amount == 1) {
			m.active = true
		} else {
			l.change = time.Time{}
		}
	}
	if on {
		l.direction = offset
		g.record(&l.image, r, r, paint)
	}
	if !on && l.amount <= 0 {
		l.image = picture{}
		return
	}
	g.show(&l.image, (1-l.amount)*l.direction.X, (1-l.amount)*l.direction.Y, l.amount, on)
}
