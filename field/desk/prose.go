package main

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// The same session owns both views of a document. Keep metadata apart
// from the two editable strings so pasted Markdown is always just prose.
// The template is interpreted only when explicitly leaving its source view.
type proseDraft struct {
	create               *proseComposer
	sheet                *sheetDraft
	heading              *ui.TextAreaElement
	source               string
	initial, projected   Entry
	template, reading    *ui.Signal[bool]
	compare, zen         *ui.Signal[bool]
	titleFocus           bool
	titleStart, titleEnd int
}

func (ts *textSession) writing() bool {
	return ts.prose != nil && !ts.prose.template.Peek()
}

func (ts *textSession) composing() bool {
	if c := ts.composer(); c != nil && c.active != nil && c.active.Composing() {
		return true
	}
	if ts.writing() {
		p := ts.prose
		return p.sheet.composing() || p.heading != nil && p.heading.Composing()
	}
	return ts.drafts[ts.kind.Peek()].st.Composing()
}

func (ts *textSession) sourceTemplate() string {
	if ts.prose != nil {
		return ts.prose.source
	}
	return ts.drafts[ts.base.Kind].source
}

func (a *state) writeEntry(id string) {
	if a.field.entry(id) == nil || a.field.Bin[id] != "" {
		return
	}
	a.prepareExisting(id)
	a.beginProse()
}

func (a *state) writeNew(kind string) {
	if !slices.Contains(kinds, kind) {
		kind = "idea"
	}
	a.newEntry()
	a.kind.Set(kind)
	a.beginProse()
}

func (a *state) beginProse() {
	base := a.formEntry()
	creating := a.editID == ""
	source := a.field.templateFor(base.Kind)
	initial := base
	if creating && initial.Note == "" {
		// Insert once at creation. An intentionally cleared outline must
		// stay empty through subsequent template switches and saves.
		tpl, err := parseEntryTemplate(base.Kind, source)
		if err != nil {
			a.formError.Set(err.Error())
			return
		}
		initial.Note = entityStarter(initial, tpl.scaffold, a.today)
	}
	ts := newTextSession(base.Kind, false)
	ts.base, ts.creating, ts.wasDirty = base, creating, a.dirty
	ts.raw.Set(false)
	a.attachProse(ts, initial, source)
	a.textEdit = ts
	a.modal.Set("textEntry")
}

func (a *state) attachProse(ts *textSession, initial Entry, source string) {
	base, creating := ts.base, ts.creating
	doc := &sheetDraft{
		id: base.ID, title: ui.NewSignal(initial.Title), text: ui.NewSignal(initial.Note),
		originalTitle: initial.Title, originalText: initial.Note, scroll: ui.NewScrollState(),
	}
	if !creating {
		doc.start = utf8.RuneCountInString(initial.Note)
		doc.end = doc.start
	}
	ts.prose = &proseDraft{
		source: source, initial: initial, projected: initial, sheet: doc,
		template: ts.raw, reading: ui.NewSignal(false), compare: ui.NewSignal(false), zen: ui.NewSignal(false), titleFocus: creating && initial.Title == "",
	}
	if creating {
		ts.wasDirty = ts.wasDirty || base.Title != "" || base.Note != ""
		ts.prose.create = a.newComposer(ts)
	}
}

// A draft started through the explicit template command can enter the
// same writing scene without ever switching to a form. Keep the source
// buffer active on parse failure so even incomplete Markdown is safe.
func (a *state) promoteCreation(ts *textSession) {
	if !ts.creating || ts.prose != nil || ts.composing() {
		return
	}
	raw := ts.drafts[ts.base.Kind]
	initial := ts.base
	if tpl, err := parseEntryTemplate(initial.Kind, raw.source); err == nil && initial.Note == "" {
		initial.Note = entityStarter(initial, tpl.scaffold, a.today)
	}
	a.attachProse(ts, initial, raw.source)
	ts.prose.projected = ts.base
}

func (p *proseDraft) value() Entry {
	e := p.projected
	if p.create != nil {
		e = p.create.project(e)
	}
	e.Title, e.Note = p.sheet.title.Peek(), p.sheet.text.Peek()
	return e
}

func (p *proseDraft) changed() bool {
	return p.value() != p.initial || p.create != nil && p.create.changed()
}

