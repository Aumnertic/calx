package main

import (
	"cmp"
	"maps"
	"slices"
	"time"
)

// A pointer to a single occurrence is shared by each day of its span.
// original is the recurrence date before any exception moved it.
type scheduleHit struct {
	scheduleSpan
	original string
	change   ScheduleException
}

func (it agendaItem) title(f *Field) string {
	if it.event != nil && it.event.change.Title != "" {
		return it.event.change.Title
	}
	if e := f.entry(it.id); e != nil {
		return e.Title
	}
	return ""
}

func (it agendaItem) note(f *Field) string {
	if it.event != nil && it.event.change.Note != nil {
		return *it.event.change.Note
	}
	if e := f.entry(it.id); e != nil {
		return e.Note
	}
	return ""
}

func (it agendaItem) clockRange() string {
	if it.minute < 0 || it.finish <= it.minute {
		return it.when()
	}
	return it.when() + " – " + agendaClock(it.finish)
}

func (it agendaItem) visualEnd(minimum int) int {
	return max(it.minute+minimum, it.finish)
}

func (it agendaItem) overlaps(other agendaItem) bool {
	if it.kind != agendaEvent || other.kind != agendaEvent || it.done || other.done || it.minute < 0 || other.minute < 0 || it.date != other.date {
		return false
	}
	return it.minute < other.visualEnd(1) && other.minute < it.visualEnd(1)
}

// Input is sorted by start. The latest active end is sufficient to
// mark all collisions. Adjacent [start,end) blocks do not conflict.
func markAgendaConflicts(list []agendaItem) {
	active := -1
	for i := range list {
		item := &list[i]
		if item.minute < 0 || item.kind != agendaEvent || item.done {
			continue
		}
		if active >= 0 && list[active].date != item.date {
			active = -1
		}
		if active >= 0 && item.overlaps(list[active]) {
			item.conflict, list[active].conflict = true, true
		}
		if active < 0 || item.visualEnd(1) > list[active].visualEnd(1) {
			active = i
		}
	}
}

func (s Schedule) occurrences(at string, start, end time.Time, emit func(*scheduleHit)) {
	s.occurrencesIn(at, start, end, nil, emit)
}

func (s Schedule) occurrencesIn(at string, start, end time.Time, zones scheduleZones, emit func(*scheduleHit)) {
	seed, err := zones.parse(at, s.End, s.Zone)
	if err != nil {
		return
	}
	inWindow := func(v scheduleSpan) bool {
		if !v.start.Before(end) {
			return false
		}
		if v.end.IsZero() {
			return !v.start.Before(start)
		}
		return v.end.After(start)
	}
	if s.Rule.Frequency == "" && len(s.Exceptions) == 0 {
		if inWindow(seed) {
			emit(&scheduleHit{scheduleSpan: seed, original: day(seed.start)})
		}
		return
	}
	// Include occurrences that started before the first displayed day
	// but extend into it, allowing for zone offsets at either boundary.
	back := 1
	if !seed.end.IsZero() {
		back += max(0, civilDays(seed.start, seed.end))
	}
	from := start.In(seed.start.Location()).AddDate(0, 0, -back)
	until := end.In(seed.start.Location()).AddDate(0, 0, 1)
	s.Rule.walk(seed.start, from, until, func(t time.Time, _ int) bool {
		span := seed.starting(t)
		if !inWindow(span) {
			return true
		}
		original := day(t)
		if _, override := s.Exceptions[original]; !override {
			emit(&scheduleHit{scheduleSpan: span, original: original})
		}
		return true
	})
	if len(s.Exceptions) == 0 {
		return
	}
	// Independently test moved occurrences whose original dates lie
	// outside the displayed window. Never emit both versions.
	for _, key := range slices.Sorted(maps.Keys(s.Exceptions)) {
		x := s.Exceptions[key]
		if x.Canceled {
			continue
		}
		if v, err := zones.parse(x.At, x.End, s.Zone); err == nil && inWindow(v) {
			emit(&scheduleHit{scheduleSpan: v, original: key, change: x})
		}
	}
}

func localMidnight(t time.Time) time.Time {
	y, m, d := t.In(time.Local).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

func (hit *scheduleHit) segments(e Entry, start, end time.Time, emit func(agendaItem)) {
	from, to := hit.start.In(time.Local), hit.end.In(time.Local)
	first := localMidnight(from)
	last := first
	if !hit.end.IsZero() {
		last = localMidnight(to.Add(-time.Nanosecond))
	}
	if first.Before(start) {
		first = start
	}
	for d := first; !d.After(last) && d.Before(end); d = d.AddDate(0, 0, 1) {
		it := agendaItem{id: e.ID, date: d, kind: agendaEvent, minute: -1, event: hit, done: e.Status == "done"}
		if !hit.allDay {
			it.minute = 0
			if sameWallDate(d, from) {
				it.minute = from.Hour()*60 + from.Minute()
			}
			if !hit.end.IsZero() {
				it.finish = 1440
				if sameWallDate(d, to) {
					it.finish = to.Hour()*60 + to.Minute()
					if to.Second() > 0 || to.Nanosecond() > 0 {
						it.finish++
					}
				}
			}
		}
		emit(it)
	}
}

func (f *Field) scheduleDays(start, end time.Time) []agendaItem {
	var out []agendaItem
	if !start.Before(end) {
		return out
	}
	f.walkScheduleDays(start, end, scheduleZones{}, true, func(it agendaItem) { out = append(out, it) })
	slices.SortStableFunc(out, func(a, b agendaItem) int { return cmp.Or(a.date.Compare(b.date), cmp.Compare(a.minute, b.minute)) })
	markAgendaConflicts(out)
	return out
}

// Agenda indexes already account for plain dated records outside the
// recurrence window. Emit just the scheduled segments there, in board
// order, so they can be sorted and checked for conflicts once per day.
func (f *Field) walkScheduleDays(start, end time.Time, zones scheduleZones, plain bool, emit func(agendaItem)) {
	for i := range f.Board.Entries {
		e := &f.Board.Entries[i]
		if e.Kind != "event" || f.Bin[e.ID] != "" || e.Status == "paused" {
			continue
		}
		s, ok := f.Schedules[e.ID]
		if !ok {
			if !plain {
				continue
			}
			d, m, valid := agendaTime(e.At)
			if valid && !d.Before(start) && d.Before(end) {
				emit(agendaItem{id: e.ID, date: d, minute: m, kind: agendaEvent, done: e.Status == "done"})
			}
			continue
		}
		s.occurrencesIn(e.At, start, end, zones, func(hit *scheduleHit) {
			hit.segments(*e, start, end, emit)
		})
	}
}
