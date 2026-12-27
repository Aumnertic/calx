package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

type writingFinder struct {
	a                                               *state
	room                                            *writingRoom
	single                                          *textSession
	active, target                                  *sheetDraft
	heading                                         *renameHeading
	docs                                            []rewriteDocument
	book                                            *wikiBook
	open, all, regex, exact, whole                  *ui.Signal[bool]
	mode, query, replacement, filter, name, message *ui.Signal[string]
	plan                                            *ui.Signal[*rewritePreview]
	omit                                            map[int]bool
	revision, index                                 *ui.Signal[int]
	list                                            *ui.ListElement[int, int]
	undo                                            []rewriteChange
}

func (a *state) findInWriting(room *writingRoom, single *textSession) *writingFinder {
	finder := &writingFinder{a: a, room: room, single: single,
		open: ui.NewSignal(false), all: ui.NewSignal(false), regex: ui.NewSignal(false),
		exact: ui.NewSignal(false), whole: ui.NewSignal(false), mode: ui.NewSignal("find"),
		query: ui.NewSignal(""), replacement: ui.NewSignal(""), filter: ui.NewSignal(""),
		name: ui.NewSignal(""), message: ui.NewSignal(""),
		plan: ui.NewSignal(&rewritePreview{}), revision: ui.NewSignal(0), index: ui.NewSignal(0)}
	ui.Dialog(finder.open, finder.dialog)
	for _, mod := range []ui.Modifiers{ui.Super, ui.Ctrl} {
		ui.Shortcut(mod|ui.Shift, ui.KeyH, func() { finder.begin("find") })
		if single != nil {
			ui.Shortcut(mod, ui.KeyF, func() { finder.begin("find") })
			ui.Shortcut(mod|ui.Shift, ui.KeyO, func() { finder.begin("headings") })
		}
	}
	return finder
}

func (f *writingFinder) documents() []*sheetDraft {
	if f.room != nil {
		return f.room.docs
	}
	return []*sheetDraft{f.single.prose.sheet}
}

func (f *writingFinder) snapshot() {
	f.docs = nil
	f.book = nil
	for _, d := range f.documents() {
		f.docs = append(f.docs, snapshotWriting(d))
	}
}

func (f *writingFinder) begin(mode string) {
	if f.open.Peek() {
		return
	}
	if f.single != nil {
		if f.single.composing() {
			return
		}
		f.active = f.single.prose.sheet
	} else {
		if f.room.focused.composing() || f.room.panel.Peek() != "" {
			return
		}
		f.active = f.room.focused
	}
	f.snapshot()
	d := f.active
	f.target = d
	f.heading = nil
	f.name.Set(d.title.Peek())
	f.mode.Set(mode)
	f.all.Set(f.room != nil && mode != "headings")
	f.filter.Set("")
	f.message.Set("")
	if f.room != nil && f.room.find.Peek() != "" {
		f.query.Set(f.room.find.Peek())
	} else if d.start != d.end {
		src := []rune(d.text.Peek())
		term := string(src[min(d.start, d.end, len(src)):min(max(d.start, d.end), len(src))])
		if len(term) <= 320 && !strings.ContainsAny(term, "\r\n") {
			f.query.Set(term)
		}
	}
	f.open.Set(true)
}

func (f *writingFinder) rename(heading *renameHeading) {
	f.heading = heading
	f.target = f.active
	if heading != nil {
		f.target = heading.doc
		f.name.Set(heading.name)
	} else {
		f.name.Set(f.target.title.Peek())
	}
	f.all.Set(f.room != nil)
	f.mode.Set("rename")
	f.refresh()
}

func (f *writingFinder) refresh() {
	docs := f.docs
	if !f.all.Peek() {
		target := f.active
		if f.mode.Peek() == "rename" {
			target = f.target
		}
		for i, d := range docs {
			if d.doc == target {
				docs = docs[i : i+1]
				break
			}
		}
	}
	var p rewritePreview
	switch f.mode.Peek() {
	case "headings":
		p = planHeadings(docs, f.filter.Peek())
	case "rename":
		if f.book == nil {
			f.book = newWikiBook(&f.a.field, f.documents()...)
		}
		p = planRename(docs, f.book, f.target, f.heading, f.name.Peek())
	default:
		p = planReplacements(docs, rewriteRule{query: f.query.Peek(), replacement: f.replacement.Peek(), regex: f.regex.Peek(), whole: f.whole.Peek(), exact: f.exact.Peek()})
	}
	f.omit = map[int]bool{}
	f.message.Set("")
	f.index.Set(0)
	f.plan.Set(&p)
}

func (f *writingFinder) selected(p *rewritePreview) int {
	count := 0
	for i, h := range p.hits {
		if h.before != h.after && (h.required || !f.omit[i]) {
			count++
		}
	}
	return count
}

