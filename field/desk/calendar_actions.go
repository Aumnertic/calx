package main

import (
	"errors"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// All calendar edits share the field's history. Changing views and filters
// never creates a history item. Invalidate the derived agenda after undo,
// even if the previous selection was removed or moved to another calendar.
func (a *state) calendarRestore(back bool) {
	m := a.agenda
	if m == nil || a.modal.Peek() != "agenda" {
		return
	}
	depth := len(a.undo)
	m.panel.Set("")
	a.restore(back)
	if depth == len(a.undo) {
		if a.readErr != "" {
			m.notice.Set(a.readErr)
		}
		return
	}
	if m.placement != (WeekPlan{}) && !slices.Contains(a.field.WeekPlans, m.placement) {
		m.placement = WeekPlan{}
	}
	if !canSchedule(a.field.entry(m.intent)) || a.field.Bin[m.intent] != "" {
		m.intent = ""
	}
	m.reload(&a.field)
	m.refresh()
	if back {
		m.notice.Set("已撤销上次修改")
	} else {
		m.notice.Set("已重做上次修改")
	}
}

func (m *agendaState) calendarNotice() {
	ui.DynamicOn(m.notice.Get, func(message string) {
		if message == "" {
			return
		}
		ui.Row().Style(s.Position(s.Absolute), s.Bottom(20), s.AlignSelf(s.Center), s.MaxWidth(s.Percent(89)), s.Padding(5, 10, 5, 14),
			s.Gap(8), s.Align(s.Center), s.Radius(11), s.BorderWidth(1), s.BorderColor(border), s.Background(insetColor)).
			Children(func() {
				ui.Text(message).Style(s.FontSize(13), s.TextColor(body), s.MaxLines(3), s.LineHeight(1.4))
				agendaAction("关闭日历提示", "x", "", func() { m.notice.Set("") })
			})
		ui.OnCleanup(ui.Current().After(3*time.Second, func() { m.notice.Set("") }))
	})
}

func (a *state) calendarOverflow() {
	m := a.agenda
	action := func(label, icon, stringHint string, run func()) ui.Element {
		return ui.ButtonBase().Label(label).KeepFocus().OnClick(run).
			Style(s.Width(s.Fill), s.NoShrink(true), s.MinHeight(37), s.Radius(7), s.Padding(7, 9), s.Align(s.Center), s.Justify(s.Start), s.Gap(10), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).
			Children(func() {
				settingsIcon(icon, 15, body)
				agendaLine(label, 14, ink, s.Medium).Style(agendaGrow())
				if stringHint != "" {
					agendaLine(stringHint, 12, gray, s.Regular)
				}
			})
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.NoShrink(true)).Children(func() {
		action("本周待安排", "clock", "P", func() { m.panel.Set("plans") })
		action("安排条目", "link", "", func() { m.panel.Set("intent") })
		action("搜索日历", "search", ui.ShortcutText(ui.Cmd, ui.KeyF), func() { m.panel.Set("calendarSearch") })
		action("日程提醒", "bell", "R", a.openReminders)
		action("多时区对照", "clock", "Z", a.openTimeZones)
		action("管理日历", "calendar-days", "C", a.openCalendars)
		action("日历文件", "files", "I", a.openICalendar)
		settingsRule()
		action("查看本周回顾", "notebook-pen", "", a.agendaWeek)
		action("回顾所选周期", "history", "", func() { m.panel.Set(""); a.openCalendarReview(m.view, m.date) })
		action("日历快捷键", "command", "?", func() { m.panel.Set("help") })
	})
	settingsRule()
	agendaRow(func() {
		agendaAction("撤销日历修改", "undo", "撤销", func() { a.calendarRestore(true) }).Disabled(len(a.undo) == 0)
		agendaAction("重做日历修改", "redo", "重做", func() { a.calendarRestore(false) }).Disabled(len(a.redo) == 0)
		settingsSpacer()
		agendaAction("日历偏好", "settings", "设置", func() {
			m.panel.Set("")
			m.returning = true
			a.openSettings()
			a.openPreferenceTab("calendar")
		})
	})
}

func (a *state) calendarEventOptions(it agendaItem) {
	if it.kind != agendaEvent {
		return
	}
	m := a.agenda
	agendaRow(func() {
		agendaAction("复制为单次日程", "copy", "复制一份", func() { a.duplicateOccurrence(it) })
		label := "移至回收站"
		if a.field.Schedules[it.id].Rule.Frequency != "" {
			label = "移除整个系列"
		}
		agendaAction(label, "archive", label, func() { m.panel.Set("deleteEvent") })
	})
}

func (f *Field) copyOccurrence(it agendaItem) (*scheduleEditor, error) {
	e := f.entry(it.id)
	if e == nil || f.Bin[it.id] != "" || it.kind != agendaEvent || e.Kind != "event" {
		return nil, errors.New("日程已变更，请重新打开")
	}
	spec := f.Schedules[it.id]
	start, end := e.At, spec.End
	if it.event != nil {
		start = scheduleStamp(it.event.start, it.event.allDay)
		end = scheduleStamp(it.event.end, it.event.allDay)
	}
	d := newScheduleEditor(f, scheduleCreate, agendaItem{}, start)
	d.title.Set(it.title(f))
	d.note.Set(it.note(f))
	d.owner.Set(localCalendarID(spec.Calendar))
	d.end.Set(scheduleClockText(end))
	d.location.Set(spec.Location)
	d.zone.Set(spec.Zone)
	d.remind.Set(spec.reminderText())
	for _, id := range f.scheduleSubjects(it.id) {
		d.subjects.toggle(id)
	}
	// A local duplicate is not a sync update. Its source, UID, recurrence
	// exceptions and invitation state must not follow the original.
	d.initial = ui.Untrack(d.read)
	return d, nil
}

func (a *state) duplicateOccurrence(it agendaItem) {
	d, err := a.field.copyOccurrence(it)
	if err != nil {
		a.agenda.notice.Set(err.Error())
		return
	}
	d.duplicate = true
	a.openSchedule(d)
}

func (a *state) deleteEventDialog() {
	m := a.agenda
	it := m.selected
	e := a.field.entry(it.id)
	if e == nil || it.kind != agendaEvent || e.Kind != "event" || a.field.Bin[it.id] != "" {
		agendaSub("日程已移除。")
		return
	}
	original := syncFingerprint(a.field)
	series := a.field.Schedules[it.id].Rule.Frequency != ""
	ui.Text(e.Title).Style(s.Width(s.Fill), s.FontSize(18), s.LineHeight(1.45), s.TextColor(ink), s.FontWeight(s.Semibold))
	if series {
		agendaSub("整个系列会从日历移除，包括过去和未来的日期以及单次改动。只取消这一次可以选择「跳过这一次」。")
	} else {
		agendaSub("这条日程会从日历移除，相关的活动和项目会保留。")
	}
	agendaSub("保留在本地回收站，可撤销或还原。外部日历不会更改。")
	if series {
		agendaAction("改为跳过这一次", "x", "只跳过这一次", func() { m.panel.Set("skip") })
	}
	warning := ui.NewSignal("")
	ui.DynamicOn(warning.Get, func(v string) {
		if v != "" {
			ui.Text(v).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(todayInk))
		}
	})
	agendaRow(func() {
		agendaAction("保留日程", "", "保留", func() {
			if m.inspecting && m.sideShown {
				m.panel.Set("")
			} else {
				m.panel.Set("entry")
			}
		})
		settingsSpacer()
		agendaAction("确认移至回收站", "archive", "移至回收站", func() {
			if a.field.Bin[it.id] != "" || syncFingerprint(a.field) != original {
				warning.Set("日程已经变化，请重新打开。")
				return
			}
			next := a.field.clone()
			if next.Bin == nil {
				next.Bin = map[string]string{}
			}
			next.Bin[it.id] = time.Now().Format(time.RFC3339)
			next.Tray = slices.DeleteFunc(next.Tray, func(id string) bool { return id == it.id })
			if err := a.publishEdit(next); err != nil {
				warning.Set(err.Error())
				return
			}
			m.reload(&a.field)
			m.refresh()
			m.notice.Set("已移至回收站   " + ui.ShortcutText(ui.Cmd, ui.KeyZ) + " 撤销")
		}).Style(s.Background(whiteTint(colors["orange"], .14)))
	})
}
