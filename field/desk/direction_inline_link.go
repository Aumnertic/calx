package main

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The stored relationship has a single orientation even when the composer
// is opened at the receiving end.
func (e *directionEdit) connectOriented(from, to, kind string) error {
	if kind == "requiredBy" {
		return e.connect(to, from, "requires")
	}
	return e.connect(from, to, kind)
}
func firstDirectionName(text, kind string) string {
	if v := strings.TrimSpace(text); v != "" {
		return v
	}
	return "新" + names[kind]
}
func directionSentence(kind, sourceKind, from, to string) string {
	if kind == "requiredBy" || kind == "supports" && sourceKind == "goal" {
		from, to = to, from
	}
	verb := "依赖"
	if kind == "supports" {
		verb = "支持"
	}
	return fmt.Sprintf("%s   %s   %s", from, verb, to)
}

func (d *directionSession) inlineLink(f *directionForm) {
	base := directionRecord(d.field(), f.subject)
	if base == nil {
		return
	}
	d.inlineSubject(f)
	ids := ui.NewSignalFunc([]string(nil), slices.Equal)
	var list *ui.ListElement[string, string]
	var input *ui.TextInputElement
	refresh := func(reset bool) {
		k, text := f.kind.Peek(), strings.TrimSpace(f.query.Peek())
		var out []string
		for _, id := range d.index.order {
			c := d.index.byID[id]
			if id == base.ID || k == "supports" && base.Kind == c.entry.Kind || !matches(text, c.entry.Title, c.entry.Next, c.entry.Note) {
				continue
			}
			out = append(out, id)
		}
		ids.Set(out)
		if reset || !slices.Contains(out, f.target.Peek()) {
			f.target.Set("")
			if text != "" && len(out) != 0 {
				f.target.Set(out[0])
			}
		}
		if list != nil && len(out) > 0 {
			list.ScrollTo(0, 0)
		}
		f.error.Set("")
	}
	refresh(false)
	label := "支持目标"
	if base.Kind == "goal" {
		label = "支持它的主线"
	}
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(4)).Children(func() {
		for _, opt := range [][2]string{{"supports", label}, {"requires", "依赖"}, {"requiredBy", "被依赖"}} {
			d.directionToggle(opt[1], opt[1], func() bool { return f.kind.Get() == opt[0] }, func() {
				f.kind.Set(opt[0])
				refresh(true)
				input.Focus()
			})
		}
	})
	move := func(by int) {
		rows := ids.Peek()
		if len(rows) == 0 {
			return
		}
		at := slices.Index(rows, f.target.Peek())
		at = min(len(rows)-1, max(0, at+by))
		f.target.Set(rows[at])
		f.error.Set("")
		if list != nil {
			list.ScrollTo(at, 0)
		}
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(39), s.Align(s.Center), s.NoShrink(true), s.Gap(9), s.Padding(0, 10), s.Radius(10), s.Background(insetColor)).Children(func() {
		writingIcon("search", 16, gray)
		input = ui.TextInputBase(f.query).Placeholder("查找要关联的方向").OnChange(func() { refresh(true) }).OnTextKey(func(k ui.TextKey) bool {
			if input.Composing() || k.Mods != 0 {
				return false
			}
			switch k.Key {
			case ui.KeyDown:
				move(1)
			case ui.KeyUp:
				move(-1)
			case ui.KeyEnter:
				if len(ids.Peek()) == 0 {
					d.beginContext("new", f)
					return true
				}
				if f.target.Peek() == "" {
					move(1)
				}
				d.applyForm(f)
			default:
				return false
			}
			return true
		})
		input.Label("查找要关联的方向").Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(34), s.FontSize(14), s.TextColor(ink)).FocusRing(false)
		f.fields = append(f.fields, input.Composing)
		input.Focus()
	})
	preview := func() string {
		if e := directionRecord(d.field(), f.target.Get()); e != nil {
			return directionSentence(f.kind.Get(), base.Kind, base.Title, e.Title)
		}
		if len(ids.Get()) == 0 {
			return "没有匹配项，可以新建并关联。"
		}
		return ""
	}
	ui.Box().Style(s.Width(s.Fill), s.MinHeight(22), s.Padding(0, 12), s.NoShrink(true)).Children(func() {
		ui.DynamicOn(preview, func(text string) { d.relationCaption(text, f.kind.Peek() == "requiredBy") })
	})
	list = ui.List(ids, func(id string) string { return id }, func(id string, row ui.ListRow) {
		c := d.index.byID[id]
		if c == nil {
			return
		}
		ui.ButtonBase().Label("选择「"+c.entry.Title+"」").KeepFocus().OnClick(func() { f.target.Set(id); f.error.Set(""); input.Focus() }).
			Style(d.choiceMotion(), s.Width(s.Fill), s.Height(49), s.Radius(9), s.Justify(s.Start), s.Align(s.Center), s.Gap(10), s.Cursor(s.CursorPointer), s.Padding(0, 9),
				s.Dynamic(func() s.Attr {
					if f.target.Get() == id {
						return s.Background(whiteTint(violet, .14))
					}
					return s.Background(paper)
				}), s.Hover(s.Background(white))).Children(func() {
			writingIcon(kindIcons[c.entry.Kind], 16, gray)
			reviewCaption(c.entry.Title, 15, ink, s.Medium).Style(s.Width(0), s.Grow(1))
			reviewCaption(names[c.entry.Kind], 12, gray, s.Regular)
			ui.DynamicOn(func() bool { return f.target.Get() == id }, func(on bool) {
				if on {
					writingIcon("check", 16, deep)
				}
			})
		})
	}).RowHeight(51).Overscan(2).OnActivate(func(id string) { f.target.Set(id); f.error.Set("") })
	list.Label("方向候选").Style(s.Width(s.Fill), s.NoShrink(true), s.Dynamic(func() s.Attr {
		limit := 7
		if d.size().compact {
			limit = 3
		}
		return s.Height(s.Px(float32(min(limit, len(ids.Get())) * 51)))
	})).Hidden(func() bool { return len(ids.Get()) == 0 })
	writingButton("新建并关联方向", "plus", "新建并关联", "", func() { d.beginContext("new", f) })
}
