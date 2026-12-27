package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// All evidence is read from a snapshot. No journal gets synthesized by
// visiting a month, and a dated plan is never interpreted as an activity.
type periodEvidence struct {
	id, kind, title, note string
	start, end            time.Time
	allDay                bool
	label                 string
	related               []string
	target                string
}
type evidenceCollection struct {
	field    *Field
	items    []periodEvidence
	subjects map[string][]string
}

func clippedTime(start, end, first, until time.Time) (time.Time, time.Time) {
	if start.Before(first) {
		start = first
	}
	if end.After(until) {
		end = until
	}
	return start, end
}
func (e periodEvidence) intersects(p period) bool {
	if !e.start.Before(p.end) {
		return false
	}
	if e.end.IsZero() {
		return !e.start.Before(p.start)
	}
	return e.end.After(p.start)
}
func (e periodEvidence) duration(p period) time.Duration {
	if e.kind != "plan" || e.allDay || e.end.IsZero() {
		return 0
	}
	start, end := clippedTime(e.start, e.end, p.start, p.end)
	return max(0, end.Sub(start))
}
func periodDuration(d time.Duration) string {
	if d <= 0 {
		return "0 分钟"
	}
	if d < time.Minute {
		return fmt.Sprintf("%d 秒", max(1, int(d/time.Second)))
	}
	return freeDuration(int(d / time.Minute))
}
func (e periodEvidence) caption() string {
	date := e.start.Format("01.02")
	detail := e.label
	if e.kind == "plan" {
		if e.allDay {
			if !e.end.IsZero() && e.end.After(e.start.AddDate(0, 0, 1)) {
				date += "–" + e.end.AddDate(0, 0, -1).Format("01.02")
			}
			detail = "全天"
		} else {
			detail = e.start.Format("15:04")
			if !e.end.IsZero() {
				detail += "–"
				if day(e.start) != day(e.end) {
					detail += e.end.Format("01.02 ")
				}
				detail += e.end.Format("15:04")
			}
		}
	}
	if detail == "" {
		return date
	}
	return date + " · " + detail
}
func (e periodEvidence) subjects(f *Field) string {
	var labels []string
	for _, id := range e.related {
		if c := directionRecord(f, id); c != nil {
			labels = append(labels, c.Title)
		}
	}
	return strings.Join(labels, "、")
}
func (e periodEvidence) line(f *Field) string {
	prefix := e.start.Format("2006.") + e.caption()
	if e.kind == "plan" {
		prefix += " · 计划"
	}
	label := strings.Join(strings.Fields(e.title), " ")
	if note := e.subjects(f); note != "" && note != label {
		label += "（" + note + "）"
	}
	return "- " + prefix + " · " + label
}
func (e periodEvidence) matches(f *Field, filter, subject string) bool {
	if subject != "" && !slices.Contains(e.related, subject) {
		return false
	}
	if filter == "" {
		return true
	}
	return matches(filter, e.title, e.note, e.caption(), e.subjects(f), day(e.start))
}

