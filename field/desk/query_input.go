package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// The canvas itself receives committed input when the search field is dormant.
// Keep pre-edit text here so focusing the search box never interrupts an IME.
type queryFirstKey struct {
	a     *state
	text  string
	caret ui.TextInputRange
}

func (q *queryFirstKey) TextForRange(r ui.TextInputRange) (string, ui.TextInputRange) {
	start := ui.UTF16ByteOffset(q.text, max(0, r.Start))
	end := ui.UTF16ByteOffset(q.text, max(r.Start, r.End))
	return q.text[start:end], ui.TextInputRange{Start: ui.UTF16Len(q.text[:start]), End: ui.UTF16Len(q.text[:end])}
}
func (q *queryFirstKey) Selection() ui.TextInputSelection {
	return ui.TextInputSelection{Range: q.caret}
}
func (q *queryFirstKey) MarkedRange() (ui.TextInputRange, bool) {
	return ui.TextInputRange{End: ui.UTF16Len(q.text)}, q.text != ""
}
func (q *queryFirstKey) SetMarkedText(_ *ui.TextInputRange, s string, caret ui.TextInputRange) {
	q.text = s
	q.caret = caret
	q.a.query.marked = s
	q.a.repaint()
}
func (q *queryFirstKey) UnmarkText() {
	q.text = ""
	q.caret = ui.TextInputRange{}
	q.a.query.marked = ""
	q.a.repaint()
}
func (q *queryFirstKey) BoundsForRange(r ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool) {
	b := q.a.query.bar
	if b.W == 0 {
		return ui.Rect{}, ui.TextInputRange{}, false
	}
	return ui.Rect{X: b.X + 40, Y: b.Y + (b.H-20)/2, W: 1, H: 20}, r, true
}
func (*queryFirstKey) IndexForPoint(ui.Point) (int, bool) { return 0, false }
func (q *queryFirstKey) ReplaceText(_ *ui.TextInputRange, text string) {
	a := q.a
	composing := q.text != ""
	q.UnmarkText()
	consumed := a.query.consumed
	a.query.consumed = ""
	if !composing && consumed != "" && strings.EqualFold(text, consumed) && ui.Current().Now().Sub(a.query.keyTime) < 150*time.Millisecond {
		return
	}
	if a.modal.Peek() != "" || a.typing.Peek() || strings.TrimSpace(text) == "" || text == "/" {
		return
	}
	a.search()
	a.find.Set(text)
	a.queryChanged()
}

// On WASM, a handled keydown can still be followed by a beforeinput event.
// Suppress its matching character only; paste and IME commits remain intact.
func (a *state) queryShortcut(e ui.KeyEvent) bool {
	q := &a.query
	q.consumed = ""
	if !a.shortcut(e) {
		return false
	}
	if e.Mods&(ui.Ctrl|ui.Super|ui.Alt) == 0 {
		switch e.Key {
		case ui.Key0:
			q.consumed = "0"
		case ui.KeyBracketLeft:
			q.consumed = "["
		case ui.KeyBracketRight:
			q.consumed = "]"
		case ui.KeySlash:
			q.consumed = "/"
		case ui.KeyT:
			q.consumed = "t"
		case ui.KeyP:
			q.consumed = "p"
		case ui.KeyF:
			q.consumed = "f"
		case ui.KeyE:
			q.consumed = "e"
		case ui.KeyL:
			q.consumed = "l"
		}
		q.keyTime = ui.Current().Now()
	}
	return true
}