func (f *writingFinder) toggle(i int) {
	f.omit[i] = !f.omit[i]
	f.revision.Set(f.revision.Peek() + 1)
}

func (f *writingFinder) selectAll(on bool) {
	f.omit = map[int]bool{}
	if !on {
		for i, hit := range f.plan.Peek().hits {
			if !hit.required {
				f.omit[i] = true
			}
		}
	}
	f.revision.Set(f.revision.Peek() + 1)
}

// Validate the entire batch before touching one signal. In particular, an
// undo may outlive a document close, edit or remount. Never overwrite new
// input in another column just because the first one is still unchanged.
func (f *writingFinder) commit(changes []rewriteChange, reverse bool) error {
	open := f.documents()
	for _, pair := range changes {
		expected := pair.before
		if reverse {
			expected = pair.after
		}
		d := expected.doc
		if !slices.Contains(open, d) || d.composing() || d.title.Peek() != expected.title || d.text.Peek() != expected.body {
			return errors.New("文稿已改动或关闭，未更改任何文稿")
		}
	}
	for _, pair := range changes {
		next := pair.after
		if reverse {
			next = pair.before
		}
		d := next.doc
		if d.title.Peek() != next.title {
			title := d.title.Peek()
			n := utf8.RuneCountInString(title)
			switch {
			case d.heading != nil:
				d.heading.ReplaceText(0, n, next.title)
			case f.single != nil && f.single.prose.heading != nil:
				f.single.prose.heading.ReplaceText(0, n, next.title)
			default:
				d.title.Set(next.title)
			}
		}
		if d.text.Peek() != next.body {
			if d.editor != nil {
				d.editor.ReplaceText(0, utf8.RuneCountInString(d.text.Peek()), next.body)
			} else {
				d.text.Set(next.body)
			}
		}
		d.start, d.end = next.start, next.end
		if d.editor != nil {
			d.editor.SetTextSelection(d.start, d.end)
		}
	}
	if f.room != nil {
		f.a.deskChanged()
	}
	return nil
}

func (f *writingFinder) apply() {
	p := f.plan.Peek()
	if f.mode.Peek() == "headings" || p.diagnostic != "" {
		return
	}
	changes := p.changes(f.omit)
	if len(changes) == 0 {
		f.message.Set("没有可替换的内容")
		return
	}
	if err := f.commit(changes, false); err != nil {
		f.message.Set(err.Error())
		return
	}
	// Keep only the latest batch. Older edits remain in the individual
	// native controls' histories without retaining every full document.
	f.undo = changes
	count := f.selected(p)
	f.snapshot()
	if f.mode.Peek() == "rename" {
		f.heading = nil
		f.target = f.active
		f.mode.Set("headings")
	}
	f.refresh()
	f.message.Set(fmt.Sprintf("已修改 %d 篇草稿、%d 处，尚未保存", len(changes), count))
}

func (f *writingFinder) undoLast() {
	if len(f.undo) == 0 {
		return
	}
	changes := f.undo
	if err := f.commit(changes, true); err != nil {
		f.message.Set(err.Error())
		return
	}
	f.undo = nil
	f.snapshot()
	if f.mode.Peek() == "rename" {
		f.heading = nil
		f.target = f.active
		f.mode.Set("headings")
	}
	f.refresh()
	f.message.Set("已撤销上一批修改")
}

func (f *writingFinder) jump(i int) {
	p := f.plan.Peek()
	if i < 0 || i >= len(p.hits) {
		return
	}
	match := p.hits[i]
	d := match.doc
	lo, hi := match.start, match.end
	if match.heading != nil {
		lo = match.heading.offset
		hi = lo
	}
	f.open.Set(false)
	if f.room != nil {
		index := slices.Index(f.room.docs, d)
		if index >= 0 {
			f.room.reveal(index, lo, hi)
		}
	} else {
		f.single.prose.titleFocus = false
		f.single.prose.reading.Set(false)
		d.start, d.end = lo, hi
		if d.editor != nil {
			d.editor.SetTextSelection(lo, hi)
			d.editor.Focus()
		}
	}
}

func (f *writingFinder) handleKey(k ui.TextKey) bool {
	n := len(f.plan.Peek().hits)
	if n == 0 {
		return false
	}
	i := f.index.Peek()
	switch k.Key {
	case ui.KeyUp:
		i = (i - 1 + n) % n
	case ui.KeyDown:
		i = (i + 1) % n
	case ui.KeyEnter:
		if f.mode.Peek() != "rename" {
			f.jump(i)
		}
		return true
	default:
		return false
	}
	f.index.Set(i)
	if f.list != nil {
		f.list.ScrollTo(i, 0)
	}
	return true
}
