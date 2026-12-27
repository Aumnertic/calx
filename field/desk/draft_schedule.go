package main

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Keep the user's unfinished strings, including a partially typed clock,
// reminder or interval. scheduleValues is deliberately deferred until save.
type draftScheduleFields struct {
	Title     string `json:"title"`
	Note      string `json:"note,omitempty"`
	Start     string `json:"start"`
	End       string `json:"end,omitempty"`
	AllDay    bool   `json:"allDay,omitempty"`
	Zone      string `json:"zone,omitempty"`
	Owner     string `json:"owner"`
	Location  string `json:"location,omitempty"`
	Frequency string `json:"frequency,omitempty"`
	Interval  string `json:"interval,omitempty"`
	Monthly   string `json:"monthly,omitempty"`
	Weekdays  uint8  `json:"weekdays,omitempty"`
	Until     string `json:"until,omitempty"`
	Count     string `json:"count,omitempty"`
	Remind    string `json:"remind,omitempty"`
	Revision  int    `json:"revision,omitempty"`
}

type draftScheduleLink struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
}

type draftSchedulePayload struct {
	Scope        scheduleScope                `json:"scope"`
	Calendar     string                       `json:"calendar,omitempty"`
	View         string                       `json:"view"`
	Day          string                       `json:"day"`
	Duplicate    bool                         `json:"duplicate,omitempty"`
	Base         string                       `json:"base,omitempty"`
	Occurrence   string                       `json:"occurrence,omitempty"`
	Segment      string                       `json:"segment,omitempty"`
	Placement    WeekPlan                     `json:"placement,omitzero"`
	Intent       string                       `json:"intent,omitempty"`
	Initial      *draftScheduleFields         `json:"initial,omitempty"`
	InitialLinks string                       `json:"initialLinks,omitempty"`
	Input        draftScheduleFields          `json:"input"`
	CachedStart  string                       `json:"cachedStart,omitempty"`
	CachedEnd    string                       `json:"cachedEnd,omitempty"`
	Subjects     []draftScheduleLink          `json:"subjects,omitempty"`
	Exceptions   map[string]ScheduleException `json:"exceptions,omitempty"`
}

func scheduleDraftFields(s scheduleInput) draftScheduleFields {
	return draftScheduleFields{
		Title: s.title, Note: s.note, Start: s.start, End: s.end, AllDay: s.allDay, Zone: s.zone,
		Owner: s.owner, Location: s.location, Frequency: s.frequency, Interval: s.interval, Monthly: s.monthly,
		Weekdays: s.weekdays, Until: s.until, Count: s.count, Remind: s.remind, Revision: s.revision,
	}
}

// Restore the editing baseline separately from the live values. For
// example, a freshly chosen free slot is not itself an unsaved change.
func (s draftScheduleFields) apply(d *scheduleEditor) {
	d.title.Set(s.Title)
	d.note.Set(s.Note)
	d.start.Set(s.Start)
	d.end.Set(s.End)
	d.allDay.Set(s.AllDay)
	d.zone.Set(s.Zone)
	d.owner.Set(s.Owner)
	d.location.Set(s.Location)
	d.frequency.Set(s.Frequency)
	d.interval.Set(s.Interval)
	d.monthly.Set(s.Monthly)
	d.weekdays.Set(s.Weekdays)
	d.until.Set(s.Until)
	d.count.Set(s.Count)
	d.remind.Set(s.Remind)
	d.revision.Set(s.Revision)
}

func (p *draftSchedulePayload) scopeName() string {
	switch p.Scope {
	case scheduleSeries:
		return "编辑日程"
	case scheduleOne:
		return "仅这一次"
	case scheduleFollowing:
		return "此次及以后"
	default:
		return "新建日程"
	}
}

