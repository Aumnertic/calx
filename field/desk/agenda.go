package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// Calendar navigation lives alongside the field, not in the workspace
// JSON. A trip to an editor must not reset the date or the scroll offset.
type agendaState struct {
	lookup    *calendarLookup
	exchange  *icalExchange
	taskID    string
	taskDraft *taskCalendarDraft
	nameDraft *calendarNameDraft
	zones     *timeZoneDraft
	calendarState
	drag                    *ui.Signal[scheduleGhost]
	targets                 []scheduleTarget
	timeView                ui.Element
	editor                  *scheduleEditor
	field                   *Field
	date, today             time.Time
	view                    string
	wantedDay, minute, zoom int
	returning, showCursor   bool
	filter                  agendaFilter
	all, visible            agendaIndex
	hours, month, side      *ui.ScrollState
	version                 *ui.Signal[int]
	panel                   *ui.Signal[string]
	selected                agendaItem
	group                   []agendaItem
}

func (a *state) openAgenda() {
	date := parseDay(day(a.today))
	view := a.field.Settings.calendarView()
	switch {
	case (a.v.Page == "day" || a.v.Page == "field") && !parseDay(a.v.Day).IsZero():
		date, view = parseDay(a.v.Day), "day"
	case a.v.Page == "field" && !a.v.Week.IsZero() && !monday(a.v.Week).Equal(monday(a.today)):
		date = monday(a.v.Week)
	case a.v.Page == "week":
		p := a.period()
		view = p.unit
		if !p.contains(day(date)) {
			date = p.start
		}
	}
	a.startAgenda(date, view)
}

func (a *state) openAgendaAt(date time.Time) {
	a.startAgenda(parseDay(day(date)), "day")
}

func (a *state) startAgenda(date time.Time, view string) {
	m := &agendaState{
		drag: ui.NewSignal(scheduleGhost{}),
		date: date, today: parseDay(day(a.today)), wantedDay: date.Day(), view: view,
		minute: a.field.Settings.calendarHour() * 60, zoom: 1,
		hours: ui.NewScrollState(), month: ui.NewScrollState(), side: ui.NewScrollState(),
		version: ui.NewSignal(0), panel: ui.NewSignal(""),
	}
	if a.field.Settings.Compact {
		m.zoom = 0
	}
	m.notice = ui.NewSignal("")
	m.listStart = date
	a.agenda = m
	m.reload(&a.field)
	m.firstHour()
	a.open("agenda")
}

func (m *agendaState) reload(f *Field) {
	m.field = f
	m.refreshIndex(f)
	m.visible = m.filter.filter(m.all, f)
	m.inspecting = false
	m.group = nil
	m.selected = agendaItem{}
	m.panel.Set("")
}

func (a *state) returnToAgenda() bool {
	m := a.agenda
	if m == nil || !m.returning || a.modal.Peek() == "agenda" {
		return false
	}
	m.returning = false
	if m.editor != nil && m.editor.scope == scheduleCreate {
		m.createIn = ""
	}
	m.editor = nil
	m.reload(&a.field)
	m.refresh()
	a.open("agenda")
	return true
}

func (m *agendaState) refresh() {
	m.version.Set(m.version.Peek() + 1)
}

func (m *agendaState) choose(d time.Time) {
	if d.Year() < 1 || d.Year() > 9999 {
		return
	}
	changed := m.date != d
	previous := m.date
	m.date = d
	m.ensureListRange()
	if m.field != nil && (previous.Month() != d.Month() || previous.Year() != d.Year()) {
		m.refreshIndex(m.field)
		m.visible = m.filter.filter(m.all, m.field)
	}
	if changed {
		m.inspecting = false
		if m.panel != nil && m.panel.Peek() == "entry" {
			m.panel.Set("")
		}
		m.transition(previous, m.view)
	}
	m.wantedDay = d.Day()
	m.side.ScrollTo(0, 0)
	m.showCursor = false
	if changed && m.view == "day" {
		m.firstHour()
	}
	m.refresh()
}

func (m *agendaState) shiftMonth(n int) {
	want := m.wantedDay
	m.choose(agendaMonthStep(m.date, n, want))
	m.wantedDay = want
	m.month.ScrollTo(0, 0)
}

func (m *agendaState) move(n int) {
	switch m.view {
	case "year":
		m.shiftMonth(n * 12)
	case "list":
		first, _ := m.bounds()
		m.choose(first.AddDate(0, 0, n*14))
		m.month.ScrollTo(0, 0)
	case "month":
		m.shiftMonth(n)
	case "week":
		m.choose(m.date.AddDate(0, 0, 7*n))
	default:
		m.choose(m.date.AddDate(0, 0, n))
	}
}

