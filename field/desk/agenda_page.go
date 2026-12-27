package main

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type agendaLayout struct {
	width, height, pad, side, gutter float32
	narrow, short, tiny              bool
}

func agendaMeasure(size ui.Size) agendaLayout {
	g := agendaLayout{width: size.Width, height: size.Height, pad: 24, gutter: 58,
		narrow: size.Width < 740, short: size.Height < 555, tiny: size.Width < 400}
	if g.width >= 1030 {
		g.side = min(350, max(278, g.width*.235))
	}
	if g.narrow {
		g.pad, g.gutter = 11, 47
	}
	return g
}

func agendaDot(c col, diameter float32) {
	ui.Box().Style(s.Width(s.Px(diameter)), s.Height(s.Px(diameter)), s.Background(c), s.Radius(diameter/2), s.NoShrink(true))
}

func agendaLine(text string, size float32, c col, weight s.Weight) ui.Element {
	return ui.Text(text).Style(s.TextColor(c), s.FontSize(size), s.FontWeight(weight), s.MaxLines(1), s.MinWidth(0))
}

func agendaGrow() s.Attr     { return s.Of(s.Width(0), s.MinWidth(0), s.Grow(1)) }
func agendaVertical() s.Attr { return s.Of(s.Height(0), s.MinHeight(0), s.Grow(1)) }
func agendaFill() s.Attr {
	return s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0))
}
func agendaAction(label, icon, text string, run func()) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(label).KeepFocus().OnClick(run).
		Style(s.Height(31), s.MinWidth(31), s.Padding(0, 7), s.Gap(6), s.Radius(7), s.NoShrink(true),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(white)), s.Pressed(s.Background(border))).
		Children(func() {
			if icon != "" {
				settingsIcon(icon, 16, body)
			}
			if text != "" {
				agendaLine(text, 13, body, s.Medium)
			}
		})
}

func agendaPrimary(label, icon, text string, run func()) ui.Element {
	return agendaAction(label, icon, text, run).Style(s.Background(whiteTint(violet, .16)), s.Hover(s.Background(whiteTint(violet, .27))), s.Padding(0, 10))
}

func (a *state) agendaLayout() {
	m := a.agenda
	assets()
	// Wait for keyup before replacing the browser's text client. Otherwise
	// the same printable key arrives as beforeinput in the new field.
	var pending ui.Key
	root := ui.Column().Style(agendaFill(), s.Background(paper), s.Overflow(s.Clip)).Role(ui.RoleDialog).Label("日历").OnFileDrop(a.drop).
		Focusable().FocusRing(false).OnKey(func(k ui.KeyEvent) bool {
		if k.Mods == 0 && m.panel.Peek() == "" {
			switch k.Key {
			case ui.KeyQ, ui.KeyB, ui.KeyN, ui.KeyG, ui.KeyF:
				pending = k.Key
				return true
			}
		}
		if k.Key != ui.KeyEnter || k.Mods != 0 || calendarInLayout(m.panel.Peek()) {
			return false
		}
		a.calendarInward()
		return true
	}).OnKeyUp(func(k ui.KeyEvent) bool {
		if pending != k.Key || pending == 0 {
			return false
		}
		pending = 0
		if m.panel.Peek() != "" || a.modal.Peek() != "agenda" {
			return false
		}
		switch k.Key {
		case ui.KeyQ:
			a.openCalendarQuick()
		case ui.KeyB:
			m.panel.Set("free")
		case ui.KeyN:
			a.newAgendaEvent(m.date, m.minute)
		case ui.KeyG:
			m.panel.Set("jump")
		case ui.KeyF:
			m.panel.Set("filter")
		}
		return true
	})
	if a.modal.Peek() == "agenda" {
		root.Focus()
	}
	ui.Watch(func() bool { return a.modal.Get() == "agenda" }, func(on, prev bool) {
		if on && !prev && root.Valid() {
			root.Focus()
		}
	})
	root.Children(func() {
		ctx := ui.Current()
		ui.Watch(m.panel.Get, func(current, prior string) {
			if prior == "ical" && current != "ical" {
				m.exchange = nil
			}
			if current == "" && prior != "" {
				// Inline input nodes disappear when the tool closes. Give
				// keyboard navigation back to the calendar after unmount.
				ctx.Post(func() {
					if root.Valid() && a.agenda == m && a.modal.Peek() == "agenda" && m.panel.Peek() == "" {
						root.Focus()
					}
				})
			}
		})
		size := ui.Current().Size()
		ui.Show(func() bool { return m.panel.Get() == "quick" }, a.calendarQuick)
		type sceneKey struct {
			layout  agendaLayout
			version int
			tool    string
		}
		ui.DynamicOn(func() sceneKey {
			return sceneKey{agendaMeasure(size.Get()), m.version.Get(), calendarSideTool(m.panel.Get())}
		}, func(key sceneKey) {
			m.targets = nil
			g := key.layout
			if key.tool != "" && g.side > 0 {
				g.side = min(422, max(342, g.width*.315))
			}
			m.sideShown = g.side > 0
			if !m.sideShown && m.inspecting {
				ui.Current().Post(func() {
					if a.agenda == m && a.modal.Peek() == "agenda" && !m.sideShown && m.inspecting && m.panel.Peek() == "" {
						m.inspecting = false
						m.panel.Set("entry")
					}
				})
			}
			a.agendaHeader(g)
			a.calendarIntentBar()
			settingsRule()
			if key.tool != "" && g.side == 0 {
				a.calendarSide(key.tool, 0)
				return
			}
			m.pendingGrid = nil
			ui.Row().Style(s.Width(s.Fill), agendaVertical()).Children(func() {
				grid := ui.Column().Style(agendaGrow(), s.Height(s.Fill), s.Padding(0, g.pad), s.Overflow(s.Clip))
				a.calendarMotion(grid)
				grid.Children(func() {
					switch m.view {
					case "year":
						a.calendarYear(g)
					case "month":
						a.agendaMonthGrid(g)
					case "week":
						a.calendarWeek(g)
					case "day":
						a.calendarDay(g)
					case "list":
						a.calendarList(g)
					}
				})
				if g.side > 0 {
					ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(edge))
					if key.tool != "" {
						a.calendarSide(key.tool, g.side)
					} else {
						a.agendaAside(g)
					}
				}
			})
		})
		m.showDrag()
		m.calendarNotice()
		a.calendarDialogs()
	})
}

