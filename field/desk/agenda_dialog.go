package main

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func agendaSub(text string) {
	ui.Text(text).Style(s.Width(s.Fill), s.TextColor(calendarQuietText()), s.FontSize(13), s.LineHeight(1.55), s.NoShrink(true))
}

func agendaRow(fn func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true), s.NoShrink(true)).Children(fn)
}

func (a *state) agendaDialog(kind string, panel ui.Element) {
	if kind == "calendarSearch" {
		a.calendarSearchPanel(panel)
		return
	}
	m := a.agenda
	title := map[string]string{
		"overflow": "日历操作", "deleteEvent": "移至回收站？",
		"plans": "待安排", "planWeek": "先放这周", "planSlots": "为这项计划找时间",
		"intent":    "安排条目",
		"reminders": "临近提醒",
		"free":      "查找空档",
		"ical":      "日历文件",
		"skip":      "跳过这一次？", "reset": "恢复原计划？", "series": "管理重复日程",
		"items": m.selectedLabel(), "jump": "跳转日期", "filter": "筛选日历", "help": "日历快捷键",
	}[kind]
	size := ui.Current().Size()
	if kind == "ical" {
		panel.OnFileDrop(a.drop)
	}
	panel.Label(title).Style(s.MinWidth(0), s.Background(page), s.BorderColor(border), s.Gap(15), s.Dynamic(func() s.Attr {
		v := size.Get()
		pad := float32(20)
		if v.Width < 550 {
			pad = 12
		}
		return s.Of(s.Width(s.Px(min(490, max(200, v.Width-50)))), s.MaxHeight(s.Px(max(128, v.Height-54))), s.Padding(pad))
	}))
	ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		agendaLine(title, 16, ink, s.Semibold).Style(agendaGrow())
		agendaAction("关闭弹窗", "x", "", func() { m.panel.Set("") })
	})
	ui.ScrollView().Style(s.Width(s.Fill), s.MinHeight(0), s.Gap(13)).Children(func() {
		switch kind {
		case "overflow":
			a.calendarOverflow()
		case "deleteEvent":
			a.deleteEventDialog()
		case "plans":
			a.weekPlansPanel()
		case "planWeek":
			a.weekPlanSettings()
		case "planSlots":
			a.weekPlanOptions()
		case "intent":
			a.calendarIntentPanel()
		case "reminders":
			a.reminderPage()
		case "free":
			a.calendarFree()
		case "ical":
			a.icalPage()
		case "series":
			a.scheduleSeriesList()
		case "skip", "reset":
			a.scheduleException(kind == "skip")
		case "items":
			if len(m.group) == 0 {
				agendaSub("这一天没有符合筛选条件的记录。")
			}
			a.agendaList(m.group)
			agendaRow(func() {
				agendaAction("查看时间轴", "calendar-clock", "时间轴", func() { m.panel.Set(""); m.switchView("day"); m.firstHour() })
				agendaAction("新建全天日程", "plus", "全天日程", func() { a.newAgendaEvent(m.date, -1) })
				agendaPrimary("新建定时日程", "plus", "日程", func() { a.newAgendaEvent(m.date, m.minute) })
			})
		case "filter":
			a.agendaFilters()
		case "jump":
			a.agendaJump()
		case "help":
			a.agendaHelp()
		}
	})
}

func (a *state) agendaList(list []agendaItem) {
	if len(list) == 0 {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(3)).Children(func() {
		for _, it := range list {
			e := a.field.entry(it.id)
			if e == nil {
				continue
			}
			kind := agendaKinds[it.kind]
			fg := it.calendarColor(&a.field)
			title := it.title(&a.field)
			if it.done {
				fg = dim
				title = "✓ " + title
			}
			when := kind.label
			if it.when() != kind.label {
				when += "  ·  " + it.clockRange()
			}
			if it.conflict {
				when += "  ·  冲突"
				fg = colors["orange"]
			}
			ui.ButtonBase().Label(it.label(&a.field)).OnClick(func() { a.agenda.inspect(it) }).
				Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Start), s.Justify(s.Start), s.Gap(10), s.Padding(9, 6), s.Radius(8), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer)).
				Children(func() {
					settingsIcon(kind.glyph, 15, fg)
					ui.Column().Style(agendaGrow(), s.Gap(5)).Children(func() {
						agendaLine(when, 12, calendarCaption(fg), s.Medium)
						ui.Text(title).Style(s.Width(s.Fill), s.FontSize(13.5), s.TextColor(ink), s.LineHeight(1.4), s.MaxLines(3))
					})
				})
		}
	})
}

