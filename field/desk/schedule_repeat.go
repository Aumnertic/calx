package main

import (
	"errors"
	"slices"
	"time"
)

func (r ScheduleRule) validate(start time.Time) error {
	if r.Monthly != "" {
		if r.Frequency != "monthly" {
			return errors.New("只有每月重复可以指定月末或第几个星期")
		}
		switch r.Monthly {
		case monthLast, monthNth, monthLastWeekday, monthLastWorkday:
		default:
			return errors.New("无法识别的每月重复选项")
		}
		first := civilDay(start)
		if !r.monthCandidate(first.AddDate(0, 0, 1-first.Day()), first).Equal(first) {
			return errors.New("开始日期不符合每月规则，请重新选择该规则或调整开始日")
		}
	}
	switch r.Frequency {
	case "":
		if r.Interval != 0 || len(r.Weekdays) != 0 || r.Until != "" || r.Count != 0 {
			return errors.New("不重复时无需填写规则")
		}
		return nil
	case "daily", "weekly", "monthly", "yearly":
	default:
		return errors.New("未知的重复频率")
	}
	if r.Interval < 0 || r.Interval > 999 {
		return errors.New("重复间隔最多 999 个周期")
	}
	if r.Count < 0 || r.Count > 10000 {
		return errors.New("重复次数最多 10000 次，也可以留空")
	}
	if r.Until != "" {
		if r.Count != 0 {
			return errors.New("结束日期与重复次数只能填一项")
		}
		if _, err := time.Parse(dateFormat, r.Until); err != nil || r.Until < day(start) {
			return errors.New("重复截止日应为开始当天或更晚的 YYYY-MM-DD 日期")
		}
	}
	if len(r.Weekdays) > 0 {
		if r.Frequency != "weekly" || !slices.Contains(r.Weekdays, start.Weekday()) {
			return errors.New("每周规则需要包含开始当天的星期")
		}
		seen := [7]bool{}
		for _, wd := range r.Weekdays {
			if wd < 0 || wd > 6 || seen[wd] {
				return errors.New("星期选择无效或重复")
			}
			seen[wd] = true
		}
	}
	return nil
}

func isoDay(d time.Weekday) int { return (int(d) + 6) % 7 }

const (
	monthLast        = "last-day"
	monthNth         = "nth-weekday"
	monthLastWeekday = "last-weekday"
	monthLastWorkday = "last-business-day"
)

// The anchor determines the ordinal, e.g. the 5th Thursday. An answer
// spilling into the next month is intentionally rejected by walk.
func (r ScheduleRule) monthCandidate(first, anchor time.Time) time.Time {
	switch r.Monthly {
	case monthNth:
		delta := (int(anchor.Weekday()) - int(first.Weekday()) + 7) % 7
		return first.AddDate(0, 0, delta+7*((anchor.Day()-1)/7))
	case monthLast:
		return first.AddDate(0, 1, -1)
	case monthLastWeekday:
		last := first.AddDate(0, 1, -1)
		offset := (int(last.Weekday()) - int(anchor.Weekday()) + 7) % 7
		return last.AddDate(0, 0, -offset)
	case monthLastWorkday:
		last := first.AddDate(0, 1, -1)
		return last.AddDate(0, 0, -max(0, isoDay(last.Weekday())-4))
	default:
		return first.AddDate(0, 0, anchor.Day()-1)
	}
}

// walk enumerates local wall times in [from, until). Each bucket starts
// on a stable calendar boundary, so a missing February 31 cannot turn
// the next occurrence into March 3. An unlimited series seeks directly
// to a bucket near the viewport; a counted one counts valid starts only.
func (r ScheduleRule) walk(start, from, until time.Time, emit func(time.Time, int) bool) {
	first, low, high := civilDay(start), civilDay(from), civilDay(until)
	if r.Until != "" {
		last, _ := time.Parse(dateFormat, r.Until)
		if end := last.AddDate(0, 0, 1); end.Before(high) {
			high = end
		}
	}
	if !first.Before(high) || !low.Before(high) {
		return
	}
	base := first
	step := max(1, r.Interval)
	offset := 0
	var weekdays []int
	switch r.Frequency {
	case "daily":
		offset = civilDays(first, low) / step
	case "weekly":
		base = first.AddDate(0, 0, -isoDay(first.Weekday()))
		offset = civilDays(base, low) / (7 * step)
		for _, wd := range r.Weekdays {
			weekdays = append(weekdays, isoDay(wd))
		}
		if len(weekdays) == 0 {
			weekdays = []int{isoDay(first.Weekday())}
		}
		slices.Sort(weekdays)
	case "monthly":
		base = first.AddDate(0, 0, 1-first.Day())
		offset = ((low.Year()-first.Year())*12 + int(low.Month()) - int(first.Month())) / step
	case "yearly":
		base = first.AddDate(0, 0, 1-first.Day())
		offset = (low.Year() - first.Year()) / step
	default:
		if !first.Before(low) {
			emit(start, 1)
		}
		return
	}
	if r.Count > 0 {
		offset = 0
	}
	count := 0
	candidate := func(d time.Time) bool {
		if d.Before(first) {
			return true
		}
		if !d.Before(high) {
			return false
		}
		t := time.Date(d.Year(), d.Month(), d.Day(), start.Hour(), start.Minute(), start.Second(), start.Nanosecond(), start.Location())
		if d.Equal(first) {
			t = start
		}
		if t.Day() != d.Day() || t.Hour() != start.Hour() || t.Minute() != start.Minute() {
			return true
		}
		count++
		if !d.Before(low) && !emit(t, count) {
			return false
		}
		return r.Count == 0 || count < r.Count
	}
	for n := max(0, offset); ; n++ {
		switch r.Frequency {
		case "daily":
			if !candidate(base.AddDate(0, 0, n*step)) {
				return
			}
		case "weekly":
			startWeek := base.AddDate(0, 0, n*step*7)
			for _, wd := range weekdays {
				if !candidate(startWeek.AddDate(0, 0, wd)) {
					return
				}
			}
		case "monthly", "yearly":
			y, m := 0, n*step
			if r.Frequency == "yearly" {
				y, m = m, 0
			}
			anchor := base.AddDate(y, m, 0)
			if !anchor.Before(high) {
				return
			}
			d := r.monthCandidate(anchor, start)
			if d.Month() == anchor.Month() && !candidate(d) {
				return
			}
		}
	}
}

func (r ScheduleRule) ordinal(start, date time.Time) int {
	index := 0
	d := civilDay(date)
	r.walk(start, d, d.AddDate(0, 0, 1), func(_ time.Time, n int) bool { index = n; return false })
	return index
}
