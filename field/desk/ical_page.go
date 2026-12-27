package main

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *state) chooseCalendarFile(x *icalExchange) {
	if x.picking {
		return
	}
	x.picking = true
	x.status.Set("请选择一份 .ics 或 .csv 文件")
	chooseICalendar(func(data []byte, err error) {
		x.picking = false
		if a.modal.Peek() != "agenda" || a.agenda.exchange != x || a.agenda.panel.Peek() != "ical" {
			return
		}
		if err != nil {
			x.fail(err.Error())
			return
		}
		if data == nil {
			x.status.Set("")
			return
		}
		x.preview(&a.field, data)
	})
}

func (a *state) icalSelection() map[string]bool {
	m := a.agenda
	start, n := m.bounds()
	selected := map[string]bool{}
	for i := range n {
		for _, it := range m.visible.days[start.AddDate(0, 0, i)] {
			if it.kind == agendaEvent || it.kind == agendaDue && a.field.entry(it.id).Kind == "todo" {
				selected[it.id] = true
			}
		}
	}
	return selected
}

func (a *state) icalPage() {
	m := a.agenda
	x := m.exchange
	if x == nil {
		return
	}
	ui.DynamicOn(x.version.Get, func(_ int) {
		if x.review > 0 && x.review <= len(x.rows) {
			x.reviewRow()
			return
		}
		agendaRow(func() {
			agendaAction("导入日历", "inbox", "导入", func() {
				x.mode, x.page = "input", 0
				x.table = nil
				x.rows, x.notices = nil, nil
				x.status.Set("")
				x.changed()
			})
			agendaAction("导出日历", "arrow-up-right", "导出", func() { x.exportRows(&a.field, a.icalSelection()) })
		})
		ui.Show(func() bool { return x.status.Get() != "" }, func() {
			ui.Text(x.status).Style(s.Width(s.Fill), s.TextColor(deep), s.FontSize(13), s.LineHeight(1.55), s.NoShrink(true))
		})
		if x.mode == "mapping" && x.table != nil {
			a.csvMapPage(x)
			return
		}
		if x.mode == "input" {
			agendaSub("选择、拖入或粘贴日历文件。iCalendar 支持日程和待办，CSV 支持单次日程。")
			agendaRow(func() {
				agendaPrimary("选择日历文件", "folder", "选择 .ics 或 .csv 文件", func() { a.chooseCalendarFile(x) })
			})
			ui.TextArea(x.text).Placeholder("BEGIN:VCALENDAR…").Label("日历文件内容").Style(textField(), s.Height(142), s.NoShrink(true))
			agendaRow(func() {
				agendaSub("本机解析，不发送邀请，不访问附件。")
				settingsSpacer()
				agendaPrimary("预览日历", "calendar-range", "预览日历", func() { x.preview(&a.field, []byte(x.text.Peek())) }).
					Disabled(func() bool { return strings.TrimSpace(x.text.Get()) == "" })
			})
			return
		}
		if x.mode == "import" {
			if x.table != nil {
				agendaAction("返回 CSV 字段映射", "arrow-left", "重新核对日期和时区", x.backToMapping)
			}
			agendaSub("新增记录可直接勾选。已有记录需逐项复核，保留原归属。取消通知不会删除本地内容。")
			if slices.ContainsFunc(x.rows, func(r icalRecord) bool { return r.problem == "" && r.update == nil }) {
				agendaLine("新增记录归入", 13, gray, s.Medium)
				a.field.calendarChoices(x.destination)
				agendaAction("新建导入日历", "plus", "新建日历", func() { x.destination.Set(newCalendarChoice) })
				ui.Show(func() bool { return x.destination.Get() == newCalendarChoice }, func() {
					scheduleField("新日历名称", x.name, "日历名称").Focus()
					calendarColorChoices(x.color)
				})
			}
		} else {
			if x.exportID != "" {
				agendaSub("当前只导出「" + a.field.localCalendar(x.exportID).Name + "」。点击上方导出可返回全部日历。")
			} else {
				agendaSub("默认选择当前视图中的日程。也可以只导出一个日历。")
			}
			agendaRow(func() {
				for _, c := range a.field.localCalendars() {
					agendaAction("仅导出 "+c.Name, "", shortAgendaText(c.Name, 14), func() { x.exportCalendar(&a.field, c.ID) })
				}
			})
			agendaSub(".ics 会保留整个系列与待办。CSV 仅导出单次日程，其他软件可能忽略额外的时区、提醒和 UID 列。")
		}
		for _, note := range x.notices {
			agendaSub(note)
		}
		if len(x.rows) == 0 {
			agendaSub("没有可供选择的日程。")
			return
		}
		ui.TextInput(x.query).Placeholder("查找标题、日期或 UID").OnChange(func() { x.page = 0 }).Label("搜索待选日程").Style(textField())
		ui.DynamicOn(x.query.Get, func(query string) { a.icalRows(x, query) })
	})
}

