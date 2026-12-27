package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
)

// A collection has a front page and a reading order. It keeps the same
// identities as the shared directory and the list, but does not imply graph
// relationships between co-members.
func (a *state) collectionSpread() bool { return a.v.Page == "collection" && !a.listed() }

func (a *state) collectionCaption(c *Collection) string {
	q := c.Query
	if q.Kind == "manual" {
		return "手动收录"
	}
	var parts []string
	if q.Group != "" {
		parts = append(parts, cmp.Or(groupNames[q.Group], q.Group))
	}
	if q.Scope == "weekly" {
		parts = append(parts, weekRange(a.v.Week))
	} else if q.Scope == "" && q.Kind == "todo" {
		parts = append(parts, "尚未完成")
	} else if q.Scope != "" || q.Kind != "activity" && q.Kind != "event" {
		parts = append(parts, cmp.Or(scopeNames[q.Scope], q.Scope))
	}
	if q.Match != "" {
		parts = append(parts, "含「"+q.Match+"」")
	}
	if q.Expression != "" {
		rules, words := querySeparate(q.Expression)
		for _, rule := range rules {
			text := a.field.queryValueLabel(rule.key, rule.value)
			if rule.key != "type" && rule.key != "status" && rule.key != "group" {
				text = querySpecByAlias[rule.key].label + " " + text
			}
			if rule.negative {
				text = "排除 " + text
			}
			parts = append(parts, text)
		}
		if words != "" {
			parts = append(parts, words)
		}
	}
	if len(q.Include)+len(q.Exclude) > 0 {
		parts = append(parts, "手动调整")
	}
	order := c.Sort
	if placed := a.field.card(a.v.FromView, c.ID); placed != nil {
		order = cmp.Or(placed.Sort, order)
	}
	if order != "" && order != "默认顺序" {
		parts = append(parts, order)
	} else if len(q.Order) != 0 {
		parts = append(parts, "手动排序")
	}
	if len(parts) == 0 {
		return cmp.Or(names[q.Kind], "全部条目")
	}
	return strings.Join(parts, "  ·  ")
}

// Measure once per layout, not every hover. Use only the displayed members
// and their confirmed connections. In particular a shared activity can
// advance several visible goals but still only happened once.
func (a *state) collectionRhythm(t tile) string {
	f := &a.field
	c := f.collection(t.ID)
	if c == nil || len(t.IDs) == 0 {
		return ""
	}
	switch c.Query.Kind {
	case "track":
		if t.Projection != "简洁" && c.Query.Scope != "weekly" && !f.Settings.HideDate {
			_, n := a.v.Week.ISOWeek()
			return fmt.Sprintf("第 %d 周    %s", n, weekRange(a.v.Week))
		}
	case "activity", "event":
		if c.Query.Scope == "weekly" || f.Settings.HideDate {
			return ""
		}
		first, last := "", ""
		for _, id := range t.IDs {
			e := f.entry(id)
			if e == nil || e.Kind != c.Query.Kind {
				continue
			}
			date, _ := calendarStamp(e.At)
			if date == "" {
				continue
			}
			if first == "" || first > date {
				first = date
			}
			last = max(last, date)
		}
		if first == "" {
			return ""
		}
		if first == last {
			return parseDay(first).Format("2006 年 1 月 2 日")
		}
		return parseDay(first).Format("2006.01.02") + " – " + parseDay(last).Format("2006.01.02")
	case "goal":
		if f.Settings.HideCounts {
			return ""
		}
		goals, tracks, events := map[string]bool{}, map[string]bool{}, map[string]bool{}
		for _, id := range t.IDs {
			if e := f.entry(id); e != nil && e.Kind == "goal" {
				goals[id] = true
			}
		}
		for _, l := range f.Board.Links {
			if !goals[l.To] || l.Proposed || f.Bin[l.From] != "" {
				continue
			}
			e := f.entry(l.From)
			if e == nil {
				continue
			}
			if e.Kind == "track" && (l.Rel == "progress" || l.Rel == "supports") {
				tracks[e.ID] = true
			}
			if e.Kind == "activity" && e.Status != "paused" && l.Rel == "progress" && within(e.At, a.v.Week) {
				events[e.ID] = true
			}
		}
		var out []string
		if len(tracks) > 0 {
			out = append(out, fmt.Sprintf("%d 条主线支持", len(tracks)))
		}
		if len(events) > 0 {
			week := "本周"
			if !monday(a.today).Equal(monday(a.v.Week)) {
				week = "该周"
			}
			out = append(out, fmt.Sprintf("%s %d 条直接进展", week, len(events)))
		}
		return strings.Join(out, "  ·  ")
	}
	return ""
}

