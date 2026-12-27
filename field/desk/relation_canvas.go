package main

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
)

// The source occupies the same left lane as a regular entity branch. Candidate
// rows are virtual: drawing and hit testing depend only on the visible range.
type relationLayout struct {
	narrow, short                                        bool
	root, verbs, flip, tabs, search, rows, foot, preview box
	step                                                 float32
}

func measureRelation(w, h float32, compact bool) relationLayout {
	l := relationLayout{narrow: w < 713, short: h < 580}
	width := min(w-54, 894)
	height := min(612, h-204)
	if l.short {
		height = h - 132
	}
	top := roundPoint(max(65, (h-height-92)*.5))
	if l.short {
		top = 45
	}
	left := roundPoint((w - width) * .5)
	rootW := min(310, roundPoint(width*.36))
	gap := roundPoint(width * .147)
	right := left + rootW + gap
	column := width - rootW - gap
	bottom := top + height
	l.step = 74
	if compact || h < 740 {
		l.step = 62
	}
	if l.short {
		l.step = 50
	}
	if l.narrow {
		width = min(510, w-28)
		left = roundPoint((w - width) * .5)
		right = left
		column = width
		rootH, verbsH := float32(74), float32(70)
		top = 53
		bottom = h - 117
		if h < 700 {
			rootH = 56
			verbsH = 60
			l.step = 55
			top = 48
		}
		if l.short {
			rootH = 44
			top = 42
			bottom = h - 86
			verbsH = 54
			l.step = 44
		}
		l.root = b(left, top, width, rootH)
		l.flip = b(left+width-42, top+rootH*.5-17, 34, 34)
		l.verbs = b(left, top+rootH+7, width, verbsH)
		if h < 400 {
			l.root = b(left+69, 5, width-111, 34)
			l.flip = b(l.root.X+l.root.W-35, 5, 32, 32)
			l.verbs.Y = 43
		}
		top = l.verbs.Y + verbsH + 8
		l.preview = b(left, bottom+10, width, h-bottom-20)
	} else {
		rootH := min(188, max(94, height*.32))
		rootY := roundPoint(top + (height-rootH)*.5 - 21)
		l.root = b(left, rootY, rootW, rootH)
		l.flip = b(left+rootW-48, rootY+10, 36, 34)
		l.verbs = b(left, rootY+rootH+16, rootW, 78)
		if l.short {
			l.verbs.Y -= 8
			l.verbs.H = 65
		}
		l.preview = b(left, bottom+29, width, 66)
		if l.short {
			l.preview.Y = bottom + 10
		}
	}
	tabH, barH, baseH := float32(34), float32(43), float32(44)
	if l.short {
		tabH = 28
		barH = 35
		baseH = 34
	}
	if h < 400 && l.narrow {
		tabH, barH, baseH = 25, 31, 30
	}
	l.tabs = b(right, top, column, tabH)
	l.search = b(right, top+tabH+8, column, barH)
	first := l.search.Y + barH + 10
	l.foot = b(right, bottom-baseH, column, baseH)
	l.rows = b(right, first, column, max(0, l.foot.Y-first))
	if l.short && l.narrow && l.rows.H >= 78 && l.rows.H < 88 {
		l.step = l.rows.H * .5
	}
	if l.rows.H < l.step {
		l.step = max(27, l.rows.H)
	}
	return l
}

