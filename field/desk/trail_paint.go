package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
)

// The first two operations on an entry are always the paper and its edge.
// This lets the same entry become the subject without replacing its moving
// surface. At rest the edge disappears into the page.
func (g painter) trailTile(t tile, r box) {
	cell := t.trail
	switch cell.role {
	case "chapter":
		g.trailChapter(r, t)
		return
	case "group":
		g.trailHeading(r, cell)
		return
	case "more":
		group := cell.section
		title := "收起"
		if n := group.all - len(group.items); n > 0 {
			title = fmt.Sprintf("再看 %d 条", min(n, 12))
		}
		g.wordAction(b(r.X, r.Y, 102, 31), "trailMore", group.key, "", title, "调整这一组显示的条目数", false)
		return
	case "empty":
		g.Line(r.X, r.Y, r.X+r.W, r.Y, 1, border)
		g.txt("还没有关联", r.X+4, r.Y+30, 14, gray, s.Regular, r.W-132, 1)
		g.wordAction(b(r.X+r.W-120, r.Y+21, 120, 36), "link", t.parent, "plus", "建立关联", "选择已有条目或写一条新的", false)
		return
	}
	a := g.a
	e := a.field.entry(t.node)
	if e == nil {
		return
	}
	selected := e.ID == a.work.chosen || a.v.Selected == e.ID || slices.Contains(a.work.picked, e.ID)
	hot := max(g.hoverAmount("row", e.ID), g.hoverAmount("peek", e.ID), g.hoverAmount("trailNext", e.ID))
	accent := tone(*e)
	ground := paper.Mix(insetColor, hot*.6)
	stroke := ground
	if cell.expanded && !cell.lead {
		ground = paper.Mix(accent, .059+hot*.034)
		stroke = ground
	}
	if selected {
		ground = paper.Mix(accent, .095)
		stroke = paper.Mix(accent, .48)
	}
	if linked := g.trailCrossHover(e.ID); linked > 0 {
		stroke = paper.Mix(accent, .65*linked)
		ground = ground.Mix(accent, .055*linked)
	}
	g.Fill(r, ground, 10)
	g.Border(r, stroke, 1, 10)
	g.hit(r, "row", e.ID, g.trailAlsoLinked(e))
	if cell.role == "subject" {
		g.trailSubject(r, e, hot)
		return
	}
	if cell.item.Proposed {
		g.StrokeDashed(inset(r, 1), border, 8, 1)
		g.icon(entryIcon(*e), r.X+12, r.Y+12, 16, gray)
		g.txt(e.Title, r.X+36, r.Y+10, 14, ink, s.Medium, r.W-111, 1)
		g.txt(cell.item.Label+" · "+names[e.Kind], r.X+36, r.Y+34, 12, gray, s.Regular, r.W-111, 1)
		g.button(b(r.X+r.W-67, mid(r).Y-15, 56, 30), "proposal", e.ID, "", "审核", false)
		return
	}
	g.trailItem(r, e, cell, hot, selected)
}

func trailDate(e *Entry) string {
	raw := trailSubjectDate(e)
	if raw == "" {
		return ""
	}
	day, clock := calendarStamp(raw)
	date := parseDay(day)
	if date.IsZero() {
		return ""
	}
	tag := ""
	if raw == e.Due {
		tag = "截止  "
	} else if raw == e.Review {
		tag = "回看  "
	}
	label := tag + date.Format("2006 年 1 月 2 日")
	if clock != "" {
		return label + "  " + clock
	}
	return label + "   周" + agendaWeekday(date)
}

