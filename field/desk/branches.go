package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
)

// An unfiltered field is a directory. The result of each collection query
// provides its count and nothing inside the collection receives a hit.
func (a *state) directory() bool {
	switch a.v.Page {
	case "field", "stars", "shelf":
		return true
	case "search":
		return a.v.Query == ""
	}
	return false
}
func (a *state) inCanvas() bool { return a.v.Page == "collection" || a.v.Page == "entity" }

func roundPoint(x float32) float32 { return float32(math.Round(float64(x))) }
func (a *state) indexLayout(view box, above, below float32) horizonLayout {
	list := a.listed()
	gap, height := float32(14), float32(72)
	cols := max(1, min(3, len(a.blocksCache), int((view.W+gap)/(218+gap))))
	if list {
		cols = 1
		height = 51
		gap = 3
	}
	if view.W < 510 && !list {
		height = 62
		gap = 11
	}
	if a.field.Settings.Compact {
		height = max(44, height-14)
		gap = max(3, gap-5)
	}
	column := min(278, float32(math.Floor(float64((view.W+gap)/float32(cols)-gap))))
	if cols == 1 {
		column = min(view.W, 458)
	}
	if list {
		column = min(view.W, 562)
	}
	bw := min(view.W-4, idleSearchWidth)
	if a.typing.Peek() {
		bw = min(view.W-4, 494)
	}
	rows := (len(a.blocksCache) + cols - 1) / cols
	blockHeight := max(0, float32(rows)*(height+gap)-gap)
	space := float32(39)
	if a.typing.Peek() || view.W < 510 || list {
		space = 18
	}
	total := above + 42 + below + space + blockHeight
	start := view.Y + max(10, (view.H-total)*.46)
	if list {
		start = view.Y + 14
	}
	m := horizonLayout{page: a.v.Page, query: a.v.Query, columns: cols, list: list, bounds: view, above: above, below: below}
	m.ceiling = max(0, start+total-(view.Y+view.H)+8)
	a.v.Scroll = max(0, min(m.ceiling, a.v.Scroll))
	a.maxScroll = m.ceiling
	m.rawBarY = roundPoint(start+above) - a.v.Scroll
	m.bar = b(roundPoint(mid(view).X-bw/2), max(view.Y+above, m.rawBarY), bw, 42)
	top := m.rawBarY + 42 + below + space
	for i, c := range a.blocksCache {
		row, col := i/cols, i%cols
		inRow := min(cols, len(a.blocksCache)-row*cols)
		x := mid(view).X - (float32(inRow)*(column+gap)-gap)*.5 + float32(col)*(column+gap)
		r := b(roundPoint(x), roundPoint(top)+float32(row)*(height+gap), column, height)
		c.Special = "group"
		m.rows = append(m.rows, tile{block: c, rect: r})
		m.positions = append(m.positions, target{c.ID, c.ID, r})
		m.slots = append(m.slots, slot{column: col})
	}
	return m
}

