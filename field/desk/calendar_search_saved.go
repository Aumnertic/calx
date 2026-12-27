package main

import (
	"slices"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (c *calendarSearcher) savedList() {
	rows := c.a.field.CalendarSearches
	if len(rows) == 0 {
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
			reviewCaption("还没有保存的日历查询", 14, gray, s.Medium)
			agendaPrimary("命名当前查询", "bookmark", "保存当前查询", func() { c.mode.Set("name") })
		})
		return
	}
	ui.List(rows, func(q CalendarSearch) string { return q.ID }, func(q CalendarSearch, _ ui.ListRow) {
		ui.Row().Style(s.Width(s.Fill), s.Height(65), s.Gap(7), s.Align(s.Center)).Children(func() {
			ui.ButtonBase().Label("打开查询「"+q.Name+"」").OnClick(func() { c.setSpec(q) }).Style(agendaGrow(), s.Padding(9, 7), s.Gap(8),
				s.Height(s.Fill), s.Cursor(s.CursorPointer), s.Hover(s.Background(insetColor)), s.Radius(9), s.Justify(s.Start)).Children(func() {
				settingsIcon("bookmark", 16, deep)
				ui.Column().Style(agendaGrow(), s.Gap(5)).Children(func() {
					reviewCaption(q.Name, 14.5, ink, s.Medium).Style(s.Width(s.Fill))
					reviewCaption(q.description(), 12.5, gray, s.Regular).Style(s.Width(s.Fill))
				})
			})
			agendaAction("重命名查询「"+q.Name+"」", "square-pen", "", func() {
				c.setSpec(q)
				c.mode.Set("name")
			})
			agendaAction("删除查询「"+q.Name+"」", "minus", "", func() {
				c.setSpec(q)
				c.mode.Set("delete")
			})
		})
	}).RowHeight(68).Label("已保存的查询").Style(s.Width(s.Fill), agendaVertical())
}

func (c *calendarSearcher) editSaved(mode string) {
	current := c.lookup.spec
	save := func(copy bool) {
		q := current
		if copy {
			q.ID = ""
		}
		saved, err := c.a.storeCalendarSearch(q, c.name.Peek())
		if err != nil {
			c.notice.Set(err.Error())
			return
		}
		c.setSpec(saved)
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.NoShrink(true)).Children(func() {
		if mode == "delete" {
			reviewCaption("删除「"+current.Name+"」？", 15, ink, s.Medium)
			agendaSub("只会移除这条查询，保留日历、日程和活动。")
		} else {
			field := ui.TextInputBase(c.name).Placeholder("给查询起个名字").OnSubmit(func() { save(false) })
			field.Label("查询名称").Style(textField(), s.Height(42), s.MinWidth(0)).Focus()
			field.SetTextSelection(0, utf8.RuneCountInString(c.name.Peek()))
		}
		ui.Text(current.description()).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(body), s.LineHeight(1.55), s.MaxLines(4)).TooltipTruncated()
		ui.Dynamic(func() {
			if msg := c.notice.Get(); msg != "" {
				ui.Text(msg).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(colors["orange"]), s.LineHeight(1.5))
			}
		})
		agendaRow(func() {
			agendaAction("取消", "arrow-left", "取消", func() { c.mode.Set("search") })
			spacer()
			if mode == "delete" {
				agendaPrimary("确认删除查询", "minus", "确认删除", func() {
					if err := c.a.removeCalendarSearch(current.ID); err != nil {
						c.notice.Set(err.Error())
						return
					}
					current.ID, current.Name = "", ""
					c.setSpec(current)
					c.mode.Set("saved")
				})
				return
			}
			label := "保存查询"
			if current.ID != "" && slices.ContainsFunc(c.a.field.CalendarSearches, func(item CalendarSearch) bool { return item.ID == current.ID }) {
				label = "更新查询"
				agendaAction("另存查询", "copy", "另存", func() { save(true) })
			}
			agendaPrimary(label, "save", label, func() { save(false) })
		})
	})
}
