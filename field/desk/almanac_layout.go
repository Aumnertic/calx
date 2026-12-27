package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	pageInk  = hex("#e5e2d7")
	todayInk = hex("#ddb685")
)

type spread struct {
	heading, calendar, digest, directory box
	narrow, condensed                    bool
	lineHeight                           float32
}

func (a *state) atHome() bool {
	return a.v.Page == "field" && !a.listed()
}

// The two columns share a baseline and have deliberately different jobs:
// the journal on the left is chronological, the directory is stable.
func spreadFor(view box, n int, compact, hideDate bool) (spread, float32) {
	w := min(view.W, 956)
	x := roundPoint(mid(view).X - w*.5)
	narrow := w < 675
	condensed := compact || view.H < 640
	lineHeight := float32(50)
	gap := float32(64)
	if w < 875 {
		gap = 38
	}
	rightW := roundPoint(w * .37)
	leftW := w - rightW - gap
	if condensed {
		lineHeight = 42
	}
	if narrow {
		rightW = w
		leftW = w
		lineHeight = 45
		if compact {
			lineHeight = 39
		}
	}
	groupH := lineHeight*float32(max(1, n)) + 46
	lead := float32(191)
	storyH := float32(347)
	if condensed {
		lead = 161
		storyH = 306
	}
	if narrow {
		lead = 229
		if hideDate {
			lead = 135
		}
		if condensed && !hideDate {
			lead = 217
		}
		storyH = 275
		if condensed {
			storyH = 254
		}
	}
	total := lead + max(groupH, storyH)
	if narrow {
		total = lead + storyH + groupH + 16
	}
	y := roundPoint(view.Y + max(12, (view.H-total)*.43))
	limit := max(0, y+total+16-view.Y-view.H)
	sheet := spread{narrow: narrow, condensed: condensed, lineHeight: lineHeight}
	sheet.heading = b(x, y, leftW, lead)
	sheet.calendar = b(x+w-rightW, y+3, rightW, lead-21)
	sheet.digest = b(x, y+lead, leftW, storyH)
	sheet.directory = b(x+w-rightW, y+lead, rightW, groupH)
	if narrow {
		sheet.calendar = b(x, y+lead-111, w, 102)
		sheet.directory.Y = sheet.digest.Y
		sheet.digest.Y = sheet.directory.Y + groupH + 16
		sheet.heading.H = lead - 106
	}
	if hideDate {
		sheet.heading.W = w
		sheet.heading.H = lead
		sheet.calendar = box{}
	}
	return sheet, limit
}
func (s spread) shift(dy float32) spread {
	s.heading.Y += dy
	s.calendar.Y += dy
	s.digest.Y += dy
	s.directory.Y += dy
	return s
}

func (a *state) homeLayout(view box) horizonLayout {
	if view.W < 675 {
		view.X += 9
		view.W -= 18
	}
	hideDate := a.field.Settings.HideDate || view.H < 345
	book, limit := spreadFor(view, len(a.blocksCache), a.field.Settings.Compact, hideDate)
	if book.narrow && a.v.Day != "" {
		book.digest.Y = book.directory.Y
		book.directory.Y = book.digest.Y + book.digest.H + 16
	}
	a.maxScroll = limit
	a.v.Scroll = max(0, min(limit, a.v.Scroll))
	book = book.shift(-a.v.Scroll)
	m := horizonLayout{page: "field", columns: 1, bounds: view, ceiling: limit, home: book}
	m.bar = a.homeSearch()
	m.rawBarY = m.bar.Y
	for i, c := range a.blocksCache {
		row := book.directory
		row.Y += 43 + float32(i)*book.lineHeight
		row.H = book.lineHeight
		c.Special = "group"
		m.rows = append(m.rows, tile{block: c, rect: row})
		m.positions = append(m.positions, target{c.ID, c.ID, row})
		m.slots = append(m.slots, slot{})
	}
	return m
}

func (a *state) homeSearch() box {
	w := a.size.X
	if a.pane.W > 0 && w >= 800 {
		w -= a.pane.W + 12
	}
	if w < 750 {
		return b(w-156, 10, 36, 36)
	}
	return b(w-337, 19, 135, 36)
}

