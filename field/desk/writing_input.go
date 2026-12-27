package main

import (
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// A page outlives its column. The document is plain Markdown, including
// punctuation, CRLFs and empty paragraphs. Typesetting only affects spans
// passed to the renderer. Never round-trip a draft through a serializer.
type writingPage struct {
	doc    *richtext.Document
	scroll *ui.ScrollState
	center *ui.Signal[bool]
	source string
}

// Journal and review sections grow inside another scroll view. Their
// existing text areas and the paged editor use the same edit commands.
type sheetEditor struct {
	ui.Element
	ctx                   *ui.Context
	area                  *ui.TextAreaElement
	page                  *writingPage
	sheet                 *sheetDraft
	links                 *wikiHost
	changed               func()
	composition, dragging *ui.Signal[bool]
	typed                 bool
	style                 writingStyle
	popup                 writingPopup
	caret                 writingCaret
	titleCaret            writingCaret
}

func sheetArea(area *ui.TextAreaElement) *sheetEditor {
	return &sheetEditor{Element: area.Element, area: area}
}

func (ed *sheetEditor) Composing() bool {
	if ed.area != nil {
		return ed.area.Composing()
	}
	return ed.composition.Peek()
}

func (ed *sheetEditor) TextSelection() (int, int) {
	if ed.area != nil {
		return ed.area.TextSelection()
	}
	return ed.page.doc.Selection()
}

func (ed *sheetEditor) SetTextSelection(a, b int) {
	if ed.area != nil {
		ed.area.SetTextSelection(a, b)
	} else if !ed.Composing() {
		ed.page.doc.SetSelection(a, b)
	}
}

func (ed *sheetEditor) ReplaceText(a, b int, text string) {
	c := min(a, b) + utf8.RuneCountInString(text)
	ed.replace(a, b, text, c, c)
}

// Store both ends in the undo step itself, including the inside of a
// freshly inserted pair. Redo then leaves a usable insertion point.
func (ed *sheetEditor) replace(a, b int, text string, anchor, caret int) {
	if ed.Composing() {
		return
	}
	if ed.area != nil {
		ed.area.ReplaceText(a, b, text)
		ed.area.SetTextSelection(anchor, caret)
		return
	}
	ed.typed = false
	ed.page.doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(a, b, text, richtext.Attributes{})
		e.Select(anchor, caret)
	})
	ed.commit()
}

func (ed *sheetEditor) commit() {
	p := ed.page
	src := p.doc.Text().String()
	if src != p.source {
		p.source = src
		ed.sheet.text.Set(src)
		ed.changed()
	}
}

func (p *writingPage) importSource(src string, a, b int) {
	if p.source == src {
		return
	}
	// A template edit or a batch replacement made while this document
	// wasn't mounted is one whole undoable step.
	p.doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(0, e.Text().Len(), src, richtext.Attributes{})
		e.Select(a, b)
	})
	p.source = src
}

func (d *sheetDraft) openPage() *writingPage {
	if d.page == nil {
		src := d.text.Peek()
		d.page = &writingPage{doc: richtext.NewDocument(richtext.NewText(src)), source: src, scroll: ui.NewScrollState(), center: ui.NewSignal(false)}
	}
	d.page.importSource(d.text.Peek(), d.start, d.end)
	return d.page
}

