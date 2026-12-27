package main

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"
)

// The shared entry merge handles plain text and relationships. Calendar fields
// additionally need a three-way comparison of values that belong together.
// Compare their typed values and keep the presentation out of the decision.
func calPlanValue[T any](p *syncPlan, e Entry, label string, known bool, base, local, remote T, show func(T) string, write func(*Entry, *Schedule)) *syncChange {
	if reflect.DeepEqual(local, remote) || known && reflect.DeepEqual(base, remote) {
		return nil
	}
	c := syncChange{Kind: "修改", Target: e.Title, Label: label, Before: show(local), After: show(remote),
		Conflict: !known || !reflect.DeepEqual(base, local)}
	if known {
		c.Base = show(base)
	}
	c.Apply = func(f *Field) error {
		row := f.entry(e.ID)
		if row == nil {
			return fmt.Errorf("条目 %s 已不存在", e.ID)
		}
		s := f.Schedules[e.ID]
		write(row, &s)
		f.storeSchedule(e.ID, s)
		return nil
	}
	p.Change = append(p.Change, c)
	return &p.Change[len(p.Change)-1]
}

type calSlot struct {
	at, end, zone string
	rule          ScheduleRule
	exceptions    map[string]ScheduleException
}

func calSlotOf(at string, s Schedule) calSlot {
	slot := calSlot{at, s.End, s.Zone, s.Rule, s.Exceptions}
	if len(slot.exceptions) == 0 {
		slot.exceptions = nil
	}
	return slot
}
func (v calSlot) anchor() calSlot {
	v.exceptions = nil
	return v
}
func (v calSlot) describe() string {
	line := strings.Replace(v.at, "T", " ", 1)
	if v.end != "" {
		if len(v.at) == 10 {
			line += " 至 " + v.end + " 前（全天）"
		} else {
			line += " – " + strings.Replace(v.end, "T", " ", 1)
		}
	}
	if v.zone != "" {
		line += " · " + v.zone
	}
	if v.rule.Frequency != "" {
		line += "\n" + scheduleSummary(Schedule{Rule: v.rule})
	}
	var lines strings.Builder
	lines.WriteString(line)
	for _, date := range slices.Sorted(maps.Keys(v.exceptions)) {
		x := v.exceptions[date]
		lines.WriteString("\n" + date + " · " + calExceptionText(&x))
	}
	return lines.String()
}
func calExceptionText(x *ScheduleException) string {
	if x == nil {
		return "按系列原定时间"
	}
	if x.Canceled {
		return "跳过原时段"
	}
	line := "改至 " + strings.Replace(x.At, "T", " ", 1)
	if x.End != "" {
		line += " – " + strings.Replace(x.End, "T", " ", 1)
	}
	if x.Title != "" {
		line += " · " + x.Title
	}
	if x.Note != nil {
		line += "\n" + *x.Note
	}
	return line
}

func calReminderText(offsets []int) string {
	if len(offsets) == 0 {
		return "无提醒"
	}
	text := make([]string, len(offsets))
	for i, n := range offsets {
		text[i] = fmt.Sprintf("提前 %d 分钟", n)
		if n == 0 {
			text[i] = "开始时"
		}
	}
	return strings.Join(text, "、")
}

