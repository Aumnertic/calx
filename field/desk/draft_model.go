package main

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func (d draftContent) valid() bool {
	if d.Mode == "collection" {
		return d.validCollection()
	}
	if d.Mode == "schedule" {
		return d.Name != "" && d.validSchedule()
	}
	if d.Name == "" || len(d.Sheets) == 0 && !(d.Mode == "templates" && len(d.TemplateSets) > 0) {
		return false
	}
	seen := map[string]bool{}
	for _, s := range d.Sheets {
		if seen[s.ID] || s.Start < 0 || s.End < 0 {
			return false
		}
		seen[s.ID] = true
		if d.Mode == "desk" && s.ID == "" {
			return false
		}
		if d.Mode == "templates" && !slices.Contains(kinds, s.ID) {
			return false
		}
		if s.Start > len(s.Text) || s.End > len(s.Text) {
			return false
		}
	}
	switch d.Mode {
	case "file":
		if len(d.Sheets) != 1 {
			return false
		}
		k := fileTokenKey(d.Subject)
		return k.ID != "" && (fileIsEntry(k) || workspaceKinds[k.Kind] != "") && d.Sheets[0].ID == d.Subject
	case "outline":
		return d.validOutline()
	case "review":
		return d.validReview()
	case "week":
		unit, date, ok := strings.Cut(d.Period, "/")
		return ok && len(d.Sheets) == 2 && !parseDay(date).IsZero() && span(unit, parseDay(date)).key() == d.Period
	case "templates":
		for k, x := range d.TemplateSets {
			if x.Before.validate(k, false) != nil || x.After.validate(k, false) != nil {
				return false
			}
		}
		return slices.Contains(kinds, d.Focus)
	case "desk":
		return seen[d.Focus] && (!d.Split || seen[d.Peer]) && seen[d.Subject]
	case "edit", "prose", "textEntry", "capture":
		if !d.Composition.valid() || d.Base == nil || d.Document == nil || len(d.Sheets) != 1 || d.Document.ID != d.Subject || d.Base.ID != d.Subject || !slices.Contains(kinds, d.Document.Kind) {
			return false
		}
		return d.Mode == "edit" || d.Mode == "capture" && d.Subject == "" || checkTemplate(d.Document.Kind, d.Template) == nil
	}
	return false
}

func draftCursor(n int, text string) int { return min(max(0, n), utf8.RuneCountInString(text)) }

// Snapshot the fields this editor is allowed to change. In particular,
// source URLs, provenance and synchronization state stay in the workspace.
func draftEntry(e Entry) Entry {
	return Entry{ID: e.ID, Kind: e.Kind, Title: e.Title, Note: e.Note, At: e.At, Next: e.Next, Review: e.Review, ReviewEvery: e.ReviewEvery, Due: e.Due, Group: e.Group, Progress: e.Progress}
}

func draftName(name, fallback string) string {
	if strings.TrimSpace(name) != "" {
		return name
	}
	return fallback
}

func (a *state) localDraftMode() string {
	mode := a.modal.Peek()
	if mode == "discard" {
		return a.editing
	}
	return mode
}

func draftSlotName(mode string) string {
	switch mode {
	case "textEntry", "prose", "edit", "capture", "outline", "file":
		return "entity"
	case "periodReview":
		return "week"
	case "templates", "week", "desk", "review", "schedule", "collection":
		return mode
	}
	return ""
}

func (a *state) captureJournal() (draftContent, bool) {
	p := a.period()
	if a.localDraftMode() == "periodReview" && a.periodReview != nil {
		p = a.periodReview.span
	}
	prior := a.field.Board.Periods[p.key()]
	outlook, reflection := a.input.Peek(), a.body.Peek()
	d := draftContent{Mode: "week", Name: p.label() + " · " + p.name + "手记", Period: p.key(), Sheets: []draftSheet{
		{ID: "outlook", Title: "展望", Text: outlook, OldText: prior.Outlook, Changed: outlook != prior.Outlook},
		{ID: "reflection", Title: p.name + "报", Text: reflection, OldText: prior.Reflection, Changed: reflection != prior.Reflection},
	}}
	return d, outlook != prior.Outlook || reflection != prior.Reflection
}

func (a *state) captureDesk() (draftContent, bool) {
	w := a.writer
	if w == nil || len(w.docs) == 0 || w.focused == nil {
		return draftContent{}, false
	}
	d := draftContent{Mode: "desk", Name: "书桌", Focus: w.focused.id, Subject: w.docs[w.active].id, Split: w.split}
	if w.peer != nil {
		d.Peer = w.peer.id
	}
	changed := false
	for _, doc := range w.docs {
		item := draftSheet{ID: doc.id, Reading: doc.reading}
		if doc.dirty() {
			if !changed {
				d.Name = "书桌 · " + draftName(doc.title.Peek(), "未命名")
			}
			changed = true
			doc.rememberCursor()
			item.Changed = true
			item.Title, item.OldTitle = doc.title.Peek(), doc.originalTitle
			item.Text, item.OldText = doc.text.Peek(), doc.originalText
			item.Start, item.End = draftCursor(doc.start, item.Text), draftCursor(doc.end, item.Text)
		}
		d.Sheets = append(d.Sheets, item)
	}
	return d, changed
}

