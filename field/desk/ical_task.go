package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// VTODO never borrows an event slot. Entry.Due is its local calendar day,
// while this companion preserves the foreign wall time and alarm anchor.
type CalendarTask struct {
	Start      string `json:"start,omitempty"`
	Due        string `json:"due,omitempty"`
	Completed  string `json:"completed,omitempty"`
	Progress   *int   `json:"progress,omitempty"`
	InProgress bool   `json:"inProgress,omitempty"`
	DueAlarm   bool   `json:"dueAlarm,omitempty"`
	Priority   int    `json:"priority,omitempty"`
}

func (s Schedule) taskInstant(raw string) (time.Time, error) {
	return s.taskInstantIn(raw, nil)
}

func (s Schedule) taskInstantIn(raw string, zones scheduleZones) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	zone, err := zones.location(s.Zone)
	if err != nil {
		return time.Time{}, err
	}
	if len(raw) == 10 {
		zone = time.Local
	}
	return scheduleParse(raw, zone)
}

func (s Schedule) validateTask(e Entry) error {
	task := s.Task
	if task == nil || e.Kind != "todo" || s.End != "" || s.Rule.Frequency != "" || len(s.Exceptions) > 0 {
		return errors.New("待办的日历字段与类型不符")
	}
	if s.UID != "" && (strings.TrimSpace(s.UID) == "" || strings.ContainsAny(s.UID, "\n\r\x00")) {
		return errors.New("待办 UID 无效")
	}
	if _, err := scheduleZone(s.Zone); err != nil {
		return err
	}
	if (e.Due == "") != (task.Due == "") || len(task.Due) == 10 && e.Due != task.Due {
		return errors.New("待办截止日期与日历信息不一致")
	}
	if task.Progress != nil && (*task.Progress < 0 || *task.Progress > 100) || task.Priority < 0 || task.Priority > 9 {
		return errors.New("待办的进度或优先级无效")
	}
	start, err := s.taskInstant(task.Start)
	if err != nil {
		return err
	}
	due, err := s.taskInstant(task.Due)
	if err != nil {
		return err
	}
	if !start.IsZero() && !due.IsZero() {
		if (len(task.Start) == 10) != (len(task.Due) == 10) {
			return errors.New("待办开始和截止类型不匹配")
		}
		if !due.After(start) {
			return errors.New("待办截止时间必须晚于开始")
		}
	}
	if task.Completed != "" {
		if _, err := time.Parse(icalTime+"Z", task.Completed); err != nil || e.Status != "done" {
			return errors.New("待办完成时间与状态不一致")
		}
	}
	if err := s.validateReminders(); err != nil {
		return err
	}
	if s.Reminder != nil {
		if task.DueAlarm && due.IsZero() || !task.DueAlarm && start.IsZero() {
			return errors.New("待办提醒缺少对应的开始或截止时间")
		}
	}
	return nil
}

func (s Schedule) anchorTask() (time.Time, bool) {
	if s.Task == nil {
		return time.Time{}, false
	}
	raw := s.Task.Start
	if s.Task.DueAlarm {
		raw = s.Task.Due
	}
	t, _ := s.taskInstant(raw)
	return t, len(raw) == 10
}

func (t *CalendarTask) recordCompletion(status string) {
	t.Completed = ""
	t.InProgress = false
	t.Progress = nil
	if status == "done" {
		t.Completed = time.Now().UTC().Format(icalTime + "Z")
	}
}

func (f *Field) reconcileTask(s Schedule, before, after Entry) error {
	t := s.Task
	if before.Status != after.Status {
		t.recordCompletion(after.Status)
	}
	if before.Due != after.Due {
		if after.Due == "" {
			if s.Reminder != nil && t.DueAlarm {
				return errors.New("该待办有截止提醒，请先在日历详情中关闭提醒")
			}
			t.Due = ""
		} else if len(t.Due) <= 10 {
			t.Due = after.Due
		} else {
			old, err := s.taskInstant(t.Due)
			if err != nil {
				return err
			}
			shift := civilDays(old.In(time.Local), parseDay(after.Due))
			updated := old.AddDate(0, 0, shift)
			if old.Hour() != updated.Hour() || old.Minute() != updated.Minute() || day(updated.In(time.Local)) != after.Due {
				return errors.New("该截止时刻跨越时区切换，请改选日期")
			}
			t.Due = scheduleStamp(updated, false)
		}
	}
	return s.validateTask(after)
}

