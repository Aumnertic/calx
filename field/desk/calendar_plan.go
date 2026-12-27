package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// A week plan is an intention, without a fabricated date or scheduled
// event. The key is a week and an existing subject. A placement removes
// it in the same transaction as saving the corresponding appointment.
type WeekPlan struct {
	Week     string `json:"week"`
	Subject  string `json:"subject"`
	Minutes  int    `json:"minutes"`
	Window   string `json:"window,omitempty"`
	Weekdays uint8  `json:"weekdays,omitempty"`
	Note     string `json:"note,omitempty"`
}
type planWindow struct {
	value, title string
	from, until  int
}

var planWindows = []planWindow{
	{"", "不限", 0, 1440}, {"day", "白天", 9 * 60, 18 * 60}, {"morning", "上午", 8 * 60, 12 * 60}, {"afternoon", "下午", 13 * 60, 18 * 60}, {"evening", "晚上", 18 * 60, 23 * 60},
}

func (p WeekPlan) window() planWindow {
	for _, w := range planWindows {
		if w.value == p.Window {
			return w
		}
	}
	return planWindow{}
}
func (p WeekPlan) first() time.Time { return parseDay(p.Week) }
func (p WeekPlan) accepts(d time.Time) bool {
	if day(monday(d)) != p.Week {
		return false
	}
	bit := (d.Weekday() + 6) % 7
	return p.Weekdays == 0 || p.Weekdays&(1<<bit) != 0
}
func (p WeekPlan) validate() error {
	start := p.first()
	if start.IsZero() || p.Week != day(monday(start)) || start.Year() < 1 || start.AddDate(0, 0, 6).Year() > 9999 {
		return errors.New("周计划需要有效的周一日期")
	}
	if strings.TrimSpace(p.Subject) == "" {
		return errors.New("需要选择一个要安排的条目")
	}
	if p.Weekdays&128 != 0 {
		return errors.New("星期需要在周一到周日之间")
	}
	w := p.window()
	if w.title == "" {
		return errors.New("请选择有效的时间偏好")
	}
	if p.Minutes < 1 || p.Minutes > 1440 {
		return errors.New("预计用时请填写 1 到 1440 分钟")
	}
	if p.Minutes > w.until-w.from {
		return errors.New("这个时段容不下计划时长，请改选更长的时段")
	}
	if strings.ContainsRune(p.Note, 0) {
		return errors.New("计划备注中不能包含空字符")
	}
	return nil
}
func (p WeekPlan) summary() string {
	parts := []string{freeDuration(p.Minutes)}
	if label := p.window().title; p.Window != "" {
		parts = append(parts, label)
	}
	switch p.Weekdays {
	case 0, 127:
	case 31:
		parts = append(parts, "工作日")
	case 96:
		parts = append(parts, "周末")
	default:
		var days []string
		for i := range 7 {
			if p.Weekdays&(1<<i) != 0 {
				days = append(days, agendaWeekday(p.first().AddDate(0, 0, i)))
			}
		}
		parts = append(parts, "周"+strings.Join(days, "、"))
	}
	return strings.Join(parts, "  ·  ")
}
func (p WeekPlan) dateLabel() string {
	start := p.first()
	return start.Format("2006.01.02") + "  –  " + start.AddDate(0, 0, 6).Format("01.02")
}
func (f *Field) validateWeekPlans() error {
	seen := map[[2]string]bool{}
	for _, p := range f.WeekPlans {
		if err := p.validate(); err != nil {
			return err
		}
		key := [2]string{p.Week, p.Subject}
		if seen[key] {
			return fmt.Errorf("%s 同一条目有重复的周计划", p.Week)
		}
		seen[key] = true
	}
	return nil
}
func (f *Field) weekPlanIndex(week, subject string) int {
	return slices.IndexFunc(f.WeekPlans, func(p WeekPlan) bool { return p.Week == week && p.Subject == subject })
}
func (f *Field) pendingWeek(date time.Time) []WeekPlan {
	var list []WeekPlan
	start := day(monday(date))
	for _, p := range f.WeekPlans {
		if p.Week != start || f.Bin[p.Subject] != "" {
			continue
		}
		if e := f.entry(p.Subject); canSchedule(e) && e.Status == "" {
			list = append(list, p)
		}
	}
	return list
}
func (f *Field) priorPlans(date time.Time) []WeekPlan {
	var out []WeekPlan
	start := day(monday(date))
	for _, p := range f.WeekPlans {
		if p.Week >= start || f.Bin[p.Subject] != "" {
			continue
		}
		if e := f.entry(p.Subject); canSchedule(e) && e.Status == "" {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(x, y WeekPlan) int { return cmp.Compare(y.Week, x.Week) })
	return out
}
func (f *Field) weekPlanCandidate(before, after WeekPlan) (Field, error) {
	if before == (WeekPlan{}) && after == (WeekPlan{}) {
		return Field{}, errors.New("没有待修改的安排")
	}
	next := f.clone()
	if before != (WeekPlan{}) {
		at := next.weekPlanIndex(before.Week, before.Subject)
		if at < 0 || next.WeekPlans[at] != before {
			return Field{}, errors.New("周计划已变化，请重新打开")
		}
		if after == (WeekPlan{}) {
			next.WeekPlans = slices.Delete(next.WeekPlans, at, at+1)
			return next, nil
		}
		if after.Subject != before.Subject {
			return Field{}, errors.New("要更换条目，请从条目重新添加")
		}
	}
	if err := after.validate(); err != nil {
		return Field{}, err
	}
	e := next.entry(after.Subject)
	if !canSchedule(e) || e.Status != "" || next.Bin[after.Subject] != "" {
		return Field{}, errors.New("目标条目已完成、暂停或移除，请选择仍在进行的内容")
	}
	if i := next.weekPlanIndex(after.Week, after.Subject); i >= 0 && next.WeekPlans[i] != before {
		return Field{}, errors.New("这一周已有它的安排，请直接编辑已有计划")
	}
	if before == (WeekPlan{}) {
		next.WeekPlans = append(next.WeekPlans, after)
	} else {
		next.WeekPlans[next.weekPlanIndex(before.Week, before.Subject)] = after
	}
	return next, nil
}

func (f *Field) weekPlanSlots(p WeekPlan, now time.Time, latest bool) []calendarOpening {
	if p.validate() != nil {
		return nil
	}
	w := p.window()
	q := freeQuery{from: p.first(), through: p.first().AddDate(0, 0, 6), duration: p.Minutes, after: w.from, before: w.until, weekends: true, latest: latest}
	report := f.freeTime(q, now, 0)
	out := make([]calendarOpening, 0, len(report.slots))
	for _, slot := range report.slots {
		if !p.accepts(slot.date) {
			continue
		}
		// Round proposals inward to a quarter hour when possible. Keep the
		// exact minute for shorter gaps, otherwise a viable slot could vanish.
		rounded := slot.available
		if latest {
			begin := slot.proposed.start / 15 * 15
			rounded.end = min(rounded.end, begin+p.Minutes)
		} else {
			rounded.start = (rounded.start + 14) / 15 * 15
		}
		if span, ok := freeProposal(slot.date, rounded, q); ok {
			slot.proposed = span
		}
		out = append(out, slot)
	}
	return out
}

func (p WeekPlan) matchesEvent(d *scheduleEditor) bool {
	if p == (WeekPlan{}) || d.duplicate || d.scope != scheduleCreate || d.subjects == nil || !slices.Contains(d.subjects.selected, p.Subject) {
		return false
	}
	v, err := uiClockValue(d).span()
	if err != nil {
		return false
	}
	return day(monday(v.start.In(time.Local))) == p.Week
}
func uiClockValue(d *scheduleEditor) appointmentClock {
	return appointmentClock{d.start.Peek(), d.end.Peek(), d.zone.Peek(), d.allDay.Peek()}
}
func (f *Field) consumeWeekPlan(p WeekPlan, d *scheduleEditor) error {
	if !p.matchesEvent(d) {
		return nil
	}
	i := f.weekPlanIndex(p.Week, p.Subject)
	if i < 0 || f.WeekPlans[i] != p {
		return errors.New("原周计划已发生变化，请关闭日程重新选择")
	}
	f.WeekPlans = slices.Delete(f.WeekPlans, i, i+1)
	return nil
}

func (a *state) changeWeekPlan(before, after WeekPlan) error {
	next, err := a.field.weekPlanCandidate(before, after)
	if err != nil {
		return err
	}
	if err = a.publishEdit(next); err != nil {
		return err
	}
	m := a.agenda
	if before != (WeekPlan{}) && m.placement == before || after.Subject == m.intent {
		m.intent = ""
		m.placement = WeekPlan{}
	}
	m.refresh()
	return nil
}
