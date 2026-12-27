package main

import (
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/egoist/mygo/ui/richtext"
)

// Parser coordinates are bytes. The editor, search and undo selections
// count runes. Keep a small index for the conversion at paragraph edges.
type pageLine struct {
	at, runeAt                      int
	text                            string
	level                           int
	code, quote, done, task, bullet bool
	styles                          []pageStyle
}
type pageStyle struct {
	lo, hi int
	look   s.Attr
	marker bool
}

type writingStyle struct {
	editor             *sheetEditor
	measure            func() proseLayout
	parser             *parser.Document
	lines              []pageLine
	source, find       string
	active, generation int
	showAll, editTask  bool
	size               float32
}

func (w *writingStyle) init(ed *sheetEditor, measure func() proseLayout) {
	w.editor, w.measure = ed, measure
	w.parser = parser.New(parser.Default)
	w.active = -1
}

func (w *writingStyle) lineAt(r int) int {
	return sort.Search(len(w.lines), func(i int) bool { return w.lines[i].runeAt > r }) - 1
}

func (w *writingStyle) version() int {
	ed := w.editor
	src, find, size := ed.sheet.text.Get(), "", w.measure().size
	if ed.links.session == nil {
		find = ed.links.a.writer.find.Get()
	}
	if w.lines == nil || src != w.source || find != w.find || size != w.size {
		w.source, w.find, w.size = src, find, size
		w.rebuild()
		w.generation++
	}
	_, caret := ed.page.doc.Selection()
	active := w.lineAt(caret)
	showAll := false
	if ts := ed.links.session; ts != nil {
		showAll = ts.prose.compare.Get() && !ts.prose.zen.Get() && ed.ctx.Size().Get().Width >= 900
	}
	editTask := active >= 0 && w.lines[active].task && caret-w.lines[active].runeAt < 6
	if active != w.active || showAll != w.showAll || editTask != w.editTask {
		w.active, w.showAll, w.editTask = active, showAll, editTask
		w.generation++
	}
	return w.generation
}