func (g painter) groupTile(t tile, r box) {
	a := g.a
	root := t.Special == "groupRoot"
	c := a.field.collection(t.ID)
	if c == nil {
		return
	}
	if root && a.collectionSpread() {
		g.collectionCover(t, r, c)
		return
	}
	if !root && a.atHome() {
		g.directoryLine(t, r, c)
		return
	}
	focus := a.work.chosen == t.ID || a.queryCollectionChosen(t.ID)
	hover := max(g.hoverAmount("open", t.ID), g.hoverAmount("menu", t.ID))
	picked := a.holding && a.press.cmd == "open" && a.press.id == t.ID
	if picked {
		hover = 1
	}
	ground := page.Mix(insetColor, hover)
	stroke := edge.Mix(gray, .37*hover)
	if root {
		ground = insetColor
		stroke = border
	}
	if focus {
		stroke = violet
		ground = whiteTint(violet, .075)
	}
	if a.listed() && !root {
		if hover > 0 || focus {
			g.Fill(r, ground, 9)
		}
		g.Line(r.X+8, r.Y+r.H, r.X+r.W-8, r.Y+r.H, 1, edge)
	} else {
		g.Fill(r, ground, 13)
		g.Border(r, stroke, 1, 13)
	}
	left, y := r.X+19, mid(r).Y
	if root {
		g.hit(r, "block", "", "")
		g.icon(cmp.Or(c.Icon, "folder"), left, r.Y+19, 17, violet)
		g.txt("集合", left+24, r.Y+19, 12.5, gray, s.Medium, 64, 1)
		g.tool(b(r.X+r.W-80, r.Y+10, 32, 32), "star", t.ID, "star", "收藏集合", c.Star)
		g.tool(b(r.X+r.W-42, r.Y+10, 32, 32), "menu", t.ID, "more", "集合设置", false)
		g.txt(c.Title, left, r.Y+52, 19, ink, s.Semibold, r.W-38, 1)
		g.txt(fmt.Sprintf("%d 个条目", len(t.IDs)), left, r.Y+r.H-34, 12.5, gray, s.Regular, r.W-85, 1)
		g.tool(b(r.X+r.W-42, r.Y+r.H-42, 32, 32), "addIn", t.ID, "plus", "在集合内新建", false)
		return
	}
	g.hit(r, "open", t.ID, "")
	g.icon(cmp.Or(c.Icon, "folder"), left, y-9, 18, gray.Mix(ink, hover))
	right := r.X + r.W
	menu := b(right-46, y-17, 34, 34)
	star := a.v.Page == "shelf" || a.v.Page == "stars"
	titleWidth := r.W - 105
	if a.size.X < 750 || a.field.Settings.HideCounts || star {
		// A touch screen cannot reveal the menu on hover. Give both the
		// count and the menu their own space when the card is wide enough.
		g.tool(menu, "menu", t.ID, "more", "集合设置", false)
		if star {
			titleWidth -= 36
			g.tool(b(right-82, y-17, 34, 34), "star", t.ID, "star", "收藏集合", c.Star)
		}
		if !a.field.Settings.HideCounts && titleWidth >= 132 {
			titleWidth -= 39
			g.right(fmt.Sprint(len(t.IDs)), b(left+32+titleWidth+3, y-12, 36, 24), 13, gray, s.Regular)
		}
	} else {
		g.center(fmt.Sprint(len(t.IDs)), menu, 13, gray.Alpha(1-hover), s.Regular)
		g.icon("more", mid(menu).X-8, y-8, 16, body.Alpha(hover))
		g.hit(menu, "menu", t.ID, "集合设置")
	}
	g.txt(t.Title, left+32, y-10, 15, body.Mix(ink, hover), s.Medium, titleWidth, 1)
}