func (g painter) bookText(text string, r box, font string, size float32, weight s.Weight, color col, lines int, centered bool) {
	if text == "" || r.W < 1 {
		return
	}
	k := fontKey{Label: text, Size: size, Width: r.W, Weight: weight, Lines: lines, Face: font}
	l := g.a.shapeCache[k]
	if l == nil {
		if len(g.a.shapeCache) > 1450 {
			clear(g.a.shapeCache)
		}
		l = ui.ShapeText(text, s.Of(s.Font(font), s.FontSize(size), s.LineHeight(1.32), s.FontWeight(weight), s.MaxLines(lines)), r.W)
		g.a.shapeCache[k] = l
	}
	x, y := r.X, r.Y
	if centered {
		x = mid(r).X - l.Width/2
		y = mid(r).Y - l.Height/2
	}
	g.Text(l, roundPoint(x), roundPoint(y), color)
}

func (g painter) wordAction(r box, cmd, id, icon, name, tip string, primary bool) {
	hover := g.hoverAmount(cmd, id)
	fg := body.Mix(pageInk, hover)
	if primary {
		g.Fill(r, ink.Mix(pageInk, hover), r.H*.5)
		fg = paper
	} else if hover > 0 {
		g.Fill(r, white.Alpha(hover), 8)
	}
	text := g.shape(name, 13, r.W-10, s.Medium, 1)
	x := mid(r).X - text.Width/2
	if icon != "" {
		x -= 11
		g.icon(icon, x, mid(r).Y-7.5, 15, fg)
		x += 22
	}
	g.Text(text, roundPoint(x), roundPoint(mid(r).Y-text.Height/2), fg)
	g.hit(r, cmd, id, tip)
}

func (g painter) directoryLine(t tile, r box, c *Collection) {
	a := g.a
	y := mid(r).Y
	amount := max(g.hoverAmount("open", c.ID), g.hoverAmount("menu", c.ID))
	if a.work.chosen == c.ID || a.sortable && a.press.id == c.ID {
		amount = 1
	}
	model := a.work.book.week
	lit := false
	if i := model.dayIndex(a.v.Day); i >= 0 {
		for _, entry := range model.days[i].items {
			if slices.Contains(t.IDs, entry.id) {
				lit = true
				break
			}
		}
	}
	fg := body.Mix(ink, amount)
	g.Fill(r, paper.Mix(white, amount*.78), 9)
	g.Border(r, paper.Mix(border, amount), 1, 9)
	g.hit(r, "open", c.ID, "")
	x := r.X + 9 + amount*5
	mark := gray.Mix(deep, amount)
	if lit {
		mark = todayInk
		fg = ink
	}
	g.icon(cmp.Or(c.Icon, "folder"), x, y-9, 18, mark)
	x += 33
	right := r.X + r.W
	end := right - 44
	showMenu := a.size.X < 750 || a.field.Settings.HideCounts
	if showMenu && !a.field.Settings.HideCounts {
		end -= 36
	}
	tw := g.txt(c.Title, x, y-10, 15, fg, s.Medium, end-x-14, 1)
	if !a.field.Settings.HideCounts {
		// Dot leaders retain a direct visual path from name to count.
		for dx := end - 10; dx > x+tw+16; dx -= 5 {
			g.dot(Pt{dx, y + 2}, 1.3, border.Mix(dim, amount*.6))
		}
		g.right(fmt.Sprint(len(t.IDs)), b(end, y-10, 31, 21), 13.5, gray.Mix(ink, amount), s.Regular)
	}
	if showMenu {
		g.tool(b(right-38, y-17, 34, 34), "menu", c.ID, "more", "集合设置", false)
	} else {
		menu := b(right-84, y-16, 34, 32)
		if amount > 0 {
			g.Fill(menu, paper.Mix(white, amount*.78), 8)
			g.icon("more", mid(menu).X-8, y-8, 16, body.Alpha(amount))
		}
		g.hit(menu, "menu", c.ID, "集合设置")
	}
}

func (g painter) homePage(sht spread) {
	a := g.a
	m := &a.work.motion
	book := &a.work.book
	w := &book.week
	if w.first.IsZero() {
		return
	}
	if !book.weekStart.IsZero() && !m.still {
		t := fraction(m.now.Sub(book.weekStart), panelMotion)
		if t < 1 {
			dx := book.direction * 18 * (1 - glide(t))
			sht.heading.X += dx
			sht.calendar.X += dx
			sht.digest.X += dx
			m.active = true
		} else {
			book.weekStart = time.Time{}
		}
	}
	g.homeHeadline(sht, *w)
	if sht.calendar.W > 0 {
		g.sevenDays(sht.calendar, w)
	}
	head := sht.directory
	g.homeSection(head, "集合")
	g.tool(b(head.X+head.W-102, head.Y-6, 31, 31), "create", "", "plus", "新建集合   ⇧⌘N", false)
	g.wordAction(b(head.X+head.W-68, head.Y-6, 68, 31), "view", "shelf", "library", "全部", "浏览所有集合", false)
	if len(a.blocksCache) == 0 {
		g.wordAction(b(head.X, head.Y+52, 130, 34), "create", "", "plus", "创建集合", "新建集合", false)
	}
	g.homeDigest(sht, w)
}

