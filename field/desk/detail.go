package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
)

func (g painter) inspector(r box) {
	a := g.a
	f := &a.field
	e := f.entry(a.v.Selected)
	if e == nil {
		return
	}
	g.Shadow(r, 22, -4, 12, 38, 0, black.Alpha(.15))
	g.sheet(r, 14, page)
	g.hit(r, "block", "", "")
	x, w := r.X+22, r.W-44
	y := r.Y + 16
	g.icon("panel-right", x, y+7, 17, gray)
	label := "预览"
	if a.v.ID == e.ID && a.v.Page == "entity" {
		label = "详情"
	}
	g.txt(label, x+25, y+6, 13, body, s.Medium, 64, 1)
	has := slices.Contains(f.Tray, e.ID)
	if e.Kind != "activity" {
		g.tool(b(x+w-198, y-1, 32, 32), "log", e.ID, "activity", "记录一条进展", false)
	}
	g.tool(b(x+w-164, y-1, 32, 32), "deskOpen", e.ID, "book-open", "在书桌上展开", false)
	g.tool(b(x+w-130, y-1, 32, 32), "stage", e.ID, "mark", "暂存或取出  T", has)
	g.tool(b(x+w-96, y-1, 32, 32), "link", e.ID, "link", "建立关联  L", false)
	g.tool(b(x+w-62, y-1, 32, 32), "edit", e.ID, "file-text", "编辑文件  E", false)
	g.tool(b(x+w-26, y-1, 32, 32), "paneClose", "", "close", "关闭预览", false)
	top := r.Y + 60
	clip := b(r.X+2, top, r.W-4, max(1, r.H-139))
	g.clipping(clip, 0, func() {
		y = top + 12 - a.v.Detail
		accent := tone(*e)
		g.Fill(b(x, y, 37, 37), whiteTint(accent, .13), 12)
		g.icon(entryIcon(*e), x+8, y+8, 21, accent)
		g.txt(names[e.Kind], x+50, y+9, 13.5, accent, s.Semibold, w-115, 1)
		tag := cmp.Or(e.Progress, e.Source)
		if e.Status == "paused" {
			tag = "已暂停"
		}
		if e.Status == "done" {
			tag = "已完成"
		}
		g.right(tag, b(x+w-104, y+6, 104, 25), 12.5, gray, s.Medium)
		y += 51
		line := func(text string, size float32, weight s.Weight, c col, gap float32) {
			if text == "" {
				return
			}
			l := g.shape(text, size, w, weight, 0)
			g.Text(l, x, y, c)
			y += l.Height + gap
		}
		line(e.Title, 23, s.Semibold, ink, 11)
		line(e.Note, 14.5, s.Regular, body, 17)
		if e.Next != "" {
			g.icon("arrow-right", x, y+1, 15, violet)
			g.txt("下一步", x+22, y, 12.5, deep, s.Medium, w-24, 1)
			y += 24
			line(e.Next, 14, s.Medium, ink, 18)
		}
		if msg := f.reason(*e, a.today); msg != "" {
			g.Fill(b(x-3, y, w+6, 38), paper.Mix(colors["orange"], .18), 10)
			g.txt(msg, x+9, y+10, 12.5, colors["orange"], s.Medium, w-93, 1)
			g.button(b(x+w-75, y+5, 72, 28), "snooze", e.ID, "", "下周看", false)
			y += 51
		}
		g.icon("calendar", x, y+1, 15, gray)
		stamp := parseDay(e.At).Format("2006 年 1 月 2 日")
		if len(e.At) >= 16 {
			stamp += "   " + e.At[11:16]
		}
		g.txt(stamp, x+23, y, 12.5, gray, s.Regular, w-25, 1)
		y += 35
		if a.v.Page == "entity" && a.v.ID == e.ID && a.size.X >= 740 {
			// The Field already shows the activity stream and typed links here.
			g.Line(x, y, x+w, y, 1, border)
			y += 19
			g.txt("收录于", x, y, 14, ink, s.Semibold, w, 1)
			y += 29
			count := 0
			for _, c := range f.Collections {
				if !f.accepts(c.Query, *e, a.v.Week, a.today) {
					continue
				}
				count++
				row := b(x-7, y, w+14, 40)
				if g.over("open", c.ID) {
					g.Fill(row, paper, 9)
				}
				g.icon(c.Icon, x, y+10, 18, colors[c.Tone])
				g.txt(c.Title, x+29, y+10, 14, body, s.Medium, w-58, 1)
				g.icon("arrow-up-right", x+w-16, y+12, 14, gray)
				g.hit(row, "open", c.ID, "打开集合")
				y += 40
			}
			if count == 0 {
				g.txt("还没有集合收录这条内容", x, y+6, 13, gray, s.Regular, w, 1)
				y += 40
			}
			y += 17
			g.button(b(x, y, w, 37), "link", e.ID, "link", "建立关联", false)
			y += 43
		} else {
			relationCount := 0
			for _, other := range f.adjacent(e.ID) {
				if !other.Suggested && f.entry(other.ID).Kind != "activity" {
					relationCount++
				}
			}
			if relationCount > 0 {
				g.Line(x, y, x+w, y, 1, border)
				y += 17
				g.txt(fmt.Sprintf("关联   %d", relationCount), x, y, 14, ink, s.Semibold, w, 1)
				y += 27
				for _, other := range f.adjacent(e.ID) {
					n := f.entry(other.ID)
					if other.Suggested || n.Kind == "activity" {
						continue
					}
					row := b(x-7, y, w+14, 36)
					if g.over("row", n.ID) {
						g.Fill(row, paper, 9)
					}
					g.txt(other.Label, x, y+9, 12, gray, s.Regular, 58, 1)
					g.icon(entryIcon(*n), x+64, y+10, 16, tone(*n))
					g.txt(n.Title, x+88, y+8, 13.5, body, s.Medium, w-102, 1)
					g.icon("right", x+w-13, y+12, 12, gray)
					g.hit(row, "row", n.ID, "")
					y += 36
				}
				y += 14
			}
			ids := f.activities(e.ID)
			if e.Kind != "activity" || len(ids) > 0 {
				g.Line(x, y, x+w, y, 1, border)
				y += 9
				g.txt(fmt.Sprintf("活动流   %d", len(ids)), x, y+10, 14, ink, s.Semibold, w-32, 1)
				arrow := "chevron-up"
				if a.v.HideActivity {
					arrow = "down"
				}
				g.icon(arrow, x+w-18, y+10, 16, body)
				g.hit(b(x-8, y, w+16, 38), "detailFold", "", "")
				y += 42
				if !a.v.HideActivity {
					if len(ids) == 0 {
						g.txt("暂无直接关联的活动", x, y+5, 13, gray, s.Regular, w, 1)
						y += 37
					}
					for i, id := range ids {
						n := f.entry(id)
						row := b(x-8, y, w+16, 55)
						if g.over("row", id) {
							g.Fill(row, paper, 9)
						}
						if i < len(ids)-1 {
							g.Line(x+5, y+18, x+5, y+67, 1, border)
						}
						g.dot(Pt{x + 5, y + 14}, 7, tone(*n))
						g.txt(n.Title, x+21, y+5, 13.5, body, s.Medium, w-21, 1)
						g.txt(relative(n.At, a.today), x+21, y+28, 12, gray, s.Regular, w-21, 1)
						g.hit(row, "row", id, "")
						y += 55
					}
				}
			}

		}
		a.maxDetail = max(0, y+a.v.Detail-top-clip.H+15)
		if a.v.Detail > a.maxDetail {
			a.v.Detail = a.maxDetail
			g.AnimationFrame()
		}
	})
	if a.maxDetail > 0 {
		g.scrollbar(clip, a.v.Detail, a.maxDetail)
	}
	g.Line(x, r.Y+r.H-75, x+w, r.Y+r.H-75, 1, border)
	left := b(x, r.Y+r.H-57, (w-10)/2, 38)
	right := b(x+(w+10)/2, left.Y, left.W, left.H)
	if e.ID != a.v.ID || a.v.Page != "entity" {
		g.button(left, "enter", e.ID, "arrow-up-right", "进入", true)
	} else {
		g.button(left, "writePage", e.ID, "pen", "写作", true)
	}
	g.button(right, "focus", e.ID, "gather", "聚焦", false)
}

