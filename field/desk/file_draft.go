package main

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// File drafts deliberately retain invalid YAML. Only the immutable identity
// and the version of the saved text are required to reopen the buffer.
type sourceDraftSeed struct {
	Created  bool   `json:"created,omitempty"`
	Incoming []Link `json:"incoming,omitempty"`
}

func (a *state) captureSourceDraft() (draftContent, bool) {
	s := a.sourceFile
	if s == nil {
		return draftContent{}, false
	}
	writing := a.textEdit != nil && a.textEdit.fileOrigin == s
	if !s.dirty() && (!writing || !a.textEdit.dirty()) {
		return draftContent{}, false
	}
	id := fileToken(s.key)
	cur := ui.Untrack(s.doc.st.Selection)
	src := s.text()
	if writing {
		text, err := s.proseSource(a.textEdit.prose.value())
		if err != nil {
			return draftContent{}, false
		}
		src = text
		cur.Head, cur.Anchor = len(src), len(src)
	}
	row := draftSheet{ID: id, Text: src, OldText: s.original, Changed: true, Start: cur.Anchor, End: cur.Head}
	seed := &sourceDraftSeed{Created: s.created}
	if s.created && fileIsEntry(s.key) {
		for _, link := range s.base.Board.Links {
			if link.To == s.key.ID && !link.Proposed {
				seed.Incoming = append(seed.Incoming, link)
			}
		}
	}
	return draftContent{File: seed, Mode: "file", Name: fileTitle(&s.base, s.key), Subject: id, Collection: s.createIn, Sheets: []draftSheet{row}}, true
}
func (d draftContent) fileDifferences(f *Field) []draftDifference {
	s := d.Sheets[0]
	k := fileTokenKey(d.Subject)
	current, err := workspaceFileText(f, k)
	conflict := err != nil || f.Bin[k.ID] != "" && fileIsEntry(k) || s.OldText != current && s.Text != current
	if d.File != nil && d.File.Created {
		conflict = err == nil || f.entry(k.ID) != nil || f.collection(k.ID) != nil
		if !conflict {
			current = "新文件，尚无正式版本"
		}
	} else if err != nil {
		current = "原始文件已移除"
	}
	return []draftDifference{{d.Name, s.Text, current, conflict}}
}
func (a *state) resumeSourceDraft(d draftContent) error {
	k := fileTokenKey(d.Subject)
	base := a.field
	created := d.File != nil && d.File.Created
	if created {
		base = a.field.clone()
		switch k.Kind {
		case "collection":
			base.Collections = append(base.Collections, Collection{ID: k.ID})
			base.setCard("field", k.ID, true)
		case "journal":
			if _, err := portablePeriod(k.ID); err != nil {
				return err
			}
			base.Board.Periods[k.ID] = Journal{}
		default:
			if !fileIsEntry(k) {
				return errors.New("无法创建该类型的文件")
			}
			base.Board.Entries = append(base.Board.Entries, Entry{ID: k.ID, Kind: k.Kind})
			for _, l := range d.File.Incoming {
				if l.To != k.ID || l.Proposed || l.By != "" || base.entry(l.From) == nil || !base.link(l.From, k.ID, l.Rel) {
					return errors.New("关联来源已失效，请保留草稿副本")
				}
			}
		}
	}
	row := d.Sheets[0]
	session := a.beginFileEditor(k, base, row.Text, row.OldText, created, nil)
	session.createIn = d.Collection
	raw := session.doc.st.Buffer.String()
	offset := func(pos int) int {
		pos = min(max(0, pos), len(raw))
		for pos > 0 && pos < len(raw) && !utf8.RuneStart(raw[pos]) {
			pos--
		}
		return pos
	}
	session.doc.cursor = offset(row.Start)
	session.restoreEnd = offset(row.End)
	return nil
}
func (a *state) resumeLegacyFile(d draftContent) error {
	base := a.field.clone()
	current := base.entry(d.Subject)
	if current == nil {
		return errNoWorkspaceFile
	}
	k := entityFileKey{Kind: current.Kind, ID: current.ID}
	original, err := workspaceFileText(&a.field, k)
	if err != nil {
		return err
	}
	e := d.Document
	current.Title, current.Note, current.Next, current.Group, current.Progress = e.Title, e.Note, e.Next, e.Group, e.Progress
	current.Review, current.Due, current.ReviewEvery = e.Review, e.Due, e.ReviewEvery
	src, err := workspaceFileText(&base, k)
	if err != nil {
		return err
	}
	// Legacy drafts could contain unfinished dates and non-numeric
	// intervals that never made it into the structured record.
	if current.Kind == "event" || current.Kind == "activity" {
		if raw := strings.TrimSpace(d.When); raw != "" && raw != strings.Replace(current.At, "T", " ", 1) {
			i, j := sourceFieldRange(src, "at")
			if i >= 0 {
				src = src[:i] + raw + src[j:]
			}
		}
	} else if d.Interval != "" {
		if i, j := sourceFieldRange(src, "reviewEvery"); i >= 0 {
			src = src[:i] + d.Interval + src[j:]
		} else {
			head, body := fileHeader(src)
			head = strings.TrimSuffix(head, "---\n")
			src = head + "reviewEvery: " + d.Interval + "\n---\n" + body
		}
	}
	a.beginFileEditor(k, a.field, src, original, false, nil)
	return nil
}