func (g painter) collectionCover(t tile, r box, c *Collection) {
	a := g.a
	// The two paper operations provide the shared surface for the directory's
	// animated hand-off. There is no surrounding box in the resting state.
	g.Fill(r, paper, 0)
	g.Border(r, paper, 1, 0)
	g.hit(r, "block", "", "")
	x, w := r.X+10, r.W-20
	top := r.Y + 10
	g.icon(cmp.Or(c.Icon, "folder"), x, top+8, 16, gray)
	category := "集合"
	if c.Query.Kind == "manual" {
		category = "手选集合"
	}
	g.txt(category, x+24, top+7, 13, gray, s.Medium, w-99, 1)
	g.tool(b(r.X+r.W-80, top, 32, 32), "star", c.ID, "star", "收藏集合", c.Star)
	g.tool(b(r.X+r.W-42, top, 32, 32), "menu", c.ID, "more", "集合设置", false)
	size := min(float32(34), max(26, w/7))
	titleY := top + 42
	lines := 1
	title := c.Title
	if (c.ID == "weeklog" || c.ID == "events") && !monday(a.v.Week).Equal(monday(a.today)) {
		title = strings.Replace(title, "本周", "该周", 1)
	}
	if r.H < 190 {
		size = min(size, 27)
		titleY = top + 34
	}
	if g.shape(title, size, 2048, s.Semibold, 1).Width > w-10 {
		if r.H >= 208 {
			lines = 2
			size = min(size, 28)
		} else {
			size = min(size, 23)
		}
	}
	g.bookText(title, b(x, titleY, w, 80), "Songti SC", size, s.Semibold, pageInk, lines, false)
	y := titleY + size*1.32*float32(lines) + 9
	footer := r.Y + r.H - 40
	desc, rhythm := a.collectionCaption(c), t.relation
	if rhythm != "" && strings.Contains(title, desc) {
		desc, rhythm = rhythm, ""
	}
	available := footer - y - 10
	rowCount := max(1, min(2, int(available/20)))
	g.txt(desc, x, y, 13, body, s.Regular, w, rowCount)
	if g.shape(desc, 13, 2048, s.Regular, 1).Width > w {
		g.hit(b(x, y, w, min(available, 40)), "block", "", desc)
	}
	if rhythm != "" && available >= 55 && rowCount > 1 && g.shape(desc, 13, 2048, s.Regular, 1).Width < w {
		g.txt(rhythm, x, y+27, 12.5, gray, s.Regular, w, 1)
	}
	g.Line(x, footer-9, x+w, footer-9, 1, border)
	kind := cmp.Or(names[c.Query.Kind], "条目")
	if !a.field.Settings.HideCounts {
		label := fmt.Sprintf("%d 个条目", len(t.IDs))
		if kind != "条目" && len(c.Query.Include) == 0 {
			quantifier := map[string]string{"track": "条", "todo": "项", "event": "项", "activity": "条", "goal": "个", "idea": "个"}[c.Query.Kind]
			label = fmt.Sprintf("%d %s%s", len(t.IDs), quantifier, kind)
		}
		g.txt(label, x, footer+7, 13, gray, s.Medium, w-110, 1)
	}
	g.wordAction(b(x+w-102, footer, 102, 32), "addIn", c.ID, "plus", "新建"+kind, "在集合内新建", false)
}

func (g painter) collectionEmpty(r box) {
	g.hit(r, "addIn", g.a.v.ID, "在集合内新建")
	g.icon("plus", r.X+10, mid(r).Y-9, 18, violet)
	g.txt("在集合内新建", r.X+43, mid(r).Y-22, 16, ink.Mix(deep, g.hoverAmount("addIn", g.a.v.ID)), s.Medium, r.W-50, 1)
	g.txt("还没有匹配的条目", r.X+43, mid(r).Y+6, 13, gray, s.Regular, r.W-50, 1)
}