func (index *evidenceCollection) attach(item periodEvidence) {
	item.related = index.subjects[item.id]
	index.items = append(index.items, item)
}
func collectPeriodEvidence(f *Field, root period, today time.Time) *evidenceCollection {
	index := &evidenceCollection{field: f, subjects: map[string][]string{}}
	// Include whole neighbouring ISO weeks for the drill-down. Summary
	// totals and plan durations will still be clipped to the civil period.
	first := monday(root.start)
	end := monday(root.end.AddDate(0, 0, -1)).AddDate(0, 0, 7)
	today = quickMidnight(today)
	cutoff := today.AddDate(0, 0, 1)
	visible := func(id string) bool {
		e := f.entry(id)
		return e != nil && f.Bin[id] == "" && e.Status != "paused" && (e.Kind != "event" || f.calendarVisible(id))
	}
	related := func(id, peer string) {
		if e := directionRecord(f, peer); e != nil && !slices.Contains(index.subjects[id], peer) {
			index.subjects[id] = append(index.subjects[id], peer)
		}
	}
	for _, edge := range f.Board.Links {
		if edge.Proposed || f.Bin[edge.From] != "" || f.Bin[edge.To] != "" {
			continue
		}
		related(edge.From, edge.To)
		related(edge.To, edge.From)
	}
	within := func(t time.Time) bool { return !t.IsZero() && !t.Before(first) && t.Before(end) }
	for i := range f.Board.Entries {
		e := &f.Board.Entries[i]
		if !visible(e.ID) {
			continue
		}
		if directionKind(e.Kind) {
			related(e.ID, e.ID)
		}
		if at := parseDay(e.ReviewedAt); within(at) && at.Before(cutoff) {
			index.attach(periodEvidence{id: e.ID, kind: "reviewed", start: at, title: e.Title, note: e.Note, label: "已回看"})
		}
		if e.Status == "done" && (e.Kind == "goal" || e.Kind == "todo") {
			// The legacy record contains no completion timestamp. Report
			// its status against an explicitly identified reference date.
			at, why := parseDay(e.Due), "截止日 · 现已完成"
			if task := f.Schedules[e.ID].Task; task != nil && task.Completed != "" {
				done, err := time.Parse(icalTime+"Z", task.Completed)
				if err != nil {
					continue
				}
				at, why = done.In(time.Local), "已完成"
			} else if at.IsZero() || !at.Before(cutoff) {
				at, why = parseDay(e.At), "创建日 · 现已完成"
			}
			if within(at) && at.Before(cutoff) {
				index.attach(periodEvidence{id: e.ID, kind: "done", start: at, title: e.Title, note: e.Note, label: why})
			}
		}
	}
	agenda := agendaRecordsBetween(f, first, end)
	seen := map[*scheduleHit]bool{}
	for _, date := range agenda.dates {
		for _, it := range agenda.days[date] {
			if !visible(it.id) {
				continue
			}
			e := f.entry(it.id)
			item := periodEvidence{id: it.id, title: it.title(f), note: it.note(f), start: it.date}
			if it.minute >= 0 {
				item.start = time.Date(date.Year(), date.Month(), date.Day(), it.minute/60, it.minute%60, 0, 0, time.Local)
			}
			switch it.kind {
			case agendaActivity:
				if !date.Before(cutoff) {
					continue
				}
				item.kind, item.label = "activity", "活动"
				if it.minute >= 0 {
					item.label += " " + agendaClock(it.minute)
				}
			case agendaReview:
				if it.done || e.ReviewedAt == day(date) {
					continue
				}
				item.kind, item.label = "pending", "回看日期"
			case agendaEvent:
				item.kind = "plan"
				item.allDay = it.minute < 0
				if it.event != nil {
					if seen[it.event] {
						continue
					}
					seen[it.event] = true
					item.start = it.event.start.In(time.Local)
					item.allDay = it.event.allDay
					if !it.event.end.IsZero() {
						item.end = it.event.end.In(time.Local)
					}
				}
			default:
				continue
			}
			index.attach(item)
		}
	}
	for key, j := range f.Board.Periods {
		unit, stamp, ok := strings.Cut(key, "/")
		if !ok || unit != "week" && (unit != "month" || root.unit != "year") {
			continue
		}
		at := parseDay(stamp)
		if !within(at) {
			continue
		}
		p := span(unit, at)
		if key != p.key() {
			continue
		}
		for _, part := range [][2]string{{"展望", j.Outlook}, {p.name + "报", j.Reflection}} {
			if strings.TrimSpace(part[1]) == "" {
				continue
			}
			index.items = append(index.items, periodEvidence{
				kind: "note", label: p.name + "手记 · " + part[0], start: p.start, end: p.end, target: key,
				title: cmp.Or(firstThought(part[1]), p.label()), note: part[1],
			})
		}
	}
	for key, ids := range f.Directions {
		date := parseDay(strings.TrimPrefix(key, "week/"))
		if key != weekKey(date) || !within(date) {
			continue
		}
		for _, id := range ids {
			if subject := directionRecord(f, id); subject != nil {
				index.items = append(index.items, periodEvidence{id: id, kind: "focus", label: "该周关注", title: subject.Title, note: subject.Note,
					start: date, end: date.AddDate(0, 0, 7), related: []string{id}})
			}
		}
	}
	for _, decision := range f.Carry {
		date := parseDay(strings.TrimPrefix(decision.Week, "week/"))
		if !within(date) || !visible(decision.EntryID) {
			continue
		}
		index.attach(periodEvidence{id: decision.EntryID, kind: "carry", start: date, end: date.AddDate(0, 0, 7), title: cmp.Or(decision.Subject, f.entry(decision.EntryID).Title),
			label: "该周决定 · " + decision.label(), note: decision.Reason})
	}
	slices.SortStableFunc(index.items, func(a, b periodEvidence) int {
		if n := b.start.Compare(a.start); n != 0 {
			return n
		}
		if a.kind != b.kind {
			return cmp.Compare(a.kind, b.kind)
		}
		if a.title != b.title {
			return cmp.Compare(a.title, b.title)
		}
		return cmp.Compare(a.label, b.label)
	})
	return index
}

