package main

import (
	"cmp"
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
)

type tile struct {
	trail *trailCell
	block
	rect  box
	limit int
	step  float32
	// node and parent identify the visible subject of a canvas card.
	node, parent, relation string
}

func (a *state) tile(c block, w float32) tile {
	t := tile{block: c, rect: b(0, 0, w, 0)}
	compact := a.size.Y < 810 && a.size.X > 750
	step := float32(40)
	limit := 5
	switch c.Projection {
	case "进度", "本周次数":
		step = 39
	case "摘要":
		step = 55
		limit = 4
	case "动态":
		step = 56
		limit = 4
	case "简洁":
		step = 39
		limit = 4
		if c.ID == "ideas" {
			limit = 3
		}
	}
	if compact {
		step -= 4
	}
	if a.size.Y < 796 && a.size.X >= 750 && c.Projection == "动态" {
		limit = 3
	}
	if a.size.Y >= 810 && a.size.Y < 850 && a.size.X >= 750 {
		step -= 2
	}
	if c.Special == "relation" && a.v.Page == "focus" {
		step = min(51, step)
	}
	if c.Special == "compare" {
		step = 100
	}
	if c.Special == "matches" {
		step = 39
	}
	if a.field.Settings.Compact {
		step = max(31, step-6)
	}
	if c.Full || a.listed() {
		limit = len(c.IDs)
	}
	t.step = step
	t.limit = min(limit, len(c.IDs))
	t.rect.H = 54 + float32(t.limit)*step
	if t.limit == 0 {
		t.rect.H += 48
	}
	if len(c.IDs) > t.limit {
		t.rect.H += 34
	}
	if c.Special == "calendar" {
		t.rect.H = 259
		if a.period().unit == "year" {
			t.rect.H = 210
		}
	}
	if c.Special == "journal" {
		t.rect.H = 232
	}
	if c.Special == "center" {
		t.rect.H = 263
	}
	if c.ID == "rel-活动流" && a.v.Fold {
		t.rect.H = 48
		t.limit = 0
	}
	return t
}