func (g painter) focusHeader() {
	a := g.a
	w := a.size.X
	closeBtn := b(w-154, 25, 124, 38)
	if w < 720 {
		closeBtn.X = w - 141
		closeBtn.Y = 8
	}
	g.button(closeBtn, "exit", "", "close", "退出聚焦", false)
	top := float32(23)
	wide := min(w-484, 522)
	if w < 820 {
		top = 52
		wide = w - 34
	}
	bar := b((w-wide)/2, top, wide, 43)
	g.sheet(bar, 22, white.Alpha(.93))
	g.tool(b(bar.X+6, bar.Y+5, 33, 33), "back", "", "arrow-left", "回到上一个焦点", false)
	g.icon("gather", bar.X+51, bar.Y+12, 19, violet)
	g.txt("聚焦", bar.X+77, bar.Y+12, 14, deep, s.Semibold, 45, 1)
	remaining := wide - 148
	names := []string{}
	for i := len(a.trail) - 1; i >= 0; i-- {
		e := a.field.entry(a.trail[i])
		if e == nil {
			continue
		}
		tw := g.shape(e.Title, 14, 700, s.Medium, 1).Width
		if len(names) > 0 && tw+35 > remaining {
			break
		}
		names = append(names, e.Title)
		remaining -= tw + 32
	}
	slices.Reverse(names)
	g.txt(strings.Join(names, "    /    "), bar.X+132, bar.Y+12, 14, ink, s.Medium, wide-148, 1)
	py := top + 59
	if w < 820 {
		py = 100
	}
	if len(a.pins) == 0 {
		label := "点图钉保留条目，切换焦点时可以继续对照"
		g.center(label, b(10, py, w-20, 32), 13, body, s.Medium)
		return
	}
	avail := min(w-30, 1024)
	page := max(1, int((avail-76)/193))
	a.chipStart = max(0, min(len(a.pins)-page, a.chipStart))
	pins := a.pins[a.chipStart:min(len(a.pins), a.chipStart+page)]
	each := min(194, (avail-66)/float32(len(pins)))
	x := (w - each*float32(len(pins))) / 2
	if a.chipStart > 0 {
		g.tool(b(x-37, py, 30, 32), "pinPrev", "", "left", "前一项", false)
	}
	for _, id := range pins {
		e := a.field.entry(id)
		r := b(x+3, py, each-6, 34)
		g.Fill(r, white.Alpha(.92), 17)
		if a.v.ID == id {
			g.Border(r, violet, 1.4, 17)
		}
		if g.over("row", id) {
			g.Fill(inset(r, 2), whiteTint(violet, .08), 15)
		}
		g.icon("pin", x+15, py+10, 14, violet)
		g.txt(e.Title, x+36, py+8.5, 13, body, s.Medium, each-74, 1)
		g.hit(r, "row", id, "切换到固定条目")
		g.tool(b(x+each-33, py+4, 26, 26), "pin", id, "close", "取消固定", false)
		x += each
	}
	if a.chipStart+page < len(a.pins) {
		g.tool(b(x+4, py, 30, 32), "pinNext", "", "right", "后一项", false)
	}
}
func (g painter) focusCenter(r box) {
	a := g.a
	e := a.field.entry(a.v.ID)
	accent := tone(*e)
	g.Shadow(r, 21, 0, 11, 36, 0, accent.Alpha(.15))
	g.sheet(r, 14, insetColor)
	g.Border(r, accent.Alpha(.38), 1.25, 14)
	g.hit(r, "block", "", "")
	x, y, w := r.X+23, r.Y+22, r.W-46
	g.Fill(b(x, y, 40, 40), whiteTint(accent, .11), 12)
	g.icon(entryIcon(*e), x+9, y+9, 22, accent)
	g.txt(names[e.Kind], x+52, y+10, 14, accent, s.Medium, w-100, 1)
	active := slices.Contains(a.pins, e.ID)
	g.tool(b(x+w-32, y+2, 34, 34), "pin", e.ID, "pin", "固定当前条目  P", active)
	g.txt(e.Title, x, y+58, 21, ink, s.Semibold, w, 1)
	g.txt(cmp.Or(e.Note, e.Next, "点击编辑添加内容"), x, y+100, 14, body, s.Regular, w, 3)
	g.Line(x, y+181, x+w, y+181, 1, border)
	g.txt(fmt.Sprintf("%d 个直接关联", len(a.field.adjacent(e.ID))), x, y+201, 13, gray, s.Regular, w-89, 1)
	g.tool(b(x+w-72, y+191, 34, 34), "link", e.ID, "link", "建立关联", false)
	g.tool(b(x+w-31, y+191, 34, 34), "edit", e.ID, "edit", "编辑", false)
}
