package main

import (
	"strconv"
	"strings"
	"time"
)

// Calendar intervals use whole local days and a half-open upper bound.
// Upcoming entries belong to a named week but not a trailing interval.
type queryInterval struct{ start, end time.Time }

var queryCalendarExample = time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC)

func (d queryInterval) accepts(t time.Time) bool {
	return !t.IsZero() && (d.start.IsZero() || !t.Before(d.start)) && (d.end.IsZero() || t.Before(d.end))
}
func queryComparator(s string) (op, tail string) {
	for _, k := range []string{">=", "<=", "!=", "=", ">", "<"} {
		if strings.HasPrefix(s, k) {
			return k, strings.TrimSpace(strings.TrimPrefix(s, k))
		}
	}
	return "", s
}
func queryNumberMatch(expr string, n int) (bool, bool) {
	nonnegative := func(text string) (int, bool) {
		i, err := strconv.Atoi(strings.TrimSpace(text))
		return i, err == nil && i >= 0
	}
	if left, right, ok := strings.Cut(expr, ".."); ok {
		if left == "" && right == "" {
			return false, false
		}
		lo, hi := 0, int(^uint(0)>>1)
		var good bool
		if left != "" {
			if lo, good = nonnegative(left); !good {
				return false, false
			}
		}
		if right != "" {
			if hi, good = nonnegative(right); !good {
				return false, false
			}
		}
		return n >= lo && n <= hi, hi >= lo
	}
	op, tail := queryComparator(expr)
	count, ok := nonnegative(tail)
	if !ok {
		return false, false
	}
	switch op {
	case "=":
		return n == count, true
	case "!=":
		return n != count, true
	case "<":
		return n < count, true
	case "<=":
		return n <= count, true
	case ">":
		return n > count, true
	default:
		return n >= count, true
	}
}
func queryIntervalFor(expr string, today, week time.Time) (queryInterval, bool) {
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
	if left, right, split := strings.Cut(expr, ".."); split {
		var d queryInterval
		if left == "" && right == "" {
			return d, false
		}
		if left != "" {
			a, _, ok := queryUnit(queryCanonicalValue("updated", left), today, week)
			if !ok {
				return d, false
			}
			d.start = a.start
		}
		if right != "" {
			z, relative, ok := queryUnit(queryCanonicalValue("updated", right), today, week)
			if !ok {
				return d, false
			}
			d.end = z.end
			if relative {
				d.end = z.start.AddDate(0, 0, 1)
			}
		}
		return d, d.start.IsZero() || d.end.IsZero() || d.end.After(d.start)
	}
	op, tail := queryComparator(expr)
	d, age, ok := queryUnit(queryCanonicalValue("updated", tail), today, week)
	if !ok || op == "!=" {
		return queryInterval{}, false
	}
	if age {
		switch op {
		case ">":
			d.end = d.start.AddDate(0, 0, -1)
			d.start = time.Time{}
		case ">=":
			d.end = d.start
			d.start = time.Time{}
		case "<=":
			d.start = d.start.AddDate(0, 0, -1)
		case "=":
			d.start = d.start.AddDate(0, 0, -1)
			d.end = d.start.AddDate(0, 0, 1)
		}
		return d, true
	}
	switch op {
	case ">":
		d.start = d.end
		d.end = time.Time{}
	case ">=":
		d.end = time.Time{}
	case "<":
		d.end = d.start
		d.start = time.Time{}
	case "<=":
		d.start = time.Time{}
	}
	return d, true
}
func queryUnit(s string, today, week time.Time) (queryInterval, bool, bool) {
	var start time.Time
	size := 1
	month := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	year := time.Date(today.Year(), 1, 1, 0, 0, 0, 0, today.Location())
	switch s {
	case "today":
		start = today
	case "yesterday":
		start = today.AddDate(0, 0, -1)
	case "tomorrow":
		start = today.AddDate(0, 0, 1)
	case "selected":
		start = monday(week)
		size = 7
	case "this-week", "last-week", "next-week":
		start = monday(today)
		if s == "last-week" {
			start = start.AddDate(0, 0, -7)
		}
		if s == "next-week" {
			start = start.AddDate(0, 0, 7)
		}
		size = 7
	case "this-month", "last-month":
		if s == "last-month" {
			month = month.AddDate(0, -1, 0)
		}
		return queryInterval{month, month.AddDate(0, 1, 0)}, false, true
	case "this-year", "last-year":
		if s == "last-year" {
			year = year.AddDate(-1, 0, 0)
		}
		return queryInterval{year, year.AddDate(1, 0, 0)}, false, true
	default:
		for _, layout := range []string{dateFormat, "2006-01", "2006"} {
			if len(s) != len(layout) {
				continue
			}
			at, err := time.ParseInLocation(layout, s, today.Location())
			if err != nil || at.Year() < 2 {
				continue
			}
			switch layout {
			case "2006":
				return queryInterval{at, at.AddDate(1, 0, 0)}, false, true
			case "2006-01":
				return queryInterval{at, at.AddDate(0, 1, 0)}, false, true
			default:
				return queryInterval{at, at.AddDate(0, 0, 1)}, false, true
			}
		}
		if len(s) < 2 {
			return queryInterval{}, false, false
		}
		n, err := strconv.Atoi(s[:len(s)-1])
		if err != nil || n <= 0 || n > 36600 {
			return queryInterval{}, false, false
		}
		switch s[len(s)-1] {
		case 'w':
			start = today.AddDate(0, 0, 1-7*n)
		case 'd':
			start = today.AddDate(0, 0, 1-n)
		case 'm', 'y':
			if s[len(s)-1] == 'y' {
				n *= 12
			}
			if n > 1200 {
				return queryInterval{}, false, false
			}
			first := month.AddDate(0, -n, 0)
			lastDay := first.AddDate(0, 1, -1).Day()
			start = first.AddDate(0, 0, min(today.Day(), lastDay))
		default:
			return queryInterval{}, false, false
		}
		return queryInterval{start, today.AddDate(0, 0, 1)}, true, true
	}
	return queryInterval{start, start.AddDate(0, 0, size)}, false, true
}