func (a *state) captureText(ts *textSession) (draftContent, bool) {
	if ts == nil {
		return draftContent{}, false
	}
	if ts.definitions {
		return captureTemplateLibrary(ts)
	}
	if !ts.dirty() {
		return draftContent{}, false
	}
	base := draftEntry(ts.base)
	if ts.wasDirty {
		if original := a.field.entry(ts.base.ID); original != nil {
			base = draftEntry(*original)
		}
	}
	if ts.creating {
		base = Entry{Kind: ts.base.Kind}
	}
	d := draftContent{Mode: "textEntry", Name: draftName(ts.base.Title, "新建"+names[ts.base.Kind]), Subject: ts.base.ID, Base: &base,
		Template: ts.sourceTemplate(), Collection: a.work.createIn, Activity: a.linkedActivity}
	doc := draftEntry(ts.base)
	if ts.prose != nil {
		d.FromProse = true
		doc = draftEntry(ts.prose.projected)
	}
	sheet := draftSheet{ID: doc.ID, Changed: true}
	if ts.writing() {
		p := ts.prose
		p.rememberCursor()
		doc = draftEntry(p.value())
		d.Mode = "prose"
		d.Name = draftName(doc.Title, "未命名"+names[doc.Kind])
		sheet.Title, sheet.Text = doc.Title, doc.Note
		sheet.Start, sheet.End = draftCursor(p.sheet.start, doc.Note), draftCursor(p.sheet.end, doc.Note)
		sheet.Reading = p.reading.Peek()
		if p.titleFocus {
			d.Focus = "title"
		}
	} else {
		raw := ts.drafts[doc.Kind]
		sheet.Title, sheet.Text = d.Name, raw.value()
		// Raw template editors expose UTF-8 byte positions.
		sheet.Start = min(len(sheet.Text), max(0, ui.Untrack(raw.st.Cursor)))
		sheet.End = sheet.Start
		if e, err := ts.read(); err == nil {
			d.Name = draftName(e.Title, d.Name)
		}
	}
	if c := ts.composer(); c != nil {
		d.Composition = c.capture()
	}
	d.Document = &doc
	d.Sheets = []draftSheet{sheet}
	return d, true
}

func (a *state) captureForm() (draftContent, bool) {
	if !a.dirty {
		return draftContent{}, false
	}
	doc := draftEntry(a.formEntry())
	original := Entry{Kind: doc.Kind}
	if e := a.field.entry(a.editID); e != nil {
		original = draftEntry(*e)
	}
	content := draftContent{Mode: "edit", Name: draftName(doc.Title, "新建"+names[doc.Kind]), Subject: doc.ID, Base: &original, Document: &doc,
		Activity: a.linkedActivity, Collection: a.work.createIn, When: a.when.Peek(), Interval: a.reminder.interval.Peek(),
		Sheets: []draftSheet{{ID: doc.ID, Title: doc.Title, Text: doc.Note, Changed: true}}}
	return content, true
}

func (a *state) localDraftContent(mode string) (draftContent, bool) {
	switch mode {
	case "week", "periodReview":
		return a.captureJournal()
	case "review":
		return a.captureReview()
	case "file":
		return a.captureSourceDraft()
	case "edit":
		return a.captureForm()
	case "capture":
		if a.capture == nil || a.capture.key.Peek() == "collection" || a.capture.key.Peek() == "event" {
			return draftContent{}, false
		}
		d, dirty := a.captureForm()
		d.Mode = "capture"
		return d, dirty
	case "outline":
		return a.captureOutlineDraft()
	case "collection":
		return a.captureCollection()
	case "schedule":
		return a.captureSchedule()
	case "templates", "textEntry":
		if a.textEdit != nil && a.textEdit.fileOrigin != nil {
			return a.captureSourceDraft()
		}
		return a.captureText(a.textEdit)
	case "desk":
		return a.captureDesk()
	}
	return draftContent{}, false
}

func (d draftContent) summary() string {
	switch d.Mode {
	case "week":
		return "周期手记"
	case "review":
		return "周回顾"
	case "prose":
		return "单篇写作"
	case "templates":
		return "模板"
	case "textEntry":
		return "模板文本"
	case "capture":
		return "快速新建"
	case "file", "edit":
		return "工作区文件"
	case "outline":
		return "分行整理"
	case "collection":
		return d.collectionSummary()
	case "schedule":
		return d.Schedule.scopeName()
	default:
		return "多篇书桌"
	}
}

func (d draftContent) markdown() string {
	if d.Mode == "file" || d.Mode == "outline" {
		return d.Sheets[0].Text
	}
	if d.Mode == "collection" {
		return d.Canvas.markdown()
	}
	if d.Mode == "schedule" {
		return d.Schedule.markdown()
	}
	if d.Mode == "templates" && len(d.TemplateSets) > 0 {
		return d.templateBackup()
	}
	var pages []string
	for _, s := range d.Sheets {
		if !s.Changed && d.Mode != "week" && d.Mode != "review" {
			continue
		}
		if d.Mode == "textEntry" {
			return s.Text
		}
		if d.Mode == "templates" && len(d.Sheets) == 1 {
			return s.Text
		}
		if d.Mode == "prose" || d.Mode == "edit" || d.Mode == "capture" {
			if raw, err := renderTemplate(d.Document.Kind, draftName(d.Template, defaultTemplate(d.Document.Kind)), *d.Document, false); err == nil {
				return raw
			}
		}
		pages = append(pages, "# "+s.Title+"\n\n"+s.Text)
	}
	if d.Mode == "review" && d.Review != nil {
		if len(d.Review.Pending) > 0 {
			pages = append(pages, "# 承接决定\n\n"+d.Review.decisions())
		}
		if !slices.Equal(d.Review.Tray, d.Review.BaseTray) {
			pages = append(pages, "# 暂存条目\n\n"+strings.Join(d.Review.Tray, "\n"))
		}
	}
	return strings.Join(pages, "\n\n---\n\n")
}
