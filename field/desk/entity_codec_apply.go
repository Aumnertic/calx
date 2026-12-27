package main

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
)

func entityValidDay(s string) bool {
	t, err := time.Parse(dateFormat, s)
	return err == nil && t.Year() > 0 && day(t) == s
}
func (d *entityFile) checkTitle(title, previous string) error {
	if strings.TrimSpace(title) == "" {
		return d.problem("title", "请填写标题")
	}
	if title != previous && strings.ContainsAny(title, "\n\r") {
		return d.problem("title", "标题须写在一行")
	}
	return nil
}

func (d *entityFile) applyEntry(f *Field, m *entityEntryMeta) error {
	e := f.entry(m.ID)
	if e == nil || e.Kind != m.Kind {
		return d.problem("id", "找不到指定类型的条目")
	}
	if err := d.checkTitle(m.Title, e.Title); err != nil {
		return err
	}
	if d.has("source") && m.Source != e.Source {
		return d.problem("source", "来源只读")
	}
	if d.has("ref") && m.Ref != e.Ref {
		return d.problem("ref", "来源引用只读")
	}
	if d.has("schedule") && m.Kind != "event" && m.Kind != "todo" {
		return d.problem("schedule", "只有日程和待办可以设置日历信息")
	}
	old := *e
	e.Title, e.Note, e.At = m.Title, d.body, m.At
	// Omitted optional properties survive partial documents. An explicit
	// empty string, zero or empty list is required to clear their values.
	for _, p := range []struct {
		name  string
		dst   *string
		value string
	}{
		{"status", &e.Status, m.Status}, {"group", &e.Group, m.Group}, {"progress", &e.Progress, m.Progress},
		{"next", &e.Next, m.Next}, {"due", &e.Due, m.Due}, {"review", &e.Review, m.Review},
		{"reviewedAt", &e.ReviewedAt, m.ReviewedAt}, {"icon", &e.Icon, m.Icon}, {"tone", &e.Tone, m.Tone},
	} {
		if d.has(p.name) {
			*p.dst = p.value
		}
	}
	if d.has("reviewEvery") {
		e.ReviewEvery = m.ReviewEvery
	}
	switch e.Status {
	case "", "done", "paused":
	default:
		return d.problem("status", "状态应为 done、paused 或空字符串")
	}
	if e.Group != "" && !slices.Contains(groups, e.Group) && e.Group != old.Group {
		return d.problem("group", "未知的条目分组")
	}
	if e.ReviewEvery < 0 || e.ReviewEvery > 3660 {
		return d.problem("reviewEvery", "回看间隔须在 0 到 3660 天之间")
	}
	for _, s := range []struct{ field, value, prior string }{{"due", e.Due, old.Due}, {"review", e.Review, old.Review}, {"reviewedAt", e.ReviewedAt, old.ReviewedAt}} {
		if s.value != "" && !entityValidDay(s.value) {
			// Some earlier Agent archives retain a full timestamp here.
			if len(s.value) > 10 && s.value == s.prior && entityValidDay(s.value[:10]) {
				if _, err := parseSchedule(s.value, "", ""); err == nil {
					continue
				}
			}
			return d.problem(s.field, "%s 应为 YYYY-MM-DD 日期", s.field)
		}
	}
	if err := d.applySchedule(f, old, *e, m.Schedule); err != nil {
		return err
	}
	if d.has("links") {
		return d.replaceLinks(f, e.ID, m.Links)
	}
	return nil
}

