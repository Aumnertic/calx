package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A single entry may be both a dated event and a deadline. Keep those as
// separate occurrences so filters and the full-day strip remain independent.
type agendaKind uint8

const (
	agendaEvent agendaKind = iota
	agendaActivity
	agendaDue
	agendaReview
	agendaKindCount
)

var agendaKinds = [...]struct {
	label, glyph, tone string
}{
	{"日程", "calendar-days", "purple"},
	{"活动", "activity", "mint"},
	{"截止", "flag", "orange"},
	{"回看", "clock", "blue"},
}

type agendaItem struct {
	task      bool
	taskClock string
	event     *scheduleHit
	finish    int
	id        string
	date      time.Time
	minute    int // -1 denotes a date without a time. Midnight is a real time.
	kind      agendaKind
	derived   bool
	conflict  bool
	done      bool
}

func (it agendaItem) when() string {
	if it.taskClock != "" {
		return it.taskClock
	}
	if it.minute >= 0 {
		return agendaClock(it.minute)
	}
	if it.kind == agendaReview || it.kind == agendaDue {
		return agendaKinds[it.kind].label
	}
	return "全天"
}

func (it agendaItem) label(f *Field) string {
	if e := f.entry(it.id); e != nil {
		what := agendaKinds[it.kind].label
		if it.when() != what {
			what += " " + it.when()
		}
		return day(it.date) + " " + what + " " + it.title(f)
	}
	return ""
}

func agendaClock(minute int) string {
	return fmt.Sprintf("%02d:%02d", minute/60, minute%60)
}

// Dates in the Field, including imported timestamps, are indexed by the
// written calendar day. Respect that day here just as the journal does.
func agendaTime(at string) (time.Time, int, bool) {
	date := parseDay(at)
	if date.IsZero() {
		return time.Time{}, -1, false
	}
	if len(at) == 10 {
		return date, -1, true
	}
	if len(at) < 16 || at[10] != 'T' && at[10] != ' ' || at[13] != ':' {
		return time.Time{}, -1, false
	}
	h, e1 := strconv.Atoi(at[11:13])
	m, e2 := strconv.Atoi(at[14:16])
	if e1 != nil || e2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return time.Time{}, -1, false
	}
	return date, h*60 + m, true
}

type agendaIndex struct {
	days  map[time.Time][]agendaItem
	dates []time.Time
}

func agendaRecords(f *Field, around ...time.Time) agendaIndex {
	anchor := time.Now()
	if len(around) > 0 {
		anchor = around[0]
	}
	first := span("month", anchor).start
	// Preserve next/previous navigation across distant ordinary records.
	// Only recurrences need a bounded expansion around the current month.
	return collectAgenda(f, first.AddDate(0, -2, 0), first.AddDate(0, 3, 0), false)
}

func agendaRecordsBetween(f *Field, start, end time.Time) agendaIndex {
	return collectAgenda(f, start, end, true)
}

func collectAgenda(f *Field, start, end time.Time, bounded bool) agendaIndex {
	idx := agendaIndex{days: map[time.Time][]agendaItem{}}
	if !start.Before(end) {
		return idx
	}
	// Compute the most recent confirmed progress once, including when many
	// tracks refer to the same activity. ReviewEvery is an inactivity timer,
	// not a recurrence that can be projected once per week indefinitely.
	progress := make(map[string]string)
	for _, l := range f.Board.Links {
		if l.Rel != "progress" || l.Proposed || f.Bin[l.From] != "" {
			continue
		}
		if e := f.entry(l.From); e != nil && e.Kind == "activity" {
			progress[l.To] = max(progress[l.To], e.At)
		}
	}
	zones := scheduleZones{}
	add := func(it agendaItem) {
		if it.date.IsZero() || bounded && (it.date.Before(start) || !it.date.Before(end)) {
			return
		}
		list := idx.days[it.date]
		if len(list) == 0 {
			idx.dates = append(idx.dates, it.date)
		}
		idx.days[it.date] = append(list, it)
	}
	carry := f.carryReminders()
	for i := range f.Board.Entries {
		e := &f.Board.Entries[i]
		if f.Bin[e.ID] != "" || e.Status == "paused" {
			continue
		}
		_, scheduled := f.Schedules[e.ID]
		if e.Kind == "event" && !scheduled || e.Kind == "activity" {
			if date, minute, ok := agendaTime(e.At); ok {
				k := agendaEvent
				if e.Kind == "activity" {
					k = agendaActivity
				}
				add(agendaItem{id: e.ID, kind: k, date: date, minute: minute, done: e.Status == "done"})
			}
		}
		if e.Due != "" {
			date := parseDay(e.Due)
			clock := ""
			if spec := f.Schedules[e.ID]; spec.Task != nil && len(spec.Task.Due) > 10 {
				// A precise foreign deadline may land on another civil day
				// after the user moves to another time zone.
				if due, err := spec.taskInstantIn(spec.Task.Due, zones); err == nil {
					date = localMidnight(due)
					clock = due.In(time.Local).Format("15:04")
				}
			}
			add(agendaItem{id: e.ID, kind: agendaDue, date: date, minute: -1, done: e.Status == "done", task: e.Kind == "todo", taskClock: clock})
		}
		if e.Status != "" {
			continue
		}
		review := f.nextReview(*e, progress)
		if review != "" {
			add(agendaItem{id: e.ID, kind: agendaReview, date: parseDay(review), minute: -1, derived: e.Review == ""})
		}
		if selected := carry[e.ID]; selected != "" && selected != review {
			add(agendaItem{id: e.ID, kind: agendaReview, date: parseDay(selected), minute: -1})
		}
	}
	if len(f.Schedules) > 0 {
		f.walkScheduleDays(start, end, zones, false, add)
	}
	slices.SortFunc(idx.dates, time.Time.Compare)
	for _, list := range idx.days {
		slices.SortStableFunc(list, func(a, b agendaItem) int {
			return cmp.Or(cmp.Compare(a.minute, b.minute), cmp.Compare(a.kind, b.kind))
		})
		markAgendaConflicts(list)
	}
	return idx
}

