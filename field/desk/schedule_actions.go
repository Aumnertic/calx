package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *state) scheduleActions(it agendaItem) {
	m := a.agenda
	spec := a.field.Schedules[it.id]
	if spec.Class != "" {
		agendaSub("公开范围标注  ·  " + (icalRecord{spec: spec}).detail("class"))
	}
	if spec.Location != "" {
		agendaSub("地点  ·  " + spec.Location)
	}
	edit := func(scope scheduleScope) { a.openSchedule(newScheduleEditor(&a.field, scope, it, "")) }
	if hit := it.event; hit != nil {
		text := scheduleClockText(scheduleStamp(hit.start, hit.allDay))
		if !hit.end.IsZero() {
			text += "  –  " + scheduleClockText(scheduleStamp(hit.end, hit.allDay))
			if hit.allDay {
				text += " 前"
			}
		}
		if spec.Zone != "" && !hit.allDay {
			text += "  ·  " + spec.Zone
		}
		agendaSub(text)
		if spec.Reminder != nil {
			agendaSub("开始前 " + spec.reminderText() + " 分钟在 calx 内提醒")
		}
	}
	if spec.Rule.Frequency != "" {
		agendaSub(scheduleSummary(spec) + "  ·  单次编辑只更改选中的日程。写作和关系作用于整个系列。")
		agendaRow(func() {
			agendaPrimary("仅修改这一次", "edit", "这一次", func() { edit(scheduleOne) })
			agendaAction("修改此次及以后", "arrow-right", "此次及以后", func() { edit(scheduleFollowing) })
			agendaAction("编辑整个系列", "calendar-range", "整个系列", func() { edit(scheduleSeries) })
		})
		agendaRow(func() {
			agendaAction("跳过这一次", "x", "跳过这一次", func() { m.panel.Set("skip") })
			if it.event != nil && it.event.change.At != "" {
				agendaAction("恢复原计划", "rotate-ccw", "恢复原计划", func() { m.panel.Set("reset") })
			}
		})
	} else {
		agendaRow(func() {
			agendaPrimary("编辑日程", "file-pen-line", "编辑日程", func() { edit(scheduleSeries) })
		})
	}
}

func (a *state) scheduleException(confirmSkip bool) {
	m := a.agenda
	it := m.selected
	if it.event == nil {
		return
	}
	key := it.event.original
	message := "将恢复原定于 " + key + " 的安排，移除这一次的调整。"
	if confirmSkip {
		message = "仅跳过原定于 " + key + " 的一次。可以在系列的单次调整里恢复。"
	}
	agendaSub(message)
	notice := ui.NewSignal("")
	ui.Show(func() bool { return notice.Get() != "" }, func() {
		ui.Text(notice).Style(s.TextColor(colors["orange"]), s.FontSize(13), s.Width(s.Fill))
	})
	agendaRow(func() {
		agendaAction("取消", "arrow-left", "取消", func() { m.panel.Set("entry") })
		settingsSpacer()
		agendaPrimary("确认更改", "check", "确认更改", func() {
			f := a.field.clone()
			spec := f.Schedules[it.id]
			if confirmSkip {
				if spec.Exceptions == nil {
					spec.Exceptions = map[string]ScheduleException{}
				}
				spec.Exceptions[key] = ScheduleException{Canceled: true}
			} else {
				delete(spec.Exceptions, key)
			}
			f.storeSchedule(it.id, spec)
			if err := a.publishEdit(f); err != nil {
				notice.Set(err.Error())
				return
			}
			m.reload(&a.field)
			m.refresh()
		})
	})
}

func (a *state) scheduleSeriesList() {
	found := false
	for _, e := range a.field.Board.Entries {
		spec, ok := a.field.Schedules[e.ID]
		if !ok || spec.Rule.Frequency == "" || a.field.Bin[e.ID] != "" || e.Status == "paused" {
			continue
		}
		found = true
		ui.ButtonBase().Label("管理系列 "+e.Title).
			Style(s.Width(s.Fill), s.Gap(10), s.Padding(10), s.Radius(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).
			OnClick(func() { a.openSchedule(newScheduleEditor(&a.field, scheduleSeries, agendaItem{id: e.ID}, "")) }).
			Children(func() {
				settingsIcon("calendar-range", 18, deep)
				ui.Column().Style(agendaGrow(), s.Gap(5)).Children(func() {
					agendaLine(e.Title, 15, ink, s.Medium).Style(s.Width(s.Fill))
					agendaSub(fmt.Sprintf("%s  ·  %d 处单次调整", scheduleSummary(spec), len(spec.Exceptions)))
				})
				settingsIcon("edit", 15, gray)
			})
	}
	if !found {
		agendaSub("没有本地重复日程。新建日程时可选择每天、每周、每月或每年重复。")
	}
}