func (a *state) pageInputs(links *wikiHost, measure func() proseLayout, changed func(), focus bool) {
	d, ts := links.doc, links.session
	titleLabel, label, hint := "标题 · "+d.id, "正文 · "+d.id, "写下你的想法…"
	if ts != nil {
		titleLabel, label = "文稿标题", "文稿正文"
		p := ts.prose
		d.inTitle, d.titleStart, d.titleEnd = p.titleFocus, p.titleStart, p.titleEnd
		switch ts.kind.Peek() {
		case "track":
			hint = "写下最近的进展…"
		case "activity":
			hint = "发生了什么？"
		case "todo":
			hint = "补充细节…"
		case "goal":
			hint = "希望看到怎样的变化？"
		case "event":
			hint = "地点、准备事项或备注…"
		}
	}
	activate := func(title bool) {
		d.inTitle = title
		if ts == nil {
			a.writer.selectDraft(d)
		} else {
			ts.prose.titleFocus = title
		}
	}
	title := ui.TextAreaBase(d.title).Lines(1, 3).Placeholder("标题").OnChange(changed)
	d.heading = title
	if ts != nil {
		ts.prose.heading = title
	}
	menu := func(k ui.TextKey) bool {
		return ts != nil && ts.prose.create != nil && ts.prose.create.menuKey(k)
	}
	title.OnTextKey(func(k ui.TextKey) bool {
		if title.Composing() {
			return false
		}
		if menu(k) {
			return true
		}
		if k.Mods == 0 && (k.Key == ui.KeyEnter || k.Key == ui.KeyTab || k.Key == ui.KeyDown) {
			if k.Key == ui.KeyDown {
				_, end := title.TextSelection()
				if end < utf8.RuneCountInString(d.title.Peek()) {
					return false
				}
			}
			if k.Key != ui.KeyTab {
				d.editor.SetTextSelection(0, 0)
			}
			d.editor.Focus()
			return true
		}
		return false
	})
	title.OnPaste(func(text string) bool {
		if !strings.ContainsAny(text, "\r\n") {
			return false
		}
		i, j := title.TextSelection()
		title.ReplaceText(i, j, strings.Join(strings.FieldsFunc(text, func(r rune) bool { return r == '\r' || r == '\n' }), " "))
		return true
	})
	title.Label(titleLabel).OnFocus(func(on bool) {
		if on {
			activate(true)
		}
	}).FocusRing(false).Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Padding(2), s.Dynamic(func() s.Attr {
		size := measure().title
		return s.Of(s.MinHeight(s.Px(size*1.33)), s.FontSize(size))
	}), s.FontWeight(s.Semibold), s.LineHeight(1.30), s.TextColor(ink))
	ui.Box().Style(s.NoShrink(true), s.Dynamic(func() s.Attr {
		if measure().short {
			return s.Height(9)
		}
		return s.Height(18)
	}))

	p := d.openPage()
	ed := &sheetEditor{ctx: ui.Current(), page: p, sheet: d, links: links, changed: changed, composition: ui.NewSignal(false), dragging: ui.NewSignal(false)}
	d.editor = ed
	ed.style.init(ed, measure)
	ed.popup.init()
	layout := ui.Untrack(measure)
	if ts != nil && ts.creating {
		hint = "写点什么，或输入 / 选择段落格式…"
	}
	opts := richtext.EditorOptions{
		Label: label, Placeholder: hint, NoMarkdown: true, FontSize: layout.size, LineHeight: layout.leading,
		Theme:    &richtext.Theme{Text: body, Muted: gray, Caret: s.Transparent, Selection: violet.Alpha(.25)},
		OnChange: ed.commit, Spans: ed.style.spans, SpansVersion: ed.style.version, Space: ed.style.space,
		OnCommand: ed.command, Menu: ed.menu, OnLink: func(string) {},
		OnKey: func(key ui.Key, mods ui.Modifiers) bool {
			k := ui.TextKey{Key: key, Mods: mods}
			if ed.Composing() {
				return true
			}
			return menu(k) || ed.onKey(k)
		},
	}
	ed.Element = richtext.EditorBase(p.doc, opts).TrackScroll(p.scroll).FocusRing(false).
		Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Dynamic(func() s.Attr {
			tail := float32(0)
			if p.center.Get() {
				tail = min(315, max(48, (ed.ctx.Size().Get().Height-300)*.49))
			}
			return s.Padding(0, 2, tail, 2)
		}))
	ed.Draw(ed.style.paint)
	ed.attachCaret()
	ed.attachTitleCaret(title, measure)
	ui.Effect(func() {
		p.scroll.Y()
		p.scroll.MaxY()
		p.doc.Selection()
		ed.Repaint()
	})
	// Observe the input before it reaches the native text client. Never
	// change the selection (which would end its marked text) in this hook.
	ed.ObserveInput(func(ev ui.InputEvent) {
		ed.typed = ev.Kind == ui.InputText || ev.Kind == ui.InputKeyDown && (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete)
		if ed.caret.observeIME(ev) {
			ed.composition.Set(ed.caret.marked)
			ed.Repaint()
		}
	})
	var task bool
	var down ui.Point
	ed.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			// MyGo commits the marked run on a primary press, including
			// when the platform delivered no composition-end event.
			if ev.Button == 0 && ed.Composing() {
				ed.caret.mark(false)
				ed.composition.Set(false)
			}
			// A single click retargets the moving caret. A drag owns its
			// selection immediately, including the frame of the release.
			ed.caret.direct = ev.Button != 0 || ev.Clicks > 1
			ed.dragging.Set(true)
			down = ev.Window
			task = ev.Button == 0 && ev.Mods == 0 && ev.Clicks <= 1 && ed.overCheckbox(ev.X, ev.Y)
		case ui.PointerRelease, ui.PointerCancel:
			ed.dragging.Set(false)
			dx, dy := ev.Window.X-down.X, ev.Window.Y-down.Y
			if ev.Kind == ui.PointerCancel || dx*dx+dy*dy > 4 {
				ed.caret.direct = true
			}
			if task && ev.Kind == ui.PointerRelease && dx*dx+dy*dy < 16 && !ed.Composing() {
				ed.toggleTask(true)
			}
			task = false
		}
	})
	// The rich editor owns its OnFocus handler (caret blink, IME). A
	// watcher can follow it without replacing that handler.
	ui.Watch(ed.Focused, func(on, prev bool) {
		if on {
			activate(false)
		} else if prev {
			ed.caret.mark(false)
			ed.composition.Set(false)
			ed.dragging.Set(false)
		}
	})
	ui.Watch(d.text.Get, func(src, _ string) {
		if !ed.Composing() {
			p.importSource(src, d.start, d.end)
		}
	})
	ui.OnCleanup(func() {
		if d.editor == ed {
			d.rememberCursor()
			d.editor, d.heading = nil, nil
			if ts != nil {
				ts.prose.heading = nil
				ts.prose.titleStart, ts.prose.titleEnd = d.titleStart, d.titleEnd
			}
		}
	})
	title.SetTextSelection(d.titleStart, d.titleEnd)
	if focus {
		if d.inTitle {
			title.Focus()
		} else {
			ed.Focus()
		}
	}
	ed.SetTextSelection(d.start, d.end)
	links.bind(ed)
	ed.attachTools()
}
