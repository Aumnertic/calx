package main

import (
	"fmt"
	"math"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Scroll views measure content at unbounded height. A spacer sets the
// scroll extent on short windows. The grid fills the viewport otherwise.
// Give each row equal flex so the first measurement never replaces the
// buttons, scroll bindings or hit targets for an entire page.
func (m *agendaState) gridRows(grid ui.Element, scroll *ui.ScrollState, rows, selected, minHeight int, draw func(int)) {
	height := s.Px(float32(rows * minHeight))
	grid.Children(func() {
		ui.Box().IgnoreInput(true).Style(s.Height(height), s.NoShrink(true))
		m.revealRow(grid, scroll, selected, minHeight)
		ui.Column().Style(agendaFill(), s.MinHeight(height)).Children(func() {
			for row := range rows {
				draw(row)
			}
		})
	})
}

func agendaDates(first time.Time, n int) []time.Time {
	dates := make([]time.Time, n)
	for i := range dates {
		dates[i] = first.AddDate(0, 0, i)
	}
	return dates
}

func agendaDayParts(list []agendaItem) (allDay, timed []agendaItem) {
	i := 0
	for i < len(list) && list[i].minute < 0 {
		i++
	}
	return list[:i], list[i:]
}

func (a *state) calendarDay(g agendaLayout) {
	m := a.agenda
	m.targets = make([]scheduleTarget, 0, 1+len(halfHourLabels))
	start := monday(m.date)
	ui.Row().Style(s.Width(s.Fill), s.Height(55), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		for i := range 7 {
			d := start.AddDate(0, 0, i)
			active := d == m.date
			fg := body
			if d == m.today || active {
				fg = calendarAccentText()
			}
			ui.ButtonBase().Label("查看 "+day(d)).Tooltip(day(d)).KeepFocus().OnClick(func() { m.choose(d) }).
				Style(agendaGrow(), s.Height(s.Fill), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).Children(func() {
				labels := ui.Row().Style(s.Gap(8), s.Align(s.Center))
				if g.narrow {
					labels.Style(s.Direction(s.Vertical), s.Gap(1))
				}
				labels.Children(func() {
					agendaLine("周"+agendaWeekday(d), 12, gray, s.Regular)
					agendaLine(strconv.Itoa(d.Day()), 17, fg, s.Medium).Style(s.Font("Georgia"))
					if !g.narrow {
						m.dots(d, 3)
					}
				})
				if active {
					ui.Box().Style(s.Position(s.Absolute), s.Left(5), s.Right(5), s.Bottom(0), s.Height(1.5), s.Background(todayInk))
				}
			})
		}
	})
	a.agendaDayStrip(g, []time.Time{m.date})
	h := m.hourHeight()
	cols := 2
	if g.width < 550 {
		cols = 1
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(35), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		agendaLine("时间", 12, gray, s.Medium).Style(s.Width(s.Px(g.gutter)))
		if cols == 2 {
			agendaLine("计划", 13, calendarCaption(colors["purple"]), s.Medium).Style(agendaGrow())
			agendaLine("实际活动", 13, calendarCaption(colors["mint"]), s.Medium).Style(agendaGrow())
		} else {
			agendaLine("日程与活动", 12, body, s.Medium)
			settingsSpacer()
			agendaAction("记录当天活动", "square-pen", "记活动", func() { a.calendarActivity("") })
		}
	})
	w := (g.width - g.side - 2*g.pad - g.gutter) / float32(cols)
	m.timeView = ui.ScrollView().Label("时间轴").TrackScroll(m.hours).Style(s.Width(s.Fill), agendaVertical())
	m.timeView.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Px(24*h+43)), s.NoShrink(true)).Children(func() {
			ui.Column().Style(s.Width(s.Px(g.gutter)), s.NoShrink(true), s.Height(s.Fill)).Children(func() {
				for i := range 24 {
					agendaLine(halfHourLabels[i*2], 12, gray, s.Regular).Style(s.Position(s.Absolute), s.Left(1), s.Top(s.Px(float32(i)*h+3)))
				}
			})
			for i := range cols {
				a.agendaHours(m.date, h, w, cols, i)
			}
		})
	})
}

func (m *agendaState) dots(date time.Time, limit int) {
	ui.Row().Style(s.Height(5), s.Align(s.Center), s.Gap(3)).Children(func() {
		seen := [agendaKindCount]bool{}
		for _, it := range m.visible.days[date] {
			if seen[it.kind] {
				continue
			}
			seen[it.kind] = true
			agendaDot(it.calendarColor(m.field), 4)
			limit--
			if limit == 0 {
				break
			}
		}
	})
}

func (a *state) agendaDayStrip(g agendaLayout, dates []time.Time) {
	m := a.agenda
	lines := 1
	for _, d := range dates {
		list, _ := agendaDayParts(m.visible.days[d])
		lines = max(lines, len(list))
	}
	lines = min(lines, 3)
	if g.short {
		lines = 1
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Px(float32(lines*25+9))), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		agendaLine("全天", 12, gray, s.Regular).Style(s.Width(s.Px(g.gutter)), s.NoShrink(true))
		for _, d := range dates {
			list, _ := agendaDayParts(m.visible.days[d])
			ui.Column().Style(agendaGrow(), s.Height(s.Fill), s.Padding(5, 3), s.Gap(3), s.BorderWidth(0, 0, 0, 1), s.BorderColor(edge)).Children(func() {
				agendaSlot(a, d, -1).Style(agendaFill())
				a.agendaCompactRows(d, list, lines, false)
			})
		}
	})
}

var halfHourLabels = func() (labels [48]string) {
	for slot := range labels {
		labels[slot] = agendaClock(slot * 30)
	}
	return labels
}()

