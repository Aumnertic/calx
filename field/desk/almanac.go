package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// The field is a window on a week. A record has at most one appearance
// per day, even if the same review, deadline and event share a date.
// A calendar mark describes a record, never the absence of work.
type weekEntry struct {
	id, kind, date, at, summary, title string
	priority                           int
}
type dayPage struct {
	date                           time.Time
	items                          []weekEntry
	activities, scheduled, reviews int
}
type weekPage struct {
	plans                              []WeekPlan
	first, end                         time.Time
	days                               [7]dayPage
	direction, directionID, reflection string
	next, progress                     []weekEntry
	pending                            int
}
type almanac struct {
	week                   weekPage
	weekStart, dateChanged time.Time
	previousDay            string
	offset                 int
	direction              float32
}

func (p *dayPage) add(item weekEntry) {
	for i := range p.items {
		v := &p.items[i]
		if v.id != item.id {
			continue
		}
		if item.priority < v.priority {
			*v = item
		}
		return
	}
	p.items = append(p.items, item)
}
func (p *dayPage) finish() {
	slices.SortStableFunc(p.items, func(a, b weekEntry) int {
		if a.at != b.at {
			return cmp.Compare(a.at, b.at)
		}
		return cmp.Compare(a.priority, b.priority)
	})
	for _, item := range p.items {
		switch item.kind {
		case "activity":
			p.activities++
		case "event":
			p.scheduled++
		default:
			p.reviews++
		}
	}
}
func (p dayPage) description() string {
	var parts []string
	if p.activities != 0 {
		parts = append(parts, fmt.Sprintf("%d 条活动", p.activities))
	}
	if p.scheduled != 0 {
		parts = append(parts, fmt.Sprintf("%d 项日程", p.scheduled))
	}
	if p.reviews != 0 {
		parts = append(parts, fmt.Sprintf("%d 项提醒", p.reviews))
	}
	if len(parts) == 0 {
		return "没有记录"
	}
	return strings.Join(parts, "  ·  ")
}

func firstThought(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "```") {
			continue
		}
		line = strings.TrimSpace(strings.TrimLeft(line, "#>*-· \t"))
		if line != "" {
			return line
		}
	}
	return ""
}

// Calendar dates from imported sources retain the author's civil day.
// Never substitute the import time for the day on which something happened.
func calendarStamp(raw string) (string, string) {
	if len(raw) < 10 || parseDay(raw).IsZero() {
		return "", ""
	}
	if len(raw) >= 16 && (raw[10] == 'T' || raw[10] == ' ') {
		if _, err := time.Parse("15:04", raw[11:16]); err == nil {
			return raw[:10], raw[11:16]
		}
	}
	return raw[:10], ""
}
func (f *Field) nextReview(e Entry, latest map[string]string) string {
	if e.Review != "" {
		return e.Review
	}
	if e.ReviewEvery < 1 || e.ReviewEvery > 3660 {
		return ""
	}
	base := parseDay(max(cmp.Or(latest[e.ID], e.At), e.ReviewedAt))
	if base.IsZero() {
		return ""
	}
	return day(base.AddDate(0, 0, e.ReviewEvery))
}

