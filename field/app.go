package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type hit struct {
	rect          ui.Rect
	cmd, id, hint string
}

func (h hit) inside(p Pt) bool {
	return p.X >= h.rect.X && p.X < h.rect.X+h.rect.W && p.Y >= h.rect.Y && p.Y < h.rect.Y+h.rect.H
}

type gesture struct {
	origin, last, start           Pt
	target                        hit
	active, drag, moving, panning bool
}
type state struct {
	field                   Field
	week, today             time.Time
	view                    Viewpoint
	stack                   []Viewpoint
	scene                   Scene
	size                    Pt
	hits                    []hit
	drag                    gesture
	hover                   hit
	pointer                 Pt
	hand, space, connecting bool
	wireFrom                string
	proposal                int
	toast                   string
	toastEnd                time.Time
	initial                 map[string]Pt
	began                   time.Time
	cancelSave              func()
	undo, redo              []Field
	persist                 bool
	readErr                 string
	waitingCount            int
	editing                 string

	area                ui.Element
	modal               *ui.Signal[string]
	cursor              *ui.Signal[s.CursorShape]
	input, body         *ui.Signal[string]
	kind                *ui.Signal[string]
	editID, destination string
	pending             *Field
	spawn               Pt
	shapeCache          map[fontKey]*ui.TextLayout
}