func (a *state) icalRows(x *icalExchange, query string) {
	term := strings.ToLower(strings.TrimSpace(query))
	var shown []int
	skipped := 0
	for i, r := range x.rows {
		if r.problem != "" {
			skipped++
		}
		if term == "" || strings.Contains(strings.ToLower(r.event.Title+" "+r.event.At+" "+r.event.Due+" "+r.spec.UID), term) {
			shown = append(shown, i)
		}
	}
	toggle := func(on bool) {
		for _, i := range shown {
			if on && x.rows[i].update != nil {
				continue
			}
			x.rows[i].selected = on && x.rows[i].problem == ""
		}
		x.changed()
	}
	count := len(x.chosen())
	agendaRow(func() {
		agendaLine(fmt.Sprintf("已选 %d / %d", count, len(x.rows)), 13, ink, s.Medium)
		if skipped > 0 {
			agendaLine(fmt.Sprintf("%d 条跳过", skipped), 12, gray, s.Regular)
		}
		settingsSpacer()
		agendaAction("全选可用日程", "", "全选", func() { toggle(true) })
		agendaAction("清空所选日程", "", "全不选", func() { toggle(false) })
	})
	const perPage = 6
	pages := max(1, (len(shown)+perPage-1)/perPage)
	current := min(x.page, pages-1)
	if len(shown) == 0 {
		agendaSub("没有匹配项。")
	}
	for _, i := range shown[current*perPage : min((current+1)*perPage, len(shown))] {
		r := &x.rows[i]
		if r.update != nil {
			x.reviewButton(i)
			continue
		}
		e := r.event
		title := e.Title
		if title == "" {
			title = "无法读取的事件"
		}
		on := r.selected && r.problem == ""
		ui.ButtonBase().Role(ui.RoleCheckBox).Checked(on).Disabled(r.problem != "").
			Label("选择日程 "+title).Tooltip("UID  "+calendarUID(e, r.spec)).
			Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(9), s.Padding(9, 8), s.NoShrink(true), s.Hover(s.Background(white)), s.Radius(8), s.Cursor(s.CursorPointer)).
			OnClick(func() { r.selected = !r.selected; x.changed() }).
			Children(func() {
				if on {
					settingsIcon("square-check", 16, deep)
				} else {
					settingsIcon("square", 16, dim)
				}
				ui.Column().Style(agendaGrow(), s.Gap(5)).Children(func() {
					agendaLine(title, 14, ink, s.Medium).Style(s.Width(s.Fill))
					if r.problem != "" {
						ui.Text(r.problem).Style(s.Width(s.Fill), s.FontSize(12.5), s.TextColor(colors["orange"]), s.LineHeight(1.45))
						return
					}
					if r.spec.Class != "" {
						agendaSub("公开范围标注  ·  " + r.detail("class"))
					}
					if r.spec.Task != nil {
						agendaSub("待办  ·  " + r.detail("status"))
						agendaSub(r.detail("timing"))
						if r.spec.Reminder != nil {
							agendaSub(r.detail("alert"))
						}
						return
					}
					when := scheduleClockText(e.At)
					if r.spec.End != "" {
						when += " – " + scheduleClockText(r.spec.End)
						if len(e.At) == 10 {
							when += " 前"
						}
					}
					if r.spec.Zone != "" {
						when += "  " + r.spec.Zone
					}
					agendaSub(when)
					if r.conflict != "" {
						ui.Text(r.conflict).Style(s.Width(s.Fill), s.FontSize(12.5), s.TextColor(colors["orange"]), s.LineHeight(1.45))
					}
					if r.spec.Reminder != nil {
						agendaSub("提醒  ·  " + r.detail("alert"))
					}
					if r.spec.Rule.Frequency != "" {
						agendaSub(fmt.Sprintf("%s  ·  %d 处例外", scheduleSummary(r.spec), len(r.spec.Exceptions)))
					}
					if r.spec.Location != "" {
						agendaSub(r.spec.Location)
					}
					if e.Note != "" {
						agendaLine(shortAgendaText(e.Note, 70), 12, gray, s.Regular).Style(s.Width(s.Fill))
					}
				})
			})
	}
	if pages > 1 {
		agendaRow(func() {
			agendaAction("日历文件上一页", "left", "上一页", func() { x.page = current - 1; x.changed() }).Disabled(current == 0)
			agendaLine(fmt.Sprintf("%d / %d", current+1, pages), 12, gray, s.Regular)
			agendaAction("日历文件下一页", "right", "下一页", func() { x.page = current + 1; x.changed() }).Disabled(current == pages-1)
		})
	}
	agendaRow(func() {
		settingsSpacer()
		label := "导入所选日程"
		if x.mode == "export" {
			label = "保存 .ics 文件"
			agendaAction("保存 .csv 文件", "table", "保存 .csv", x.saveCSV).Disabled(count == 0)
		}
		agendaPrimary(label, "check", label, func() { a.confirmICalendar(x) }).Disabled(count == 0)
	})
}