func (w *writingStyle) rebuild() {
	src := w.source
	clear(w.lines)
	w.lines = w.lines[:0]
	at, r := 0, 0
	for line := range strings.SplitSeq(src, "\n") {
		w.lines = append(w.lines, pageLine{at: at, runeAt: r, text: line})
		at += len(line) + 1
		r += utf8.RuneCountInString(line) + 1
	}
	w.parser.Set(src)
	from := func(off int) int {
		return sort.Search(len(w.lines), func(i int) bool { return w.lines[i].at > off }) - 1
	}
	// A style may span physical lines, as a quote or emphasis can.
	add := func(a, b int, look s.Attr, marker bool) {
		if a < 0 || b > len(src) || a >= b {
			return
		}
		for i := from(a); i < len(w.lines) && w.lines[i].at < b; i++ {
			line := &w.lines[i]
			lo, hi := max(0, a-line.at), min(len(line.text), b-line.at)
			if lo < hi {
				line.styles = append(line.styles, pageStyle{lo, hi, look, marker})
			}
		}
	}
	accent := writingForeground(deep, paper)
	mono := s.Of(s.Font("monospace"), s.FontSize(w.size*.91), s.TextColor(writingForeground(deep, insetColor)), s.Background(violet.Alpha(.105)))
	dim := s.TextColor(writingForeground(gray, paper))
	mark := s.Of(s.TextColor(gray), s.FontWeight(s.Regular), s.FontSize(w.size*.77))
	for i := 1; i < w.parser.Len(); i++ {
		b := w.parser.Block(i)
		start := from(b.Start)
		switch b.Kind {
		case parser.Heading:
			line := &w.lines[start]
			line.level = b.Level
			t := line.text
			stripped := strings.TrimLeft(t, " \t")
			prefix := len(stripped) - len(strings.TrimLeft(stripped, "#"))
			if prefix > 0 && len(stripped) > prefix && (stripped[prefix] == ' ' || stripped[prefix] == '\t') {
				a := line.at + len(t) - len(stripped)
				add(a, a+prefix+1, mark, true)
			}
		case parser.CodeBlock, parser.Quote:
			for k := start; k < len(w.lines) && w.lines[k].at < b.End; k++ {
				if b.Kind == parser.CodeBlock {
					w.lines[k].code = true
				} else {
					line := &w.lines[k]
					line.quote = true
					if strings.HasPrefix(line.text, "> ") {
						add(line.at, line.at+2, mark, true)
					}
				}
			}
		case parser.Item:
			line := &w.lines[start]
			line.done = b.Task == parser.Checked
			if _, n, kind := listMarker(strings.TrimLeft(line.text, " \t")); n > 0 {
				pos := line.at + len(line.text) - len(strings.TrimLeft(line.text, " \t"))
				line.task = pos == line.at && kind == "- [ ] "
				line.bullet = pos == line.at && kind == "- "
				add(pos, pos+n, s.Of(s.TextColor(accent), s.FontWeight(s.Medium), s.Strikethrough(false)), line.task || line.bullet)
			}
		case parser.ThematicBreak:
			add(b.Start, b.End, dim, false)
		case parser.Table:
			add(b.Start, b.End, s.Of(s.Font("monospace"), s.FontSize(w.size*.92)), false)
		}
		for _, in := range w.parser.Inlines(i) {
			a, z, n := in.Start, in.End, 0
			switch in.Kind {
			case parser.Code:
				n = 1
				add(a, z, mono, false)
			case parser.Emphasis:
				n = 1
				add(a, z, s.Of(s.Italic(true), s.TextColor(ink)), false)
			case parser.Strong:
				n = 2
				add(a, z, s.Of(s.FontWeight(s.Bold), s.TextColor(ink)), false)
			case parser.Strikethrough:
				n = 2
				add(a, z, s.Of(dim, s.Strikethrough(true)), false)
			case parser.Link:
				add(a, z, s.Of(s.TextColor(accent), s.Underline(true)), false)
			}
			if n > 0 && z-a >= 2*n && a >= 0 && z <= len(src) && strings.ContainsRune("*_`~", rune(src[a])) && src[z-1] == src[a] {
				add(a, a+n, mark, true)
				add(z-n, z, mark, true)
			}
		}
	}
	for _, ref := range wikiScan(src) {
		add(ref.from, ref.to, s.Of(s.TextColor(accent), s.Background(violet.Alpha(.085))), false)
		add(ref.from, ref.from+2, mark, true)
		add(ref.to-2, ref.to, mark, true)
	}
	if w.find != "" {
		hit := s.Of(s.TextColor(ink), s.Background(paper.Mix(violet, .24)))
		for _, m := range writingMatches(src, w.find) {
			for i := w.lineAt(m.start); i < len(w.lines) && w.lines[i].runeAt < m.end; i++ {
				line := &w.lines[i]
				rs := []rune(line.text)
				a, b := max(0, m.start-line.runeAt), min(len(rs), m.end-line.runeAt)
				if a < b {
					line.styles = append(line.styles, pageStyle{len(string(rs[:a])), len(string(rs[:b])), hit, false})
				}
			}
		}
	}
}

// MyGo calls this only for paragraphs it is laying out. During IME
// composition the visible text differs from the committed source. Leave
// the native marked run alone until its content has been committed.
func (w *writingStyle) spans(p int, _ richtext.ParagraphStyle, input []ui.Span) []ui.Span {
	if p < 0 || p >= len(w.lines) || len(input) == 0 {
		return input
	}
	line := w.lines[p]
	if len(input) != 1 || input[0].Text != line.text {
		return input
	}
	size := w.size
	base := s.Of(input[0].Style, s.FontSize(size))
	switch {
	case line.code:
		base = s.Of(base, s.Font("monospace"), s.FontSize(size*.90), s.TextColor(writingForeground(deep, insetColor)), s.Padding(0, 0, 0, 12))
	case line.level > 0:
		scale := [...]float32{1, 1.53, 1.31, 1.17, 1.08, 1.04, 1}
		base = s.Of(base, s.FontWeight(s.Semibold), s.FontSize(size*scale[line.level]), s.TextColor(ink))
	case line.done:
		base = s.Of(base, s.TextColor(writingForeground(gray, paper)), s.Strikethrough(true))
	case line.quote:
		base = s.Of(base, s.TextColor(writingForeground(gray.Mix(body, .27), paper)))
	}
	if len(line.styles) == 0 {
		input[0].Style = base
		return input
	}
	points := []int{0, len(line.text)}
	for _, v := range line.styles {
		points = append(points, v.lo, v.hi)
	}
	slices.Sort(points)
	points = slices.Compact(points)
	out := make([]ui.Span, 0, len(points))
	for i, lo := range points[:len(points)-1] {
		hi := points[i+1]
		look := base
		for _, v := range line.styles {
			if v.lo <= lo && hi <= v.hi {
				look = s.Of(look, v.look)
				if v.marker && !w.showAll && (p != w.active || lo == 0 && line.task && !w.editTask) {
					// Keep the source and native hit testing intact. Only the
					// punctuation recedes outside the line being edited.
					look = s.Of(look, s.FontSize(.5), s.TextColor(paper))
					if lo == 0 && (line.task || line.bullet || line.quote) {
						gap := w.size * .97
						if line.task {
							gap = w.size * 1.34
						}
						look = s.Of(look, s.Padding(0, 0, 0, gap))
					}
				}
			}
		}
		out = append(out, ui.Span{Text: line.text[lo:hi], Style: look})
	}
	return out
}