func (g painter) trailSubject(r box, e *Entry, hot float32) {
	small := r.W < 350
	x, y := r.X+9, r.Y+5
	w := r.W - 18
	accent := tone(*e)
	g.icon(entryIcon(*e), x, y+3, 18, accent)
	g.txt(names[e.Kind], x+26, y+3, 13, accent, s.Medium, 45, 1)
	if date := trailDate(e); date != "" {
		g.Line(x+70, y+6, x+70, y+19, 1, border)
		ink := gray.Mix(accent, g.hoverAmount("trailDate", e.ID))
		n := g.txt(date, x+86, y+3, 12.5, ink, s.Regular, w-90, 1)
		g.hit(b(x+80, y-4, n+14, 33), "trailDate", e.ID, "在日历里查看")
	}
	size := trailSubjectSize(e.Title, w)
	if r.H < 161 {
		size -= 2
	}
	y += 43
	titleWidth := max(1, w-1)
	g.bookText(e.Title, b(x, y, titleWidth, 2.68*size), "Songti SC", size, s.Semibold, pageInk.Mix(deep, hot*.46), 2, false)
	y += size*1.34 + 14
	if estimatedWrap(e.Title, titleWidth, size) {
		y += size * 1.34
	}
	bottom := r.Y + r.H - 38
	switch e.Kind {
	case "track":
		bottom -= 34
		g.trailRhythm(b(x, bottom, w, 27), e, true)
	case "event":
		bottom -= 32
		g.Line(x, bottom+11, x+24, bottom+11, 2, accent)
		g.txt("在日历中打开", x+32, bottom+2, 13, body, s.Medium, w-49, 1)
		g.hit(b(x, bottom-3, 138, 28), "trailDate", e.ID, "把日期和这条日程一起带回日历")
	}
	lines := int((bottom - y + 2) / 22)
	if lines > 0 {
		g.txt(trailAbstract(e), x, y, 14.5, body, s.Regular, w, min(3, lines))
	}
	by := r.Y + r.H - 36
	if small {
		g.wordAction(b(x-7, by, 103, 32), "link", e.ID, "link", "建立关联", "选择已有条目或新建    L", false)
		g.tool(b(x+110, by, 32, 32), "edit", e.ID, "file-text", "编辑文件    E", false)
		g.tool(b(x+150, by, 32, 32), "peek", e.ID, "panel-right", "查看完整内容", false)
	} else {
		g.wordAction(b(x-10, by, 105, 32), "link", e.ID, "link", "建立关联", "选择已有条目或新建    L", false)
		g.wordAction(b(x+102, by, 76, 32), "edit", e.ID, "file-text", "文件", "编辑文件    E", false)
		g.wordAction(b(x+187, by, 76, 32), "peek", e.ID, "panel-right", "预览", "查看完整内容    ⇧ Enter", false)
	}
	if e.Kind == "todo" || e.Kind == "goal" {
		icon := "circle"
		if e.Status == "done" {
			icon = "circle-check"
		}
		g.tool(b(r.X+r.W-42, by, 32, 32), "toggleDone", e.ID, icon, "切换完成状态", false)
	}
}

func sectionName(group *trailSection) string {
	kind := group.kind
	if kind == "pending" {
		return "待确认"
	}
	if kind == "activity" && (group.label == "相关进展" || group.label == "关联") {
		if group.label == "相关进展" {
			return "推进记录"
		}
		return "相关活动"
	}
	noun := names[kind]
	switch group.label {
	case "":
		return noun
	case "关联":
		return "相关" + noun
	case "相关进展":
		return "推进此项的" + noun
	case "依据":
		return "作为依据的" + noun
	case "被依赖":
		return "依赖此项的" + noun
	case "包含":
		return "包含的" + noun
	case "属于":
		return "所属" + noun
	case "灵感来自":
		return "灵感来源 · " + noun
	case "启发了":
		return "启发的" + noun
	case "推进", "支持", "依赖":
		return group.label + "的" + noun
	}
	return group.label + " · " + noun
}
func (g painter) trailHeading(r box, cell *trailCell) {
	sct := cell.section
	x, y := r.X+9, r.Y+7
	icon := kindIcons[sct.kind]
	if icon == "" {
		icon = "circle-dashed"
	}
	color := colors[kindTones[sct.kind]]
	if sct.kind == "pending" {
		color = todayInk
	}
	label := sectionName(sct)
	if cell.lead {
		// A short ruled arrow marks the direction between two pages.
		// Subsequent branches share a path instead of crossing edge lines.
		g.Line(x, y+9, x+24, y+9, 1.2, color)
		g.icon("chevron-right", x+15, y+1, 16, color)
		x += 43
	}
	g.icon(icon, x, y+1, 16, color)
	n := g.txt(label, x+24, y, 13, color, s.Medium, r.W-133, 1)
	if sct.all > 1 {
		g.txt(fmt.Sprint(sct.all), x+33+n, y+1, 12, gray, s.Regular, 42, 1)
	}
	if sct.kind == "activity" && cell.depth == 0 {
		ic := "chevron-up"
		if sct.folded {
			ic = "chevron-down"
		}
		g.tool(b(r.X+r.W-36, r.Y, 32, 31), "fold", "", ic, "展开或收起活动流", false)
	}
}