func (d draftContent) validSchedule() bool {
	p := d.Schedule
	validDate := func(raw string) bool {
		return len(raw) == 10 && !parseDay(raw).IsZero() && parseDay(raw).Year() > 0
	}
	if p == nil || p.Scope > scheduleFollowing || !validDate(p.Day) || p.Input.Owner == "" || p.Input.Revision < 0 || p.Input.Weekdays > 127 {
		return false
	}
	if !slices.Contains([]string{"day", "week", "month", "year", "list"}, p.View) {
		return false
	}
	if p.Scope == scheduleCreate {
		if d.Subject != "" || p.Base != "" || p.Initial == nil || p.Occurrence != "" || p.Segment != "" || p.Duplicate && p.Intent != "" {
			return false
		}
	} else {
		if d.Subject == "" || len(p.Base) != 64 || p.Initial != nil || p.Duplicate || p.Intent != "" {
			return false
		}
		if p.Scope != scheduleSeries || p.Occurrence != "" || p.Segment != "" {
			if !validDate(p.Occurrence) || !validDate(p.Segment) {
				return false
			}
		}
	}
	if p.Placement != (WeekPlan{}) && (p.Intent != p.Placement.Subject || p.Placement.validate() != nil) {
		return false
	}
	seen := map[string]bool{}
	for _, link := range p.Subjects {
		if link.ID == "" || seen[link.ID] {
			return false
		}
		seen[link.ID] = true
	}
	for key := range p.Exceptions {
		if !validDate(key) {
			return false
		}
	}
	return true
}

// Include the recurrence and override table as well as the entry. Updating
// only an occurrence leaves the entry itself identical. Unrelated edits to
// the board or calendar colors do not invalidate this session.
func scheduleDraftBase(f *Field, e Entry) string {
	ids := f.scheduleSubjects(e.ID)
	slices.Sort(ids)
	return syncFingerprint(struct {
		Event    Entry
		Timing   Schedule
		Subjects []string
	}{e, f.Schedules[e.ID], ids})
}

func (a *state) bindScheduleDraft(d *scheduleEditor) bool {
	if a.modal != nil && a.localDraftMode() == "schedule" && a.agenda != nil && a.agenda.editor != nil {
		// Replacing a mounted schedule would leave its controls bound to
		// the previous editor. Require the normal save/discard transition.
		a.formError.Set("请先保存或关闭当前日程。")
		return false
	}
	b := &a.draftBox
	if b.enabled != nil && b.enabled.Peek() {
		// Never reuse a leftover slot after an interrupted handoff.
		delete(b.slots, "schedule")
		if d.scope != scheduleCreate {
			d.draftBase = scheduleDraftBase(&a.field, d.original)
		}
	}
	return true
}

func (a *state) captureSchedule() (draftContent, bool) {
	m := a.agenda
	if m == nil || m.editor == nil {
		return draftContent{}, false
	}
	editor := m.editor
	in := ui.Untrack(editor.read)
	if in == editor.initial {
		return draftContent{}, false
	}
	p := &draftSchedulePayload{
		Scope: editor.scope, View: m.view, Day: day(m.date), Duplicate: editor.duplicate, Base: editor.draftBase,
		Calendar: a.field.localCalendar(in.owner).Name, Input: scheduleDraftFields(in),
		CachedStart: editor.cachedStart, CachedEnd: editor.cachedEnd, Exceptions: maps.Clone(editor.exceptions),
	}
	if editor.scope == scheduleCreate {
		initial := scheduleDraftFields(editor.initial)
		p.Initial = &initial
		p.InitialLinks = editor.initial.subjectKey
		if !editor.duplicate {
			p.Intent, p.Placement = m.intent, m.placement
		}
	} else {
		if p.Base == "" {
			p.Base = scheduleDraftBase(&a.field, editor.original)
		}
		if hit := editor.target.event; hit != nil {
			p.Occurrence, p.Segment = hit.original, day(editor.target.date)
			if editor.target.date.IsZero() {
				p.Segment = day(hit.start.Local())
			}
		}
	}
	for _, id := range editor.subjects.selected {
		link := draftScheduleLink{ID: id}
		if e := a.field.entry(id); e != nil {
			link.Title = e.Title
		}
		p.Subjects = append(p.Subjects, link)
	}
	content := draftContent{Mode: "schedule", Name: draftName(in.title, draftName(in.start, "未命名日程")), Subject: editor.original.ID, Schedule: p}
	if editor.scope == scheduleCreate {
		content.Collection = m.createIn
	}
	return content, true
}