// Aggregate real elapsed intervals in the user's local calendar. Overlap
// counts once; all-day labels and zero-length appointments occupy no hours.
type timeSegment struct{ start, end time.Time }

func coveredTime(segments []timeSegment) time.Duration {
	slices.SortFunc(segments, func(a, b timeSegment) int { return a.start.Compare(b.start) })
	var cursor time.Time
	var occupied time.Duration
	for _, segment := range segments {
		start := segment.start
		if cursor.After(start) {
			start = cursor
		}
		if segment.end.After(start) {
			occupied += segment.end.Sub(start)
			cursor = segment.end
		}
	}
	return occupied
}

type reviewTotals struct {
	activities, plans, allDay, points, reviewed, pending, done int
	planned, total                                             time.Duration
	segments                                                   []timeSegment
}

func (s *reviewTotals) count(item periodEvidence, p period) {
	switch item.kind {
	case "activity":
		s.activities++
	case "reviewed":
		s.reviewed++
	case "pending":
		s.pending++
	case "done":
		s.done++
	case "plan":
		s.plans++
		if item.allDay {
			s.allDay++
			return
		}
		if item.end.IsZero() {
			s.points++
			return
		}
		start, end := clippedTime(item.start, item.end, p.start, p.end)
		if end.After(start) {
			s.total += end.Sub(start)
			s.segments = append(s.segments, timeSegment{start, end})
		}
	}
}
func (s *reviewTotals) finish() { s.planned = coveredTime(s.segments); s.segments = nil }

type periodSnapshot struct {
	reviewTotals
	p        period
	subjects map[string]*reviewTotals
	samples  []int
}

func (index *evidenceCollection) summarize(p period) periodSnapshot {
	snapshot := periodSnapshot{p: p, subjects: map[string]*reviewTotals{}}
	for i, item := range index.items {
		if !item.intersects(p) {
			continue
		}
		snapshot.samples = append(snapshot.samples, i)
		snapshot.count(item, p)
		for _, id := range item.related {
			if snapshot.subjects[id] == nil {
				snapshot.subjects[id] = &reviewTotals{}
			}
			snapshot.subjects[id].count(item, p)
		}
	}
	snapshot.finish()
	for _, v := range snapshot.subjects {
		v.finish()
	}
	return snapshot
}
func (p periodSnapshot) parts() []period {
	var rows []period
	switch p.p.unit {
	case "year":
		for month := p.p.start; month.Before(p.p.end); month = month.AddDate(0, 1, 0) {
			rows = append(rows, span("month", month))
		}
	case "month":
		for week := monday(p.p.start); week.Before(p.p.end); week = week.AddDate(0, 0, 7) {
			rows = append(rows, span("week", week))
		}
	case "week":
		for date := p.p.start; date.Before(p.p.end); date = date.AddDate(0, 0, 1) {
			rows = append(rows, period{"day", "日", date, date.AddDate(0, 0, 1)})
		}
	}
	return rows
}
func periodChildLabel(p period) string {
	switch p.unit {
	case "day":
		return fmt.Sprintf("周%s %s", agendaWeekday(p.start), p.start.Format("01.02"))
	case "week":
		return p.label()
	case "month":
		return p.start.Format("1 月")
	default:
		return p.label()
	}
}