func (g painter) trailChapter(r box, t tile) {
	cell := t.trail
	a := g.a
	y := r.Y + 17
	g.Line(r.X+8, y, r.X+r.W-9, y, 1, border)
	nodes := cell.path
	to := a.field.entry(nodes[len(nodes)-1])
	if to == nil {
		return
	}
	accent := tone(*to)
	x := r.X + 9
	g.Line(x, y, x+38, y, 1.8, accent)
	y += 22
	end := r.X + r.W - 85
	// Keep the nearest predecessors when the whole trail no longer fits.
	begin := len(nodes) - 1
	budget := end - x
	used := float32(0)
	for i := len(nodes) - 1; i >= 0; i-- {
		e := a.field.entry(nodes[i])
		if e == nil {
			break
		}
		width := min(204, g.shape(e.Title, 12.5, 190, s.Medium, 1).Width+24)
		if i < len(nodes)-1 {
			width += 86
		}
		if used+width > budget && i < len(nodes)-1 {
			break
		}
		used += width
		begin = i
	}
	if begin > 0 && budget > 184 {
		g.tool(b(x-5, y-14, 27, 27), "trailLocate", nodes[0], "ellipsis", "回到起点", false)
		x += 32
	}
	for i := begin; i < len(nodes); i++ {
		e := a.field.entry(nodes[i])
		if e == nil || x >= end-30 {
			break
		}
		if i > begin {
			links := a.work.graph.connections(nodes[i-1], nodes[i])
			if len(links) > 0 {
				verb := links[0].Label
				g.Line(x+1, y, x+12, y, 1, border)
				x += 19
				x += g.txt(verb, x, y-8, 11.5, gray, s.Regular, 64, 1) + 3
				g.icon("chevron-right", x, y-6, 13, gray)
				x += 19
			}
		}
		fg := gray
		if i == len(nodes)-1 {
			fg = ink
		}
		g.icon(entryIcon(*e), x, y-7.5, 15, tone(*e))
		n := g.txt(e.Title, x+21, y-9, 12.5, fg.Mix(deep, g.hoverAmount("trailLocate", e.ID)), s.Medium, min(max(1, end-x-21), 190), 1)
		g.hit(b(x-2, y-15, n+26, 30), "trailLocate", e.ID, "回到「"+e.Title+"」")
		x += n + 30
	}
	g.tool(b(r.X+r.W-38, y-15, 30, 30), "trailNext", to.ID, "chevron-up", "收起「"+to.Title+"」的关联    [", false)
}

