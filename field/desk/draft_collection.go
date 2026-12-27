package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// A collection is a saved query with manual exceptions. Store the rule
// and its two placement flags, never its computed rows or their contents.
type draftCollectionVersion struct {
	Definition Collection `json:"definition"`
	Home       bool       `json:"home"`
	Week       bool       `json:"week"`
}

type draftCollectionPayload struct {
	Before  draftCollectionVersion `json:"before"`
	After   draftCollectionVersion `json:"after"`
	Section string                 `json:"section"`
	Origin  string                 `json:"origin,omitempty"`
}

func freezeCollection(v collectionVersion) draftCollectionVersion {
	return draftCollectionVersion{Definition: v.clone().row, Home: v.home, Week: v.week}
}

func (v draftCollectionVersion) snapshot() collectionVersion {
	return collectionVersion{row: v.Definition, home: v.Home, week: v.Week}.clone()
}

func (d draftContent) validCollection() bool {
	p := d.Canvas
	if p == nil || d.Name == "" || p.Before.Definition.ID != d.Subject || p.After.Definition.ID != d.Subject {
		return false
	}
	if !slices.Contains([]string{"rules", "rulesFull", "members", "display"}, p.Section) {
		return false
	}
	// Partial query strings are expected. Only the canvas validates them
	// on save. A missing identity must not turn an edit into an insertion.
	for _, v := range []draftCollectionVersion{p.Before, p.After} {
		if strings.ContainsAny(v.Definition.ID, "\r\n\x00") || !slices.Contains(types, v.Definition.Query.Kind) {
			return false
		}
		q := v.Definition.Query
		for _, ids := range [][]string{q.Include, q.Exclude, q.Order} {
			if slices.Contains(ids, "") {
				return false
			}
		}
	}
	return true
}

func (a *state) captureCollection() (draftContent, bool) {
	c := a.collectionEdit
	if c == nil || len(c.history) == 0 {
		return draftContent{}, false
	}
	base, edit := c.history[0], c.snapshot()
	if edit.equal(base) && !(c.origin == "快速新建" && edit.row.Title != "") {
		return draftContent{}, false
	}
	title := draftName(edit.row.Title, draftName(c.sourceName, "未命名集合"))
	p := &draftCollectionPayload{Before: freezeCollection(base), After: freezeCollection(edit), Origin: c.origin, Section: c.section.Peek()}
	return draftContent{Mode: "collection", Subject: a.edited, Name: title, Canvas: p}, true
}

func (a *state) activeDraftSlot(mode string) string {
	slot := draftSlotName(mode)
	if mode == "file" && a.sourceFile != nil && a.sourceFile.slot != "" {
		slot = a.sourceFile.slot
	}
	// A quick title expanded into a collection remains one session, even
	// if the user immediately saves or discards before the debounce ends.
	if slot == "collection" && a.collectionEdit != nil && a.collectionEdit.origin == "快速新建" {
		b := &a.draftBox
		if old, ok := b.slots["entity"]; ok && old.Draft.Mode == "capture" {
			if _, used := b.slots[slot]; !used {
				b.slots[slot] = old
				delete(b.slots, "entity")
			}
		}
	}
	return slot
}

func (d draftContent) liveCollection(f *Field) (collectionVersion, bool) {
	if d.Subject == "" {
		return collectionVersion{}, false
	}
	row := f.collection(d.Subject)
	if row == nil {
		return collectionVersion{}, false
	}
	return collectionVersion{row: *row, home: f.card("field", d.Subject) != nil, week: f.card("week", d.Subject) != nil}, true
}

func (d draftContent) collectionConflict(f *Field) string {
	if d.Subject != "" {
		live, ok := d.liveCollection(f)
		if !ok {
			return "原集合已移除。"
		}
		if !live.equal(d.Canvas.Before.snapshot()) && !live.equal(d.Canvas.After.snapshot()) {
			return "原集合的规则、成员或显示位置已经改变。"
		}
	}
	q := d.Canvas.After.Definition.Query
	for _, refs := range [][]string{q.Include, q.Exclude, q.Order} {
		for _, id := range refs {
			if f.entry(id) == nil {
				return "手动成员或排序中有已删除的条目。"
			}
		}
	}
	return ""
}

func (d draftContent) collectionSummary() string {
	if d.Subject != "" {
		return "集合编辑"
	}
	if d.Canvas.Origin == "当前搜索" {
		return "保存搜索"
	}
	return "新建集合"
}

func (v draftCollectionVersion) description(origin string) string {
	row := v.Definition
	q := row.Query
	var labels []string
	if v.Home {
		labels = append(labels, "原野")
	}
	if v.Week {
		labels = append(labels, "本周")
	}
	if row.Star {
		labels = append(labels, "收藏")
	}
	lines := []string{"# " + draftName(row.Title, "未命名集合")}
	if origin != "" {
		lines = append(lines, "来自 "+origin)
	}
	if q.Kind == "manual" {
		lines = append(lines, "仅手动成员")
	} else {
		label := cmp.Or(names[q.Kind], "所有类型")
		if q.Group != "" {
			label += "  ·  " + cmp.Or(groupNames[q.Group], q.Group)
		}
		label += "  ·  " + cmp.Or(scopeNames[q.Scope], q.Scope)
		lines = append(lines, label)
	}
	if q.Match != "" {
		lines = append(lines, "匹配文本  "+q.Match)
	}
	if q.Expression != "" {
		lines = append(lines, "检索表达式  "+q.Expression)
	}
	lines = append(lines, strings.Join([]string{cmp.Or(row.Projection, "简洁"), cmp.Or(row.Sort, "默认顺序"), cmp.Or(strings.Join(labels, "、"), "未固定")}, "  ·  "))
	return strings.Join(lines, "\n")
}