func (g painter) homeSection(r box, name string) {
	g.txt(name, r.X, r.Y, 15, ink, s.Semibold, max(90, r.W-92), 1)
	g.Line(r.X, r.Y+34, r.X+r.W, r.Y+34, 1, border)
}

func (g painter) homeHeadline(sht spread, w weekPage) {
	r := sht.heading
	x, y := r.X, r.Y
	a := g.a
	_, number := w.first.ISOWeek()
	date := fmt.Sprintf("%d 年 %d 月", w.first.Year(), w.first.Month())
	if w.first.Month() != w.end.AddDate(0, 0, -1).Month() {
		date = w.first.Format("01.02") + " – " + w.end.AddDate(0, 0, -1).Format("01.02")
	}
	title := fmt.Sprintf("第 %d 周", number)
	if !a.field.Settings.HideDate {
		title = date + "    /    " + title
	}
	width := g.txt(title, x, y, 13, gray, s.Medium, r.W-118, 1)
	buttons := b(x+width+10, y-6, 28, 28)
	g.tool(buttons, "flipWeek", "prev", "left", "上一周", false)
	buttons.X += 29
	g.tool(buttons, "flipWeek", "next", "right", "下一周", false)
	if !w.first.Equal(monday(a.today)) {
		g.wordAction(b(buttons.X+28, y-7, 48, 30), "flipWeek", "today", "", "本周", "回到本周", false)
	}
	size := float32(32)
	if sht.narrow {
		size = 24
	} else if r.W < 445 {
		size = 27
	}
	heading := cmp.Or(w.direction, "这周想做什么？")
	lines := 2
	titleY := y + 35
	actions := y + 124
	if sht.condensed {
		actions = y + 111
		titleY = y + 28
	}
	if sht.narrow {
		lines = 1
		actions = y + 77
		titleY = y + 31
	}
	color := pageInk
	if w.direction == "" {
		color = body
	}
	cmd, id, tip := "weekJournal", "", "写下这周的方向"
	if w.directionID != "" {
		cmd, id, tip = "spotlight", w.directionID, "打开这条方向的关联"
	}
	if !sht.narrow && sht.condensed {
		size = min(size, 27)
	}
	area := b(x, titleY, r.W-6, actions-titleY-3)
	g.bookText(heading, area, "Songti SC", size, s.Semibold, color.Mix(deep, g.hoverAmount(cmd, id)), lines, false)
	g.hit(area, cmd, id, tip)
	g.wordAction(b(x-9, actions, 89, 34), "weekJournal", "", "pen", "写周记", "编辑展望与周报", false)
	g.Line(x+91, actions+10, x+91, actions+24, 1, border)
	actionLabel := "本周方向"
	if w.directionID != "" && !slices.Contains(a.field.Directions[weekKey(w.first)], w.directionID) {
		actionLabel = "关联目标"
	}
	g.wordAction(b(x+99, actions, 104, 34), "directions", w.directionID, "goal", actionLabel, "选择要关注的主线和目标", false)
	if len(w.plans) > 0 && r.W >= 293 {
		label := "待安排"
		if !a.field.Settings.HideCounts && r.W > 310 {
			label += fmt.Sprintf(" %d", len(w.plans))
		}
		g.wordAction(b(x+206, actions, min(r.W-206, 108), 34), "weekPlans", "", "calendar-days", label, "查看这周还未定时间的事", false)
	}
}

