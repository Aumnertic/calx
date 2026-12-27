package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// A manuscript starts as a working selection, never a destructive move.
// A saved draft is an ordinary idea with stable wiki references and real
// inspired-by edges. It remains portable and editable without this view.
type manuscriptSource struct {
	id, title, text, stamp, kind string
	journal                      string
}

type excerpt struct {
	source            manuscriptSource
	quote, annotation *ui.Signal[string]
	mode              *ui.Signal[string]
}

// "quote" is a verbatim selection, "point" is the writer's own description,
// and "reference" leaves just a link to the original.
func newExcerpt(source manuscriptSource) *excerpt {
	p := &excerpt{source: source, quote: ui.NewSignal(""), annotation: ui.NewSignal(""), mode: ui.NewSignal("reference")}
	if source.id == "" && source.journal == "" {
		p.mode.Set("point")
	}
	return p
}

func (p *excerpt) reference() string {
	if p.source.journal != "" {
		return p.source.title
	}
	if p.source.id == "" {
		return ""
	}
	name := strings.Join(strings.Fields(p.source.title), " ")
	return "[[id:" + wikiEscape(p.source.id) + "|" + wikiEscape(name) + "]]"
}

func (p *excerpt) block(active bool) string {
	read := func(s *ui.Signal[string]) string {
		if active {
			return s.Get()
		}
		return s.Peek()
	}
	var parts []string
	kind := read(p.mode)
	if note := strings.TrimSpace(read(p.annotation)); note != "" {
		parts = append(parts, note)
	}
	ref := p.reference()
	if kind == "quote" {
		s := strings.ReplaceAll(strings.TrimSpace(read(p.quote)), "\r\n", "\n")
		if s != "" {
			lines := strings.Split(s, "\n")
			for i := range lines {
				lines[i] = "> " + lines[i]
			}
			if ref != "" {
				lines = append(lines, ">", "> — "+ref)
				ref = ""
			}
			parts = append(parts, strings.Join(lines, "\n"))
		}
	}
	if ref != "" {
		parts = append(parts, ref)
	}
	return strings.Join(parts, "\n\n")
}

// Preserve actual paragraph boundaries, including blank lines in code fences.
// The source stays byte-for-byte intact and is never written from this view.
func sourceParagraphs(raw string) []string {
	var out []string
	fence, offset, begin := "", 0, -1
	finish := func(end int) {
		if begin < 0 {
			return
		}
		if s := strings.TrimSpace(raw[begin:end]); s != "" {
			out = append(out, s)
		}
		begin = -1
	}
	for offset < len(raw) {
		s, _, more := strings.Cut(raw[offset:], "\n")
		line := strings.TrimSpace(s)
		if fence == "" && line == "" {
			finish(offset)
		} else {
			if begin < 0 {
				begin = offset
			}
			if fence != "" {
				if strings.HasPrefix(line, fence) && strings.Trim(line, fence[:1]) == "" {
					fence = ""
				}
			} else if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
				fence = line[:len(line)-len(strings.TrimLeft(line, line[:1]))]
			}
		}
		offset += len(s)
		if more {
			offset++
		}
	}
	finish(len(raw))
	return out
}

func sourceOf(e *Entry) manuscriptSource {
	return manuscriptSource{id: e.ID, title: e.Title, kind: e.Kind, stamp: e.At, text: cmp.Or(e.Note, e.Next)}
}

func (f *Field) manuscriptSources(ids []string) []manuscriptSource {
	var rows []manuscriptSource
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] || f.Bin[id] != "" {
			continue
		}
		seen[id] = true
		if e := f.entry(id); e != nil {
			rows = append(rows, sourceOf(e))
		}
	}
	return rows
}

func (f *Field) manuscriptJournals() []manuscriptSource {
	var rows []manuscriptSource
	for key, j := range f.Board.Periods {
		name, date, ok := strings.Cut(key, "/")
		if !ok || parseDay(date).IsZero() {
			continue
		}
		period := span(name, parseDay(date))
		if period.key() != key {
			continue
		}
		text := strings.TrimSpace(j.Outlook)
		if text != "" {
			text = "展望\n\n" + text
		}
		if s := strings.TrimSpace(j.Reflection); s != "" {
			if text != "" {
				text += "\n\n"
			}
			text += "回顾\n\n" + s
		}
		if text == "" {
			continue
		}
		rows = append(rows, manuscriptSource{journal: key, kind: "week", stamp: date, title: period.label() + " 手记", text: text})
	}
	slices.SortStableFunc(rows, func(a, b manuscriptSource) int {
		return cmp.Or(cmp.Compare(b.stamp, a.stamp), cmp.Compare(a.journal, b.journal))
	})
	return rows
}

