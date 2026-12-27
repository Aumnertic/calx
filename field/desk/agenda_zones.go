package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	zoneWorkdays = uint8(0b0111110)
	zoneEveryDay = uint8(0b1111111)
)

var zoneCities = []struct{ title, key string }{
	{"本地", ""}, {"东京", "Asia/Tokyo"}, {"纽约", "America/New_York"}, {"伦敦", "Europe/London"},
	{"上海", "Asia/Shanghai"}, {"洛杉矶", "America/Los_Angeles"}, {"新德里", "Asia/Kolkata"},
	{"柏林", "Europe/Berlin"}, {"悉尼", "Australia/Sydney"}, {"新加坡", "Asia/Singapore"},
	{"圣保罗", "America/Sao_Paulo"}, {"UTC", "UTC"},
}

type zoneHours struct {
	name, key string
	loc       *time.Location
	from, to  int
	days      uint8 // bit zero is Sunday. An overnight shift belongs to its opening day.
}

func newZoneHours(key string) (zoneHours, error) {
	key = strings.TrimSpace(key)
	loc, err := scheduleZone(key)
	if err != nil {
		return zoneHours{}, err
	}
	if key == "Local" {
		key = ""
	}
	name := key
	for _, city := range zoneCities {
		if city.key == key {
			name = city.title
			break
		}
	}
	if name == key {
		if i := strings.LastIndex(key, "/"); i >= 0 {
			name = strings.ReplaceAll(key[i+1:], "_", " ")
		}
	}
	z := zoneHours{name: name, key: key, loc: loc, from: 9 * 60, to: 18 * 60, days: zoneWorkdays}
	if key == "" {
		z.from, z.to = 8*60, 23*60
	}
	return z, nil
}

func (z zoneHours) summary() string {
	days := ""
	switch z.days {
	case zoneWorkdays:
		days = "工作日"
	case zoneEveryDay:
		days = "每天"
	default:
		for _, d := range []time.Weekday{1, 2, 3, 4, 5, 6, 0} {
			if z.days&(1<<d) != 0 {
				days += string([]rune("日一二三四五六")[d])
			}
		}
	}
	end := agendaClock(z.to)
	if z.to < z.from {
		end = "次日 " + end
	}
	return days + "  " + agendaClock(z.from) + "–" + end
}

// Walk through each actual offset transition. Testing only the endpoints
// would miss a closed portion in the middle of a DST change or at midnight.
func (z zoneHours) available(start, end time.Time) bool {
	if z.loc == nil || z.days == 0 || z.from == z.to || !start.Before(end) {
		return false
	}
	for t := start; t.Before(end); {
		wall := t.In(z.loc)
		minute := wall.Hour()*60 + wall.Minute()
		weekday := wall.Weekday()
		last := z.to
		if z.from < z.to {
			if minute < z.from || minute >= z.to {
				return false
			}
		} else {
			switch {
			case minute >= z.from:
				last = 1440
			case minute < z.to:
				weekday = (weekday + 6) % 7
			default:
				return false
			}
		}
		if z.days&(1<<weekday) == 0 {
			return false
		}
		step := (time.Duration(last-minute) * time.Minute) - time.Duration(wall.Second())*time.Second - time.Duration(wall.Nanosecond())
		next := t.Add(step)
		if _, transition := wall.ZoneBounds(); transition.After(t) && transition.Before(next) {
			next = transition
		}
		if !next.After(t) {
			return false
		}
		t = next
	}
	return true
}

type zoneMeeting struct {
	places                   []zoneHours
	anchor                   int
	minutes, count, interval int
}

type zoneSpan struct {
	at, until time.Time
	title     string
}

func (q zoneMeeting) valid() error {
	if len(q.places) == 0 || len(q.places) > 4 || q.anchor < 0 || q.anchor >= len(q.places) {
		return errors.New("请选择 1 至 4 个时区")
	}
	if q.minutes < 1 || q.minutes > 720 {
		return errors.New("请填写 1 到 720 分钟的时长")
	}
	if q.count < 1 || q.count > 12 || q.interval < 1 || q.interval > 2 {
		return errors.New("可选每周或隔周，安排 1 至 12 次")
	}
	for _, p := range q.places {
		if p.loc == nil || p.from < 0 || p.to < 0 || p.from >= 1440 || p.to > 1440 || p.from == p.to || p.days == 0 {
			return fmt.Errorf("请检查%s的可约时间", p.name)
		}
	}
	return nil
}

func (q zoneMeeting) parseWhen(date, clock string) (time.Time, error) {
	if err := q.valid(); err != nil {
		return time.Time{}, err
	}
	if _, err := freeClock(clock, false); err != nil {
		return time.Time{}, err
	}
	raw := strings.TrimSpace(date) + "T" + strings.TrimSpace(clock)
	t, err := scheduleParse(raw, q.places[q.anchor].loc)
	if err != nil {
		return time.Time{}, err
	}
	if t.Year() < 1 || t.Year() > 9999 {
		return time.Time{}, errors.New("请选择有效的日历年份")
	}
	return t, nil
}

