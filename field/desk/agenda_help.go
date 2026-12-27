package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Shared with the global keyboard search and preferences. Plain keys are
// scoped to the calendar grid and suspended while an inline tool is open.
func calendarGestures() []gesture {
	return []gesture{
		{"日历", "年、月、周、日、日程", "Y / M / W / D / L"},
		{"日历", "周、月、日、年、日程", "⌘ 1 – ⌘ 5"},
		{"日历", "上一页、下一页", "Page Up / Page Down"},
		{"日历", "回到今天、跳转日期", "T / G"},
		{"日历", "周视图选日、移动半小时", "↑ ↓ / ← →"},
		{"日历", "日视图选日、移动半小时", "← → / ↑ ↓"},
		{"日历", "展开当前日期或新建", "Enter"},
		{"日历", "缩小一级", "Backspace"},
		{"日历", "新建日程、快速录入", "N / Q"},
		{"日历", "本周待安排、查找空档", "P / B"},
		{"日历", "筛选、跨日期搜索", "F / ⌘ F"},
		{"日历", "管理日历与待办", "C"},
		{"日历", "日程提醒、时区对照", "R / Z"},
		{"日历", "日历文件 ICS / CSV", "I"},
		{"日历", "撤销、重做", "⌘ Z / ⇧ ⌘ Z"},
		{"日历", "在编辑页保存日程", "⌘ S"},
		{"日历", "返回上一层", "Esc"},
		{"日历", "日历快捷键与手势", "? / ⌘ /"},
	}
}

func (a *state) agendaHelp() {
	tab := ui.NewSignal("快捷键")
	agendaRow(func() {
		for _, name := range []string{"快捷键", "安排日程", "日历与待办"} {
			templateChoice(name, func() bool { return tab.Get() == name }, func() { tab.Set(name) }, true)
		}
	})
	ui.DynamicOn(tab.Get, func(name string) {
		switch name {
		case "快捷键":
			agendaSub("先退出输入或侧栏，再使用日历快捷键。⌘ 在其他平台对应 Ctrl，⇧ 对应 Shift。")
			for _, g := range calendarGestures() {
				ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(g.action).Style(agendaGrow(), s.FontSize(13), s.LineHeight(1.5), s.TextColor(body))
					agendaLine(g.keys, 12.5, deep, s.Medium).Style(s.Background(paper), s.Radius(5), s.Padding(4, 7))
				})
			}
		case "安排日程":
			calendarHelpTopic("从一句话开始", "按 Q 写「下周三下午三点到五点 换书」。遇到多个解释，用 ↑ ↓ 选择。按回车继续编辑，保存后才写入日历。")
			calendarHelpTopic("直接在时间轴上安排", "点空白时刻新建，拖一段时间同时选起止。拖动已有日程改期，拖动边缘调整时长。全天栏也可拖选多天。")
			calendarHelpTopic("先放进这一周", "按 P 查看还没定时间的周计划，按 B 从空档里挑一段。隐藏日历仍计入占用。没有结束时间的安排只标开始。")
			calendarHelpTopic("跳过一次或几次", "在编辑页选择重复方式，点选或拖过预览日期来跳过或恢复。修改整个系列、仅这次或此次及以后，分别从日程详情进入。")
			agendaRow(func() {
				agendaAction("从帮助快速录入", "square-pen", "快速录入", a.openCalendarQuick)
				agendaAction("从帮助查看本周待安排", "clock", "本周待安排", func() { a.agenda.panel.Set("plans") })
			})
		case "日历与待办":
			calendarHelpTopic("分类和截止", "按 C 管理日历，写下名称、点选颜色、回车确认。在待办详情里点选日期，或在时间轴拖选起止。待办截止不会占用空档。")
			calendarHelpTopic("提醒", "按 R 查看临近提醒。多个提前量用逗号分隔，例如 30, 10, 0。仅在 calx 运行时提醒。稍后提醒只在当前窗口内保留。")
			calendarHelpTopic("跨时区约时间", "按 Z 选择最多四地。为每地标出方便的星期和时段。重复时逐次核对当地时间与夏令时变化，只检查本地已有日程。")
			calendarHelpTopic("导入或导出", "按 I 预览 .ics 日程和待办，或核对 .csv 单次日程的列名和日期顺序。已有 UID 的更改须单独复核。")
			agendaRow(func() {
				agendaAction("从帮助管理日历", "calendar-days", "管理日历", a.openCalendars)
				agendaAction("从帮助对照时区", "clock", "时区对照", a.openTimeZones)
				agendaAction("从帮助打开日历文件", "files", "日历文件", a.openICalendar)
			})
		}
	})
}

func calendarHelpTopic(title, body string) {
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6)).Children(func() {
		agendaLine(title, 14, ink, s.Medium)
		agendaSub(body)
	})
}
