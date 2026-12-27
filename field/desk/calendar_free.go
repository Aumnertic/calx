package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// Calendar filters are presentation preferences. Occupancy is derived from
// the unfiltered schedule expansion, never from activities or deadlines.
type freeQuery struct {
	from, through           time.Time
	after, before, duration int
	weekends, latest        bool
}

type freeRange struct{ start, end int }
type calendarOpening struct {
	date                time.Time
	available, proposed freeRange
}

type freeReport struct {
	slots                                                                       []calendarOpening
	first, last                                                                 time.Time
	page, pages                                                                 int
	skippedWeekends, allDay, occupied, conflicts, points, shortGaps, usableDays int
	best                                                                        int
}

func freeClock(src string, allowEnd bool) (int, error) {
	text := strings.TrimSpace(src)
	if allowEnd && text == "24:00" {
		return 1440, nil
	}
	if len(text) != 5 || text[2] != ':' {
		return 0, errors.New("请用 HH:mm 填写本地时间")
	}
	t, err := time.Parse("15:04", text)
	if err != nil {
		return 0, errors.New("请填写有效的小时和分钟")
	}
	return t.Hour()*60 + t.Minute(), nil
}

func readFreeQuery(from, through, after, before, duration string, weekends, latest bool) (freeQuery, error) {
	q := freeQuery{weekends: weekends, latest: latest}
	var err error
	parse := func(s string) (time.Time, error) {
		return time.ParseInLocation(dateFormat, strings.TrimSpace(s), time.Local)
	}
	q.from, err = parse(from)
	if err != nil || q.from.Year() < 1 {
		return q, errors.New("开始日期无效，请填写 YYYY-MM-DD")
	}
	q.through, err = parse(through)
	if err != nil || q.through.Year() < 1 {
		return q, errors.New("结束日期无效，请填写 YYYY-MM-DD")
	}
	if q.through.Before(q.from) {
		return q, errors.New("结束日期不能早于开始日期")
	}
	if q.after, err = freeClock(after, false); err != nil {
		return q, err
	}
	if q.before, err = freeClock(before, true); err != nil {
		return q, err
	}
	if q.before <= q.after {
		return q, errors.New("每天结束须晚于开始，最晚可填 24:00")
	}
	q.duration, err = strconv.Atoi(strings.TrimSpace(duration))
	if err != nil || q.duration <= 0 {
		return q, errors.New("时长请填正整数分钟")
	}
	if q.duration > q.before-q.after {
		return q, errors.New("每天的时间范围不够长，请放宽范围或缩短时长")
	}
	return q, nil
}

func freeDuration(n int) string {
	h, m := n/60, n%60
	if h == 0 {
		return fmt.Sprintf("%d 分钟", m)
	}
	if m == 0 {
		return fmt.Sprintf("%d 小时", h)
	}
	return fmt.Sprintf("%d 小时 %d 分", h, m)
}

func freeStamp(date time.Time, minute int) string {
	if minute == 1440 {
		return day(date.AddDate(0, 0, 1)) + " 00:00"
	}
	return day(date) + " " + agendaClock(minute)
}

func (slot calendarOpening) label() string {
	return "选择空档 · " + day(slot.date) + " " + agendaClock(slot.proposed.start) + "–" + agendaClock(slot.proposed.end)
}

// Times in the calendar editor are local wall times. A DST gap or fold can
// change elapsed minutes. Only offer windows that can round-trip through
// the actual editor with the requested elapsed duration.
func freeProposal(date time.Time, window freeRange, q freeQuery) (freeRange, bool) {
	first, last, step := window.start, window.end-q.duration, 1
	if last < first {
		return freeRange{}, false
	}
	if q.latest {
		first, last, step = last, first, -1
	}
	ordinary := date.AddDate(0, 0, 1).Sub(date) == 24*time.Hour
	for at := first; ; at += step {
		candidate := freeRange{at, at + q.duration}
		validYear := candidate.end != 1440 || date.AddDate(0, 0, 1).Year() <= 9999
		if validYear {
			if ordinary {
				return candidate, true
			}
			interval, err := parseSchedule(freeStamp(date, at), freeStamp(date, candidate.end), "")
			if err == nil && interval.end.Sub(interval.start) == time.Duration(q.duration)*time.Minute {
				return candidate, true
			}
		}
		if at == last {
			break
		}
	}
	return freeRange{}, false
}