func (g painter) relationCanvas(p *relationPicker, r box) {
	if r.W < 260 || r.H < 329 {
		g.wordAction(b(12, 6, 74, 36), "relation.back", "", "arrow-left", "返回", "返回原处", false)
		g.center("请扩大窗口后继续", b(0, r.H*.5-16, r.W, 32), 14, body, s.Medium)
		p.placeInput(box{}, 0)
		return
	}
	l := measureRelation(r.W, r.H, g.a.field.Settings.Compact)
	p.visible = max(1, int(l.rows.H/l.step))
	p.keepVisible()
	mv := &g.a.work.motion
	progress := p.motion.reveal
	chrome := smooth((progress - .27) / .62)
	source := p.sourceAt(l.root)
	// Coming from the inspector, the subject first crosses the candidate
	// lane. Don't ask the writing on two different cards to share its pixels.
	clearance := smooth((l.rows.X - source.X - source.W - 12) / 70)
	if l.narrow {
		clearance = smooth((l.tabs.Y - source.Y - source.H - 4) / 56)
	}
	lane := chrome * clearance
	l.search.Y -= roundPoint(12 * (1 - chrome))
	l.tabs.Y -= roundPoint(12 * (1 - chrome))
	l.preview.Y += roundPoint(21 * (1 - chrome))
	// The controls stay physically attached to the card, including during
	// a return to the inspector on the opposite side of the screen.
	l.verbs.X += source.X - l.root.X
	l.verbs.Y += source.Y + source.H - l.root.Y - l.root.H
	p.placeInput(b(l.search.X+39, l.search.Y+4, l.search.W-82, l.search.H-8), lane)
	g.relationLayer(p, chrome, func(pg painter) { pg.relationHeader(p, l) })
	g.relationLayer(p, lane, func(pg painter) {
		pg.relationFoot(p, l)
		pg.relationPreview(p, l)
		pg.relationTabs(p, l.tabs)
		pg.relationSearch(p, l.search)
	})
	if len(p.rows) == 0 {
		g.relationLayer(p, lane, func(pg painter) { pg.noRelationMatches(p, l) })
	} else {
		y, step := l.rows.Y, l.step
		if !l.short && len(p.rows) <= 2 && l.rows.H > 185 {
			step = min(160, roundPoint(l.rows.H/float32(len(p.rows))))
			if !l.narrow {
				y = max(y, mid(l.root).Y-step*float32(len(p.rows))*.5)
			}
		}
		for i := p.first; i < min(p.first+p.visible, len(p.rows)); i++ {
			row := b(l.rows.X, y+float32(i-p.first)*step, l.rows.W, step-7)
			if l.narrow {
				row.X += 14
				row.W -= 14
			}
			row, alpha, focus := p.candidateAt(mv, i, row, l.narrow)
			alpha *= clearance
			if l.narrow || source.X+source.W < row.X-10 {
				g.relationCurve(p, l, source, row, alpha, focus)
			}
			g.relationLayer(p, alpha, func(pg painter) { pg.relationRow(p, i, row, focus) })
		}
	}
	for key, node := range p.motion.candidates {
		if node.frame != mv.frame {
			delete(p.motion.candidates, key)
		}
	}
	controlAlpha := chrome
	if l.narrow {
		controlAlpha *= smooth(1 - (l.verbs.Y+l.verbs.H-l.tabs.Y+8)/16)
	}
	g.relationLayer(p, controlAlpha, func(pg painter) { pg.relationPalette(p, l.verbs) })
	opacity := smooth((progress - .07) / .34)
	if opacity > 0 {
		g.clipping(source, 12, func() {
			g.relationLayer(p, opacity, func(pg painter) { pg.relationRoot(p, l, source) })
		})
	}
}
func (g painter) relationHeader(p *relationPicker, l relationLayout) {
	h, pad := float32(34), float32(20)
	if l.narrow || l.short {
		h = 23
		pad = 9
	}
	g.wordAction(b(pad, h-17, 74, 34), "relation.back", "", "arrow-left", "返回", "取消并返回  Esc", false)
	g.Line(pad+86, h-8, pad+86, h+8, 1, border)
	label := "建立关联"
	if p.mode == relationLinked {
		label = "管理关联"
	} else if p.mode == relationSuggestions {
		label = "审核建议"
	}
	if !l.narrow || l.root.H > 36 {
		g.txt(label, pad+103, h-10, 14, ink, s.Medium, 85, 1)
	}
	w := g.a.size.X
	if w > 778 {
		g.right("↑ ↓  选择       Tab  关系       ⇧ ↵  反向       Esc  返回", b(w-466, h-15, 435, 30), 12, gray, s.Regular)
		if w > 1050 {
			g.txt(g.a.currentName(), pad+186, h-9, 13, gray, s.Regular, w-700, 1)
		}
	} else {
		g.tool(b(w-pad-34, h-17, 34, 34), "relation.back", "", "close", "取消  Esc", false)
	}
}
func (g painter) relationTabs(p *relationPicker, r box) {
	labels := []struct {
		mode, text string
		count      int
	}{
		{relationAdd, "查找", -1}, {relationLinked, "已关联", p.linked}, {relationSuggestions, "待确认", p.suggestions},
	}
	width := min(float32(104), (r.W-8)/3)
	for i, tab := range labels {
		if tab.mode == p.mode {
			g.a.work.motion.move(&p.motion.tab, b(float32(i)*(width+4), 0, width, r.H), controlMotion)
			slot := p.motion.tab.rect
			slot.X += r.X
			slot.Y += r.Y
			g.Fill(slot, white, 9)
		}
	}
	for i, tab := range labels {
		area := b(r.X+float32(i)*(width+4), r.Y, width, r.H)
		active := p.mode == tab.mode
		fg := gray
		if active {
			fg = ink

		} else if g.over("relation.mode", tab.mode) {
			fg = body
			g.Fill(area, page, 9)
		}
		name := tab.text
		if tab.count >= 0 {
			name += fmt.Sprintf("  %d", tab.count)
		}
		g.center(name, area, 13, fg, s.Medium)
		g.hit(area, "relation.mode", tab.mode, "切换分组  ⌥ ← / →")
	}
}
func (g painter) relationSearch(p *relationPicker, r box) {
	g.Fill(r, page, 10)
	g.Border(r, border.Mix(violet, .45), 1, 10)
	g.hit(r, "relation.focus", "", "")
	g.icon("search", r.X+14, mid(r).Y-8, 16, gray)
	if p != g.a.relation {
		text, color := p.text.Peek(), ink
		if text == "" {
			text = "搜索条目，或输入 $ 筛选"
			color = gray
		}
		g.txt(text, r.X+39, mid(r).Y-9, 14, color, s.Regular, r.W-82, 1)
	}
	if p.text.Peek() != "" {
		g.tool(b(r.X+r.W-35, mid(r).Y-15, 30, 30), "relation.clear", "", "close", "清除检索", false)
	}
}

