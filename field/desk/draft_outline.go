package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Keep exactly the source text. Rebuild the preview against live entries
// on recovery. Never persist a candidate workspace or an approval to save.
type draftOutlinePayload struct {
	Kind       string               `json:"kind"`
	Group      string               `json:"group,omitempty"`
	At         string               `json:"at,omitempty"`
	Today      string               `json:"today"`
	Selected   string               `json:"selected"`
	Activity   draftOutlineTarget   `json:"activity,omitzero"`
	Collection draftOutlineTarget   `json:"collection,omitzero"`
	Page       int                  `json:"page,omitempty"`
	Choices    []draftOutlineChoice `json:"choices,omitempty"`
	Pending    []string             `json:"pending,omitempty"`
}

type draftOutlineTarget struct {
	ID    string `json:"id"`
	Kind  string `json:"kind,omitempty"`
	Title string `json:"title,omitempty"`
}

type draftOutlineChoice struct {
	Line       int                `json:"line"`
	Source     string             `json:"source"`
	Occurrence int                `json:"occurrence"`
	Reuse      draftOutlineTarget `json:"reuse,omitzero"`
	Time       string             `json:"time,omitempty"`
}

func outlineTarget(f *Field, id string, collection bool) draftOutlineTarget {
	ref := draftOutlineTarget{ID: id}
	if id == "" {
		return ref
	}
	if collection {
		if c := f.collection(id); c != nil {
			ref.Kind, ref.Title = "collection", c.Title
		}
	} else if e := f.entry(id); e != nil && f.Bin[id] == "" {
		ref.Kind, ref.Title = e.Kind, e.Title
	}
	return ref
}

func (t draftOutlineTarget) available(f *Field, collection bool) bool {
	return t.ID != "" && t.Kind != "" && t == outlineTarget(f, t.ID, collection)
}

func (d draftContent) validOutline() bool {
	p := d.Outline
	if p == nil || len(d.Sheets) != 1 || d.Sheets[0].ID != "outline" || d.Sheets[0].Text == "" || !slices.Contains(kinds, p.Kind) {
		return false
	}
	if p.Page < 0 || p.Page > 10 || len(p.Today) != 10 || len(p.Selected) != 10 || parseDay(p.Today).IsZero() || parseDay(p.Selected).IsZero() {
		return false
	}
	if p.At != "" {
		if _, err := templateTime(p.At); err != nil {
			return false
		}
	}
	seen := map[int]bool{}
	for _, choice := range p.Choices {
		if seen[choice.Line] || choice.Line < 1 || choice.Occurrence < -1 || choice.Source == "" {
			return false
		}
		if choice.Occurrence == -1 && choice.Reuse.ID == "" || choice.Occurrence >= 0 && choice.Time == "" {
			return false
		}
		seen[choice.Line] = true
	}
	return true
}

func (a *state) captureOutlineDraft() (draftContent, bool) {
	o := a.outline
	if o == nil || o.text.Peek() == "" {
		return draftContent{}, false
	}
	raw := o.text.Peek()
	p := &draftOutlinePayload{Kind: o.kind, At: o.at, Group: o.group, Today: day(o.today), Selected: day(o.selected), Page: o.page.Peek(),
		Activity: outlineTarget(&a.field, o.activity, false), Collection: outlineTarget(&a.field, o.collection, true)}
	if o.needsDraftReview() {
		p.Pending = slices.Clone(o.recovery.issues)
	}
	if len(o.choices) > 0 {
		for _, line := range o.parse(&a.field).lines {
			pick, ok := o.choices[line.number]
			if !ok || pick.raw != line.source {
				continue
			}
			choice := draftOutlineChoice{Line: line.number, Source: line.source, Occurrence: pick.occurrence}
			if pick.occurrence < 0 {
				if line.kind != "reference" || line.existing == "" {
					continue
				}
				choice.Reuse = outlineTarget(&a.field, line.existing, false)
			} else {
				if line.when == nil || pick.occurrence >= len(line.interpretations) {
					continue
				}
				choice.Time = line.when.when()
			}
			p.Choices = append(p.Choices, choice)
		}
	}
	title, _, _ := strings.Cut(strings.TrimSpace(raw), "\n")
	name := shortAgendaText(draftName(strings.TrimSpace(title), "未完成的整理"), 40)
	sheet := draftSheet{ID: "outline", Title: name, Text: raw, Changed: true}
	if o.editor != nil {
		start, end := o.editor.TextSelection()
		sheet.Start, sheet.End = draftCursor(start, raw), draftCursor(end, raw)
	}
	return draftContent{Mode: "outline", Name: name, Outline: p, Sheets: []draftSheet{sheet}}, true
}

type outlineResolution struct {
	context  outlineContext
	choices  map[int]outlineChoice
	warnings []string
}

