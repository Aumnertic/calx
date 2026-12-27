package main

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

// The target keeps the editor that opened the comparison. Draft signals
// always take precedence over the copy in the workspace.
type versionTarget struct {
	key     string
	session *textSession
	sheet   *sheetDraft
	journal *journalSession
}

func (t versionTarget) standalone() bool {
	return t.session == nil && t.sheet == nil && t.journal == nil
}

func (t versionTarget) current(a *state, key string) (versionDocument, bool, error) {
	current, exists := versionAt(&a.field, key)
	if !exists {
		current = versionDocument{Key: key}
	}
	switch {
	case t.journal != nil:
		if t.journal.composing() {
			return current, exists, errors.New("请先确认输入法中的文字")
		}
		current.Journal = Journal{Outlook: a.input.Peek(), Reflection: a.body.Peek()}
		exists = true
	case t.session != nil:
		if t.session.composing() {
			return current, exists, errors.New("请先确认输入法中的文字")
		}
		if t.session.writing() {
			current = entryVersion(t.session.prose.value(), false)
		} else {
			entry, err := t.session.read()
			if err != nil {
				return current, exists, errors.New("当前模板还不能解析，可先复制历史版本")
			}
			current = entryVersion(entry, false)
		}
	case t.sheet != nil:
		if t.sheet.composing() {
			return current, exists, errors.New("请先确认输入法中的文字")
		}
		current.Entry.Title, current.Entry.Note = t.sheet.title.Peek(), t.sheet.text.Peek()
	}
	return current, exists, nil
}

func (t versionTarget) allowed(d versionDocument, field string) bool {
	if field == "title" || field == "note" || field == "outlook" || field == "reflection" {
		return true
	}
	// The desk edits only title and body. A raw template may intentionally
	// omit metadata fields, so changes to them belong to the prose editor.
	if t.sheet != nil && t.session == nil || t.session != nil && !t.session.writing() {
		return false
	}
	switch field {
	case "group", "progress":
		return d.Entry.Kind == "track"
	case "at":
		return d.Entry.Kind == "activity" || d.Entry.Kind == "event"
	case "next", "due", "review", "interval":
		return true
	}
	return false
}

func historyReplaceBody(doc *sheetDraft, value string) {
	if doc.text.Peek() == value {
		return
	}
	if doc.editor == nil {
		doc.text.Set(value)
		return
	}
	x, y := doc.editor.TextSelection()
	doc.editor.ReplaceText(0, utf8.RuneCountInString(doc.text.Peek()), value)
	if doc.text.Peek() != value {
		doc.text.Set(value)
	}
	doc.editor.SetTextSelection(draftCursor(x, value), draftCursor(y, value))
}

func historyReplaceSheet(doc *sheetDraft, title, body string, p *proseDraft) {
	historyReplaceBody(doc, body)
	if doc.title.Peek() == title {
		return
	}
	n := utf8.RuneCountInString(doc.title.Peek())
	switch {
	case doc.heading != nil:
		doc.heading.ReplaceText(0, n, title)
	case p != nil && p.heading != nil:
		p.heading.ReplaceText(0, n, title)
	default:
		doc.title.Set(title)
	}
}

// Retain provenance, identity and unrelated live fields when restoring
// a subset of a historical entry.
func applyVersionMetadata(p *proseDraft, next versionDocument) {
	e := p.projected
	e.Group, e.Progress, e.Next = next.Entry.Group, next.Entry.Progress, next.Entry.Next
	e.At, e.Due, e.Review, e.ReviewEvery = next.Entry.At, next.Entry.Due, next.Entry.Review, next.Entry.ReviewEvery
	p.projected = e
}

// No publish call is permitted here. Restoring a version and committing a
// workspace edit are deliberately separate user actions.
func (t versionTarget) install(a *state, expected, next versionDocument) error {
	current, _, err := t.current(a, next.Key)
	if err != nil {
		return err
	}
	if current != expected {
		return errors.New("当前文稿已变化，请重新对照")
	}
	if t.journal != nil {
		if a.modal.Peek() != "week" || t.journal.span.key() != next.Key {
			return errors.New("手记已关闭")
		}
		historyReplaceBody(&t.journal.fields[0], next.Journal.Outlook)
		historyReplaceBody(&t.journal.fields[1], next.Journal.Reflection)
		t.journal.edited()
	} else if t.session != nil {
		if a.textEdit != t.session || a.modal.Peek() != "textEntry" {
			return errors.New("编辑器已关闭")
		}
		if !t.session.writing() {
			if err := t.patchRaw(next); err != nil {
				return err
			}
		} else {
			p := t.session.prose
			historyReplaceSheet(p.sheet, next.Entry.Title, next.Entry.Note, p)
			// Keep hidden provenance and identity from the live record.
			applyVersionMetadata(p, next)
			delete(t.session.drafts, next.Entry.Kind)
		}
		t.session.message.Set("")
	} else if t.sheet != nil {
		if a.modal.Peek() != "desk" || a.writer == nil || !slices.Contains(a.writer.docs, t.sheet) {
			return errors.New("文稿已关闭")
		}
		historyReplaceSheet(t.sheet, next.Entry.Title, next.Entry.Note, nil)
		a.deskChanged()
	} else {
		if a.modal.Peek() != "versionHistory" {
			return errors.New("历史记录已关闭")
		}
		if p, ok := historyPeriod(next.Key); ok {
			a.v.Period, a.v.Pivot, a.v.Week = p.unit, p.start, monday(p.start)
			a.open("week")
			a.input.Set(next.Journal.Outlook)
			a.body.Set(next.Journal.Reflection)
			a.dirty = true
		} else {
			id := next.entryID()
			if a.field.entry(id) == nil || a.field.Bin[id] != "" {
				return errors.New("条目已移除，可另存副本")
			}
			a.writeEntry(id)
			p := a.textEdit.prose
			p.sheet.title.Set(next.Entry.Title)
			p.sheet.text.Set(next.Entry.Note)
			applyVersionMetadata(p, next)
		}
	}
	if a.versions.pref.Enabled {
		a.versions.recovered[next.Key] = next
	}
	return nil
}

// Rewrite only the title slot and body tail. Preserve custom field names,
// fixed header whitespace and other fields, including unsaved edits.
func (t versionTarget) patchRaw(next versionDocument) error {
	ts := t.session
	current, err := ts.read()
	if err != nil {
		return err
	}
	doc := ts.drafts[ts.base.Kind]
	template, err := parseEntryTemplate(ts.base.Kind, doc.source)
	if err != nil {
		return err
	}
	original := doc.value()
	rest := original
	var text strings.Builder
	for _, col := range template.header {
		line, tail, more := cutTemplateLine(rest)
		if col.field == tplTitle && current.Title != next.Entry.Title {
			text.WriteString(col.prefix + next.Entry.Title + col.suffix)
			if more {
				if strings.HasPrefix(rest[len(line):], "\r\n") {
					text.WriteByte('\r')
				}
				text.WriteByte('\n')
			}
		} else {
			text.WriteString(rest[:len(rest)-len(tail)])
		}
		rest = tail
	}
	if next.Entry.Note != "" && !strings.HasSuffix(text.String(), "\n") {
		text.WriteByte('\n')
	}
	text.WriteString(next.Entry.Note)
	updated := text.String()
	if _, err := readTemplate(ts.base.Kind, doc.source, updated, ts.base); err != nil {
		return err
	}
	doc.st.Select(0, doc.st.Buffer.Len())
	doc.st.Insert(updated)
	return nil
}
