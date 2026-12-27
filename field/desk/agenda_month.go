package main

import (
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The left margin is a week navigator. A month can contain four, five
// or six ISO weeks, including weeks which span two different years.
func (a *state) agendaMonthGrid(g agendaLayout) {
	m := a.agenda
	first, weeks := agendaMonth(m.date)
	gutter := float32(43)
	minHeight := 98
	if g.narrow {
		gutter = 31
		minHeight = 53
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(42), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		agendaLine("周", 11, calendarQuietText(), s.Regular).Style(s.Width(s.Px(gutter)), s.Padding(0, 6))
		for i, d := range agendaDates(first, 7) {
			fg := body
			if i > 4 {
				fg = gray
			}
			name := "周" + agendaWeekday(d)
			if g.narrow {
				name = agendaWeekday(d)
			}
			ui.Box().Style(agendaGrow(), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				agendaLine(name, 12, fg, s.Medium)
			})
		}
	})
	grid := ui.ScrollView().Label("月历").TrackScroll(m.month).Style(s.Width(s.Fill), agendaVertical())
	m.timeView = grid
	if !g.narrow {
		m.targets = make([]scheduleTarget, 0, weeks*7)
	}
	m.gridRows(grid, m.month, weeks, civilDays(first, m.date)/7, minHeight, func(i int) {
		w := first.AddDate(0, 0, 7*i)
		_, num := w.ISOWeek()
		ui.Row().Style(s.Width(s.Fill), agendaVertical(), s.BorderWidth(1, 0, 0, 0), s.BorderColor(edge)).
			Children(func() {
				fg := calendarQuietText()
				if w == monday(m.date) {
					fg = calendarAccentText()
				}
				ui.ButtonBase().Label("展开 "+day(w)+" 这一周").Tooltip("打开第 "+strconv.Itoa(num)+" 周").
					KeepFocus().OnClick(func() {
					offset := civilDays(monday(m.date), m.date)
					m.choose(w.AddDate(0, 0, offset))
					m.switchView("week")
				}).Style(s.Width(s.Px(gutter)), s.Height(s.Fill), s.NoShrink(true), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).
					Children(func() { agendaLine(fmt.Sprintf("%02d", num), 12, fg, s.Medium) })
				for j := range 7 {
					a.calendarMonthDate(w.AddDate(0, 0, j), weeks, g)
				}
			})
	})
	if !g.short || g.narrow {
		ui.Row().Style(s.Width(s.Fill), s.Height(39), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if g.narrow {
				agendaAction("查看当天", "list", m.selectedLabel(), func() { m.showItems(m.date, m.visible.days[m.date]) })
				settingsSpacer()
				agendaAction("打开当天时间轴", "calendar-clock", "时间轴", func() { m.switchView("day") })
			} else {
				agendaLine("点周数展开这周，拖选连续日期安排全天日程", 12, gray, s.Regular)
				settingsSpacer()
				agendaAction("查看全年", "calendar-days", "全年", func() { m.switchView("year") })
			}
		})
	}
}

