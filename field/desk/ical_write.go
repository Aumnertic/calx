package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// RFC 5545 folds at 75 octets, including the continuation's leading space.
type icalWriter struct {
	body  strings.Builder
	err   error
	stamp string
}

func (w *icalWriter) line(raw string) {
	if w.err != nil {
		return
	}
	if strings.ContainsAny(raw, "\x00\r\n") || !utf8.ValidString(raw) {
		w.err = errors.New("日历属性包含无效字符")
		return
	}
	if w.body.Len()+len(raw) > icalLimit {
		w.err = errors.New("所选事件超过 12 MiB，请分批导出")
		return
	}
	room := 75
	for len(raw) > room {
		n := room
		for n > 0 && !utf8.RuneStart(raw[n]) {
			n--
		}
		w.body.WriteString(raw[:n])
		w.body.WriteString("\r\n ")
		raw = raw[n:]
		room = 74
	}
	w.body.WriteString(raw)
	w.body.WriteString("\r\n")
}

var icalEscaper = strings.NewReplacer("\\", "\\\\", "\r\n", "\\n", "\n", "\\n", "\r", "\\n", ",", "\\,", ";", "\\;")

func (w *icalWriter) text(name, value string) {
	if value != "" {
		w.line(name + ":" + icalEscaper.Replace(value))
	}
}

func (w *icalWriter) clock(key string, t time.Time, allDay bool, zone string) {
	if allDay {
		w.line(key + ";VALUE=DATE:" + t.Format(icalDate))
		return
	}
	if t.Nanosecond() != 0 {
		w.err = errors.New("iCalendar 无法无损表示小数秒，请先调整时间")
		return
	}
	switch zone {
	case "", "Local":
		w.line(key + ":" + t.Format(icalTime))
	case "UTC":
		w.line(key + ":" + t.UTC().Format(icalTime+"Z"))
	default:
		w.line(key + ";TZID=" + zone + ":" + t.Format(icalTime))
	}
}

func (w *icalWriter) rule(r ScheduleRule, seed scheduleSpan, zone string) {
	if r.Frequency == "" {
		return
	}
	options := []string{"FREQ=" + strings.ToUpper(r.Frequency)}
	if r.Interval > 1 {
		options = append(options, "INTERVAL="+strconv.Itoa(r.Interval))
	}
	switch r.Monthly {
	case monthLast:
		options = append(options, "BYMONTHDAY=-1")
	case monthNth:
		options = append(options, "BYDAY="+strconv.Itoa((seed.start.Day()-1)/7+1)+icalWeekdays[seed.start.Weekday()])
	case monthLastWeekday:
		options = append(options, "BYDAY=-1"+icalWeekdays[seed.start.Weekday()])
	case monthLastWorkday:
		options = append(options, "BYDAY=MO,TU,WE,TH,FR", "BYSETPOS=-1")
	}
	if len(r.Weekdays) > 0 {
		var codes []string
		for _, wd := range r.Weekdays {
			codes = append(codes, icalWeekdays[wd])
		}
		options = append(options, "BYDAY="+strings.Join(codes, ","))
	}
	if r.Count != 0 {
		options = append(options, "COUNT="+strconv.Itoa(r.Count))
	}
	if r.Until != "" {
		options = append(options, "UNTIL="+icalUntil(r, seed.start, seed.allDay, zone))
	}
	w.line("RRULE:" + strings.Join(options, ";"))
}

