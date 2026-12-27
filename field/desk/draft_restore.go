package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// A comparison is against the live editable fields, never a hash of the
// entire workspace. An unrelated new activity must not block recovery.
type draftDifference struct {
	title, local, current string
	conflict              bool
}

func draftDocumentText(d draftContent, e Entry) string {
	if content, err := renderTemplate(e.Kind, draftName(d.Template, defaultTemplate(e.Kind)), e, false); err == nil {
		return content
	}
	return "# " + e.Title + "\n\n" + e.Note
}

func (d draftContent) differences(f *Field) []draftDifference {
	var rows []draftDifference
	switch d.Mode {
	case "file":
		return d.fileDifferences(f)
	case "outline":
		return d.outlineDifferences(f)
	case "collection":
		issue := d.collectionConflict(f)
		current := issue
		if live, ok := d.liveCollection(f); ok {
			current = strings.TrimSpace(current + "\n" + freezeCollection(live).description(""))
		}
		return []draftDifference{{d.Name, d.markdown(), current, issue != ""}}
	case "review":
		return d.reviewDifferences(f)
	case "schedule":
		return d.scheduleDifferences(f)
	case "week":
		j := f.Board.Periods[d.Period]
		for i, current := range []string{j.Outlook, j.Reflection} {
			s := d.Sheets[i]
			rows = append(rows, draftDifference{s.Title, s.Text, current, current != s.OldText && current != s.Text})
		}
	case "desk":
		for _, s := range d.Sheets {
			if !s.Changed {
				continue
			}
			e := f.entry(s.ID)
			row := draftDifference{title: draftName(s.Title, "无标题"), local: "# " + s.Title + "\n\n" + s.Text, current: "该文稿已移除", conflict: true}
			if e != nil && f.Bin[s.ID] == "" {
				row.current = "# " + e.Title + "\n\n" + e.Note
				row.conflict = (s.OldTitle != e.Title || s.OldText != e.Note) && (s.Title != e.Title || s.Text != e.Note)
			}
			rows = append(rows, row)
		}
	case "templates":
		return d.compareTemplates(f)
	default:
		row := draftDifference{title: d.Name, local: d.markdown(), current: "新建条目，尚无正式版本"}
		if d.Subject != "" {
			if e := f.entry(d.Subject); e == nil || f.Bin[d.Subject] != "" {
				row.current = "这条记录已移除"
				row.conflict = true
			} else {
				row.current = draftDocumentText(d, *e)
				row.conflict = draftEntry(*e) != *d.Base && row.local != row.current
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func (d draftContent) conflict(f *Field) bool {
	if d.Mode == "collection" {
		return d.collectionConflict(f) != ""
	}
	return slices.ContainsFunc(d.differences(f), func(diff draftDifference) bool { return diff.conflict })
}

func (a *state) recoverLocalDraft(row storedDraft, copyOnly bool) error {
	// Re-read the record before use. Another window may have updated it
	// since the comparison opened. Recovery always creates a new editing
	// session; it never acquires the source record's write key.
	if row.Trashed || !row.Draft.valid() {
		return errDraftKey
	}
	current, err := draftStorageRead(row.ID)
	if err != nil || string(current) != string(row.raw) {
		return errDraftChanged
	}
	d := row.Draft
	if d.Mode == "outline" {
		return a.restoreOutlineDraft(d)
	}
	if d.Mode == "collection" {
		return a.restoreCollectionDraft(d, copyOnly)
	}
	if d.Mode == "schedule" {
		return a.restoreScheduleDraft(d, copyOnly)
	}
	if copyOnly {
		a.newEntry()
		a.kind.Set("idea")
		a.input.Set(d.Name + " · 草稿副本")
		a.body.Set(d.markdown())
		a.dirty = true
		a.beginProse()
		a.textEdit.message.Set("这是独立的想法草稿。按保存才会创建新条目。")
		return nil
	}
	if d.conflict(&a.field) {
		return errors.New("正式内容已变化，请先对照并选择保留两版")
	}
	switch d.Mode {
	case "file":
		return a.resumeSourceDraft(d)
	case "review":
		return a.restoreReview(d)
	case "week":
		unit, stamp, _ := strings.Cut(d.Period, "/")
		a.v.Period, a.v.Pivot = unit, parseDay(stamp)
		a.v.Week = monday(a.v.Pivot)
		a.open("week")
		a.input.Set(d.Sheets[0].Text)
		a.body.Set(d.Sheets[1].Text)
		a.dirty = true
	case "templates":
		a.restoreTemplateLibrary(d)
	case "desk":
		var ids []string
		for _, s := range d.Sheets {
			if a.field.entry(s.ID) != nil && a.field.Bin[s.ID] == "" {
				ids = append(ids, s.ID)
			}
		}
		if len(ids) == 0 {
			return errors.New("原文稿都已移除，可以保留副本")
		}
		a.openDesk(ids)
		w := a.writer
		for _, s := range d.Sheets {
			i := slices.Index(ids, s.ID)
			if i < 0 {
				continue
			}
			doc := w.docs[i]
			doc.reading = s.Reading
			if s.Changed {
				doc.title.Set(s.Title)
				doc.text.Set(s.Text)
				doc.start, doc.end = draftCursor(s.Start, s.Text), draftCursor(s.End, s.Text)
			}
		}
		w.active = max(0, slices.Index(ids, d.Subject))
		w.peer = nil
		if i := slices.Index(ids, d.Peer); i >= 0 && i != w.active {
			w.peer = w.docs[i]
		}
		w.split = d.Split && w.peer != nil
		w.selectDraft(w.docs[max(0, slices.Index(ids, d.Focus))])
		if w.focused != w.peer && w.focused != w.docs[w.active] {
			w.active = slices.Index(w.docs, w.focused)
		}
		w.refresh()
		a.deskChanged()
	case "prose", "textEntry", "edit", "capture":
		a.restoreLocalEntity(d)
	default:
		return errDraftKey
	}
	return nil
}

func (a *state) restoreLocalEntity(d draftContent) {
	entry := *d.Document
	if d.Subject == "" {
		a.newEntry()
	} else {
		a.prepareExisting(d.Subject)
	}
	base := a.formEntry()
	if d.Subject == "" {
		base = Entry{Kind: entry.Kind}
	}
	a.work.createIn = d.Collection
	a.linkedActivity = d.Activity
	a.kind.Set(entry.Kind)
	a.input.Set(entry.Title)
	a.body.Set(entry.Note)
	a.group.Set(entry.Group)
	a.progress.Set(entry.Progress)
	a.next.Set(entry.Next)
	a.when.Set(draftName(d.When, strings.Replace(entry.At, "T", " ", 1)))
	a.resetReminder(&entry)
	if d.Mode == "capture" || d.Mode == "edit" {
		a.reminder.interval.Set(d.Interval)
		a.dirty = true
		if d.Subject != "" {
			if err := a.resumeLegacyFile(d); err != nil {
				a.beginProse()
				a.textEdit.message.Set(err.Error())
			}
		} else {
			a.beginProse()
			if c := a.textEdit.composer(); c != nil {
				c.fields[tplInterval].Set(d.Interval)
				if d.When != "" {
					c.fields[tplWhen].Set(d.When)
				}
			}
		}
		return
	}
	var ts *textSession
	if d.Mode == "prose" || d.FromProse {
		a.beginProse()
		ts = a.textEdit
		p := ts.prose
		p.source = d.Template
		p.initial = base
		p.projected = a.formEntry()
		p.sheet.title.Set(entry.Title)
		p.sheet.text.Set(entry.Note)
		p.sheet.originalTitle, p.sheet.originalText = base.Title, base.Note
		p.titleFocus = d.Focus == "title"
		if d.Mode == "prose" {
			p.sheet.start = draftCursor(d.Sheets[0].Start, entry.Note)
			p.sheet.end = draftCursor(d.Sheets[0].End, entry.Note)
			p.reading.Set(d.Sheets[0].Reading)
		} else {
			p.template.Set(true)
		}
		ts.base = base
		if c := ts.composer(); c != nil {
			c.restore(d.Composition)
		}
	} else {
		ts = newTextSession(entry.Kind, false)
		ts.base = a.formEntry()
		ts.creating = d.Subject == ""
		a.textEdit = ts
	}
	if d.Mode == "textEntry" {
		raw := d.Sheets[0]
		doc := a.textBuffer(d.Template, raw.Text, -1)
		doc.cursor = min(raw.Start, doc.st.Buffer.Len())
		if initial, err := renderTemplate(base.Kind, d.Template, base, ts.creating); err == nil {
			doc.original = strings.ReplaceAll(initial, "\r\n", "\n")
		} else {
			ts.wasDirty = true
		}
		ts.drafts[entry.Kind] = doc
		a.modal.Set("textEntry")
	}
}

func (a *state) moveDraft(row storedDraft, remove bool) {
	b := &a.draftBox
	var err error
	var msg string
	if remove {
		if !row.Trashed || b.confirm.Peek() != row.ID {
			return
		}
		err = changeLocalDraft(row.ID, row.raw, nil, "")
		msg = "已删除这份废稿"
	} else {
		next := row.localDraft
		next.Trashed = !row.Trashed
		_, err = storeLocalDraft(next, row.raw, "")
		if next.Trashed {
			msg = "已移到废稿，可以恢复"
		} else {
			msg = "已恢复到草稿箱"
		}
	}
	b.confirm.Set("")
	if err != nil {
		b.status.Set(fmt.Sprint(err))
		return
	}
	b.selected.Set("")
	b.status.Set(msg)
	a.refreshDraftBox()
}
