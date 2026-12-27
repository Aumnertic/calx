package main

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The horizontal scale always covers the entire civil day. Keep the
// 48 hit regions separate from title layout: captions are often much
// wider than a short appointment, and untimed records have no span.
type weekAxis struct {
	label, allDay, rail float32
	step                int
}

func measureWeek(g agendaLayout) weekAxis {
	width := g.width - 2*g.pad
	if g.side > 0 {
		width -= g.side + 1
	}
	w := weekAxis{label: 92, allDay: min(184, width*.185), step: 3}
	if width < 860 {
		w.label = 78
		w.allDay = 124
	}
	w.rail = width - w.label - w.allDay
	if w.rail >= 950 {
		w.step = 2
	}
	return w
}

const minWeekRowHeight = 64

func (a *state) calendarWeek(g agendaLayout) {
	m := a.agenda
	first := monday(m.date)
	axis := measureWeek(g)
	if !g.narrow {
		ui.Row().Style(s.Width(s.Fill), s.Height(44), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			agendaLine("星期", 12, gray, s.Medium).Style(s.Width(s.Px(axis.label)))
			agendaLine("全天与提醒", 12, gray, s.Medium).Style(s.Width(s.Px(axis.allDay)))
			ui.Row().Style(agendaGrow(), s.Height(33), s.Align(s.Center)).Children(func() {
				for hour := 0; hour <= 24; hour += axis.step {
					fg := gray
					if hour%6 != 0 {
						fg = calendarQuietText()
					}
					r := agendaLine(fmt.Sprintf("%02d", hour), 12, fg, s.Regular).Style(s.Position(s.Absolute), s.Top(9))
					switch hour {
					case 0:
						r.Style(s.Left(0))
					case 24:
						r.Style(s.Right(0))
					default:
						r.Style(s.Left(s.Percent(float32(hour)*100/24)), s.X(-7))
					}
				}
			})
		})
	}
	m.timeView = ui.ScrollView().Label("时间轴").TrackScroll(m.hours).Style(s.Width(s.Fill), agendaVertical())
	if !g.narrow {
		m.targets = make([]scheduleTarget, 0, 7*(1+len(halfHourLabels)))
	}
	m.gridRows(m.timeView, m.hours, 7, civilDays(first, m.date), minWeekRowHeight, func(i int) {
		a.calendarWeekRow(g, axis, first.AddDate(0, 0, i))
	})
	if !g.short && !g.narrow {
		ui.Row().Style(s.Height(37), s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(9)).Children(func() {
			if m.showCursor {
				agendaLine(m.selectedLabel()+"   "+agendaClock(m.minute)+"     ↵  新建日程", 12, todayInk, s.Medium)
			} else {
				agendaLine("拖选一段空白时间新建，拖动已有日程改期", 12, gray, s.Regular)
			}
			settingsSpacer()
			agendaAction("转到本周回顾", "notebook-pen", "本周手记", a.agendaWeek)
		})
	}
}

func (a *state) calendarWeekRow(g agendaLayout, axis weekAxis, d time.Time) {
	m := a.agenda
	active := d == m.date
	bg := paper
	if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		bg = paper.Mix(body, .018)
	}
	if active {
		bg = paper.Mix(todayInk, .055)
	}
	list := m.visible.days[d]
	all, timed := agendaDayParts(list)
	ui.Row().Style(s.Width(s.Fill), agendaVertical(), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), s.BorderColor(edge), s.Background(bg)).Children(func() {
		width := axis.label
		if g.narrow {
			width = 71
		}
		ui.ButtonBase().Label("查看 "+day(d)).Tooltip("查看 "+day(d)).KeepFocus().OnClick(func() { m.focusDate(d) }).
			Style(s.Width(s.Px(width)), s.Height(s.Fill), s.NoShrink(true), s.Gap(7), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).
			Children(func() {
				fg := body
				if active || d == m.today {
					fg = calendarAccentText()
				}
				if active {
					ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(0), s.Top(12), s.Bottom(12), s.Width(2), s.Background(todayInk))
				}
				agendaLine(d.Format("02"), 22, fg, s.Regular).Style(s.Font("Georgia"))
				name := "周" + agendaWeekday(d)
				if d == m.today {
					name = "今天"
				}
				agendaLine(name, 12, fg, s.Medium)
			})
		compact := func(entries []agendaItem, timed bool) {
			if len(entries) <= 2 {
				a.agendaCompactRows(d, entries, 2, timed)
				return
			}
			viewport := m.timeView.Size()
			ui.DynamicOn(func() int { return min(3, max(2, (int(viewport.Get().Height)/7-9)/25)) }, func(lines int) {
				a.agendaCompactRows(d, entries, lines, timed)
			})
		}
		if g.narrow {
			ui.Column().Style(agendaGrow(), s.Height(s.Fill), s.Padding(4), s.Justify(s.Center), s.Gap(3)).Children(func() {
				if len(list) == 0 {
					agendaAction("打开 "+day(d)+" 时间轴", "clock", "安排时间", func() { m.choose(d); m.switchView("day") })
				} else {
					compact(list, true)
				}
			})
			agendaSlot(a, d, -1).Style(s.Width(31), s.Height(35), s.Justify(s.Center), s.Align(s.Center), s.Radius(6)).Children(func() { settingsIcon("plus", 14, gray) })
			return
		}
		ui.Column().Style(s.Width(s.Px(axis.allDay)), s.NoShrink(true), s.Height(s.Fill), s.Padding(4, 10, 4, 0), s.Justify(s.Center), s.Gap(3)).Children(func() {
			agendaSlot(a, d, -1).Style(agendaFill(), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
				if len(all) == 0 {
					agendaLine("＋", 14, calendarQuietText(), s.Regular)
				}
			})
			compact(all, false)
		})
		a.weekRail(d, timed, axis, bg)
	})
}

