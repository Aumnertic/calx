package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

type wikiScreen struct {
	mode, id string
	ref      wikiRef
}

type wikiInline struct {
	fragment wikiRef
	items    []wikiCandidate
	selected *ui.Signal[int]
	list     *ui.ListElement[wikiCandidate, int]
}

// The picker, browser and inline completion share one source. A comparison
// on the desk may mount another source with a separate selection and trail.
type wikiHost struct {
	a         *state
	doc       *sheetDraft
	session   *textSession // absent for a desk column
	book      *wikiBook
	original  string
	screen    *ui.Signal[wikiScreen]
	trail     []wikiScreen
	inline    *ui.Signal[*wikiInline]
	chosen    map[string]bool
	selection *ui.Signal[int]
	message   *ui.Signal[string]
}

func (a *state) wikiFor(d *sheetDraft, ts *textSession) *wikiHost {
	h := &wikiHost{a: a, doc: d, session: ts, screen: ui.NewSignal(wikiScreen{}),
		inline: ui.NewSignal[*wikiInline](nil), selection: ui.NewSignal(0), message: ui.NewSignal("")}
	ui.DialogFor(h.screen, h.dialog)
	return h
}

func (h *wikiHost) snapshot() {
	if h.session != nil {
		h.book = newWikiBook(&h.a.field, h.doc)
	} else {
		h.book = newWikiBook(&h.a.field, h.a.writer.docs...)
	}
	h.original = h.doc.text.Peek()
}

func (h *wikiHost) start() {
	if h.screen.Peek().mode != "" {
		return
	}
	h.inline.Set(nil)
	if h.session == nil {
		h.a.writer.selectDraft(h.doc)
	}
	h.doc.rememberCursor()
	h.snapshot()
	h.chosen = map[string]bool{}
	h.selection.Set(0)
	h.message.Set("")
	h.trail = nil
}

func (h *wikiHost) show(next wikiScreen) {
	prev := h.screen.Peek()
	if prev == next {
		return
	}
	if prev.mode != "" {
		h.trail = append(h.trail, prev)
	}
	h.message.Set("")
	h.screen.Set(next)
}

func (h *wikiHost) back() {
	if n := len(h.trail); n > 0 {
		h.screen.Set(h.trail[n-1])
		h.trail = h.trail[:n-1]
		h.message.Set("")
	} else {
		h.dismiss()
	}
}

func (h *wikiHost) dismiss()  { h.screen.Set(wikiScreen{}) }
func (h *wikiHost) overview() { h.start(); h.show(wikiScreen{mode: "links"}) }

func (h *wikiHost) inspect(source string, ref wikiRef) {
	h.start()
	ids := h.book.resolve(source, ref)
	if len(ids) == 1 {
		if ref.section == "" {
			h.show(wikiScreen{mode: "read", id: ids[0], ref: ref})
			return
		}
		if _, ok := h.book.pages[ids[0]].heading(ref.section); ok {
			h.show(wikiScreen{mode: "read", id: ids[0], ref: ref})
			return
		}
	}
	if source == h.doc.id {
		h.show(wikiScreen{mode: "repair", id: source, ref: ref})
	} else {
		h.show(wikiScreen{mode: "inspect", id: source, ref: ref})
	}
}

func (h *wikiHost) insert() {
	h.start()
	i, j := h.doc.start, h.doc.end
	if j < i {
		i, j = j, i
	}
	text := []rune(h.original)
	i, j = min(i, len(text)), min(j, len(text))
	label := string(text[i:j])
	if strings.ContainsAny(label, "\r\n") {
		h.show(wikiScreen{mode: "links"})
		h.message.Set("请选择一行以内的文字")
		return
	}
	h.show(wikiScreen{mode: "insert", ref: wikiRef{start: i, end: j, alias: label}})
}

// Only replace the selected source range; reading a reference, inspecting
// a conflict or accepting an association must not rewrite any Markdown.
func (h *wikiHost) replace(ref wikiRef, c wikiCandidate) {
	d := h.doc
	if h.original != d.text.Peek() || d.composing() {
		h.message.Set("正文已变化，请重新选择内链")
		return
	}
	text := h.book.spelling(c, ref)
	end := ref.start + utf8.RuneCountInString(text)
	h.inline.Set(nil)
	h.dismiss()
	d.start, d.end = end, end
	if d.editor != nil {
		d.editor.ReplaceText(ref.start, ref.end, text)
		d.editor.SetTextSelection(end, end)
		d.editor.Focus()
	} else {
		src := []rune(h.original)
		d.text.Set(string(src[:ref.start]) + text + string(src[ref.end:]))
		if h.session != nil {
			h.session.prose.titleFocus = false
			h.session.prose.reading.Set(false)
		} else if d.reading {
			h.a.writer.toggleReading(d)
		}
	}
	if h.session == nil {
		h.a.deskChanged()
	}
}

func (h *wikiHost) onKey(k ui.TextKey) bool {
	d := h.doc
	if k.Mods == ui.Super || k.Mods == ui.Ctrl {
		switch k.Key {
		case ui.KeyK:
			h.insert()
			return true
		case ui.KeyEnter:
			_, caret := d.editor.TextSelection()
			if ref, ok := wikiAt(d.text.Peek(), caret); ok {
				h.inspect(d.id, ref)
			} else {
				h.overview()
			}
			return true
		}
	}
	if k.Key == ui.KeyL && (k.Mods == ui.Shift|ui.Ctrl || k.Mods == ui.Shift|ui.Super) {
		h.overview()
		return true
	}
	if pending := h.inline.Peek(); pending != nil && k.Mods == 0 {
		n := len(pending.items)
		i := pending.selected.Peek()
		switch k.Key {
		case ui.KeyEscape:
			h.inline.Set(nil)
			return true
		case ui.KeyUp, ui.KeyDown:
			if n == 0 {
				return false
			}
			if k.Key == ui.KeyUp {
				i = (i - 1 + n) % n
			} else {
				i = (i + 1) % n
			}
			pending.selected.Set(i)
			if pending.list != nil {
				pending.list.ScrollTo(i, 0)
			}
			return true
		case ui.KeyEnter, ui.KeyTab:
			if i < n {
				h.replace(pending.fragment, pending.items[i])
				return true
			}
		case ui.KeyLeft, ui.KeyRight, ui.KeyHome, ui.KeyEnd:
			h.inline.Set(nil)
		}
	}
	return h.a.writingKey(d, k)
}