func (g painter) sevenDays(bounds box, w *weekPage) {
	a := g.a
	m := &a.work.motion
	width := bounds.W / 7
	small := bounds.H < 120
	stepY := bounds.Y + 22
	axis := bounds.Y + bounds.H - 22
	if small {
		stepY = bounds.Y + 5
		axis = bounds.Y + 83
	}
	today := day(a.today)
	idx := w.dayIndex(a.v.Day)
	weekdays := []string{"一", "二", "三", "四", "五", "六", "日"}
	for i, d := range w.days {
		k := day(d.date)
		r := b(bounds.X+float32(i)*width, bounds.Y, width, bounds.H)
		x := roundPoint(mid(r).X)
		hot := g.hoverAmount("selectDate", k)
		chosen := idx == i
		t := float32(0)
		if chosen {
			t = 1
		}
		if z := a.work.book.dateChanged; !z.IsZero() && !m.still {
			if elapsed := fraction(m.now.Sub(z), controlMotion); elapsed < 1 {
				v := glide(elapsed)
				if chosen {
					t = v
				} else if k == a.work.book.previousDay {
					t = 1 - v
				}
				m.active = true
			}
		}
		if v := max(hot*.55, t); v > 0 {
			g.Fill(inset(r, 2), paper.Mix(white, v), 12)
		}
		label := gray.Mix(ink, hot)
		fg := body.Mix(pageInk, max(hot, t))
		if k == today {
			label = todayInk
			fg = todayInk
		}
		g.center(weekdays[i], b(r.X, stepY, r.W, 18), 12.5, label, s.Regular)
		dy := stepY + 35
		if small {
			dy = stepY + 27
		}
		if k == today {
			g.dot(Pt{x, dy + 5}, 32, todayInk)
			fg = paper
		}
		g.bookText(d.date.Format("2"), b(r.X, dy-9, r.W, 28), "Georgia", 20, s.Regular, fg, 1, true)
		// Seven equal intervals, each with a bounded pulse at its centre.
		// Empty days keep the same fine measuring ticks, without a pulse.
		n := len(d.items)
		height := min(39, 8*float32(math.Log2(float64(n+1)))+6)
		if small {
			height = min(16, height)
		}
		for j := -5; j <= 5; j++ {
			at := x + width*float32(j)/11
			size := float32(3)
			if j == 0 {
				size = 9
			}
			tint := border.Mix(gray, .22)
			if n > 0 {
				wave := float32(math.Exp(-float64(j*j) / 5))
				size += height * wave
				tint = tint.Mix(label, wave)
			}
			g.Line(at, axis-size, at, axis, 1.2, tint.Mix(label, .42*hot))
		}
		if chosen {
			g.dot(Pt{x, axis + 8}, 4, ink)
		}
		g.hit(r, "selectDate", k, d.date.Format("1 月 2 日")+"  ·  "+d.description())
	}
}

