package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
)

func (g painter) card(t tile, r box) {
	a := g.a
	if t.trail != nil {
		g.trailTile(t, r)
		return
	}
	switch t.Special {
	case "group", "groupRoot":
		g.groupTile(t, r)
		return
	case "entityRoot", "member", "branchEmpty", "stream":
		g.branchTile(t, r)
		return
	}
	if t.Special == "center" {
		g.focusCenter(r)
		return
	}
	if t.Special == "calendar" {
		g.periodHeatmap(r)
		return
	}
	if t.Special == "journal" {
		g.journal(r)
		return
	}
	real := t.Special == ""
	accent := body
	if a.queryCollectionChosen(t.ID) {
		accent = deep
	}
	if !a.listed() {
		g.sheet(r, 12, page)
		if a.work.dragRow && inside(r, a.last) && real {
			g.Border(r, violet, 1.3, 12)
		}
	} else {
		g.Line(r.X+8, r.Y+1, r.X+r.W-8, r.Y+1, 1, edge)
	}
	g.hit(r, "block", "", "")
	x, y, w := r.X, r.Y, r.W
	title := t.Title
	if (t.ID == "events" || t.ID == "weeklog") && !a.v.Week.Equal(monday(a.today)) {
		title = strings.Replace(title, "本周", "该周", 1)
	}
	head := b(x+6, y+5, w-12, 34)
	if real && g.over("open", t.ID) || a.queryCollectionChosen(t.ID) {
		g.Fill(head, white, 8)
	}
	if a.work.chosen == t.ID {
		g.Border(head, violet, 1, 8)
	}
	glyph := cmp.Or(t.Icon, "folder")
	g.icon(glyph, x+14, y+14, 16, accent)
	g.txt(title, x+38, y+12, 15, accent, s.Semibold, max(40, w-143), 1)
	if real {
		if a.v.Page != "collection" {
			hint := "单击打开"
			if a.field.card(a.v.Page, t.ID) != nil {
				hint = "打开集合 · 拖动标题交换位置"
			}
			g.hit(b(x+7, y+5, w-79, 35), "open", t.ID, hint)
		}
		if a.v.Page == "shelf" || a.v.Page == "stars" || g.over("star", t.ID) {
			g.tool(b(x+w-65, y+8, 28, 28), "star", t.ID, "star", "收藏集合", a.field.collection(t.ID).Star)
		}
		g.tool(b(x+w-35, y+7, 29, 29), "menu", t.ID, "more", "集合设置", false)
		g.right(fmt.Sprint(len(t.IDs)), b(x+w-106, y+8, 39, 29), 12, gray, s.Regular)
	} else {
		g.right(fmt.Sprint(len(t.IDs)), b(x+w-84, y+6, 42, 30), 12, gray, s.Medium)
		if t.Special == "tray" {
			g.tool(b(x+w-35, y+6, 30, 30), "week", "", "write", "写周报", false)
		}
	}
	if t.ID == "rel-活动流" {
		c := "chevron-up"
		if a.v.Fold {
			c = "down"
		}
		g.icon(c, x+w-30, y+13, 16, gray)
		g.hit(head, "fold", "", "收起或展开活动流")
		if a.v.Fold {
			return
		}
	}
	y += 45
	if len(t.IDs) == 0 {
		msg := "暂无匹配条目"
		if t.Special == "tray" {
			msg = "拖入条目或按 T 暂存"
		}
		if real {
			msg = "＋  新建条目"
			g.hit(b(x+6, y, w-12, 43), "addIn", t.ID, "加入这个集合")
		}
		g.txt(msg, x+16, y+12, 13, gray, s.Regular, w-32, 1)
		return
	}
	for i, id := range t.IDs[:t.limit] {
		rr := b(x+6, y+float32(i)*t.step, w-12, t.step)

		if rr.Y+rr.H < a.clip.Y || rr.Y > a.clip.Y+a.clip.H {
			continue
		}
		if t.Special == "matches" {
			if c := a.field.collection(id); c != nil {
				if g.over("open", id) || a.queryCollectionChosen(id) {
					g.Fill(rr, white, 8)
				}
				g.icon(c.Icon, rr.X+10, mid(rr).Y-8, 16, gray)
				g.txt(c.Title, rr.X+35, mid(rr).Y-9, 14, ink, s.Medium, rr.W-70, 1)
				g.icon("right", rr.X+rr.W-24, mid(rr).Y-7, 14, gray)
				g.hit(rr, "open", id, "")
			}
			continue
		}
		e := a.field.entry(id)
		if e == nil {
			continue
		}
		if (t.Projection == "进度" || t.Projection == "本周次数") && e.Kind == "track" && r.W > 253 && a.origin == nil && t.Special != "tray" {
			g.trackLine(*e, rr, t.Projection == "本周次数")
		} else {
			g.entityRow(t, rr, *e, i)
		}
		if len(a.work.picked) > 0 && slices.Contains(a.work.picked, id) {
			g.dot(Pt{rr.X + 3, mid(rr).Y}, 5, violet)
		}
	}
	if t.limit < len(t.IDs) {
		more := b(x+7, r.Y+r.H-38, w-14, 31)
		if g.over("open", t.ID) {
			g.Fill(more, white, 7)
		}
		g.icon("down", x+15, mid(more).Y-7, 14, gray)
		g.txt(fmt.Sprintf("另外 %d 条", len(t.IDs)-t.limit), x+36, mid(more).Y-8, 12.5, gray, s.Regular, w-72, 1)
		g.hit(more, "open", t.ID, "打开完整集合")
	}
}

