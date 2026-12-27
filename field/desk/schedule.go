package main

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // Named time zones are available in the offline Web build too.
)

// Schedule extends an event in the local workspace. Entry.At remains the
// start; plain snapshots and Agent records keep their existing wire shape.
type Schedule struct {
	Class          string                       `json:"class,omitempty"`
	Task           *CalendarTask                `json:"task,omitempty"`
	Calendar       string                       `json:"calendar,omitempty"`
	ImportBase     map[string]string            `json:"importBase,omitempty"`
	UID            string                       `json:"uid,omitempty"`
	Location       string                       `json:"location,omitempty"`
	explicit       bool                         // An editor supplied both endpoints in this transaction.
	End            string                       `json:"end,omitempty"`
	Zone           string                       `json:"zone,omitempty"`
	Rule           ScheduleRule                 `json:"rule,omitzero"`
	Exceptions     map[string]ScheduleException `json:"exceptions,omitempty"`
	Reminder       *int                         `json:"reminder,omitempty"`
	ExtraReminders []int                        `json:"extraReminders,omitempty"`
}

type ScheduleRule struct {
	Monthly   string         `json:"monthly,omitempty"`
	Frequency string         `json:"frequency,omitempty"`
	Interval  int            `json:"interval,omitempty"`
	Weekdays  []time.Weekday `json:"weekdays,omitempty"`
	Until     string         `json:"until,omitempty"`
	Count     int            `json:"count,omitempty"`
}

type ScheduleException struct {
	Canceled bool    `json:"canceled,omitempty"`
	At       string  `json:"at,omitempty"`
	End      string  `json:"end,omitempty"`
	Title    string  `json:"title,omitempty"`
	Note     *string `json:"note,omitempty"`
}

type scheduleSpan struct {
	start, end time.Time
	allDay     bool
}

func scheduleZone(name string) (*time.Location, error) {
	if name == "" || name == "Local" {
		return time.Local, nil
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return nil, errors.New("无法识别时区，请使用 Asia/Shanghai、UTC 等 IANA 名称")
	}
	return zone, nil
}

func scheduleStamp(t time.Time, allDay bool) string {
	if t.IsZero() {
		return ""
	}
	if allDay {
		return day(t)
	}
	if t.Second() != 0 || t.Nanosecond() != 0 {
		return t.Format("2006-01-02T15:04:05.999999999")
	}
	return t.Format("2006-01-02T15:04")
}

// A scan often includes many events in the same IANA zone. Load its
// transition table once for this scan, without retaining it across calls.
type scheduleZones map[string]*time.Location

func (zones scheduleZones) location(name string) (*time.Location, error) {
	if name == "" || name == "Local" {
		return time.Local, nil
	}
	if zone := zones[name]; zone != nil {
		return zone, nil
	}
	zone, err := scheduleZone(name)
	if err == nil && zones != nil {
		zones[name] = zone
	}
	return zone, err
}

func sameWallDate(a, b time.Time) bool {
	y, m, d := a.Date()
	yy, mm, dd := b.Date()
	return y == yy && m == mm && d == dd
}

// Parse the wall time before applying the zone to catch clock gaps.
// The common minute form needn't produce two failed parses per endpoint.
func scheduleParse(raw string, zone *time.Location) (time.Time, error) {
	src := strings.Replace(strings.TrimSpace(raw), " ", "T", 1)
	layout := dateFormat
	if len(src) > 10 {
		layout = "2006-01-02T15:04"
		if len(src) > 16 {
			if t, err := time.Parse(time.RFC3339Nano, src); err == nil {
				return t.In(zone), nil
			}
			layout = "2006-01-02T15:04:05"
		}
	}
	wall, err := time.Parse(layout, src)
	if err != nil || wall.Year() < 1 {
		return time.Time{}, errors.New("日期时间无效，请填写 YYYY-MM-DD 或 YYYY-MM-DD HH:mm")
	}
	y, m, d := wall.Date()
	h, min, sec := wall.Clock()
	t := time.Date(y, m, d, h, min, sec, wall.Nanosecond(), zone)
	if !sameWallDate(t, wall) || t.Hour() != h || t.Minute() != min {
		return time.Time{}, errors.New("该时区没有这个本地时刻，请检查夏令时切换")
	}
	return t, nil
}

func parseSchedule(start, end, zone string) (scheduleSpan, error) {
	return scheduleZones(nil).parse(start, end, zone)
}

func (zones scheduleZones) parse(start, end, zone string) (scheduleSpan, error) {
	var v scheduleSpan
	v.allDay = len(start) == 10
	loc, err := zones.location(zone)
	if err != nil {
		return v, err
	}
	if v.allDay {
		loc = time.Local
	}
	if v.start, err = scheduleParse(start, loc); err != nil {
		return v, fmt.Errorf("开始时间，%w", err)
	}
	if end == "" {
		return v, nil
	}
	if (len(end) == 10) != v.allDay {
		return v, errors.New("开始和结束都应为日期，或都带有时间")
	}
	if v.end, err = scheduleParse(end, loc); err != nil {
		return v, fmt.Errorf("结束时间，%w", err)
	}
	if !v.end.After(v.start) {
		return v, errors.New("结束必须晚于开始。全天日程的结束日期不计在内")
	}
	if !v.allDay && !v.start.Add(v.end.Sub(v.start)).Equal(v.end) {
		return v, errors.New("起止间隔超出可表示范围")
	}
	return v, nil
}

func civilDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
func civilDays(a, b time.Time) int {
	return int((civilDay(b).Unix() - civilDay(a).Unix()) / 86400)
}

func (v scheduleSpan) starting(t time.Time) scheduleSpan {
	newSpan := scheduleSpan{start: t, allDay: v.allDay}
	if v.end.IsZero() {
		return newSpan
	}
	if v.allDay {
		newSpan.end = t.AddDate(0, 0, civilDays(v.start, v.end))
	} else {
		newSpan.end = t.Add(v.end.Sub(v.start))
	}
	return newSpan
}

func (s Schedule) empty() bool {
	return s.Class == "" && s.Task == nil && s.Calendar == "" && s.UID == "" && s.Location == "" && s.End == "" && s.Zone == "" && s.Rule.Frequency == "" && len(s.Exceptions) == 0 && s.Reminder == nil && len(s.ExtraReminders) == 0
}

func (s Schedule) validate(at string) error {
	if s.UID != "" && (strings.TrimSpace(s.UID) == "" || strings.ContainsAny(s.UID, "\x00\r\n")) {
		return errors.New("日历文件的 UID 无效")
	}
	v, err := parseSchedule(at, s.End, s.Zone)
	if err != nil {
		return err
	}
	if err := s.validateReminders(); err != nil {
		return err
	}
	if err = s.Rule.validate(v.start); err != nil {
		return err
	}
	if len(s.Exceptions) == 0 {
		return nil
	}
	if s.Rule.Frequency == "" {
		return errors.New("只有重复日程可以设置例外")
	}
	for _, date := range slices.Sorted(maps.Keys(s.Exceptions)) {
		x := s.Exceptions[date]
		d, err := time.Parse(dateFormat, date)
		if err != nil || s.Rule.ordinal(v.start, d) == 0 {
			return fmt.Errorf("%s 不属于该重复规则，请先恢复或移除这项例外", date)
		}
		if x.Canceled {
			if x.At != "" || x.End != "" || x.Title != "" || x.Note != nil {
				return fmt.Errorf("已跳过的 %s 不能同时修改内容", date)
			}
			continue
		}
		if _, err := parseSchedule(x.At, x.End, s.Zone); err != nil {
			return fmt.Errorf("例外 %s，%w", date, err)
		}
		if x.Title != "" && strings.TrimSpace(x.Title) == "" {
			return fmt.Errorf("例外 %s 的标题不能为空白", date)
		}
	}
	return nil
}

func (f *Field) validateSchedules() error {
	if err := f.checkCalendars(); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, id := range slices.Sorted(maps.Keys(f.Schedules)) {
		if c := f.Schedules[id].Class; c != "" && c != "PRIVATE" && c != "CONFIDENTIAL" {
			return errors.New("日历记录的公开范围标注无效")
		}
		if uid := f.Schedules[id].UID; uid != "" {
			if seen[uid] {
				return errors.New("多条日程使用了同一个日历文件 UID")
			}
			seen[uid] = true
		}
		e := f.entry(id)
		if e != nil && e.Kind == "todo" {
			if err := f.Schedules[id].validateTask(*e); err != nil {
				return fmt.Errorf("待办「%s」，%w", e.Title, err)
			}
			continue
		}
		if f.Schedules[id].Task != nil {
			return errors.New("待办扩展没有对应的待办条目")
		}
		if e == nil || e.Kind != "event" {
			return fmt.Errorf("日历缺少对应的日程 %s", id)
		}
		if err := f.Schedules[id].validate(e.At); err != nil {
			return fmt.Errorf("日程「%s」，%w", e.Title, err)
		}
	}
	return nil
}

// Other editors and calx imports may change Entry.At without an End.
// Translate its existing span only when this was truly a start-only edit.
func (f *Field) reconcileSchedules(before Field) error {
	for id, s := range f.Schedules {
		if s.explicit {
			s.explicit = false
			f.Schedules[id] = s
			continue
		}
		old, ok := before.Schedules[id]
		if !ok || !reflect.DeepEqual(old, s) {
			continue
		}
		prior, next := before.entry(id), f.entry(id)
		if prior != nil && next != nil && s.Task != nil {
			if err := f.reconcileTask(s, *prior, *next); err != nil {
				return err
			}
			continue
		}
		if prior == nil || next == nil || prior.At == next.At {
			continue
		}
		was, err := parseSchedule(prior.At, old.End, old.Zone)
		if err != nil {
			return err
		}
		now, err := parseSchedule(next.At, "", s.Zone)
		if err != nil {
			return err
		}
		if was.allDay != now.allDay && (s.End != "" || s.Rule.Frequency != "" || s.Zone != "") {
			return fmt.Errorf("「%s」有起止范围或重复规则，请保留原时间，在日历中切换全天", prior.Title)
		}
		if len(s.Exceptions) > 0 && day(was.start) != day(now.start) {
			return fmt.Errorf("「%s」包含单次调整，请保留原时间，在日历中修改系列", prior.Title)
		}
		if s.End != "" {
			s.End = scheduleStamp(was.starting(now.start).end, now.allDay)
		}
		if err := s.validate(next.At); err != nil {
			return fmt.Errorf("无法直接改期「%s」，%w。请保留原时间后在日历中编辑", prior.Title, err)
		}
		f.Schedules[id] = s
	}
	return nil
}