func (g painter) trailItem(r box, e *Entry, cell *trailCell, hot float32, selected bool) {
	fg := ink.Mix(deep, hot*.65)
	accent := tone(*e)
	x, y := r.X+9, r.Y+8
	w := r.W - 18
	if cell.count > 1 && cell.index > 0 && e.Kind != "activity" && e.Kind != "idea" {
		g.Line(x, r.Y, x+w, r.Y, 1, edge)
	}
	mixed := cell.section.label == ""
	if mixed {
		g.txt(cell.item.Label, x, y, 12, gray, s.Regular, w-55, 1)
		y += 18
	}
	right := r.X + r.W
	// The pen and preview can both stay visible in spacious layouts.
	controls := float32(30)
	if r.W > 360 {
		controls += 32
	}
	toolsY := y - 4
	if cell.count == 1 {
		toolsY = r.Y + r.H - 34
	}
	if cell.count > 1 {
		w -= controls
		if cell.more > 0 {
			w -= 51
		}
	}
	if cell.count == 1 && cell.lead {
		g.trailLead(r, e, fg)
	} else {
		switch e.Kind {
		case "idea":
			g.bookText("“", b(x-1, y-9, 36, 56), "Georgia", 41, s.Regular, accent, 1, false)
			x += 26
			w -= 26
		case "activity":
			stamp, clock := calendarStamp(e.At)
			when := parseDay(stamp)
			g.Line(x+5, r.Y+2, x+5, r.Y+r.H-1, 1, border)
			g.dot(Pt{x + 5, y + 8}, 12, paper)
			g.dot(Pt{x + 5, y + 8}, 6, accent)
			x += 22
			w -= 22
			if !when.IsZero() {
				date := when.Format("1 月 2 日")
				if clock != "" {
					date += "  " + clock
				}
				g.txt(date, x, y, 12.5, gray, s.Medium, w, 1)
				g.hit(b(x-3, y-5, min(122, w), 26), "trailDate", e.ID, "定位到这天的活动")
				y += 22
			}
		case "todo":
			ic := "square"
			if e.Status == "done" {
				ic = "square-check"
				fg = gray
			}
			g.icon(ic, x, y+4, 16, accent)
			g.hit(b(x-5, y-2, 26, 28), "toggleDone", e.ID, "切换待办状态")
			x += 26
			w -= 26
		case "event":
			date := parseDay(e.At)
			if !date.IsZero() {
				g.bookText(date.Format("02"), b(x, y-3, 39, 27), "Georgia", 22, s.Medium, accent, 1, false)
				g.txt(date.Format("1 月"), x, y+26, 11, gray, s.Regular, 42, 1)
				g.hit(b(x-5, y-5, 45, 49), "trailDate", e.ID, "在日历中查看这项安排")
				g.Line(x+42, y, x+42, y+40, 2, accent)
				x += 54
				w -= 54
			}
		}
		size := float32(16)
		if cell.count == 1 && (e.Kind == "goal" || e.Kind == "track") {
			size = 20
		}
		if cell.count > 1 || e.Kind == "activity" || e.Kind == "todo" {
			size = 14.5
		}
		if e.Status == "done" || e.Status == "paused" {
			fg = gray
		}
		lines := 1
		if cell.count == 1 && estimatedWrap(e.Title, w, size) && r.Y+r.H-y >= size*2.8+28 {
			lines = 2
		}
		if e.Kind == "goal" || e.Kind == "idea" {
			g.bookText(e.Title, b(x, y, w, 2.7*size), "Songti SC", size, s.Semibold, fg, lines, false)
		} else {
			g.txt(e.Title, x, y, size, fg, s.Medium, w, lines)
		}
		y += float32(lines)*size*1.48 + 5
		limit := r.Y + r.H - 5
		if cell.count == 1 {
			limit -= 29
		}
		if e.Kind == "track" && limit-y > 19 && w > 94 {
			g.trailRhythm(b(x, y, w, 26), e, false)
		} else if limit-y >= 18 {
			detail := trailAbstract(e)
			if e.Due != "" && e.Kind == "todo" {
				detail = e.Due + "  截止"
			} else if e.Kind == "event" {
				_, clock := calendarStamp(e.At)
				detail = cmp.Or(clock, detail, "全天")
			}
			g.txt(detail, x, y, 13, gray, s.Regular, w, min(2, max(1, int((limit-y)/20))))
		}
	}

	if r.W > 360 {
		g.tool(b(right-69, toolsY, 30, 30), "writePage", e.ID, "pen", "打开书写页    ⇧ E", false)
	}
	g.tool(b(right-36, toolsY, 30, 30), "peek", e.ID, "panel-right", "在侧栏预览    ⇧ Enter", selected)
	if cell.more > 0 {
		tx := right - controls - 56
		if cell.count == 1 {
			tx = r.X + 5
		}
		g.trailExpand(b(tx, toolsY, 48, 30), e, cell)
	}
}

func (g painter) trailLead(r box, e *Entry, fg col) {
	x, y, w := r.X+9, r.Y+3, r.W-18
	size := float32(22)
	if w < 320 {
		size = 19
	}
	g.bookText(e.Title, b(x, y, w, 64), "Songti SC", size, s.Semibold, fg, 2, false)
	y += size*1.36 + 11
	if estimatedWrap(e.Title, w, size) {
		y += size * 1.36
	}
	desc := trailAbstract(e)
	if e.Kind == "track" {
		g.trailRhythm(b(x, y, w, 27), e, true)
		return
	}
	if e.Kind == "event" || e.Kind == "activity" {
		desc = trailDate(e) + "   " + desc
	}
	if e.Kind == "todo" && e.Due != "" {
		desc = e.Due + "  截止   " + desc
	}
	if r.Y+r.H-36-y >= 20 {
		g.txt(desc, x, y, 14, body, s.Regular, w, max(1, min(2, int((r.Y+r.H-36-y)/22))))
	}
}
func (g painter) trailExpand(r box, e *Entry, c *trailCell) {
	wide := c.count == 1
	if wide {
		r.W = 106
	}
	label := fmt.Sprintf("%d", c.more)
	icon, tip := "chevron-down", "就地展开关联    ]"
	accent := tone(*e)
	if c.expanded {
		icon, tip = "chevron-up", "收起这一层    ["
	}
	if wide {
		label = fmt.Sprintf("%d 条关联", c.more)
	}
	alpha := g.hoverAmount("trailNext", e.ID)
	if alpha > 0 {
		g.Fill(r, paper.Mix(accent, .12*alpha), 7)
	}
	color := gray.Mix(accent, alpha)
	if c.expanded {
		color = accent
	}
	n := g.txt(label, r.X+6, r.Y+6, 12.5, color, s.Medium, r.W-22, 1)
	g.icon(icon, r.X+10+n, r.Y+8, 14, color)
	g.hit(r, "trailNext", e.ID, tip)
}