func (f *Field) weekPage(start, today time.Time) weekPage {
	start = monday(start)
	w := weekPage{first: start, end: start.AddDate(0, 0, 7), plans: f.pendingWeek(start)}
	for i := range w.days {
		w.days[i].date = start.AddDate(0, 0, i)
	}
	j := f.Board.Periods[weekKey(start)]
	w.direction = firstThought(j.Outlook)
	w.reflection = firstThought(j.Reflection)
	first, until := day(start), day(w.end)
	endNext := day(w.end.AddDate(0, 0, 7))
	date := day(today)
	current := start.Equal(monday(today))
	reminders := f.carryReminders()
	latest := map[string]string{}
	toward := map[string][]string{}
	for _, l := range f.Board.Links {
		if f.Bin[l.To] != "" || f.Bin[l.From] != "" {
			continue
		}
		if l.Proposed {
			w.pending++
			continue
		}
		if l.Rel != "progress" {
			continue
		}
		work := f.entry(l.From)
		if work == nil || work.Kind != "activity" || work.Status == "paused" {
			continue
		}
		latest[l.To] = max(latest[l.To], work.At)
		toward[work.ID] = append(toward[work.ID], l.To)
	}
	// Appointment, deadline and review dates are distinct from activity.
	// A future mark doesn't change the last progress date of a track.
	for _, e := range f.Board.Entries {
		if f.Bin[e.ID] != "" || e.Status == "paused" {
			continue
		}
		add := func(raw, kind, label string, priority int) {
			d, at := calendarStamp(raw)
			if d == "" || d >= endNext {
				return
			}
			item := weekEntry{id: e.ID, date: d, at: at, kind: kind, summary: label, priority: priority}
			if d >= first && d < until {
				pos := daysBetween(start, parseDay(d))
				w.days[pos].add(item)
				if kind == "activity" {
					w.progress = append(w.progress, item)
				}
			}
			if kind == "activity" || e.Status != "" {
				return
			}
			// Old unsatisfied reminders follow the current week; browsing
			// another week never back-dates them into that week.
			if current || d >= first {
				w.next = append(w.next, item)
			}
		}
		if e.Kind == "activity" {
			add(e.At, "activity", "活动", 4)
		}
		if e.Status == "" {
			add(e.Due, "due", "截止", 0)
			add(f.nextReview(e, latest), "review", "回看", 2)
			if reminders[e.ID] != "" {
				add(reminders[e.ID], "review", "承接回看", 2)
			}
		}
	}
	// Use the same local-time occurrences as the day and month views,
	// including the individual names of moved recurring appointments.
	for _, occ := range f.scheduleDays(start, w.end.AddDate(0, 0, 7)) {
		e := f.entry(occ.id)
		if e == nil || e.Status != "" || !f.calendarVisible(occ.id) {
			continue
		}
		d := day(occ.date)
		item := weekEntry{id: occ.id, date: d, kind: "event", summary: "日程", title: occ.title(f), priority: 1}
		if occ.minute >= 0 {
			item.at = occ.when()
		}
		if pos := daysBetween(start, occ.date); pos >= 0 && pos < 7 {
			w.days[pos].add(item)
		}
		if !current || d > date || d == date && (occ.minute < 0 || occ.minute >= today.Hour()*60+today.Minute()) {
			w.next = append(w.next, item)
		}
	}
	for i := range w.days {
		w.days[i].finish()
	}
	slices.SortStableFunc(w.progress, func(a, b weekEntry) int {
		return cmp.Compare(b.date+b.at, a.date+a.at)
	})
	slices.SortStableFunc(w.next, func(a, b weekEntry) int {
		if a.date != b.date {
			return cmp.Compare(a.date, b.date)
		}
		if a.priority != b.priority {
			return cmp.Compare(a.priority, b.priority)
		}
		return cmp.Compare(a.at, b.at)
	})
	// Display a linked goal only as a named source. This fallback never
	// populates the editable weekly outlook on the user's behalf.
	if w.direction == "" {
		for _, id := range f.Directions[weekKey(start)] {
			if e := f.entry(id); e != nil && e.Status == "" && f.Bin[id] == "" && (e.Kind == "goal" || e.Kind == "track") {
				w.direction, w.directionID = e.Title, id
				return w
			}
		}
		for _, activity := range w.progress {
			for _, target := range toward[activity.id] {
				if g := f.entry(target); g != nil && g.Kind == "goal" && g.Status == "" {
					w.direction = g.Title
					w.directionID = g.ID
					return w
				}
			}
		}
	}
	return w
}

func (p *weekPage) dayIndex(date string) int {
	for i := range p.days {
		if day(p.days[i].date) == date {
			return i
		}
	}
	return -1
}