func (g painter) collectionMember(t tile, r box, e Entry) {
	a := g.a
	selected := a.v.Selected == e.ID || a.work.chosen == e.ID || slices.Contains(a.work.picked, e.ID)
	hot := max(g.hoverAmount("row", e.ID), g.hoverAmount("peek", e.ID), g.hoverAmount("writePage", e.ID))
	if selected || a.holding && a.press.cmd == "row" && a.press.id == e.ID {
		hot = 1
	}
	if hot > 0 {
		g.Fill(r, paper.Mix(white, hot*.72), 8)
	}
	g.hit(r, "row", e.ID, "")
	if selected {
		g.Fill(b(r.X, mid(r).Y-14, 2.5, 28), deep, 1)
	}
	// Preserve the inspector and writer hit boxes, including while the
	// intermediate frame is being clipped during a navigation.
	tools := float32(49)
	if r.W > 258 {
		tools = 82
		cell := b(r.X+r.W-79, mid(r).Y-17, 33, 34)
		if a.size.X < 790 || hot > 0 || selected {
			g.tool(cell, "writePage", e.ID, "pen", "打开书写页", false)
		} else {
			g.hit(cell, "writePage", e.ID, "打开书写页")
		}
	}
	preview := b(r.X+r.W-46, mid(r).Y-17, 34, 34)
	if hot > 0 || a.size.X < 790 {
		g.tool(preview, "peek", e.ID, "panel-right", "在侧栏预览  ⇧ Enter", false)
	} else {
		g.icon("panel-right", mid(preview).X-7, mid(preview).Y-7, 14, dim)
		g.hit(preview, "peek", e.ID, "在侧栏预览  ⇧ Enter")
	}
	detail, stamp := a.memberText(t, e)
	detail = firstThought(detail)
	text := b(r.X+42, r.Y, r.W-42-tools, r.H)
	switch e.Kind {
	case "track":
		g.collectionTrack(t, r, text, e, detail, stamp)
	case "activity", "event":
		g.collectionMoment(t, r, text, e, detail)
	case "todo":
		g.collectionTask(r, text, e, detail)
	case "idea":
		g.collectionQuote(r, text, e, detail)
	default:
		g.collectionGoal(t, r, text, e, detail)
	}
}

func (g painter) collectionOrdinal(r box, n int) {
	g.bookText(fmt.Sprintf("%02d", n), b(r.X+7, r.Y+14, 26, 23), "Georgia", 14, s.Regular, dim, 1, false)
}

func (g painter) collectionTrack(t tile, r, text box, e Entry, detail, stamp string) {
	g.collectionOrdinal(r, t.limit)
	y := r.Y + 12
	titleWidth := text.W
	if t.Projection == "简洁" && stamp != "" && text.W >= 210 {
		g.right(stamp, b(text.X+text.W-88, y, 88, 25), 12, gray, s.Regular)
		titleWidth -= 92
	}
	g.txt(e.Title, text.X, y, 18, ink, s.Semibold, titleWidth, 1)
	if detail != "" && r.H >= 76 {
		g.txt(detail, text.X, y+27, 13.5, body, s.Regular, text.W, 1)
	}
	if t.Projection == "简洁" {
		return
	}
	a := g.a
	var counts [7]int
	total := 0
	weekStart := monday(a.v.Week)
	for _, id := range a.field.activities(e.ID) {
		i := daysBetween(weekStart, parseDay(a.field.entry(id).At))
		if i >= 0 && i < 7 {
			counts[i]++
			total++
		}
	}
	// Empty positions are unfilled ticks. A loaded workspace must not look
	// like it contains activity when there has been no recorded work.
	axis := r.Y + r.H - 22
	if r.H < 80 {
		axis += 6
	}
	for i, n := range counts {
		d := weekStart.AddDate(0, 0, i)
		date := day(d)
		id := date + "/" + e.ID
		x := r.X + 22.5 + float32(i)*17
		color, height := border.Mix(gray, .35), float32(4)
		if d.After(a.today) {
			color = border
		}
		if n > 0 {
			height = 7 + float32(min(n, 5))*2
			color = violet
		}
		if date == day(a.today) {
			color = todayInk
		}
		g.Fill(b(x-2, axis+4-height, 4, height), color, 2)
		if n > 0 || date <= day(a.today) {
			tip := fmt.Sprintf("%s · %d 条活动", d.Format("1 月 2 日"), n)
			if n == 0 {
				tip = d.Format("1 月 2 日") + " · 记下活动"
			}
			area := around(Pt{x, axis}, 16, 18)
			if g.over("day", id) {
				g.Border(area, deep, 1, 5)
			}
			g.hit(area, "day", id, tip)
		}
	}
	progress := e.Progress
	if t.Projection == "本周次数" || progress == "" && total > 0 {
		progress = fmt.Sprintf("这周 %d 次", total)
	}
	if e.Status == "paused" {
		progress = "暂停"
	} else if e.Status == "done" {
		progress = "已完成"
	}
	g.txt(progress, r.X+144, axis-8, 12, gray, s.Regular, r.W-144-12, 1)
}

