package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *state) showCalendarTask(id string) {
	if a.agenda.taskID != id {
		a.agenda.taskDraft = nil
	}
	a.agenda.taskID = id
	a.agenda.panel.Set("calendarTask")
}

// A VTODO may have neither a due date nor a start. Keep these records
// accessible without inventing entries in the day grid.
func (a *state) calendarTasksPage() {
	filter := ui.NewSignal("")
	done := ui.NewSignal(false)
	limit := ui.NewSignal(15)
	ui.TextInput(filter).Placeholder("查找标题、日历或截止日期").Label("查找待办").Style(textField()).Focus()
	scheduleToggle("包含已完成待办", done.Get, func() { done.Set(!done.Peek()) })
	ui.Dynamic(func() {
		match := strings.ToLower(strings.TrimSpace(filter.Get()))
		showDone := done.Get()
		var items []Entry
		for _, e := range a.field.Board.Entries {
			if e.Kind != "todo" || e.Status == "paused" || e.Status == "done" && !showDone || a.field.Bin[e.ID] != "" {
				continue
			}
			c := a.field.localCalendar(a.field.Schedules[e.ID].Calendar)
			if match == "" || strings.Contains(strings.ToLower(e.Title+" "+e.Due+" "+c.Name), match) {
				items = append(items, e)
			}
		}
		slices.SortStableFunc(items, func(a, b Entry) int {
			return cmp.Compare(cmp.Or(a.Due, "~"), cmp.Or(b.Due, "~"))
		})
		if len(items) == 0 {
			agendaSub("没有匹配的待办。")
			return
		}
		n := min(len(items), limit.Get())
		for _, e := range items[:n] {
			spec := a.field.Schedules[e.ID]
			c := a.field.localCalendar(spec.Calendar)
			date := cmp.Or(e.Due, "无截止日期")
			if spec.Task != nil && spec.Task.Due != "" {
				date = strings.TrimSpace(scheduleClockText(spec.Task.Due) + " " + spec.Zone)
			}
			if e.Status == "done" {
				date += "  ·  已完成"
			}
			ui.ButtonBase().Label("管理待办 "+e.Title).OnClick(func() { a.showCalendarTask(e.ID) }).
				Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(10), s.Padding(8), s.Radius(7), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).
				Children(func() {
					agendaDot(c.tint(), 9)
					ui.Column().Style(agendaGrow(), s.Gap(4)).Children(func() {
						agendaLine(e.Title, 14, ink, s.Medium).Style(s.Width(s.Fill))
						agendaSub(c.Name + "  ·  " + date)
					})
					settingsIcon("arrow-right", 15, gray)
				})
		}
		if n < len(items) {
			agendaAction("更多待办", "", fmt.Sprintf("还有 %d 条", len(items)-n), func() { limit.Set(n + 15) })
		}
	})
}

func (a *state) calendarTaskActions(e Entry) {
	spec := a.field.Schedules[e.ID]
	c := a.field.localCalendar(spec.Calendar)
	agendaRow(func() {
		agendaDot(c.tint(), 8)
		agendaLine(shortAgendaText(c.Name, 16), 13, body, s.Medium)
		agendaAction("设置待办截止与提醒", "bell", "截止与提醒", func() { a.showCalendarTask(e.ID) })
	})
	if spec.Task != nil {
		r := icalRecord{event: e, spec: spec}
		if spec.Class != "" {
			agendaSub("公开范围标注  ·  " + r.detail("class"))
		}
		if spec.Task.Start != "" || spec.Zone != "" {
			agendaSub(r.detail("timing"))
		}
		if spec.Reminder != nil {
			agendaSub("提醒  ·  " + r.detail("alert"))
		}
		if spec.Location != "" {
			agendaSub(spec.Location)
		}
	}
}

type calendarTaskInput struct {
	owner, zone, start, due, location, lead string
	byDue, done                             bool
}

// Calendar writes both the exact time and the graph's local date in one
// transaction. Unlike a generic todo form this editor can move an alarm
// to the other endpoint, or remove it together with its anchor.
func (in calendarTaskInput) apply(f *Field, id string) error {
	e := f.entry(id)
	if e == nil || e.Kind != "todo" || f.Bin[id] != "" || e.Status == "paused" {
		return errors.New("待办已变化，请重新选择")
	}
	spec := (icalRecord{event: *e, spec: f.Schedules[id]}).taskSpec()
	t := *spec.Task
	next := *e
	spec.Task = &t
	spec.Calendar = in.owner
	if spec.Calendar == homeCalendarID {
		spec.Calendar = ""
	}
	spec.Location = strings.TrimSpace(in.location)
	spec.Zone = strings.TrimSpace(in.zone)
	read := func(raw string) (string, time.Time, error) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return "", time.Time{}, nil
		}
		if _, err := time.Parse(time.RFC3339Nano, strings.Replace(raw, " ", "T", 1)); err == nil {
			return "", time.Time{}, errors.New("请用本地时刻，并在时区栏指定 UTC 或城市")
		}
		v, err := spec.taskInstant(raw)
		if err != nil {
			return "", time.Time{}, err
		}
		return scheduleStamp(v, len(raw) == 10), v, nil
	}
	start, st, err := read(in.start)
	if err != nil {
		return fmt.Errorf("开始时间，%w", err)
	}
	due, dt, err := read(in.due)
	if err != nil {
		return fmt.Errorf("截止时间，%w", err)
	}
	if start != "" && (start != t.Start || spec.Zone != f.Schedules[id].Zone) {
		next.At = scheduleStamp(st.In(time.Local), len(start) == 10)
	}
	t.Start, t.Due = start, due
	if len(start) <= 10 && len(due) <= 10 {
		spec.Zone = ""
	}
	next.Due = ""
	if due != "" {
		next.Due = day(dt.In(time.Local))
	}
	if err := spec.readReminderText(in.lead); err != nil {
		return err
	}
	t.DueAlarm = spec.Reminder != nil && in.byDue
	if in.done != (e.Status == "done") {
		next.Status = ""
		if in.done {
			next.Status = "done"
		}
		t.recordCompletion(next.Status)
	}
	if err := spec.validateTask(next); err != nil {
		return err
	}
	*e = next
	f.storeSchedule(id, spec)
	return nil
}
