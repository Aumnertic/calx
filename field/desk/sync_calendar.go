package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Aumnertic/calx/field/desk/internal/calfeed"
)

// calProjection is the last remote value, independent of the editable schedule.
// A non-nil projection also distinguishes an imported point or undated task
// from an old backup in which the schedule was only text in the entry note.
type calProjection struct {
	Spec      Schedule `json:"schedule"`
	Kind      string   `json:"eventKind,omitempty"`
	Rule      string   `json:"rrule,omitempty"`
	Completed *int64   `json:"completedAtMs,omitempty"`
}

// Store the local wall time in the event's own zone. An explicit offset is
// needed for the second instance of a repeated hour at the end of DST.
func calWall(t time.Time) string {
	raw := scheduleStamp(t, false)
	if back, err := scheduleParse(raw, t.Location()); err != nil || !back.Equal(t) {
		return t.Format(time.RFC3339Nano)
	}
	return raw
}

func projectCalTask(e *Entry, r calfeed.Row) (*calProjection, error) {
	task := &CalendarTask{Due: r.Due}
	spec := Schedule{Task: task}
	e.Due = r.Due
	if r.DueMs != nil {
		at := time.UnixMilli(*r.DueMs)
		spec.Zone = "UTC"
		task.Due = calWall(at.UTC())
		e.Due = day(at.In(time.Local))
	}
	if r.Completed != nil && e.Status == "done" {
		task.Completed = time.UnixMilli(*r.Completed).UTC().Format(icalTime + "Z")
	}
	if err := spec.validateTask(*e); err != nil {
		return nil, err
	}
	return &calProjection{Spec: spec, Completed: r.Completed}, nil
}

func projectCalEvent(e *Entry, r calfeed.Row, overrides []calfeed.Exception) (*calProjection, error) {
	spec := Schedule{Location: r.Location, Zone: cmp.Or(r.Zone, "UTC"), UID: r.UID}
	loc, err := scheduleZone(spec.Zone)
	if err != nil || spec.Zone == "Local" {
		return nil, fmt.Errorf("日程时区 %q 无效，请使用 IANA 名称", spec.Zone)
	}
	switch r.EventKind {
	case "", "span", "reminder", "deadline":
	default:
		return nil, fmt.Errorf("无法识别日程类型 %q", r.EventKind)
	}
	if r.AllDay {
		// Civil dates are authoritative, even on a viewer in another zone.
		e.At, spec.End = r.StartDay, r.EndDay
		if e.At == "" && r.Start != nil {
			e.At = day(time.UnixMilli(*r.Start).In(loc))
		}
		if spec.End == "" && r.End != nil {
			spec.End = day(time.UnixMilli(*r.End).In(loc))
		}
		if _, err := time.Parse(dateFormat, e.At); err != nil {
			return nil, errors.New("全天日程缺少有效的开始日期")
		}
		if spec.End == "" {
			spec.End = day(parseDay(e.At).AddDate(0, 0, 1))
		}
	} else {
		if r.Start == nil || r.StartDay != "" || r.EndDay != "" {
			return nil, errors.New("定时日程请使用毫秒时间戳")
		}
		start := time.UnixMilli(*r.Start).In(loc)
		if r.EventKind == "span" && (r.End == nil || *r.End <= *r.Start) {
			return nil, errors.New("时间段缺少有效的结束时刻")
		}
		// Rust constructs DTSTART to second precision. A repeating span keeps
		// its original elapsed duration, including any fractional seconds.
		if r.Rule != "" {
			start = start.Truncate(time.Second)
		}
		e.At = calWall(start)
		if r.End != nil && *r.End != *r.Start {
			end := time.UnixMilli(*r.End).In(loc)
			if r.Rule != "" {
				end = end.Add(start.Sub(time.UnixMilli(*r.Start)))
			}
			spec.End = calWall(end)
		}
	}
	seed, err := parseSchedule(e.At, spec.End, spec.Zone)
	if err != nil {
		return nil, err
	}
	if r.Rule != "" {
		if err = calSeries(&spec, seed, r.Rule, overrides, loc); err != nil {
			return nil, err
		}
	}
	alerts := slices.Clone(r.Reminders)
	if len(alerts) == 0 && (r.EventKind == "reminder" || r.EventKind == "deadline") {
		alerts = []int{0}
	}
	slices.Sort(alerts)
	if err = spec.setOffsets(slices.Compact(alerts)); err != nil {
		return nil, err
	}
	if err = spec.validate(e.At); err != nil {
		return nil, err
	}
	return &calProjection{Spec: spec, Rule: r.Rule, Kind: r.EventKind}, nil
}

