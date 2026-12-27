package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestScheduleMonthPatternsAndExchange(t *testing.T) {
	for _, tc := range []struct {
		pattern, anchor, property string
		want                      []string
	}{
		{monthLast, "2028-01-31", "BYMONTHDAY=-1", []string{"2028-01-31", "2028-02-29", "2028-03-31"}},
		{monthNth, "2028-01-31", "BYDAY=5MO", []string{"2028-01-31", "2028-05-29", "2028-07-31"}},
		{monthLastWeekday, "2028-01-28", "BYDAY=-1FR", []string{"2028-01-28", "2028-02-25", "2028-03-31"}},
		{monthLastWorkday, "2028-03-31", "BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1", []string{"2028-03-31", "2028-04-28", "2028-05-31"}},
	} {
		f := scheduledField(t, tc.anchor, Schedule{Rule: ScheduleRule{Frequency: "monthly", Monthly: tc.pattern, Count: 3}})
		var got []string
		for _, it := range f.scheduleDays(parseDay("2028-01-01"), parseDay("2029-01-01")) {
			got = append(got, day(it.date))
		}
		if !slices.Equal(got, tc.want) {
			t.Fatal(tc.pattern, got)
		}
		raw, err := encodeICalendar([]icalRecord{{event: f.Board.Entries[0], spec: f.Schedules["work"]}}, now)
		if err != nil || !strings.Contains(string(raw), tc.property) {
			t.Fatal(tc.pattern, err, string(raw))
		}
		rows, _, err := icalReadRows(raw)
		if err != nil || len(rows) != 1 || rows[0].problem != "" || rows[0].spec.Rule.Monthly != tc.pattern {
			t.Fatal(tc.pattern, rows, err)
		}
	}
}

func TestScheduleWorkdayAndEndPreserved(t *testing.T) {
	f := empty()
	d := newScheduleEditor(&f, scheduleCreate, agendaItem{}, "2026-12-26 16:15")
	d.title.Set("小组讨论")
	d.duration(45)
	d.workdays()
	d.count.Set("6")
	out, id, err := d.candidate(f)
	if err != nil {
		t.Fatal(err)
	}
	if out.entry(id).At != "2026-12-28T16:15" || out.Schedules[id].End != "2026-12-28T17:00" {
		t.Fatal("weekend shift failed")
	}
	hits := out.scheduleDays(now, now.AddDate(0, 0, 15))
	if len(hits) != 6 || day(hits[5].date) != "2027-01-04" {
		t.Fatal(hits)
	}
}

func TestSchedulePostponedReminders(t *testing.T) {
	lead := 30
	f := scheduledField(t, "2026-12-26T15:30", Schedule{Reminder: &lead})
	start := now.Add(15 * time.Hour)
	c := newScheduleAlerts()
	c.tick(&f, start)
	c.tick(&f, start.Add(time.Minute))
	if len(c.pending) != 1 || c.current.Peek() == nil {
		t.Fatal("duplicate reminder")
	}
	n := *c.current.Peek()
	c.snooze(n, start.Add(10*time.Minute))
	c.tick(&f, start.Add(9*time.Minute))
	if c.current.Peek() != nil || len(c.later()) != 1 {
		t.Fatal("rang early")
	}
	c.tick(&f, start.Add(10*time.Minute))
	if c.current.Peek() == nil || len(c.pending) != 1 || len(c.later()) != 0 {
		t.Fatal("not reactivated")
	}
	c.snooze(n, start.Add(40*time.Minute))
	f.entry("work").At = "2026-12-27T15:30"
	c.tick(&f, start.Add(40*time.Minute))
	if c.current.Peek() != nil || len(c.later()) > 0 {
		t.Fatal("rang a stale reminder after rescheduling")
	}
}

func TestScheduleReminderPanel(t *testing.T) {
	h := setup(t)
	start := time.Now().Truncate(time.Minute)
	lead := 2
	h.field = scheduledField(t, scheduleStamp(start.Add(time.Minute), false), Schedule{Reminder: &lead})
	h.alerts.tick(&h.field, start)
	h.settle()
	if !h.tt.HasText("日程提醒") {
		t.Fatal("toast missing")
	}
	h.shot("calendar-alert")
	h.btn("稍后 10 分钟提醒")
	if h.alerts.current.Peek() != nil {
		t.Fatal("toast remained after snooze")
	}
	h.openReminders()
	h.settle()
	h.shot("calendar-reminders")
	if !h.tt.HasText("稍后提醒") {
		t.Fatal("snooze missing")
	}
	h.btn("解除提醒 数据库读书会")
	if len(h.alerts.later()) > 0 {
		t.Fatal("did not dismiss")
	}
	h.key(ui.KeyEscape)
}
