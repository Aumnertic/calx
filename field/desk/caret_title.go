package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TextArea exposes line breaks, but not its bidi or soft-wrap affinity.
// Use its system shaper for one unambiguous row. If the caret could
// occupy either side of a break, the native editor paints it instead.
// Exactly one of the two paths owns the ink.
func (ed *sheetEditor) attachTitleCaret(title *ui.TextAreaElement, measure func() proseLayout) {
	c := &ed.titleCaret
	c.front, c.color = ed.caret.front, ed.caret.color
	lines := title.TrackLines()
	// The title signal excludes marked text. Shape that temporary run
	// in place, but keep its caret separate so arrow keys within the
	// same Pinyin string do not require another text layout.
	preedit := ui.NewSignal("")
	var offset int
	layout := ui.NewMemo(func() *ui.TextLayout {
		if !title.Focused() || ed.ctx.Direction() == ui.RightToLeft {
			return nil
		}
		text := ed.sheet.title.Get()
		mark := preedit.Get()
		if len(text)+len(mark) > 4096 || len(lines.Get().Rows(0)) > 1 {
			return nil
		}
		if mark != "" {
			a, b := title.TextSelection()
			runes := []rune(text)
			if a != b || a < 0 || a > len(runes) {
				return nil
			}
			text = string(runes[:a]) + mark + string(runes[a:])
		}
		if strings.ContainsAny(text, "\n\r") {
			return nil
		}
		// Preserve spaces exactly as in the editing client, including a
		// trailing space after the last visible word.
		style := s.Of(s.FontSize(measure().title), s.FontWeight(s.Semibold), s.LineHeight(1.30))
		params := ed.ctx.ShapeText(text, style, 0).Params
		params.KeepSpaces = true
		l := ed.ctx.TextSystem().Layout(params)
		for _, row := range l.Lines {
			for _, g := range row.Glyphs {
				if g.RTL {
					return nil
				}
			}
		}
		return l
	})
	title.Style(s.CaretWidth(2), s.Dynamic(func() s.Attr {
		if layout.Get() == nil {
			return s.CaretColor(c.color)
		}
		return s.CaretColor(s.Transparent)
	}))
	title.ObserveInput(func(ev ui.InputEvent) {
		if c.observeIME(ev) {
			if c.marked {
				offset = draftCursor(ev.Caret, ev.Text)
				preedit.Set(ev.Text)
			} else {
				offset = 0
				preedit.Set("")
			}
			title.Repaint()
		} else if ev.Kind == ui.InputPointerDown || ev.Kind == ui.InputPointerUp {
			title.Repaint()
		}
	})
	// Clicking or changing the selection can end a native composition
	// without dispatching a final InputCompose event.
	ui.Watch(func() bool { return title.Focused() && title.Composing() }, func(on, _ bool) {
		if !on {
			c.mark(false)
			offset = 0
			preedit.Set("")
		}
	})
	ui.Effect(func() {
		c.front.Get()
		layout.Get()
		lines.Get()
		title.Repaint()
	})
	title.DrawOver(func(p *ui.Painter, area ui.Rect) {
		if ed.sheet.heading != title || !c.front.Peek() || !title.Focused() {
			c.shown = false
			return
		}
		l := layout.Peek()
		a, b := title.TextSelection()
		if l == nil || a != b {
			c.shown = false
			return
		}
		x, y, h := l.Caret(a + offset)
		metrics := lines.Peek()
		size := l.Params.Style.Size
		if h <= 0 {
			h = size * 1.30
		}
		row := ui.Rect{X: metrics.Origin.X + x - metrics.ScrollX, Y: metrics.Origin.Y + y - metrics.ScrollY, H: h}
		still := p.ReduceMotion() || ed.links.a.field.Settings.ReducedMotion
		c.paintWithMotion(p, area, caretShape(row, size), a, b, uint64(len(l.Runes)), still, ed.links.a.field.Settings.CaretMotion)
	})
}
