package main

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
)

// The workspace keeps a common header when a group moves into focus.
// There is no second search field on the relation canvas.
func (g painter) workspaceBar(w float32) {
	a := g.a
	h := a.size.Y
	home := a.v.Page == "field"
	short := w < 750
	x, y := float32(34), float32(36)
	if short {
		x = 17
		y = 28
	}
	g.icon("sun", x-3, y-10, 20, todayInk)
	nameR := b(x-10, y-20, 48, 40)
	if !short || home && w > 335 {
		g.bookText("calx", b(x+26, y-13, 110, 29), "Georgia", 19, s.Medium, ink, 1, false)
		nameR.W = 144
	}
	g.hit(nameR, "view", "field", "原野  ·  回到本周")
	if !short || home && w > 335 {
		tip := "切换亮色主题"
		if isLightPalette() {
			tip = "切换暗色主题"
		}
		g.hit(b(x-9, y-17, 32, 34), "theme", "", tip)
	}
	var primary, token, label, hint = "newPage", "idea", "记一笔", "新建想法"
	if a.v.Page == "entity" {
		primary, token, label, hint = "writePage", a.v.ID, "写作", "编辑这篇文稿"
	} else if a.v.Page == "collection" {
		primary, token, label, hint = "addIn", a.v.ID, "新建", "在这个集合新建"
	} else if a.v.Page == "week" {
		primary, token, label, hint = "week", "", "写手记", "编辑"+a.period().name+"手记"
	}
	searchCmd := "findHere"
	if home && !a.listed() {
		searchCmd = "query.field"
		a.query.bar = a.homeSearch()
	}
	search := a.homeSearch()
	if short {
		if !home {
			g.tool(b(44, 10, 33, 36), "back", "", "left", "后退", false)
			g.txt(a.currentName(), 81, 19, 13, body, s.Medium, w-241, 1)
		}
		g.tool(search, searchCmd, "", "search", "搜索", false)
		g.tool(b(w-115, 10, 34, 36), "new", "", "plus", "更多操作", false)
		g.wordAction(b(w-78, 11, 69, 32), primary, token, "", label, hint, true)
		for i, it := range [][4]string{
			{"agenda", "", "calendar-days", "日历"}, {"view", "week", "notebook-pen", "周期"},
			{"view", "shelf", "library", "集合"}, {"view", "stars", "star", "收藏"},
			{"view", "tray", "tray", "暂存"}, {"deskOpen", "", "book-open", "书桌"}, {"help", "", "settings", "设置"},
		} {
			g.tool(around(Pt{(float32(i) + .5) * w / 7, h - 26}, 36, 36), it[0], it[1], it[2], it[3], a.v.Page == it[1])
		}
		return
	}
	g.Line(x+143, y-9, x+143, y+9, 1, border)
	first := x + 157
	if a.inCanvas() {
		g.breadcrumbs(first, search.X-92, y)
		g.wordAction(b(search.X-80, y-17, 72, 34), "view", "shelf", "library", "集合", "全部集合", false)
	} else {
		for i, it := range [][3]string{{"agenda", "", "日历"}, {"view", "week", "周期"}, {"view", "shelf", "集合"}, {"deskOpen", "", "书桌"}} {
			r := b(first+float32(i)*52, y-17, 51, 34)
			g.wordAction(r, it[0], it[1], "", it[2], it[2], false)
			if it[1] == a.v.Page {
				g.Line(r.X+13, y+16, r.X+39, y+16, 1.4, todayInk)
			}
		}
		if w >= 847 {
			if len(a.history) > 0 {
				g.tool(b(first+221, y-17, 33, 34), "back", "", "left", "后退", false)
			}
			if len(a.work.forward) > 0 {
				g.tool(b(first+256, y-17, 33, 34), "forward", "", "right", "前进", false)
			}
		}
	}
	if a.v.Page != "search" {
		fg := gray.Mix(ink, g.hoverAmount(searchCmd, ""))
		if g.over(searchCmd, "") {
			g.Fill(search, white, 9)
		}
		g.icon("search", search.X+13, y-8, 16, fg)
		if a.query.marked != "" {
			g.txt(a.query.marked, search.X+37, y-9, 14, ink, s.Regular, 94, 1)
		} else {
			g.txt("搜索", search.X+36, y-8, 13, fg, s.Regular, 56, 1)
			g.right("⌘ K", b(search.X+68, y-12, 40, 24), 12, fg, s.Regular)
		}
		g.hit(search, searchCmd, "", "搜索条目、集合与命令")
	}
	g.tool(b(w-199, y-17, 34, 34), "sync", "", "inbox", "归档与恢复", false)
	if a.atHome() && a.work.book.week.pending > 0 {
		g.dot(Pt{w - 173, y - 10}, 5, todayInk)
	}
	g.wordAction(b(w-146, y-17, 87, 34), primary, token, "pen", label, hint, true)
	g.tool(b(w-55, y-17, 33, 34), "new", "", "plus", "新建条目、集合或模板", false)
	g.tool(b(22, h-55, 34, 34), "help", "", "settings", "设置", false)
	if a.listed() {
		g.tool(b(63, h-55, 34, 34), "map", "", "layout-grid", "切换为画布", false)
	} else {
		g.tool(b(63, h-55, 34, 34), "list", "", "list", "切换为列表", false)
	}
	if w < 847 && !a.inCanvas() {
		if len(a.history) > 0 {
			g.tool(b(107, h-55, 34, 34), "back", "", "left", "后退", false)
		}
		if len(a.work.forward) > 0 {
			g.tool(b(146, h-55, 34, 34), "forward", "", "right", "前进", false)
		}
	} else {
		if len(a.undo) > 0 {
			g.tool(b(116, h-55, 34, 34), "undo", "", "undo", "撤销", false)
		}
		if len(a.redo) > 0 {
			g.tool(b(154, h-55, 34, 34), "redo", "", "redo", "重做", false)
		}
	}
	g.wordAction(b(w-259, h-55, 74, 34), "shelf", "stars", "star", "收藏", "收藏的集合", false)
	tray := "暂存"
	if len(a.field.Tray) > 0 {
		tray = fmt.Sprintf("暂存 %d", len(a.field.Tray))
	}
	g.wordAction(b(w-180, h-55, 92, 34), "shelf", "tray", "tray", tray, "暂存的条目", false)
	g.tool(b(w-61, h-55, 34, 34), "view", "trash", "archive", "回收站", a.v.Page == "trash")
	if a.inCanvas() {
		g.wordAction(b(w-348, h-55, 77, 34), "deskOpen", a.subject(), "book-open", "书桌", "在书桌展开", false)
	}
	if (a.field.Source == "示例数据" || a.field.Source == "导入副本") && home {
		g.wordAction(b(w/2-54, h-55, 108, 34), "backup", "", "", a.field.Source, "管理工作区", false)
	}
}

