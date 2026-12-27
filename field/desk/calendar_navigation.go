package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// One focal day survives a change of scale. Keep the return trip separate
// from the serialized field. Storing scroll signals here would retain UI trees.
type calendarState struct {
	pendingGrid           *calendarScrollPosition
	contextChoice         calendarContextChoice
	quickSeed, createIn   string
	notice                *ui.Signal[string]
	planSheet             *weekPlanSheet
	placement             WeekPlan
	intent                string
	inspecting, sideShown bool
	rangeCells            []box
	listStart             time.Time
	yearColumns           int
	dx, dy                float32
}
type calendarScrollPosition struct{ hours, month float32 }
type calendarFocusReturn struct {
	origin      *location
	trail, pins []string
	chipStart   int
}
type calendarBookmark struct {
	focus                   *calendarFocusReturn
	contextChoice           calendarContextChoice
	entrySide               bool
	group                   []calendarOccurrence
	placement               WeekPlan
	intent                  string
	date, listStart         time.Time
	view                    string
	filter                  agendaFilter
	minute, zoom, wantedDay int
	hours, month, side      float32
	inspecting, showCursor  bool
	selected                agendaItem
}

func (m *agendaState) refreshIndex(f *Field) {
	if m.view == "year" {
		first := span("year", m.date).start
		m.all = agendaRecordsBetween(f, first, first.AddDate(1, 0, 0))
	} else {
		m.all = agendaRecords(f, m.date)
	}
}

func calendarDepth(view string) int {
	switch view {
	case "year":
		return 0
	case "month":
		return 1
	case "day":
		return 3
	default:
		return 2
	}
}

func (m *agendaState) transition(previous time.Time, from string) {
	m.dx, m.dy = 0, 0
	if from != m.view {
		m.dy = 12
		if calendarDepth(m.view) < calendarDepth(from) {
			m.dy = -12
		}
		return
	}
	start, n := m.bounds()
	if !previous.Before(start) && previous.Before(start.AddDate(0, 0, n)) {
		return
	}
	m.dx = 18
	if m.date.Before(previous) {
		m.dx = -18
	}
}

// The header, row and grid mount together. An Enter transition on a child
// of a new row is suppressed by MyGo, so give each new grid its own clock.
// A second navigation disposes the previous clock with its grid.
func (a *state) calendarMotion(grid ui.Element) {
	m := a.agenda
	dx, dy := m.dx, m.dy
	m.dx, m.dy = 0, 0
	if dx == 0 && dy == 0 || a.field.Settings.ReducedMotion || ui.Untrack(ui.Current().Preferences).ReduceMotion {
		return
	}
	travel := ui.Keyframes([]ui.Keyframe{{Value: 1}, {At: controlMotion, Value: 0, Ease: ui.EaseOut}})
	grid.Style(ui.LivePose(func() s.Transform {
		left := travel.Get()
		return s.Transform{X: dx * left, Y: dy * left}
	}), ui.LiveOpacity(func() float32 { return 1 - .42*travel.Get() }))
	movingContent(grid, func() bool { return !travel.Settled() })
}

func (m *agendaState) horizontal(delta int) {
	switch m.view {
	case "year":
		m.shiftMonth(delta)
	case "week":
		m.minute = max(0, min(1410, m.minute+30*delta))
		m.showCursor = true
		m.refresh()
	default:
		m.choose(m.date.AddDate(0, 0, delta))
	}
}
func (m *agendaState) outward() {
	switch m.view {
	case "day", "list":
		m.switchView("week")
	case "week":
		m.switchView("month")
	case "month":
		m.switchView("year")
	}
}
func (a *state) calendarInward() {
	m := a.agenda
	if m.showCursor && (m.view == "week" || m.view == "day") {
		a.newAgendaEvent(m.date, m.minute)
		return
	}
	switch m.view {
	case "year":
		m.switchView("month")
	case "month":
		m.switchView("week")
	case "week", "list":
		m.switchView("day")
	default:
		m.showItems(m.date, m.visible.days[m.date])
	}
}
func (m *agendaState) focusDate(d time.Time) {
	open := m.date == d || !m.sideShown
	m.choose(d)
	if open {
		m.switchView("day")
	}
}
func (m *agendaState) bookmark() *calendarBookmark {
	b := &calendarBookmark{
		contextChoice: m.contextChoice, entrySide: m.panel.Peek() == "entry",
		placement: m.placement, intent: m.intent, date: m.date, listStart: m.listStart, view: m.view, filter: m.filter, minute: m.minute, zoom: m.zoom, wantedDay: m.wantedDay,
		hours: ui.Untrack(m.hours.Y), month: ui.Untrack(m.month.Y), side: ui.Untrack(m.side.Y),
		inspecting: m.inspecting || m.panel.Peek() == "entry", showCursor: m.showCursor, selected: m.selected,
	}
	if b.entrySide {
		// On phones an inline detail replaces the grid. ScrollTo is
		// deferred until TrackScroll mounts again. If another graph is
		// opened first, don't overwrite that request with an unbound Y.
		if p := m.pendingGrid; p != nil && !m.sideShown {
			b.hours, b.month = p.hours, p.month
		}
		for _, it := range m.group {
			b.group = append(b.group, it.calendarOccurrence())
		}
	}
	return b
}
func (a *state) resumeCalendar() {
	b := a.v.Calendar
	if b == nil {
		return
	}
	a.v.Calendar = nil
	if focus := b.focus; focus != nil {
		a.origin, a.trail, a.pins, a.chipStart = focus.origin, focus.trail, focus.pins, focus.chipStart
	}
	a.startAgenda(b.date, b.view)
	m := a.agenda
	a.filterAgenda(b.filter)
	m.minute, m.zoom, m.wantedDay = b.minute, b.zoom, b.wantedDay
	m.listStart = b.listStart
	m.intent = b.intent
	m.placement = b.placement
	m.showCursor = b.showCursor
	m.hours.ScrollTo(0, b.hours)
	m.month.ScrollTo(0, b.month)
	m.side.ScrollTo(0, b.side)
	if b.inspecting {
		m.restoreCalendarInspection(b)
	}
	m.refresh()
}
func (a *state) calendarEscape() bool {
	if a.modal.Peek() != "agenda" || a.agenda == nil {
		return false
	}
	m := a.agenda
	if m.backFromTool() {
		return true
	}
	if m.panel.Peek() != "" || !m.inspecting {
		return false
	}
	m.closeInspector()
	return true
}
func (m *agendaState) closeInspector() {
	m.inspecting = false
	m.side.ScrollTo(0, 0)
	m.refresh()
}

// Selecting a row in the two-week list must not make it jump to the top.
func (m *agendaState) ensureListRange() {
	if m.view != "list" {
		return
	}
	if m.listStart.IsZero() || m.date.Before(m.listStart) || !m.date.Before(m.listStart.AddDate(0, 0, 14)) {
		m.listStart = m.date
		if m.month != nil {
			m.month.ScrollTo(0, 0)
		}
	}
}
