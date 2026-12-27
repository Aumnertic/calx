package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// Coordinates are explicit. The Markdown parser works in bytes and native
// text widgets select runes. A reference never spans a physical line.
type wikiRef struct {
	target, section, alias string
	start, end             int
	from, to               int
}

func (r wikiRef) label() string {
	if r.alias != "" {
		return r.alias
	}
	if r.section != "" {
		return r.target + "#" + r.section
	}
	return r.target
}

func wikiEscaped(text string, at int) bool {
	n := 0
	for at > 0 && text[at-1] == '\\' {
		n++
		at--
	}
	return n%2 != 0
}

func wikiEscape(text string) string {
	return strings.NewReplacer("\\", "\\\\", "|", "\\|", "#", "\\#", "[", "\\[", "]", "\\]").Replace(text)
}

func wikiUnescape(text string) string {
	return strings.TrimSpace(strings.NewReplacer("\\\\", "\\", "\\|", "|", "\\#", "#", "\\[", "[", "\\]", "]").Replace(text))
}

func wikiSplit(text string, at byte) (string, string) {
	for i := range text {
		if text[i] == at && !wikiEscaped(text, i) {
			return text[:i], text[i+1:]
		}
	}
	return text, ""
}

func wikiParseName(raw string) wikiRef {
	dest, alias := wikiSplit(raw, '|')
	name, section := wikiSplit(dest, '#')
	return wikiRef{target: wikiUnescape(name), section: wikiUnescape(section), alias: wikiUnescape(alias)}
}

type wikiSpan struct{ start, end int }

// Delegate Markdown boundaries to the same grammar used by the reading
// view. This covers nested and indented fences and runs of backticks, not
// just the common case of three backticks at the beginning of a line.
func wikiLiteralRanges(src string) []wikiSpan {
	if !strings.Contains(src, "[[") {
		return nil
	}
	// A literal escaped opener is also a TeX display-math opener in the
	// Markdown grammar. Mask just its escape at equal byte width so the
	// parser cannot swallow all references through a missing math closer.
	doc := parser.Parse(strings.ReplaceAll(src, "\\[[", "X[["))
	var ranges []wikiSpan
	for i := 1; i < doc.Len(); i++ {
		b := doc.Block(i)
		switch b.Kind {
		case parser.CodeBlock, parser.HTMLBlock, parser.MathBlock, parser.Frontmatter:
			ranges = append(ranges, wikiSpan{b.Start, b.End})
		case parser.Heading, parser.Paragraph, parser.TableCell:
			for _, in := range doc.Inlines(i) {
				switch in.Kind {
				case parser.Code, parser.Math, parser.HTML, parser.Link, parser.Image:
					ranges = append(ranges, wikiSpan{in.Start, in.End})
				}
			}
		}
	}
	slices.SortFunc(ranges, func(a, b wikiSpan) int { return cmp.Compare(a.start, b.start) })
	return ranges
}

// Consume only complete links. Keep broken syntax literal, including
// escaped delimiters, images and unfinished input while typing.
func wikiScan(src string) []wikiRef {
	if !strings.Contains(src, "[[") {
		return nil
	}
	protected := wikiLiteralRanges(src)
	var refs []wikiRef
	start, prev, offset := -1, 0, 0
	for i := 0; i+1 < len(src); {
		for len(protected) > 0 && protected[0].end <= i {
			protected = protected[1:]
		}
		if len(protected) > 0 && protected[0].start <= i {
			i = protected[0].end
			start = -1
			continue
		}
		switch {
		case src[i] == '\r' || src[i] == '\n':
			start = -1
			i++
		case src[i] == '[' && src[i+1] == '[':
			start = -1
			if !wikiEscaped(src, i) && (i == 0 || src[i-1] != '!' || wikiEscaped(src, i-1)) {
				start = i
			}
			i += 2
		case src[i] == ']' && src[i+1] == ']' && !wikiEscaped(src, i) && start >= 0:
			ref := wikiParseName(src[start+2 : i])
			if ref.target != "" || ref.section != "" {
				ref.from, ref.to = start, i+2
				ref.start = offset + utf8.RuneCountInString(src[prev:start])
				ref.end = ref.start + utf8.RuneCountInString(src[start:i+2])
				refs = append(refs, ref)
				prev, offset = ref.to, ref.end
			}
			start = -1
			i += 2
		default:
			i++
		}
	}
	return refs
}