func fresh(today time.Time) *state {
	a := &state{field: demo(today), week: monday(today), today: today, shapeCache: make(map[fontKey]*ui.TextLayout)}
	return a
}
func view() {
	a := fresh(time.Now())
	a.persist = true
	raw, err := loadFile()
	if err == nil {
		var f Field
		if json.Unmarshal(raw, &f) == nil && f.Placed != nil && f.Board.Periods != nil {
			a.field = f
		} else {
			a.readErr = "上次存档无法读取，已停用写入"
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		a.readErr = "本地存储不可用，改动仅在本次有效"
	}
	a.mount()
}
func (a *state) mount() {
	a.modal = ui.NewSignal("")
	a.input = ui.NewSignal("")
	a.body = ui.NewSignal("")
	a.kind = ui.NewSignal("idea")
	a.cursor = ui.NewSignal(s.CursorDefault)
	a.reflow(false)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(paper)).Children(func() {
		a.area = ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Cursor(a.cursor)).Focusable().FocusRing(false).Label("calx 无限画布").
			OnPointer(a.point).OnPointerMove(a.mouse).OnScroll(a.scroll).OnPinch(func(e ui.Pinch) { a.zoom(e.Scale, Pt{e.X, e.Y}) }).
			OnKey(a.key).OnKeyUp(func(e ui.KeyEvent) bool {
			// The browser sends keydown, text, keyup in this order. Move focus only
			// on release so neither "n" nor "/" becomes the first character.
			if a.modal.Peek() == "" && e.Mods&(ui.Ctrl|ui.Super|ui.Alt) == 0 {
				switch e.Key {
				case ui.KeyN:
					a.newAt(a.world(a.mid()))
					return true
				case ui.KeySlash:
					a.open("search")
					return true
				case ui.KeyE:
					if a.view.Selected != "" {
						a.edit(a.view.Selected)
					}
					return true
				}
			}
			if e.Key == ui.KeySpace {
				a.space = false
				return true
			}
			return false
		}).
			OnFileDrop(a.drop).Draw(a.paint)
		a.area.Focus()
		ui.DynamicOn(func() string { return a.modal.Get() }, func(mode string) {
			if mode != "" {
				a.dialog()
			}
		})
	})
	ui.Shortcut(0, ui.KeyEscape, func() { a.escape() })
	ui.OnCleanup(a.flush)
}
func (a *state) repaint() { a.area.Repaint() }
func (a *state) flash(t string) {
	a.toast = t
	a.toastEnd = ui.Current().Now().Add(2200 * time.Millisecond)
	a.repaint()
}
func (a *state) flush() {
	if a.cancelSave != nil {
		a.cancelSave()
		a.cancelSave = nil
	}
	if !a.persist || a.readErr != "" {
		return
	}
	raw, err := json.Marshal(a.field)
	if err == nil {
		err = writeFile(raw)
	}
	if err != nil {
		a.readErr = "本地保存失败，请先导出备份"
		a.repaint()
	}
}
func (a *state) commit() {
	a.reflow(false)
	if a.persist {
		if a.cancelSave != nil {
			a.cancelSave()
		}
		a.cancelSave = ui.Current().After(130*time.Millisecond, func() { a.cancelSave = nil; a.flush() })
	}
}
func (f Field) clone() Field {
	b, _ := json.Marshal(f)
	var copy Field
	_ = json.Unmarshal(b, &copy)
	return copy
}
func (a *state) remember() {
	if len(a.undo) >= 40 {
		a.undo = append([]Field(nil), a.undo[1:]...)
	}
	a.undo = append(a.undo, a.field.clone())
	a.redo = nil
}
func (a *state) restore(backwards bool) {
	src, dst := &a.redo, &a.undo
	if backwards {
		src, dst = &a.undo, &a.redo
	}
	if len(*src) == 0 {
		a.flash("没有更多历史记录")
		return
	}
	*dst = append(*dst, a.field.clone())
	a.field = (*src)[len(*src)-1]
	*src = (*src)[:len(*src)-1]
	if a.view.Lens.Mode == "focus" && a.field.entry(a.view.Lens.ID) == nil {
		a.home()
	}
	a.commit()
	if backwards {
		a.flash("已撤销")
	} else {
		a.flash("已重做")
	}
}
func (a *state) reflow(animate bool) {
	a.initial = nil
	if animate {
		a.initial = map[string]Pt{}
		for _, n := range a.scene.Nodes {
			a.initial[n.ID] = a.pos(n.P)
		}
		a.began = ui.Current().Now()
	}
	a.scene = a.field.scene(a.view.Lens, a.week, a.today)
	a.waitingCount = len(a.field.waiting(a.today))
	if a.scene.find(a.view.Selected) == nil {
		a.view.Selected = ""
	}
	a.repaint()
}
func (a *state) mid() Pt       { return Pt{a.size.X / 2, a.size.Y/2 - 4} }
func (a *state) pos(p Pt) Pt   { return a.view.Cam.screen(p, a.mid()) }
func (a *state) world(p Pt) Pt { return a.view.Cam.world(p, a.mid()) }
func (a *state) home() {
	a.wireFrom = ""
	a.connecting = false
	a.hand = false
	a.stack = nil
	a.view = Viewpoint{Cam: homeCamera(a.size)}
	a.view.Cam.Center = a.field.Placed[hub]
	a.reflow(false)
}
func (a *state) enter(lens Lens) {
	if lens.Mode == "focus" && a.field.entry(lens.ID) == nil {
		return
	}
	a.stack = append(a.stack, a.view)
	if len(a.stack) > 60 {
		a.stack = a.stack[1:]
	}
	a.view.Selected = ""
	a.connecting = false
	a.wireFrom = ""
	a.view.Lens = lens
	a.reflow(true)
	a.view.Cam = homeCamera(a.size)
}
func (a *state) back() {
	if len(a.stack) == 0 {
		a.home()
		return
	}
	old := a.stack[len(a.stack)-1]
	a.stack = a.stack[:len(a.stack)-1]
	if old.Lens.Mode == "focus" && a.field.entry(old.Lens.ID) == nil {
		a.home()
		return
	}
	a.view.Selected = old.Selected
	a.view.Lens = old.Lens
	a.reflow(true)
	a.view.Cam = old.Cam
}
func (a *state) escape() {
	switch {
	case a.modal.Peek() != "":
		a.cancelModal()
	case a.connecting:
		a.connecting = false
		a.wireFrom = ""
	case a.view.Selected != "":
		a.view.Selected = ""
	case a.hand:
		a.hand = false
	case len(a.stack) > 0:
		a.back()
	default:
		a.view.Cam = homeCamera(a.size)
	}
	a.repaint()
}
func (a *state) zoom(k float32, at Pt) {
	a.initial = nil
	a.view.Cam.zoomAt(k, at, a.mid())
	a.repaint()
}
func (a *state) scroll(e ui.ScrollEvent) bool {
	if a.modal.Peek() != "" {
		return false
	}
	if e.Mods&(ui.Ctrl|ui.Super) != 0 || !e.Precise && e.DX == 0 {
		a.zoom(float32(math.Exp(float64(-e.DY)*.0025)), Pt{e.X, e.Y})
	} else {
		a.view.Cam.Center = a.view.Cam.Center.add(Pt{e.DX, e.DY}.mul(1 / a.view.Cam.Zoom))
		a.repaint()
	}
	return true
}
func (a *state) at(p Pt) hit {
	for i := len(a.hits) - 1; i >= 0; i-- {
		if a.hits[i].inside(p) {
			return a.hits[i]
		}
	}
	return hit{}
}
func (a *state) mouse(x, y float32) {
	a.pointer = Pt{x, y}
	h := a.at(a.pointer)
	shape := s.CursorDefault
	if a.connecting {
		shape = s.CursorCrosshair
	} else if a.hand || a.space {
		shape = s.CursorGrab
	} else if h.cmd != "" {
		shape = s.CursorPointer
	}
	a.cursor.Set(shape)
	if a.hover.cmd != h.cmd || a.hover.id != h.id || a.wireFrom != "" {
		a.hover = h
		a.repaint()
	}
}
func (a *state) overWeek(p Pt) bool {
	n := a.scene.find(hub)
	if n == nil {
		return false
	}
	card := hit{rect: around(a.pos(n.P), n.W*a.view.Cam.Zoom, n.H*a.view.Cam.Zoom)}
	return card.inside(p)
}
func (a *state) point(e ui.PointerEvent) {
	if a.modal.Peek() != "" {
		return
	}
	p := Pt{e.X, e.Y}
	a.pointer = p
	switch e.Kind {
	case ui.PointerPress:
		a.area.Focus()
		h := a.at(p)
		if e.Button == 1 {
			if h.cmd == "node" {
				a.edit(h.id)
			} else if h.cmd == "" {
				a.newAt(a.world(p))
			}
			return
		}
		if e.Clicks >= 2 && e.Button == 0 && !a.hand && !a.space && !a.connecting {
			if h.cmd == "node" {
				a.expand(h.id)
				return
			}
			if h.cmd == "" {
				a.newAt(a.world(p))
				return
			}
		}
		d := gesture{origin: p, last: p, active: true, target: h}
		d.panning = e.Button == 2 || a.space || h.cmd == "" || (a.hand && h.cmd == "node")
		if !d.panning && h.cmd == "node" && !a.connecting && a.view.Lens.Mode == "" {
			n := a.scene.find(h.id)
			if n != nil {
				d.moving = true
				d.start = n.P
			}
		}
		a.drag = d
	case ui.PointerMove:
		d := &a.drag
		if !d.active {
			return
		}
		delta := p.sub(d.origin)
		if !d.drag && delta.length() < 4 {
			return
		}
		a.initial = nil
		if d.panning {
			a.view.Cam.Center = a.view.Cam.Center.sub(p.sub(d.last).mul(1 / a.view.Cam.Zoom))
			a.cursor.Set(s.CursorGrabbing)
		} else if d.moving {
			n := a.scene.find(d.target.id)
			if n != nil {
				n.P = d.start.add(delta.mul(1 / a.view.Cam.Zoom))
				a.view.Selected = n.ID
				a.cursor.Set(s.CursorGrabbing)
			}
		}
		d.drag = true
		d.last = p
		a.repaint()
	case ui.PointerRelease, ui.PointerCancel:
		d := a.drag
		a.drag = gesture{}
		if !d.active {
			return
		}
		if e.Kind == ui.PointerCancel {
			a.reflow(false)
			return
		}
		if d.drag && d.moving && a.overWeek(p) && a.field.entry(d.target.id) != nil {
			if slices.Contains(a.field.Tray, d.target.id) {
				a.reflow(false)
				a.flash("已在暂存中")
			} else {
				a.stage(d.target.id)
			}
			a.view.Selected = ""
		} else if d.drag && d.moving && a.at(p).cmd == "tray" && a.field.entry(d.target.id) != nil {
			a.stage(d.target.id)
			a.view.Selected = ""
		} else if d.drag && d.moving {
			if n := a.scene.find(d.target.id); n != nil {
				a.remember()
				a.field.Placed[n.ID] = n.P
				a.commit()
			}
		} else if d.drag && a.connecting && d.target.cmd == "node" && a.at(p).cmd == "node" && d.target.id != a.at(p).id {
			a.wireFrom = d.target.id
			a.linkTo(a.at(p).id)
		} else if !d.drag && !a.space && e.Button == 0 {
			if a.hand && d.target.cmd == "node" {
				return
			}
			a.act(d.target)
		}
		a.cursor.Set(s.CursorDefault)
		a.repaint()
	}
}
func (a *state) key(e ui.KeyEvent) bool {
	if a.modal.Peek() != "" {
		return false
	}
	mod := e.Mods&(ui.Ctrl|ui.Super) != 0
	if mod {
		switch e.Key {
		case ui.KeyZ:
			a.restore(e.Mods&ui.Shift == 0)
		case ui.KeyK:
			a.open("search")
		case ui.KeyEqual:
			a.zoom(1.2, a.mid())
		case ui.KeyMinus:
			a.zoom(1/1.2, a.mid())
		default:
			return false
		}
		return true
	}
	id := a.view.Selected
	switch e.Key {
	case ui.KeySpace:
		a.space = true
	case ui.KeySlash, ui.KeyN, ui.KeyE:
		return true
	case ui.KeyF:
		a.view.Cam = a.scene.fit(a.size)
	case ui.Key0:
		a.home()

	case ui.KeyV:
		a.act(hit{cmd: "pick"})
	case ui.KeyH:
		a.act(hit{cmd: "hand"})
	case ui.KeyL:
		a.act(hit{cmd: "connect"})
	case ui.KeyT:
		if id != "" {
			a.stage(id)
		} else {
			a.enter(Lens{Mode: "tray"})
		}
	case ui.KeyEnter:
		if id != "" {
			a.expand(id)
		}

	case ui.KeyEqual:
		a.zoom(1.2, a.mid())
	case ui.KeyMinus:
		a.zoom(1/1.2, a.mid())
	case ui.KeyBackspace:
		if len(a.stack) > 0 {
			a.back()
		}
	case ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown:
		step := map[ui.Key]Pt{ui.KeyLeft: {-1, 0}, ui.KeyRight: {1, 0}, ui.KeyUp: {0, -1}, ui.KeyDown: {0, 1}}[e.Key]
		a.view.Cam.Center = a.view.Cam.Center.add(step.mul(84 / a.view.Cam.Zoom))
	default:
		return false
	}
	a.repaint()
	return true
}
func (a *state) expand(id string) {
	if id == hub {
		a.open("week")
		return
	}
	if a.field.entry(id) == nil {
		return
	}
	if a.view.Lens.ID == id {
		a.edit(id)
		return
	}
	a.enter(Lens{Mode: "focus", ID: id})
}
func (a *state) stage(id string) {
	if a.field.entry(id) == nil {
		return
	}
	a.remember()
	if i := slices.Index(a.field.Tray, id); i >= 0 {
		a.field.Tray = slices.Delete(a.field.Tray, i, i+1)
		a.flash("已取出，原记录保留")
	} else {
		a.field.Tray = append(a.field.Tray, id)
		a.flash("已放入暂存，可带入周报")
	}
	a.commit()
}
func (a *state) linkTo(id string) {
	if a.field.entry(id) == nil {
		a.flash("请选择一条记录")
		return
	}
	if a.wireFrom == "" {
		a.wireFrom = id
		a.flash("再点一张卡片建立关联")
		return
	}
	if a.wireFrom == id {
		return
	}
	a.destination = id
	a.open("link")
}
func (a *state) act(h hit) {
	switch h.cmd {
	case "node":
		if a.connecting {
			a.linkTo(h.id)
			return
		}
		if strings.HasPrefix(h.id, "@") && h.id != hub {
			if h.id == "@tray" {
				a.open("week")
			}
			return
		}
		a.view.Selected = h.id
	case "locate":
		id := a.view.Lens.ID
		if e := a.field.entry(id); e != nil && e.Status == "" {
			a.home()
			if n := a.scene.find(id); n != nil {
				a.view.Cam.Center = n.P
				a.view.Selected = id
			}
		} else {
			a.flash("这条记录已收起，只在聚焦视图中显示")
		}
	case "home":
		a.home()
	case "back":
		a.back()
	case "prev", "next":
		delta := 7
		if h.cmd == "prev" {
			delta = -7
		}
		a.week = a.week.AddDate(0, 0, delta)
		a.home()
	case "today":
		a.week = monday(a.today)
		a.home()
	case "pick", "hand", "connect":
		a.hand = h.cmd == "hand"
		a.wireFrom = ""
		a.connecting = h.cmd == "connect" && !a.connecting
		if a.connecting && a.field.entry(a.view.Selected) != nil {
			a.wireFrom = a.view.Selected
		}
	case "add":
		a.newAt(a.world(a.mid()))
	case "search", "help", "week":
		a.open(h.cmd)
	case "fit":
		a.view.Cam = a.scene.fit(a.size)
	case "more":
		a.zoom(1.2, a.mid())
	case "less":
		a.zoom(1/1.2, a.mid())
	case "one":
		a.view.Cam.Zoom = 1
	case "expand":
		a.expand(h.id)
	case "edit":
		a.edit(h.id)
	case "proposal":
		for i, l := range a.field.Board.Links {
			if l.Proposed && ((l.From == a.view.Lens.ID && l.To == h.id) || (l.To == a.view.Lens.ID && l.From == h.id)) {
				a.proposal = i
				a.open("proposal")
				break
			}
		}
	case "stage":
		a.stage(h.id)
	case "review", "tray":
		if a.view.Lens.Mode == h.cmd {
			a.back()
		} else {
			a.enter(Lens{Mode: h.cmd})
		}
	case "pages":
		a.view.Lens.Page = (a.view.Lens.Page + 1) % a.pages()
		a.reflow(true)
	case "later":
		if e := a.field.entry(h.id); e != nil {
			a.remember()
			e.Review = day(monday(a.today).AddDate(0, 0, 7))
			a.view.Selected = ""
			a.commit()
			a.flash("下周一再看 · 进展日期未变")
		}
	case "undo", "redo":
		a.restore(h.cmd == "undo")
	case "":
		a.view.Selected = ""
		a.connecting = false
		a.wireFrom = ""
	}
	a.repaint()
}
func (a *state) pages() int {
	adj, _ := a.field.near(a.view.Lens, a.today)
	ids := map[string]bool{}
	for _, x := range adj {
		ids[x.ID] = true
	}
	return max(1, (len(ids)+fanPage-1)/fanPage)
}
func (a *state) drop(paths []string) {
	if len(paths) != 1 || !strings.HasSuffix(strings.ToLower(paths[0]), ".json") {
		a.flash("请拖入一个 calx Board JSON 备份")
		return
	}
	info, err := os.Stat(paths[0])
	if err != nil || !info.Mode().IsRegular() || info.Size() > 5<<20 {
		a.flash("仅接收 5 MB 以内的 JSON 备份")
		return
	}
	raw, err := os.ReadFile(paths[0])
	if err != nil {
		a.flash("读取失败")
		return
	}
	pending, err := importBoard(raw)
	if err != nil {
		a.flash(err.Error())
		return
	}
	a.pending = &pending
	a.open("import")
}
func (a *state) summary() string {
	lens := a.view.Lens
	if lens.Mode == "focus" {
		if e := a.field.entry(lens.ID); e != nil {
			return e.Title
		}
	}
	if lens.Mode == "review" {
		return "需要回看"
	}
	if lens.Mode == "tray" {
		return "暂存"
	}
	return fmt.Sprintf("%d%%", int(a.view.Cam.Zoom*100+.5))
}