// Resolve by the original recurrence date, not by the date dragged to or
// the date of a previously moved exception. Two hits may share one day.
func (d draftContent) scheduleTarget(f *Field) (agendaItem, error) {
	p := d.Schedule
	var item agendaItem
	if p.Scope != scheduleCreate {
		e := f.entry(d.Subject)
		if e == nil || f.Bin[d.Subject] != "" || e.Kind != "event" {
			return item, errors.New("原日程已移除")
		}
		if p.Base != scheduleDraftBase(f, *e) {
			return item, errors.New("原日程、重复规则或关联已变化")
		}
		item.id, item.kind = d.Subject, agendaEvent
		if p.Occurrence != "" {
			date := parseDay(p.Segment)
			f.Schedules[d.Subject].occurrences(e.At, date, date.AddDate(0, 0, 1), func(hit *scheduleHit) {
				if hit.original == p.Occurrence {
					hit.segments(*e, date, date.AddDate(0, 0, 1), func(v agendaItem) { item = v })
				}
			})
			if item.event == nil {
				return item, errors.New("无法定位该次日程，请核对日期和设备时区")
			}
		}
	}
	if d.Collection != "" && f.collection(d.Collection) == nil {
		return item, errors.New("收录日程的集合已移除")
	}
	if f.localCalendar(p.Input.Owner).ID != p.Input.Owner {
		return item, errors.New("所选日历已移除")
	}
	for _, link := range p.Subjects {
		if !canSchedule(f.entry(link.ID)) || f.Bin[link.ID] != "" {
			return item, errors.New("关联条目已移除或类型已变更 · " + draftName(link.Title, link.ID))
		}
	}
	if p.Intent != "" && (!canSchedule(f.entry(p.Intent)) || f.Bin[p.Intent] != "") {
		return item, errors.New("要安排的条目已移除")
	}
	if plan := p.Placement; plan != (WeekPlan{}) {
		i := f.weekPlanIndex(plan.Week, plan.Subject)
		if i < 0 || f.WeekPlans[i] != plan || f.entry(plan.Subject).Status != "" {
			return item, errors.New("这条周计划已修改、已安排或已移除")
		}
	}
	return item, nil
}

func (a *state) restoreScheduleDraft(d draftContent, copyOnly bool) error {
	if !d.validSchedule() {
		return errDraftKey
	}
	if a.hasDraft() || a.localDraftMode() == "schedule" {
		return errors.New("请先保存或关闭当前编辑")
	}
	p := d.Schedule
	in := p.Input
	var editor *scheduleEditor
	if copyOnly {
		// A detached copy must never edit a series, duplicate a source UID
		// or silently consume a pending plan. A one-off stays a one-off.
		editor = newScheduleEditor(&a.field, scheduleCreate, agendaItem{}, in.Start)
		editor.duplicate = true
		editor.initial.revision = -1
		if p.Scope == scheduleOne {
			in.Monthly, in.Frequency, in.Count, in.Until, in.Remind = "", "", "", "", ""
			in.Interval, in.Weekdays = "1", 0
		}
		if a.field.localCalendar(in.Owner).ID != in.Owner {
			in.Owner = editor.owner.Peek()
		}
	} else {
		target, err := d.scheduleTarget(&a.field)
		if err != nil {
			return err
		}
		editor = newScheduleEditor(&a.field, p.Scope, target, in.Start)
		editor.duplicate = p.Duplicate
		if p.Initial != nil {
			p.Initial.apply(editor)
			editor.initial = ui.Untrack(editor.read)
			editor.initial.subjectKey = p.InitialLinks
		}
		links := editor.subjects
		links.selected = make([]string, 0, len(p.Subjects))
		for _, link := range p.Subjects {
			links.selected = append(links.selected, link.ID)
		}
		if !sameSubjects(links.selected, links.before) {
			encoded, _ := json.Marshal(links.selected)
			links.key.Set(string(encoded))
		}
	}
	in.apply(editor)
	editor.cachedStart, editor.cachedEnd = p.CachedStart, p.CachedEnd
	if !copyOnly || p.Scope != scheduleOne {
		editor.exceptions = maps.Clone(p.Exceptions)
	}
	a.startAgenda(parseDay(p.Day), p.View)
	// Reattach intent last. applyCalendarIntent would refill an explicitly
	// erased title or note, and undo a deliberate unlink.
	a.openSchedule(editor)
	if !copyOnly {
		a.agenda.intent, a.agenda.placement, a.agenda.createIn = p.Intent, p.Placement, d.Collection
	}
	return nil
}

