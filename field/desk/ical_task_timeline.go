package main

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type taskCalendarDraft struct {
	id, guard                                      string
	title, owner, zone, start, due, location, lead *ui.Signal[string]
	done, byDue, details                           *ui.Signal[bool]
	date                                           *ui.Signal[time.Time]
	warning                                        *ui.Signal[string]
}

func calendarTaskSignature(e Entry, s Schedule) string { return syncFingerprint([]any{e, s}) }

func newTaskCalendarDraft(e Entry, s Schedule, at time.Time) *taskCalendarDraft {
	spec := (icalRecord{event: e, spec: s}).taskSpec()
	t := spec.Task
	if due := parseDay(t.Due); !due.IsZero() {
		at = due
	}
	return &taskCalendarDraft{
		id: e.ID, guard: calendarTaskSignature(e, s),
		title: ui.NewSignal(e.Title), owner: ui.NewSignal(localCalendarID(spec.Calendar)), zone: ui.NewSignal(spec.Zone),
		start: ui.NewSignal(scheduleClockText(t.Start)), due: ui.NewSignal(scheduleClockText(t.Due)), location: ui.NewSignal(spec.Location),
		lead: ui.NewSignal(spec.reminderText()), done: ui.NewSignal(e.Status == "done"),
		byDue:   ui.NewSignal(t.DueAlarm || spec.Reminder == nil && (t.Due != "" || t.Start == "")),
		details: ui.NewSignal(false), date: ui.NewSignal(at), warning: ui.NewSignal(""),
	}
}

func (d *taskCalendarDraft) values() calendarTaskInput {
	return calendarTaskInput{owner: d.owner.Get(), zone: d.zone.Get(), start: d.start.Get(), due: d.due.Get(), location: d.location.Get(), lead: d.lead.Get(), byDue: d.byDue.Get(), done: d.done.Get()}
}

func (d *taskCalendarDraft) moveDate(date time.Time) {
	if date.Year() < 1 || date.Year() > 9999 {
		return
	}
	raw := strings.TrimSpace(d.due.Peek())
	if current := parseDay(raw); !current.IsZero() && len(raw) >= 10 {
		shift := civilDays(current, date)
		if start := strings.TrimSpace(d.start.Peek()); len(start) >= 10 {
			if prior := parseDay(start); !prior.IsZero() {
				next := prior.AddDate(0, 0, shift)
				if next.Year() < 1 || next.Year() > 9999 {
					d.warning.Set("开始日期会超出范围")
					return
				}
				d.start.Set(day(next) + start[10:])
			}
		}
		d.due.Set(day(date) + raw[10:])
	} else {
		d.due.Set(day(date))
	}
	d.date.Set(date)
}

func (d *taskCalendarDraft) pickTime(from, to int) {
	date := parseDay(d.due.Peek())
	if date.IsZero() {
		date = d.date.Peek()
	}
	if from != to {
		d.start.Set(freeStamp(date, from))
	}
	d.due.Set(freeStamp(date, to))
}

func (d *taskCalendarDraft) selection() (int, int) {
	due, end, ok := agendaTime(d.due.Get())
	if !ok || end < 0 {
		return -1, -1
	}
	first, begin, has := agendaTime(d.start.Get())
	if !has || begin < 0 {
		return end, end
	}
	if !due.Equal(first) {
		if end == 0 && civilDays(first, due) == 1 {
			return begin, 1440
		}
		return end, end
	}
	return begin, end
}

// The main grid uses device time. The smaller strip in this editor uses
// the task's own wall clock. Both gestures must point to the same instant.
func (d *taskCalendarDraft) applyLocalRange(r calendarRange) {
	d.warning.Set("")
	if r.from < 0 {
		d.date.Set(r.last)
		d.start.Set("")
		if r.first != r.last {
			d.start.Set(day(r.first))
		}
		d.due.Set(day(r.last))
		return
	}
	zone, err := scheduleZone(strings.TrimSpace(d.zone.Peek()))
	if err != nil {
		d.warning.Set(err.Error())
		return
	}
	convert := func(minute int) (string, error) {
		at, err := scheduleParse(freeStamp(r.first, minute), time.Local)
		if err != nil {
			return "", err
		}
		text := scheduleClockText(scheduleStamp(at.In(zone), false))
		check, err := scheduleParse(text, zone)
		if err != nil || !check.Equal(at) {
			return "", errors.New("夏令时切换导致时刻有歧义，请先将待办时区改为 UTC")
		}
		return text, nil
	}
	begin, err := convert(r.from)
	if err != nil {
		d.warning.Set(err.Error())
		return
	}
	end, err := convert(r.until)
	if err != nil {
		d.warning.Set(err.Error())
		return
	}
	if r.from != r.until {
		d.start.Set(begin)
	}
	d.due.Set(end)
	d.date.Set(parseDay(end))
}