func (m *agendaState) bounds() (time.Time, int) {
	switch m.view {
	case "year":
		first := span("year", m.date).start
		return first, civilDays(first, first.AddDate(1, 0, 0))
	case "list":
		m.ensureListRange()
		return m.listStart, 14
	case "week":
		return monday(m.date), 7
	case "month":
		first := span("month", m.date).start
		return first, daysBetween(first, first.AddDate(0, 1, 0))
	default:
		return m.date, 1
	}
}

func (m *agendaState) switchView(view string) {
	if m.panel != nil && m.panel.Peek() == "entry" {
		m.backFromTool()
	}
	if m.view == view {
		return
	}
	previous := m.view
	m.view = view
	m.listStart = m.date
	m.hours.ScrollTo(0, 0)
	m.transition(m.date, previous)
	m.inspecting = false
	if (view == "year" || previous == "year") && m.field != nil {
		m.refreshIndex(m.field)
		m.visible = m.filter.filter(m.all, m.field)
	}
	m.showCursor = false
	m.month.ScrollTo(0, 0)
	if view == "day" {
		m.firstHour()
	}
	m.refresh()
}

func (m *agendaState) hourHeight() float32 {
	return [...]float32{48, 64, 88}[m.zoom]
}

func (m *agendaState) zoomTo(z int) {
	if z < 0 || z > 2 || m.zoom == z {
		return
	}
	hour := ui.Untrack(m.hours.Y) / m.hourHeight()
	m.zoom = z
	m.hours.ScrollTo(0, hour*m.hourHeight())
	m.refresh()
}

func (m *agendaState) firstHour() {
	if m.view != "day" {
		return
	}
	first, count := m.bounds()
	earliest := 24 * 60
	for i := range count {
		for _, it := range m.visible.days[first.AddDate(0, 0, i)] {
			if it.minute >= 0 {
				earliest = min(earliest, it.minute)
				break
			}
		}
	}
	start := 8 * 60
	if m.field != nil {
		start = max(0, m.field.Settings.calendarHour()-1) * 60
	}
	if earliest < start+30 || earliest >= start+3*60 && earliest < 24*60 {
		start = max(0, (earliest/60-1)*60)
	}
	m.hours.ScrollTo(0, float32(start)/60*m.hourHeight())
}

func (m *agendaState) moveCursor(delta int) {
	if m.view == "year" {
		m.shiftMonth(max(1, m.yearColumns) * delta)
		return
	}
	if m.view == "list" || m.view == "week" {
		m.choose(m.date.AddDate(0, 0, delta))
		return
	}
	if m.view == "month" {
		m.choose(m.date.AddDate(0, 0, 7*delta))
		return
	}
	m.minute = max(0, min(23*60+30, m.minute+delta*30))
	m.showCursor = true
	y := float32(m.minute) * m.hourHeight() / 60
	m.hours.ScrollTo(0, max(0, y-1.5*m.hourHeight()))
	m.refresh()
}

func (a *state) filterAgenda(next agendaFilter) {
	m := a.agenda
	if m.panel.Peek() == "entry" {
		m.backFromTool()
	}
	m.filter = next
	m.inspecting = false
	m.visible = m.filter.filter(m.all, &a.field)
	m.side.ScrollTo(0, 0)
	m.refresh()
}

func (a *state) newAgendaEvent(date time.Time, minute int) {
	m := a.agenda
	m.panel.Set("")
	m.returning = true
	m.date, m.wantedDay = date, date.Day()
	stamp := day(date)
	if minute >= 0 {
		m.minute = minute
		stamp += " " + agendaClock(minute)
	}
	d := newScheduleEditor(&a.field, scheduleCreate, agendaItem{}, stamp)
	if minute >= 0 && m.placement.Minutes > 0 {
		d.duration(m.placement.Minutes)
		d.initial = ui.Untrack(d.read)
	} else if minute >= 0 && a.field.Settings.EventMinutes > 0 {
		d.duration(a.field.Settings.EventMinutes)
		d.initial = ui.Untrack(d.read)
	}
	a.openSchedule(d)
}

func (a *state) editAgendaEntry(id string, writing bool) {
	if a.field.entry(id) == nil || a.field.Bin[id] != "" {
		return
	}
	m := a.agenda
	m.panel.Set("")
	m.returning = true
	if writing {
		a.writeEntry(id)
	} else {
		a.openRecordedFile(id)
	}
}

func (a *state) agendaRelations(id string) {
	if a.agenda == nil || a.modal.Peek() != "agenda" || a.field.entry(id) == nil || a.field.Bin[id] != "" {
		return
	}
	ref := a.agenda.bookmark()
	a.agenda.panel.Set("")
	a.dismiss()
	if a.origin != nil {
		// Focus has its own back stack. Suspend it so this graph visit
		// returns to the calendar first, then to the original focus.
		ref.focus = &calendarFocusReturn{a.origin, a.trail, a.pins, a.chipStart}
		a.origin, a.trail, a.pins, a.chipStart = nil, nil, nil, 0
	}
	a.v.Calendar = ref
	if a.v.Page == "entity" && a.v.ID == id {
		a.history = append(a.history, a.v)
		a.v.Calendar = nil
		a.v.Selected = ""
		a.animate()
		return
	}
	a.enter(id)
}