func (a *state) agendaHeader(g agendaLayout) {
	m := a.agenda
	y := float32(15)
	if g.short || g.narrow {
		y = 7
	}
	twoRows := g.width < 905
	origin := a.currentName()
	if origin == "" {
		origin = "原野"
	}
	back, add := origin, "新建日程"
	if v := []rune(back); len(v) > 6 {
		back = string(v[:5]) + "…"
	}
	if g.width < 1060 {
		back = ""
	}
	if g.width < 1030 {
		add = ""
	}
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(8), s.Padding(y, g.pad)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			agendaAction("返回"+origin, "arrow-left", back, a.dismiss)
			if !twoRows {
				writingRule(true)
				a.agendaNav()
			}
			date := m.dateLabel()
			sz := float32(21)
			if g.width < 920 {
				sz = 17
			}
			if g.width < 500 {
				date = m.date.Format("2006 年 1 月")
				if m.view == "day" {
					date = m.date.Format("01.02 周") + agendaWeekday(m.date)
				}
				if m.view == "year" {
					date = m.dateLabel()
				}
			}
			ui.ButtonBase().Label("跳转日期").KeepFocus().Tooltip("跳转日期   G").OnClick(func() { m.panel.Set("jump") }).
				Style(s.Gap(4), s.Padding(4, 5), s.MinWidth(0), s.Radius(6), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).Children(func() {
				agendaLine(date, sz, ink, s.Medium).Style(s.Font("Georgia"))
				if !g.tiny {
					settingsIcon("chevron-down", 13, gray)
				}
			})
			if m.view == "week" && g.width >= 1160 {
				_, n := m.date.ISOWeek()
				agendaLine(fmt.Sprintf("第 %d 周", n), 13, gray, s.Regular)
			}
			settingsSpacer()
			if !twoRows {
				m.tabs(g)
				writingRule(true)
			}
			if g.width >= 1160 {
				agendaAction("日程提醒", "bell", "", a.openReminders).Tooltip("日程提醒   R")
			}
			if g.width >= 510 {
				agendaAction("搜索日历", "search", "", func() { m.panel.Set("calendarSearch") })
			}

			if g.width >= 1190 {
				agendaAction("管理日历", "calendar-days", "", a.openCalendars).Tooltip("管理日历与待办   C")
			}
			if g.width >= 1190 {
				agendaAction("日历文件", "files", "", a.openICalendar).Tooltip("日历文件   I")
			}
			filters := agendaAction("筛选日历", "list-filter", "", func() { m.panel.Set("filter") })
			if m.filter != (agendaFilter{}) {
				filters.Style(s.Background(whiteTint(violet, .18)))
			}
			agendaAction("更多日历操作", "more", "", func() { m.panel.Set("overflow") })
			agendaAction("新建日程", "plus", add, func() { a.newAgendaEvent(m.date, m.minute) }).Style(s.Background(paper.Mix(todayInk, .15)), s.Hover(s.Background(paper.Mix(todayInk, .24))))
		})
		if twoRows {
			ui.Row().Style(s.Width(s.Fill), s.Gap(2), s.Align(s.Center)).Children(func() {
				a.agendaNav()
				settingsSpacer()
				m.tabs(g)
			})
		}
		if !g.narrow || !g.short && g.width >= 425 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(3), s.Align(s.Center)).Children(func() {
				start, n := m.bounds()
				counts := m.visible.count(start, n)
				for i := range agendaKinds {
					a.agendaChip(agendaKind(i), counts[i], g)
				}
				settingsSpacer()
				if g.width >= 715 {
					if m.filter.query != "" {
						agendaAction("清除日历搜索", "x", shortAgendaText(m.filter.query, 8), func() { next := m.filter; next.query = ""; a.filterAgenda(next) })
					} else if m.view == "day" {
						agendaAction("缩小时间刻度", "minus", "", func() { m.zoomTo(m.zoom - 1) }).Disabled(m.zoom == 0)
						agendaAction("放大时间刻度", "plus", "", func() { m.zoomTo(m.zoom + 1) }).Disabled(m.zoom == 2)
					}
					if g.side == 0 {
						agendaAction("当日明细", "list", "", func() { m.showItems(m.date, m.visible.days[m.date]) })
					}
					writingRule(true)
				}
				a.calendarTools(g)
			})
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Gap(3), s.Align(s.Center)).Children(func() {
				agendaAction("本周待安排", "clock", "待安排", func() { m.panel.Set("plans") })
				agendaAction("当日明细", "list", m.date.Format("1 月 2 日"), func() { m.showItems(m.date, m.visible.days[m.date]) })
				settingsSpacer()
				a.calendarTools(g)
			})
		}
	})
}