// A repeating meeting has a fixed wall time in its organizer's zone and
// a fixed elapsed duration. Spring gaps are not silently shifted to the
// next hour or turned into an unreviewed extra meeting one week later.
func (q zoneMeeting) occurrence(initial time.Time, n int) (zoneSpan, error) {
	anchor := q.places[q.anchor]
	base := initial.In(anchor.loc)
	date := civilDay(base).AddDate(0, 0, 7*n*q.interval)
	from := time.Date(date.Year(), date.Month(), date.Day(), base.Hour(), base.Minute(), 0, 0, anchor.loc)
	if !civilDay(from).Equal(date) || from.Hour() != base.Hour() || from.Minute() != base.Minute() {
		return zoneSpan{}, fmt.Errorf("%s %s 因时区切换没有这个时刻", anchor.name, day(date))
	}
	if n == 0 && !from.Equal(base) {
		return zoneSpan{}, errors.New("开始落在夏令时重复小时，请改用 UTC 作为基准")
	}
	until := from.Add(time.Duration(q.minutes) * time.Minute)
	if from.Year() < 1 || until.Year() > 9999 {
		return zoneSpan{}, errors.New("日期超出可表示范围")
	}
	if n == 0 {
		back := time.Date(until.Year(), until.Month(), until.Day(), until.Hour(), until.Minute(), 0, 0, anchor.loc)
		if !back.Equal(until) {
			return zoneSpan{}, errors.New("结束落在夏令时重复小时，请改用 UTC 作为基准")
		}
	}
	return zoneSpan{at: from, until: until}, nil
}

// Reserve only schedules in this workspace. Hidden calendars still block a
// meeting. Busy intervals are merged once, then binary-searched per option.
func (f *Field) zoneBusy(first, until time.Time) []zoneSpan {
	var busy []zoneSpan
	for _, e := range f.Board.Entries {
		if e.Kind != "event" || e.Status != "" || f.Bin[e.ID] != "" {
			continue
		}
		f.Schedules[e.ID].occurrences(e.At, first.AddDate(0, 0, -1), until, func(hit *scheduleHit) {
			end := hit.end
			if end.IsZero() {
				if hit.allDay {
					end = hit.start.AddDate(0, 0, 1)
				} else {
					end = hit.start.Add(time.Minute)
				}
			}
			if end.After(first) {
				busy = append(busy, zoneSpan{hit.start, end, cmp.Or(hit.change.Title, e.Title)})
			}
		})
	}
	slices.SortFunc(busy, func(a, b zoneSpan) int { return a.at.Compare(b.at) })
	merged := busy[:0]
	for _, v := range busy {
		if n := len(merged); n > 0 && v.at.Before(merged[n-1].until) {
			prev := &merged[n-1]
			if v.until.After(prev.until) {
				prev.until = v.until
			}
			if prev.title != v.title {
				prev.title = "多项日程"
			}
			continue
		}
		merged = append(merged, v)
	}
	return merged
}

func (s zoneSpan) conflict(busy []zoneSpan) string {
	// Find the first block whose end is later than our start.
	n, _ := slices.BinarySearchFunc(busy, s.at, func(a zoneSpan, t time.Time) int {
		if a.until.After(t) {
			return 1
		}
		return -1
	})
	if n < len(busy) && busy[n].at.Before(s.until) {
		return cmp.Or(busy[n].title, "已有日程")
	}
	return ""
}

func (q zoneMeeting) problem(slot zoneSpan, busy []zoneSpan) string {
	if occupied := slot.conflict(busy); occupied != "" {
		return "本地已有「" + shortAgendaText(occupied, 20) + "」"
	}
	for _, z := range q.places {
		if !z.available(slot.at, slot.until) {
			return z.name + "不在可约时间内"
		}
	}
	return ""
}

type zoneOption struct{ first, last time.Time }

func (q zoneMeeting) canBook(at time.Time, busy []zoneSpan) bool {
	for n := 0; n < q.count; n++ {
		slot, err := q.occurrence(at, n)
		if err != nil || q.problem(slot, busy) != "" {
			return false
		}
	}
	return true
}

// Search at quarter-hour resolution. A result is a continuous run of
// *valid starts* (its final start is not the end of the appointment).
func (q zoneMeeting) options(from time.Time, busy []zoneSpan) []zoneOption {
	if q.valid() != nil {
		return nil
	}
	anchor := q.places[q.anchor]
	date := civilDay(from.In(anchor.loc))
	var out []zoneOption
	for d := 0; d < 7; d++ {
		dayKey := date.AddDate(0, 0, d)
		if dayKey.Year() > 9999 {
			break
		}
		var group *zoneOption
		for minute := 0; minute < 1440; minute += 15 {
			at := time.Date(dayKey.Year(), dayKey.Month(), dayKey.Day(), minute/60, minute%60, 0, 0, anchor.loc)
			if at.Before(from) || !civilDay(at).Equal(dayKey) || at.Hour()*60+at.Minute() != minute || !q.canBook(at, busy) {
				group = nil
				continue
			}
			if group == nil || at.Sub(group.last) != 15*time.Minute {
				out = append(out, zoneOption{first: at})
				group = &out[len(out)-1]
			}
			group.last = at
		}
	}
	return out
}

func (q zoneMeeting) horizon(t time.Time) time.Time {
	return t.AddDate(0, 0, 9+7*(q.count-1)*q.interval)
}