// A collection opens with its members. The optional list mode of an
// entity keeps a compact, single-hop index for quick keyboard traversal.
func (a *state) branchLayout(view box) horizonLayout {
	list := a.listed()
	vertical := view.W < 628 || list
	m := horizonLayout{page: a.v.Page, id: a.v.ID, bounds: view, branches: true, vertical: vertical, list: list, columns: 2}
	collection := a.v.Page == "collection"
	spread := collection && !list
	rootW := min(282, roundPoint(view.W*.34))
	room := min(116, max(72, roundPoint(view.W*.115)))
	leafW := min(436, view.W-rootW-room)
	gap := float32(14)
	if a.field.Settings.Compact {
		gap = 8
	}
	if vertical {
		m.columns = 1
		rootW = min(view.W, 574)
		leafW = rootW - 28
		if spread {
			leafW = rootW
		}
		if list {
			leafW = rootW
			gap = 5
		}
	}
	root := tile{block: block{ID: a.v.ID, Special: "entityRoot"}, node: a.v.ID}
	rootH := float32(186)
	if collection {
		if len(a.blocksCache) > 0 {
			root.block = a.blocksCache[0]
		}
		root.Special = "groupRoot"
		rootH = 124
		if spread {
			root.relation = a.collectionRhythm(root)
			rootH = 224
			if vertical || view.H < 420 {
				rootH = 168
			}
		}
	} else if e := a.field.entry(a.v.ID); e != nil && e.Note == "" && e.Next == "" {
		rootH = 135
	}
	m.rows = append(m.rows, root)
	add := func(t tile, height float32) {
		t.parent = a.v.ID
		t.rect = b(0, 0, leafW, height)
		m.rows = append(m.rows, t)
	}
	seen := map[string]int{}
	for _, group := range a.blocksCache {
		label := ""
		if !collection {
			label = group.Title
			if group.ID == "rel-活动流" {
				add(tile{block: block{ID: "@stream", Special: "stream", IDs: group.IDs}}, 42)
				if a.v.Fold {
					continue
				}
			}
		}
		for _, id := range group.IDs {
			e := a.field.entry(id)
			if e == nil {
				continue
			}
			seen[id]++
			key := id
			if seen[id] > 1 {
				key = fmt.Sprintf("%s\x00%d", id, seen[id])
			}
			child := tile{block: block{ID: key, Special: "member", IDs: []string{id}, Projection: group.Projection}, node: id, relation: label}
			if spread {
				// In a spread the tile is a single row. Its one-based limit is
				// also the position in the collection's actual display order.
				child.limit = len(m.rows)
			}
			h := float32(90)
			if label == "" && group.Projection == "简洁" {
				h = 58
			} else if e.Note == "" && e.Next == "" && group.Projection != "动态" && group.ID != "check" {
				h = 62
			}
			if label != "" {
				h += 22
			}
			if e.Kind == "track" && (group.Projection == "进度" || group.Projection == "本周次数") && !list && (leafW >= 285 || spread) {
				h += 25
			}
			if a.field.Settings.Compact && h > 70 {
				h -= 9
			}
			if list {
				h = 52
			}
			add(child, h)
		}
	}
	if len(m.rows) == 1 {
		add(tile{block: block{ID: "@add", Special: "branchEmpty"}}, 68)
	}
	height := -gap
	for _, t := range m.rows[1:] {
		height += t.rect.H + gap
	}
	total := max(rootH, height)
	x := roundPoint(mid(view).X - (rootW+room+leafW)/2)
	if vertical {
		total = height + rootH + 26
		x = roundPoint(mid(view).X - rootW/2)
	}
	m.ceiling = max(0, total+40-view.H)
	a.v.Scroll = max(0, min(a.v.Scroll, m.ceiling))
	a.maxScroll = m.ceiling
	y := roundPoint(view.Y+max(20, (view.H-total)*.49)) - a.v.Scroll
	if list && m.ceiling == 0 {
		y = roundPoint(view.Y + min(80, (view.H-total)*.5))
	}
	rx, ry := x, y+max(0, (height-rootH)*.5)
	lx, ly := x+rootW+room, y+max(0, (rootH-height)*.5)
	if vertical {
		ry = y
		lx = x + rootW - leafW
		ly = y + rootH + 26
	} else {
		// Keep the source in sight even with hundreds of children.
		ry = max(view.Y+12, min(ry, view.Y+view.H-rootH-12))
		if spread && height > view.H {
			ry = mid(view).Y - rootH*.5
		}
	}
	p := a.v.Pan
	m.rows[0].rect = b(rx+p.X, roundPoint(ry)+p.Y, rootW, rootH)
	for i := 1; i < len(m.rows); i++ {
		t := &m.rows[i]
		t.rect.X, t.rect.Y = lx+p.X, roundPoint(ly)+p.Y
		ly += t.rect.H + gap
		if t.node != "" {
			m.positions = append(m.positions, target{t.node, a.v.ID, t.rect})
		}
	}
	return m
}