func wikiAt(src string, caret int) (wikiRef, bool) {
	for _, ref := range wikiScan(src) {
		if caret >= ref.start && caret <= ref.end {
			return ref, true
		}
	}
	return wikiRef{}, false
}

func wikiIncomplete(src string, caret int) (wikiRef, bool) {
	if caret < 2 || !strings.Contains(src, "[[") {
		return wikiRef{}, false
	}
	text := []rune(src)
	if caret > len(text) {
		return wikiRef{}, false
	}
	before := string(text[:caret])
	start := strings.LastIndex(before, "[[")
	if start < 0 || wikiEscaped(before, start) || start > 0 && src[start-1] == '!' && !wikiEscaped(src, start-1) {
		return wikiRef{}, false
	}
	fragment := before[start+2:]
	if strings.ContainsAny(fragment, "\r\n") || strings.Contains(fragment, "]]") || strings.Contains(fragment, "|") {
		return wikiRef{}, false
	}
	for _, skip := range wikiLiteralRanges(src) {
		if skip.start <= start && start < skip.end {
			return wikiRef{}, false
		}
	}
	ref := wikiParseName(fragment)
	ref.start, ref.end = utf8.RuneCountInString(before[:start]), caret
	ref.from, ref.to = start, len(before)
	if strings.HasPrefix(src[ref.to:], "]]") {
		ref.end += 2
		ref.to += 2
	}
	return ref, true
}

// A reading index belongs to one snapshot. Open documents override the
// persisted notes; neither aliases nor backlinks are written to the model.
type wikiPage struct {
	entry        Entry
	refs         []wikiRef
	aliases      []string
	headings     []writingHeading
	headingsRead bool
}

type wikiBook struct {
	pages           map[string]*wikiPage
	order           []string
	titles, aliases map[string][]string
}

