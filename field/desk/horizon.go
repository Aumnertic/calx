package main

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A slot identifies a column and a side of the query bar. The same
// collection keeps that slot while more rows, a ribbon, or a resize just
// change its height. Screen coordinates are still measured on every frame.
type slot struct {
	column int
	above  bool
}

type horizonLayout struct {
	trail              *trailSpread
	home               spread
	page, id, query    string
	columns            int
	list               bool
	slots              []slot
	bar, bounds        box
	above, below       float32
	rows               []tile
	floor, ceiling     float32
	positions          []target
	rawBarY            float32
	branches, vertical bool
}
type target struct {
	ID, Card string
	R        box
}

func (m horizonLayout) keepsSlots(a *state, columns int, list bool) bool {
	if m.columns != columns || m.page != a.v.Page || m.id != a.v.ID || m.query != a.v.Query || list != m.list || len(a.blocksCache) != len(m.slots) {
		return false
	}
	for i, c := range a.blocksCache {
		if c.ID != m.rows[i].ID {
			return false
		}
	}
	return true
}

func (a *state) canQuery() bool {
	switch a.v.Page {
	case "field", "search", "stars", "shelf":
		return true
	}
	return false
}
func (a *state) arrange(view box, above, below float32) horizonLayout {
	if a.atHome() {
		return a.homeLayout(view)
	}
	if a.directory() {
		return a.indexLayout(view, above, below)
	}
	if a.v.Page == "entity" && !a.listed() {
		return a.trailLayout(view)
	}
	if a.inCanvas() {
		return a.branchLayout(view)
	}
	w, h := view.W, view.H
	list := a.listed()
	focus := a.origin != nil
	if focus {
		list = false
	}
	maxCols := 3
	if a.v.Page == "tray" || list {
		maxCols = 1
	}
	gap := float32(14)
	n := max(1, min(maxCols, len(a.blocksCache), int((w+gap)/(253+gap))))
	single := n == 1 || list
	maxWidth := float32(344)
	col := min(maxWidth, float32(math.Floor(float64((w+gap)/float32(n)-gap)/4)*4))
	if n == 1 {
		col = min(w, 616)
	}
	if list {
		col = min(w, 784)
	}
	wgrid := float32(n)*(col+gap) - gap
	left := view.X + float32(math.Round(float64((view.W-wgrid)/2)))
	barW := min(idleSearchWidth, w-4)
	bh := float32(42)
	if a.typing.Peek() {
		barW = min(494, w-4)
	}
	if !a.canQuery() {
		barW = min(363, w-4)
	}
	top := view.Y
	base := top + h*.48
	pad := float32(15)

	ab, be := bh/2+above+pad, bh/2+below+pad
	up, down := make([]float32, n), make([]float32, n)
	m := horizonLayout{bounds: view, above: above, below: below, page: a.v.Page, id: a.v.ID, query: a.v.Query, columns: n, list: list}
	hold := a.work.layout.keepsSlots(a, n, list)
	if hold {
		m.slots = a.work.layout.slots
	} else {
		m.slots = make([]slot, len(a.blocksCache))
	}
	if focus {
		base = top
		ab = 0
		be = 0
	}
	if list {
		gap = 10
	}
	// Each view is laid out from its own search axis. Only complete rows
	// move above the axis unless the result set needs another row.
	number := len(a.blocksCache)
	split := n
	if number < 2*n || single || h < 565 || focus {
		split = number
	}
	if number > 2*n && n > 1 && h >= 565 && !focus {
		split = ((number + n - 1) / (2 * n)) * n
		if split < n {
			split = n
		}
	}
	for i, c := range a.blocksCache {
		colIndex := i % n
		high := i >= split
		if hold {
			s := m.slots[i]
			colIndex, high = s.column, s.above
		}
		offsets := down
		if high {
			offsets = up
		}
		if !hold && focus && n == 3 {
			switch {
			case i == 0:
				colIndex = 1
			case c.Special == "compare":
				colIndex = slices.Index(down, slices.Min(down))
			case c.ID == "rel-活动流" && down[2] > 0 && down[0] > 0 && len(a.pins) < 2:
				colIndex = 1
			case down[0] <= down[2]:
				colIndex = 0
			default:
				colIndex = 2
			}
		} else if !hold && ((high && i >= split+n) || (!high && i >= n)) {
			colIndex = slices.Index(offsets, slices.Min(offsets))
		}
		if !hold {
			m.slots[i] = slot{colIndex, high}
		}
		item := a.tile(c, col)
		// Query, collections and lists can display every row. Dedicated views
		// use the body width for longer excerpts without multiplying cards.
		item.rect.X = left + float32(colIndex)*(col+gap)
		y := be + offsets[colIndex]
		if high {
			y = -ab - offsets[colIndex] - item.rect.H
		}
		item.rect.Y = y
		offsets[colIndex] += item.rect.H + gap
		m.rows = append(m.rows, item)
	}
	aboveExtent := max(0, slices.Max(up)-gap)
	belowExtent := max(0, slices.Max(down)-gap)
	if focus {
		base = top + max(0, min(118, (h-belowExtent)*.4))
	} else if list || single {
		base = top + ab - 4
		if !list && n == 1 && w > 650 {
			base = max(base, top+min(h*.42, (h+ab-belowExtent-be)/2))
		}
	} else if aboveExtent > 0 {
		base = top + max(h*.34, min(h*.66, (h+aboveExtent+ab-belowExtent-be)/2))
	} else {
		base = top + max(ab, min(h*.44, (h+ab-belowExtent-be)/2))
	}
	if len(m.rows) == 0 && !focus {
		base = top + min(h*.34, 180)
	}
	upper := base - ab - aboveExtent
	lower := base + be + belowExtent
	m.floor = min(0, upper-top)
	m.ceiling = max(0, lower-(view.Y+h))
	if m.floor > -6 {
		m.floor = 0
	}
	if m.ceiling < 6 {
		m.ceiling = 0
	}
	a.v.Scroll = max(m.floor, min(m.ceiling, a.v.Scroll))
	a.maxScroll = m.ceiling
	dy := float32(math.Round(float64(base))) - a.v.Scroll
	for i := range m.rows {
		item := &m.rows[i]
		item.rect.Y += dy
		if item.Special != "center" && item.Special != "journal" && item.Special != "calendar" {
			for j, id := range item.IDs[:item.limit] {
				rr := b(item.rect.X+6, item.rect.Y+45+float32(j)*item.step, item.rect.W-12, item.step)
				m.positions = append(m.positions, target{id, item.ID, rr})
			}
		}
	}
	m.rawBarY = dy - bh/2
	barY := max(top+above, min(m.rawBarY, top+h-bh-below))
	m.bar = b(float32(math.Round(float64(view.X+(view.W-barW)/2))), float32(math.Round(float64(barY))), barW, bh)
	return m
}

