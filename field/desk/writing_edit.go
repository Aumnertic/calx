package main

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// Scan literal, non-overlapping matches. Unicode simple case conversion can
// change the byte width of a rune. Offsets therefore stay in runes all the
// way from the folded string to the native selection and highlight layers.
type writingMatch struct{ start, end int }

func writingMatches(src, query string) []writingMatch {
	if query == "" {
		return nil
	}
	rest, needle := strings.ToLower(src), strings.ToLower(query)
	width, at := utf8.RuneCountInString(needle), 0
	var hits []writingMatch
	for {
		pos := strings.Index(rest, needle)
		if pos < 0 {
			return hits
		}
		at += utf8.RuneCountInString(rest[:pos])
		hits = append(hits, writingMatch{at, at + width})
		rest = rest[pos+len(needle):]
		at += width
	}
}

func (w *writingRoom) beginFind() {
	d := w.focused
	d.rememberCursor()
	if d.start != d.end {
		src := []rune(d.text.Peek())
		selected := src[min(d.start, d.end, len(src)):min(max(d.start, d.end), len(src))]
		if len(selected) <= 120 && !slices.Contains(selected, '\n') {
			w.find.Set(string(selected))
			w.match.Set(0)
		}
	}
	w.searching.Set(true)
	if w.search != nil {
		w.search.Focus()
		w.search.SetTextSelection(0, utf8.RuneCountInString(w.find.Peek()))
	}
}

func (w *writingRoom) endFind() {
	w.searching.Set(false)
	w.find.Set("")
	w.match.Set(0)
	w.message.Set("")
	w.focusBody()
}

func (a *state) findNext() { a.moveMatch(false) }

func (a *state) moveMatch(back bool) {
	w := a.writer
	query := w.find.Peek()
	if query == "" {
		w.beginFind()
		return
	}
	origin := slices.Index(w.docs, w.focused)
	if origin < 0 {
		return
	}
	d := w.focused
	d.rememberCursor()
	lo, hi := min(d.start, d.end), max(d.start, d.end)
	// Keep a stable order over open documents, also for a hidden column.
	// Choose the nearest match on either side, falling back to a wrap.
	type hit struct {
		doc, number int
		writingMatch
	}
	var first, last, before, after hit
	for i, doc := range w.docs {
		for _, m := range writingMatches(doc.text.Peek(), query) {
			last = hit{i, last.number + 1, m}
			if first.number == 0 {
				first = last
			}
			if i < origin || i == origin && m.end <= lo {
				before = last
			}
			if after.number == 0 && (i > origin || i == origin && m.start >= hi) {
				after = last
			}
		}
	}
	if first.number == 0 {
		w.match.Set(0)
		w.message.Set("没有匹配的内容")
		return
	}
	next := after
	if next.number == 0 {
		next = first
	}
	if back {
		next = before
		if next.number == 0 {
			next = last
		}
	}
	w.match.Set(next.number)
	w.message.Set("")
	w.reveal(next.doc, next.start, next.end)
}

func (w *writingRoom) reveal(index, start, end int) {
	d := w.docs[index]
	d.reading = false
	d.start, d.end = start, end
	w.switchTo(index)
	if d.editor != nil {
		d.editor.SetTextSelection(start, end)
		d.editor.Focus()
	}
}

// The desk alone owns the cross-document match counter. Standalone pages
// and journals follow the text signal with their own validation and guards.
func (a *state) writingEditChanged() {
	if a.modal.Peek() == "desk" {
		a.deskChanged()
	}
}

// A single native ReplaceText keeps undo atomic. Selecting the inner text
// again lets the same shortcut toggle the markup without nested delimiters.
func (a *state) formatText(d *sheetDraft, left, right string) {
	if d == nil || d.editor == nil || d.composing() {
		return
	}
	anchor, caret := d.editor.TextSelection()
	src := []rune(d.text.Peek())
	i, j := min(anchor, caret, len(src)), min(max(anchor, caret), len(src))
	if right == "" {
		a.prefixLines(d, src, i, j, left)
		return
	}
	n, m := utf8.RuneCountInString(left), utf8.RuneCountInString(right)
	start, end, text := i, j, string(src[i:j])
	switch {
	case surrounded(src, i, j, left, right):
		start, end = i-n, j+m
		i, j = i-n, j-n
	case j-i >= n+m && string(src[i:i+n]) == left && string(src[j-m:j]) == right:
		text = string(src[i+n : j-m])
		j -= n + m
	default:
		text = left + text + right
		i, j = i+n, j+n
	}
	if anchor > caret {
		i, j = j, i
	}
	d.editor.replace(start, end, text, i, j)
	d.editor.Focus()
	a.writingEditChanged()
}

// Block commands cover the selected lines, preserving their indentation.
// A selection ending exactly at the start of another line excludes it.
func (a *state) prefixLines(d *sheetDraft, src []rune, i, j int, marker string) {
	start, end := selectedLines(src, i, j)
	lines := strings.Split(string(src[start:end]), "\n")
	remove := true
	for _, line := range lines {
		if !matchesPrefix(strings.TrimLeft(line, " \t"), marker) {
			remove = false
			break
		}
	}
	for k, line := range lines {
		body := strings.TrimLeft(line, " \t")
		indent := line[:len(line)-len(body)]
		if marker == "> " {
			if remove {
				body = strings.TrimPrefix(body, marker)
			} else if !strings.HasPrefix(body, marker) {
				body = marker + body
			}
		} else {
			if n := headingMark(body); n > 0 {
				body = body[n:]
			} else if _, n, _ := listMarker(body); n > 0 && !strings.HasPrefix(body, "> ") {
				body = body[n:]
			}
			if !remove && marker != "" {
				if marker == "1. " {
					body = strconv.Itoa(k+1) + ". " + body
				} else {
					body = marker + body
				}
			}
		}
		lines[k] = indent + body
	}
	out := strings.Join(lines, "\n")
	size := utf8.RuneCountInString(out)
	from, to := start, start+size
	if i == j {
		from = max(start, min(to, i+size-(end-start)))
		to = from
	} else if x, y := d.editor.TextSelection(); x > y {
		from, to = to, from
	}
	d.editor.replace(start, end, out, from, to)
	d.editor.Focus()
	a.writingEditChanged()
}