func agendaSlotStyle() s.Attr {
	return s.Of(s.Cursor(s.CursorPointer), s.Hover(s.Background(whiteTint(violet, .11))))
}

// The day number and the empty space have different actions. Never put
// the new-event click handler on an ancestor of an existing event.
func agendaSlot(a *state, d time.Time, minute int) ui.Element {
	at := "全天"
	if minute >= 0 {
		at = agendaClock(minute)
	}
	label := "新建 " + day(d) + " " + at + " 日程"
	return a.slotButton(d, minute, label, agendaSlotStyle())
}

func (a *state) slotButton(d time.Time, minute int, label string, style s.Attr) ui.Element {
	el := ui.Box().Role(ui.RoleButton).Label(label).Tooltip(label).Style(style)
	m := a.agenda
	target := scheduleTarget{el: el, date: d, minute: minute}
	m.targets = append(m.targets, target)
	a.calendarSelection(target)
	return el
}

func (a *state) agendaHours(d time.Time, hour, width float32, cols, colIndex int) {
	m := a.agenda
	bg := paper
	if d == m.date {
		bg = page
	}
	_, all := agendaDayParts(m.visible.days[d])
	timed := make([]agendaItem, 0, len(all))
	for _, it := range all {
		if cols == 1 || (it.kind == agendaActivity) == (colIndex == 1) {
			timed = append(timed, it)
		}
	}
	if colIndex == 1 {
		bg = paper
	}
	const cardHeight = 39
	footprint := int(math.Ceil(float64(cardHeight+3) * 60 / float64(hour)))
	placements := agendaPlace(timed, footprint, max(1, int(width/85)))
	ui.Column().Style(agendaGrow(), s.Height(s.Fill), s.BorderWidth(0, 0, 0, 1), s.BorderColor(edge), s.Background(bg), s.Overflow(s.Clip)).Children(func() {
		// Decode the two line styles once per column, including the hover
		// color. Building a separate style layer for each cell is costly.
		prefix := "新建 " + day(d) + " "
		base := agendaSlotStyle()
		if colIndex != 0 {
			prefix = "记录 " + day(d) + " "
			base = s.Of(s.Cursor(s.CursorPointer), s.Hover(s.Background(whiteTint(colors["mint"], .09))))
		}
		style := func(line col) s.Attr {
			return s.Of(base, s.Height(s.Px(hour/2)), s.Width(s.Fill), s.NoShrink(true), s.BorderWidth(1, 0, 0, 0), s.BorderColor(line))
		}
		full := edge
		if isLightPalette() {
			full = edge.Mix(body, .08)
		}
		rows := [2]s.Attr{style(full), style(bg.Mix(border, .37))}
		for slot, at := range halfHourLabels {
			minute := slot * 30
			var cell ui.Element
			if colIndex == 0 {
				cell = a.slotButton(d, minute, prefix+at+" 日程", rows[slot%2])
			} else {
				label := prefix + at + " 活动"
				cell = ui.Box().Role(ui.RoleButton).Label(label).Tooltip(label).OnClick(func() { a.calendarActivity(at) }).Style(rows[slot%2])
			}
			if colIndex == 0 && m.showCursor && d == m.date && minute == m.minute {
				cell.Style(s.Background(whiteTint(violet, .15)), s.BorderWidth(1), s.BorderColor(violet), s.Radius(4), s.Padding(4)).
					Children(func() { agendaLine(at, 12, ink, s.Medium) })
			}
		}
		for _, p := range placements {
			start := p.items[0].minute
			height := max(float32(cardHeight), float32(p.items[0].finish-start)*hour/60-2)
			ui.Box().Style(s.Position(s.Absolute), s.Left(s.Percent(100*float32(p.lane)/float32(p.lanes))),
				s.Width(s.Percent(100/float32(p.lanes))), s.Height(s.Px(height)),
				s.Top(s.Px(float32(start)*hour/60)), s.Padding(0, 3)).Children(func() {
				a.agendaTimedButton(d, p.items)
				if len(p.items) == 1 {
					a.dayResizeHandles(p.items[0], height)
				}
			})
		}
		if d == m.today {
			a.timeMarker(d, hour, false)
		}
	})
}

func (a *state) agendaTimedButton(d time.Time, items []agendaItem) {
	m := a.agenda
	it := items[0]
	title, caption, label := it.title(&a.field), it.clockRange(), it.label(&a.field)
	tint := it.calendarColor(m.field)
	if it.done {
		tint = dim
	}
	warn := false
	for _, card := range items {
		warn = warn || card.conflict
	}
	if len(items) > 1 {
		label = fmt.Sprintf("%s %s 附近 %d 条记录", day(d), caption, len(items))
		caption += fmt.Sprintf("  +%d", len(items)-1)
	}
	line := tint
	if warn {
		line = colors["orange"]
		caption += "  冲突"
	}
	card := calendarCard(tint, line, false)
	button := ui.ButtonBase().Label(label).Tooltip(label).KeepFocus().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Start), s.Background(card.bg), s.BorderWidth(0, 0, 0, 2), s.BorderColor(line),
			s.Radius(6), s.Padding(2, 6), s.Justify(s.Start), s.Hover(s.Background(card.hover)), s.Cursor(s.CursorPointer), s.Overflow(s.Clip)).
		OnClick(func() {
			if len(items) > 1 {
				m.showItems(d, items)
			} else {
				m.inspect(it)
			}
		}).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
			agendaLine(caption, 11, card.caption, s.Medium).Style(s.Width(s.Fill))
			agendaLine(title, 12.5, ink, s.Medium).Style(s.Width(s.Fill))
		})
	})
	if len(items) == 1 {
		a.dragAgendaItem(button, it)
	}
}