func (a *state) weekRail(d time.Time, items []agendaItem, w weekAxis, bg col) {
	m := a.agenda
	cursor := m.showCursor && d == m.date
	ui.Row().Style(agendaGrow(), s.Height(s.Fill), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
		slotStyle := s.Of(agendaSlotStyle(), agendaGrow(), s.Height(s.Fill))
		prefix := "新建 " + day(d) + " "
		for j, at := range halfHourLabels {
			minute := j * 30
			target := a.slotButton(d, minute, prefix+at+" 日程", slotStyle)
			if cursor && minute == m.minute {
				target.Style(s.Background(whiteTint(todayInk, .22)))
			}
		}
		// The axis is one drawing. Half-hour targets remain real, named buttons
		// for pointer capture, hover feedback and assistive technology.
		ui.Box().IgnoreInput(true).Style(agendaFill()).Draw(func(p *ui.Painter, area box) {
			mid := area.Y + area.H/2
			p.Fill(b(area.X, mid, area.W, 1), bg.Mix(body, .13), 0)
			minor, major := bg.Mix(body, .20), bg.Mix(body, .4)
			for hour := range 24 {
				h, fg := float32(7), minor
				if hour%w.step == 0 {
					h, fg = 17, major
				}
				if hour%6 == 0 {
					h = 23
				}
				x := area.X + float32(hour)*area.W/24
				p.Fill(b(x, mid-h/2, 1, h), fg, 0)
			}
		})
		if d == m.today {
			a.timeMarker(d, 0, true)
		}
		// Paint the exact time span separately. Multiple nearby titles can
		// share one button without merging their actual start/end points.
		for _, it := range items {
			tone := it.calendarColor(m.field)
			if it.conflict {
				tone = colors["orange"]
			}
			start := float32(it.minute) * w.rail / 1440
			length := max(3, float32(it.finish-it.minute)*w.rail/1440)
			ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(s.Px(start)), s.Top(s.Percent(50)), s.Y(24), s.Width(s.Px(length)), s.Height(3), s.Radius(2), s.Background(tone))
			a.weekResizeHandles(it, w.rail, tone)
		}
		label := min(154, max(106, w.rail*.183))
		footprint := int(math.Ceil(float64((label + 5) * 1440 / w.rail)))
		// A late appointment should still have a readable caption at 23:59.
		positions := weekLabels(items, footprint)
		for _, p := range positions {
			x := float32(p.start) * w.rail / 1440
			ui.Box().Style(s.Position(s.Absolute), s.Left(s.Px(x)), s.Top(s.Percent(50)), s.Y(-20), s.Width(s.Px(label)), s.Height(40)).Children(func() {
				a.agendaTimedButton(d, p.items)
			})
		}
	})
}

type weekLabel struct {
	start int
	items []agendaItem
}

func weekLabels(items []agendaItem, footprint int) []weekLabel {
	var labels []weekLabel
	for _, it := range items {
		start := min(it.minute, 1440-footprint)
		if count := len(labels); count > 0 {
			last := &labels[count-1]
			if start-last.start < footprint {
				last.items = append(last.items, it)
				continue
			}
		}
		labels = append(labels, weekLabel{start: start, items: []agendaItem{it}})
	}
	return labels
}