type agendaFilter struct {
	hidden uint8
	done   bool
	query  string
}

func (f agendaFilter) enabled(k agendaKind) bool {
	return f.hidden&(1<<k) == 0
}

// An index is immutable once built. Borrow whole days that pass unchanged;
// only allocate a second index once an item is actually filtered out.
func (f agendaFilter) filter(index agendaIndex, field *Field) agendaIndex {
	terms := strings.Fields(strings.ToLower(f.query))
	hidden := make(map[string]bool)
	for _, c := range field.Calendars {
		if c.Hidden {
			hidden[c.ID] = true
		}
	}
	matches := func(it agendaItem) bool {
		if !f.enabled(it.kind) || it.done && !f.done {
			return false
		}
		if len(hidden) != 0 && (it.kind == agendaEvent || it.task) && hidden[localCalendarID(field.Schedules[it.id].Calendar)] {
			return false
		}
		if len(terms) == 0 {
			return true
		}
		e := field.entry(it.id)
		if e == nil {
			return false
		}
		content := strings.ToLower(strings.Join([]string{it.title(field), it.note(field), e.Next, e.Progress, e.Source}, " "))
		return !slices.ContainsFunc(terms, func(s string) bool { return !strings.Contains(content, s) })
	}
	var out agendaIndex
	for i, date := range index.dates {
		list := index.days[date]
		var keep []agendaItem
		for j, it := range list {
			if !matches(it) {
				continue
			}
			if j == len(keep) {
				// Cap the shared prefix. Keeping another item after skipping
				// one must never overwrite the original day's contents.
				keep = list[: j+1 : j+1]
			} else {
				keep = append(keep, it)
			}
		}
		if out.days == nil {
			if len(keep) == len(list) {
				continue
			}
			out.days = make(map[time.Time][]agendaItem, i)
			out.dates = append(out.dates, index.dates[:i]...)
			for _, prev := range out.dates {
				out.days[prev] = index.days[prev]
			}
		}
		if len(keep) != 0 {
			out.days[date] = keep
			out.dates = append(out.dates, date)
		}
	}
	if out.days == nil {
		return index
	}
	return out
}

func (idx agendaIndex) nearby(date time.Time, direction int) (time.Time, bool) {
	i, exact := slices.BinarySearchFunc(idx.dates, date, time.Time.Compare)
	if direction < 0 {
		i--
	} else if exact {
		i++
	}
	if i < 0 || i >= len(idx.dates) {
		return time.Time{}, false
	}
	return idx.dates[i], true
}

func (idx agendaIndex) count(start time.Time, days int) [agendaKindCount]int {
	var counts [agendaKindCount]int
	for i := range days {
		for _, it := range idx.days[start.AddDate(0, 0, i)] {
			counts[it.kind]++
		}
	}
	return counts
}

func agendaMonth(date time.Time) (first time.Time, weeks int) {
	month := span("month", date)
	first = monday(month.start)
	return first, (daysBetween(first, month.end) + 6) / 7
}

// monthStep remembers a user's preferred day across shorter months, so
// January 31 → February 28 → March 31 doesn't drift to March 28.
func agendaMonthStep(date time.Time, delta, wanted int) time.Time {
	start := span("month", date).start.AddDate(0, delta, 0)
	last := start.AddDate(0, 1, -1).Day()
	return start.AddDate(0, 0, min(last, max(1, wanted))-1)
}

// Use explicit spans where available. The minimum footprint is only
// the space the label needs on screen, never an invented duration.
type agendaPlacement struct {
	items       []agendaItem
	lane, lanes int
}

// Lay out each connected set of labels separately. A later card can
// reuse a lane as soon as the previous label ends. If the column is too
// tight, bucket nearby starts behind a single button that opens the list.
func agendaPlace(timed []agendaItem, footprint, capacity int) []agendaPlacement {
	footprint = max(1, footprint)
	capacity = max(1, capacity)
	var result []agendaPlacement
	for len(timed) > 0 {
		n := 1
		reach := timed[0].visualEnd(footprint)
		for n < len(timed) && timed[n].minute < reach {
			reach = max(reach, timed[n].visualEnd(footprint))
			n++
		}
		group := timed[:n]
		timed = timed[n:]
		start := len(result)
		var ends []int
		for i, it := range group {
			lane := 0
			for lane < len(ends) && ends[lane] > it.minute {
				lane++
			}
			if lane == len(ends) {
				if lane == capacity {
					break
				}
				ends = append(ends, 0)
			}
			ends[lane] = it.visualEnd(footprint)
			result = append(result, agendaPlacement{items: group[i : i+1], lane: lane})
		}
		if len(result)-start == len(group) {
			for j := start; j < len(result); j++ {
				result[j].lanes = len(ends)
			}
			continue
		}
		result = result[:start]
		for len(group) > 0 {
			size := 1
			for size < len(group) && group[size].minute < group[0].visualEnd(footprint) {
				size++
			}
			result = append(result, agendaPlacement{items: group[:size], lanes: 1})
			group = group[size:]
		}
	}
	return result
}