func (v draftCollectionVersion) members(f *Field) string {
	q := v.Definition.Query
	var lines []string
	for _, group := range []struct {
		label string
		ids   []string
	}{{"手动加入", q.Include}, {"手动排除", q.Exclude}, {"手动排序", q.Order}} {
		if len(group.ids) == 0 {
			continue
		}
		names := make([]string, 0, len(group.ids))
		for _, id := range group.ids {
			title := id
			if f != nil {
				if e := f.entry(id); e == nil {
					title += "（已删除）"
				} else {
					title = e.Title
					if f.Bin[id] != "" {
						title += "（回收站）"
					}
				}
			}
			names = append(names, title)
		}
		lines = append(lines, group.label+"  "+strings.Join(names, "、"))
	}
	return strings.Join(lines, "\n")
}

func (p *draftCollectionPayload) markdown() string {
	text := p.After.description(p.Origin)
	if rows := p.After.members(nil); rows != "" {
		text += "\n\n" + rows
	}
	return text
}

// Calculate the preview only for the selected draft. Reopening a saved
// search must use the current field, not freeze yesterday's result IDs.
func (v draftCollectionVersion) preview(f *Field, week, today time.Time) string {
	c := v.Definition
	q := c.Query
	q.Match, q.Expression = strings.TrimSpace(q.Match), strings.TrimSpace(q.Expression)
	if err := f.validateQueryDraft(q.Expression, strings.TrimSpace(c.Title), c.ID); err != nil {
		return "可以继续编辑 · " + err.Error()
	}
	ids := f.run(q, c.Sort, week, today)
	lines := []string{fmt.Sprintf("%d 条", len(ids))}
	for _, id := range ids[:min(len(ids), 8)] {
		if e := f.entry(id); e != nil {
			lines = append(lines, "· "+e.Title)
		}
	}
	if len(ids) > 8 {
		lines = append(lines, fmt.Sprintf("另有 %d 条", len(ids)-8))
	}
	return strings.Join(lines, "\n")
}

func (a *state) collectionComparison(d draftContent) []draftDifference {
	f := &a.field
	p := d.Canvas
	issue := d.collectionConflict(f)
	current := "新集合，尚未保存"
	if d.Subject != "" {
		current = ""
	}
	info := p.After.description(p.Origin)
	if warning := a.collectionIssue(p.After.Definition.Title, d.Subject); warning != "" {
		info += "\n" + warning
	}
	member := ""
	preview := ""
	if live, ok := d.liveCollection(f); ok {
		version := freezeCollection(live)
		current = version.description("")
		member = version.members(f)
		preview = version.preview(f, a.v.Week, a.today)
	}
	if issue != "" {
		current = strings.TrimSpace(issue + "\n\n" + current)
	}
	rows := []draftDifference{{"规则与显示", info, current, issue != ""}}
	if local := p.After.members(f); local != "" || member != "" {
		rows = append(rows, draftDifference{"成员与顺序", local, member, false})
	}
	rows = append(rows, draftDifference{"按当前内容预览", p.After.preview(f, a.v.Week, a.today), preview, false})
	return rows
}

func (a *state) collectionCopyName(name string) string {
	stem := draftName(strings.TrimSpace(name), "未命名集合") + " · 草稿副本"
	next := stem
	for i := 2; a.collectionIssue(next, "") != ""; i++ {
		next = fmt.Sprintf("%s %d", stem, i)
	}
	return next
}

func (a *state) restoreCollectionDraft(d draftContent, copyOnly bool) error {
	if !d.validCollection() {
		return errDraftKey
	}
	if a.hasDraft() {
		return errors.New("请先保存或关闭当前编辑")
	}
	if issue := d.collectionConflict(&a.field); issue != "" && !copyOnly {
		return errors.New(issue + "可以保留两版。")
	}
	p := d.Canvas
	base, edit := p.Before.snapshot(), p.After.snapshot()
	origin := p.Origin
	if copyOnly {
		// An independent copy is never attached to a same-name row.
		// Drop only permanently deleted IDs, not recyclable ones.
		base = collectionVersion{row: Collection{Query: Query{Kind: "track"}, Projection: "简洁", Sort: "默认顺序"}, home: true}
		origin = "草稿副本"
		edit.row.ID = ""
		edit.row.Title = a.collectionCopyName(edit.row.Title)
		gone := func(id string) bool { return a.field.entry(id) == nil }
		edit.row.Query.Include = slices.DeleteFunc(edit.row.Query.Include, gone)
		edit.row.Query.Exclude = slices.DeleteFunc(edit.row.Query.Exclude, gone)
		edit.row.Query.Order = slices.DeleteFunc(edit.row.Query.Order, gone)
	} else if live, ok := d.liveCollection(&a.field); ok {
		base = live.clone()
	}
	a.edited = base.row.ID
	a.draft, a.draftHome, a.draftWeek = base.row, base.home, base.week
	a.open("collection")
	canvas := a.collectionEdit
	canvas.origin = origin
	// Make recovery itself a reversible edit inside the canvas. Neither
	// it nor the local undo/redo controls touch the workspace undo stack.
	canvas.change(func() {
		a.draft, a.draftHome, a.draftWeek = edit.row, edit.home, edit.week
		a.input.Set(edit.row.Title)
		a.body.Set(edit.row.Query.Match)
		canvas.expression.Set(edit.row.Query.Expression)
	})
	canvas.openSection(p.Section)
	return nil
}