// Each cell represents one calendar day. Empty cells remain empty, including
// future dates. A day's marks count unique linked activities, never edits.
func (g painter) trackLine(e Entry, r box, count bool) {
	a := g.a
	fg := body
	if a.v.Selected == e.ID || a.work.chosen == e.ID || a.queryChosen(e.ID) || slices.Contains(a.work.picked, e.ID) {
		g.Fill(r, whiteTint(violet, .14), 7)
		fg = ink
	} else if t := g.hoverAmount("row", e.ID); t > 0 {
		g.Fill(r, white.Alpha(t), 7)
		fg = body.Mix(ink, t)
	}
	x, y := r.X+9, mid(r).Y
	g.hit(r, "row", e.ID, "")
	ids := a.field.activities(e.ID)
	var days [7]int
	sum := 0
	for _, id := range ids {
		d := daysBetween(a.v.Week, parseDay(a.field.entry(id).At))
		if d >= 0 && d < 7 {
			days[d]++
			sum++
		}
	}
	end := r.X + r.W - 9
	titleEnd := end - 88
	if r.W > 280 {
		titleEnd -= 58
	}
	g.txt(e.Title, x+2, y-9, 14, fg, s.Regular, max(72, titleEnd-x+4), 1)
	if r.W > 280 {
		text := e.Progress
		if text == "" && len(ids) > 0 {
			text = relative(a.field.entry(ids[0]).At, a.today)
		}
		if count {
			text = fmt.Sprintf("%d 次", sum)
		}
		if e.Status == "paused" {
			text = "已暂停"
		}
		g.right(text, b(end-155, y-11, 61, 22), 11.5, gray, s.Regular)
	}
	for i, n := range days {
		dx := end - 80 + float32(i)*12
		rect := b(dx, y-4, 8, 8)
		c := border
		if n > 0 {
			c = violet.Mix(ink, min(1, float32(n-1)*.25))
		}
		when := a.v.Week.AddDate(0, 0, i)
		g.Fill(rect, c, 2.5)
		if day(when) == day(a.today) {
			g.Border(inset(rect, -1.5), gray, .8, 3)
		}
		hint := fmt.Sprintf("%s   ·   %d 次活动", when.Format("1 月 2 日"), n)
		if n == 0 && day(when) <= day(a.today) {
			hint = when.Format("1 月 2 日") + " · 记下活动"
		}
		if n > 0 || day(when) <= day(a.today) {
			g.hit(inset(rect, -1.8), "day", day(when)+"/"+e.ID, hint)
		}
	}
}