func (d *entityFile) applySchedule(f *Field, old, e Entry, m *entityScheduleMeta) error {
	s, ok := f.Schedules[e.ID]
	if d.has("schedule") {
		s = m.schedule(s)
		if e.Kind == "todo" && s.Task == nil && (!s.empty() || len(s.ImportBase) > 0) {
			s.Task = &CalendarTask{Due: e.Due}
		}
	}
	if _, err := scheduleZone(s.Zone); err != nil {
		return d.problem("schedule.zone", "%v", err)
	}
	if e.At != strings.TrimSpace(e.At) || len(e.At) < 10 || !entityValidDay(e.At[:10]) {
		return d.problem("at", "请填写有效的条目日期或时间")
	}
	if _, err := parseSchedule(e.At, "", s.Zone); err != nil {
		return d.problem("at", "%v", err)
	}
	if !ok && !d.has("schedule") {
		return nil
	}
	if s.Class != "" && s.Class != "PRIVATE" && s.Class != "CONFIDENTIAL" {
		return d.problem("schedule.class", "日历公开范围应为 PRIVATE、CONFIDENTIAL 或空字符串")
	}
	if f.localCalendar(s.Calendar).ID != localCalendarID(s.Calendar) {
		return d.problem("schedule.calendar", "找不到对应的本地日历")
	}
	if err := s.validateReminders(); err != nil {
		field := "schedule.reminder"
		if len(s.ExtraReminders) > 0 {
			field = "schedule.extraReminders"
		}
		return d.problem(field, "%v", err)
	}
	if e.Kind == "todo" {
		if !reflect.ValueOf(s.Rule).IsZero() || s.End != "" || len(s.Exceptions) > 0 {
			return d.problem("schedule", "待办不能设置日程的结束时间、重复规则或例外")
		}
		if s.Task != nil {
			if err := s.validateTask(e); err != nil {
				return d.problem("schedule.task", "%v", err)
			}
			if len(s.Task.Due) > 10 && (e.Due != old.Due || f.Schedules[e.ID].Task == nil || f.Schedules[e.ID].Task.Due != s.Task.Due || s.Zone != f.Schedules[e.ID].Zone) {
				due, err := s.taskInstant(s.Task.Due)
				if err != nil || day(due.In(time.Local)) != e.Due {
					return d.problem("schedule.task.due", "日历截止时间与待办的本地截止日期不一致")
				}
			}
		}
	} else {
		if e.Kind != "event" || s.Task != nil {
			return d.problem("schedule.task", "只有待办可以设置 task")
		}
		span, err := parseSchedule(e.At, s.End, s.Zone)
		if err != nil {
			return d.problem("schedule.end", "%v", err)
		}
		if err := s.Rule.validate(span.start); err != nil {
			return d.problem("schedule.rule", "%v", err)
		}
		if err := s.validate(e.At); err != nil {
			for date := range s.Exceptions {
				if strings.Contains(err.Error(), date) {
					return d.problem("schedule.exceptions."+date, "%v", err)
				}
			}
			return d.problem("schedule.exceptions", "%v", err)
		}
	}
	if !reflect.DeepEqual(s, f.Schedules[e.ID]) || e.At != old.At || e.Due != old.Due || e.Status != old.Status {
		if s.empty() && len(s.ImportBase) > 0 {
			f.Schedules[e.ID] = s
		} else {
			f.storeSchedule(e.ID, s)
		}
	}
	return nil
}

// A document owns only confirmed outgoing edges. Reuse their original
// positions so an unchanged save preserves incoming and suggested edges,
// their order and their attribution. New edges have a local author.
func (d *entityFile) replaceLinks(f *Field, id string, rows []entityFileLink) error {
	existing := map[entityFileLink]Link{}
	blocked := map[entityFileLink]bool{}
	for _, edge := range f.Board.Links {
		key := entityFileLink{edge.To, edge.Rel}
		if edge.From == id {
			if edge.Proposed {
				blocked[key] = true
			} else {
				existing[key] = edge
			}
		} else if edge.Rel == "related" && edge.To == id {
			blocked[entityFileLink{edge.From, edge.Rel}] = true
		}
	}
	seen := map[entityFileLink]bool{}
	result := make([]Link, 0, len(rows))
	for i, k := range rows {
		path := fmt.Sprintf("links[%d]", i)
		if seen[k] {
			return d.problem(path, "关联重复")
		}
		seen[k] = true
		if verbs[k.Rel][0] == "" {
			return d.problem(path+".rel", "未知的关联类型")
		}
		if k.To == id || f.entry(k.To) == nil {
			return d.problem(path+".to", "请填写另一条已有记录的编号")
		}
		if original, ok := existing[k]; ok {
			result = append(result, original)
			continue
		}
		if blocked[k] {
			return d.problem(path, "该关联已存在或仍在等待确认")
		}
		if f.Bin[k.To] != "" {
			return d.problem(path+".to", "不能关联回收站里的条目")
		}
		edge := Link{From: id, To: k.To, Rel: k.Rel, By: "我"}
		if len(relationCycle(f, edge, -1)) != 0 {
			return d.problem(path, "关联会形成循环")
		}
		result = append(result, edge)
	}
	out := make([]Link, 0, len(f.Board.Links)+len(rows))
	for _, edge := range f.Board.Links {
		if edge.From != id || edge.Proposed {
			out = append(out, edge)
		} else if len(result) > 0 {
			out = append(out, result[0])
			result = result[1:]
		}
	}
	f.Board.Links = append(out, result...)
	return nil
}