func (g painter) branchTile(t tile, r box) {
	a := g.a
	if a.collectionSpread() {
		if t.Special == "branchEmpty" {
			g.collectionEmpty(r)
		} else if e := a.field.entry(t.node); e != nil {
			g.collectionMember(t, r, *e)
		}
		return
	}
	switch t.Special {
	case "branchEmpty":
		g.StrokeDashed(r, border, 12, 1)
		cmd, name := "link", "＋  建立关联"
		if a.v.Page == "collection" {
			cmd, name = "addIn", "＋  在集合内新建"
		}
		g.center(name, r, 14, body, s.Medium)
		g.hit(r, cmd, a.v.ID, "")
		return
	case "stream":
		g.sheet(r, 11, page)
		g.icon("activity", r.X+16, r.Y+13, 16, gray)
		g.txt(fmt.Sprintf("活动流   %d", len(t.IDs)), r.X+42, r.Y+12, 14, body, s.Medium, r.W-92, 1)
		arrow := "chevron-up"
		if a.v.Fold {
			arrow = "down"
		}
		g.icon(arrow, r.X+r.W-33, r.Y+12, 17, body)
		g.hit(r, "fold", "", "收起或展开活动流")
		return
	}
	e := a.field.entry(t.node)
	if e == nil {
		return
	}
	home := t.Special == "entityRoot"
	selected := a.v.Selected == e.ID || a.work.chosen == e.ID || slices.Contains(a.work.picked, e.ID)
	hot := max(g.hoverAmount("row", e.ID), g.hoverAmount("peek", e.ID))
	fg, stroke := page.Mix(insetColor, hot), edge.Mix(gray, .38*hot)
	if home {
		fg = insetColor
		stroke = border
	}
	if selected {
		stroke = violet
		fg = whiteTint(violet, .09)
	}
	g.Fill(r, fg, 13)
	g.Border(r, stroke, 1, 13)
	g.hit(r, "row", e.ID, "")
	x, y, w := r.X+18, r.Y+16, r.W-36
	if home {
		g.icon(entryIcon(*e), x, y, 17, violet)
		g.txt(names[e.Kind], x+24, y, 13, gray, s.Medium, w-98, 1)
		g.tool(b(r.X+r.W-80, r.Y+9, 32, 32), "link", e.ID, "link", "建立关联", false)
		g.tool(b(r.X+r.W-43, r.Y+9, 32, 32), "edit", e.ID, "file-text", "编辑文件", false)
		g.txt(e.Title, x, y+33, 19, ink, s.Semibold, w, 1)
		if r.H >= 180 {
			g.txt(cmp.Or(e.Note, e.Next), x, y+68, 13.5, body, s.Regular, w, 3)
		}
		g.txt(parseDay(e.At).Format("2006 年 1 月 2 日"), x, r.Y+r.H-34, 12, gray, s.Regular, w-45, 1)
		g.tool(b(r.X+r.W-43, r.Y+r.H-43, 32, 32), "row", e.ID, "panel-right", "查看完整内容", false)
		return
	}
	if a.listed() {
		y = r.Y + 15
	} else if t.relation != "" {
		label := t.relation
		if label == "活动流" {
			label = parseDay(e.At).Format("1 月 2 日")
		}
		g.txt(label, x, y-2, 12, gray, s.Regular, w-64, 1)
		y += 22
	}
	if t.relation == "待确认" {
		g.button(b(r.X+r.W-74, mid(r).Y-15, 58, 30), "proposal", e.ID, "", "审核", false)
	} else {
		g.tool(b(r.X+r.W-46, mid(r).Y-17, 34, 34), "peek", e.ID, "panel-right", "在侧栏预览  ⇧ Enter", false)
		if r.W > 258 {
			g.tool(b(r.X+r.W-79, mid(r).Y-17, 33, 34), "writePage", e.ID, "pen", "打开书写页", false)
		}
	}
	textW := w - 32
	if t.relation != "待确认" && r.W > 258 {
		textW -= 33
	}
	if t.relation == "待确认" {
		textW -= 29
	}
	titleWidth := textW - 26
	detail, stamp := "", ""
	if !a.listed() {
		detail, stamp = a.memberText(t, *e)
		if t.relation == "" && t.Projection == "简洁" {
			y = mid(r).Y - 10
		}
	}
	if stamp != "" && titleWidth > 190 {
		width := g.shape(stamp, 12.5, 96, s.Regular, 1).Width + 2
		g.right(stamp, b(x+textW-width, y-1, width, 21), 12.5, gray, s.Regular)
		titleWidth -= width + 14
	}
	g.icon(entryIcon(*e), x, y+2, 16, gray)
	g.txt(e.Title, x+25, y, 15, ink, s.Medium, titleWidth, 1)
	if !a.listed() {
		if detail != "" {
			g.txt(strings.Join(strings.Fields(detail), " "), x, y+31, 13.5, gray, s.Regular, textW, 1)
		}
		if e.Kind == "track" && (t.Projection == "进度" || t.Projection == "本周次数") && r.W >= 285 {
			g.memberWeek(*e, b(x, r.Y+r.H-37, textW, 30), t.Projection == "本周次数")
		}
	}
}

