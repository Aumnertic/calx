package main

import (
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Fixed dates keep the weekly recurrence count the same across runs.
func agendaBenchmarkField(size int, zone, frequency string) Field {
	f := empty()
	f.Schedules = make(map[string]Schedule, size)
	base := parseDay("2026-10-01")
	for i := 0; i < size; i++ {
		at := base.AddDate(0, 0, i%120).Add(time.Duration(i%10+8) * time.Hour)
		e := Entry{ID: strconv.Itoa(i), Kind: "event", Title: "读书小组", At: scheduleStamp(at, false)}
		f.Board.Entries = append(f.Board.Entries, e)
		f.Schedules[e.ID] = Schedule{End: scheduleStamp(at.Add(time.Hour), false), Zone: zone, Rule: ScheduleRule{Frequency: frequency}}
	}
	return f
}

func BenchmarkAgendaLoad(b *testing.B) {
	for _, c := range []struct {
		name string
		f    Field
	}{
		{"initial", personal()},
		{"local1000", agendaBenchmarkField(1000, "", "")},
		{"zoned1000", agendaBenchmarkField(1000, "Asia/Shanghai", "")},
		{"weekly200", agendaBenchmarkField(200, "", "weekly")},
	} {
		b.Run(c.name, func(b *testing.B) {
			m := agendaState{date: parseDay("2026-12-23"), view: "week", panel: ui.NewSignal("")}
			b.ReportAllocs()
			for b.Loop() {
				m.reload(&c.f)
			}
			if len(m.visible.dates) == 0 {
				b.Fatal("no visible dates")
			}
		})
	}
}