// Reuse a single row for direct editing and keyboard access. The name and
// value remain distinct accessibility nodes, even on narrow displays.
func taskLine(label, caption, hint string, value *ui.Signal[string], commit func()) {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(9)).Children(func() {
		agendaLine(caption, 12.5, gray, s.Medium).Style(s.Width(48))
		ui.TextInputBase(value).Placeholder(hint).OnSubmit(commit).Label(label).
			Style(agendaGrow(), s.Height(33), s.Padding(5, 7), s.TextColor(ink), s.FontSize(14), s.Background(paper), s.Radius(7))
	})
}

func (d *taskCalendarDraft) weekStrip(today time.Time) {
	ui.DynamicOn(d.date.Get, func(date time.Time) {
		week := monday(date)
		agendaRow(func() {
			agendaAction("待办前一周", "left", "", func() { d.date.Set(week.AddDate(0, 0, -7)) }).Disabled(week.Year() <= 1)
			agendaLine(date.Format("2006 年 1 月"), 13, body, s.Medium)
			agendaAction("待办后一周", "right", "", func() { d.date.Set(week.AddDate(0, 0, 7)) }).Disabled(week.AddDate(0, 0, 7).Year() > 9999)
			settingsSpacer()
			agendaAction("待办今天截止", "", "今天", func() { d.moveDate(today) })
			agendaAction("待办明天截止", "", "明天", func() { d.moveDate(today.AddDate(0, 0, 1)) })
		})
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4)).Children(func() {
			for i := 0; i < 7; i++ {
				t := week.AddDate(0, 0, i)
				if t.Year() > 9999 {
					continue
				}
				on := func() bool { return parseDay(d.due.Get()) == t }
				tone := body
				if t.Equal(today) {
					tone = calendarAccentText()
				}
				ui.ButtonBase().Label("待办截止在 "+day(t)).Role(ui.RoleRadio).Checked(on).KeepFocus().
					OnClick(func() { d.moveDate(t) }).
					Style(agendaGrow(), s.Padding(6, 0), s.Radius(7), s.Cursor(s.CursorPointer), s.Hover(s.Background(white)), s.Checked(s.Background(whiteTint(violet, .18)))).
					Children(func() {
						ui.Column().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
							agendaLine(agendaWeekday(t), 12, gray, s.Regular)
							agendaLine(t.Format("02"), 16, tone, s.Medium)
						})
					})
			}
		})
	})
}

func (d *taskCalendarDraft) alertChips() {
	agendaRow(func() {
		for _, item := range []struct{ label, minutes string }{{"关闭", ""}, {"准点", "0"}, {"15 分", "15"}, {"1 小时", "60"}, {"1 天", "1440"}} {
			templateChoice(item.label, func() bool {
				if item.minutes == "" {
					return strings.TrimSpace(d.lead.Get()) == ""
				}
				var spec Schedule
				if spec.readReminderText(d.lead.Get()) != nil {
					return false
				}
				for _, lead := range spec.reminderOffsets() {
					if strconv.Itoa(lead) == item.minutes {
						return true
					}
				}
				return false
			}, func() {
				if item.minutes == "" {
					d.lead.Set("")
					return
				}
				var spec Schedule
				if err := spec.readReminderText(d.lead.Peek()); err != nil {
					d.warning.Set(err.Error())
					return
				}
				minutes, _ := strconv.Atoi(item.minutes)
				var next []int
				found := false
				for _, lead := range spec.reminderOffsets() {
					if lead == minutes {
						found = true
					} else {
						next = append(next, lead)
					}
				}
				if !found {
					next = append(next, minutes)
				}
				if err := spec.setOffsets(next); err != nil {
					d.warning.Set(err.Error())
					return
				}
				d.lead.Set(spec.reminderText())
			}, true)
		}
	})
}

func (d *taskCalendarDraft) candidate(f *Field) (Field, error) {
	e := f.entry(d.id)
	if e == nil || f.Bin[d.id] != "" || calendarTaskSignature(*e, f.Schedules[d.id]) != d.guard {
		return Field{}, errors.New("待办已变化，请重新打开后编辑")
	}
	if strings.TrimSpace(d.title.Peek()) == "" {
		return Field{}, errors.New("请给待办留下标题")
	}
	next := f.clone()
	if err := ui.Untrack(d.values).apply(&next, d.id); err != nil {
		return Field{}, err
	}
	next.entry(d.id).Title = d.title.Peek()
	return next, nil
}