func (g painter) relationRoot(p *relationPicker, l relationLayout, r box) {
	e := relationEntry(&g.a.field, p.source)
	if e == nil {
		return
	}
	if r.H > 36 {
		g.Fill(r, insetColor, 12)
		g.Border(r, border, 1, 12)
	}
	x, y := r.X+18, r.Y+17
	if l.narrow {
		if r.H > 36 {
			g.icon(entryIcon(*e), x-4, mid(r).Y-9, 18, tone(*e))
		}
		if r.H <= 36 {
			g.txt(e.Title, r.X+12, mid(r).Y-9, 13.5, ink, s.Semibold, r.W-55, 1)
		} else if r.H >= 66 {
			g.txt(names[e.Kind], x+23, y-4, 12, gray, s.Medium, r.W-96, 1)
			g.txt(e.Title, x+23, y+17, 17, ink, s.Semibold, r.W-96, 1)
		} else {
			g.txt(e.Title, x+23, mid(r).Y-11, 16, ink, s.Semibold, r.W-96, 1)
		}
	} else {
		g.icon(entryIcon(*e), x, y, 17, tone(*e))
		g.txt(names[e.Kind], x+25, y, 13, gray, s.Medium, r.W-95, 1)
		g.txt(e.Title, x, y+32, 20, ink, s.Semibold, r.W-36, 1)
		if r.H >= 136 {
			note := strings.Join(strings.Fields(cmp.Or(e.Note, e.Next, e.Progress)), " ")
			if note != "" {
				g.txt(note, x, y+67, 13.5, body, s.Regular, r.W-36, 1+int((r.H-136)/31))
			}
		}
		if r.H >= 158 {
			g.txt(parseDay(e.At).Format("2006 年 1 月 2 日"), x, r.Y+r.H-32, 12, gray, s.Regular, r.W-36, 1)
		}
	}
	if p.verb != "related" {
		flip := l.flip
		flip.X += r.X + r.W - l.root.X - l.root.W
		flip.Y += r.Y - l.root.Y
		g.tool(flip, "relation.flip", "", "arrow-right-left", "反转关系方向  ⇧ ↵", p.reverse)
	}
}
func (g painter) relationPalette(p *relationPicker, r box) {
	cw, ch := (r.W-12)/3, (r.H-4)/2
	for i, verb := range relationVerbs {
		if p.verb == verb {
			g.a.work.motion.move(&p.motion.verb, b(float32(i%3)*(cw+6), float32(i/3)*(ch+4), cw, ch), controlMotion)
			slot := p.motion.verb.rect
			slot.X += r.X
			slot.Y += r.Y
			g.Fill(slot, whiteTint(violet, .15), 8)
		}
	}
	for i, verb := range relationVerbs {
		area := b(r.X+float32(i%3)*(cw+6), r.Y+float32(i/3)*(ch+4), cw, ch)
		label := verbs[verb][0]
		fg := body
		switch {
		case p.verb == verb:
			fg = deep
			if p.reverse {
				label = verbs[verb][1]
			}
		case g.over("relation.verb", verb):
			g.Fill(area, white, 8)
		}
		g.center(label, area, 13, fg, s.Medium)
		g.hit(area, "relation.verb", verb, verbs[verb][0]+" / "+verbs[verb][1]+"  ·  Tab 切换")
	}
}
func (g painter) relationCurve(p *relationPicker, l relationLayout, source, row box, alpha, focus float32) {
	if alpha <= .01 {
		return
	}
	color := paper.Mix(border.Mix(violet, focus), alpha)
	width := 1 + .45*focus
	x, y := source.X+source.W, mid(source).Y
	endX, endY := row.X, mid(row).Y
	if l.narrow {
		x, y = l.rows.X+2, l.rows.Y
		g.StrokePolyline([][2]float32{{x, y}, {x, endY - 6}, {x + 1, endY - 3}, {x + 3, endY - 1}, {x + 6, endY}, {endX, endY}}, width, color)
	} else {
		var path [28][2]float32
		for i := range path {
			t := float32(i) * glide(alpha) / float32(len(path)-1)
			path[i] = [2]float32{x + (endX-x)*(t+.5*t*(1-t)*(1-2*t)), y + (endY-y)*smooth(t)}
		}
		g.StrokePolyline(path[:], width, color)
	}
	if f := alpha * focus; f > .02 {
		g.dot(Pt{x, y}, 6, violet.Alpha(f))
		g.dot(Pt{endX, endY}, 6, violet.Alpha(f))
		if !l.narrow && p.verb != "related" && alpha > .55 {
			g.relationArrow(Pt{x, y}, Pt{endX, endY}, p.motion.flip, f)
		}
	}
}