func (a *state) calendarMonthDate(d time.Time, weeks int, g agendaLayout) {
	m := a.agenda
	list := m.visible.days[d]
	bg, fg := paper, body
	if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		bg = paper.Mix(body, .025)
	}
	if d.Month() != m.date.Month() {
		fg = calendarQuietText()
		bg = paper.Mix(edge, .52)
		if !isLightPalette() {
			bg = paper.Mix(onAccent, .13)
		}
	}
	if d == m.date {
		bg = paper.Mix(todayInk, .075)
		fg = calendarAccentText()
	}
	fill := bg
	if d == m.today {
		fill, fg = calendarYearColors(0, true)
	}
	pad := float32(6)
	if g.narrow {
		pad = 2
	}
	ui.Column().Style(agendaGrow(), s.Height(s.Fill), s.Padding(pad), s.Gap(4), s.Background(bg), s.Overflow(s.Clip)).
		Children(func() {
			if d == m.date {
				ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(1.5), s.Background(todayInk))
			}
			show := func() { m.focusDate(d) }
			if g.narrow {
				ui.ButtonBase().Label("查看 "+day(d)).KeepFocus().OnClick(show).
					Style(s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).
					Children(func() {
						ui.Column().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
							ui.Box().Style(s.Width(26), s.Height(26), s.Background(fill), s.Radius(13), s.Align(s.Center), s.Justify(s.Center)).
								Children(func() { agendaLine(d.Format("2"), 14, fg, s.Medium) })
							m.dots(d, 3)
						})
					})
				return
			}
			agendaSlot(a, d, -1).Style(agendaFill())
			ui.Row().Style(s.Width(s.Fill), s.Height(26), s.Align(s.Center), s.NoShrink(true)).PassThrough(true).Children(func() {
				ui.ButtonBase().Label("查看 "+day(d)).KeepFocus().Tooltip("查看 "+day(d)).OnClick(show).
					Style(s.Width(26), s.Height(26), s.Radius(13), s.Background(fill), s.Cursor(s.CursorPointer), s.Hover(s.Background(fill.Mix(ink, .075)))).
					Children(func() { agendaLine(d.Format("2"), 15, fg, s.Medium).Style(s.Font("Georgia")) })
				if d.Day() == 1 {
					agendaLine(d.Format("1 月"), 11, gray, s.Regular)
				}
				settingsSpacer()
				if len(list) > 1 && !a.field.Settings.HideCounts {
					ui.ButtonBase().Label("当天全部记录 "+day(d)).KeepFocus().OnClick(func() { m.showItems(d, list) }).
						Style(s.MinWidth(24), s.Height(24), s.Radius(5), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).
						Children(func() { agendaLine(strconv.Itoa(len(list)), 11, gray, s.Medium) })
				}
			})
			// The minimum desktop row already fits two lines. Only
			// crowded dates depend on the measured viewport height.
			if len(list) <= 2 {
				a.agendaCompactRows(d, list, 2, true)
				return
			}
			viewport := m.timeView.Size()
			ui.DynamicOn(func() int {
				return min(len(list), max(2, (int(viewport.Get().Height)/weeks-38)/26))
			}, func(lines int) { a.agendaCompactRows(d, list, lines, true) })
		})
}

func (a *state) agendaCompactRows(date time.Time, list []agendaItem, lines int, timed bool) {
	m := a.agenda
	for i, it := range list {
		if i == lines-1 && len(list) > lines {
			text := fmt.Sprintf("另有 %d 条", len(list)-i)
			if i == 0 {
				text = fmt.Sprintf("共 %d 条", len(list))
			}
			ui.ButtonBase().Label(day(date)+" "+text).KeepFocus().OnClick(func() { m.showItems(date, list) }).
				Style(s.Width(s.Fill), s.Height(22), s.Padding(0, 6), s.Radius(5), s.Justify(s.Start), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).
				Children(func() { agendaLine(text, 12, deep, s.Medium) })
			break
		}
		tone := it.calendarColor(m.field)
		if it.done {
			tone = dim
		}
		card := calendarCard(tone, tone, true)
		label := it.label(&a.field)
		button := ui.ButtonBase().Label(label).Tooltip(label).KeepFocus().
			Style(s.Width(s.Fill), s.Height(22), s.Radius(5), s.Padding(0, 5), s.Gap(4), s.Justify(s.Start), s.NoShrink(true), s.Overflow(s.Clip),
				s.Background(card.bg), s.Hover(s.Background(card.hover)), s.Cursor(s.CursorPointer)).
			OnClick(func() { m.inspect(it) }).Children(func() {
			if it.minute >= 0 && timed {
				agendaLine(it.when(), 11, card.caption, s.Medium).Style(s.NoShrink(true))
			} else {
				settingsIcon(agendaKinds[it.kind].glyph, 12, tone)
			}
			agendaLine(it.title(&a.field), 12, ink, s.Medium).Style(agendaGrow())
		})
		a.dragAgendaItem(button, it)
	}
}
