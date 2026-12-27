package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Layout, Escape and the dialog host use the same ownership decision. In
// particular, opening a tool from the overflow menu must release the menu's
// modal layer before mounting the new editor in the calendar itself.
func calendarSideTool(kind string) string {
	switch kind {
	case "entry", "zones", "calendars", "calendarTasks", "calendarTask":
		return kind
	}
	return ""
}

func calendarInLayout(kind string) bool { return kind == "quick" || calendarSideTool(kind) != "" }

func (a *state) calendarDialogs() {
	m := a.agenda
	ui.DynamicOn(func() bool { return !calendarInLayout(m.panel.Get()) }, func(dialog bool) {
		if dialog {
			ui.DialogFor(m.panel, a.agendaDialog)
		}
	})
}

func (m *agendaState) backFromTool() bool {
	kind := m.panel.Peek()
	switch kind {
	case "entry":
		m.side.ScrollTo(0, 0)
		m.panel.Set("")
	case "calendarTask":
		m.taskDraft = nil
		m.panel.Set("calendarTasks")
	case "calendarTasks":
		m.panel.Set("calendars")
	case "zones":
		if m.zones != nil && m.zones.editing.Peek() >= 0 {
			m.zones.editing.Set(-1)
		} else {
			m.panel.Set("")
		}
	case "calendars":
		if m.nameDraft != nil {
			m.nameDraft = nil
			m.refresh()
			return true
		}
		m.panel.Set("")
	case "quick":
		m.panel.Set("")
	default:
		return false
	}
	return true
}

func (a *state) calendarSide(kind string, width float32) {
	m := a.agenda
	title := map[string]string{"entry": "记录详情", "calendars": "我的日历", "calendarTask": "待办", "calendarTasks": "待办", "zones": "时区对照"}[kind]
	attrs := s.Of(s.Width(s.Px(width)), s.Height(s.Fill))
	if width == 0 {
		attrs = s.Of(s.Width(s.Fill), agendaVertical())
	}
	ui.Column().Label(title).Style(attrs, s.Background(page), s.NoShrink(true), s.MinWidth(0), s.Padding(0, 16), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true), s.Gap(7), s.Padding(10, 0)).Children(func() {
			if kind == "entry" && len(m.group) > 0 {
				agendaAction("返回明细", "arrow-left", "", func() { m.panel.Set("items") })
			}
			if kind == "calendarTask" || kind == "calendarTasks" {
				agendaAction("返回日历上一级", "arrow-left", "", func() { m.backFromTool() })
			}
			agendaLine(title, 16, ink, s.Semibold).Style(agendaGrow())
			agendaAction("收起日历侧栏", "x", "", func() {
				if kind == "entry" {
					m.side.ScrollTo(0, 0)
				}
				if kind == "calendarTask" {
					m.taskDraft = nil
				}
				if kind == "calendars" {
					m.nameDraft = nil
				}
				m.panel.Set("")
			})
		})
		settingsRule()
		scroll := ui.ScrollView()
		if kind == "entry" {
			scroll.TrackScroll(m.side)
		}
		scroll.Style(s.Width(s.Fill), agendaVertical(), s.Gap(12), s.Padding(13, 0, 26, 0)).Children(func() {
			switch kind {
			case "entry":
				a.agendaDetail(m.selected)
			case "calendars":
				a.manageCalendars()
			case "calendarTasks":
				a.calendarTasksPage()
			case "calendarTask":
				a.calendarTaskEditor()
			case "zones":
				a.timeZonesPage()
			}
		})
	})
}