func (p *proseDraft) read() (Entry, error) {
	e := p.value()
	if strings.TrimSpace(e.Title) == "" {
		return e, errors.New("请先写下标题")
	}
	if strings.ContainsAny(e.Title, "\r\n") {
		return e, errors.New("标题只能有一行")
	}
	if err := templateTextError(e.Title); err != nil {
		return e, err
	}
	if err := templateTextError(e.Note); err != nil {
		return e, err
	}
	return e, nil
}

func (p *proseDraft) recoveryText() string {
	e := p.value()
	if full, err := renderTemplate(e.Kind, p.source, e, false); err == nil {
		return full
	}
	// A legacy record might have line breaks in a single-line header
	// field. Its two editable strings can still be recovered verbatim.
	return "# " + e.Title + "\n\n" + e.Note
}

func (p *proseDraft) rememberCursor() {
	p.sheet.rememberCursor()
	if p.heading != nil {
		p.titleStart, p.titleEnd = p.heading.TextSelection()
	}
}

func (p *proseDraft) toggleReading() {
	p.rememberCursor()
	p.reading.Set(!p.reading.Peek())
}

// Source cursors use bytes in the editor's LF view. The writing controls
// use runes and the original line endings. Never normalize the saved text.
func (p *proseDraft) sourceCursor(doc *textBuffer) int {
	text := doc.st.Buffer.String()
	tpl, err := parseEntryTemplate(p.projected.Kind, p.source)
	if err != nil {
		return len(text)
	}
	at := 0
	for _, column := range tpl.header {
		line, _, more := strings.Cut(text[at:], "\n")
		if p.titleFocus && column.field == tplTitle {
			rs := []rune(p.sheet.title.Peek())
			return at + min(len(line), len(column.prefix)+len(string(rs[:min(p.titleEnd, len(rs))])))
		}
		if !more {
			return len(text)
		}
		at += len(line) + 1
	}
	body := []rune(p.sheet.text.Peek())
	prefix := string(body[:min(p.sheet.end, len(body))])
	return min(len(text), at+len(strings.ReplaceAll(prefix, "\r\n", "\n")))
}

func (a *state) showTemplateText(ts *textSession) {
	if ts.fileOrigin != nil {
		ts.fileOrigin.finishWriting(false)
		return
	}
	if !ts.writing() || ts.composing() {
		return
	}
	p := ts.prose
	if c := ts.composer(); c != nil {
		if !c.check() {
			return
		}
		c.panel.Set("")
	}
	p.rememberCursor()
	entry := p.value()
	doc := ts.drafts[entry.Kind]
	if doc == nil || entry != p.projected || doc.source != p.source {
		src, err := renderTemplate(entry.Kind, p.source, entry, false)
		if err != nil {
			ts.message.Set(err.Error())
			return
		}
		doc = a.textBuffer(p.source, src, -1)
		if initial, err := renderTemplate(entry.Kind, p.source, p.initial, false); err == nil {
			doc.original = strings.ReplaceAll(initial, "\r\n", "\n")
		}
		ts.drafts[entry.Kind] = doc
		p.projected = entry
	}
	doc.cursor = p.sourceCursor(doc)
	ts.message.Set("")
	ts.preview.Set(false)
	p.template.Set(true)
}

func (a *state) returnToProse(ts *textSession) {
	if ts.prose == nil || ts.writing() || ts.composing() {
		return
	}
	p := ts.prose
	entry, err := ts.read()
	if err != nil {
		// A blank new title is allowed while drafting, but never saved.
		// If all header fields are untouched, take the body as-is.
		blank := p.projected
		blank.Note = ""
		header, e := renderTemplate(blank.Kind, p.source, blank, false)
		content := ts.drafts[blank.Kind].value()
		if blank.Title != "" || e != nil || !strings.HasPrefix(content, header) {
			ts.message.Set(err.Error())
			ts.preview.Set(false)
			return
		}
		entry = blank
		entry.Note = content[len(header):]
	}
	if entry.Note != p.sheet.text.Peek() {
		p.sheet.start = utf8.RuneCountInString(entry.Note)
		p.sheet.end = p.sheet.start
	}
	if entry.Title != p.sheet.title.Peek() {
		p.titleStart = utf8.RuneCountInString(entry.Title)
		p.titleEnd = p.titleStart
	}
	p.projected = entry
	if c := ts.composer(); c != nil {
		c.accept(entry)
		c.bump()
	}
	p.sheet.title.Set(entry.Title)
	p.sheet.text.Set(entry.Note)
	p.titleFocus = entry.Title == ""
	p.reading.Set(false)
	ts.message.Set("")
	p.template.Set(false)
}
