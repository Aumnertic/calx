package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"slices"
)

func (g painter) tool(r box, cmd, id, ic, hint string, active bool) {
	a := g.a
	c := body
	if active {
		g.Fill(r, whiteTint(violet, .13), 9)
		c = deep
	} else if a.hover.cmd == cmd && a.hover.id == id {
		g.Fill(r, hex("#F1F2F7"), 9)
		c = ink
	}
	size := min(19, r.H*.51)
	if cmd == "add" {
		g.Fill(r, violet, 10)
		c = white
	}
	g.icon(ic, r.X+(r.W-size)/2, r.Y+(r.H-size)/2, size, c)
	g.hit(r, cmd, id, hint)
}
func (g painter) option(r box, cmd, id, ic, text string, active bool) {
	c := body
	if active {
		c = deep
		g.Fill(r, whiteTint(violet, .12), 8)
	} else if g.a.hover.cmd == cmd {
		g.Fill(r, paper, 8)
	}
	g.icon(ic, r.X+8, r.Y+(r.H-15)/2, 15, c)
	g.txt(text, r.X+29, r.Y+(r.H-16)/2, 12.5, c, s.Medium, r.W-33, 1)
	g.hit(r, cmd, id, "")
}
func (g painter) options(n Node, r box) {
	if r.X+r.W < 0 || r.Y+r.H < 0 || r.X > g.a.size.X || r.Y > g.a.size.Y {
		return
	}
	a := g.a
	y := r.Y - 54
	if y < 80 {
		y = r.Y + r.H + 10
	}
	y = max(83, min(a.size.Y-155, y))
	width := float32(242)
	if n.ID == hub {
		width = 120
	}
	if n.Reason != "" && a.size.X > 390 {
		width += 95
	}
	x := min(a.size.X-width-10, max(10, mid(r).X-width/2))
	g.sheet(b(x, y, width, 44), 13, white)
	if n.ID == hub {
		g.option(b(x+5, y+5, 110, 34), "week", "", "edit", "展望与周报", false)
		return
	}
	id := n.ID
	g.option(b(x+5, y+5, 76, 34), "expand", id, "gather", "聚焦", false)
	g.option(b(x+81, y+5, 76, 34), "edit", id, "edit", "编辑", false)
	label := "暂存"
	has := slices.Contains(a.field.Tray, id)
	if has {
		label = "取出"
	}
	g.option(b(x+157, y+5, 80, 34), "stage", id, "tray", label, has)
	if width > 242 {
		g.option(b(x+237, y+5, 94, 34), "later", id, "clock", "下周看", false)
	}
}
func (g painter) controls() {
	a := g.a
	w, h := a.size.X, a.size.Y
	narrow := w < 790
	lens := a.view.Lens
	home := lens.Mode == ""
	top := float32(24)
	if narrow {
		top = 14
	}
	if !narrow {
		c := b(26, top, 218, 42)
		g.icon("logo", c.X, c.Y+5, 31, violet)
		g.txt("calx", c.X+40, c.Y+8, 20, ink, s.Bold, 68, 1)
		g.txt("Field", c.X+99, c.Y+8, 20, violet, s.Semibold, 62, 1)
		g.icon("down", c.X+151, c.Y+14, 14, gray)
		g.hit(c, "help", "", "画布设置与操作指南")
	} else {
		g.sheet(b(12, top, 40, 40), 14, white)
		g.icon("logo", 20, top+8, 24, violet)
		g.hit(b(12, top, 40, 40), "help", "", "操作指南")
	}
	width := float32(282)
	if narrow {
		width = min(w-127, 250)
	}
	x := w/2 - width/2
	topbar := b(x, top, width, 43)
	g.sheet(topbar, 21.5, white)
	if home {
		g.tool(b(x+6, top+6, 31, 31), "prev", "", "left", "上一周", false)
		g.tool(b(x+width-37, top+6, 31, 31), "next", "", "right", "下一周", false)
		_, week := a.week.ISOWeek()
		label := fmt.Sprintf("W%02d    ·    %s", week, weekRange(a.week))
		if width < 234 {
			label = weekRange(a.week)
		}
		g.center(label, b(x+37, top, width-74, 43), 13.5, ink, s.Semibold)
		g.hit(b(x+37, top, width-74, 43), "today", "", "回到本周")
	} else {
		g.tool(b(x+6, top+6, 31, 31), "back", "", "back", "回到上个视角", false)
		g.center(a.summary(), b(x+37, top, width-74, 43), 14, ink, s.Semibold)
		if lens.Mode == "focus" {
			g.hit(b(x+37, top, width-74, 43), "locate", "", "定位到原卡片")
		}
		g.tool(b(x+width-37, top+6, 31, 31), "home", "", "close", "退出聚焦", false)
		if count := a.pages(); count > 1 {
			y := top + 50
			g.sheet(b(w/2-53, y, 106, 29), 14, white)
			g.center(fmt.Sprintf("%d / %d    下一组", lens.Page+1, count), b(w/2-53, y, 106, 29), 12, deep, s.Medium)
			g.hit(b(w/2-53, y, 106, 29), "pages", "", "")
		}
	}
	if narrow {
		g.sheet(b(w-52, top, 40, 40), 14, white)
		g.tool(b(w-49, top+3, 34, 34), "search", "", "search", "搜索", false)
	} else {
		g.sheet(b(w-231, top, 143, 42), 20, white)
		g.icon("search", w-215, top+12, 17, body)
		g.txt("搜索", w-190, top+12, 13.5, body, s.Regular, 57, 1)
		g.center(" / ", b(w-122, top+9, 20, 24), 14, gray, s.Regular)
		g.hit(b(w-231, top, 143, 42), "search", "", "搜索全部记录")
		g.sheet(b(w-74, top, 44, 42), 21, white)
		g.tool(b(w-70, top+3, 36, 36), "help", "", "help", "快捷键与数据", false)
	}
	bottom := h - 78
	width = 348
	if narrow {
		width = min(306, w-16)
		bottom = h - 62
	}
	x = w/2 - width/2
	g.sheet(b(x, bottom, width, 54), 20, white)
	step := (width - 16) / 8
	tools := []struct {
		cmd, icon, hint string
		active          bool
	}{
		{"pick", "cursor", "选择  V", !a.hand && !a.connecting},
		{"hand", "move", "平移  H / 空格", a.hand || a.space},
		{"connect", "relation", "连接两张卡片  L", a.connecting},
		{"add", "add", "记下想法  N", false},
		{"tray", "tray", "暂存  T", lens.Mode == "tray"},
		{"undo", "undo", "撤销  ⌘ Z", false},
		{"redo", "redo", "重做  ⇧ ⌘ Z", false},
		{"home", "reset", "回到中心  0", false},
	}
	for i, btt := range tools {
		left := x + 8 + step*float32(i)
		g.tool(b(left+2, bottom+8, step-4, 38), btt.cmd, "", btt.icon, btt.hint, btt.active || (btt.cmd == "tray" && a.drag.moving && a.drag.drag))
		if btt.cmd == "tray" && len(a.field.Tray) > 0 {
			badge := b(left+step-16, bottom+3, 19, 16)
			g.Fill(badge, violet, 8)
			g.center(fmt.Sprint(len(a.field.Tray)), badge, 10, white, s.Semibold)
		}
	}
	// The camera dock stays within reach even when every sheet is offscreen.
	dock := b(w-197, h-70, 170, 41)
	if narrow {
		dock = b(w-176, h-112, 164, 38)
	}
	g.sheet(dock, 20, white)
	g.tool(b(dock.X+4, dock.Y+4, 31, 31), "less", "", "minus", "缩小", false)
	g.center(fmt.Sprintf("%d%%", int(a.view.Cam.Zoom*100+.5)), b(dock.X+37, dock.Y, 50, dock.H), 13, ink, s.Semibold)
	g.hit(b(dock.X+37, dock.Y, 50, dock.H), "one", "", "原始比例")
	g.tool(b(dock.X+87, dock.Y+4, 31, 31), "more", "", "add", "放大", false)
	g.Line(dock.X+122, dock.Y+11, dock.X+122, dock.Y+29, 1, border)
	g.tool(b(dock.X+127, dock.Y+4, 31, 31), "fit", "", "fit", "适应全部  F", false)
	n := a.waitingCount
	rev := b(28, h-70, 152, 41)
	if narrow {
		rev = b(12, h-112, min(w-195, 143), 38)
	}
	g.sheet(rev, 20, white)
	g.icon("bell", rev.X+14, rev.Y+rev.H/2-9, 18, violet)
	g.txt("需要回看", rev.X+40, rev.Y+rev.H/2-9, 13.5, body, s.Medium, 60, 1)
	badge := b(rev.X+rev.W-38, rev.Y+rev.H/2-11, 25, 22)
	g.Fill(badge, whiteTint(violet, .11), 10)
	g.center(fmt.Sprint(n), badge, 12, deep, s.Semibold)
	g.hit(rev, "review", "", "回看已搁置的主线")
	if !narrow {
		text := a.field.Source + "   ·   本地"
		if w > 1000 {
			g.txt(text, 198, h-59, 12, gray, s.Regular, 152, 1)
		}
	}
	message := ""
	if a.connecting {
		message = "点选两张卡片，或从一张拖到另一张"
		if a.wireFrom != "" {
			message = "选择第二张卡片    ·    Esc 取消"
		}
	}
	if a.hand {
		message = "拖动画布   ·   V 返回选择模式"
	}
	if !home && len(a.scene.Nodes) == 1 && lens.Mode == "tray" {
		message = "选中卡片后按 T 暂存，可一起写进周报"
	}
	if g.Now().Before(a.toastEnd) {
		message = a.toast
		g.RepaintAfter(a.toastEnd.Sub(g.Now()))
	}
	if a.readErr != "" {
		message = a.readErr
	}
	if message != "" {
		g.tip(message, w/2, bottom-44)
	} else if a.hover.hint != "" && !a.drag.active {
		r := a.hover.rect
		y := r.Y - 39
		if r.Y < 80 {
			y = r.Y + r.H + 8
		}
		g.tip(a.hover.hint, mid(r).X, y)
	}
}
func (g painter) tip(msg string, x, y float32) {
	w := min(g.a.size.X-20, g.shape(msg, 12.5, 480, s.Medium, 1).Width+26)
	r := b(max(8, min(g.a.size.X-w-8, x-w/2)), y, w, 32)
	g.Fill(r, ink, 11)
	g.center(msg, r, 12.5, white, s.Medium)
}