func (d *entityFile) applyCollection(f *Field, m *entityCollectionMeta) error {
	c := f.collection(m.ID)
	if c == nil {
		return d.problem("id", "找不到对应的集合")
	}
	if err := d.checkTitle(m.Title, c.Title); err != nil {
		return err
	}
	if m.Title != c.Title {
		for _, other := range f.Collections {
			if other.ID == c.ID {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(other.Title), strings.TrimSpace(m.Title)) {
				return d.problem("title", "已有同名集合")
			}
			for _, ref := range queryParse(other.Query.Expression).refs {
				if queryNameMatches(ref, c.ID, c.Title) != queryNameMatches(ref, c.ID, m.Title) {
					return d.problem("title", "标题会改变集合「%s」的引用，请先改用编号引用", other.Title)
				}
			}
		}
	}
	c.Title = m.Title
	if d.has("icon") {
		c.Icon = m.Icon
	}
	if d.has("tone") {
		c.Tone = m.Tone
	}
	if d.has("projection") {
		c.Projection = m.Projection
	}
	if d.has("sort") {
		c.Sort = m.Sort
	}
	if d.has("star") {
		c.Star = m.Star
	}
	if c.Projection != "" && !slices.Contains(projections, c.Projection) {
		return d.problem("projection", "未知的集合显示方式")
	}
	if c.Sort != "" && !slices.Contains(ordering, c.Sort) {
		return d.problem("sort", "未知的集合排序方式")
	}
	if !d.has("query") {
		return nil
	}
	q := Query(m.Query)
	if !slices.Contains(types, q.Kind) {
		return d.problem("query.kind", "未知的集合条目类型")
	}
	if _, ok := scopeNames[q.Scope]; !ok {
		return d.problem("query.scope", "未知的集合筛选范围")
	}
	if q.Group != "" && !slices.Contains(groups, q.Group) {
		return d.problem("query.group", "未知的集合分组")
	}
	if err := f.validateQueryDraft(q.Expression, c.Title, c.ID); err != nil {
		return d.problem("query.expression", "%v", err)
	}
	for _, items := range []struct {
		name string
		ids  *[]string
		old  []string
	}{
		{"include", &q.Include, c.Query.Include}, {"exclude", &q.Exclude, c.Query.Exclude}, {"order", &q.Order, c.Query.Order},
	} {
		if len(*items.ids) == 0 && len(items.old) == 0 {
			*items.ids = items.old
		}
		seen := map[string]bool{}
		for i, id := range *items.ids {
			path := fmt.Sprintf("query.%s[%d]", items.name, i)
			if f.entry(id) == nil || (f.Bin[id] != "" && !slices.Contains(items.old, id)) {
				return d.problem(path, "找不到可用条目 %s", id)
			}
			if seen[id] {
				return d.problem(path, "条目编号重复")
			}
			seen[id] = true
			if items.name == "exclude" && slices.Contains(q.Include, id) {
				return d.problem(path, "不能同时包含和排除同一条目")
			}
		}
	}
	c.Query = q
	return nil
}
