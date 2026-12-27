package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
)

// A period anchors reflection. It never reschedules an entry and its
// summary is computed only from explicit Activity links.
type period struct {
	unit, name string
	start, end time.Time
}

func span(unit string, t time.Time) period {
	switch unit {
	case "month":
		left := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.Local)
		return period{"month", "月", left, left.AddDate(0, 1, 0)}
	case "year":
		left := time.Date(t.Year(), 1, 1, 0, 0, 0, 0, time.Local)
		return period{"year", "年", left, left.AddDate(1, 0, 0)}
	default:
		left := monday(t)
		return period{"week", "周", left, left.AddDate(0, 0, 7)}
	}
}
func (a *state) period() period {
	if a.v.Period != "" && !a.v.Pivot.IsZero() {
		return span(a.v.Period, a.v.Pivot)
	}
	return span("week", a.v.Week)
}
func (p period) key() string             { return p.unit + "/" + day(p.start) }
func (p period) contains(at string) bool { return at >= day(p.start) && at < day(p.end) }
func (p period) label() string {
	if p.unit == "month" {
		return p.start.Format("2006 年 1 月")
	}
	if p.unit == "year" {
		return p.start.Format("2006 年")
	}
	_, n := p.start.ISOWeek()
	return fmt.Sprintf("W%02d   ·   %s", n, weekRange(p.start))
}
func (a *state) changePeriod(mode string) {
	v := &a.v
	if v.Pivot.IsZero() {
		v.Pivot = v.Week
		if v.Week.Equal(monday(a.today)) {
			v.Pivot = a.today
		}
	}
	old := a.period()
	switch mode {
	case "prev", "next":
		delta := 1
		if mode == "prev" {
			delta = -1
		}
		switch old.unit {
		case "month":
			v.Pivot = old.start.AddDate(0, delta, 0)
		case "year":
			v.Pivot = old.start.AddDate(delta, 0, 0)
		default:
			v.Pivot = old.start.AddDate(0, 0, 7*delta)
		}
	case "today":
		v.Pivot = a.today
	default:
		v.Period = mode
	}
	v.Week = monday(v.Pivot)
	v.Scroll = 0
	a.animate()
}

func (a *state) longPeriod(p period) []block {
	cache := []block{{ID: "@journal", Special: "journal"}, {ID: "@months", Special: "calendar"}}
	for _, kind := range []string{"activity", "idea", "goal", "event", "todo"} {
		ids := []string{}
		for _, e := range a.field.Board.Entries {
			if e.Kind != kind || a.field.Bin[e.ID] != "" || e.Status == "paused" {
				continue
			}
			if p.contains(e.At) || kind == "goal" && e.Status == "" || p.contains(e.Due) {
				ids = append(ids, e.ID)
			}
		}
		if len(ids) == 0 {
			continue
		}
		slices.SortStableFunc(ids, func(i, j string) int { return strings.Compare(a.field.entry(j).At, a.field.entry(i).At) })
		display := "简洁"
		if kind == "activity" {
			display = "动态"
		}
		label := "本" + p.name + names[kind]
		if kind == "goal" {
			label = "周期目标与当前方向"
		}
		cache = append(cache, block{ID: "@period-" + kind, Special: "period", IDs: ids, Title: label, Icon: kindIcons[kind], Tone: kindTones[kind], Projection: display, Full: true})
	}
	return cache
}
func (g painter) periodHeatmap(r box) {
	a := g.a
	p := a.period()
	g.sheet(r, 12, page)
	g.hit(r, "block", "", "")
	g.icon("calendar-range", r.X+16, r.Y+17, 16, body)
	g.txt(p.name+"度活动", r.X+41, r.Y+15, 15, body, s.Semibold, 119, 1)
	year := p.unit == "year"
	cols, n := 7, daysBetween(p.start, p.end)
	offset := (int(p.start.Weekday()) + 6) % 7
	if year {
		n = 12
		cols = 4
		offset = 0
	}
	counts := make([]int, n)
	sum := 0
	for _, e := range a.field.Board.Entries {
		if e.Kind != "activity" || !p.contains(e.At) || a.field.Bin[e.ID] != "" {
			continue
		}
		t := parseDay(e.At)
		idx := t.Day() - 1
		if year {
			idx = int(t.Month()) - 1
		}
		counts[idx]++
		sum++
	}
	g.right(fmt.Sprintf("%d 条", sum), b(r.X+r.W-100, r.Y+11, 80, 26), 12, gray, s.Regular)
	dx := (r.W - 28) / float32(cols)
	dy := float32(29)
	y := r.Y + 47
	if !year {
		for i, w := range []string{"一", "二", "三", "四", "五", "六", "日"} {
			g.center(w, b(r.X+14+float32(i)*dx, y, dx, 24), 11, gray, s.Regular)
		}
		y += 25
	} else {
		dy = 48
	}
	for i, c := range counts {
		index := offset + i
		rect := inset(b(r.X+14+float32(index%cols)*dx, y+float32(index/cols)*dy, dx, dy), 2)
		t := p.start.AddDate(0, 0, i)
		label := t.Format("2")
		if year {
			t = p.start.AddDate(0, i, 0)
			label = t.Format("1 月")
		}
		bg := insetColor
		if c > 0 {
			bg = bg.Mix(violet, min(.72, .2+float32(c)*.1))
		}
		if g.over("pivot", day(t)) {
			bg = bg.Mix(body, .2)
		}
		g.Fill(rect, bg, 6)
		g.center(label, rect, 12, body, s.Medium)
		g.hit(rect, "pivot", day(t), fmt.Sprintf("%d 条活动 · 查看明细", c))
	}
}
func (a *state) logActivity(id, date string) {
	e := a.field.entry(id)
	if e == nil {
		return
	}
	if day(a.today) < date {
		a.flash("这一天还没到，可以先写下展望")
		return
	}
	a.newEntry()
	a.linkedActivity = id
	a.kind.Set("activity")
	a.when.Set(date)
	a.beginProse()
}
func (a *state) activityOn(id, date string) []string {
	var ids []string
	for _, other := range a.field.activities(id) {
		if strings.HasPrefix(a.field.entry(other).At, date) {
			ids = append(ids, other)
		}
	}
	return ids
}
func (a *state) selectDay(id, date string) {
	if ids := a.activityOn(id, date); len(ids) > 0 {
		if len(ids) == 1 {
			a.preview(ids[0])
			return
		}
		a.visit("day", id)
		a.v.Day = date
		a.refresh()
		return
	}
	a.logActivity(id, date)
}