func (s manuscriptSource) key() string {
	if s.journal != "" {
		return "journal/" + s.journal
	}
	return "record/" + s.id
}

type manuscriptSession struct {
	a                                             *state
	selection, all, tray, journals                []manuscriptSource
	parts                                         []*excerpt
	active                                        *ui.Signal[*excerpt]
	title, query, filter, group, sourceID, status *ui.Signal[string]
	reading, library                              *ui.Signal[bool]
	page, revision                                *ui.Signal[int]
	item                                          *ui.TextAreaElement
	heading                                       *ui.TextInputElement
	history, forward                              [][]*excerpt
	dirty                                         bool
	initial                                       string
	request                                       int
}

func (a *state) openManuscript(ids []string) {
	f := &a.field
	s := &manuscriptSession{a: a, selection: f.manuscriptSources(ids), tray: f.manuscriptSources(f.Tray),
		journals: f.manuscriptJournals(), title: ui.NewSignal(""), query: ui.NewSignal(""),
		filter: ui.NewSignal(""), group: ui.NewSignal("selection"), sourceID: ui.NewSignal(""),
		status: ui.NewSignal(""), active: ui.NewSignal[*excerpt](nil), page: ui.NewSignal(0),
		revision: ui.NewSignal(0), reading: ui.NewSignal(false), library: ui.NewSignal(false)}
	for i := range f.Board.Entries {
		e := &f.Board.Entries[i]
		if f.Bin[e.ID] == "" {
			s.all = append(s.all, sourceOf(e))
		}
	}
	slices.SortStableFunc(s.all, func(a, b manuscriptSource) int { return cmp.Compare(b.stamp, a.stamp) })
	if len(s.selection) == 0 {
		if len(s.tray) > 0 {
			s.group.Set("tray")
		} else {
			s.group.Set("all")
		}
	}
	for _, src := range s.selection {
		s.parts = append(s.parts, newExcerpt(src))
	}
	if len(s.parts) > 0 {
		s.active.Set(s.parts[0])
	} else {
		s.library.Set(true)
	}
	s.initial = s.document(false)
	a.manuscript = s
	a.open("manuscript")
}

func (s *manuscriptSession) choices() []manuscriptSource {
	source := s.group.Get()
	kind := s.filter.Get()
	text := strings.TrimSpace(s.query.Get())
	rows := s.selection
	switch source {
	case "all":
		rows = s.all
	case "journals":
		rows = s.journals
	case "tray":
		rows = s.tray
	}
	if text == "" && (kind == "" || source == "journals") {
		return rows
	}
	out := make([]manuscriptSource, 0, len(rows))
	for _, src := range rows {
		if source != "journals" && kind != "" && src.kind != kind {
			continue
		}
		if text != "" && !matches(text, src.title, src.text, src.stamp, src.id) {
			continue
		}
		out = append(out, src)
	}
	return out
}

func (s *manuscriptSession) document(active bool) string {
	title := s.title.Peek()
	if active {
		s.revision.Get()
		title = s.title.Get()
	}
	var sections []string
	if title = strings.TrimSpace(title); title != "" {
		sections = append(sections, "# "+title)
	}
	if body := s.body(active); body != "" {
		sections = append(sections, body)
	}
	return strings.Join(sections, "\n\n")
}

func (s *manuscriptSession) body(active bool) string {
	var sections []string
	for _, p := range s.parts {
		if block := p.block(active); block != "" {
			sections = append(sections, block)
		}
	}
	return strings.Join(sections, "\n\n")
}