// Process a fortnight at a time so arbitrary custom date ranges never
// expand years of recurring events while the user types a date.
const freePageDays = 14

func (f *Field) freeTime(q freeQuery, now time.Time, page int) freeReport {
	var result freeReport
	today := parseDay(day(now))
	start := q.from
	if !now.IsZero() && start.Before(today) {
		start = today
	}
	if start.After(q.through) || q.duration <= 0 || q.after < 0 || q.before > 1440 || q.before-q.after < q.duration {
		return result
	}
	days := civilDays(start, q.through) + 1
	result.pages = (days + freePageDays - 1) / freePageDays
	result.page = min(max(0, page), result.pages-1)
	result.first = start.AddDate(0, 0, result.page*freePageDays)
	result.last = result.first.AddDate(0, 0, freePageDays-1)
	if result.last.After(q.through) {
		result.last = q.through
	}
	occupied := map[time.Time][]agendaItem{}
	for _, item := range f.scheduleDays(result.first, result.last.AddDate(0, 0, 1)) {
		if !item.done && item.kind == agendaEvent {
			occupied[item.date] = append(occupied[item.date], item)
		}
	}
	for d := result.first; !d.After(result.last); d = d.AddDate(0, 0, 1) {
		if !q.weekends && (d.Weekday() == time.Saturday || d.Weekday() == time.Sunday) {
			result.skippedWeekends++
			continue
		}
		lo, hi := q.after, q.before
		if !now.IsZero() && d.Equal(today) {
			minute := now.Hour()*60 + now.Minute()
			if now.Second() != 0 || now.Nanosecond() != 0 {
				minute++
			}
			lo = max(lo, minute)
		}
		if hi <= lo {
			continue
		}
		slotsBefore := len(result.slots)
		var busy []freeRange
		for _, item := range occupied[d] {
			if item.minute < 0 {
				result.allDay++
				busy = []freeRange{{lo, hi}}
				break
			}
			// A start-only event has no invented hour-long duration.
			// Reserve only the named minute, matching agenda overlap rules.
			stop := item.visualEnd(1)
			if item.minute >= hi || stop <= lo {
				continue
			}
			if item.finish <= item.minute {
				result.points++
			}
			r := freeRange{max(item.minute, lo), min(stop, hi)}
			if n := len(busy); n > 0 && r.start <= busy[n-1].end {
				if r.start < busy[n-1].end {
					result.conflicts++
				}
				busy[n-1].end = max(busy[n-1].end, r.end)
			} else {
				busy = append(busy, r)
			}
		}
		add := func(left, right int) {
			if right <= left {
				return
			}
			result.best = max(result.best, right-left)
			window := freeRange{left, right}
			proposed, ok := freeProposal(d, window, q)
			if !ok {
				result.shortGaps++
				return
			}
			result.slots = append(result.slots, calendarOpening{d, window, proposed})
		}
		cursor := lo
		for _, r := range busy {
			add(cursor, r.start)
			cursor = r.end
			result.occupied += r.end - r.start
		}
		add(cursor, hi)
		if len(result.slots) > slotsBefore {
			result.usableDays++
		}
	}
	return result
}

func (a *state) freeReference() time.Time {
	now := time.Now()
	if day(now) == day(a.today) {
		return now
	}
	return a.today
}

// Opening a suggestion creates an ordinary editable form. It never writes
// an event, marks a task done or changes the user's filters.
func (a *state) openFreeTime(slot calendarOpening) error {
	q := freeQuery{from: slot.date, through: slot.date, after: slot.proposed.start, before: slot.proposed.end,
		duration: slot.proposed.end - slot.proposed.start, weekends: true}
	latest := a.field.freeTime(q, a.freeReference(), 0)
	if len(latest.slots) != 1 || latest.slots[0].proposed != slot.proposed {
		return errors.New("空档已经变化，请从更新后的结果中重新选择")
	}
	m := a.agenda
	m.panel.Set("")
	m.choose(slot.date)
	m.minute = slot.proposed.start
	d := newScheduleEditor(&a.field, scheduleCreate, agendaItem{}, freeStamp(slot.date, slot.proposed.start))
	d.end.Set(freeStamp(slot.date, slot.proposed.end))
	d.initial = ui.Untrack(d.read)
	a.openSchedule(d)
	return nil
}