// A list continues even when split in the middle. An empty item leaves
// the list. A literal example in a code block never starts a list.
func (a *state) continueList(d *sheetDraft) bool {
	i, j := d.editor.TextSelection()
	if i != j {
		return false
	}
	src := []rune(d.text.Peek())
	start, end := selectedLines(src, i, i)
	line := string(src[start:end])
	t := strings.TrimLeft(line, " \t")
	indent := line[:len(line)-len(t)]
	prefix, n, _ := listMarker(t)
	if n == 0 || i < start+len(indent)+n || d.inCode(i) {
		return false
	}
	if strings.TrimSpace(t[n:]) == "" {
		d.editor.ReplaceText(start, end, "")
	} else {
		d.editor.ReplaceText(i, i, localNewline(src, start, end)+indent+prefix)
	}
	a.writingEditChanged()
	return true
}

func (a *state) writingKey(d *sheetDraft, key ui.TextKey) bool {
	if key.Key == ui.KeyEscape && key.Mods == 0 && a.writerEscape() {
		return true
	}
	if key.Key == ui.KeyEnter && key.Mods == 0 {
		return a.continueList(d)
	}
	if key.Mods != ui.Ctrl && key.Mods != ui.Super {
		return false
	}
	switch key.Key {
	case ui.KeyB:
		a.formatText(d, "**", "**")
	case ui.KeyI:
		a.formatText(d, "*", "*")
	case ui.KeyBackquote:
		a.formatText(d, "`", "`")
	default:
		return false
	}
	return true
}

type writingHeading struct {
	title         string
	level, offset int
}

// Each mounted source editor reuses its Markdown parser. Document.Set
// reparses the blocks touched by the edit. Offset storage is reused too,
// and released with the column instead of accumulating on every open draft.
type writingParser struct {
	doc     *parser.Document
	offsets []int32
}

func writingMarkup(src string) ([]ui.TextRange, []writingHeading) {
	var p writingParser
	return p.markup(src)
}

func (p *writingParser) markup(src string) ([]ui.TextRange, []writingHeading) {
	if src == "" {
		return nil, nil
	}
	if p.doc == nil {
		p.doc = parser.New(parser.Default)
	}
	doc := p.doc
	doc.Set(src)
	// Parser spans are byte offsets, whereas the text widget uses runes.
	p.offsets = slices.Grow(p.offsets[:0], len(src)+1)[:len(src)+1]
	offsets := p.offsets
	var n int32
	for i := range src {
		offsets[i] = n
		n++
	}
	offsets[len(src)] = n
	var spans []ui.TextRange
	accent := writingForeground(deep, paper)
	codeInk := writingForeground(deep, white)
	muted := gray
	if isLightPalette() {
		muted = gray.Mix(body, .32)
	}
	var headings []writingHeading
	add := func(from, to int, fg, bg col, weight s.Weight) {
		if from < 0 || to > len(src) || from >= to {
			return
		}
		spans = append(spans, ui.TextRange{Start: int(offsets[from]), End: int(offsets[to]), Color: fg, Weight: weight, Background: bg, Radius: 3})
	}
	for i := 1; i < doc.Len(); i++ {
		b := doc.Block(i)
		switch b.Kind {
		case parser.Heading:
			add(b.Start, b.End, ink, col{}, s.Semibold)
			var name strings.Builder
			for _, in := range doc.Inlines(i) {
				name.WriteString(in.Text)
			}
			title := strings.TrimSpace(name.String())
			if title != "" {
				headings = append(headings, writingHeading{title, b.Level, int(offsets[b.Start])})
			}
		case parser.Item:
			if b.Task == parser.Checked {
				add(b.Start, b.End, muted, col{}, 0)
			}
		case parser.Quote, parser.ThematicBreak:
			add(b.Start, b.End, muted, col{}, 0)
		case parser.CodeBlock:
			add(b.Start, b.End, accent, col{}, 0)
		}
		for _, in := range doc.Inlines(i) {
			switch in.Kind {
			case parser.Link:
				add(in.Start, in.End, accent, col{}, 0)
			case parser.Code:
				add(in.Start, in.End, codeInk, white, 0)
			case parser.Strong:
				add(in.Start, in.End, ink, col{}, s.Bold)
			case parser.Strikethrough:
				add(in.Start, in.End, muted, col{}, 0)
			case parser.Emphasis:
				add(in.Start, in.End, ink, col{}, s.Medium)
			}
		}
	}
	return spans, headings
}

func writingHighlights(src, query string) []ui.TextRange {
	var spans []ui.TextRange
	highlight := paper.Mix(violet, .32)
	if isLightPalette() {
		highlight = paper.Mix(violet, .20)
	}
	for _, m := range writingMatches(src, query) {
		spans = append(spans, ui.TextRange{Start: m.start, End: m.end, Color: ink, Background: highlight, Radius: 3})
	}
	return spans
}
