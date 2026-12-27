package main

import (
	"slices"
	"testing"
	"time"
)

func TestAgendaMixedOccurrencesAndFilters(t *testing.T) {
	f := empty()
	f.Board.Entries = []Entry{
		{ID: "first", Kind: "activity", Title: "周一活动", At: "2026-12-21"},
		{ID: "moved", Kind: "event", Title: "原排期", At: "2026-11-01T15:00"},
		{ID: "plain", Kind: "event", Title: "晨会", At: "2026-12-22T09:00"},
		{ID: "finished", Kind: "event", Title: "已完成", At: "2026-12-22T09:30", Status: "done"},
		{ID: "later", Kind: "event", Title: "午餐", At: "2026-12-22T12:00"},
		{ID: "last", Kind: "activity", Title: "周三活动", At: "2026-12-23"},
		{ID: "distant", Kind: "event", Title: "明年", At: "2027-07-01"},
	}
	f.Schedules = map[string]Schedule{
		"moved": {Calendar: "extra", Rule: ScheduleRule{Frequency: "weekly", Count: 2}, Exceptions: map[string]ScheduleException{
			"2026-11-01": {At: "2026-12-22T09:00", End: "2026-12-22T10:00", Title: "临时调整"},
		}},
		"later": {End: "2026-12-22T12:30"},
	}
	f.Calendars = []LocalCalendar{{ID: "extra", Name: "其他"}}
	first, mid, last := parseDay("2026-12-21"), parseDay("2026-12-22"), parseDay("2026-12-23")
	idx := agendaRecordsBetween(&f, first, last.AddDate(0, 0, 1))
	if !slices.Equal(idx.dates, []time.Time{first, mid, last}) {
		t.Fatal(idx.dates)
	}
	if !slices.Contains(agendaRecords(&f, mid).dates, parseDay("2027-07-01")) {
		t.Fatal("plain records outside the recurrence window must remain discoverable")
	}
	ids := func(list []agendaItem) []string {
		var out []string
		for _, v := range list {
			out = append(out, v.id)
		}
		return out
	}
	rows := idx.days[mid]
	if !slices.Equal(ids(rows), []string{"plain", "moved", "finished", "later"}) || !rows[0].conflict || !rows[1].conflict || rows[2].conflict || rows[3].conflict {
		t.Fatal("tied starts or conflicts changed", rows)
	}
	found := (agendaFilter{query: "临时调整"}).filter(idx, &f)
	if !slices.Equal(found.dates, []time.Time{mid}) || !slices.Equal(ids(found.days[mid]), []string{"moved"}) || found.days[mid][0].event.original != "2026-11-01" {
		t.Fatal(found)
	}
	f.Calendars[0].Hidden = true
	visible := (agendaFilter{}).filter(idx, &f)
	if !slices.Equal(visible.dates, idx.dates) || !slices.Equal(ids(visible.days[mid]), []string{"plain", "later"}) || len(visible.days[first]) != 1 || len(visible.days[last]) != 1 {
		t.Fatal("filter lost a neighboring day", visible)
	}
	f.Calendars[0].Hidden = false
	visible = (agendaFilter{done: true}).filter(idx, &f)
	if !slices.Equal(ids(visible.days[mid]), []string{"plain", "moved", "finished", "later"}) {
		t.Fatal("filter modified the unfiltered index", visible)
	}
}

func TestAgendaZoneAndClockInputs(t *testing.T) {
	zones := scheduleZones{}
	for _, tc := range []struct{ input, expected string }{
		{"2026-12-01", "2026-12-01"},
		{"2026-12-01 09:30", "2026-12-01T09:30"},
		{"2026-12-01T9:30", "2026-12-01T09:30"},
		{"2026-12-01T09:30:42.5", "2026-12-01T09:30:42.5"},
		{"2026-12-01T12:15:00Z", "2026-12-01T07:15"},
		{"2026-12-01T12:15:00+08:00", "2026-11-30T23:15"},
	} {
		span, err := zones.parse(tc.input, "", "America/New_York")
		if err != nil || scheduleStamp(span.start, span.allDay) != tc.expected {
			t.Fatalf("%s: %v, %v", tc.input, span.start, err)
		}
	}
	if _, err := zones.parse("2026-03-08T02:30", "", "America/New_York"); err == nil {
		t.Fatal("missing DST wall time normalized")
	}
	if _, err := zones.parse("2026-12-01T09:30", "", "Invalid/Zone"); err == nil {
		t.Fatal("unknown zone accepted")
	}
	task := Schedule{Zone: "America/New_York", Task: &CalendarTask{Due: "2026-12-22T21:30"}}
	f := empty()
	f.Board.Entries = []Entry{{ID: "task", Kind: "todo", Title: "任务", At: "2026-12-01", Due: "2026-12-22"}}
	f.Schedules = map[string]Schedule{"task": task}
	for _, tc := range []struct {
		zone string
		hour int
	}{
		{"America/New_York", 2}, {"Asia/Shanghai", 13},
	} {
		task.Zone = tc.zone
		f.Schedules["task"] = task
		d := 22
		if tc.zone == "America/New_York" {
			d++
		}
		local := time.Date(2026, 12, d, tc.hour, 30, 0, 0, time.UTC).Local()
		items := agendaRecords(&f, local).days[parseDay(day(local))]
		if len(items) != 1 || !items[0].task || items[0].when() != local.Format("15:04") {
			t.Fatal(tc.zone, items)
		}
	}
}
