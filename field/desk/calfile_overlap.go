package main

import (
	"cmp"
	"fmt"
	"slices"
	"time"
)

type calendarInterval struct {
	start, end time.Time
	row        int // Existing events have no import row.
	title      string
}

func newCalendarInterval(span scheduleSpan, row int, title string) calendarInterval {
	end := span.end
	// Give point events a nonempty interval for overlap testing only.
	// No inferred duration is stored or displayed.
	if end.IsZero() {
		end = span.start.Add(time.Nanosecond)
	}
	return calendarInterval{span.start, end, row, title}
}

// A file may contain dates centuries apart. Always check conflicts among
// proposed additions. Bound expansion of *local* recurring events and
// tell the user exactly what was left out.
func checkImportTimes(f *Field, rows []icalRecord) string {
	var intervals []calendarInterval
	var first, last time.Time
	for i, r := range rows {
		if r.problem != "" || r.update != nil || r.event.Kind != "event" || r.spec.Rule.Frequency != "" {
			continue
		}
		span, err := parseSchedule(r.event.At, r.spec.End, r.spec.Zone)
		if err != nil || span.allDay {
			continue
		}
		candidate := newCalendarInterval(span, i, r.event.Title)
		intervals = append(intervals, candidate)
		if first.IsZero() || candidate.start.Before(first) {
			first = candidate.start
		}
		if candidate.end.After(last) {
			last = candidate.end
		}
	}
	if len(intervals) == 0 {
		return ""
	}
	skipped := false
	for _, e := range f.Board.Entries {
		if e.Kind != "event" || e.Status != "" || f.Bin[e.ID] != "" {
			continue
		}
		spec := f.Schedules[e.ID]
		if spec.Rule.Frequency != "" && (civilDays(first, last) > 730 || len(intervals) > 50000) {
			skipped = true
			continue
		}
		spec.occurrences(e.At, first, last, func(hit *scheduleHit) {
			if !hit.allDay {
				intervals = append(intervals, newCalendarInterval(hit.scheduleSpan, -1, cmp.Or(hit.change.Title, e.Title)))
			}
		})
	}
	slices.SortFunc(intervals, func(a, b calendarInterval) int {
		return cmp.Or(a.start.Compare(b.start), a.end.Compare(b.end), cmp.Compare(a.row, b.row))
	})
	mark := func(a, b calendarInterval) {
		if a.row < 0 || rows[a.row].conflict != "" {
			return
		}
		source := "文件中的"
		if b.row < 0 {
			source = "本地的"
		}
		rows[a.row].conflict = fmt.Sprintf("与%s「%s」时间重叠", source, shortAgendaText(b.title, 24))
	}
	longest := intervals[0]
	for _, current := range intervals[1:] {
		if current.start.Before(longest.end) {
			mark(current, longest)
			mark(longest, current)
		}
		if current.end.After(longest.end) {
			longest = current
		}
	}
	if skipped {
		return "日期跨度超过两年或实例过多，部分本地重复日程未参与重叠检查。"
	}
	return ""
}
