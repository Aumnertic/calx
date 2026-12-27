package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image"
	"math"
	"slices"
	"strings"
	"time"
)

//go:embed artwork/*.webp artwork/*.svg artwork/icons.json
var art embed.FS

type col = s.Color
type box = ui.Rect

var (
	hex    = s.Hex
	paper  = hex("#F7F8FB")
	white  = hex("#FFFFFF")
	ink    = hex("#242838")
	body   = hex("#52596D")
	gray   = hex("#72798E")
	border = hex("#E2E5EE")
	violet = hex("#6062D8")
	deep   = hex("#494ABA")
	colors = map[string]col{"iris": violet, "blue": hex("#3980D4"), "orange": hex("#C47A30"), "purple": hex("#965CD0"), "mint": hex("#188B75"), "rose": hex("#C86283"), "sky": hex("#258CAF"), "gray": gray}
	glyphs = map[string]*ui.SVG{}
	lake   *ui.Bitmap
)

func assets() {
	if lake != nil {
		return
	}
	content := func(name string) []byte {
		b, err := art.ReadFile("artwork/" + name)
		if err != nil {
			panic(err)
		}
		return b
	}
	icons := map[string]string{}
	if err := json.Unmarshal(content("icons.json"), &icons); err != nil {
		panic(err)
	}
	icons["logo"] = string(content("aumn.svg"))
	for k, v := range icons {
		glyphs[k] = ui.MustParseSVG([]byte(v))
	}
	im, _, err := image.Decode(bytes.NewReader(content("lake.webp")))
	if err != nil {
		panic(err)
	}
	lake = ui.NewBitmap(im)
}
func b(x, y, w, h float32) box       { return box{X: x, Y: y, W: w, H: h} }
func mid(r box) Pt                   { return Pt{r.X + r.W/2, r.Y + r.H/2} }
func around(m Pt, w, h float32) box  { return b(m.X-w/2, m.Y-h/2, w, h) }
func inset(r box, k float32) box     { return b(r.X+k, r.Y+k, r.W-2*k, r.H-2*k) }
func whiteTint(c col, f float32) col { return white.Mix(c, f) }
func tone(e Entry) col {
	if c, ok := colors[e.Tone]; ok {
		return c
	}
	if e.Kind == "idea" {
		return colors["orange"]
	}
	return violet
}

type fontKey struct {
	Label       string
	Size, Width float32
	Weight      s.Weight
	Lines       int
}
type painter struct {
	*ui.Painter
	a *state
}