func wikiKey(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func wikiRegister(m map[string][]string, key, id string) {
	key = wikiKey(key)
	if key != "" && !slices.Contains(m[key], id) {
		m[key] = append(m[key], id)
	}
}

// Recognize the common frontmatter spellings with either a scalar, an
// inline list or a list on subsequent lines. Never alter this source.
func wikiFrontmatter(src string) []string {
	first, rest, ok := strings.Cut(src, "\n")
	if !ok || strings.TrimSpace(first) != "---" {
		return nil
	}
	var aliases []string
	add := func(text string) {
		if name := strings.Trim(strings.TrimSpace(text), "'\""); name != "" && !slices.Contains(aliases, name) {
			aliases = append(aliases, name)
		}
	}
	inList := false
	for line := range strings.SplitSeq(rest, "\n") {
		line = strings.TrimSpace(line)
		if line == "---" || line == "..." {
			return aliases
		}
		if inList && strings.HasPrefix(line, "- ") {
			add(line[2:])
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		inList = false
		if !ok {
			continue
		}
		switch wikiKey(key) {
		case "aliases", "alias", "别名":
			value = strings.TrimSpace(value)
			if value == "" {
				inList = true
				continue
			}
			if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
				for item := range strings.SplitSeq(value[1:len(value)-1], ",") {
					add(item)
				}
			} else {
				add(value)
			}
		}
	}
	return nil
}

func newWikiBook(f *Field, drafts ...*sheetDraft) *wikiBook {
	b := &wikiBook{pages: map[string]*wikiPage{}, titles: map[string][]string{}, aliases: map[string][]string{}}
	open := make(map[string]*sheetDraft, len(drafts))
	for _, d := range drafts {
		open[d.id] = d
	}
	for _, e := range f.Board.Entries {
		if f.Bin[e.ID] != "" {
			continue
		}
		if d := open[e.ID]; d != nil {
			e.Title, e.Note = d.title.Peek(), d.text.Peek()
		}
		p := &wikiPage{entry: e, refs: wikiScan(e.Note), aliases: wikiFrontmatter(e.Note)}
		b.pages[e.ID] = p
		b.order = append(b.order, e.ID)
		wikiRegister(b.titles, e.Title, e.ID)
		for _, alias := range p.aliases {
			wikiRegister(b.aliases, alias, e.ID)
		}
	}
	// Display aliases help the picker find a destination by either name.
	// Only a canonical title or stable ID may introduce a new alias; never
	// infer a chain of changing destinations from aliases of other aliases.
	for _, id := range b.order {
		for _, ref := range b.pages[id].refs {
			if ref.alias == "" || ref.section != "" {
				continue
			}
			ids := b.canonical(ref.target)
			if len(ids) != 1 {
				continue
			}
			target := b.pages[ids[0]]
			if !slices.Contains(target.aliases, ref.alias) {
				target.aliases = append(target.aliases, ref.alias)
			}
			wikiRegister(b.aliases, ref.alias, ids[0])
		}
	}
	return b
}

func (b *wikiBook) canonical(name string) []string {
	if id, ok := strings.CutPrefix(name, "id:"); ok {
		if b.pages[id] != nil {
			return []string{id}
		}
		return nil
	}
	return b.titles[wikiKey(name)]
}

func (b *wikiBook) resolve(source string, r wikiRef) []string {
	if r.target == "" && r.section != "" && b.pages[source] != nil {
		return []string{source}
	}
	if ids := b.canonical(r.target); len(ids) > 0 || strings.HasPrefix(r.target, "id:") {
		return ids
	}
	return b.aliases[wikiKey(r.target)]
}

func (p *wikiPage) outline() []writingHeading {
	if !p.headingsRead {
		_, p.headings = writingMarkup(p.entry.Note)
		p.headingsRead = true
	}
	return p.headings
}

func (p *wikiPage) heading(name string) (writingHeading, bool) {
	for _, h := range p.outline() {
		if wikiKey(h.title) == wikiKey(name) {
			return h, true
		}
	}
	return writingHeading{}, false
}

type wikiCandidate struct {
	index                             int
	id, title, section, alias, reason string
	rank                              int
}

// The complete candidate set is used by the virtualized picker. Inline
// completion shows the best few. Searching after # scopes to headings.
func (b *wikiBook) suggest(query, source string) []wikiCandidate {
	ref := wikiParseName(query)
	key := wikiKey(ref.target)
	name, anchor := wikiSplit(query, '#')
	headings := name != query
	var out []wikiCandidate
	for _, id := range b.order {
		p := b.pages[id]
		e := p.entry
		if strings.TrimSpace(e.Title) == "" {
			continue
		}
		c := wikiCandidate{id: id, title: e.Title, reason: names[e.Kind], rank: 5}
		title := wikiKey(e.Title)
		switch {
		case headings && key == "" && id != source:
			continue
		case key == "":
			if id == source && !headings {
				continue
			}
		case title == key || wikiKey("id:"+id) == key:
			c.rank = 0
		case strings.HasPrefix(title, key):
			c.rank = 1
		case strings.Contains(title, key):
			c.rank = 2
		default:
			for _, alias := range p.aliases {
				if strings.Contains(wikiKey(alias), key) {
					c.alias, c.rank, c.reason = alias, 2, "别名 · "+alias
					if wikiKey(alias) == key {
						c.rank = 1
					}
					break
				}
			}
			if c.alias == "" {
				if strings.Contains(wikiKey(id), key) {
					c.rank = 3
				} else if id != source && !headings && matches(key, e.Note) {
					c.rank, c.reason = 4, "正文命中"
				} else {
					continue
				}
			}
		}
		if headings {
			for _, heading := range p.outline() {
				if !strings.Contains(wikiKey(heading.title), wikiKey(anchor)) {
					continue
				}
				item := c
				item.section = heading.title
				item.reason = fmt.Sprintf("H%d", heading.level)
				out = append(out, item)
			}
			continue
		}
		out = append(out, c)
	}
	slices.SortStableFunc(out, func(a, c wikiCandidate) int {
		if a.rank != c.rank {
			return cmp.Compare(a.rank, c.rank)
		}
		return cmp.Compare(b.pages[c.id].entry.At, b.pages[a.id].entry.At)
	})
	return out
}

func (b *wikiBook) spelling(c wikiCandidate, prior wikiRef) string {
	key, label := c.title, cmp.Or(prior.alias, c.alias)
	ids := b.canonical(key)
	if len(ids) != 1 || ids[0] != c.id || strings.HasPrefix(key, "id:") {
		key = "id:" + c.id
		label = cmp.Or(label, c.title)
	}
	if c.section == "" && prior.section != "" {
		if heading, ok := b.pages[c.id].heading(prior.section); ok {
			c.section = heading.title
		}
	}
	out := "[[" + wikiEscape(key)
	if c.section != "" {
		out += "#" + wikiEscape(c.section)
	}
	if label != "" {
		out += "|" + wikiEscape(label)
	}
	return out + "]]"
}