func (s *manuscriptSession) mentionIDs() []string {
	seen := map[string]bool{}
	var ids []string
	for _, p := range s.parts {
		if id := p.source.id; id != "" && !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	return ids
}

func (s *manuscriptSession) composing() bool {
	return s.item != nil && s.item.Composing() || s.heading != nil && s.heading.Composing()
}

func (s *manuscriptSession) update() {
	s.revision.Set(s.revision.Peek() + 1)
	s.status.Set("")
	s.dirty = s.document(false) != s.initial
	s.a.dirty = s.dirty
	s.request++
}

func (s *manuscriptSession) selectPart(p *excerpt) {
	if s.composing() {
		return
	}
	s.library.Set(false)
	s.reading.Set(false)
	s.sourceID.Set("")
	s.active.Set(p)
	s.status.Set("")
}

func (s *manuscriptSession) remember() {
	s.forward = nil
	s.history = append(s.history, slices.Clone(s.parts))
	if len(s.history) > 48 {
		s.history = s.history[len(s.history)-48:]
	}
}

func (s *manuscriptSession) add(p *excerpt) {
	if s.composing() {
		return
	}
	s.remember()
	index := slices.Index(s.parts, s.active.Peek())
	if index < 0 {
		index = len(s.parts) - 1
	}
	s.parts = slices.Insert(s.parts, index+1, p)
	s.selectPart(p)
	s.update()
}

func (s *manuscriptSession) move(p *excerpt, delta int) {
	if s.composing() {
		return
	}
	idx := slices.Index(s.parts, p)
	to := idx + delta
	if idx < 0 || to < 0 || to >= len(s.parts) {
		return
	}
	s.remember()
	s.parts[idx], s.parts[to] = s.parts[to], s.parts[idx]
	s.active.Set(p)
	s.update()
}

func (s *manuscriptSession) remove(p *excerpt) {
	if s.composing() {
		return
	}
	i := slices.Index(s.parts, p)
	if i < 0 {
		return
	}
	s.remember()
	s.parts = slices.Delete(s.parts, i, i+1)
	if s.active.Peek() == p {
		if len(s.parts) == 0 {
			s.active.Set(nil)
			s.library.Set(true)
		} else {
			s.active.Set(s.parts[min(i, len(s.parts)-1)])
		}
	}
	s.update()
}

func (s *manuscriptSession) undo(back bool) {
	if s.composing() {
		return
	}
	from, to := &s.history, &s.forward
	if !back {
		from, to = to, from
	}
	if len(*from) == 0 {
		return
	}
	last := len(*from) - 1
	*to = append(*to, slices.Clone(s.parts))
	s.parts = (*from)[last]
	*from = (*from)[:last]
	if len(s.parts) == 0 {
		s.active.Set(nil)
		s.library.Set(true)
	} else if !slices.Contains(s.parts, s.active.Peek()) {
		s.selectPart(s.parts[0])
	}
	s.update()
}

func (s *manuscriptSession) copy() {
	if s.composing() {
		return
	}
	text := s.document(false)
	if text == "" {
		s.status.Set("还没有可以复制的内容")
		return
	}
	s.request++
	req := s.request
	ui.Current().WriteClipboardThen(text, func(err error) {
		if s.request != req || s.a.manuscript != s {
			return
		}
		if err != nil {
			s.status.Set("复制失败，请检查剪贴板权限")
			return
		}
		s.status.Set("已复制 Markdown")
	})
}

func (s *manuscriptSession) candidate(stamp time.Time) (Field, string, error) {
	title := strings.TrimSpace(s.title.Peek())
	if title == "" || strings.ContainsAny(title, "\n\r") {
		return Field{}, "", errors.New("请填写一行标题")
	}
	text := s.body(false)
	if text == "" {
		return Field{}, "", errors.New("请先加入材料或写一段文字")
	}
	if !utf8.ValidString(text) {
		return Field{}, "", errors.New("正文中有无法识别的文字")
	}
	next := s.a.field.clone()
	id := fmt.Sprintf("m%d", stamp.UnixNano())
	for i := 1; next.entry(id) != nil; i++ {
		id = fmt.Sprintf("m%d-%d", stamp.UnixNano(), i)
	}
	next.Board.Entries = append(next.Board.Entries, Entry{Kind: "idea", ID: id, Title: title, Note: text, At: stamp.Format("2006-01-02T15:04")})
	for _, src := range s.mentionIDs() {
		e := next.entry(src)
		if e == nil || next.Bin[src] != "" {
			return Field{}, "", errors.New("有一条材料已移除，请检查引用后再保存")
		}
		if !next.link(id, src, "inspired") {
			return Field{}, "", fmt.Errorf("无法保存与「%s」的关联", e.Title)
		}
	}
	return next, id, nil
}

func (s *manuscriptSession) save() {
	if s.composing() {
		return
	}
	next, id, err := s.candidate(time.Now())
	if err == nil {
		err = s.a.publishEdit(next)
	}
	if err != nil {
		s.status.Set(err.Error())
		return
	}
	a := s.a
	a.dismiss()
	a.work.lastWritten = id
	a.enter(id)
	a.flash("已保存成稿，来源保留在「灵感来自」")
}