func (g painter) shape(text string, size, width float32, w s.Weight, lines int) *ui.TextLayout {
	size = float32(math.Round(float64(size*2))) / 2
	k := fontKey{text, size, float32(math.Round(float64(width))), w, lines}
	if shape := g.a.shapeCache[k]; shape != nil {
		return shape
	}
	if len(g.a.shapeCache) > 1450 {
		clear(g.a.shapeCache)
	}
	height := float32(1.27)
	if lines > 1 {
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
	g.a.hits = append(g.a.hits, hit{r, cmd, id, hint})
}
func (g painter) sheet(r box, rad float32, color col) {
	g.Shadow(r, rad, 0, 5, 16, 0, ink.Alpha(.052))
	g.Shadow(r, rad, 0, 1, 3, 0, ink.Alpha(.05))
	g.Fill(r, color, rad)
	g.Border(r, ink.Alpha(.101), .85, rad)
}
func (g painter) dot(p Pt, d float32, c col) { g.Fill(around(p, d, d), c, d/2) }
func (g painter) ground() {
	a := g.a
	g.Fill(b(0, 0, a.size.X, a.size.Y), paper, 0)
	step := 26 * a.view.Cam.Zoom
	for step < 18 {
		step *= 2
	}
	for step > 36 {
		step /= 2
	}
	start := a.pos(Pt{})
	x0 := float32(math.Mod(float64(start.X), float64(step)))
	y0 := float32(math.Mod(float64(start.Y), float64(step)))
	color := hex("#DADDE8")
	for y := y0; y < a.size.Y; y += step {
		for x := x0; x < a.size.X; x += step {
			g.Fill(b(x, y, 1.35, 1.35), color, .65)
		}
	}
}
func (g painter) wire(line Wire, left, right box) {
	if left.W <= 0 || right.W <= 0 {
		return
	}
	a, c := mid(left), mid(right)
	distance := c.sub(a)
	if distance.length() < 8 {
		return
	}
	z := g.a.view.Cam.Zoom
	horizontal := math.Abs(float64(distance.X)) > math.Abs(float64(distance.Y))*1.08
	if horizontal {
		f := float32(1)
		if distance.X < 0 {
			f = -1
		}
		a.X += left.W * .5 * f
		c.X -= right.W * .5 * f
		a.Y += min(left.H*.24, max(-left.H*.24, distance.Y*.27))
		c.Y -= min(right.H*.22, max(-right.H*.22, distance.Y*.20))
	} else {
		f := float32(1)
		if distance.Y < 0 {
			f = -1
		}
		a.Y += left.H * .5 * f
		c.Y -= right.H * .5 * f
		a.X += min(left.W*.22, max(-left.W*.22, distance.X*.23))
		c.X -= min(right.W*.22, max(-right.W*.22, distance.X*.2))
	}
	m := a.add(c).mul(.5)
	h1, h2 := Pt{m.X, a.Y}, Pt{m.X, c.Y}
	if !horizontal {
		h1, h2 = Pt{a.X, m.Y}, Pt{c.X, m.Y}
	}
	color := hex("#B9BFD5")
	if n := g.a.scene.find(line.Right); n != nil {
		color = whiteTint(tone(n.Entry), .44)
	}
	if g.a.view.Selected == line.Left || g.a.view.Selected == line.Right {
		color = violet
	}
	// A bounded polyline avoids creating one large new path mask for
	// every animated edge at every intermediate zoom level.
	var points [25][2]float32
	for i := range points {
		t := float32(i) / float32(len(points)-1)
		q := 1 - t
		at := a.mul(q * q * q).add(h1.mul(3 * q * q * t)).add(h2.mul(3 * q * t * t)).add(c.mul(t * t * t))
		points[i] = [2]float32{at.X, at.Y}
	}
	if line.Ghost {
		color = hex("#CCA04D")
	}
	g.StrokePolyline(points[:], max(1.25, z*1.6), color)
	for _, p := range []Pt{a, c} {
		g.dot(p, 8*z, color)
		g.dot(p, 4.5*z, white)
	}
	if line.Ghost {
		line.Label = "待确认"
	}
	if z > .66 && line.Label != "" && a.sub(c).length() > 54*z {
		w := min(130, g.shape(line.Label, 11*z, 140*z, s.Medium, 1).Width+12)
		r := around(m, w, 20*z)
		g.Fill(r, paper, 7)
		if line.Ghost && g.a.view.Lens.Mode == "focus" {
			g.Fill(r, hex("#FFF0BD"), 8)
			g.hit(inset(r, -5), "proposal", line.Right, "确认或忽略 Agent 的建议")
		}
		g.center(line.Label, r, 11*z, gray, s.Medium)
	}
}
func (g painter) badge(r box, name string, accent col) {
	g.Fill(r, whiteTint(accent, .12), r.W*.32)
	pad := r.W * .21
	g.icon(name, r.X+pad, r.Y+pad, r.W-2*pad, accent)
}
func (g painter) node(n Node, r box) {
	a := g.a
	z := a.view.Cam.Zoom
	x, y := r.X, r.Y
	e := n.Entry
	selected := a.view.Selected == n.ID || a.wireFrom == n.ID
	hover := a.hover.cmd == "node" && a.hover.id == n.ID
	accent := tone(e)
	mark := e.Icon
	if glyphs[mark] == nil {
		mark = e.Kind
	}
	rad := 16 * z
	bg := white
	if e.Kind == "idea" {
		bg = hex("#FFF4C8")
		accent = hex("#AB6C1A")
		rad = 10 * z
	}
	if selected || hover {
		g.Shadow(r, rad, 0, 7, 22, 0, accent.Alpha(.14))
	}
	if !n.Small && n.Count > 2 && n.Kind == "track" && z > .52 {
		back := b(x+11*z, y+8*z, r.W-22*z, r.H-1*z)
		g.Fill(back, whiteTint(accent, .11), rad)
		g.Border(back, whiteTint(accent, .24), 1, rad)
	}
	g.sheet(r, rad, bg)
	if selected || hover {
		c := accent
		if !selected {
			c = c.Alpha(.42)
		}
		g.Border(inset(r, -2*z), c, 1.9, rad+2*z)
	}
	g.hit(r, "node", e.ID, "")
	if z < .55 {
		g.dot(Pt{x + 15*z, y + r.H/2}, max(5, 10*z), accent)
		g.center(e.Title, b(x+22*z, y, r.W-28*z, r.H), max(8, 17*z), ink, s.Semibold)
		return
	}
	if e.Kind == "week" {
		g.week(n, r, z)
		return
	}
	if n.Small {
		g.badge(b(x+15*z, y+(r.H-36*z)/2, 36*z, 36*z), mark, accent)
		g.txt(n.Title, x+63*z, y+(r.H-40*z)/2, 14.5*z, ink, s.Semibold, r.W-77*z, 1)
		desc := names[n.Kind] + "  ·  " + fmt.Sprintf("%d 个关联", n.Count)
		if e.Next != "" {
			desc = e.Next
		}
		if g.a.field.Source == "示例画布" && n.ID == "guard" {
			desc = "Mini-KV  ·  Rust"
		}
		g.txt(desc, x+63*z, y+(r.H+8*z)/2, 11.5*z, gray, s.Regular, r.W-76*z, 1)
		return
	}
	pad := 19 * z
	w := r.W - 2*pad
	if n.Kind == "idea" {
		g.Fill(b(x+r.W*.5-36*z, y-6*z, 72*z, 15*z), hex("#F0DB98").Alpha(.79), 2)
		g.icon("idea", x+pad, y+19*z, 17*z, accent)
		g.txt("想法", x+pad+23*z, y+18*z, 12*z, accent, s.Medium, w-24*z, 1)
	} else {
		g.badge(b(x+pad, y+16*z, 31*z, 31*z), mark, accent)
		g.txt(names[n.Kind], x+pad+40*z, y+23*z, 12*z, gray, s.Medium, w-64*z, 1)
	}
	if n.Reason != "" {
		v := hex("#BA6D33")
		msg := n.Reason
		tw := g.shape(msg, 11.5*z, 128*z, s.Medium, 1).Width
		g.icon("clock", x+r.W-tw-pad-18*z, y+25*z, 13*z, v)
		g.txt(msg, x+r.W-pad-tw, y+24*z, 11.5*z, v, s.Medium, tw+4, 1)
	} else if !strings.HasPrefix(n.ID, "@") {
		g.icon("relation", x+r.W-pad-30*z, y+22*z, 15*z, gray)
		g.txt(fmt.Sprint(n.Count), x+r.W-pad-10*z, y+22*z, 12*z, gray, s.Medium, 18*z, 1)
	}
	titleY := y + 56*z
	if n.Kind == "idea" {
		titleY -= 9 * z
	}
	titleSize := float32(19)
	if g.shape(n.Title, titleSize*z, 2000, s.Semibold, 1).Width > w {
		titleSize = 15.5
	}
	g.txt(n.Title, x+pad, titleY, titleSize*z, ink, s.Semibold, w, 1)
	copy := strings.ReplaceAll(n.Note, "\n", " ")
	if n.Kind == "idea" {
		copy = n.Note
	}
	lines := 2

	if n.Kind == "idea" || n.H > 200 {
		lines = 3
	}
	g.txt(copy, x+pad, titleY+31*z, 13.25*z, body, s.Regular, w, lines)
	if n.H > 150 {
		foot := e.Next
		glyph := "arrow"
		if n.Kind == "idea" {
			foot = ""
			glyph = "pen"
		}
		if foot == "" && e.At != "" {
			foot = parseDay(e.At).Format("1 月 2 日")
			if e.Source != "" {
				foot += "   ·   " + e.Source
			}
			glyph = "clock"
		}
		if g.a.field.Source == "示例画布" && n.Kind == "idea" && n.ID == "sensitivity" {
			foot = "来自代码审阅"
			glyph = "git"
		}
		if foot != "" {
			fy := y + r.H - 31*z
			g.icon(glyph, x+pad, fy+1*z, 14*z, accent)
			g.txt(foot, x+pad+20*z, fy, 12*z, accent, s.Medium, w-24*z, 1)
		}
	}
	if slices.Contains(a.field.Tray, n.ID) {
		g.icon("mark", x+r.W-pad-12*z, y+r.H-31*z, 14*z, violet)
	}
}
func (g painter) week(n Node, r box, z float32) {
	j := g.a.field.Board.Periods[weekKey(g.a.week)]
	x, y := r.X, r.Y
	photo := b(x+6*z, y+6*z, r.W-12*z, 103*z)
	g.Clip(photo, 11*z, func() { g.Image(lake, photo, ui.Cover) })
	year, w := g.a.week.ISOWeek()
	g.txt(fmt.Sprintf("%d  /  W%02d", year, w), x+20*z, y+21*z, 11*z, deep, s.Semibold, 120*z, 1)
	g.icon("compass", x+20*z, y+127*z, 20*z, violet)
	g.txt(n.Title, x+48*z, y+124*z, 19*z, ink, s.Semibold, r.W-94*z, 1)
	g.icon("edit", x+r.W-38*z, y+129*z, 15*z, gray)
	g.hit(b(x+r.W-49*z, y+118*z, 38*z, 38*z), "week", "", "编辑展望")
	text := strings.ReplaceAll(j.Outlook, "\n", " ")
	if text == "" {
		text = "想把这周的时间留给什么？点这里写下一个方向。"
	}
	g.txt(text, x+21*z, y+159*z, 13.9*z, body, s.Regular, r.W-40*z, 3)
	g.Line(x+21*z, y+231*z, x+r.W-21*z, y+231*z, 1, border)
	counts := fmt.Sprintf("%d 条记录", n.Count)
	if len(g.a.field.Tray) > 0 {
		counts += fmt.Sprintf("  ·  暂存 %d", len(g.a.field.Tray))
	}
	g.txt(counts, x+21*z, y+244*z, 12.5*z, gray, s.Medium, 176*z, 1)
	r2 := b(x+r.W-116*z, y+235*z, 105*z, 35*z)
	if g.a.hover.cmd == "week" {
		g.Fill(r2, whiteTint(violet, .09), 8*z)
	}
	title := "写周报"
	if j.Reflection != "" {
		title = "看周报"
	}
	g.icon("write", r2.X+10*z, r2.Y+10*z, 15*z, violet)
	g.txt(title, r2.X+32*z, r2.Y+9*z, 13*z, deep, s.Medium, 62*z, 1)
	g.icon("arrow", r2.X+77*z, r2.Y+10*z, 15*z, violet)
	g.hit(r2, "week", "", "展望与周报")
}
func (a *state) paint(p *ui.Painter, r box) {
	if r.W < 1 || r.H < 1 {
		return
	}
	assets()
	g := painter{p, a}
	if a.size != (Pt{r.W, r.H}) {
		old := homeCamera(a.size)
		a.size = Pt{r.W, r.H}
		if a.view.Cam.Zoom == 0 || a.view.Cam == old {
			a.view.Cam = homeCamera(a.size)
			if a.view.Lens.Mode == "" {
				a.view.Cam.Center = a.field.Placed[hub]
			}
		}
	}
	a.hits = a.hits[:0]
	g.ground()
	progress := float32(1)
	if a.initial != nil && !p.ReduceMotion() {
		progress = min(1, float32(p.Now().Sub(a.began))/float32(290*time.Millisecond))
		progress = 1 - (1-progress)*(1-progress)*(1-progress)
		if progress < 1 {
			p.AnimationFrame()
		}
	}
	rects := map[string]box{}
	for _, n := range a.scene.Nodes {
		pt := a.pos(n.P)
		if progress < 1 {
			from, ok := a.initial[n.ID]
			if !ok {
				from = a.mid()
			}
			pt = from.add(pt.sub(from).mul(progress))
		}
		rects[n.ID] = around(pt, n.W*a.view.Cam.Zoom, n.H*a.view.Cam.Zoom)
	}
	for _, edge := range a.scene.Wires {
		l, rr := rects[edge.Left], rects[edge.Right]
		if min(l.X, rr.X) > r.W || max(l.X+l.W, rr.X+rr.W) < 0 || min(l.Y, rr.Y) > r.H || max(l.Y+l.H, rr.Y+rr.H) < 0 {
			continue
		}
		g.wire(edge, l, rr)
	}
	for pass := 0; pass < 2; pass++ {
		for _, n := range a.scene.Nodes {
			if (n.ID == a.view.Selected) != (pass == 1) {
				continue
			}
			rect := rects[n.ID]
			if rect.X > r.W+30 || rect.Y > r.H+30 || rect.X+rect.W < -30 || rect.Y+rect.H < -30 {
				continue
			}
			g.node(n, rect)
		}
	}
	if a.drag.drag && a.drag.moving && a.drag.target.id != hub {
		active := a.overWeek(a.pointer)
		week := rects[hub]
		if active {
			g.Border(inset(week, -3), violet, 2, 18)
			g.tip("松手暂存，保留卡片原位", mid(week).X, mid(week).Y-16)
		} else {
			g.tip("拖到周卡暂存", mid(week).X, week.Y-37)
		}
	}
	if a.wireFrom != "" {
		if rect, ok := rects[a.wireFrom]; ok {
			m := mid(rect)
			g.Line(m.X, m.Y, a.pointer.X, a.pointer.Y, 1.8, violet)
			g.dot(a.pointer, 8, violet)
		}
	}
	if sel := a.scene.find(a.view.Selected); sel != nil && !a.drag.drag && !a.connecting {
		g.options(*sel, rects[sel.ID])
	}
	g.controls()
}