func (d draftContent) resolveOutline(f *Field) outlineResolution {
	p := d.Outline
	resolved := outlineResolution{
		context: outlineContext{kind: p.Kind, group: p.Group, at: p.At, today: parseDay(p.Today), selected: parseDay(p.Selected)},
		choices: map[int]outlineChoice{}, warnings: slices.Clone(p.Pending),
	}
	warn := func(text string) { resolved.warnings = append(resolved.warnings, text) }
	if src := p.Activity; src.ID != "" {
		if src.available(f, false) {
			resolved.context.activity = src.ID
		} else {
			warn("原活动关联「" + draftName(src.Title, src.ID) + "」已变化，不会自动关联。")
		}
	}
	if src := p.Collection; src.ID != "" {
		if src.available(f, true) {
			resolved.context.collection = src.ID
		} else {
			warn("原集合「" + draftName(src.Title, src.ID) + "」已变化，不会自动收录。")
		}
	}
	if len(p.Choices) == 0 {
		return resolved
	}
	// Parse with no choices first. A reused title may now resolve to a
	// different ID. An ordinal alone is also not a stable calendar instant.
	o := outlineSession{outlineContext: resolved.context, text: ui.NewSignal(d.Sheets[0].Text)}
	lines := map[int]outlineLine{}
	for _, line := range o.parse(f).lines {
		lines[line.number] = line
	}
	for _, choice := range p.Choices {
		line, exists := lines[choice.Line]
		switch {
		case !exists || line.source != choice.Source:
			warn(fmt.Sprintf("第 %d 行的文字已变化，请重新选择。", choice.Line))
			continue
		case choice.Occurrence < 0:
			if line.existing != choice.Reuse.ID || !choice.Reuse.available(f, false) {
				warn(fmt.Sprintf("第 %d 行「%s」的复用对象已变化，将按新条目预览。", choice.Line, draftName(choice.Reuse.Title, choice.Reuse.ID)))
				continue
			}
		case choice.Occurrence >= len(line.interpretations) || choice.Time != line.interpretations[choice.Occurrence].when():
			warn(fmt.Sprintf("第 %d 行的时间解释已变化，请重新选择。", choice.Line))
			continue
		}
		resolved.choices[choice.Line] = outlineChoice{raw: choice.Source, occurrence: choice.Occurrence}
	}
	return resolved
}

func (d draftContent) outlineDifferences(f *Field) []draftDifference {
	p := d.Outline
	result := d.resolveOutline(f)
	labels := []string{"默认类型  " + names[p.Kind], "相对日期按 " + p.Today + " 解读"}
	if p.Selected != p.Today {
		labels = append(labels, "日历所选日期  "+p.Selected)
	}
	if p.Activity.ID != "" {
		labels = append(labels, "推进  "+draftName(p.Activity.Title, p.Activity.ID))
	}
	if p.Collection.ID != "" {
		labels = append(labels, "收录到  "+draftName(p.Collection.Title, p.Collection.ID))
	}
	for _, choice := range p.Choices {
		action := choice.Time
		if choice.Occurrence < 0 {
			action = "复用 " + draftName(choice.Reuse.Title, choice.Reuse.ID)
		}
		labels = append(labels, fmt.Sprintf("第 %d 行  ·  %s", choice.Line, action))
	}
	status := "恢复后会按当前工作区重新预览，仍需单独确认创建。"
	if len(result.warnings) > 0 {
		status = strings.Join(result.warnings, "\n")
	}
	return []draftDifference{
		{"原文", d.Sheets[0].Text, "尚未提交这批内容", false},
		{"上下文与选择", strings.Join(labels, "\n"), status, len(result.warnings) > 0},
	}
}

type outlineRecovery struct {
	issues     []string
	accepted   *ui.Signal[bool]
	start, end int
	positioned bool
}

func (o *outlineSession) needsDraftReview() bool {
	return o.recovery != nil && len(o.recovery.issues) > 0 && !o.recovery.accepted.Peek()
}

func (a *state) restoreOutlineDraft(d draftContent) error {
	if !d.validOutline() {
		return errDraftKey
	}
	if a.hasDraft() {
		return errors.New("请先保存或关闭当前编辑")
	}
	r := d.resolveOutline(&a.field)
	raw := d.Sheets[0]
	// Start in the outline scene itself. Initializing the shared fields
	// makes the optional “keep as one document” handoff equally safe.
	o := a.newOutlineSession(raw.Text, r.context)
	o.choices = r.choices
	o.page.Set(d.Outline.Page)
	o.recovery = &outlineRecovery{issues: r.warnings, accepted: ui.NewSignal(false),
		start: draftCursor(raw.Start, raw.Text), end: draftCursor(raw.End, raw.Text)}
	a.outline = o
	a.editID = ""
	a.resetReminder(nil)
	a.open("outline")
	a.linkedActivity, a.work.createIn = r.context.activity, r.context.collection
	a.group.Set(r.context.group)
	a.kind.Set(r.context.kind)
	a.when.Set(r.context.at)
	a.dirty = true
	return nil
}

func (o *outlineSession) recoveryPosition() {
	r := o.recovery
	if r == nil || r.positioned {
		return
	}
	r.positioned = true
	o.editor.SetTextSelection(r.start, r.end)
}

func (o *outlineSession) recoveryNotice() {
	r := o.recovery
	if r == nil {
		return
	}
	ui.DynamicOn(r.accepted.Get, func(accepted bool) {
		if accepted || len(r.issues) == 0 {
			ui.Text("未提交的草稿  ·  相对日期按 "+day(o.today)+" 解读").Style(s.Width(s.Fill), s.NoShrink(true), s.FontSize(12.5), s.TextColor(gray), s.Padding(3, 16))
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(2, 15, 8, 15), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.ScrollView().Label("待核对的变化").Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Dynamic(func() s.Attr { return s.MaxHeight(s.Px(max(72, min(145, ui.Current().Size().Get().Height*.20)))) }), s.MinHeight(28)).Children(func() {
				ui.Text(strings.Join(r.issues, "\n")).Selectable().Style(s.Width(s.Fill), s.NoShrink(true), s.FontSize(13), s.TextColor(todayInk), s.LineHeight(1.5))
			})
			agendaAction("已核对变化", "check", "已核对", func() { r.accepted.Set(true); o.update() })
		})
	})
}