func (g painter) scrollbar(r box, off, extent float32) {
	h := max(27, r.H*r.H/(r.H+extent))
	g.Fill(b(r.X+r.W-9, r.Y+(r.H-h)*off/extent, 4, h), ink.Alpha(.17), 2)
}
func (g painter) emptyState(r box) {
	a := g.a
	text := "还没有条目"
	btn, cmd, id := "新建条目", "add", ""
	switch a.v.Page {
	case "entity":
		text = "还没有关联，试着把两条记录连起来"
		btn, cmd, id = "建立关联", "link", a.v.ID
	case "stars":
		text = "打开集合菜单，就可以把它收藏在这里"
		btn, cmd, id = "浏览集合", "view", "shelf"
	case "search":
		text = "没有匹配的集合或条目"
		btn, cmd = "换个关键词", "search"
	case "field":
		text = "原野里还没有集合"
		btn, cmd, id = "浏览集合", "view", "shelf"
	}
	m := Pt{r.X + r.W/2, r.Y + min(158, r.H/2)}
	panel := around(m, min(355, r.W-26), 180)
	g.sheet(panel, 20, white.Alpha(.91))
	g.icon("folders", m.X-15, m.Y-60, 30, violet)
	g.center(text, b(panel.X, m.Y-22, panel.W, 32), 14, body, s.Medium)
	g.button(b(m.X-56, m.Y+29, 112, 34), cmd, id, "", btn, true)
}
func entryIcon(e Entry) string {
	if glyphs[e.Icon] != nil {
		return e.Icon
	}
	return kindIcons[e.Kind]
}
func (g painter) entityRow(t tile, r box, e Entry, i int) {
	a := g.a
	x, y, w := r.X+12, r.Y+r.H/2, r.W-24
	c := gray
	hover := g.hoverAmount("row", e.ID)
	selected := a.v.Selected == e.ID || a.queryChosen(e.ID) || a.work.chosen == e.ID || slices.Contains(a.work.picked, e.ID)
	if selected {
		g.Fill(r, whiteTint(violet, .135), 7)
	} else if hover > 0 {
		g.Fill(r, white.Alpha(hover), 8)
	}
	g.hit(r, "row", e.ID, "")
	glyph := entryIcon(e)
	right := x + w
	sub := ""
	meta := ""
	textX := x + 29
	if t.Special == "compare" {
		g.icon(glyph, x+1, r.Y+14, 17, c)
		g.txt(e.Title, textX, r.Y+12, 14, ink, s.Semibold, w-68, 1)
		g.tool(b(right-24, r.Y+7, 28, 28), "pin", e.ID, "pin", "取消固定", true)
		g.txt(cmp.Or(e.Note, e.Next, names[e.Kind]), x, r.Y+38, 13, body, s.Regular, w-5, 3)
		return
	}
	if t.Projection == "动态" {
		// One rail per timeline, never a wire between neighboring groups.
		if i > 0 {
			g.Line(x+6, r.Y, x+6, y-8, 1.3, border)
		}
		if i+1 < t.limit {
			g.Line(x+6, y-8, x+6, r.Y+r.H, 1.3, border)
		}
		g.dot(Pt{x + 6, y - 8}, 12, whiteTint(c, .17))
		g.dot(Pt{x + 6, y - 8}, 7, c)
		textX = x + 24
		sub = cmp.Or(a.field.context(e.ID), e.Source, names[e.Kind])
		meta = relative(e.At, a.today)
		if len(e.At) >= 16 && meta == "今天" {
			meta = e.At[11:16]
		}
	} else {
		if e.Kind == "idea" && t.ID == "ideas" {
			glyph = "feather"
			c = gray
		}
		g.icon(glyph, x+1, y-8.5, 17, c)
		switch t.Projection {
		case "摘要":
			sub = cmp.Or(e.Next, e.Note, a.field.context(e.ID), names[e.Kind])

			if t.ID == "check" {
				sub = cmp.Or(a.field.reason(e, a.today), sub)
			}
		case "进度":
			meta = relative(a.field.stamp(e), a.today)
			if e.Status == "paused" {
				meta = "暂停"
			}
		case "本周次数":
			meta = fmt.Sprintf("%d 次活动", a.field.activityCount(e.ID, a.v.Week))
		default:
			if t.Special == "relation" || t.Special == "results" {
				meta = names[e.Kind]
			} else if e.Kind == "event" && len(e.At) >= 16 {
				meta = parseDay(e.At).Format("1/2") + "  " + e.At[11:16]
			} else {
				meta = relative(e.At, a.today)
			}
		}
	}
	if t.Special == "trash" {
		g.button(b(right-50, y-13, 50, 26), "restoreEntry", e.ID, "", "还原", false)
		right -= 62
		meta = ""
	} else if t.Special == "relation" && t.Title == "待确认" {
		btn := b(right-50, y-13, 52, 26)
		g.button(btn, "proposal", e.ID, "", "审核", false)
		meta = ""
		right -= 61
	} else if a.origin != nil || t.Special == "tray" {
		ic, cmd, tip := "pin", "pin", "固定在这次探索中"
		has := slices.Contains(a.pins, e.ID)
		if t.Special == "tray" {
			ic, cmd, tip = "minus", "stage", "取出"
			has = false
		}
		g.tool(b(right-23, y-14, 28, 28), cmd, e.ID, ic, tip, has)
		right -= 31
		if r.W < 347 {
			meta = ""
		}
	} else if slices.Contains(a.field.Tray, e.ID) {
		g.icon("mark", right-13, y-7, 14, violet)
		right -= 21
	}
	first := y - 9
	if sub != "" {
		first = y - 19
	}
	subRight := right
	if meta != "" {
		m := g.shape(meta, 12, 84, s.Regular, 1).Width
		g.right(meta, b(right-m-2, first-1, m+2, 21), 12, gray, s.Regular)
		right -= m + 10
	}
	if t.Projection == "进度" && e.Progress != "" && w > 207 {
		tw := g.shape(e.Progress, 11.5, 74, s.Medium, 1).Width + 14
		if right-tw-textX > 94 {
			q := b(right-tw-3, y-10.5, tw, 21)
			g.Fill(q, whiteTint(c, .083), 6)
			g.center(e.Progress, q, 11.5, c, s.Medium)
			right -= tw + 13
		}
	}
	fg := ink
	if selected {
		fg = deep
	}
	sz := float32(14)
	if t.Projection == "进度" {
		sz = 14.5
	}
	g.txt(e.Title, textX, first, sz, fg, s.Medium, max(20, right-textX), 1)
	if sub != "" {
		g.txt(sub, textX, y+4, 12.5, gray, s.Regular, subRight-textX, 1)
	}
}