func (a *state) calendarTools(g agendaLayout) {
	m := a.agenda
	quick, free := "快速录入", "找空档"
	if g.width < 590 {
		quick, free = "", ""
	}
	if g.width >= 1030 && len(a.field.pendingWeek(m.date)) > 0 {
		agendaAction("本周待安排", "calendar-clock", "待安排", func() { m.panel.Set("plans") })
	}
	if g.width >= 840 {
		agendaAction("从条目安排", "link", "安排条目", func() { m.panel.Set("intent") })
	} else if g.width >= 350 {
		agendaAction("从条目安排", "link", "", func() { m.panel.Set("intent") })
	}
	agendaAction("找空档", "clock", free, func() { m.panel.Set("free") }).Tooltip("找空档   B")
	agendaAction("快速录入日程", "square-pen", quick, func() { m.panel.Set("quick") }).Tooltip("快速录入日程   Q")
}

func shortAgendaText(text string, n int) string {
	line, _, _ := strings.Cut(text, "\n")
	rs := []rune(line)
	if len(rs) <= n {
		return line
	}
	return string(rs[:n]) + "…"
}

func (a *state) agendaNav() {
	m := a.agenda
	unit := map[string]string{"day": "一天", "week": "一周", "month": "一个月", "year": "一年", "list": "两周"}[m.view]
	agendaAction("上"+unit, "left", "", func() { m.move(-1) })
	agendaAction("回到今天", "", "今天", func() { m.choose(m.today); m.firstHour() }).Style(s.BorderWidth(1), s.BorderColor(border))
	agendaAction("下"+unit, "right", "", func() { m.move(1) })
}

var calendarViews = []struct{ mode, label, key string }{
	{"year", "年", "Y"}, {"month", "月", "M"}, {"week", "周", "W"}, {"day", "日", "D"}, {"list", "日程", "L"},
}

func (m *agendaState) tabs(g agendaLayout) {
	ui.Row().Style(s.Gap(1), s.NoShrink(true)).Children(func() {
		for _, t := range calendarViews {
			active := m.view == t.mode
			fg := gray
			if active {
				fg = todayInk
			}
			w := float32(39)
			if g.narrow {
				w = 32
			}
			if t.mode == "list" {
				w += 13
			}
			ui.ButtonBase().Role(ui.RoleTab).Label(t.label+"视图").AccessSelected(active).KeepFocus().Tooltip(t.label+"视图   "+t.key).
				OnClick(func() { m.switchView(t.mode) }).Style(s.Width(s.Px(w)), s.Height(31), s.Radius(5), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer)).
				Children(func() {
					agendaLine(t.label, 14, fg, s.Medium)
					if active {
						ui.Box().Style(s.Position(s.Absolute), s.Left(8), s.Right(8), s.Bottom(0), s.Height(1.5), s.Background(todayInk))
					}
				})
		}
	})
}