func (a *state) agendaWeek() {
	date := a.agenda.date
	ref := a.agenda.bookmark()
	a.agenda.panel.Set("")
	a.dismiss()
	a.v.Calendar = ref
	a.visit("week", "")
	a.v.Period = "week"
	a.v.Pivot = date
	a.v.Week = monday(date)
	a.refresh()
}

func (m *agendaState) inspect(it agendaItem) {
	m.pendingGrid = nil
	if m.panel.Peek() != "items" {
		m.group = nil
	}
	m.choose(it.date)
	m.selected = it
	m.contextChoice = calendarContextChoice{}
	if m.sideShown && len(m.group) == 0 {
		m.inspecting = true
		m.panel.Set("")
		m.refresh()
	} else {
		m.inspecting = false
		m.panel.Set("entry")
	}
}

func (m *agendaState) showItems(date time.Time, list []agendaItem) {
	m.choose(date)
	m.group = list
	m.panel.Set("items")
}

func (m *agendaState) dateLabel() string {
	switch m.view {
	case "year":
		return m.date.Format("2006 年")
	case "list":
		first, _ := m.bounds()
		return first.Format("01.02") + " – " + first.AddDate(0, 0, 13).Format("01.02")
	case "day":
		return m.date.Format("2006 年 1 月 2 日")
	case "month":
		return m.date.Format("2006 年 1 月")
	default:
		start := monday(m.date)
		end := start.AddDate(0, 0, 6)
		if start.Year() != end.Year() {
			return start.Format("2006.01.02") + " – " + end.Format("2006.01.02")
		}
		if start.Month() != end.Month() {
			return start.Format("2006 年 1 月") + " – " + end.Format("1 月")
		}
		return start.Format("2006 年 1 月")
	}
}

func (a *state) agendaKeys() {
	m := a.agenda
	for _, mod := range []ui.Modifiers{ui.Super, ui.Ctrl} {
		ui.Shortcut(mod, ui.KeyZ, func() { a.calendarRestore(true) })
		ui.Shortcut(mod|ui.Shift, ui.KeyZ, func() { a.calendarRestore(false) })
		ui.Shortcut(mod, ui.KeyF, func() { m.panel.Set("calendarSearch") })
		ui.Shortcut(mod, ui.KeySlash, func() { m.panel.Set("help") })
		for _, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5} {
			ui.Shortcut(mod, k, func() { m.switchView(calendarNumberKey(k)) })
		}
	}
	ui.Shortcut(ui.Shift, ui.KeySlash, func() { m.panel.Set("help") })
	for _, bind := range []struct {
		key ui.Key
		fn  func()
	}{
		{ui.KeyP, func() { m.panel.Set("plans") }},
		{ui.KeyC, a.openCalendars},
		{ui.KeyR, a.openReminders},
		{ui.KeyI, a.openICalendar},
		{ui.KeyZ, a.openTimeZones},
		{ui.KeyD, func() { m.switchView("day") }},
		{ui.KeyW, func() { m.switchView("week") }},
		{ui.KeyM, func() { m.switchView("month") }},
		{ui.KeyY, func() { m.switchView("year") }},
		{ui.KeyL, func() { m.switchView("list") }},
		{ui.KeyBackspace, func() { m.outward() }},
		{ui.KeyT, func() { m.choose(m.today); m.firstHour() }},
		{ui.KeyLeft, func() { m.horizontal(-1) }},
		{ui.KeyRight, func() { m.horizontal(1) }},
		{ui.KeyPageUp, func() { m.move(-1) }},
		{ui.KeyPageDown, func() { m.move(1) }},
		{ui.KeyUp, func() { m.moveCursor(-1) }},
		{ui.KeyDown, func() { m.moveCursor(1) }},
	} {
		ui.Shortcut(0, bind.key, bind.fn)
	}
}

func (a *state) agendaPage() {
	if a.agenda == nil {
		return
	}
	m := a.agenda
	ui.DynamicOn(func() bool { return a.modal.Get() == "agenda" && m.panel.Get() == "" }, func(active bool) {
		if active {
			a.agendaKeys()
		}
	})
	a.agendaLayout()
}

func (m *agendaState) selectedLabel() string {
	return fmt.Sprintf("%s  周%s", m.date.Format("1 月 2 日"), agendaWeekday(m.date))
}

func agendaWeekday(t time.Time) string {
	return [...]string{"日", "一", "二", "三", "四", "五", "六"}[t.Weekday()]
}