func (g painter) relationRow(p *relationPicker, i int, r box, focus float32) {
	c := p.rows[i]
	e := relationEntry(&g.a.field, c.id)
	if e == nil {
		return
	}
	id := strconv.Itoa(i)
	bg, stroke, fg := page, edge, body
	if focus > .01 {
		bg = page.Mix(whiteTint(violet, .085), focus)
		stroke = edge.Mix(violet, .7*focus)
		fg = body.Mix(ink, focus)
	} else if g.over("relation.pick", id) {
		bg = insetColor
		stroke = border
		fg = ink
	}
	g.Fill(r, bg, 10)
	g.Border(r, stroke, 1, 10)
	g.hit(r, "relation.pick", id, "")
	if r.H >= 100 {
		x, y, w := r.X+18, r.Y+16, r.W-36
		g.icon(entryIcon(*e), x, y+1, 16, tone(*e))
		g.txt(names[e.Kind], x+24, y, 13, gray, s.Medium, 60, 1)
		meta := cmp.Or(c.context, parseDay(e.At).Format("2006 年 1 月 2 日"))
		g.right(meta, b(x+70, y-2, w-70, 22), 12.5, gray, s.Regular)
		g.txt(e.Title, x, y+30, 18, ink, s.Semibold, w, 1)
		info := strings.Join(strings.Fields(cmp.Or(e.Note, e.Next, e.Progress, e.Source)), " ")
		g.txt(info, x, y+61, 13, body, s.Regular, w, max(1, int((r.H-86)/21)))
		return
	}
	x := r.X + 15
	y := mid(r).Y - 9.5
	if r.H >= 48 {
		y = r.Y + (r.H-39)/2
	}
	g.icon(entryIcon(*e), x, y+2, 15, tone(*e))
	w := r.W - 55
	annotation := cmp.Or(c.context, names[e.Kind])
	if r.H < 48 && c.slot >= 0 {
		annotation = verbs[c.original.Rel][0]
	}
	labelW := min(w*.4, g.shape(annotation, 12, w, s.Medium, 1).Width+5)
	g.txt(e.Title, x+24, y, 14.5, fg, s.Medium, w-labelW-10, 1)
	g.right(annotation, b(r.X+r.W-labelW-13, y-1, labelW, 21), 12, gray, s.Regular)
	if r.H >= 48 {
		info := strings.Join(strings.Fields(cmp.Or(e.Next, e.Note, e.Progress, e.Source, parseDay(e.At).Format("2006 年 1 月 2 日"))), " ")
		if e.Status == "paused" {
			info = "暂停 · " + info
		} else if e.Status == "done" {
			info = "已完成 · " + info
		}
		g.txt(info, x+24, y+23, 12.5, gray, s.Regular, w, 1)
	}
}
func (g painter) noRelationMatches(p *relationPicker, l relationLayout) {
	text := p.syntax
	if text == "" {
		if p.mode == relationAdd {
			kind, title := p.starter()
			row := b(l.rows.X, l.rows.Y, l.rows.W, min(106, l.rows.H-4))
			if l.narrow {
				row.X += 14
				row.W -= 14
			} else {
				row.Y = max(row.Y, mid(l.root).Y-row.H*.5)
			}
			if l.narrow || l.root.X+l.root.W < row.X-10 {
				g.relationCurve(p, l, p.motion.shell, row, p.motion.reveal, 1)
			}
			if g.over("relation.create", "") {
				g.Fill(row, page, 11)
			}
			g.StrokeDashed(row, border, 11, 1)
			y := mid(row).Y - 9
			if row.H >= 62 {
				y -= 11
			}
			g.icon("plus", row.X+16, y+1, 16, violet)
			g.txt("新建"+names[kind]+"并关联", row.X+42, y, 14, ink, s.Medium, row.W-56, 1)
			if row.H >= 62 {
				g.txt(cmp.Or(title, "打开书写页"), row.X+42, y+24, 13, gray, s.Regular, row.W-60, 1)
			}
			g.hit(row, "relation.create", "", "在书写页新建，保存时一起关联")
			return
		}
		switch {
		case strings.TrimSpace(p.text.Peek()) != "":
			text = "没有找到相符的条目"
		case p.mode == relationLinked:
			text = "这条记录还没有关联"
		case p.mode == relationSuggestions:
			text = "暂时没有待确认的建议"
		default:
			text = "还没有其他条目"
		}
	}
	g.center(text, l.rows, 13.5, gray, s.Regular)
}
func (g painter) relationFoot(p *relationPicker, l relationLayout) {
	r := l.foot
	if p.mode == relationAdd && len(p.rows) > 0 {
		g.wordAction(b(r.X, mid(r).Y-16, min(144, r.W-118), 32), "relation.create", "", "plus", "新建并关联", "在书写页新建，保存时一起关联  ⌘ ↵", false)
	} else if c, ok := p.current(); ok && c.original.By != "" {
		w := r.W - 156
		if len(p.rows) == 1 {
			w = r.W - 8
		}
		g.txt("来自 "+c.original.By, r.X+4, mid(r).Y-9, 12.5, gray, s.Regular, w, 1)
	}
	if len(p.rows) <= 1 {
		return
	}
	g.right(fmt.Sprintf("%d / %d", p.index+1, len(p.rows)), b(r.X+r.W-147, mid(r).Y-13, 73, 26), 12, gray, s.Regular)
	if p.index > 0 {
		g.tool(b(r.X+r.W-65, mid(r).Y-15, 30, 30), "relation.scroll", "prev", "arrow-up", "上一页", false)
	}
	if p.index+1 < len(p.rows) {
		g.tool(b(r.X+r.W-32, mid(r).Y-15, 30, 30), "relation.scroll", "next", "arrow-down", "下一页", false)
	}
}
func (g painter) relationPreview(p *relationPicker, l relationLayout) {
	r := l.preview
	g.Line(r.X, r.Y, r.X+r.W, r.Y, 1, edge)
	c, ok := p.current()
	var src, dst *Entry
	if ok {
		edge := p.edge(c)
		src, dst = relationEntry(&g.a.field, edge.From), relationEntry(&g.a.field, edge.To)
	} else if p.mode == relationAdd && p.syntax == "" {
		kind, title := p.starter()
		src = relationEntry(&g.a.field, p.source)
		dst = &Entry{Title: cmp.Or(title, "新"+names[kind])}
		if p.reverse {
			src, dst = dst, src
		}
	}
	if src == nil || dst == nil {
		return
	}
	y := mid(r).Y
	width := r.W - 226
	btnY := y - 18
	if l.narrow {
		width = r.W
		btnY = r.Y + r.H - 35
		y = r.Y + min(22, (r.H-35)*.5)
	}
	issue := cmp.Or(p.saveError, p.problem)
	if issue == "关系未改变" {
		issue = ""
	}
	if p.armed {
		issue = "确认解除这条关联？"
	}
	if issue != "" {
		g.txt(issue, r.X+2, y-9, 13, colors["orange"], s.Medium, width-4, 1)
	} else {
		text := verbs[p.verb][0]
		label := g.shape(text, 14, 95, s.Medium, 1).Width + 20
		colW := max(12, (width-label)*.5)
		x := r.X
		a := min(g.shape(src.Title, 14.5, colW, s.Medium, 1).Width, colW)
		bW := min(g.shape(dst.Title, 14.5, colW, s.Medium, 1).Width, colW)
		if l.narrow {
			x += max(0, (width-a-bW-label)*.5)
		}
		g.txt(src.Title, x, y-10, 14.5, ink, s.Medium, colW, 1)
		g.center(text, b(x+a, y-12, label, 24), 14, deep, s.Medium)
		g.txt(dst.Title, x+a+label, y-10, 14.5, ink, s.Medium, colW, 1)
	}
	right := r.X + r.W
	if !ok {
		g.wordAction(b(right-105, btnY, 105, 35), "relation.create", "", "", "开始写作", "在书写页保存后，关联才会生效", true)
		return
	}
	action := "建立关联"
	if p.mode != relationAdd {
		action = "更新关联"
		secondary := "解除关联"
		if p.mode == relationSuggestions {
			action = "确认关联"
			secondary = "忽略"
		}
		if p.armed {
			g.wordAction(b(right-205, btnY, 91, 35), "relation.cancel", "", "", "取消", "保留关联  Esc", false)
			g.wordAction(b(right-105, btnY, 105, 35), "relation.remove", "", "", "确认解除", "解除这条关联  ↵", true)
			return
		}
		g.wordAction(b(right-205, btnY, 91, 35), "relation.remove", "", "", secondary, secondary+"  ⇧ ⌘ ⌫", false)
	}
	if p.problem == "" {
		g.wordAction(b(right-105, btnY, 105, 35), "relation.confirm", "", "", action, action+"  ↵", true)
	} else if p.mode == relationAdd {
		mode, label := relationLinked, "查看关联"
		if strings.Contains(p.problem, "建议") {
			mode, label = relationSuggestions, "查看建议"
		}
		if strings.Contains(p.problem, "已建立") || mode == relationSuggestions {
			g.wordAction(b(right-105, btnY, 105, 35), "relation.mode", mode, "", label, label, false)
		}
	} else {
		g.center(action, b(right-105, btnY, 105, 35), 13, dim, s.Medium)
	}
}
