package main

import (
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func calendarColumns(width float32) int {
	switch {
	case width >= 930:
		return 4
	case width >= 685:
		return 3
	case width >= 440:
		return 2
	default:
		return 1
	}
}

// Months share a seven-column rhythm and the same colour scale. Changing
// the filter changes both the day values and the per-month total.
func (a *state) calendarYear(g agendaLayout) {
	m := a.agenda
	cols := calendarColumns(g.width - g.side - 2*g.pad)
	m.yearColumns = cols
	first, _ := m.bounds()
	grid := ui.ScrollView().Label("年历").TrackScroll(m.month).Style(agendaVertical(), s.Width(s.Fill))
	m.gridRows(grid, m.month, 12/cols, (int(m.date.Month())-1)/cols, 203, func(r int) {
		ui.Row().Style(s.Width(s.Fill), agendaVertical(), s.Gap(21)).Children(func() {
			for c := range cols {
				m.yearMonth(first.AddDate(0, r*cols+c, 0), !a.field.Settings.HideCounts)
			}
		})
	})
	ui.Row().Style(s.Height(39), s.NoShrink(true), s.Width(s.Fill), s.Gap(5), s.Align(s.Center)).Children(func() {
		if !g.narrow {
			agendaLine("点月份打开月历，点日期进入那一周", 12, gray, s.Regular)
		}
		settingsSpacer()
		agendaLine("记录少", 11, gray, s.Regular)
		for _, count := range []int{0, 1, 2, 4, 8} {
			ui.Box().Style(s.Width(12), s.Height(10), s.Radius(2), s.Background(yearHeat(count)))
		}
		agendaLine("多", 11, gray, s.Regular)
	})
}
func yearHeat(count int) col {
	if isLightPalette() {
		switch {
		case count >= 8:
			return todayInk.Mix(ink, .12)
		case count >= 4:
			return paper.Mix(todayInk, .50)
		case count >= 2:
			return paper.Mix(todayInk, .30)
		case count == 1:
			return paper.Mix(todayInk, .15)
		default:
			return page
		}
	}
	switch {
	case count >= 8:
		return paper.Mix(todayInk, .83)
	case count >= 4:
		return paper.Mix(todayInk, .67)
	case count >= 2:
		return paper.Mix(todayInk, .31)
	case count == 1:
		return paper.Mix(todayInk, .17)
	default:
		return page
	}
}
func (m *agendaState) yearMonth(first time.Time, counts bool) {
	active := m.date.Month() == first.Month()
	total := 0
	end := first.AddDate(0, 1, 0)
	for d := first; d.Before(end); d = d.AddDate(0, 0, 1) {
		total += len(m.visible.days[d])
	}
	fg := body
	if active {
		fg = todayInk
	}
	ui.Column().Style(agendaGrow(), s.Height(s.Fill), s.Gap(2), s.Padding(10, 0, 9)).Children(func() {
		ui.ButtonBase().Label("打开 "+first.Format("2006-01")+" 月历").KeepFocus().OnClick(func() {
			m.shiftMonth(int(first.Month() - m.date.Month()))
			m.switchView("month")
		}).Style(s.Width(s.Fill), s.Height(29), s.Gap(5), s.Padding(0, 4), s.Justify(s.Start), s.Radius(5), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).Children(func() {
			agendaLine(first.Format("1 月"), 15, fg, s.Medium)
			settingsSpacer()
			if total > 0 && counts {
				agendaLine(fmt.Sprintf("%d 条", total), 11.5, gray, s.Regular)
			}
			settingsIcon("right", 12, dim)
		})
		anchor, weeks := agendaMonth(first)
		// Weekday header plus six rows keep adjacent months aligned.
		for r := -1; r < 6; r++ {
			if r >= weeks {
				ui.Box().Style(agendaVertical())
				continue
			}
			ui.Row().Style(s.Width(s.Fill), agendaVertical(), s.Gap(2)).Children(func() {
				for j := range 7 {
					d := anchor.AddDate(0, 0, 7*max(0, r)+j)
					if r == -1 {
						ui.Box().Style(agendaGrow(), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() { agendaLine(agendaWeekday(d), 10.5, calendarQuietText(), s.Regular) })
					} else if d.Month() != first.Month() {
						ui.Box().Style(agendaGrow())
					} else {
						m.yearDate(d, counts)
					}
				}
			})
		}
	})
}
func calendarYearColors(n int, today bool) (bg, fg col) {
	index := 0
	switch {
	case today:
		return calendarText.today.fill, calendarText.today.label
	case n >= 8:
		index = 4
	case n >= 4:
		index = 3
	case n >= 2:
		index = 2
	case n >= 1:
		index = 1
	}
	step := calendarText.heat[index]
	return step.fill, step.label
}
func (m *agendaState) yearDate(d time.Time, counts bool) {
	n := len(m.visible.days[d])
	bg, fg := calendarYearColors(n, d == m.today)
	label := "查看 " + day(d)
	tip := mDateLabel(d)
	if counts {
		tip += fmt.Sprintf("  ·  %d 条", n)
	}
	button := ui.ButtonBase().Label(label).Tooltip(tip).KeepFocus().
		Style(agendaGrow(), s.Height(s.Fill), s.Background(bg), s.Radius(4), s.Hover(s.BorderColor(fg), s.BorderWidth(1)), s.Cursor(s.CursorPointer)).
		OnClick(func() { m.choose(d); m.switchView("week") })
	if d == m.today {
		button.Style(s.Radius(14))
	}
	if d == m.date {
		button.Style(s.BorderWidth(1.5), s.BorderColor(fg))
	}
	button.Children(func() { agendaLine(strconv.Itoa(d.Day()), 11.5, fg, s.Regular) })
}
func mDateLabel(d time.Time) string { return d.Format("1 月 2 日") + "  周" + agendaWeekday(d) }

func (a *state) calendarList(g agendaLayout) {
	m := a.agenda
	begin, n := m.bounds()
	ui.ScrollView().Label("两周日程").TrackScroll(m.month).Style(s.Width(s.Fill), agendaVertical()).Children(func() {
		for i := range n {
			d := begin.AddDate(0, 0, i)
			list := m.visible.days[d]
			if d.Weekday() == time.Monday || i == 0 {
				_, number := d.ISOWeek()
				ui.Row().Style(s.Width(s.Fill), s.Height(48), s.Align(s.Center), s.NoShrink(true), s.Gap(9)).Children(func() {
					agendaLine(fmt.Sprintf("第 %02d 周", number), 13, todayInk, s.Medium)
					w := monday(d)
					agendaLine(w.Format("1.02")+"  –  "+w.AddDate(0, 0, 6).Format("1.02"), 12, gray, s.Regular)
					settingsSpacer()
					agendaAction("展开 "+day(w)+" 这一周", "calendar-days", "周历", func() { m.choose(d); m.switchView("week") })
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.BorderWidth(1, 0, 0, 0), s.BorderColor(edge), s.Padding(8, 0), s.Align(s.Start), s.NoShrink(true)).Children(func() {
				fg := body
				if d == m.today {
					fg = todayInk
				}
				label := "周" + agendaWeekday(d)
				if d == m.today {
					label = "今天"
				}
				ui.ButtonBase().Label("查看 "+day(d)).KeepFocus().OnClick(func() { m.choose(d); m.switchView("day") }).
					Style(s.Height(35), s.MinWidth(69), s.Gap(7), s.Radius(6), s.Padding(0, 5), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer)).
					Children(func() {
						agendaLine(d.Format("02"), 19, fg, s.Regular).Style(s.Font("Georgia"))
						agendaLine(label, 12, fg, s.Medium)
					})
				ui.Column().Style(agendaGrow(), s.Gap(3), s.Padding(0, 6)).Children(func() {
					if len(list) == 0 {
						text := "暂无记录"
						if len(m.all.days[d]) > 0 {
							text = "筛选后无记录"
						}
						agendaLine(text, 12, calendarQuietText(), s.Regular).Style(s.Padding(9, 7))
					}
					for _, it := range list {
						a.calendarListEntry(it, g)
					}
				})
				agendaAction("安排 "+day(d), "plus", "", func() { a.newAgendaEvent(d, m.minute) })
			})
		}
	})
}

func (a *state) calendarListEntry(it agendaItem, g agendaLayout) {
	m := a.agenda
	tone := it.calendarColor(m.field)
	if it.done {
		tone = dim
	}
	label := it.label(&a.field)
	ui.ButtonBase().Label(label).Tooltip(label).KeepFocus().OnClick(func() { m.inspect(it) }).
		Style(s.Width(s.Fill), s.MinHeight(35), s.Padding(6, 8), s.Gap(9), s.Radius(6), s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).
		Children(func() {
			settingsIcon(agendaKinds[it.kind].glyph, 14, tone)
			details := ui.Row().Style(agendaGrow(), s.Gap(9), s.Align(s.Center))
			if g.narrow {
				details.Style(s.Direction(s.Vertical), s.Align(s.Start), s.Gap(2))
			}
			details.Children(func() {
				agendaLine(it.clockRange(), 12, calendarCaption(tone), s.Medium).Style(s.MinWidth(105))
				title := agendaLine(it.title(&a.field), 13.5, ink, s.Medium)
				if !g.narrow {
					title.Style(agendaGrow())
				}
			})
			if it.conflict {
				agendaLine("冲突", 12, todayInk, s.Medium)
			}
		})
}
