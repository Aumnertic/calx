package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type weekPlanSheet struct {
	original                       WeekPlan
	subject                        string
	week                           *ui.Signal[time.Time]
	minutes, note, window, problem *ui.Signal[string]
	days                           *ui.Signal[uint8]
	latest, confirm                *ui.Signal[bool]
}

func makePlanSheet(before WeekPlan, subject string, week time.Time) *weekPlanSheet {
	p := before
	if p == (WeekPlan{}) {
		p = WeekPlan{Subject: subject, Week: day(monday(week)), Minutes: 60}
	}
	return &weekPlanSheet{
		original: before, subject: p.Subject, week: ui.NewSignal(p.first()),
		minutes: ui.NewSignal(strconv.Itoa(p.Minutes)), window: ui.NewSignal(p.Window),
		note: ui.NewSignal(p.Note), days: ui.NewSignal(p.Weekdays),
		latest: ui.NewSignal(false), confirm: ui.NewSignal(false), problem: ui.NewSignal(""),
	}
}
func (s *weekPlanSheet) read() WeekPlan {
	n, _ := strconv.Atoi(strings.TrimSpace(s.minutes.Get()))
	return WeekPlan{Week: day(s.week.Get()), Subject: s.subject, Minutes: n, Window: s.window.Get(), Weekdays: s.days.Get(), Note: s.note.Get()}
}
func (a *state) openWeekPlan(id string) {
	m := a.agenda
	if !canSchedule(a.field.entry(id)) || a.field.Bin[id] != "" {
		return
	}
	var original WeekPlan
	if i := a.field.weekPlanIndex(day(monday(m.date)), id); i >= 0 {
		original = a.field.WeekPlans[i]
	}
	a.editWeekPlan(original, id)
}
func (a *state) editWeekPlan(p WeekPlan, id string) {
	m := a.agenda
	m.planSheet = makePlanSheet(p, id, m.date)
	m.panel.Set("planWeek")
}

func (a *state) saveWeekPlan(remove bool) {
	m := a.agenda
	form := m.planSheet
	if form == nil {
		return
	}
	after := ui.Untrack(form.read)
	if remove {
		after = WeekPlan{}
	}
	if err := a.changeWeekPlan(form.original, after); err != nil {
		form.problem.Set(err.Error())
		return
	}
	m.panel.Set("")
	m.planSheet = nil
	if !remove {
		offset := civilDays(monday(m.date), m.date)
		m.choose(after.first().AddDate(0, 0, offset))
		m.switchView("week")
	}
}

