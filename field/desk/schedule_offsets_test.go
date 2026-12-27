package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestScheduleMultiAlerts(t *testing.T) {
	var spec Schedule
	if err := spec.readReminderText("0，60, 10"); err != nil || spec.reminderText() != "60, 10, 0" {
		t.Fatal(err, spec)
	}
	for _, bad := range []string{"10, 10", "15,,0", "0，-1", "14:00", "43201", "-1", "1.5"} {
		var other Schedule
		if other.readReminderText(bad) == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	for _, invalid := range []Schedule{{ExtraReminders: []int{1}}, {Reminder: spec.Reminder, ExtraReminders: []int{80}}, {Reminder: spec.Reminder, ExtraReminders: make([]int, 32)}} {
		if invalid.validate("2026-12-26T12:00") == nil {
			t.Fatal("invalid list", invalid)
		}
	}
	spec.Rule = ScheduleRule{Frequency: "daily", Interval: 1, Count: 2}
	f := scheduledField(t, "2026-12-26T15:00", spec)
	hits := f.alertsBetween(now, now.AddDate(0, 0, 2))
	if len(hits) != 6 || hits[0].key.at != now.Add(14*time.Hour).Unix() || hits[2].key.at != now.Add(15*time.Hour).Unix() {
		t.Fatal(hits)
	}
	c := newScheduleAlerts()
	c.tick(&f, now.Add(14*time.Hour))
	c.snooze(hits[0], now.Add(14*time.Hour+50*time.Minute))
	c.tick(&f, now.Add(14*time.Hour+50*time.Minute))
	if len(c.pending) != 2 || c.pending[0].key == c.pending[1].key {
		t.Fatal("snooze lost another alarm", c.pending)
	}
	spec.ExtraReminders = []int{0}
	f.Schedules["work"] = spec
	c.tick(&f, now.Add(14*time.Hour+51*time.Minute))
	if len(c.pending) != 1 || c.pending[0].key != hits[0].key {
		t.Fatal("stale reminder", c.pending)
	}
	copied, err := f.copyOccurrence(agendaItem{id: "work", kind: agendaEvent})
	if err != nil || copied.remind.Peek() != "60, 0" {
		t.Fatal(err, copied.remind.Peek())
	}
}

func TestICalendarMultiAlerts(t *testing.T) {
	a := strings.ReplaceAll(taskAlarm, ";RELATED=END", "")
	b := strings.ReplaceAll(a, "30M", "0M")
	raw := calendarTestText(icalTestEvent("E", ":20261226T120000", a+"\n"+b) + "\n" + taskICalendar("T", "任务", "DUE:20261226T100000\n"+taskAlarm+"\n"+strings.ReplaceAll(taskAlarm, "30M", "5M")))
	rows, _, err := icalReadRows(raw)
	if err != nil || len(rows) != 2 || !slices.Equal(rows[0].spec.reminderOffsets(), []int{30, 0}) || !slices.Equal(rows[1].spec.reminderOffsets(), []int{30, 5}) {
		t.Fatal(err, rows)
	}
	out, err := encodeICalendar(rows, now)
	if err != nil || strings.Count(string(out), "BEGIN:VALARM") != 4 {
		t.Fatal(err, string(out))
	}
	csv, err := encodeCalendarCSV(rows[:1])
	if err != nil {
		t.Fatal(err)
	}
	back := calendarCSVRows(t, string(csv), csvCalendarOptions{})
	if !slices.Equal(back[0].spec.reminderOffsets(), []int{30, 0}) {
		t.Fatal(back)
	}
	mixed := calendarTestText(taskICalendar("T", "任务", "DTSTART:20261226T090000\nDUE:20261226T100000\n"+taskAlarm+"\n"+b))
	test, _, err := icalReadRows(mixed)
	if err != nil || len(test) != 1 || !strings.Contains(test[0].problem, "统一") {
		t.Fatal(err, test)
	}
}