func (g painter) homeDigest(sht spread, w *weekPage) {
	a := g.a
	r := sht.digest
	y := r.Y + 49
	index := w.dayIndex(a.v.Day)
	small := sht.condensed || sht.narrow
	step := float32(60)
	if small {
		step = 47
	}
	if index >= 0 {
		d := w.days[index]
		g.homeSection(r, d.date.Format("1 月 2 日"))
		g.wordAction(b(r.X+r.W-90, r.Y-6, 90, 30), "selectDate", "", "arrow-left", "整周", "返回一周动态", false)
		list := d.items
		if len(list) > 3 {
			first := min(a.work.book.offset, (len(list)-1)/3*3)
			last := min(first+3, len(list))
			g.txt(fmt.Sprintf("%d–%d / %d", first+1, last, len(list)), r.X+101, r.Y+1, 12, gray, s.Regular, 82, 1)
			if first != 0 {
				g.tool(b(r.X+r.W-154, r.Y-6, 30, 30), "moreDay", "prev", "left", "前几条", false)
			}
			if last < len(list) {
				g.tool(b(r.X+r.W-121, r.Y-6, 30, 30), "moreDay", "next", "right", "后几条", false)
			}
			list = list[first:last]
		}
		for i, item := range list {
			g.weekLine(b(r.X, y+float32(i)*step, r.W, step), item, false)
		}
		if len(list) == 0 {
			g.txt("这一天还没有记录", r.X, y+16, 14, gray, s.Regular, r.W, 1)
		}
		label := "记下当天的活动"
		if day(d.date) > day(a.today) {
			label = "添加这天的日程"
		}
		controlsY := y + step*float32(max(1, len(list))) + 8
		g.wordAction(b(r.X-5, controlsY, 145, 35), "noteDate", day(d.date), "plus", label, label, false)
		g.wordAction(b(r.X+r.W-105, controlsY, 105, 35), "agenda", "", "calendar-days", "查看日历", "打开当天日历", false)
		return
	}
	title := "本周动态"
	if !w.first.Equal(monday(a.today)) {
		title = "这周的动态"
	}
	g.homeSection(r, title)
	if len(w.progress) > 3 {
		g.wordAction(b(r.X+82, r.Y-6, 82, 30), "allWeek", "", "", fmt.Sprintf("全部 %d 条", len(w.progress)), "浏览整周记录", false)
	}
	g.wordAction(b(r.X+r.W-105, r.Y-6, 105, 31), "reviewWeek", "", "notebook-pen", "回顾本周", "整理这周并写下周展望", false)
	entries := w.progress
	if len(entries) > 3 {
		entries = entries[:3]
	}
	for i, item := range entries {
		g.weekLine(b(r.X, y+float32(i)*step, r.W, step), item, true)
	}
	if len(entries) == 0 {
		text := cmp.Or(w.reflection, "这周还没有活动记录")
		g.txt(text, r.X, y+10, 15, body, s.Regular, r.W, 2)
		if w.first.After(monday(a.today)) {
			g.wordAction(b(r.X-9, y+59, 110, 34), "weekJournal", "", "pen", "写下展望", "记录这周的方向", false)
		} else {
			stamp := min(day(a.today), day(w.end.AddDate(0, 0, -1)))
			g.wordAction(b(r.X-9, y+59, 120, 34), "noteDate", stamp, "plus", "记录活动", "记下做过的事", false)
		}
	}
	by := y + 3*step + 5
	if !small {
		by += 8
	}
	g.Line(r.X, by, r.X+r.W, by, 1, edge)
	by += 12
	if len(w.next) > 0 {
		next := w.next[0]
		e := a.field.entry(next.id)
		if e == nil {
			return
		}
		text := parseDay(next.date).Format("1 月 2 日")
		if next.date < day(a.today) && w.first.Equal(monday(a.today)) {
			text = "已到期  ·  " + text
		}
		if next.kind == "event" && next.at != "" {
			text += "  " + next.at
		}
		text += "  " + next.summary
		hot := g.hoverAmount("spotlight", next.id)
		g.icon("clock", r.X, by+3, 14, todayInk)
		g.txt(text, r.X+22, by+2, 12.5, todayInk, s.Medium, r.W-36, 1)
		g.txt(cmp.Or(next.title, e.Title), r.X+22, by+25, 15, body.Mix(ink, hot), s.Medium, r.W-55, 1)
		g.hit(b(r.X, by, r.W, 48), "spotlight", next.id, "打开"+e.Title)
		g.icon("arrow-up-right", r.X+r.W-22, by+27, 15, gray.Mix(ink, hot))
	} else {
		g.wordAction(b(r.X-7, by, 136, 32), "allWeek", "", "calendar-days", "查看整周", "周期与方向", false)
	}
}

func (g painter) weekLine(r box, item weekEntry, overview bool) {
	a := g.a
	e := a.field.entry(item.id)
	if e == nil {
		return
	}
	h := g.hoverAmount("spotlight", item.id)
	if h > 0 {
		g.Fill(inset(r, 1), white.Alpha(h*.68), 8)
	}
	dayLabel := cmp.Or(item.at, item.summary)
	if overview {
		dayLabel = relative(item.date, a.today)
	}
	compact := r.H < 50
	x := r.X + 77
	if r.W < 420 {
		x = r.X + 55
	}
	c := gray
	if item.kind == "review" || item.kind == "due" {
		c = todayInk
	}
	g.txt(dayLabel, r.X+4, r.Y+8, 12, c, s.Regular, x-r.X-9, 1)
	w := r.X + r.W - x - 37
	g.txt(cmp.Or(item.title, e.Title), x, r.Y+5, 15, ink, s.Medium, w, 1)
	info := a.field.context(e.ID)
	if info == "" || info == a.work.book.week.direction {
		info = cmp.Or(e.Next, e.Note, names[e.Kind])
	}
	info = firstThought(info)
	top := r.Y + 30
	if compact {
		top = r.Y + 25
	}
	g.txt(strings.TrimSpace(info), x, top, 12.5, gray, s.Regular, w, 1)
	g.hit(r, "spotlight", item.id, "查看关联")
	button := b(r.X+r.W-32, mid(r).Y-16, 32, 32)
	g.tool(button, "writePage", item.id, "pen", "打开书写页", false)
}