func (a *state) weekPlanSettings() {
	m := a.agenda
	p := m.planSheet
	if p == nil {
		return
	}
	e := a.field.entry(p.subject)
	if e == nil {
		agendaSub("找不到这项安排的原条目。")
		return
	}
	ui.Text(e.Title).Style(s.Width(s.Fill), s.FontSize(21), s.LineHeight(1.35), s.TextColor(ink), s.FontWeight(s.Semibold))
	ui.DynamicOn(p.week.Get, func(start time.Time) {
		agendaRow(func() {
			agendaAction("周计划往前一周", "left", "", func() { p.week.Set(start.AddDate(0, 0, -7)) })
			_, num := start.ISOWeek()
			agendaLine(fmt.Sprintf("第 %d 周   %s – %s", num, start.Format("01.02"), start.AddDate(0, 0, 6).Format("01.02")), 14, body, s.Medium)
			agendaAction("周计划往后一周", "right", "", func() { p.week.Set(start.AddDate(0, 0, 7)) })
			if start != monday(a.today) {
				agendaAction("周计划回到本周", "", "本周", func() { p.week.Set(monday(a.today)) })
			}
		})
	})
	agendaSub("保留这周想做的事和大致用时，过后再挑合适的日期。")
	settingsRule()
	agendaRow(func() {
		agendaLine("预计", 13, body, s.Regular)
		ui.TextInput(p.minutes).Label("周计划分钟数").Style(textField(), s.Width(71))
		agendaLine("分钟", 13, gray, s.Regular)
		settingsSpacer()
		ui.DynamicOn(p.minutes.Get, func(raw string) {
			n, err := strconv.Atoi(raw)
			if err == nil && n >= 1 && n <= 1440 {
				agendaLine(freeDuration(n), 13, todayInk, s.Medium)
			}
		})
	})
	agendaRow(func() {
		for _, n := range []int{30, 60, 90, 120, 180, 210, 240} {
			minutes := strconv.Itoa(n)
			planChoice("预计 "+minutes+" 分钟", minutes, func() bool { return p.minutes.Get() == minutes }, func() { p.minutes.Set(minutes) })
		}
	})
	agendaLine("偏好的时段", 13, body, s.Medium)
	agendaRow(func() {
		for _, w := range planWindows {
			planChoice("时段 "+w.title, w.title, func() bool { return w.value == p.window.Get() }, func() { p.window.Set(w.value) })
		}
	})
	ui.DynamicOn(p.window.Get, func(v string) {
		if v != "" {
			w := WeekPlan{Window: v}.window()
			agendaLine(agendaClock(w.from)+"  –  "+agendaClock(w.until), 12, gray, s.Regular)
		}
	})
	agendaRow(func() {
		agendaLine("方便的日期", 13, body, s.Medium)
		settingsSpacer()
		for _, preset := range []struct {
			name string
			mask uint8
		}{{"每天", 0}, {"周一至五", 31}, {"周末", 96}} {
			agendaAction("方便的日期 · "+preset.name, "", preset.name, func() { p.days.Set(preset.mask) })
		}
	})
	agendaRow(func() {
		for i, wd := range []string{"一", "二", "三", "四", "五", "六", "日"} {
			bit := uint8(1 << i)
			planChoice("周计划偏好周"+wd, wd, func() bool { return p.days.Get() == 0 || p.days.Get()&bit != 0 }, func() {
				mask := p.days.Peek()
				if mask == 0 {
					mask = 127
				}
				mask ^= bit
				if mask == 127 {
					mask = 0
				}
				p.days.Set(mask)
			})
		}
	})
	ui.TextInput(p.note).Placeholder("给这项安排留一句话").Label("周计划备注").Style(textField())
	ui.Dynamic(func() {
		value := p.read()
		issue := ""
		if err := value.validate(); err != nil {
			issue = err.Error()
		}
		if msg := p.problem.Get(); msg != "" {
			issue = msg
		}
		if issue != "" {
			ui.Text(issue).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(colors["orange"]), s.LineHeight(1.4))
		} else {
			slots := a.field.weekPlanSlots(value, a.freeReference(), false)
			if len(slots) == 0 {
				agendaSub("按已有日程暂时找不到符合偏好的空档。可以先保留在这周。")
			} else {
				days := map[time.Time]bool{}
				for _, slot := range slots {
					days[slot.date] = true
				}
				agendaSub(fmt.Sprintf("目前有 %d 天能放下这段时间，保存计划不会占用日历。", len(days)))
			}
		}
	})
	ui.Watch(p.read, func(current, previous WeekPlan) {
		if current != previous {
			p.problem.Set("")
			p.confirm.Set(false)
		}
	})
	ui.DynamicOn(p.confirm.Get, func(confirm bool) {
		agendaRow(func() {
			if confirm {
				agendaLine("移除后原条目仍会保留。", 13, body, s.Medium)
				settingsSpacer()
				agendaAction("保留周计划", "", "保留", func() { p.confirm.Set(false) })
				agendaAction("确认移除周计划", "", "移除", func() { a.saveWeekPlan(true) })
				return
			}
			if p.original != (WeekPlan{}) {
				agendaAction("移除周计划", "x", "移除", func() { p.confirm.Set(true) })
			}
			settingsSpacer()
			agendaPrimary("保存周计划", "save", "保存周计划", func() { a.saveWeekPlan(false) })
		})
	})
}

func planChoice(label, text string, on func() bool, selectValue func()) {
	ui.ButtonBase().Label(label).Selected(on).KeepFocus().OnClick(selectValue).
		Style(s.Height(32), s.MinWidth(32), s.Padding(0, 7), s.Radius(7), s.Background(insetColor), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer), s.Checked(s.Background(paper.Mix(todayInk, .17)))).
		Children(func() {
			ui.DynamicOn(on, func(active bool) {
				fg := body
				if active {
					fg = calendarAccentText()
				}
				agendaLine(text, 13, fg, s.Medium)
			})
		})
}

