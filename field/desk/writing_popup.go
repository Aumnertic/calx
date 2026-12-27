package main

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Selection and slash tools belong to the mounted editor, never another
// column. The source remains editable while either surface is open.
type writingPopup struct {
	bar                 *ui.Signal[bool]
	slash               *ui.Signal[*blockMenu]
	stopBar, stopScroll func()
}

type blockAction struct{ name, alias, preview, before, after string }
type blockMenu struct {
	from, to int
	options  []blockAction
	index    *ui.Signal[int]
	list     *ui.ListElement[blockAction, string]
}

var blockCommands = []blockAction{
	{"小标题", "h2 heading", "H2", "## ", ""},
	{"大标题", "h1 heading", "H1", "# ", ""},
	{"三级标题", "h3 heading", "H3", "### ", ""},
	{"待办", "todo task check", "[ ]", "- [ ] ", ""},
	{"列表", "list bullet", "•", "- ", ""},
	{"编号列表", "number ol", "1.", "1. ", ""},
	{"引用", "quote", ">", "> ", ""},
	{"代码块", "code", "` `", "```\n", "\n```"},
	{"分隔线", "rule hr", "—", "---\n", ""},
	{"表格", "table", "▤", "| ", " |  |\n| --- | --- |\n|  |  |"},
}

func (p *writingPopup) init() {
	p.bar = ui.NewSignal(false)
	p.slash = ui.NewSignal[*blockMenu](nil)
}

func (ed *sheetEditor) blockPicker() *blockMenu {
	i, j := ed.TextSelection()
	if i != j || i == 0 {
		return nil
	}
	text := ed.page.doc.Text()
	a, b := text.ParagraphRange(i)
	if i-a > 32 || i == a || i != b {
		return nil
	}
	line := text.Slice(a, i).String()
	t := strings.TrimLeft(line, " \t")
	if !strings.HasPrefix(t, "/") || strings.ContainsAny(t[1:], " \t/\n\r") || ed.sheet.inCode(i) {
		return nil
	}
	query := strings.ToLower(t[1:])
	m := &blockMenu{from: a + len(line) - len(t), to: i, index: ui.NewSignal(0)}
	for _, c := range blockCommands {
		if strings.Contains(c.name, query) || strings.Contains(c.alias, query) {
			m.options = append(m.options, c)
		}
	}
	if len(m.options) == 0 {
		return nil
	}
	return m
}

func (ed *sheetEditor) insertBlock(m *blockMenu, i int) {
	if ed.Composing() || ed.popup.slash.Peek() != m || i < 0 || i >= len(m.options) {
		return
	}
	ed.popup.slash.Set(nil)
	opt := m.options[i]
	n := m.from + len(opt.before)
	ed.replace(m.from, m.to, opt.before+opt.after, n, n)
	ed.Focus()
}

func (ed *sheetEditor) popupKey(k ui.TextKey) bool {
	p := &ed.popup
	if k.Key == ui.KeySlash && (k.Mods == ui.Cmd || k.Mods == ui.Ctrl) {
		p.slash.Set(nil)
		p.bar.Set(!p.bar.Peek())
		return true
	}
	if k.Mods != 0 {
		return false
	}
	if m := p.slash.Peek(); m != nil {
		current, n := m.index.Peek(), len(m.options)
		switch k.Key {
		case ui.KeyEscape:
			p.slash.Set(nil)
		case ui.KeyEnter, ui.KeyTab:
			ed.insertBlock(m, current)
		case ui.KeyDown, ui.KeyUp:
			step := 1
			if k.Key == ui.KeyUp {
				step = -1
			}
			current = (current + step + n) % n
			m.index.Set(current)
			if m.list != nil {
				m.list.ScrollTo(current, 0)
			}
		default:
			return false
		}
		return true
	}
	if k.Key == ui.KeyEscape && p.bar.Peek() {
		if ed.links.session == nil && ed.links.a.writer.searching.Peek() {
			return false
		}
		p.bar.Set(false)
		return true
	}
	return false
}

func (ed *sheetEditor) toggleCenter() {
	if ed.Composing() {
		return
	}
	ed.page.center.Set(!ed.page.center.Peek())
	ed.Focus()
}

