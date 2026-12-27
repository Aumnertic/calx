package main

import (
	"cmp"
	"fmt"
	"strings"
)

// The subject and the first relations share an open page. A date or an
// idea has its own space and rhythm. Each further hop gets the available
// width below the page rather than making the window wider and wider.
type trailCell struct {
	role                    string
	depth, index, count     int
	section                 *trailSection
	item                    trailEdge
	more                    int
	expanded, lead, compact bool
	path                    []string
}
type trailColumn struct {
	x, y, width float32
}
type trailLayout struct {
	a       *state
	spread  *trailSpread
	layout  horizonLayout
	gap     float32
	compact bool
	topOf   float32
}

func (a *state) trailLayout(view box) horizonLayout {
	if a.work.graph == nil {
		a.work.graph = buildTrailGraph(&a.field)
	}
	t := a.work.layout.trail
	if t == nil || t.graph != a.work.graph || t.root != a.v.ID || t.owner != a.v.Trail || t.folded != a.v.Fold {
		t = newTrailSpread(&a.field, a.v, a.work.graph)
	}
	layout := horizonLayout{bounds: view, page: a.v.Page, id: a.v.ID, branches: true, vertical: view.W < 685, trail: t, columns: 2}
	c := trailLayout{a: a, spread: t, layout: layout, gap: 30, compact: a.field.Settings.Compact, topOf: -1}
	if c.compact {
		c.gap = 18
	}
	return c.compose(view)
}
func (c *trailLayout) compose(view box) horizonLayout {
	a, t := c.a, c.spread
	col := trailColumn{width: min(1032, view.W)}
	if c.layout.vertical {
		c.layout.columns = 1
		col.width = min(562, col.width)
	}
	if len(t.levels) == 0 {
		col.width = min(col.width, 680)
	}
	col.x = roundPoint(mid(view).X - col.width/2)
	// Lay everything out relative to the top before applying scroll or pan.
	// This keeps all three paths (pointer, keyboard and fallback) identical.
	cursor := c.front(col)
	for i := 1; i < len(t.levels); i++ {
		if a.work.revealTrail == t.levels[i].parent {
			c.topOf = cursor + c.gap
		}
		cursor = c.chapter(trailColumn{x: col.x, width: col.width, y: cursor + c.gap}, t.levels[i])
	}
	m := &c.layout
	insetY := min(34, max(12, view.H*.046))
	m.ceiling = max(0, cursor+2*insetY-view.H)
	origin := view.Y + max(insetY, min(117, (view.H-cursor)*.415))
	if m.vertical {
		origin = view.Y + max(14, min(44, (view.H-cursor)*.28))
	}
	startScroll := a.v.Scroll
	a.maxScroll = m.ceiling
	a.v.Scroll = max(0, min(m.ceiling, a.v.Scroll))
	if a.work.revealTrail != "" {
		if a.work.revealTrail == t.root {
			a.v.Scroll = 0
		} else if c.topOf >= 0 {
			// Retain the existing row in sight if at all possible. The
			// chapter title is itself a clickable way back on small screens.
			want := min(cursor, c.topOf+max(170, view.H*.64))
			a.v.Scroll = max(a.v.Scroll, min(m.ceiling, want-view.H+2*insetY))
		}
		a.work.revealTrail = ""
		if startScroll != a.v.Scroll && !a.work.motion.still {
			a.work.motion.cancelWheel()
			a.work.motion.wheel(a.clock(), a.v.Scroll-startScroll)
		}
	}
	for i := range m.rows {
		item := &m.rows[i]
		item.rect.X += a.v.Pan.X
		item.rect.Y += roundPoint(origin) - a.v.Scroll + a.v.Pan.Y
		if i > 0 && item.node != "" {
			m.positions = append(m.positions, target{item.node, item.parent, item.rect})
		}
	}
	return *m
}