func (g painter) journal(r box) {
	a := g.a
	key := a.period().key()
	j := a.field.Board.Periods[key]
	_, n := a.v.Week.ISOWeek()
	tag := fmt.Sprintf("W%02d", n)
	if a.period().unit != "week" {
		tag = a.period().start.Format("2006.01")
		if a.period().unit == "year" {
			tag = a.period().start.Format("2006")
		}
	}
	g.sheet(r, 12, page)
	g.hit(r, "week", "", "展望与"+a.period().name+"报")
	x, y := r.X+17, r.Y+16
	g.icon("notebook-pen", x, y, 17, body)
	g.txt(a.period().name+"手记", x+25, y-1, 15, ink, s.Semibold, 90, 1)
	g.right(tag, b(r.X+r.W-74, y-3, 55, 24), 13, violet, s.Medium)
	g.txt("展望", x, y+38, 12, gray, s.Medium, r.W-34, 1)
	g.txt(cmp.Or(j.Outlook, "写下本"+a.period().name+"的方向…"), x, y+60, 14, body, s.Regular, r.W-34, 3)
	g.Line(x, y+134, r.X+r.W-17, y+134, 1, edge)
	g.txt(cmp.Or(j.Reflection, "写"+a.period().name+"报"), x, y+150, 13, gray, s.Regular, r.W-65, 2)
	g.tool(b(r.X+r.W-43, r.Y+r.H-43, 30, 30), "week", "", "write", "编辑手记", false)
}

func (g painter) flyout() {
	a := g.a
	mode := a.work.flyout
	w, h := a.size.X, a.size.Y
	if a.pane.W > 0 && w >= 800 {
		w -= a.pane.W + 12
	}
	title := "收藏"
	items := []string{}
	if mode == "stars" {
		for _, c := range a.field.Collections {
			if c.Star {
				items = append(items, c.ID)
			}
		}
	} else {
		title = "暂存"
		items = a.field.Tray
	}
	ww := min(w-22, 285)
	height := min(h-110, float32(max(1, min(7, len(items))))*42+66)
	x := w - ww + 6
	if mode == "stars" {
		x = -6
	}
	r := b(x, h-height-62, ww, height)
	a.work.flyBox = r
	g.Shadow(r, 13, 0, 10, 22, 0, black.Alpha(.36))
	g.sheet(r, 13, white)
	g.hit(r, "block", "", "")
	g.txt(title, x+24, r.Y+17, 15, ink, s.Semibold, 74, 1)
	g.txt(fmt.Sprint(len(items)), x+75, r.Y+19, 12, gray, s.Medium, 50, 1)
	g.tool(b(x+ww-50, r.Y+11, 30, 30), "view", mode, "arrow-up-right", "全部打开", false)
	if len(items) == 0 {
		g.txt("从原野拖到这里", x+24, r.Y+63, 13, gray, s.Regular, ww-41, 1)
		return
	}
	offset := max(0, min(len(items)-1, a.work.flyOffset))
	nr := min(int((height-56)/42), len(items)-offset)
	for i, id := range items[offset : offset+nr] {
		y := r.Y + 52 + 42*float32(i)
		cmd, label, icon, toggle := "row", "", "pen", "stage"
		if mode == "stars" {
			if c := a.field.collection(id); c != nil {
				cmd, label, icon, toggle = "open", c.Title, c.Icon, "star"
			}
		} else if e := a.field.entry(id); e != nil {
			label, icon = e.Title, entryIcon(*e)
		}
		g.icon(icon, x+22, y+9, 15, body)
		g.txt(label, x+47, y+7, 14, body, s.Medium, ww-104, 1)
		g.hit(b(x+12, y, ww-66, 36), cmd, id, "")
		g.tool(b(x+ww-47, y, 29, 29), toggle, id, "close", "移除", false)
	}
}
func (g painter) dragPreview() {
	a := g.a
	if !a.work.dragRow && !a.sortable {
		return
	}
	if a.work.dragRow {
		g.dropChoices()
	}
	t := ""
	if a.sortable {
		if c := a.field.collection(a.press.id); c != nil {
			t = c.Title
		}
	} else if e := a.field.entry(a.press.id); e != nil {
		t = e.Title
	}
	if len(a.work.picked) > 1 {
		t = fmt.Sprintf("%d 项", len(a.work.picked))
	}
	rect := b(a.last.X-70, a.last.Y-40, 184, 34)
	g.sheet(rect, 8, white)
	g.txt(t, rect.X+11, rect.Y+9, 13, ink, s.Medium, rect.W-22, 1)
}