func (a *state) turnover(direction string) {
	was := a.v.Week
	a.changePeriod(direction)
	a.v.Day = ""
	a.work.book.offset = 0
	if a.v.Week.Equal(was) {
		return
	}
	a.work.book.weekStart = a.clock()
	a.work.book.direction = 1
	if a.v.Week.Before(was) {
		a.work.book.direction = -1
	}
	a.repaint()
}
func (a *state) chooseDate(id string) {
	if id != "" && a.work.book.week.dayIndex(id) < 0 {
		return
	}
	prev := a.v.Day
	if id != "" && id == prev {
		a.openAgendaAt(parseDay(id))
		return
	}
	if id == prev {
		id = ""
	}
	a.v.Day = id
	a.v.Scroll = 0
	book := &a.work.book
	book.previousDay = prev
	book.dateChanged = a.clock()
	book.offset = 0
	a.hover = hit{}
	a.repaint()
}
func (a *state) startPage(kind, date string) {
	if kind != "activity" && kind != "event" {
		a.writeNew(kind)
		return
	}
	a.newEntry()
	a.kind.Set(kind)
	if date != "" && date != day(a.today) {
		a.when.Set(date)
	}
	a.beginProse()
}
func (a *state) almanacAction(h hit) bool {
	switch h.cmd {
	case "theme":
		a.toggleTheme()
	case "directions":
		a.openDirections(h.id)
	case "carry":
		a.openCarry(h.id)
	case "exportEntry":
		a.openExport("")
		if e := a.field.entry(h.id); e != nil && a.field.Bin[e.ID] == "" {
			a.exporter.choices = append([]exportChoice{{title: e.Title, selection: portableSelection{label: e.Title, entries: []string{h.id}}}}, a.exporter.choices...)
		}
	case "export":
		a.openExport(h.id)
	case "compose":
		ids := a.work.picked
		if c := a.field.collection(h.id); c != nil {
			ids = a.materialize(Card{ID: c.ID}).IDs
		}
		if len(ids) == 0 {
			ids = a.field.Tray
		}
		a.openManuscript(ids)
	case "findHere":
		a.search()
	case "weekPlans":
		a.startAgenda(a.v.Week, "week")
		a.agenda.panel.Set("plans")
	case "planEntry":
		a.planFromEntry(h.id)
	case "plan":
		a.planOnCalendar()
	case "agenda":
		a.openAgenda()
	case "flipWeek":
		a.turnover(h.id)
	case "selectDate":
		a.chooseDate(h.id)
	case "newPage":
		a.writeNew(cmp.Or(h.id, "idea"))
	case "noteDate":
		if h.id > day(a.today) {
			d := parseDay(h.id)
			a.openAgendaAt(d)
			a.newAgendaEvent(d, 9*60)
		} else {
			a.startPage("activity", h.id)
		}
	case "writePage":
		a.writeEntry(h.id)
	case "spotlight":
		a.enter(h.id)
	case "weekJournal":
		a.open("week")
	case "allWeek":
		start := a.v.Week
		a.visit("week", "")
		a.v.Week = start
		a.refresh()
	case "moreDay":
		n := a.work.book.week.dayIndex(a.v.Day)
		if n >= 0 {
			num := len(a.work.book.week.days[n].items)
			step := 3
			if h.id == "prev" {
				step = -3
			}
			a.work.book.offset = max(0, min(max(0, (num-1)/3*3), a.work.book.offset+step))
			a.repaint()
		}
	case "paper":
		if id := a.subject(); a.field.entry(id) != nil && !a.directory() {
			a.writeEntry(id)
		} else if last := a.work.lastWritten; last != "" && a.field.entry(last) != nil && a.field.Bin[last] == "" {
			a.writeEntry(last)
		} else if len(a.field.Recent) > 0 {
			a.openDesk(nil)
		} else {
			a.writeNew("idea")
		}
	default:
		return false
	}
	return true
}