func (c *trailLayout) front(col trailColumn) float32 {
	t := c.spread
	left, right := col, col
	stack := c.layout.vertical
	if !stack && len(t.levels) > 0 {
		gutter := roundPoint(min(96, max(42, col.width*.083)))
		left.width = roundPoint((col.width - gutter) * .51)
		right.width = col.width - left.width - gutter
		right.x = col.x + left.width + gutter
	}
	e := c.a.field.entry(t.root)
	height := float32(197)
	if e != nil {
		if trailAbstract(e) == "" {
			height -= 45
		}
		if estimatedWrap(e.Title, left.width-18, trailSubjectSize(e.Title, left.width-18)) {
			height += 41
		}
		if len([]rune(trailAbstract(e))) > int(left.width/7.8) {
			height += 23
		}
		if e.Kind == "track" || e.Kind == "event" {
			height += 31
		}
	}
	if c.compact {
		height -= 15
	}
	root := tile{block: block{Special: "entityRoot", ID: t.root}, node: t.root, rect: b(left.x, left.y, left.width, height),
		trail: &trailCell{role: "subject", compact: c.compact}}
	c.layout.rows = append(c.layout.rows, root)
	left.y += height
	if len(t.levels) == 0 {
		col.y = left.y + c.gap
		c.annotation(&col, "empty", t.root, "", 75, &trailCell{role: "empty"})
		return col.y
	}
	l := t.levels[0]
	if stack {
		right.y = left.y + c.gap
	}
	if !stack && len(l.groups) == 1 && l.size == 1 && (l.groups[0].kind == "track" || l.groups[0].kind == "goal") {
		right.y = 9
		c.section(&right, l, l.groups[0], true)
		return max(left.y, right.y)
	}
	// Timed records stay in the subject's margin when a project or
	// goal has a different structural relationship on the other side.
	for i, section := range l.groups {
		column := &right
		if !stack && i > 0 {
			switch section.kind {
			case "activity", "event":
				column = &left
			default:
				if right.y >= left.y+45 {
					column = &left
				}
			}
		}
		if column.y > 0 && !(stack && i == 0) {
			column.y += c.gap
		}
		c.section(column, l, section, false)
	}
	return max(left.y, right.y)
}