func (d draftContent) scheduleDifferences(f *Field) []draftDifference {
	p := d.Schedule
	target, err := d.scheduleTarget(f)
	current := "新日程，尚未保存"
	if e := f.entry(d.Subject); e != nil && f.Bin[d.Subject] == "" && e.Kind == "event" {
		s := f.Schedules[d.Subject]
		start, end, title, note := e.At, s.End, e.Title, e.Note
		if p.Scope == scheduleOne || p.Scope == scheduleFollowing {
			if x, ok := s.Exceptions[p.Occurrence]; ok && !x.Canceled {
				start, end = x.At, x.End
				if x.Title != "" {
					title = x.Title
				}
				if x.Note != nil {
					note = *x.Note
				}
			} else if target.event != nil {
				start, end = scheduleStamp(target.event.start, target.event.allDay), scheduleStamp(target.event.end, target.event.allDay)
			}
		}
		details := []string{"# " + title, scheduleClockText(start)}
		if end != "" {
			details[1] += " – " + scheduleClockText(end)
		}
		details = append(details, f.localCalendar(s.Calendar).Name+" · "+scheduleSummary(s))
		if s.Zone != "" {
			details = append(details, s.Zone)
		}
		if s.Location != "" {
			details = append(details, s.Location)
		}
		if reminder := s.reminderText(); reminder != "" {
			details = append(details, "提醒 · "+reminder+" 分钟")
		}
		for _, id := range f.scheduleSubjects(d.Subject) {
			details = append(details, "关联 · "+f.entry(id).Title)
		}
		current = strings.Join(details, "\n") + "\n\n" + note
	} else if p.Placement != (WeekPlan{}) {
		if i := f.weekPlanIndex(p.Placement.Week, p.Placement.Subject); i >= 0 {
			plan := f.WeekPlans[i]
			current = "待安排 · " + plan.dateLabel() + "\n" + plan.summary() + "\n\n" + plan.Note
		}
	}
	if err != nil {
		if d.Subject != "" && (f.entry(d.Subject) == nil || f.Bin[d.Subject] != "") {
			current = err.Error()
		} else {
			current = err.Error() + "\n\n" + current
		}
	}
	return []draftDifference{{title: p.scopeName(), local: p.markdown(), current: current, conflict: err != nil}}
}

func (p *draftSchedulePayload) markdown() string {
	in := p.Input
	parts := []string{"# " + draftName(in.Title, "未命名日程"), "", p.scopeName() + " · " + draftName(p.Calendar, in.Owner)}
	stamp := in.Start
	if in.End != "" {
		stamp += " – " + in.End
	}
	if in.AllDay {
		stamp += " · 全天"
	}
	if in.Zone != "" {
		stamp += " · " + in.Zone
	}
	parts = append(parts, stamp)
	if in.Location != "" {
		parts = append(parts, "地点 · "+in.Location)
	}
	if p.Scope != scheduleOne {
		if in.Remind != "" {
			parts = append(parts, "提醒 · "+in.Remind+" 分钟")
		}
		if in.Frequency != "" {
			rule := in.Frequency
			for _, option := range scheduleFrequencies {
				if option.key == in.Frequency {
					rule = "每 " + in.Interval + " " + option.unit
				}
			}
			if in.Frequency == "weekly" {
				for index, label := range []string{"一", "二", "三", "四", "五", "六", "日"} {
					if in.Weekdays&(1<<((index+1)%7)) != 0 {
						rule += " 周" + label
					}
				}
			}
			if in.Frequency == "monthly" {
				rule += " · " + monthlyLabel(in.Monthly, parseDay(in.Start))
			}
			if in.Until != "" {
				rule += " · 至 " + in.Until
			}
			if in.Count != "" {
				rule += " · " + in.Count + " 次"
			}
			parts = append(parts, rule)
		}
		for _, key := range slices.Sorted(maps.Keys(p.Exceptions)) {
			x := p.Exceptions[key]
			line := key + " · 跳过"
			if !x.Canceled {
				line = key + " · 改至 " + scheduleClockText(x.At)
				if x.End != "" {
					line += " – " + scheduleClockText(x.End)
				}
				if x.Title != "" {
					line += " · " + x.Title
				}
				if x.Note != nil {
					line += "\n" + *x.Note
				}
			}
			parts = append(parts, line)
		}
	}
	for _, link := range p.Subjects {
		parts = append(parts, "关联 · "+draftName(link.Title, link.ID))
	}
	if p.Placement != (WeekPlan{}) {
		parts = append(parts, "待安排 · "+p.Placement.dateLabel()+" · "+p.Placement.summary())
	}
	return strings.Join(parts, "\n") + "\n\n" + in.Note
}
