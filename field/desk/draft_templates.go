package main

import (
	"encoding/json"
	"slices"
	"strings"
)

type draftTemplateSet struct {
	Before TemplateSet `json:"before"`
	After  TemplateSet `json:"after"`
	Active string      `json:"active,omitempty"`
}

type templateBackup struct {
	Base map[string]string      `json:"templates,omitempty"`
	Sets map[string]TemplateSet `json:"templateSets,omitempty"`
}

func (l *templateLibrary) snapshot() templateBackup {
	b := templateBackup{Base: map[string]string{}, Sets: l.editedSets()}
	for _, kind := range kinds {
		doc := l.groups[kind][0].doc
		if src := doc.value(); src != doc.source {
			b.Base[kind] = src
		}
	}
	return b
}

func (d draftContent) templateBackup() string {
	data := templateBackup{Base: map[string]string{}, Sets: map[string]TemplateSet{}}
	for _, s := range d.Sheets {
		data.Base[s.ID] = s.Text
	}
	for kind, delta := range d.TemplateSets {
		data.Sets[kind] = delta.After
	}
	raw, _ := json.MarshalIndent(data, "", "  ")
	return string(raw)
}

func templateSummary(s TemplateSet) string {
	var lines []string
	for _, item := range s.Items {
		label := item.Name
		if item.ID == s.Default {
			label += "（默认）"
		}
		lines = append(lines, "## "+label+"\n\n"+item.Source)
	}
	if len(lines) == 0 {
		return "只使用基础模板"
	}
	return strings.Join(lines, "\n\n")
}

func captureTemplateLibrary(ts *textSession) (draftContent, bool) {
	l := ts.library
	d := draftContent{Mode: "templates", Name: "实体模板", Focus: ts.kind.Peek()}
	if l == nil {
		return d, false
	}
	backup := l.snapshot()
	for _, kind := range kinds {
		if src, ok := backup.Base[kind]; ok {
			d.Sheets = append(d.Sheets, draftSheet{ID: kind, Title: names[kind] + "模板", Text: src, OldText: l.groups[kind][0].doc.source, Changed: true})
		}
		if set, ok := backup.Sets[kind]; ok {
			if d.TemplateSets == nil {
				d.TemplateSets = map[string]draftTemplateSet{}
			}
			d.TemplateSets[kind] = draftTemplateSet{Before: l.original[kind], After: set, Active: l.active(kind).id}
		}
	}
	return d, len(d.Sheets)+len(d.TemplateSets) > 0
}

func (d draftContent) compareTemplates(f *Field) []draftDifference {
	var rows []draftDifference
	for _, s := range d.Sheets {
		current := f.baseTemplate(s.ID)
		rows = append(rows, draftDifference{s.Title, s.Text, current, current != s.OldText && current != s.Text})
	}
	for _, k := range kinds {
		if delta, ok := d.TemplateSets[k]; ok {
			current := f.TemplateSets[k]
			same := func(other TemplateSet) bool {
				return current.Default == other.Default && slices.Equal(current.Items, other.Items)
			}
			rows = append(rows, draftDifference{names[k] + "命名模板", templateSummary(delta.After), templateSummary(current), !same(delta.Before) && !same(delta.After)})
		}
	}
	return rows
}

func (a *state) restoreTemplateLibrary(d draftContent) {
	ts := a.newTemplateEditor(d.Focus)
	l := ts.library
	for k, delta := range d.TemplateSets {
		l.hydrate(k, delta.After, delta.Active)
	}
	for _, s := range d.Sheets {
		initial := a.field.baseTemplate(s.ID)
		doc := a.textBuffer(initial, s.Text, -1)
		doc.original = strings.ReplaceAll(initial, "\r\n", "\n")
		group := l.groups[s.ID]
		if ts.drafts[s.ID] == group[0].doc {
			ts.drafts[s.ID] = doc
		}
		group[0].doc = doc
	}
	a.textEdit = ts
	a.open("templates")
}