func (a *state) calendarTaskEditor() {
	m := a.agenda
	e := a.field.entry(m.taskID)
	if e == nil || e.Kind != "todo" {
		agendaSub("这条待办已不存在。")
		return
	}
	d := m.taskDraft
	if d == nil || d.id != e.ID {
		d = newTaskCalendarDraft(*e, a.field.Schedules[e.ID], m.date)
		m.taskDraft = d
	}
	save := func() {
		next, err := d.candidate(&a.field)
		if err == nil {
			err = a.publishEdit(next)
		}
		if err != nil {
			d.warning.Set(err.Error())
			return
		}
		m.taskDraft = nil
		m.reload(&a.field)
		if updated := a.field.entry(d.id); updated != nil && updated.Due != "" && updated.Due != e.Due {
			m.choose(parseDay(updated.Due))
		}
		m.refresh()
		m.notice.Set("待办已更新")
	}
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.TextInputBase(d.title).Placeholder("写下待办名称").OnSubmit(save).Label("待办标题").
			Style(agendaGrow(), s.Padding(5, 0), s.Height(38), s.FontSize(19), s.FontWeight(s.Semibold), s.TextColor(ink), s.Background(page))
		agendaPrimary("保存待办日历", "check", "保存", save)
	})
	a.field.calendarChoices(d.owner)
	d.weekStrip(m.today)
	taskLine("待办截止", "截止", "选择一天或输入日期和时间", d.due, save)
	taskLine("待办开始", "开始", "拖过时间轴设置起止", d.start, save)
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4)).Children(func() {
		calendarClockStrip("待办时间轴", d.selection, d.pickTime)
	})
	agendaRow(func() {
		agendaAction("待办仅保留日期", "", "只留日期", func() {
			for _, v := range []*ui.Signal[string]{d.start, d.due} {
				if date := parseDay(v.Peek()); !date.IsZero() {
					v.Set(day(date))
				}
			}
		})
		agendaAction("清空待办截止", "", "清空截止", func() {
			d.due.Set("")
			if d.byDue.Peek() {
				d.lead.Set("")
			}
		})
		settingsSpacer()
		scheduleToggle("待办已完成", d.done.Get, func() { d.done.Set(!d.done.Peek()) })
	})
	settingsRule()
	taskLine("提前提醒分钟", "提前", "分钟，多个用逗号分隔", d.lead, save)
	d.alertChips()
	agendaRow(func() {
		templateChoice("按截止提醒", d.byDue.Get, func() { d.byDue.Set(true) }, true)
		templateChoice("按开始提醒", func() bool { return !d.byDue.Get() }, func() { d.byDue.Set(false) }, true)
		settingsSpacer()
		agendaAction("待办时区和地点", "", cmp.Or(shortAgendaText(d.zone.Peek(), 15), "时区与地点"), func() { d.details.Set(!d.details.Peek()) })
	})
	ui.Show(d.details.Get, func() {
		taskLine("待办时区", "时区", "留空跟随设备", d.zone, save)
		taskLine("待办地点", "地点", "选填", d.location, save)
	})
	ui.Dynamic(func() {
		input := d.values()
		// Validate only this record during typing. Full workspace validation
		// is deferred until save, as with ordinary entry and schedule edits.
		probe := Field{Schedules: map[string]Schedule{d.id: a.field.Schedules[d.id]}}
		probe.Board.Entries = []Entry{*e}
		if err := input.apply(&probe, d.id); err != nil {
			zoneNotice(err.Error())
			return
		}
		spec := probe.Schedules[d.id]
		if spec.Reminder != nil && !input.done {
			at, _ := spec.anchorTask()
			first := at.Add(-time.Duration(*spec.Reminder) * time.Minute).In(time.Local)
			agendaSub(fmt.Sprintf("本地首次提醒  ·  %s  ·  共 %d 次", first.Format("01.02 15:04"), len(spec.ExtraReminders)+1))
		} else if input.done {
			agendaSub("完成后停止提醒。")
		} else if date, err := spec.taskInstant(spec.Task.Due); err == nil && !date.IsZero() {
			agendaSub("本地截止  ·  " + scheduleClockText(scheduleStamp(date.In(time.Local), len(spec.Task.Due) == 10)))
		} else {
			agendaSub("点时间轴设置截止，拖动同时设置开始和截止。")
		}
	})
	ui.Show(func() bool { return d.warning.Get() != "" }, func() { ui.Text(d.warning).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(colors["orange"])) })
}