func decodeICalTask(uid string, c *icalComponent) (icalRecord, error) {
	var result icalRecord
	for _, key := range []string{"DTEND", "RRULE", "RDATE", "EXDATE", "EXRULE", "RECURRENCE-ID"} {
		if p := c.get(key); p.number > 0 {
			return result, p.fail("目前只支持单次 VTODO，待办请使用 DUE 指定截止")
		}
	}
	for _, key := range []string{"UID", "DTSTART", "DUE", "DURATION", "COMPLETED", "STATUS", "PERCENT-COMPLETE", "PRIORITY", "SUMMARY", "DESCRIPTION", "LOCATION"} {
		if lines := c.props[key]; len(lines) > 1 {
			return result, lines[1].fail("重复属性")
		}
	}
	var err error
	task := &CalendarTask{}
	result.spec = Schedule{Task: task, UID: uid}
	s := &result.spec
	if s.Class, err = c.classification(); err != nil {
		return result, err
	}
	e := &result.event
	e.Kind, e.Source = "todo", "iCalendar"
	if e.Title, err = icalText(c.get("SUMMARY")); err != nil {
		return result, err
	}
	if strings.TrimSpace(e.Title) == "" {
		e.Title = "未命名待办"
	}
	if e.Note, err = icalText(c.get("DESCRIPTION")); err != nil {
		return result, err
	}
	if s.Location, err = icalText(c.get("LOCATION")); err != nil {
		return result, err
	}
	start, due, duration := c.get("DTSTART"), c.get("DUE"), c.get("DURATION")
	var seed icalMoment
	if start.number > 0 {
		if seed, err = start.moment(); err != nil {
			return result, err
		}
		s.Zone = seed.zone
		task.Start = scheduleStamp(seed.t, seed.date)
		e.At = scheduleStamp(seed.t.In(time.Local), seed.date)
	}
	if duration.number > 0 {
		if due.number > 0 || start.number == 0 {
			return result, duration.fail("VTODO 时长需要 DTSTART 且不能与 DUE 同时出现")
		}
		if task.Due, err = icalEnd(c, seed); err != nil {
			return result, err
		}
	}
	if due.number > 0 {
		at, err := due.moment()
		if err != nil {
			return result, err
		}
		if start.number > 0 {
			if at.t, err = due.inZone(seed); err != nil {
				return result, err
			}
		} else {
			s.Zone = at.zone
		}
		task.Due = scheduleStamp(at.t, at.date)
	}
	if task.Due != "" {
		t, err := s.taskInstant(task.Due)
		if err != nil {
			return result, err
		}
		e.Due = day(t.In(time.Local))
	}
	// Keep undated tasks undated. The graph requires a record date;
	// use creation metadata or the local import day for this field only.
	if e.At == "" {
		if created := c.get("CREATED"); created.number > 0 {
			t, err := created.moment()
			if err != nil {
				return result, err
			}
			e.At = scheduleStamp(t.t.In(time.Local), t.date)
		} else {
			e.At = day(time.Now())
		}
	}
	status := strings.ToUpper(c.get("STATUS").value)
	switch status {
	case "", "NEEDS-ACTION":
	case "IN-PROCESS":
		task.InProgress = true
	case "COMPLETED":
		e.Status = "done"
	case "CANCELLED":
		return result, c.get("STATUS").fail("待办已取消，不会删除本地内容")
	default:
		return result, c.get("STATUS").fail("未知的 VTODO 状态")
	}
	if p := c.get("COMPLETED"); p.number > 0 {
		if status != "" && status != "COMPLETED" {
			return result, p.fail("完成时间和状态不一致")
		}
		e.Status = "done"
		task.Completed = p.value
	}
	if p := c.get("PERCENT-COMPLETE"); p.number > 0 {
		n, err := strconv.Atoi(p.value)
		if err != nil {
			return result, p.fail("进度需要整数百分比")
		}
		task.Progress = &n
	}
	if p := c.get("PRIORITY"); p.number > 0 {
		task.Priority, err = strconv.Atoi(p.value)
		if err != nil {
			return result, p.fail("优先级需要 0 到 9 的整数")
		}
	}
	if err = s.readICalAlarms(c); err != nil {
		return result, err
	}
	return result, s.validateTask(*e)
}

func (r icalRecord) taskSpec() Schedule {
	s := r.spec
	if s.Task == nil {
		s.Task = &CalendarTask{Due: r.event.Due}
	}
	return s
}

func (w *icalWriter) todo(r icalRecord) error {
	s := r.taskSpec()
	t := s.Task
	w.line("BEGIN:VTODO")
	w.text("UID", calendarUID(r.event, s))
	w.line("DTSTAMP:" + w.stamp)
	w.text("SUMMARY", r.event.Title)
	w.text("DESCRIPTION", r.event.Note)
	w.text("LOCATION", s.Location)
	w.text("CLASS", s.Class)
	for _, item := range []struct{ k, raw string }{{"DTSTART", t.Start}, {"DUE", t.Due}} {
		if item.raw != "" {
			v, err := s.taskInstant(item.raw)
			if err != nil {
				return err
			}
			w.clock(item.k, v, len(item.raw) == 10, s.Zone)
		}
	}
	status := "NEEDS-ACTION"
	if t.InProgress {
		status = "IN-PROCESS"
	}
	if r.event.Status == "done" {
		status = "COMPLETED"
	}
	w.line("STATUS:" + status)
	if t.Progress != nil {
		w.line(fmt.Sprintf("PERCENT-COMPLETE:%d", *t.Progress))
	}
	if t.Priority > 0 {
		w.line(fmt.Sprintf("PRIORITY:%d", t.Priority))
	}
	if t.Completed != "" {
		w.line("COMPLETED:" + t.Completed)
	}
	for _, lead := range s.reminderOffsets() {
		w.line("BEGIN:VALARM")
		w.line("ACTION:DISPLAY")
		related := "START"
		if t.DueAlarm {
			related = "END"
		}
		w.line(fmt.Sprintf("TRIGGER;RELATED=%s:-PT%dM", related, lead))
		w.text("DESCRIPTION", r.event.Title)
		w.line("END:VALARM")
	}
	w.line("END:VTODO")
	return w.err
}