func (g painter) trailRhythm(r box, e *Entry, large bool) {
	a := g.a
	first := monday(a.v.Week)
	var days [7]int
	total := 0
	if node := a.work.graph.nodes[e.ID]; node != nil {
		for _, item := range node.children {
			if item.Proposed {
				continue
			}
			other := a.field.entry(item.ID)
			if other == nil || other.Kind != "activity" {
				continue
			}
			i := daysBetween(first, parseDay(other.At))
			if i >= 0 && i < 7 {
				days[i]++
				total++
			}
		}
	}
	accent := tone(*e)
	step := min(float32(17), (r.W-12)/7)
	for i, n := range days {
		h := min(18, float32(4+n*5))
		x := r.X + float32(i)*step
		color := border
		if n > 0 {
			color = accent
		}
		d := first.AddDate(0, 0, i)
		if day(a.today) == day(d) && n == 0 {
			color = gray
		}
		g.Fill(b(x, r.Y+18-h, step*.61, h), color, 2)
		if n > 0 || day(d) <= day(a.today) {
			g.hit(b(x-2, r.Y-3, step, 26), "day", day(d)+"/"+e.ID, fmt.Sprintf("%s · %d 条活动", d.Format("1 月 2 日"), n))
		}
	}
	if r.W > 183 {
		label := cmp.Or(e.Progress, fmt.Sprintf("本周 %d 次活动", total))
		if total == 0 && e.Progress == "" {
			label = "本周暂无活动"
		}
		if e.Status == "paused" {
			label = "已暂停"
		}
		if large && total == 0 && e.Progress == "" && e.Status == "" {
			label = cmp.Or(strings.TrimSpace(e.Next), label)
		}
		g.txt(label, r.X+7*step+4, r.Y+2, 12.5, gray, s.Regular, r.W-7*step-8, 1)
	}
}

// Hidden cross-links remain inspectable without a permanent mesh of lines.
// Only relationships between other visible entries need a second cue: the
// route and section titles already name the main parent of each entry.
func (t *trailSpread) crossLabel(from, to string) string {
	if from == to || from == t.root || to == t.root {
		return ""
	}
	n, ok := t.locations[from]
	m, ok2 := t.locations[to]
	if !ok || !ok2 || n.proposed || m.proposed || t.levels[n.depth].parent == to || t.levels[m.depth].parent == from {
		return ""
	}
	if pair := t.graph.nodes[from].pairs[to]; pair.facts != 0 {
		return pair.facts.label()
	}
	return ""
}
func (g painter) trailCrossHover(id string) float32 {
	t := g.a.work.layout.trail
	var lit float32
	for _, h := range []hit{g.a.work.motion.hover, g.a.work.motion.prior} {
		if (h.cmd == "row" || h.cmd == "trailNext" || h.cmd == "peek") && t.crossLabel(h.id, id) != "" {
			lit = max(lit, g.hoverAmount(h.cmd, h.id))
		}
	}
	return lit
}
func (g painter) trailAlsoLinked(e *Entry) string {
	t := g.a.work.layout.trail
	if t.root == e.ID {
		return ""
	}
	var list []string
	for _, target := range t.graph.nodes[e.ID].children {
		if label := t.crossLabel(e.ID, target.ID); label != "" {
			list = append(list, label+"「"+g.a.field.entry(target.ID).Title+"」")
			if len(list) == 2 {
				break
			}
		}
	}
	return strings.Join(list, " · ")
}