func (c *trailLayout) chapter(col trailColumn, level trailLevel) float32 {
	// Only the nearest predecessors can fit. Keep the root as a
	// destination for the ellipsis, even on a very deep path.
	path := make([]string, 1, min(level.depth, 7)+1)
	path[0] = c.spread.root
	path = append(path, c.spread.route.path[max(0, level.depth-7):level.depth]...)
	c.annotation(&col, "chapter", level.parent, "", 51, &trailCell{role: "chapter", depth: level.depth, path: path, count: level.size})
	col.y += 11
	// Use as many columns as can comfortably hold a legible quote.
	n := min(len(level.groups), max(1, int((col.width+34)/320)))
	if c.layout.vertical {
		n = 1
	}
	gap := roundPoint(max(26, min(52, col.width*.042)))
	width := roundPoint((col.width - float32(n-1)*gap) / float32(n))
	if n == 1 && len(level.groups) == 1 {
		width = min(width, 665)
	}
	lanes := make([]trailColumn, n)
	for i := range lanes {
		lanes[i] = trailColumn{x: col.x + float32(i)*(width+gap), y: col.y, width: width}
	}
	highest := col.y
	for _, section := range level.groups {
		i := 0
		for j := 1; j < n; j++ {
			if lanes[j].y < lanes[i].y {
				i = j
			}
		}
		if lanes[i].y > col.y {
			lanes[i].y += c.gap
		}
		c.section(&lanes[i], level, section, false)
		highest = max(highest, lanes[i].y)
	}
	return highest
}
func (c *trailLayout) annotation(col *trailColumn, role, owner, kind string, height float32, data *trailCell) {
	id := fmt.Sprintf("\x00trail/%s/%s/%s", role, kind, owner)
	t := tile{block: block{ID: id, Special: "trail/" + role}, parent: owner, rect: b(col.x, col.y, col.width, height), trail: data}
	c.layout.rows = append(c.layout.rows, t)
	col.y += height
}
func (c *trailLayout) section(col *trailColumn, level trailLevel, section *trailSection, lead bool) {
	rows := &c.layout.rows
	at := len(*rows)
	header := float32(36)
	if c.compact {
		header = 31
	}
	if lead {
		header = 40
	}
	if section.folded {
		c.annotation(col, "group", level.parent, section.kind, header, &trailCell{role: "group", depth: level.depth, section: section})
		return
	}
	col.y += header
	for i, edge := range section.items {
		place := c.spread.locations[edge.ID]
		e := c.a.field.entry(edge.ID)
		if e == nil {
			continue
		}
		data := &trailCell{role: "item", depth: level.depth, section: section, index: i, count: len(section.items), lead: lead,
			more: place.more, expanded: level.active == edge.ID, item: edge, compact: c.compact}
		h := data.height(e, col.width)
		t := tile{block: block{ID: e.ID, Special: "member", IDs: []string{e.ID}}, node: e.ID, parent: level.parent,
			relation: edge.Label, trail: data, rect: b(col.x, col.y, col.width, h)}
		if edge.Proposed {
			t.relation = "待确认"
		}
		*rows = append(*rows, t)
		col.y += h
	}
	// Keep the first navigable row directly behind the subject in the
	// display list, independent of decorative headers.
	cap := *col
	cap.y = (*rows)[at].rect.Y - header
	c.annotation(&cap, "group", level.parent, section.kind, header, &trailCell{role: "group", depth: level.depth, section: section, lead: lead})
	if section.all > len(section.items) || section.open {
		c.annotation(col, "more", level.parent, section.kind, 35, &trailCell{role: "more", depth: level.depth, section: section})
	}
}
func trailSubjectSize(title string, width float32) float32 {
	// Give short headings a little tracking room at the narrow breakpoint
	// rather than leaving an orphaned character on the second line.
	maxSize := float32(30)
	if width < 326 {
		maxSize = 26
	}
	for n := maxSize; n >= 22; n-- {
		if !estimatedWrap(title, width-5, n) {
			return n
		}
	}
	return maxSize - 2
}

func estimatedWrap(s string, width, px float32) bool {
	var total float32
	for _, r := range s {
		if r > 255 {
			total += px
		} else {
			total += px * .56
		}
	}
	return total > width
}

func (cell *trailCell) height(e *Entry, w float32) float32 {
	if cell.lead {
		return 142
	}
	if cell.item.Proposed {
		return 65
	}
	var h float32
	switch e.Kind {
	case "activity", "todo", "event":
		h = 71
	case "idea":
		h = 96
	case "track":
		h = 96
	default:
		h = 91
	}
	if cell.count == 1 && (e.Kind == "idea" || e.Kind == "goal" || e.Kind == "activity") {
		h += 19
	}
	if cell.count == 1 && estimatedWrap(e.Title, w-54, 17) {
		h += 22
	}
	if cell.count > 1 && (trailAbstract(e) == "" || cell.count > 2) {
		h -= 15
	}
	if cell.compact {
		h -= 8
	}
	if cell.section.label == "" {
		h += 18
	}
	return max(h, 49)
}

func trailAbstract(e *Entry) string {
	text := strings.TrimSpace(cmp.Or(e.Next, e.Note, e.Progress))
	if text == "" {
		return ""
	}
	// The relationship preview is a single paragraph. Do not scan a
	// whole book on every pointer movement.
	if len(text) > 1400 {
		text = strings.ToValidUTF8(text[:1400], "")
	}
	text = strings.Join(strings.Fields(text), " ")
	return strings.TrimLeft(text, "#> ")
}