func (w *icalWriter) event(r icalRecord, seed scheduleSpan, key string) error {
	s := r.spec
	start := seed
	title, note := r.event.Title, r.event.Note
	var original time.Time
	if key != "" {
		x := s.Exceptions[key]
		var err error
		start, err = parseSchedule(x.At, x.End, s.Zone)
		if err != nil {
			return err
		}
		original = icalOriginalClock(seed.start, key)
		if x.Title != "" {
			title = x.Title
		}
		if x.Note != nil {
			note = *x.Note
		}
	}
	zone := s.Zone
	if zone == "Local" {
		zone = ""
	}
	if zone == "" && !start.allDay {
		if _, err := time.Parse(time.RFC3339Nano, strings.Replace(r.event.At, " ", "T", 1)); err == nil {
			if s.Rule.Frequency != "" {
				return errors.New("带偏移的重复日程必须先指定 IANA 时区")
			}
			zone = "UTC"
		}
	}
	w.line("BEGIN:VEVENT")
	w.text("UID", calendarUID(r.event, s))
	w.line("DTSTAMP:" + w.stamp)
	if key != "" {
		w.clock("RECURRENCE-ID", original, seed.allDay, zone)
	}
	w.clock("DTSTART", start.start, start.allDay, zone)
	if !start.end.IsZero() {
		w.clock("DTEND", start.end, start.allDay, zone)
	}
	w.text("SUMMARY", title)
	w.text("DESCRIPTION", note)
	w.text("LOCATION", s.Location)
	w.text("CLASS", s.Class)
	if key == "" {
		w.rule(s.Rule, seed, zone)
		for _, dayKey := range slices.Sorted(maps.Keys(s.Exceptions)) {
			if s.Exceptions[dayKey].Canceled {
				w.clock("EXDATE", icalOriginalClock(seed.start, dayKey), seed.allDay, zone)
			}
		}
	}
	for _, lead := range s.reminderOffsets() {
		w.line("BEGIN:VALARM")
		w.line("ACTION:DISPLAY")
		w.line(fmt.Sprintf("TRIGGER:-PT%dM", lead))
		w.text("DESCRIPTION", title)
		w.line("END:VALARM")
	}
	w.line("END:VEVENT")
	return w.err
}

func icalOriginalClock(seed time.Time, key string) time.Time {
	d, _ := time.Parse(dateFormat, key)
	return time.Date(d.Year(), d.Month(), d.Day(), seed.Hour(), seed.Minute(), seed.Second(), seed.Nanosecond(), seed.Location())
}

func icalOffset(seconds int) string {
	sign := "+"
	if seconds < 0 {
		sign = "-"
		seconds = -seconds
	}
	value := fmt.Sprintf("%s%02d%02d", sign, seconds/3600, seconds/60%60)
	if seconds%60 != 0 {
		value += fmt.Sprintf("%02d", seconds%60)
	}
	return value
}

type icalZoneRange struct{ first, last int }

func (z icalZoneRange) extend(t time.Time) icalZoneRange {
	if t.IsZero() {
		return z
	}
	if z.first == 0 || t.Year() < z.first {
		z.first = t.Year()
	}
	z.last = max(z.last, t.Year())
	return z
}

// Emit explicit transitions so receiving clients need not infer DST
// from a fixed offset. ZoneBounds also works on the bundled Web tzdata.
func (w *icalWriter) zone(name string, span icalZoneRange) error {
	loc, err := scheduleZone(name)
	if err != nil {
		return err
	}
	if strings.ContainsAny(name, "\n\r\x00;:\"") {
		return errors.New("时区名含不支持字符")
	}
	w.line("BEGIN:VTIMEZONE")
	w.line("TZID:" + name)
	lo := time.Date(max(1, span.first-1), 1, 1, 0, 0, 0, 0, time.UTC)
	hi := time.Date(min(10000, span.last+21), 1, 1, 0, 0, 0, 0, time.UTC)
	prev, offset := lo.In(loc).Zone()
	part := func(at time.Time, from, to int, label string) {
		kind := "STANDARD"
		if at.In(loc).IsDST() {
			kind = "DAYLIGHT"
		}
		w.line("BEGIN:" + kind)
		w.line("DTSTART:" + at.UTC().Add(time.Duration(from)*time.Second).Format(icalTime))
		w.line("TZOFFSETFROM:" + icalOffset(from))
		w.line("TZOFFSETTO:" + icalOffset(to))
		w.text("TZNAME", label)
		w.line("END:" + kind)
	}
	part(lo, offset, offset, prev)
	for t := lo; t.Before(hi) && w.err == nil; {
		_, next := t.In(loc).ZoneBounds()
		if next.IsZero() || !next.Before(hi) {
			break
		}
		if !next.After(t) {
			// Some POSIX zone tails end a synthetic year an hour early.
			t = t.Add(time.Hour)
			continue
		}
		label, to := next.In(loc).Zone()
		if label != prev || to != offset {
			part(next, offset, to, label)
		}
		prev, offset, t = label, to, next
	}
	w.line("END:VTIMEZONE")
	return w.err
}