func (w *writingStyle) space(i int) float32 {
	if i <= 0 || i >= len(w.lines) {
		return 0
	}
	if w.lines[i].level > 0 && w.lines[i-1].text != "" {
		return w.size * .6
	}
	if w.lines[i-1].level > 0 && w.lines[i].text != "" {
		return w.size * .24
	}
	return 0
}

// The text client owns all glyphs, hit tests and selection geometry.
// Decorations occupy the space reserved in a span. VisibleParagraphs
// reports actual wrapped heights, also while the virtual list is moving.
func (w *writingStyle) paint(p *ui.Painter, r ui.Rect) {
	if w.editor.sheet.editor != w.editor {
		return
	}
	rows := w.editor.page.doc.VisibleParagraphs()
	p.Clip(r, 0, func() {
		x := r.X + 2
		for _, row := range rows {
			if row.Index >= len(w.lines) {
				continue
			}
			line := w.lines[row.Index]
			y := r.Y + row.Top
			if line.code {
				round := [4]float32{}
				if row.Index == 0 || !w.lines[row.Index-1].code {
					round[0], round[1] = 7, 7
				}
				if row.Index+1 >= len(w.lines) || !w.lines[row.Index+1].code {
					round[2], round[3] = 7, 7
				}
				p.FillRadii(ui.Rect{X: x, Y: y, W: r.W - 7, H: row.Height + .25}, round, insetColor)
				continue
			}
			if w.showAll || row.Index == w.active && (!line.task || w.editTask) {
				continue
			}
			middle := y + min(row.Height, w.size*1.8)/2
			switch {
			case line.task:
				box := ui.Rect{X: x + 2, Y: middle - 7, W: 14, H: 14}
				if line.done {
					p.Fill(box, deep, 4)
					p.StrokePolyline([][2]float32{{x + 5, middle}, {x + 8, middle + 3}, {x + 13, middle - 3}}, 1.7, paper)
				} else {
					p.Fill(box, gray, 4)
					p.Fill(ui.Rect{X: x + 3.4, Y: middle - 5.6, W: 11.2, H: 11.2}, paper, 2.6)
				}
			case line.bullet:
				p.Fill(ui.Rect{X: x + 5, Y: middle - 2.5, W: 5, H: 5}, deep, 2.5)
			case line.quote && strings.HasPrefix(line.text, "> "):
				p.Fill(ui.Rect{X: x + 1, Y: y + 2, W: 3, H: row.Height - 3}, violet, 1.5)
			}
		}
	})
}

func (ed *sheetEditor) overCheckbox(x, y float32) bool {
	if ed.style.showAll || x < 0 || x > ed.style.size*1.3 {
		return false
	}
	for _, row := range ed.page.doc.VisibleParagraphs() {
		if row.Index >= len(ed.style.lines) || row.Index == ed.style.active && ed.style.editTask {
			continue
		}
		if ed.style.lines[row.Index].task && y >= row.Top && y <= row.Top+min(row.Height, ed.style.size*1.8) {
			return true
		}
	}
	return false
}