func (a *state) paint(p *ui.Painter, r box) {
	if r.W < 2 || r.H < 2 {
		return
	}
	assets()
	g := painter{p, a}
	mv := &a.work.motion
	mv.begin(p.Now(), p.ReduceMotion() || a.field.Settings.ReducedMotion, a.hover)
	a.size = Pt{r.W, r.H}
	a.hits = a.hits[:0]
	a.pane = box{}
	g.Fill(r, paper, 0)
	branch := a.relationFrame(mv)
	if branch != nil && branch == a.relation && branch.motion.reveal >= .375 {
		g.relationOverlay(branch, r)
		g.notice()
		if mv.active && !mv.still {
			p.AnimationFrame()
		}
		return
	}
	rebuild := a.blocksCache == nil
	if rebuild {
		a.blocksCache = a.blocks()
		if a.blocksCache == nil {
			// An empty projection is still a completed query.
			a.blocksCache = []block{}
		}
		if a.atHome() {
			a.work.book.week = a.field.weekPage(a.v.Week, a.today)
		}
		a.work.hasWaiting = a.field.collection("check") != nil && len(a.field.waiting(a.today)) > 0
	}
	w := r.W
	if a.v.Selected != "" && a.origin == nil {
		pw := min(396, max(318, float32(math.Round(float64(r.W*.27)))))
		if r.W >= 800 {
			w -= pw + 12
		} else {
			pw = min(398, r.W-20)
		}
		a.pane = b(r.W-pw-9, 12, pw, r.H-24)
	}
	lane := float32(76)
	if w < 1080 {
		lane = 59
	}
	if w < 750 {
		lane = 12
	}
	top := float32(52)
	bottom := float32(36)
	if w < 750 {
		top = 57
		bottom = 58
	}
	if a.origin != nil {
		top = 148
		bottom = 52
	}
	if w >= 750 {
		top = 81
		bottom = 68
	}
	bounds := b(lane, top, max(190, w-2*lane), max(130, r.H-top-bottom))
	ab, be := float32(0), float32(0)
	if a.canQuery() {
		bw := idleSearchWidth
		if a.typing.Peek() {
			bw = 494
		}
		ab, be = g.queryBand(min(bw, bounds.W-4))
	}
	if len(a.work.picked) > 0 && a.canQuery() {
		ab, be = 0, 0
	}
	if a.v.Page == "week" {
		ab = 36
	}
	// Hover and scene motion do not move the home columns or graph targets.
	// A wheel offset can shift the transient bar until the next frame.
	prev := &a.work.layout
	reuse := a.inCanvas() && prev.branches ||
		a.atHome() && prev.home.heading.W > 0 && prev.bar.Y == prev.rawBarY
	if rebuild || !reuse || prev.bounds != bounds || prev.list != a.listed() || mv.where != a.v {
		a.work.layout = a.arrange(bounds, ab, be)
	}
	if sought := a.work.revealID; sought != "" {
		a.work.revealID = ""
		prev := a.v.Scroll
		for _, target := range a.work.layout.positions {
			if target.ID == sought {
				a.reveal(sought)
				break
			}
		}
		if prev != a.v.Scroll {
			a.work.layout = a.arrange(bounds, ab, be)
		}
	}
	mv.compose(a, &a.work.layout)
	mv.move(&mv.width, b(0, 0, w, 1), panelMotion)
	liveWidth := mv.width.rect.W
	g.paintField(liveWidth)
	if a.origin == nil {
		g.workspaceBar(liveWidth)
		g.paperEdge(liveWidth)
		if a.inCanvas() {
			g.canvasControls(liveWidth)
		}
		g.popLayer(&mv.toolbar, !a.inCanvas() && !a.atHome(), r, Pt{Y: -6}, func(pg painter) { pg.centerTools(liveWidth) })
	} else {
		g.focusHeader()
		if r.W >= 760 {
			g.hints(w, r.H, "点击切换焦点    ·    P 固定对照    ·    Esc 返回原处")
		}
	}
	g.paintPanel(r)
	from := float32(14)
	if a.work.flyout == "stars" {
		from = -14
	}
	g.popLayer(&mv.shelf, a.work.flyout != "" && a.origin == nil, r, Pt{X: from}, func(pg painter) { pg.flyout() })
	g.popLayer(&mv.menu, a.menu.cmd != "", r, Pt{Y: -7}, func(pg painter) { pg.popup() })
	if a.holding && a.dragging {
		g.dragPreview()
	}
	if branch != nil {
		g.relationOverlay(branch, r)
	}
	g.notice()
	if mv.active && !mv.still {
		p.AnimationFrame()
	}
}
func (g painter) hints(w, h float32, t string) { g.center(t, b(0, h-44, w, 32), 12, gray, s.Regular) }
func (g painter) paintField(w float32) {
	a := g.a
	m := &a.work.layout
	if a.cardFrames == nil {
		a.cardFrames = map[string]box{}
	} else {
		clear(a.cardFrames)
	}
	clip := m.bounds
	clip.X = 0
	clip.W = w
	clip.X -= 13
	clip.W += 26
	clip.Y -= 10
	clip.H += 20
	// The control bar sticks to the edge, but the cards keep scrolling behind it.
	if a.origin == nil && !m.branches && !a.atHome() {
		bar := a.work.motion.bar.rect
		if bar.Y <= m.bounds.Y+m.above+1 {
			top := bar.Y + bar.H + m.below + 6
			clip.H -= top - clip.Y
			clip.Y = top
		}
		if bar.Y+bar.H+m.below >= m.bounds.Y+m.bounds.H-1 {
			clip.H = bar.Y - m.above - clip.Y - 6
		}
	}
	if clip.H <= 0 {
		return
	}
	mv := &a.work.motion
	g.clipping(clip, 0, func() {
		g.popLayer(&mv.cover, a.atHome(), b(0, 0, a.size.X, a.size.Y), Pt{X: -16}, func(pg painter) {
			pg.homePage(m.home.shift(a.v.Scroll - mv.scroll))
		})
		for _, c := range mv.order[len(m.rows):] {
			g.drawCard(c, nil)
		}
		// Paint the moving subject last, above the branches it crosses.
		first := 0
		if m.branches {
			first = 1
		}
		for i := first; i < len(m.rows); i++ {
			g.drawCard(mv.order[i], &m.rows[i])
		}
		if m.branches {
			g.drawCard(mv.order[0], &m.rows[0])
		}
		if len(m.rows) == 0 && a.origin == nil && !a.atHome() {
			lo := m.bar.Y + m.bar.H + m.below + 15
			g.emptyState(b(clip.X, lo, clip.W, clip.Y+clip.H-lo))
		}
	})
	if m.ceiling-m.floor > 0 {
		g.scrollbar(b(w-12, m.bounds.Y, 9, m.bounds.H), a.v.Scroll-m.floor, m.ceiling-m.floor)
	}
	if a.listed() && w >= 750 && !m.branches && !a.directory() {
		g.listRail()
	}
}
func (g painter) centerTools(w float32) {
	a := g.a
	r := a.work.motion.bar.rect
	if a.canQuery() {
		if r.X > 137 {
			mark := b(r.X-142, r.Y, 128, r.H)
			g.right("calx", mark, 21, body, s.Bold)
			g.dot(Pt{r.X - 9, mid(mark).Y + 6}, 4, violet)
			g.hit(mark, "home", "", "回到原野")
		}
		if a.v.Page == "field" && !a.field.Settings.HideDate && w-r.X-r.W > 157 && len(a.work.picked) == 0 {
			d := a.today
			date := d.Format("1 月 2 日") + "  周" + string([]rune("日一二三四五六")[d.Weekday()])
			box := b(r.X+r.W+12, r.Y+4, 125, 34)
			g.txt(date, box.X+4, box.Y+9, 12.5, gray, s.Regular, box.W, 1)
			g.hit(box, "view", "week", "打开本周")
		} else if a.v.Page != "field" && !a.field.Settings.HideCounts && w-r.X-r.W > 154 && len(a.work.picked) == 0 {
			x := r.X + r.W + 14
			count := 0
			unique := map[string]bool{}
			for _, c := range a.blocksCache {
				if c.Special != "matches" {
					for _, id := range c.IDs {
						unique[id] = true
					}
				}
			}
			count = len(unique)
			label := fmt.Sprintf("%d 个集合   ·   %d 条", len(a.blocksCache), count)
			if a.v.Page == "search" {
				label = fmt.Sprintf("%d 条结果", count)
			}
			g.txt(label, x, r.Y+13, 12, gray, s.Regular, w-x-47, 1)
		}
		g.queryBar(r)
	} else {
		g.localBar(r)
	}
	if len(a.work.picked) > 0 {
		g.selectionBar(r)
	}
}
func (g painter) selectionBar(r box) {
	a := g.a
	{
		bg := b(r.X, r.Y, r.W, r.H)
		g.sheet(bg, 21, insetColor)
		g.hit(bg, "block", "", "")
		g.txt(fmt.Sprintf("已选 %d 项", len(a.work.picked)), r.X+18, r.Y+12, 13.5, ink, s.Medium, max(0, r.W-231), 1)
		for i, btn := range [][3]string{{"collectPicked", "folders", "将所选条目组成集合"}, {"compose", "files", "整理成稿"}, {"batchDesk", "book-open", "并排打开"}, {"batchStage", "tray", "批量暂存"}, {"archive", "archive", "移入回收站"}, {"unpick", "close", "取消选择"}} {
			g.tool(b(r.X+r.W-217+float32(i)*35, r.Y+4, 34, 34), btn[0], "", btn[1], btn[2], false)
		}
	}
}
func (g painter) localBar(r box) {
	a := g.a
	v := a.v
	title, ic := "暂存", "tray"
	switch v.Page {
	case "week":
		title = a.period().label()
		ic = "calendar"
	case "day":
		title = v.Day
		ic = "activity"
	case "trash":
		title = "回收站"
		ic = "archive"
	}
	g.sheet(r, r.H/2, insetColor)
	if r.X > 62 {
		g.tool(b(r.X-44, r.Y+4, 34, 34), "search", "", "search", "全局搜索", false)
	}
	right := b(r.X+r.W-39, r.Y+4, 34, 34)
	if v.Page == "week" {
		g.tool(b(r.X+5, r.Y+4, 34, 34), "prev", "", "left", "上一"+a.period().name, false)
		g.tool(right, "next", "", "right", "下一"+a.period().name, false)
		for i, item := range [][2]string{{"week", "周"}, {"month", "月"}, {"year", "年"}} {
			slot := b(mid(r).X-71+float32(i)*48, r.Y-34, 45, 26)
			color := gray
			if a.period().unit == item[0] || g.over("unit", item[0]) {
				g.Fill(slot, white, 8)
				color = ink
			}
			g.center(item[1], slot, 13, color, s.Medium)
			g.hit(slot, "unit", item[0], "切换周期")
		}
		g.center(title, b(r.X+40, r.Y, r.W-80, r.H), 14, ink, s.Medium)
		g.hit(b(r.X+40, r.Y, r.W-80, r.H), "today", "", "回到本"+a.period().name)
		return
	}
	g.tool(b(r.X+5, r.Y+4, 34, 34), "back", "", "arrow-left", "返回上一步", false)
	g.icon(ic, r.X+48, r.Y+12, 18, violet)
	g.txt(title, r.X+78, r.Y+11, 15, ink, s.Semibold, r.W-119, 1)
	switch v.Page {
	case "tray":
		g.tool(right, "week", "", "pen", "带入周手记", false)
	case "trash":
		g.tool(right, "restoreAll", "", "undo", "还原全部", false)
	}
}
func (g painter) listRail() {
	a := g.a
	m := a.work.layout
	if len(m.rows) < 2 {
		return
	}
	x := m.bounds.X + max(10, (m.rows[0].rect.X-m.bounds.X)/2)
	top := m.bounds.Y + 105
	step := min(24, (m.bounds.H-195)/float32(len(m.rows)))
	if step < 6 {
		return
	}
	for i, t := range m.rows {
		y := top + float32(i)*step
		active := t.rect.Y <= m.bounds.Y+70 && t.rect.Y+t.rect.H >= m.bounds.Y
		width := float32(12)
		c := dim
		if active || g.over("jump", t.ID) {
			width = 22
			c = violet
		}
		g.Fill(b(x-width/2, y, width, 2), c, 1)
		g.hit(b(x-18, y-step/2, 36, step), "jump", t.ID, t.Title)
	}
}
func (a *state) jump(id string) {
	for _, t := range a.work.layout.rows {
		if t.ID == id {
			m := a.work.layout
			a.v.Scroll = max(m.floor, min(m.ceiling, a.v.Scroll+t.rect.Y-m.bar.Y-m.bar.H-m.below-16))
			a.repaint()
			return
		}
	}
}
func (a *state) spatialOrder() []target {
	out := slices.Clone(a.work.layout.positions)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].R.Y == out[j].R.Y {
			return out[i].R.X < out[j].R.X
		}
		return out[i].R.Y < out[j].R.Y
	})
	return out
}
func (a *state) currentName() string {
	if e := a.field.entry(a.v.ID); e != nil && a.v.Page == "entity" {
		return e.Title
	}
	if c := a.field.collection(a.v.ID); c != nil && a.v.Page == "collection" {
		return c.Title
	}
	if a.v.Page == "week" {
		return a.period().label()
	}
	return strings.TrimSpace(map[string]string{"field": "原野", "stars": "收藏", "shelf": "全部集合", "search": "搜索", "tray": "暂存", "trash": "回收站"}[a.v.Page])
}