func (a *state) placeName(v location) string {
	if v.Calendar != nil {
		return v.Calendar.date.Format("1 月 2 日") + " · 日历"
	}
	switch v.Page {
	case "field":
		return "原野"
	case "shelf":
		return "全部集合"
	case "stars":
		return "收藏"
	case "tray":
		return "暂存"
	case "day":
		return v.Day
	case "week":
		return "周期"
	case "search":
		return "搜索结果"
	case "entity":
		if e := a.field.entry(v.ID); e != nil {
			return e.Title
		}
	case "collection":
		if c := a.field.collection(v.ID); c != nil {
			return c.Title
		}
	}
	return ""
}

func (g painter) breadcrumbs(x, right, y float32) {
	a := g.a
	if len(a.history) > 0 {
		g.tool(b(x, y-17, 32, 34), "back", "", "left", "后退", false)
		x += 35
	}
	if len(a.work.forward) > 0 {
		g.tool(b(x, y-17, 32, 34), "forward", "", "right", "前进", false)
		x += 35
	}
	if len(a.history) > 0 && right-x >= 180 {
		prev := a.placeName(a.history[len(a.history)-1])
		if prev != "" {
			n := g.txt(prev, x+7, y-8, 13, gray.Mix(ink, g.hoverAmount("back", "")), s.Medium, min(194, (right-x)*.4), 1)
			g.hit(b(x, y-17, n+14, 34), "back", "", "返回"+prev)
			x += n + 16
			g.icon("right", x, y-6, 13, dim)
			x += 17
		}
	}
	g.txt(a.currentName(), x+6, y-8, 13, body, s.Medium, right-x-7, 1)
}

const (
	paperTabHeight = .34
	paperTabSlop   = 3
)

// A small, live edge of the page is the resting endpoint of the writing
// transition. Opening the document never depends on discovering this edge.
func (g painter) paperEdge(w float32) {
	a := g.a
	if w < 940 || a.size.Y < 520 || a.pane.W > 0 || a.scene != nil && a.scene.moving() {
		return
	}
	id := a.subject()
	label := "写作"
	if a.field.entry(id) == nil || a.directory() {
		label = "续写"
		if a.field.entry(a.work.lastWritten) == nil && len(a.field.Recent) == 0 {
			return
		}
	}
	t := g.hoverAmount("paper", "")
	h := roundPoint(paperTabHeight * a.size.Y)
	x := w - 42 - 27*t
	y := roundPoint((a.size.Y - h) / 2)
	r := b(x, y, ceilWidth(w*.34), h)
	fill := page.Mix(insetColor, .35+.65*t)
	g.Fill(r, fill, 12)
	g.Border(r, border, 1, 12)
	g.icon("feather", x+13, y+17, 16, body.Mix(ink, t))
	for i, d := range []float32{42, 23, 50, 39, 27, 54, 42, 54, 26, 50, 37, 59} {
		top := y + 60 + float32(i)*9
		if top > y+h-37 {
			break
		}
		if i >= 3 {
			top += 10
		}
		g.Line(x+14, top, x+d+14, top, 1.4, border.Mix(dim, t*.42))
	}
	g.right(label, b(x-42, y-32, w-x+28, 20), 12, gray.Mix(ink, t), s.Medium)
	g.hit(b(x-paperTabSlop, y-32, w-x+paperTabSlop, h+32), "paper", "", "打开书写页")
}

func ceilWidth(w float32) float32 { return float32(math.Ceil(float64(w))) }