func (a *state) agendaDetail(it agendaItem) {
	e := a.field.entry(it.id)
	if e == nil {
		agendaSub("这条记录已经不在工作区。")
		return
	}
	kind := agendaKinds[it.kind]
	agendaRow(func() {
		settingsIcon(kind.glyph, 16, it.calendarColor(&a.field))
		agendaLine(day(it.date)+"  ·  "+it.clockRange(), 13, body, s.Medium)
		agendaLine(names[e.Kind], 13, gray, s.Regular)
		if it.kind == agendaEvent {
			agendaLine(it.calendarName(&a.field), 12, calendarCaption(it.calendarColor(&a.field)), s.Medium)
		}
		if it.done {
			agendaLine("已完成", 13, gray, s.Medium)
		}
	})
	a.calendarContextTitle(it)
	if it.derived {
		agendaSub(fmt.Sprintf("按最后一次进展或回看之后 %d 天计算。", e.ReviewEvery))
	}
	if it.conflict {
		var titles []string
		for _, other := range a.agenda.all.days[it.date] {
			if other != it && other.overlaps(it) {
				titles = append(titles, other.title(&a.field))
			}
		}
		ui.Text("同一时刻还有 "+strings.Join(titles, "、")).Style(s.TextColor(colors["orange"]), s.Width(s.Fill), s.FontSize(13), s.LineHeight(1.5))
	}
	if it.kind == agendaEvent {
		a.scheduleActions(it)
		agendaAction("记录这次活动", "activity", "记录这次活动", func() { a.recordAppointment(it) })
	}
	if e.Kind == "todo" {
		a.calendarTaskActions(*e)
	}
	agendaRow(func() {
		agendaAction("进入写作", "square-pen", "写作", func() { a.editAgendaEntry(it.id, true) })
		agendaAction("编辑记录", "file-pen-line", "文件", func() { a.editAgendaEntry(it.id, false) })
		agendaAction("查看关系", "network", "查看关系", func() { a.agendaRelations(it.id) })
	})
	if e.Next != "" {
		agendaSub("下一步  ·  " + e.Next)
	}
	if note := it.note(&a.field); note != "" {
		ui.Text(note).Style(s.Width(s.Fill), s.TextColor(body), s.FontSize(14), s.LineHeight(1.65), s.NoShrink(true))
	}
	if it.kind == agendaEvent {
		a.calendarEventOptions(it)
	}
}

func (a *state) agendaJump() {
	m := a.agenda
	target := ui.NewSignal(day(m.date))
	errorText := ui.NewSignal("")
	jump := func() {
		date, err := time.ParseInLocation(dateFormat, strings.TrimSpace(target.Peek()), time.Local)
		if err != nil || date.Year() < 1 {
			errorText.Set("请填写有效日期，例如 2027-01-01。")
			return
		}
		m.panel.Set("")
		m.choose(date)
		m.firstHour()
		m.month.ScrollTo(0, 0)
	}
	input := ui.TextInput(target).Placeholder("YYYY-MM-DD").OnSubmit(jump)
	input.Label("目标日期").Style(textField()).Focus()
	input.SetTextSelection(0, len(target.Peek()))
	ui.Show(func() bool { return errorText.Get() != "" }, func() { ui.Text(errorText).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(colors["orange"])) })
	agendaRow(func() {
		for _, quick := range []struct {
			label string
			date  time.Time
		}{
			{"今天", m.today}, {"明天", m.today.AddDate(0, 0, 1)}, {"下周一", monday(m.today).AddDate(0, 0, 7)},
		} {
			agendaAction("跳到"+quick.label, "", quick.label, func() { target.Set(day(quick.date)); jump() })
		}
		settingsSpacer()
		agendaPrimary("跳转", "arrow-right", "跳转", jump)
	})
	agendaSub("也可以直接跳到有记录的日期。")
	agendaRow(func() {
		for _, step := range []int{-1, 1} {
			when, ok := m.visible.nearby(m.date, step)
			if !ok {
				continue
			}
			agendaAction("跳到 "+day(when), "calendar", day(when), func() { target.Set(day(when)); jump() })
		}
	})
}

func (a *state) agendaFilters() {
	m := a.agenda
	draft := m.filter
	query := ui.NewSignal(draft.query)
	revision := ui.NewSignal(0)
	apply := func() {
		draft.query = strings.TrimSpace(query.Peek())
		a.filterAgenda(draft)
		m.panel.Set("")
	}
	ui.TextInput(query).Placeholder("标题、正文、下一步或来源").OnSubmit(apply).Label("搜索日历").Style(textField()).Focus()
	agendaAction("跨日期搜索", "search", "跨日期搜索与已存查询", func() { m.searchFrom(draft, query.Peek()) })
	ui.DynamicOn(revision.Get, func(_ int) {
		for k := agendaKind(0); k <= agendaKindCount; k++ {
			active, label, icon, c := draft.done, "包含已完成", "check", gray
			if k < agendaKindCount {
				info := agendaKinds[k]
				active, label, icon, c = draft.enabled(k), info.label, info.glyph, colors[info.tone]
			}
			ui.ButtonBase().Role(ui.RoleCheckBox).Label("筛选 "+label).Checked(active).
				Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(8), s.Gap(10), s.Radius(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).
				OnClick(func() {
					if k == agendaKindCount {
						draft.done = !draft.done
					} else {
						draft.hidden ^= 1 << k
					}
					revision.Set(revision.Peek() + 1)
				}).Children(func() {
				settingsIcon(icon, 16, c)
				agendaLine(label, 14, body, s.Regular)
				settingsSpacer()
				shape := "square"
				if active {
					shape = "square-check"
				}
				settingsIcon(shape, 15, deep)
			})
		}
	})
	agendaRow(func() {
		agendaAction("清除筛选", "rotate-ccw", "清除", func() { draft = agendaFilter{}; query.Set(""); apply() })
		settingsSpacer()
		agendaPrimary("应用筛选", "check", "应用", apply)
	})
	settingsRule()
	agendaRow(func() {
		agendaAction("日历快捷键", "command", "快捷键", func() { m.panel.Set("help") })
		agendaAction("查看本周回顾", "notebook-pen", "本周回顾", a.agendaWeek)
		agendaAction("管理重复日程", "calendar-range", "重复日程", func() { m.panel.Set("series") })
		agendaAction("日历文件", "files", "日历文件", a.openICalendar)
		agendaAction("管理日历", "layers", "管理日历", a.openCalendars)
		agendaAction("临近提醒", "bell", "临近提醒", a.openReminders)
	})
}