func (ed *sheetEditor) attachTools() {
	p := &ed.popup
	ctx := ui.Current()
	type position struct {
		a, b                int
		ready, center, drag bool
		version             uint64
	}
	ui.Watch(func() position {
		a, b := ed.TextSelection()
		live := ed.Focused() && !ed.composition.Get() && !ed.dragging.Get()
		if ed.links.session == nil && ed.links.a.writer.searching.Get() {
			live = false
		}
		return position{a, b, live, ed.page.center.Get(), ed.dragging.Get(), ed.page.doc.Version()}
	}, func(cur, prev position) {
		if ed.sheet.editor == ed {
			ed.sheet.start, ed.sheet.end = cur.a, cur.b
		}
		if p.stopBar != nil {
			p.stopBar()
			p.stopBar = nil
		}
		if p.stopScroll != nil {
			p.stopScroll()
			p.stopScroll = nil
		}
		if !cur.ready || cur.a == cur.b {
			p.bar.Set(false)
		} else if !p.bar.Peek() && (prev.ready || prev.drag || prev.a != cur.a || prev.b != cur.b) {
			p.stopBar = ctx.After(160*time.Millisecond, func() { p.bar.Set(true) })
		}
		if !cur.ready || cur.a != cur.b || cur.version == prev.version && cur.b != prev.b {
			p.slash.Set(nil)
		} else if cur.version != prev.version && prev.version != 0 {
			if ed.typed {
				p.slash.Set(ed.blockPicker())
			} else {
				p.slash.Set(nil)
			}
		}
		if cur.ready && cur.center && cur.a == cur.b {
			p.stopScroll = ctx.After(22*time.Millisecond, func() {
				rect, ok := ed.page.doc.CaretRect()
				if !ed.Focused() {
					return
				}
				if !ok {
					ed.page.doc.ScrollToParagraph(ed.style.lineAt(cur.b), s.Center)
					return
				}
				h := ed.Bounds().H
				if h < 120 {
					return
				}
				scroll := ed.page.scroll
				target := max(0, scroll.Y()+rect.Y+rect.H/2-h*.44)
				if ed.links.a.field.Settings.ReducedMotion {
					scroll.ScrollTo(0, target)
				} else {
					scroll.ScrollTo(0, target, ui.Animation{Duration: 105 * time.Millisecond, Ease: ui.EaseOut})
				}
			})
		}
	})
	ui.OnCleanup(func() {
		if p.stopBar != nil {
			p.stopBar()
		}
		if p.stopScroll != nil {
			p.stopScroll()
		}
	})
	ui.DynamicOn(p.bar.Get, func(open bool) {
		if open {
			ui.Overlay(ed.selectionTools)
		}
	})
	ui.DynamicOn(p.slash.Get, func(m *blockMenu) {
		if m != nil {
			ui.Overlay(func() { ed.blockTools(m) })
		}
	})
}

// Anchor to the actual shaped caret, including proportional CJK, emoji,
// wrapping and scrolling. Keep the floating strip in its own column.
func (ed *sheetEditor) popupOrigin(width, height float32, above bool) (float32, float32, float32) {
	v := ed.ctx.Size().Get()
	ed.caret.anchor.Get()
	ed.page.scroll.Y()
	ed.page.doc.Selection()
	area := ed.Bounds()
	caret, visible := ed.page.doc.CaretRect()
	width = min(width, max(1, v.Width-12), max(160, area.W))
	if !visible {
		return -width - 20, -height - 20, width
	}
	x := area.X + caret.X
	if above {
		x -= width / 2
	}
	x = max(6, min(v.Width-6-width, max(area.X, min(x, area.X+area.W-width))))
	top, bottom := area.Y+caret.Y-7-height, area.Y+caret.Y+caret.H+7
	y := bottom
	if above && top >= area.Y-4 || y+height > min(area.Y+area.H, v.Height-6) {
		y = top
	}
	return x, max(6, min(y, v.Height-height-6)), width
}

func (ed *sheetEditor) toolSurface(width, height float32, above bool) s.Attr {
	return s.Of(s.Position(s.Absolute), s.Dynamic(func() s.Attr {
		x, y, w := ed.popupOrigin(width, height, above)
		return s.Of(s.Left(s.Px(x)), s.Top(s.Px(y)), s.Width(s.Px(w)))
	}), s.Height(s.Px(height)), s.Radius(11), s.Background(writingRaised(insetColor)),
		s.BorderWidth(1), s.BorderColor(border), s.Padding(4), s.Shadow(s.BoxShadow{Y: 4, Blur: 22, Color: writingShadow(.38)}), ed.links.a.writingMotion())
}

