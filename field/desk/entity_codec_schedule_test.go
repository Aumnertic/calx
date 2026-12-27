package main

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func entityCalendarFixture() Field {
	f := empty()
	f.Board.Entries = []Entry{
		{ID: "meeting", Kind: "event", Title: "组会", At: "2026-12-21T12:00", Note: "议程\r\n---\r\n", Source: "iCalendar", Ref: "原始引用"},
		{ID: "prepare", Kind: "todo", Title: "收集材料", At: "2026-12-19", Due: "2026-12-21", Source: "iCalendar"},
	}
	f.Calendars = []LocalCalendar{{ID: "cal", Name: "实验室", Color: "blue"}}
	earlier, atTime, progress, emptyNote := 60, 0, 0, ""
	f.Schedules = map[string]Schedule{
		"meeting": {
			UID: "remote-meeting", ImportBase: map[string]string{"title": "internal-original"}, Calendar: "cal", Class: "CONFIDENTIAL",
			Location: "A: B # C", End: "2026-12-21T13:30", Zone: "Asia/Shanghai",
			Reminder: &earlier, ExtraReminders: []int{15, 0},
			Rule: ScheduleRule{Frequency: "weekly", Interval: 2, Weekdays: []time.Weekday{time.Monday, time.Wednesday}, Count: 6},
			Exceptions: map[string]ScheduleException{
				"2026-12-23": {Canceled: true},
				"2027-01-04": {At: "2027-01-05T09:00", End: "2027-01-05T10:00", Title: "临时换一天", Note: &emptyNote},
			},
		},
		"prepare": {
			UID: "remote-task", ImportBase: map[string]string{"title": "internal-task"}, Class: "PRIVATE", Location: "办公室", Zone: "UTC", Reminder: &atTime,
			Task: &CalendarTask{Due: "2026-12-21", Start: "2026-12-19", Priority: 3, InProgress: true, Progress: &progress, DueAlarm: true},
		},
	}
	return f
}

