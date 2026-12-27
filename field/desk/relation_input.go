package main

import (
	"slices"
	"strconv"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The field stays mounted. The native text editor follows the search slot in
// the drawing, just as it does for a field query, preserving IME composition.
func (a *state) beginRelation(source, mode, other string) {
	if a.modal.Peek() != "" || relationEntry(&a.field, source) == nil {
		return
	}
	p := &relationPicker{a: a, source: source, mode: mode, verb: "related", text: ui.NewSignal(""), rect: ui.NewSignal(box{}), opacity: ui.NewSignal(float32(0)), origin: a.relationSource(source), originSize: a.size}
	if previous := a.relationExit; previous != nil && previous.source == source {
		p.motion = previous.motion
	}
	p.motion.at = a.clock()
	a.relationExit = nil
	a.stopInput()
	a.onRelease = hit{}
	a.hover = hit{}
	a.holding = false
	a.menu = hit{}
	a.work.flyout = ""
	a.work.motion.cancelWheel()
	a.relation = p
	p.indexEdges()
	p.loadRows(other)
	a.update()
}

func (a *state) relationInput() {
	ui.DynamicOn(func() *relationPicker { a.revision.Get(); return a.relation }, func(p *relationPicker) {
		if p == nil {
			return
		}
		editor := ui.TextInput(p.text).Placeholder("搜索条目，或输入 $ 筛选").OnChange(func() { p.loadRows("") }).OnTextKey(p.key).OnSubmit(p.confirm)
		p.editor = editor
		editor.TextRanges(func() []ui.TextRange { return queryHighlights(p.text.Get()) })
		editor.Label("查找关联条目").Style(s.Position(s.Absolute), s.Background(page), s.BorderWidth(0), s.Padding(0), s.FontSize(14), s.TextColor(ink), s.Focused(s.BorderWidth(0)), s.Dynamic(func() s.Attr {
			r := p.rect.Get()
			return s.Of(s.Opacity(p.opacity.Get()), s.Left(s.Offset(r.X)), s.Top(s.Offset(r.Y)), s.Width(s.Px(max(1, r.W))), s.Height(s.Px(max(1, r.H))))
		})).Focus()
		ui.OnCleanup(func() { p.editor = nil })
	})
}

func (p *relationPicker) move(by int) {
	if i := min(len(p.rows)-1, max(0, p.index+by)); i != p.index {
		p.selectIndex(i)
	}
}
func (p *relationPicker) scrollRows(by int) {
	p.first = max(0, min(len(p.rows)-max(p.visible, 1), p.first+by))
	p.move(by)
}
func (p *relationPicker) escape() {
	if p.armed {
		p.armed = false
		p.a.repaint()
		return
	}
	p.leave()
}
func (p *relationPicker) confirm() {
	switch {
	case p.armed:
		p.remove()
	case len(p.rows) == 0 && p.mode == relationAdd && p.syntax == "":
		p.create()
	default:
		p.apply(false)
	}
}
func (p *relationPicker) key(k ui.TextKey) bool {
	if p.editor != nil && p.editor.Composing() {
		return false
	}
	return p.handleKey(k.Key, k.Mods)
}
func (p *relationPicker) handleKey(k ui.Key, mods ui.Modifiers) bool {
	if p.a.relation != p {
		return false
	}
	mod := mods&(ui.Super|ui.Ctrl) != 0
	shift := mods&ui.Shift != 0
	switch k {
	case ui.KeyEscape:
		p.escape()
	case ui.KeyDown:
		p.move(1)
	case ui.KeyUp:
		p.move(-1)
	case ui.KeyPageDown:
		p.scrollRows(max(1, p.visible))
	case ui.KeyPageUp:
		p.scrollRows(-max(1, p.visible))
	case ui.KeyTab:
		step := 1
		if shift {
			step = -1
		}
		n := len(relationVerbs)
		p.chooseVerb(relationVerbs[(slices.Index(relationVerbs, p.verb)+step+n)%n])
	case ui.KeyLeft, ui.KeyRight:
		if mods&ui.Alt == 0 {
			return false
		}
		modes := []string{relationAdd, relationLinked, relationSuggestions}
		step := 1
		if k == ui.KeyLeft {
			step = -1
		}
		p.setMode(modes[(slices.Index(modes, p.mode)+step+len(modes))%len(modes)], "")
	case ui.KeyEnter:
		switch {
		case shift:
			p.flip()
		case mod:
			p.create()
		default:
			p.confirm()
		}
	case ui.KeyBackspace, ui.KeyDelete:
		if !mod || !shift || p.mode == relationAdd {
			return false
		}
		p.remove()
	case ui.KeyK, ui.KeyF:
		if !mod || p.editor == nil {
			return false
		}
		p.editor.Focus()
		p.editor.SetTextSelection(0, utf8.RuneCountInString(p.text.Peek()))
	default:
		return false
	}
	return true
}

func (p *relationPicker) action(h hit) {
	switch h.cmd {
	case "relation.back":
		p.leave()
	case "relation.mode":
		p.setMode(h.id, "")
	case "relation.clear":
		p.text.Set("")
		p.loadRows("")
	case "relation.pick":
		i, err := strconv.Atoi(h.id)
		if err == nil && i >= 0 && i < len(p.rows) && p.index != i {
			p.selectIndex(i)
		}
	case "relation.create":
		p.create()
	case "relation.verb":
		p.chooseVerb(h.id)
	case "relation.flip":
		p.flip()
	case "relation.confirm":
		p.confirm()
	case "relation.remove":
		p.remove()
	case "relation.cancel":
		p.armed = false
		p.a.repaint()
	case "relation.scroll":
		if h.id == "next" {
			p.scrollRows(max(1, p.visible))
		} else {
			p.scrollRows(-max(1, p.visible))
		}
	}
}
func (p *relationPicker) scroll(delta float32, precise bool) {
	if delta == 0 {
		return
	}
	if !precise {
		if delta > 0 {
			p.scrollRows(1)
		} else {
			p.scrollRows(-1)
		}
		return
	}
	if delta*p.wheel < 0 {
		p.wheel = 0
	}
	p.wheel += delta
	const sensitivity = 35
	steps := int(p.wheel / sensitivity)
	if steps != 0 {
		p.wheel -= float32(steps) * sensitivity
		p.scrollRows(steps)
	}
}
func (p *relationPicker) point(e ui.PointerEvent) {
	h := p.a.at(Pt{e.X, e.Y})
	switch e.Kind {
	case ui.PointerPress:
		p.held, p.drag = true, false
		p.pressed = h
		p.down = ui.Point{X: e.X, Y: e.Y}
	case ui.PointerMove:
		if !p.held {
			return
		}
		if !p.drag && abs(e.Y-p.down.Y) < 6 && abs(e.X-p.down.X) < 6 {
			return
		}
		p.drag = true
		p.scroll(p.down.Y-e.Y, true)
		p.down = ui.Point{X: e.X, Y: e.Y}
	case ui.PointerCancel:
		p.held = false
	case ui.PointerRelease:
		if !p.held {
			return
		}
		p.held = false
		if !p.drag && h.cmd == p.pressed.cmd && h.id == p.pressed.id {
			p.action(h)
		}
		if p.a.relation == p && p.editor != nil {
			p.editor.Focus()
		}
	}
}
