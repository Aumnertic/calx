package main

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/markdown/parser"
)

type rewriteRule struct {
	query, replacement  string
	regex, whole, exact bool
}

type rewriteDocument struct {
	doc         *sheetDraft
	title, body string
	start, end  int
}

func snapshotWriting(d *sheetDraft) rewriteDocument {
	d.rememberCursor()
	return rewriteDocument{d, d.title.Peek(), d.text.Peek(), d.start, d.end}
}

// A preview is immutable until the options change. Bytes address the exact
// source slice, runes address the editor, line is the logical paragraph.
type rewriteHit struct {
	doc                         *sheetDraft
	from, to                    int
	start, end, line            int
	before, after, context, tag string
	title, required             bool
	heading                     *renameHeading
}

type rewritePreview struct {
	docs                []rewriteDocument
	hits                []rewriteHit
	external, ambiguous int
	diagnostic          string
}

type renameHeading struct {
	doc                     *sheetDraft
	name                    string
	level, from, to, offset int
}

func (r rewriteRule) compile() (*regexp.Regexp, error) {
	if r.query == "" {
		return nil, errors.New("输入要查找的内容")
	}
	pattern := r.query
	if !r.regex {
		pattern = regexp.QuoteMeta(pattern)
	}
	if !r.exact {
		pattern = "(?i:" + pattern + ")"
	}
	rx, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("正则表达式无效，%w", err)
	}
	return rx, nil
}

func rewriteWordChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_'
}
func rewriteWholeWord(text string, lo, hi int) bool {
	if lo == hi {
		return false
	}
	if lo > 0 {
		r, _ := utf8.DecodeLastRuneInString(text[:lo])
		if rewriteWordChar(r) {
			return false
		}
	}
	if hi < len(text) {
		r, _ := utf8.DecodeRuneInString(text[hi:])
		if rewriteWordChar(r) {
			return false
		}
	}
	return true
}

func rewriteContext(src string, lo, hi int) string {
	left, right := max(0, lo-56), min(len(src), hi+56)
	for left < lo && !utf8.RuneStart(src[left]) {
		left++
	}
	for right < len(src) && !utf8.RuneStart(src[right]) {
		right++
	}
	if n := strings.LastIndexByte(src[left:lo], '\n'); n >= 0 {
		left += n + 1
	}
	if n := strings.IndexByte(src[hi:right], '\n'); n >= 0 {
		right = hi + n
	}
	excerpt := src[lo:hi]
	if len(excerpt) > 120 {
		n := 120
		for !utf8.RuneStart(excerpt[n]) {
			n--
		}
		excerpt = excerpt[:n] + "…"
	}
	return strings.ReplaceAll(src[left:lo]+"〔"+excerpt+"〕"+src[hi:right], "\n", " ↵ ")
}

// Convert sorted matches in one forward pass, including non-ASCII prefixes.
func (preview *rewritePreview) addBody(doc rewriteDocument, edits []rewriteHit) {
	slices.SortStableFunc(edits, func(a, b rewriteHit) int { return cmp.Compare(a.from, b.from) })
	at, runes, line := 0, 0, 1
	for _, hit := range edits {
		if hit.from < at || hit.to < hit.from || hit.to > len(doc.body) {
			continue
		}
		prefix := doc.body[at:hit.from]
		hit.doc = doc.doc
		hit.before = doc.body[hit.from:hit.to]
		hit.start = runes + utf8.RuneCountInString(prefix)
		hit.end = hit.start + utf8.RuneCountInString(hit.before)
		hit.line = line + strings.Count(prefix, "\n")
		hit.context = rewriteContext(doc.body, hit.from, hit.to)
		preview.hits = append(preview.hits, hit)
		at, runes, line = hit.to, hit.end, hit.line+strings.Count(hit.before, "\n")
	}
}

func planReplacements(docs []rewriteDocument, rule rewriteRule) rewritePreview {
	p := rewritePreview{docs: docs}
	rx, err := rule.compile()
	if err != nil {
		p.diagnostic = err.Error()
		return p
	}
	for _, doc := range docs {
		var edits []rewriteHit
		for _, m := range rx.FindAllStringSubmatchIndex(doc.body, -1) {
			if rule.whole && !rewriteWholeWord(doc.body, m[0], m[1]) {
				continue
			}
			replacement := rule.replacement
			if rule.regex {
				replacement = string(rx.ExpandString(nil, replacement, doc.body, m))
			}
			edits = append(edits, rewriteHit{from: m[0], to: m[1], after: replacement})
		}
		p.addBody(doc, edits)
	}
	return p
}

func draftHeadings(d rewriteDocument) []renameHeading {
	parsed := parser.Parse(d.body)
	var out []renameHeading
	prev, at := 0, 0
	for i := 1; i < parsed.Len(); i++ {
		h := parsed.Block(i)
		if h.Kind != parser.Heading {
			continue
		}
		var title strings.Builder
		first, last := h.End, h.Start
		for _, in := range parsed.Inlines(i) {
			title.WriteString(in.Text)
			first = min(first, in.Start)
			last = max(last, in.End)
		}
		name := strings.TrimSpace(title.String())
		if name == "" || first >= last || first < h.Start || last > len(d.body) {
			continue
		}
		at += utf8.RuneCountInString(d.body[prev:h.Start])
		prev = h.Start
		out = append(out, renameHeading{doc: d.doc, name: name, level: h.Level, from: first, to: last, offset: at})
	}
	return out
}