func TestEntityCodecEvent(t *testing.T) {
	f := entityCalendarFixture()
	key := entityFileKey{"event", "meeting"}
	if err := f.validateSchedules(); err != nil {
		t.Fatal(err)
	}
	src := roundTripEntityText(t, &f, key)
	for _, field := range []string{"schedule:", "extraReminders:", "rule:", "weekdays:", "exceptions:", "canceled: true", "2027-01-04", "note: \"\""} {
		if !strings.Contains(src, field) {
			t.Fatalf("missing %s\n%s", field, src)
		}
	}
	for _, field := range []string{"explicit", "importBase", "uid:", "remote-meeting", "internal-original"} {
		if strings.Contains(src, field) {
			t.Fatalf("leaked %s\n%s", field, src)
		}
	}
	src = strings.Replace(src, "2026-12-21T12:00", "2026-12-21T12:15", 1)
	next, err := applyEntityDocument(&f, key, src)
	if err != nil {
		t.Fatal(err)
	}
	// A second file in the same transaction must not discard the first
	// file's explicit end, even if only its start was edited.
	next, err = applyEntityDocument(&next, entityFileKey{"collection", "learn"}, "---\nkind: collection\nid: learn\ntitle: 课程\n---\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := next.reconcileSchedules(f); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(next.Schedules, f.Schedules) {
		t.Fatalf("file endpoints were shifted twice\n%+v\n%+v", next.Schedules, f.Schedules)
	}
	roundTripEntityText(t, &next, key)
	base := "---\nkind: event\nid: meeting\ntitle: 重排\nat: 2026-12-21\n"
	end := "---\n"
	next, err = applyEntityDocument(&f, key, base+"schedule:\n  location: 教室\n  end: 2026-12-22\n  rule: {frequency: monthly, monthly: nth-weekday, until: 2028-01-01}\n  reminder: 0\n"+end)
	if err != nil {
		t.Fatal(err)
	}
	if err := next.validateSchedules(); err != nil {
		t.Fatal(err)
	}
	s := next.Schedules[key.ID]
	if s.UID != "remote-meeting" || !reflect.DeepEqual(s.ImportBase, f.Schedules[key.ID].ImportBase) || len(s.Exceptions) != 0 || s.Reminder == nil || *s.Reminder != 0 || s.Location != "教室" || s.Rule.Monthly != "nth-weekday" {
		t.Fatalf("wrong edited schedule %+v", s)
	}
	roundTripEntityText(t, &next, key)
	next, err = applyEntityDocument(&f, key, base+"schedule: null\n"+end)
	if err != nil {
		t.Fatal(err)
	}
	s = next.Schedules[key.ID]
	if s.UID != "remote-meeting" || s.ImportBase["title"] != "internal-original" || s.End != "" || s.Reminder != nil || len(s.Exceptions) != 0 || s.Rule.Frequency != "" {
		t.Fatalf("lost identity when clearing, got %+v", s)
	}
	s.ImportBase["title"] = "edited"
	if f.Schedules[key.ID].ImportBase["title"] != "internal-original" {
		t.Fatal("identity not isolated")
	}
	for _, bad := range []string{
		"uid: forged", "importBase: {title: forged}", "explicit: true", "task: {}", "class: SECRET", "calendar: missing", "zone: Mars/Basin",
		"reminder:", "reminder: ~",
		"end: 2026-12-21", "end: 2026-12-22T12:00", "reminder: -20", "reminder: 43201", "extraReminders: [5]",
		"rule: {frequency: hourly}", "rule: {frequency: weekly, weekdays: [0]}", "rule: {frequency: weekly, weekdays: [1, 1]}", "rule: {frequency: daily, count: 1, until: 2027-01-01}", "rule: {frequency: monthly, interval: -2}",
		"exceptions: {2026-02-29: {canceled: true}}", "exceptions: {2026-12-23: {canceled: true}}",
	} {
		rejectEntityText(t, &f, key, base+"schedule:\n  "+bad+"\n"+end, 7)
	}
	for _, bad := range []string{"{canceled: true, title: 不可更改}", "{at: 2026-02-30}", "{at: 2026-12-23, end: 2026-12-20}", "{at: 2026-12-23, uid: forged}"} {
		rejectEntityText(t, &f, key, base+"schedule:\n  rule: {frequency: daily}\n  exceptions:\n    2026-12-23: "+bad+"\n"+end, 9)
	}
	rejectEntityText(t, &f, key, base+"schedule:\n  reminder: 10\n  extraReminders: [10]\n"+end, 8)
	rejectEntityText(t, &f, key, strings.Replace(base, "2026-12-21", "2026-03-08T02:30", 1)+"schedule: {zone: America/New_York}\n"+end, 5)
}
func TestEntityCodecTask(t *testing.T) {
	f := entityCalendarFixture()
	key := entityFileKey{"todo", "prepare"}
	src := roundTripEntityText(t, &f, key)
	for _, property := range []string{"progress: 0", "reminder: 0", "dueAlarm: true", "inProgress: true", "priority: 3"} {
		if !strings.Contains(src, property) {
			t.Fatalf("missing %s\n%s", property, src)
		}
	}
	base := "---\nkind: todo\nid: prepare\ntitle: 准备\nat: 2026-12-19\ndue: 2026-12-21\n"
	end := "---\n"
	next, err := applyEntityDocument(&f, key, base+"status: done\nschedule:\n  reminder: 60\n  extraReminders: [5, 0]\n  task:\n    due: 2026-12-21\n    dueAlarm: true\n    progress: 100\n    completed: 20261221T081552Z\n"+end)
	if err != nil {
		t.Fatal(err)
	}
	if err := next.reconcileSchedules(f); err != nil {
		t.Fatal(err)
	}
	if err := next.validateSchedules(); err != nil {
		t.Fatal(err)
	}
	s := next.Schedules[key.ID]
	if s.UID != "remote-task" || !slices.Equal(s.reminderOffsets(), []int{60, 5, 0}) || s.Task.Completed != "20261221T081552Z" || *s.Task.Progress != 100 {
		t.Fatalf("task was overwritten %+v", s)
	}
	roundTripEntityText(t, &next, key)
	for _, bad := range []string{
		"task: {due: 2026-12-20}", "task: {due: 2026-12-21, priority: 10}", "task: {due: 2026-12-21, progress: 101}",
		"task: {due: 2026-12-21, start: 2026-12-22}", "task: {due: 2026-12-21, completed: 20261221T081552Z}",
		"task: {due: 2026-12-21, duealarm: true}", "task: {due: 2026-12-21, progress: false}",
		"task: {due: 2026-12-21, uid: abc}",
	} {
		rejectEntityText(t, &f, key, base+"schedule:\n  "+bad+"\n"+end, 8)
	}
	rejectEntityText(t, &f, key, base+"schedule: {rule: {frequency: daily}}\n"+end, 7)
	rejectEntityText(t, &f, key, base+"schedule: {reminder: 0, task: {due: 2026-12-21}}\n"+end, 7)
}