func (g painter) collectionGoal(t tile, r, text box, e Entry, detail string) {
	g.collectionOrdinal(r, t.limit)
	size := float32(19)
	if text.W < 230 {
		size = 16
	}
	g.bookText(e.Title, b(text.X, r.Y+10, text.W, 29), "Songti SC", size, s.Semibold, pageInk, 1, false)
	if r.H >= 76 {
		if e.Progress != "" {
			detail = strings.TrimSpace(e.Progress + "    " + detail)
		}
		if e.Status == "done" {
			detail = "已完成    " + detail
		}
		g.txt(detail, text.X, r.Y+42, 13.5, body, s.Regular, text.W, 2)
	} else if e.Due != "" {
		g.txt(e.Due+" 截止", text.X, r.Y+37, 12.5, gray, s.Regular, text.W, 1)
	}
}
func (g painter) collectionTask(r, text box, e Entry, detail string) {
	text.X -= 7
	text.W += 7
	cy := mid(r).Y
	if detail != "" && r.H >= 76 {
		cy -= 13
	}
	check := b(r.X+9, cy-8, 16, 16)
	c := gray.Mix(deep, g.hoverAmount("toggleDone", e.ID))
	g.Border(check, c, 1.2, 4)
	hint := "标记为完成"
	color := ink
	if e.Status == "done" {
		g.icon("check", check.X+1, check.Y+1, 14, deep)
		hint = "重新打开"
		color = gray
	}
	if e.Status != "paused" {
		g.hit(inset(check, -7), "toggleDone", e.ID, hint)
	}
	width := text.W
	due := e.Due
	if e.Status == "paused" {
		due = "暂停"
	}
	if due != "" && width >= 203 {
		label := due
		if date := parseDay(due); !date.IsZero() {
			label = date.Format("01.02") + " 截止"
		}
		g.right(label, b(text.X+width-85, cy-10, 85, 21), 12.5, gray, s.Regular)
		width -= 91
	}
	tw := g.txt(e.Title, text.X, cy-10, 16, color, s.Medium, width, 1)
	if e.Status == "done" {
		g.Line(text.X, cy, text.X+tw, cy, 1, gray)
	}
	if detail != "" && r.H >= 76 {
		g.txt(detail, text.X, cy+17, 13, gray, s.Regular, text.W, 1)
	}
}
func (g painter) collectionQuote(r, text box, e Entry, detail string) {
	y := r.Y + 12
	if detail == "" {
		y = mid(r).Y - 13
	}
	g.bookText("“", b(r.X+8, y-7, 30, 38), "Georgia", 34, s.Regular, violet, 1, false)
	g.bookText(e.Title, b(text.X, y, text.W, 28), "Songti SC", 17.5, s.Medium, ink, 1, false)
	if detail != "" && r.H >= 76 {
		g.txt(detail, text.X, y+30, 13, gray, s.Regular, text.W, 1)
	}
}

func (g painter) collectionMoment(t tile, r, text box, e Entry, detail string) {
	a := g.a
	list := a.blocksCache[0].IDs
	at, clock := calendarStamp(e.At)
	neighbor := func(i int) *Entry {
		if i < 0 || i >= len(list) {
			return nil
		}
		other := a.field.entry(list[i])
		if other != nil && (other.Kind == "activity" || other.Kind == "event") {
			return other
		}
		return nil
	}
	prev, next := neighbor(t.limit-2), neighbor(t.limit)
	sameDay := prev != nil && at != "" && strings.HasPrefix(prev.At, at)
	axis := r.X + 55
	x := axis + 17
	width := text.X + text.W - x
	y := r.Y + 16
	if detail == "" {
		y = mid(r).Y - 10
	}
	cy := y + 10
	gap := float32(7)
	if a.field.Settings.Compact {
		gap = 4
	}
	if prev != nil {
		g.Line(axis, r.Y-gap, axis, cy, 1, border)
	}
	if next != nil {
		g.Line(axis, cy, axis, r.Y+r.H+gap, 1, border)
	}
	mark := gray
	if at == day(a.today) {
		mark = todayInk
	}
	g.dot(Pt{axis, cy}, 6, mark)
	if !sameDay && at != "" {
		g.right(parseDay(at).Format("01.02"), b(r.X+2, y, axis-r.X-11, 21), 12.5, mark, s.Medium)
		if clock != "" {
			g.right(clock, b(r.X+2, y+20, axis-r.X-11, 16), 11.5, dim, s.Regular)
		}
	} else if clock != "" {
		g.right(clock, b(r.X+2, y, axis-r.X-11, 21), 12.5, gray, s.Regular)
	}
	g.txt(e.Title, x, y, 16, ink, s.Medium, width, 1)
	if detail != "" && r.H >= 76 {
		g.txt(detail, x, y+29, 13.5, gray, s.Regular, width, 1)
	}
}