// Per-view projections affect the opened collection, not the directory
// or a different relationship that happens to lead to the same record.
func (a *state) memberText(t tile, e Entry) (detail, stamp string) {
	detail = cmp.Or(e.Next, e.Note)
	if t.relation != "" {
		return detail, ""
	}
	switch t.Projection {
	case "动态":
		detail = cmp.Or(a.field.context(e.ID), detail, e.Source, names[e.Kind])
		stamp = relative(e.At, a.today)
		if stamp == "今天" && len(e.At) >= 16 {
			stamp = e.At[11:16]
		}
	case "简洁":
		detail = ""
		stamp = relative(e.At, a.today)
		if e.Kind == "event" && len(e.At) >= 16 {
			stamp = parseDay(e.At).Format("1/2") + "  " + e.At[11:16]
		}
	case "摘要":
		if t.parent == "check" {
			detail = cmp.Or(a.field.reason(e, a.today), detail)
		}
	case "本周次数":
		if e.Kind != "track" || t.rect.W < 285 {
			stamp = fmt.Sprintf("%d 次活动", a.field.activityCount(e.ID, a.v.Week))
		}
	case "进度":
		if e.Status == "paused" {
			stamp = "已暂停"
		} else if e.Kind != "track" || t.rect.W < 285 {
			stamp = cmp.Or(e.Progress, relative(a.field.stamp(e), a.today))
		}
	}
	return detail, stamp
}

func (g painter) memberWeek(e Entry, r box, count bool) {
	a := g.a
	var totals [7]int
	sum := 0
	for _, id := range a.field.activities(e.ID) {
		d := daysBetween(a.v.Week, parseDay(a.field.entry(id).At))
		if d >= 0 && d < 7 {
			totals[d]++
			sum++
		}
	}
	for i, n := range totals {
		t := a.v.Week.AddDate(0, 0, i)
		c := border
		if n > 0 {
			c = violet
		}
		cell := b(r.X+float32(i)*17, mid(r).Y-4, 9, 9)
		g.Fill(cell, c, 3)
		if day(t) == day(a.today) {
			g.Border(inset(cell, -1.5), gray, 1, 4)
		}
		if n > 0 || day(t) <= day(a.today) {
			hint := fmt.Sprintf("%s · %d 条活动", t.Format("1 月 2 日"), n)
			if n == 0 {
				hint = t.Format("1 月 2 日") + " · 记下活动"
			}
			g.hit(inset(cell, -3.5), "day", day(t)+"/"+e.ID, hint)
		}
	}
	progress := e.Progress
	if count {
		progress = fmt.Sprintf("本周 %d 次", sum)
	}
	if progress != "" {
		g.txt(progress, r.X+126, r.Y+7, 12, gray, s.Regular, r.W-126, 1)
	}
}

func (g painter) canvasControls(w float32) {
	a := g.a
	if len(a.work.picked) > 0 {
		g.selectionBar(b((w-min(352, w-20))*.5, a.size.Y-108, min(352, w-20), 42))
	} else if a.v.Pan != (Pt{}) {
		g.tool(b(w/2-17, a.size.Y-106, 34, 34), "recenter", "", "fit", "回到画布中心", false)
	}
}

func (a *state) panBy(dx, dy float32) {
	if !a.inCanvas() || a.listed() {
		return
	}
	a.work.motion.cancelWheel()
	view := a.work.layout.bounds
	a.v.Pan.X = max(-view.W*.45, min(view.W*.45, a.v.Pan.X+dx))
	if a.maxScroll > 0 {
		a.v.Scroll = max(0, min(a.maxScroll, a.v.Scroll-dy))
	} else {
		a.v.Pan.Y = max(-view.H*.4, min(view.H*.4, a.v.Pan.Y+dy))
	}
	a.hover = hit{}
	a.repaint()
}

// Moving an item between collections stays possible when the directory
// is out of sight. Only show the other home destinations during a drag.
func (g painter) dropChoices() {
	a := g.a
	var places []*Collection
	for _, r := range a.field.Views["field"] {
		if c := a.field.collection(r.ID); c != nil && r.ID != a.work.draggingFrom {
			places = append(places, c)
		}
	}
	if len(places) == 0 {
		return
	}
	n := min(len(places), max(1, int((a.size.X-110)/130)))
	w := min(165, (a.size.X-105)/float32(n))
	for i, c := range places {
		col, row := i%n, i/n
		size := min(n, len(places)-row*n)
		r := b((a.size.X-w*float32(size))/2+w*float32(col)+3, a.size.Y-62-45*float32(row), w-6, 39)
		if r.Y < 45 {
			break
		}
		g.sheet(r, 10, insetColor)
		if inside(r, a.last) {
			g.Border(r, deep, 1, 10)
		}
		g.icon(c.Icon, r.X+12, r.Y+12, 15, gray)
		g.txt(c.Title, r.X+34, r.Y+11, 13, ink, s.Medium, r.W-43, 1)
		g.hit(r, "dropInto", c.ID, "")
	}
}