func (a *state) weekPlanLink(p WeekPlan, compact bool) {
	e := a.field.entry(p.Subject)
	if e == nil {
		return
	}
	ui.ButtonBase().Label("安排周计划 "+e.Title).KeepFocus().OnClick(func() { a.showPlanSlots(p) }).
		Style(s.Width(s.Fill), s.Gap(10), s.Padding(8, 6), s.NoShrink(true), s.Cursor(s.CursorPointer), s.Justify(s.Start), s.Radius(8), s.Hover(s.Background(white))).Children(func() {
		settingsIcon(e.Kind, 16, todayInk)
		ui.Column().Style(agendaGrow(), s.Gap(4)).Children(func() {
			agendaLine(e.Title, 14, ink, s.Medium).Style(s.Width(s.Fill))
			agendaLine(p.summary(), 12, gray, s.Regular).Style(s.Width(s.Fill))
			if !compact && p.Note != "" {
				agendaLine(p.Note, 12.5, body, s.Regular).Style(s.Width(s.Fill))
			}
		})
		settingsIcon("right", 14, gray)
	})
}
func (a *state) weekPlanSidebar() {
	m := a.agenda
	rows := a.field.pendingWeek(m.date)
	prior := a.field.priorPlans(m.date)
	if len(rows) == 0 && len(prior) == 0 {
		return
	}
	agendaRow(func() {
		agendaLine("这周待安排", 13, todayInk, s.Medium)
		settingsSpacer()
		agendaAction("浏览周计划", "list", "全部", func() { m.panel.Set("plans") })
	})
	if len(rows) > 0 {
		for _, plan := range rows[:min(2, len(rows))] {
			a.weekPlanLink(plan, true)
		}
	} else {
		agendaAction("查看前几周的安排", "history", fmt.Sprintf("前面几周还有 %d 项", len(prior)), func() { m.panel.Set("plans") })
	}
}
func (a *state) weekPlansPanel() {
	m := a.agenda
	items := a.field.pendingWeek(m.date)
	prior := a.field.priorPlans(m.date)
	start := monday(m.date)
	agendaLine(start.Format("2006.01.02")+"  –  "+start.AddDate(0, 0, 6).Format("01.02"), 15, todayInk, s.Medium)
	if len(items) == 0 {
		agendaSub("这周暂无待安排的条目。选好条目后，可以先记大致时长。")
	}
	for _, p := range items {
		a.weekPlanLink(p, false)
	}
	agendaAction("给这一周添加条目", "plus", "添加条目", func() { m.panel.Set("intent") })
	if len(prior) > 0 {
		settingsRule()
		agendaLine("前面几周留下的安排", 13, gray, s.Medium)
		page := ui.NewSignal(0)
		ui.DynamicOn(page.Get, func(n int) {
			start := n * 6
			for _, plan := range prior[start:min(len(prior), start+6)] {
				agendaLine(plan.dateLabel(), 11, gray, s.Regular)
				a.weekPlanLink(plan, false)
			}
			if len(prior) > 6 {
				calendarSubjectPages(page, len(prior), 6)
			}
		})
	}
}
func (a *state) showPlanSlots(p WeekPlan) {
	m := a.agenda
	m.planSheet = makePlanSheet(p, p.Subject, p.first())
	m.panel.Set("planSlots")
}
func (a *state) weekPlanOptions() {
	m := a.agenda
	form := m.planSheet
	if form == nil {
		return
	}
	p := form.original
	e := a.field.entry(p.Subject)
	if e == nil || !slices.Contains(a.field.WeekPlans, p) {
		agendaSub("这项周计划已变更，请重新打开。")
		return
	}
	agendaRow(func() {
		agendaLine(e.Title, 18, ink, s.Semibold).Style(agendaGrow())
		agendaAction("编辑周计划", "square-pen", "编辑", func() { a.editWeekPlan(p, p.Subject) })
	})
	agendaSub(p.dateLabel() + "\n" + p.summary())
	if p.Note != "" {
		agendaSub(p.Note)
	}
	agendaRow(func() {
		agendaAction("手动安排周计划", "calendar-days", "手动安排", func() {
			anchor := p.first()
			if day(monday(m.today)) == p.Week {
				anchor = m.today
			}
			m.choose(anchor)
			m.switchView("week")
			a.selectCalendarSubject(p.Subject)
			m.placement = p
			m.refresh()
		})
		label := "移到下一周"
		to := p.first().AddDate(0, 0, 7)
		if monday(m.date).After(p.first()) {
			label = "移到选中周"
			to = monday(m.date)
		}
		agendaAction(label, "right", label, func() {
			after := p
			after.Week = day(to)
			if err := a.changeWeekPlan(p, after); err != nil {
				form.problem.Set(err.Error())
				return
			}
			m.choose(to)
			m.panel.Set("")
		})
	})
	settingsRule()
	ui.Dynamic(func() {
		if text := form.problem.Get(); text != "" {
			agendaSub(text)
		}
	})
	agendaRow(func() {
		agendaLine("建议空档", 14, body, s.Medium)
		settingsSpacer()
		planChoice("靠前安排", "靠前", func() bool { return !form.latest.Get() }, func() { form.latest.Set(false) })
		planChoice("靠后安排", "靠后", form.latest.Get, func() { form.latest.Set(true) })
	})
	ui.DynamicOn(form.latest.Get, func(latest bool) {
		slots := a.field.weekPlanSlots(p, a.freeReference(), latest)
		if len(slots) == 0 {
			agendaSub("这一周暂时找不到合适的时段。可以调整偏好，或选另一周。")
			return
		}
		page := ui.NewSignal(0)
		ui.DynamicOn(page.Get, func(n int) {
			i := n * 7
			for _, slot := range slots[i:min(i+7, len(slots))] {
				date := slot.date
				ui.ButtonBase().Label(slot.label()).KeepFocus().Style(s.Width(s.Fill), s.Height(36), s.Gap(10), s.Padding(0, 7), s.Radius(6), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer)).
					OnClick(func() {
						wasIntent, wasPlacement := m.intent, m.placement
						m.intent, m.placement = p.Subject, p
						if err := a.openFreeTime(slot); err != nil {
							m.intent, m.placement = wasIntent, wasPlacement
							form.problem.Set(err.Error())
						}
					}).Children(func() {
					agendaLine(date.Format("1/2")+"  周"+agendaWeekday(date), 13, body, s.Medium)
					settingsSpacer()
					agendaLine(agendaClock(slot.proposed.start)+" – "+agendaClock(slot.proposed.end), 13, todayInk, s.Medium)
					settingsIcon("right", 14, gray)
				})
			}
			if len(slots) > 7 {
				calendarSubjectPages(page, len(slots), 7)
			}
		})
	})
	agendaSub("按当前日程推算。点选后可以编辑，保存具体日程时才会移出本周待安排。")
}