func (h *wikiHost) bind(editor *sheetEditor) {
	d := h.doc
	var down ui.Point
	var follow bool
	editor.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			h.inline.Set(nil)
			down = ev.Window
			follow = ev.Button == 0 && ev.Mods&(ui.Ctrl|ui.Super) != 0
		case ui.PointerRelease:
			dx, dy := down.X-ev.Window.X, down.Y-ev.Window.Y
			if follow && dx*dx+dy*dy < 16 && !editor.Composing() {
				i, j := editor.TextSelection()
				if ref, ok := wikiAt(d.text.Peek(), i); ok && i == j {
					h.inspect(d.id, ref)
				}
			}
			follow = false
		case ui.PointerCancel:
			follow = false
		}
	})
	// Watch after the editor has committed the change and advanced the
	// caret. Never claim Tab or Enter while an IME is composing.
	first := true
	ui.Watch(d.text.Get, func(src, previous string) {
		if first {
			first = false
			return
		}
		last := h.inline.Peek()
		h.inline.Set(nil)
		if !editor.Focused() || editor.Composing() || h.screen.Peek().mode != "" {
			return
		}
		i, j := editor.TextSelection()
		if i != j {
			return
		}
		ref, ok := wikiIncomplete(src, i)
		if !ok {
			return
		}
		// The rest of the index cannot change while the same fragment
		// is being typed into this focused source.
		if last != nil && last.fragment.from == ref.from && h.book != nil {
			h.original = src
		} else {
			h.snapshot()
		}
		fragment := src[ref.from+2 : ref.to]
		candidates := h.book.suggest(strings.TrimSuffix(fragment, "]]"), d.id)
		for index := range candidates {
			candidates[index].index = index
		}
		h.inline.Set(&wikiInline{fragment: ref, items: candidates, selected: ui.NewSignal(0)})
	})
	ui.DynamicOn(func() *wikiInline {
		if !editor.Focused() || editor.composition.Get() {
			return nil
		}
		return h.inline.Get()
	}, func(pending *wikiInline) {
		if pending == nil {
			return
		}
		ui.Overlay(func() {
			position := s.Dynamic(func() s.Attr {
				v := editor.ctx.Size().Get()
				count := 3
				if v.Height < 520 {
					count = 2
				}
				height := float32(12 + 33*max(1, min(count, len(pending.items))))
				x, y, width := editor.popupOrigin(408, height, false)
				return s.Of(s.Top(s.Px(max(6, min(y, v.Height-height-6)))), s.Left(s.Px(max(6, min(x, v.Width-width-6)))), s.Width(s.Px(width)))
			})
			ui.Column().Style(s.Position(s.Absolute), position, s.NoShrink(true), s.Radius(10), s.Background(writingRaised(insetColor)), s.Padding(5), s.BorderWidth(1), s.BorderColor(border), s.Shadow(s.BoxShadow{Y: 5, Blur: 28, Color: writingShadow(.52)})).Children(func() {
				if len(pending.items) == 0 {
					ui.Text("没有匹配的条目，按 Esc 保留原文").Style(s.FontSize(12), s.Padding(6), s.TextColor(gray))
					return
				}
				h.candidates(pending, func(c wikiCandidate) { h.replace(pending.fragment, c) }, true)
			})
		})
	})
}

// Projection for reading only. Escape link labels to keep punctuation
// literal. Destinations are locally generated indices, never paths or URLs.
var wikiLabelEscape = strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "*", "\\*", "_", "\\_", "`", "\\`", "<", "\\<", ">", "\\>", "|", "\\|", "~", "\\~")

func wikiReading(src string) (string, []wikiRef) {
	refs := wikiScan(src)
	if len(refs) == 0 {
		return src, nil
	}
	var text strings.Builder
	from := 0
	for i, r := range refs {
		text.WriteString(src[from:r.from])
		text.WriteString("[")
		text.WriteString(wikiLabelEscape.Replace(r.label()))
		fmt.Fprintf(&text, "](calref:%d)", i)
		from = r.to
	}
	text.WriteString(src[from:])
	return text.String(), refs
}

func (h *wikiHost) markdown(id, src, section string, size, leading float32) {
	display, refs := wikiReading(src)
	opts := readingOptions(size, leading)
	if section != "" {
		opts.Anchor = func() string { return markdown.Slug(section) }
	}
	var view *markdown.ViewElement
	opts.OnLink = func(dest string) {
		if key, ok := strings.CutPrefix(dest, "calref:"); ok {
			i, err := strconv.Atoi(key)
			if err == nil && i >= 0 && i < len(refs) {
				h.inspect(id, refs[i])
			}
		} else if strings.HasPrefix(dest, "#") && view != nil {
			view.ScrollToAnchor(dest)
		} else if ui.SafeToOpen(dest) {
			ui.Current().OpenURL(dest)
		}
	}
	view = markdown.View(display, opts)
}