func encodeICalendar(rows []icalRecord, stamp time.Time) ([]byte, error) {
	if len(rows) == 0 {
		return nil, errors.New("请选择至少一条日程")
	}
	zones := map[string]icalZoneRange{}
	seeds := make([]scheduleSpan, len(rows))
	uids := map[string]bool{}
	for i, r := range rows {
		if !(r.event.Kind == "todo" && (r.event.Status == "" || r.event.Status == "done")) && !(r.event.Kind == "event" && r.event.Status == "") {
			return nil, errors.New("仅支持导出有效日程和待办")
		}
		s := r.spec
		uid := calendarUID(r.event, s)
		if uid == "" || uids[uid] {
			return nil, errors.New("所选日程的 UID 为空或重复")
		}
		uids[uid] = true
		if r.event.Kind == "todo" {
			s = r.taskSpec()
			if err := s.validateTask(r.event); err != nil {
				return nil, fmt.Errorf("待办「%s」，%w", r.event.Title, err)
			}
			if s.Zone != "" && s.Zone != "UTC" && s.Zone != "Local" {
				begin, _ := s.taskInstant(s.Task.Start)
				due, _ := s.taskInstant(s.Task.Due)
				if !begin.IsZero() || !due.IsZero() {
					zones[s.Zone] = zones[s.Zone].extend(begin).extend(due)
				}
			}
			continue
		}
		if err := s.validate(r.event.At); err != nil {
			return nil, fmt.Errorf("「%s」，%w", r.event.Title, err)
		}
		v, err := parseSchedule(r.event.At, s.End, s.Zone)
		if err != nil {
			return nil, err
		}
		seeds[i] = v
		if !v.allDay && s.Zone != "" && s.Zone != "UTC" && s.Zone != "Local" {
			z := zones[s.Zone].extend(v.start).extend(v.end)
			if s.Rule.Until != "" {
				t, _ := time.Parse(dateFormat, s.Rule.Until)
				z = z.extend(t)
			}
			if s.Rule.Count > 0 {
				// Account for the last start of a finite series even if
				// the interval is much longer than the transition horizon.
				s.Rule.walk(v.start, v.start, time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC), func(t time.Time, _ int) bool { z = z.extend(t); return true })
			}
			for _, x := range s.Exceptions {
				if !x.Canceled {
					shifted, _ := parseSchedule(x.At, x.End, s.Zone)
					z = z.extend(shifted.start).extend(shifted.end)
				}
			}
			zones[s.Zone] = z
		}
	}
	w := icalWriter{stamp: stamp.UTC().Format(icalTime + "Z")}
	w.line("BEGIN:VCALENDAR")
	w.line("VERSION:2.0")
	w.line("PRODID:-//calx//Desk//ZH")
	w.line("CALSCALE:GREGORIAN")
	for _, name := range slices.Sorted(maps.Keys(zones)) {
		if err := w.zone(name, zones[name]); err != nil {
			return nil, err
		}
	}
	for i, r := range rows {
		if r.event.Kind == "todo" {
			if err := w.todo(r); err != nil {
				return nil, fmt.Errorf("待办「%s」，%w", r.event.Title, err)
			}
			continue
		}
		err := w.event(r, seeds[i], "")
		if err == nil {
			for _, key := range slices.Sorted(maps.Keys(r.spec.Exceptions)) {
				if r.spec.Exceptions[key].Canceled {
					continue
				}
				if err = w.event(r, seeds[i], key); err != nil {
					break
				}
			}
		}
		if err != nil {
			return nil, fmt.Errorf("「%s」，%w", cmp.Or(r.event.Title, r.event.ID), err)
		}
	}
	w.line("END:VCALENDAR")
	if w.err != nil {
		return nil, w.err
	}
	if w.body.Len() > icalLimit {
		return nil, errors.New("结果过大，请分批导出")
	}
	return []byte(w.body.String()), nil
}
