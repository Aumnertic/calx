package main

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (p Preferences) calendarHour() int {
	if p.StartHour < 1 || p.StartHour > 23 {
		return 9
	}
	return p.StartHour
}
func (p Preferences) calendarView() string {
	for _, v := range calendarViews {
		if v.mode == p.StartView {
			return p.StartView
		}
	}
	return "week"
}
func calendarNumberKey(k ui.Key) string {
	switch k {
	case ui.Key1:
		return "week"
	case ui.Key2:
		return "month"
	case ui.Key3:
		return "day"
	case ui.Key4:
		return "year"
	case ui.Key5:
		return "list"
	}
	return ""
}
func (a *state) openCalendarMode(view string) {
	if a.modal.Peek() != "agenda" {
		a.openAgenda()
	}
	if a.agenda != nil {
		a.agenda.switchView(view)
	}
}
func (a *state) calendarLaunch() {
	if a.field.Settings.StartCalendar && a.readErr == "" {
		ui.Current().Post(func() {
			if a.modal.Peek() == "" {
				a.openAgenda()
			}
		})
	}
}
func (a *state) planOnCalendar() {
	a.openAgenda()
	m := a.agenda
	a.newAgendaEvent(m.date, m.minute)
}

func (a *state) calendarPreferences(d settingsSize) {
	p := a.settings.current().Preferences
	settingsPair(d, func() {
		settingsGroup("打开 calx 时", "monitor", func() {
			settingsLineNote("选择启动页", "原野展示本周方向和动态。日历直接进入下方选定的视图。")
			calendarChoices(func() {
				for i, name := range []string{"原野", "日历"} {
					settingsButton("启动时打开"+name, "", func() { a.modifyPreferences(func(next *preferenceDraft) { next.StartCalendar = i == 1 }) }, p.StartCalendar == (i == 1))
				}
			})
			settingsRule()
			settingsLineNote("默认日历视图", "从原野选中某一天后打开日历，会直接定位到那一天。")
			calendarChoices(func() {
				for _, v := range calendarViews {
					settingsButton(v.label+"视图", "", func() {
						a.modifyPreferences(func(next *preferenceDraft) {
							next.StartView = v.mode
							if next.StartView == "week" {
								next.StartView = ""
							}
						})
					}, p.calendarView() == v.mode)
				}
			})
		})
		settingsGroup("日历与来源", "calendar-days", func() {
			settingsLink("管理日历", "设置日历名称、颜色和可见性，管理待办截止与提醒。", "calendar-days", func() { a.preferenceAction("localCalendars") })
			settingsLink("日历文件", "预览和交换 .ics 日程与待办，或 .csv 单次日程。", "files", func() { a.preferenceAction("calendarFiles") })
		})
	}, func() {
		settingsGroup("安排时间", "clock", func() {
			settingsLineNote("默认开始时间", "用于日历内的「新建日程」。点时间轴新建会使用所选时刻。")
			calendarChoices(func() {
				for _, h := range []int{7, 8, 9, 10, 12, 14, 16, 18, 20, 21} {
					settingsButton(agendaClock(h*60), "", func() {
						a.modifyPreferences(func(next *preferenceDraft) {
							next.StartHour = h
							if h == 9 {
								next.StartHour = 0
							}
						})
					}, p.calendarHour() == h)
				}
			})
			settingsRule()
			settingsLineNote("默认时长", "只应用于单击新建。拖选的时间段、全天日程和已有记录保持原样。")
			calendarChoices(func() {
				for _, duration := range []int{0, 15, 30, 45, 60, 90, 120, 180, 240} {
					label := strconv.Itoa(duration) + " 分钟"
					if duration == 0 {
						label = "只标开始"
					} else if duration%60 == 0 {
						label = strconv.Itoa(duration/60) + " 小时"
					}
					settingsButton(label, "", func() {
						a.modifyPreferences(func(next *preferenceDraft) { next.EventMinutes = duration })
					}, p.EventMinutes == duration)
				}
			})
		})
		settingsLink("打开日历", "查看选定视图，拖选时间或查找空档。", "calendar-days", func() { a.preferenceAction("calendar") })
	})
}
func settingsLineNote(title, description string) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(8), s.NoShrink(true)).Children(func() { settingsLine(title, description) })
}
func calendarChoices(fn func()) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(3, 5, 9), s.Wrap(true), s.Gap(5), s.NoShrink(true)).Children(fn)
}