// Rust accepts either a bare rule or a list of recurrence properties.
// Never silently turn a rule we cannot represent into a one-off meeting.
func calSeries(spec *Schedule, seed scheduleSpan, raw string, overrides []calfeed.Exception, loc *time.Location) error {
	first := icalMoment{t: seed.start, date: seed.allDay, zone: spec.Zone}
	if first.date {
		first.zone = ""
	}
	var rule icalLine
	var exclusions []time.Time
	for n, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !strings.Contains(line, ":") {
			line = "RRULE:" + line
		}
		p, err := icalProperty(line, n+1)
		if err != nil {
			return err
		}
		switch p.name {
		case "RRULE":
			if rule.number != 0 || len(p.params) != 0 {
				return p.fail("目前一个系列只支持一条 RRULE")
			}
			rule = p
		case "EXDATE":
			for _, value := range strings.Split(p.value, ",") {
				p.value = value
				value, err := calExclusion(p, loc)
				if err != nil {
					return err
				}
				exclusions = append(exclusions, value)
			}
		default:
			return p.fail("本地日历暂不支持 " + p.name + "，没有导入该批快照")
		}
	}
	if rule.number == 0 {
		return errors.New("重复日程缺少 RRULE")
	}
	if first.date {
		// DATE DTSTART and UNTIL must have the same value type in our calendar.
		// For a UTC upper bound, use its civil date in the series' zone.
		parts := strings.Split(rule.value, ";")
		for i, part := range parts {
			if until, ok := strings.CutPrefix(strings.ToUpper(part), "UNTIL="); ok && len(until) > 8 {
				t, err := calExclusion(icalLine{number: rule.number, name: "UNTIL", value: until}, loc)
				if err != nil {
					return err
				}
				parts[i] = "UNTIL=" + t.Format(icalDate)
			}
		}
		rule.value = strings.Join(parts, ";")
	}
	parsed, err := icalReadRule(rule, first)
	if err != nil {
		return err
	}
	spec.Rule = parsed
	for _, x := range overrides {
		exclusions = append(exclusions, time.UnixMilli(x.Original).In(loc))
	}
	for _, stamp := range exclusions {
		// The server matches original_at_ms exactly. An old exception for a
		// previous anchor on the same day must not suppress a rescheduled slot.
		key := day(stamp)
		if seed.allDay {
			at, err := scheduleParse(key, loc)
			if err != nil || !stamp.Equal(at) || parsed.ordinal(seed.start, stamp) == 0 {
				continue
			}
		} else {
			match := false
			d := civilDay(stamp)
			parsed.walk(seed.start, d, d.AddDate(0, 0, 1), func(t time.Time, _ int) bool { match = t.Equal(stamp); return false })
			if !match {
				continue
			}
		}
		if spec.Exceptions == nil {
			spec.Exceptions = map[string]ScheduleException{}
		}
		spec.Exceptions[key] = ScheduleException{Canceled: true}
	}
	return nil
}

func calExclusion(p icalLine, loc *time.Location) (time.Time, error) {
	for k := range p.params {
		if k != "TZID" && k != "VALUE" {
			return time.Time{}, p.fail("尚不支持日期参数 " + k)
		}
	}
	v, err := p.moment()
	if err != nil {
		return time.Time{}, err
	}
	if v.zone != "" {
		return v.t.In(loc), nil
	}
	// The Rust service expands VALUE=DATE at midnight in the series zone.
	wall, err := scheduleParse(scheduleStamp(v.t, v.date), loc)
	if err != nil {
		return time.Time{}, p.fail(err.Error())
	}
	return wall, nil
}

// Return a fresh slice, ordered by trigger time rather than offset size.
func (f *Field) allReminderOffsets(id string) []int {
	return f.Schedules[id].reminderOffsets()
}