func (ed *sheetEditor) selectionTools() {
	ui.Row().Label("选区格式").KeepFocus().Style(ed.toolSurface(253, 41, true), s.Justify(s.Center), s.Gap(2)).Children(func() {
		for _, item := range []struct{ label, caption, icon, cmd, key string }{
			{"粗体", "B", "", "bold", "⌘ B"}, {"斜体", "I", "", "italic", "⌘ I"}, {"删除线", "S", "", "strikethrough", "⇧ ⌘ X"},
			{"代码", "", "code", "code", "⌘ `"}, {"内链", "", "link", "link", "⌘ K"}, {"小标题", "", "hash", "heading2", "⌥ ⌘ 2"}, {"引用", "❝", "", "quote", ""},
		} {
			b := writingButton("选区"+item.label, item.icon, "", item.key, func() { ed.command(item.cmd) })
			b.Style(s.MinWidth(0), s.Width(0), s.Grow(1), s.Padding(0, 3), s.Dynamic(func() s.Attr {
				if ed.marked(item.cmd) {
					return s.Background(paper.Mix(violet, .20))
				}
				return s.Background(writingRaised(insetColor))
			}), s.Hover(s.Background(white)))
			if item.caption != "" {
				b.Children(func() {
					ui.Text(item.caption).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(ink),
						s.Italic(item.cmd == "italic"), s.Strikethrough(item.cmd == "strikethrough"))
				})
			}
		}
	})
}

func (ed *sheetEditor) marked(cmd string) bool {
	i, j := ed.TextSelection()
	i, j = min(i, j), max(i, j)
	doc := ed.page.doc.Text()
	a, _ := doc.ParagraphRange(i)
	switch cmd {
	case "heading2", "quote":
		line := strings.TrimLeft(doc.Slice(a, min(a+12, doc.Len())).String(), " \t")
		if cmd == "quote" {
			return strings.HasPrefix(line, "> ")
		}
		return strings.HasPrefix(line, "## ")
	}
	mark := map[string]string{"bold": "**", "italic": "*", "code": "`", "strikethrough": "~~"}[cmd]
	n := len(mark)
	if n == 0 || i < n || j+n > doc.Len() {
		return false
	}
	if cmd == "italic" && i >= 2 && j+2 <= doc.Len() && doc.Slice(i-2, i).String() == "**" && doc.Slice(j, j+2).String() == "**" {
		return i >= 3 && doc.Slice(i-3, i).String() == "***"
	}
	return doc.Slice(i-n, i).String() == mark && doc.Slice(j, j+n).String() == mark
}

func (ed *sheetEditor) blockTools(m *blockMenu) {
	count := 4
	if ed.ctx.Size().Peek().Height < 500 {
		count = 3
	}
	height := float32(10 + 34*min(count, len(m.options)))
	ui.Column().Label("段落命令").KeepFocus().Style(ed.toolSurface(236, height, false)).Children(func() {
		m.list = ui.List(m.options, func(c blockAction) string { return c.alias }, func(c blockAction, row ui.ListRow) {
			i := ui.Untrack(row.Index)
			ui.ButtonBase().Label("插入"+c.name).KeepFocus().OnClick(func() { ed.insertBlock(m, i) }).
				Style(s.Width(s.Fill), s.Height(34), s.Padding(0, 8), s.Gap(9), s.Radius(6), s.Justify(s.Start), s.Cursor(s.CursorPointer),
					s.Dynamic(func() s.Attr {
						if m.index.Get() == i {
							return s.Background(paper.Mix(violet, .17))
						}
						return s.Background(writingRaised(insetColor))
					}),
					s.Hover(s.Background(white))).Children(func() {
				ui.Text(c.preview).Style(s.Width(28), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(deep))
				ui.Text(c.name).Style(s.FontSize(14), s.TextColor(ink))
				spacer()
				ui.Text("/"+strings.Fields(c.alias)[0]).Style(s.FontSize(12), s.TextColor(gray))
			})
		}).EstimatedRowHeight(34)
		m.list.Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0))
	})
}