func (p *syncPlan) calEvent(e Entry, local Schedule, prior, remote SyncRecord) {
	before, after := calSlotOf(e.At, local), calSlotOf(remote.Base.At, remote.Calendar.Spec)
	old := Schedule{}
	if prior.Calendar != nil {
		old = prior.Calendar.Spec
	}
	base := calSlotOf(prior.Base.At, old)
	known := prior.Base.ID != ""
	if known || remote.Base.Status != "" {
		c := calPlanValue(p, e, "日程状态", known, prior.Base.Status, e.Status, remote.Base.Status, calEventStatus, func(row *Entry, _ *Schedule) { row.Status = remote.Base.Status })
		if c != nil && remote.Base.Status == "paused" {
			c.After = remote.pauseReason()
			if !reflect.DeepEqual(before, base) {
				c.Conflict = true
				c.Before += "\n" + before.describe()
				c.After += "\n暂停后，本地调整过的日程也会从日历中隐藏。"
			}
		}
	}
	if reflect.DeepEqual(before.anchor(), base.anchor()) && reflect.DeepEqual(base.anchor(), after.anchor()) {
		// With an unchanged anchor each exception is independent. A cancellation
		// on Wednesday must not undo a locally moved Friday in the same series.
		p.calExceptions(e, base.exceptions, before.exceptions, after.exceptions)
	} else {
		calPlanValue(p, e, "时间与重复", known, base, before, after, calSlot.describe, func(row *Entry, s *Schedule) {
			row.At, s.End, s.Zone, s.Rule, s.Exceptions = after.at, after.end, after.zone, after.rule, maps.Clone(after.exceptions)
		})
	}
	incoming := remote.Calendar.Spec
	if known && old.UID == "" && incoming.UID != "" && local.UID == "" && p.calReserveUID(e.ID, incoming.UID) {
		calPlanValue(p, e, "日历 UID", true, "", "", incoming.UID, func(x string) string { return x }, func(_ *Entry, s *Schedule) { s.UID = incoming.UID })
	}
	if known || incoming.Location != "" {
		calPlanValue(p, e, "地点", known, old.Location, local.Location, incoming.Location, func(x string) string { return x }, func(_ *Entry, s *Schedule) { s.Location = incoming.Location })
	}
	if known || incoming.Reminder != nil {
		leads := incoming.reminderOffsets()
		calPlanValue(p, e, "日程提醒", known, old.reminderOffsets(), local.reminderOffsets(), leads, calReminderText, func(_ *Entry, s *Schedule) { _ = s.setOffsets(leads) })
	}
}

func (p *syncPlan) calExceptions(e Entry, base, local, remote map[string]ScheduleException) {
	days := make(map[string]bool)
	for d := range base {
		days[d] = true
	}
	for d := range remote {
		days[d] = true
	}
	for _, d := range slices.Sorted(maps.Keys(days)) {
		at := func(m map[string]ScheduleException) *ScheduleException {
			if v, exists := m[d]; exists {
				return &v
			}
			return nil
		}
		incoming := at(remote)
		calPlanValue(p, e, d+" 单次调整", true, at(base), at(local), incoming, calExceptionText, func(_ *Entry, s *Schedule) {
			if incoming == nil {
				delete(s.Exceptions, d)
				return
			}
			if s.Exceptions == nil {
				s.Exceptions = map[string]ScheduleException{}
			}
			s.Exceptions[d] = *incoming
		})
	}
}

type calDeadline struct{ date, instant string }

// Compare precise deadlines as instants so that opening an old workspace after
// traveling cannot masquerade as a local edit. Entry.Due is a display day.
func calDue(e Entry, s Schedule) calDeadline {
	if s.Task != nil && len(s.Task.Due) > 10 {
		if t, err := s.taskInstant(s.Task.Due); err == nil {
			return calDeadline{instant: t.UTC().Format(time.RFC3339Nano)}
		}
	}
	return calDeadline{date: e.Due}
}
func (v calDeadline) describe() string {
	if v.instant != "" {
		t, _ := time.Parse(time.RFC3339Nano, v.instant)
		return t.In(time.Local).Format("2006-01-02 15:04:05.999 Z07:00") + "（本地）"
	}
	if v.date != "" {
		return v.date + "（全天）"
	}
	return "无截止"
}
func calTaskFor(e *Entry, s *Schedule) *CalendarTask {
	if s.Task == nil {
		s.Task = &CalendarTask{Due: e.Due}
	}
	return s.Task
}

func (v calDeadline) apply(e *Entry, s *Schedule) {
	task := calTaskFor(e, s)
	e.Due, task.Due = v.date, v.date
	if v.instant != "" {
		when, _ := time.Parse(time.RFC3339Nano, v.instant)
		e.Due = day(when.In(time.Local))
		if task.Start == "" {
			s.Zone = "UTC"
		}
		zone, _ := scheduleZone(s.Zone)
		task.Due = calWall(when.In(zone))
	}
}