func (a *state) agendaChip(k agendaKind, count int, g agendaLayout) {
	m := a.agenda
	info := agendaKinds[k]
	on := m.filter.enabled(k)
	fg, dot := body, colors[info.tone]
	if !on {
		fg, dot = dim, border
	}
	ui.ButtonBase().Role(ui.RoleCheckBox).Checked(on).Label("显示"+info.label).KeepFocus().
		OnClick(func() { next := m.filter; next.hidden ^= 1 << k; a.filterAgenda(next) }).
		Style(s.Padding(4, 7), s.Gap(6), s.Cursor(s.CursorPointer), s.Radius(6), s.Hover(s.Background(white))).
		Children(func() {
			agendaDot(dot, 7)
			agendaLine(info.label, 12.5, fg, s.Medium)
			if on && g.width >= 480 && !a.field.Settings.HideCounts {
				agendaLine(strconv.Itoa(count), 12, gray, s.Regular)
			}
		})
}

func (a *state) agendaAside(g agendaLayout) {
	m := a.agenda
	ui.ScrollView().Label("当日明细").TrackScroll(m.side).
		Style(s.Width(s.Px(g.side)), s.Height(s.Fill), s.Padding(20, 18), s.Gap(15), s.Background(page), s.NoShrink(true)).
		Children(func() {
			if m.inspecting {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					agendaAction("返回当天", "arrow-left", "返回当天", m.closeInspector)
					settingsSpacer()
					agendaLine("记录详情", 12, gray, s.Regular)
				})
				settingsRule()
				ui.Column().Style(s.Width(s.Fill), s.Gap(15), s.NoShrink(true), a.writingMotion()).Children(func() { a.agendaDetail(m.selected) })
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(11), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				fg := ink
				if m.date == m.today {
					fg = todayInk
				}
				agendaLine(m.date.Format("02"), 44, fg, s.Regular).Style(s.Font("Georgia"))
				ui.Column().Style(s.Gap(3)).Children(func() {
					agendaLine("星期"+agendaWeekday(m.date), 14, body, s.Medium)
					agendaLine(m.date.Format("2006 年 1 月"), 12, gray, s.Regular)
				})
				settingsSpacer()
				if m.view != "day" {
					agendaAction("查看当天", "expand", "", func() { m.switchView("day") })
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
				agendaAction("当天新建日程", "plus", "日程", func() { a.newAgendaEvent(m.date, m.minute) }).Style(s.Background(insetColor))
				agendaAction("记录当天活动", "square-pen", "记活动", func() { a.calendarActivity("") }).Style(s.Background(insetColor))
			})
			settingsRule()
			list := m.visible.days[m.date]
			if len(list) == 0 {
				text := "这一天还没有记录"
				if len(m.all.days[m.date]) != 0 {
					text = "这一天没有符合筛选的记录"
				}
				agendaLine(text, 13, gray, s.Regular)
			}
			a.agendaList(list)
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true), s.NoShrink(true)).Children(func() {
				for _, dir := range []int{-1, 1} {
					target, ok := m.visible.nearby(m.date, dir)
					if !ok {
						continue
					}
					label, icon := "前一日", "left"
					if dir > 0 {
						label, icon = "后一日", "right"
					}
					agendaAction("有记录的"+label+" · "+day(target), icon, target.Format("1 月 2 日"), func() { m.choose(target); m.firstHour() })
				}
			})
			settingsRule()
			a.weekPlanSidebar()
			if j := a.field.Board.Periods[weekKey(m.date)]; j.Outlook != "" {
				agendaLine("这一周想做的事", 12, todayInk, s.Medium)
				ui.Text(j.Outlook).Style(s.FontSize(13), s.TextColor(body), s.LineHeight(1.55), s.Width(s.Fill), s.MaxLines(5))
			}
			agendaAction("查看本周回顾", "notebook-pen", "本周展望与回顾", a.agendaWeek)
			title := "回顾这一周"
			if m.view == "year" {
				title = "回顾这一年"
			} else if m.view == "month" {
				title = "回顾这个月"
			}
			agendaAction(title, "history", title, func() { m.panel.Set(""); a.openCalendarReview(m.view, m.date) })
		})
}

func (a *state) calendarActivity(clock string) {
	m := a.agenda
	m.returning = true
	stamp := day(m.date)
	if clock != "" {
		stamp += " " + clock
	}
	a.startPage("activity", stamp)
}
