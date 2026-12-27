package main

import (
	"embed"
	"encoding/json"
	"math"

	"time"

	"github.com/Aumnertic/calx/field/artwork"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed symbols.json
var art embed.FS

type col = s.Color
type box = ui.Rect

var (
	hex        = s.Hex
	paper      = hex("#171716")
	white      = hex("#252423")
	ink        = hex("#d9d7cd")
	body       = hex("#c1bfb3")
	gray       = hex("#92918b")
	border     = hex("#343330")
	violet     = hex("#a19ec2")
	deep       = hex("#b2aed1")
	page       = hex("#1b1b19")
	insetColor = hex("#21201f")
	dim        = hex("#73726e")
	edge       = hex("#2c2c2a")
	black      = hex("#0c0c0b")
	colors     = map[string]col{"iris": violet, "blue": hex("#a9abb9"), "orange": hex("#bd9976"), "mint": hex("#90a89b"), "rose": hex("#bf97a4"), "sky": hex("#a19ec2"), "gray": gray, "purple": hex("#aba4bf")}
	glyphs     = map[string]*ui.SVG{}
)

func assets() {
	if len(glyphs) > 0 {
		return
	}
	content := func(name string) []byte {
		b, err := artwork.Files.ReadFile(name)
		if err != nil {
			panic(err)
		}
		return b
	}
	icons := map[string]string{}
	if err := json.Unmarshal(content("icons.json"), &icons); err != nil {
		panic(err)
	}
	extra, _ := art.ReadFile("symbols.json")
	if err := json.Unmarshal(extra, &icons); err != nil {
		panic(err)
	}
	icons["logo"] = string(content("aumn.svg"))
	for k, v := range icons {
		glyphs[k] = ui.MustParseSVG([]byte(v))
	}
}
func b(x, y, w, h float32) box       { return box{X: x, Y: y, W: w, H: h} }
func mid(r box) Pt                   { return Pt{r.X + r.W/2, r.Y + r.H/2} }
func around(m Pt, w, h float32) box  { return b(m.X-w/2, m.Y-h/2, w, h) }
func inset(r box, k float32) box     { return b(r.X+k, r.Y+k, r.W-2*k, r.H-2*k) }
func whiteTint(c col, f float32) col { return insetColor.Mix(c, f) }
func tone(e Entry) col {
	if c, ok := colors[e.Tone]; ok {
		return c
	}
	if c, ok := colors[kindTones[e.Kind]]; ok {
		return c
	}
	return violet
}

type fontKey struct {
	Face        string
	Label       string
	Size, Width float32
	Weight      s.Weight
	Lines       int
}
type painter struct {
	canvas
	a *state
}

func (g painter) shape(text string, size, width float32, w s.Weight, lines int) *ui.TextLayout {
	size = float32(math.Round(float64(size*2))) / 2
	k := fontKey{Label: text, Size: size, Width: float32(math.Round(float64(width))), Weight: w, Lines: lines}
	if shape := g.a.shapeCache[k]; shape != nil {
		return shape
	}
	if len(g.a.shapeCache) > 1450 {
		clear(g.a.shapeCache)
	}
	height := float32(1.27)
	if lines != 1 {
		height = 1.56
	}
	l := ui.ShapeText(text, s.Of(s.FontSize(size), s.LineHeight(height), s.FontWeight(w), s.MaxLines(lines)), max(1, k.Width))
	g.a.shapeCache[k] = l
	return l
}
func (g painter) txt(text string, x, y, size float32, c col, w s.Weight, width float32, lines int) float32 {
	if text == "" || size < 5 || width < 1 {
		return 0
	}
	l := g.shape(text, size, width, w, lines)
	g.Text(l, x, y, c)
	return l.Width
}
func (g painter) center(str string, r box, size float32, c col, w s.Weight) {
	l := g.shape(str, size, r.W, w, 1)
	g.Text(l, r.X+(r.W-l.Width)/2, r.Y+(r.H-l.Height)/2, c)
}
func (g painter) icon(name string, x, y, d float32, color col) {
	if ic := glyphs[name]; ic != nil {
		g.Icon(ic, b(x, y, d, d), color)
	}
}
func (g painter) hit(r box, cmd, id, hint string) {
	if c := g.a.clip; c.W > 0 {
		x, y := max(r.X, c.X), max(r.Y, c.Y)
		r = b(x, y, min(r.X+r.W, c.X+c.W)-x, min(r.Y+r.H, c.Y+c.H)-y)
		if r.W <= 0 || r.H <= 0 {
			return
		}
	}
	g.a.hits = append(g.a.hits, hit{r, cmd, id, hint})
}
func (g painter) sheet(r box, rad float32, color col) {
	g.Fill(r, color, rad)
	g.Border(r, edge, 1, rad)
}
func (g painter) dot(p Pt, d float32, c col) { g.Fill(around(p, d, d), c, d/2) }

func (g painter) over(cmd, id string) bool { return g.a.hover.cmd == cmd && g.a.hover.id == id }
func (g painter) right(t string, r box, sz float32, c col, w s.Weight) {
	l := g.shape(t, sz, r.W, w, 1)
	g.Text(l, r.X+r.W-l.Width, r.Y+(r.H-l.Height)/2, c)
}
func (g painter) tool(r box, cmd, id, ic, tip string, active bool) {
	fg := body
	hot := g.hoverAmount(cmd, id)
	if active {
		hot = 1
	}
	if hot > 0 {
		fg = fg.Mix(deep, hot)
		g.Fill(r, whiteTint(violet, .12).Alpha(hot), min(10, r.H/2))
	}
	pt := mid(r)
	d := min(18, r.H*.56)
	g.icon(ic, pt.X-d/2, pt.Y-d/2, d, fg)
	g.hit(r, cmd, id, tip)
}
func (g painter) button(r box, cmd, id, ic, title string, primary bool) {
	fg, bg := body, whiteTint(violet, .078)
	if primary {
		fg, bg = white, violet
	}
	if t := g.hoverAmount(cmd, id); t > 0 {
		bg = bg.Mix(violet, .16*t)
		if primary {
			bg = bg.Mix(deep, t)
		}
	}
	g.Fill(r, bg, min(12, r.H/2))
	text := r
	if ic != "" {
		tw := g.shape(title, 13, r.W-25, s.Medium, 1).Width
		g.icon(ic, r.X+(r.W-tw-22)/2, r.Y+r.H/2-8, 16, fg)
		text.X += 10

	}
	g.center(title, text, 13, fg, s.Medium)
	g.hit(r, cmd, id, "")
}
func (g painter) clipping(r box, rad float32, fn func()) {
	old := g.a.clip
	g.a.clip = r
	g.Clip(r, rad, fn)
	g.a.clip = old
}
func (g painter) notice() {
	a := g.a
	t := a.readErr
	x, y := a.size.X/2, a.size.Y-99
	switch {
	case t != "":
	case g.Now().Before(a.toastEnd):
		t = a.toast
		g.RepaintAfter(a.toastEnd.Sub(g.Now()))
	case a.hover.hint != "" && a.menu.cmd == "" && !a.holding:
		if d := g.Now().Sub(a.hoverAt); d < 480*time.Millisecond {
			g.RepaintAfter(480*time.Millisecond - d)
			return
		}
		r := a.hover.rect
		t = a.hover.hint
		x = mid(r).X
		y = r.Y - 40
		if y < 10 {
			y = r.Y + r.H + 6
		}
	default:
		return
	}
	w := min(a.size.X-20, g.shape(t, 12.5, 450, s.Medium, 1).Width+26)
	r := b(max(8, min(a.size.X-w-8, x-w/2)), y, w, 33)
	g.sheet(r, 9, white)
	g.center(t, r, 12.5, ink, s.Medium)
}
func (g painter) popup() {
	a := g.a
	m := a.menu
	type option struct{ cmd, id, ic, title string }
	var items []option
	if m.cmd == "rowMenu" {
		id := m.id
		if a.v.Page == "trash" {
			items = []option{{"restoreEntry", id, "undo", "还原条目"}}
		} else {
			items = []option{{"enter", id, "arrow-up-right", "进入"}, {"focus", id, "gather", "聚焦"}, {"deskOpen", id, "book-open", "放到书桌"}, {"textEdit", id, "file-pen-line", "打开书写页"}, {"edit", id, "file-text", "编辑文件"}, {"link", id, "link", "建立关联"}, {"stage", id, "tray", "暂存或取出"}, {"cloneEntry", id, "copy", "复制条目"}}
			if e := a.field.entry(id); e != nil {
				if canSchedule(e) {
					items = append(items, option{"planEntry", id, "calendar-days", "在日历中安排"})
				} else if e.Kind == "event" || e.Kind == "activity" {
					items = append(items, option{"planEntry", id, "calendar-days", "在日历中查看"})
				}
				switch e.Kind {
				case "todo", "goal":
					txt := "标记完成"
					if e.Status == "done" {
						txt = "重新打开"
					}
					items = append(items, option{"toggleDone", id, "circle-check", txt})
				case "track":
					txt := "暂停跟进"
					if e.Status == "paused" {
						txt = "恢复跟进"
					}
					items = append(items, option{"pause", id, "clock", txt})
				}
				if e.Kind != "activity" {
					items = append(items, option{"log", id, "activity", "记录进展"})
				}
			}
			if a.field.collection(a.work.contextCard) != nil {
				items = append(items, option{"removeMember", id, "minus", "从当前集合移除"})
			}
			if a.field.carryCount(id) > 0 {
				items = append(items, option{"carry", id, "history", "跨周记录"})
			}
			items = append(items, option{"exportEntry", id, "file-text", "导出文稿"})
			items = append(items, option{"archive", id, "archive", "移到回收站"})
		}
	} else if m.cmd == "new" {
		items = []option{{"add", "", "pen", "新建条目   ⌘ N"}, {"plan", "", "calendar-days", "新建日程"}, {"create", "", "folders", "新建集合   ⇧ ⌘ N"}, {"week", "", "write", a.period().name + "手记"}, {"deskOpen", "", "book-open", "书桌"}, {"sync", "", "inbox", "归档与恢复"}, {"compose", "", "feather", "整理成稿"}, {"templates", "", "files", "实体模板"}, {"backup", "", "help", "操作与备份"}}
	} else if c := a.field.collection(m.id); c != nil {
		star := "收藏集合"
		if c.Star {
			star = "取消收藏"
		}
		items = append(items, option{"addIn", c.ID, "plus", "在集合内新建"}, option{"compose", c.ID, "files", "整理成稿"}, option{"export", c.ID, "file-text", "导出集合"})
		items = append(items, option{"open", c.ID, "arrow-up-right", "单独打开"}, option{"star", c.ID, "star", star})
		if a.field.card(a.v.Page, c.ID) != nil {
			items = append(items, option{"custom", c.ID, "sliders-horizontal", "这张卡的显示方式"})
		}
		items = append(items, option{"collectionFile", c.ID, "file-text", "编辑集合文件"}, option{"create", c.ID, "edit", "可视化调整规则"})
		for _, v := range []string{"field", "week"} {
			n := map[string]string{"field": "原野", "week": "本周"}[v]
			t, ic := "添加到"+n, "plus"
			if a.field.card(v, c.ID) != nil {
				t, ic = "从"+n+"移除", "minus"
			}
			items = append(items, option{"assign", v + "/" + c.ID, ic, t})
		}
	}
	if c := a.field.collection(m.id); c != nil && m.cmd == "menu" && customCollection(c.ID) {
		items = append(items, option{"deleteCollection", c.ID, "minus", "移除集合"})
	}
	if len(items) == 0 {
		return
	}
	g.hit(b(0, 0, a.size.X, a.size.Y), "block", "", "")
	w := float32(202)
	step := min(37, (a.size.Y-35)/float32(len(items)))
	h := step*float32(len(items)) + 14
	x := max(9, min(a.size.X-w-9, m.rect.X+m.rect.W-w))
	if m.cmd == "rowMenu" {
		x = min(a.size.X-w-9, m.rect.X)
	}
	y := m.rect.Y + m.rect.H + 5
	if y+h > a.size.Y-12 {
		y = max(8, m.rect.Y-h-6)
	}
	r := b(x, y, w, h)
	g.Shadow(r, 15, 0, 8, 32, 0, black.Alpha(.44))
	g.sheet(r, 15, white)
	for i, it := range items {
		row := b(x+6, y+7+step*float32(i), w-12, step)
		if g.over(it.cmd, it.id) {
			g.Fill(row, paper, 9)
		}
		g.icon(it.ic, row.X+10, row.Y+10, 16, body)
		g.txt(it.title, row.X+38, row.Y+9, 13.5, ink, s.Regular, row.W-44, 1)
		g.hit(row, it.cmd, it.id, "")
	}
}