type calTaskState struct{ status, completed string }

func calState(e Entry, s Schedule) calTaskState {
	v := calTaskState{status: e.Status}
	if s.Task != nil {
		v.completed = s.Task.Completed
	}
	return v
}
func (v calTaskState) describe() string {
	label := map[string]string{"": "待办", "done": "已完成", "paused": "已暂停"}[v.status]
	if stamp, err := time.Parse(icalTime+"Z", v.completed); err == nil {
		label += " · " + stamp.In(time.Local).Format("2006-01-02 15:04:05 Z07:00")
	}
	return label
}
func (p *syncPlan) calTask(e Entry, local Schedule, prior, remote SyncRecord) {
	var old Schedule
	if prior.Calendar != nil {
		old = prior.Calendar.Spec
	}
	known := prior.Base.ID != ""
	incoming := remote.Calendar.Spec
	due := calDue(remote.Base, incoming)
	if known || due != (calDeadline{}) {
		trial, entry := local, e
		if local.Task != nil {
			task := *local.Task
			trial.Task = &task
		}
		due.apply(&entry, &trial)
		clearStart := trial.Task.Start != "" && trial.Task.Due != "" && trial.validateTask(entry) != nil
		clearAlarm := trial.Reminder != nil && (trial.Task.DueAlarm && trial.Task.Due == "" || !trial.Task.DueAlarm && clearStart)
		// A local VTODO start or alarm may depend on the deadline being moved.
		// Make the removal part of an explicit resolution instead of losing it
		// as an incidental effect of changing a date.
		c := calPlanValue(p, e, "截止", known, calDue(prior.Base, old), calDue(e, local), due, calDeadline.describe, func(row *Entry, s *Schedule) {
			due.apply(row, s)
			if clearStart {
				s.Task.Start = ""
			}
			if clearAlarm {
				s.Reminder, s.ExtraReminders = nil, nil
				s.Task.DueAlarm = false
			}
		})
		if c != nil && (clearAlarm || clearStart) {
			c.Conflict = true
			if clearStart {
				c.Before += "\n开始 " + local.Task.Start
				c.After += "\n采用归档会清除不兼容的开始时间。"
			}
			if clearAlarm {
				c.Before += "\n" + calReminderText(local.reminderOffsets())
				c.After += "\n采用归档会清除失去时间依据的提醒。"
			}
		}
	}
	status := calState(remote.Base, incoming)
	if known || status.status != "" {
		calPlanValue(p, e, "状态与完成时间", known, calState(prior.Base, old), calState(e, local), status, calTaskState.describe, func(row *Entry, s *Schedule) {
			task := calTaskFor(row, s)
			if row.Status != status.status {
				task.InProgress, task.Progress = false, nil
			}
			row.Status, task.Completed = status.status, status.completed
		})
	}
}

func (c *calProjection) describe(e Entry) string {
	s := c.Spec
	if e.Kind == "todo" {
		return calDue(e, s).describe() + "\n" + calState(e, s).describe()
	}
	lines := []string{calSlotOf(e.At, s).describe()}
	if s.Location != "" {
		lines = append(lines, s.Location)
	}
	if s.Reminder != nil {
		lines = append(lines, calReminderText(s.reminderOffsets()))
	}
	return strings.Join(lines, "\n")
}

func calEventStatus(state string) string {
	return map[string]string{"": "正常展示", "done": "已完成", "paused": "已暂停"}[state]
}

func (r SyncRecord) pauseReason() string {
	switch r.Status {
	case "cancelled":
		return "来源已取消，将在本地暂停"
	case "dismissed":
		return "来源已忽略，将在本地暂停"
	case "tentative":
		return "来源尚未确认，将在本地暂停"
	default:
		return "所属系列已暂停"
	}
}
func (p *syncPlan) calReserveUID(id, uid string) bool {
	if other := p.calendarUIDs[uid]; other != "" && other != id {
		return false
	}
	p.calendarUIDs[uid] = id
	return true
}