func planHeadings(docs []rewriteDocument, filter string) rewritePreview {
	p := rewritePreview{docs: docs}
	for _, doc := range docs {
		var edits []rewriteHit
		for _, heading := range draftHeadings(doc) {
			if !matches(filter, heading.name, doc.title) {
				continue
			}
			edits = append(edits, rewriteHit{from: heading.from, to: heading.to, heading: &heading, tag: fmt.Sprintf("H%d", heading.level)})
		}
		p.addBody(doc, edits)
	}
	return p
}

func rewriteWikiSpelling(r wikiRef) string {
	text := "[[" + wikiEscape(r.target)
	if r.section != "" {
		text += "#" + wikiEscape(r.section)
	}
	if r.alias != "" {
		text += "|" + wikiEscape(r.alias)
	}
	return text + "]]"
}

// Rename changes only the chosen heading/title and explicit, unambiguous
// references. Closed notes contribute impact counts, never draft patches.
func planRename(docs []rewriteDocument, book *wikiBook, subject *sheetDraft, heading *renameHeading, newName string) rewritePreview {
	p := rewritePreview{docs: docs}
	name := strings.TrimSpace(newName)
	if name == "" || strings.ContainsAny(name, "\r\n") {
		p.diagnostic = "请输入一行新标题"
		return p
	}
	idx := slices.IndexFunc(docs, func(doc rewriteDocument) bool { return doc.doc == subject })
	if idx < 0 {
		p.diagnostic = "目标文稿已关闭"
		return p
	}
	target := docs[idx]
	oldName := target.title
	ambiguousHeading := false
	if heading != nil {
		oldName = heading.name
		same := 0
		for _, h := range draftHeadings(target) {
			if wikiKey(h.name) == wikiKey(oldName) {
				same++
			}
			if wikiKey(h.name) == wikiKey(name) && h.from != heading.from {
				p.diagnostic = "本文已有同名小标题"
				return p
			}
		}
		ambiguousHeading = same > 1
	}
	if name == oldName {
		p.diagnostic = "输入与原文不同的新标题"
		return p
	}
	if heading == nil {
		p.hits = append(p.hits, rewriteHit{doc: subject, before: oldName, after: name, context: oldName, title: true, required: true, tag: "文稿标题"})
	}
	open := map[string]bool{}
	for _, d := range docs {
		open[d.doc.id] = true
	}
	needsID := strings.HasPrefix(name, "id:") || slices.ContainsFunc(book.titles[wikiKey(name)], func(id string) bool { return id != subject.id })
	match := func(source string, r wikiRef) bool {
		if heading == nil {
			if strings.HasPrefix(r.target, "id:") || wikiKey(r.target) != wikiKey(oldName) {
				return false
			}
		} else if wikiKey(r.section) != wikiKey(oldName) {
			return false
		}
		ids := book.resolve(source, r)
		local := source == subject.id && r.target == "" && heading != nil
		if !local && !slices.Contains(ids, subject.id) {
			return false
		}
		if !local && len(ids) > 1 || ambiguousHeading {
			p.ambiguous++
			return false
		}
		return true
	}
	for _, id := range book.order {
		if open[id] {
			continue
		}
		for _, r := range book.pages[id].refs {
			if match(id, r) {
				p.external++
				break
			}
		}
	}
	for _, d := range docs {
		var patches []rewriteHit
		if d.doc == subject && heading != nil {
			patches = append(patches, rewriteHit{from: heading.from, to: heading.to, after: name, required: true, tag: "小标题"})
		}
		for _, r := range wikiScan(d.body) {
			if !match(d.doc.id, r) {
				continue
			}
			if heading != nil {
				if d.doc == subject && r.from < heading.to && r.to > heading.from {
					continue
				}
				r.section = name
			} else if needsID {
				r.target = "id:" + subject.id
				r.alias = cmp.Or(r.alias, name)
			} else {
				r.target = name
			}
			patches = append(patches, rewriteHit{from: r.from, to: r.to, after: rewriteWikiSpelling(r), tag: "内链"})
		}
		p.addBody(d, patches)
	}
	return p
}

// The native editor indexes caret and selection positions in runes. Keep
// both endpoints, even when the selection is backwards or spans matches.
func rewriteOffset(pos int, edits []rewriteHit) int {
	delta := 0
	for _, e := range edits {
		if e.title {
			continue
		}
		if pos < e.start {
			break
		}
		size := utf8.RuneCountInString(e.after)
		if pos < e.end {
			return e.start + delta + min(pos-e.start, size)
		}
		delta += size - (e.end - e.start)
	}
	return pos + delta
}

type rewriteChange struct{ before, after rewriteDocument }

func (p rewritePreview) changes(ignore map[int]bool) []rewriteChange {
	grouped := map[*sheetDraft][]rewriteHit{}
	for i, e := range p.hits {
		if e.before != e.after && (e.required || !ignore[i]) {
			grouped[e.doc] = append(grouped[e.doc], e)
		}
	}
	var changes []rewriteChange
	for _, before := range p.docs {
		edits := grouped[before.doc]
		if len(edits) == 0 {
			continue
		}
		after := before
		var body strings.Builder
		prev := 0
		for _, edit := range edits {
			if edit.title {
				after.title = edit.after
				continue
			}
			body.WriteString(before.body[prev:edit.from])
			body.WriteString(edit.after)
			prev = edit.to
		}
		body.WriteString(before.body[prev:])
		after.body = body.String()
		after.start = rewriteOffset(before.start, edits)
		after.end = rewriteOffset(before.end, edits)
		changes = append(changes, rewriteChange{before, after})
	}
	return changes
}
