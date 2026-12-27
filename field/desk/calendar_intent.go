package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A plan is an event supporting an existing subject. It never counts as
// progress. An actual activity is a separate, explicitly saved record.
func canSchedule(e *Entry) bool {
	if e == nil {
		return false
	}
	switch e.Kind {
	case "todo", "goal", "track", "idea":
		return true
	}
	return false
}

func (f *Field) scheduleSubjects(eventID string) []string {
	var ids []string
	for _, l := range f.Board.Links {
		if l.From == eventID && l.Rel == "supports" && !l.Proposed && f.Bin[l.To] == "" && canSchedule(f.entry(l.To)) {
			ids = append(ids, l.To)
		}
	}
	return ids
}

type scheduleLinks struct {
	before, selected []string
	key              *ui.Signal[string]
}

func (f *Field) eventLinks(id string) *scheduleLinks {
	ids := f.scheduleSubjects(id)
	p := &scheduleLinks{before: ids, selected: slices.Clone(ids), key: ui.NewSignal("")}
	return p
}
func (p *scheduleLinks) toggle(id string) {
	if i := slices.Index(p.selected, id); i >= 0 {
		p.selected = slices.Delete(p.selected, i, i+1)
	} else {
		p.selected = append(p.selected, id)
	}
	if sameSubjects(p.selected, p.before) {
		p.key.Set("")
		return
	}
	raw, _ := json.Marshal(p.selected)
	p.key.Set(string(raw))
}
func sameSubjects(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for _, id := range a {
		if !slices.Contains(b, id) {
			return false
		}
	}
	return true
}

// Only appointment → subject support links are editable here. Leave
// proposals, activity links and memberships alone, even on a series split.
func (d *scheduleEditor) applySubjects(f Field, id string) (Field, string, error) {
	p := d.subjects
	if p == nil || d.scope == scheduleOne || sameSubjects(p.before, p.selected) {
		return f, id, nil
	}
	if !sameSubjects(p.before, f.scheduleSubjects(id)) {
		return Field{}, "", errors.New("日程关联已变化，请重新打开日程")
	}
	for _, target := range p.selected {
		if f.Bin[target] != "" || !canSchedule(f.entry(target)) {
			return Field{}, "", errors.New("选择的条目已经移除，请重新选择")
		}
	}
	f.Board.Links = slices.DeleteFunc(f.Board.Links, func(l Link) bool {
		return !l.Proposed && l.From == id && l.Rel == "supports" && slices.Contains(p.before, l.To) && !slices.Contains(p.selected, l.To)
	})
	for _, target := range p.selected {
		if slices.Contains(p.before, target) {
			continue
		}
		if !f.link(id, target, "supports") {
			return Field{}, "", errors.New("这条关联已有待确认的建议，请先在原野中处理")
		}
	}
	return f, id, nil
}

type schedulingChoice struct {
	id, title, kind, caption, haystack string
	rank                               int
	date                               time.Time
}

func (f *Field) subjectChoices(date time.Time, exclude string) []schedulingChoice {
	directed := map[string]bool{}
	for _, unit := range []string{"week", "month", "year"} {
		for _, id := range f.Directions[span(unit, date).key()] {
			directed[id] = true
		}
	}
	next := map[string]time.Time{}
	owners := map[string][]string{}
	for _, l := range f.Board.Links {
		if l.Rel == "supports" && !l.Proposed && l.From != exclude {
			owners[l.From] = append(owners[l.From], l.To)
		}
	}
	// Display only actual starts falling in the next fortnight. A missing
	// label makes no claim about events outside this window.
	for _, it := range f.scheduleDays(date, date.AddDate(0, 0, 14)) {
		for _, id := range owners[it.id] {
			if _, ok := next[id]; !ok {
				next[id] = it.date
			}
		}
	}
	var out []schedulingChoice
	for _, e := range f.Board.Entries {
		if !canSchedule(&e) || e.Status != "" || f.Bin[e.ID] != "" {
			continue
		}
		choice := schedulingChoice{id: e.ID, title: e.Title, kind: e.Kind, rank: 6, haystack: strings.ToLower(strings.Join([]string{e.Title, e.Next, e.Note, names[e.Kind], e.Group}, " "))}
		var labels []string
		switch {
		case directed[e.ID]:
			choice.rank = 0
			labels = append(labels, "方向")
		case slices.Contains(f.Tray, e.ID):
			choice.rank = 1
			labels = append(labels, "暂存")
		case e.Due != "":
			choice.rank = 2
		case e.Kind == "todo":
			choice.rank = 3
		case e.Kind == "goal":
			choice.rank = 4
		case e.Kind == "track":
			choice.rank = 5
		}
		if due := parseDay(e.Due); !due.IsZero() {
			choice.date = due
			labels = append(labels, due.Format("1/2 截止"))
		}
		if booked := next[e.ID]; !booked.IsZero() {
			labels = append(labels, booked.Format("已排 1/2"))
		}
		if len(labels) == 0 && e.Next != "" {
			labels = append(labels, shortAgendaText(e.Next, 17))
		}
		choice.caption = strings.Join(labels, "  ·  ")
		out = append(out, choice)
	}
	slices.SortStableFunc(out, func(x, y schedulingChoice) int {
		if x.rank != y.rank {
			return cmp.Compare(x.rank, y.rank)
		}
		if x.date.IsZero() != y.date.IsZero() {
			if y.date.IsZero() {
				return -1
			}
			return 1
		}
		return x.date.Compare(y.date)
	})
	return out
}

func (a *state) planFromEntry(id string) {
	e := a.field.entry(id)
	if e == nil || a.field.Bin[id] != "" {
		return
	}
	if e.Kind == "event" || e.Kind == "activity" {
		d := parseDay(e.At)
		if d.IsZero() {
			return
		}
		if e.Kind == "event" {
			if len(a.field.scheduleDays(d, d.AddDate(0, 0, 1))) > 0 {
				for _, it := range a.field.scheduleDays(d.AddDate(0, 0, -1), d.AddDate(0, 0, 2)) {
					if it.id == id {
						d = it.date
						break
					}
				}
			}
		}
		a.openAgendaAt(d)
		m := a.agenda
		for _, it := range m.visible.days[d] {
			if it.id == id {
				m.inspect(it)
				break
			}
		}
		return
	}
	if !canSchedule(e) {
		return
	}
	date := parseDay(day(a.today))
	if a.v.Page == "week" && !a.period().contains(day(date)) {
		date = a.period().start
	}
	a.startAgenda(date, "week")
	a.selectCalendarSubject(id)
}
func (a *state) selectCalendarSubject(id string) {
	m := a.agenda
	if id != "" && !canSchedule(a.field.entry(id)) {
		return
	}
	m.intent = id
	m.placement = WeekPlan{}
	if pos := a.field.weekPlanIndex(day(monday(m.date)), id); pos >= 0 {
		m.placement = a.field.WeekPlans[pos]
	}
	m.panel.Set("")
	m.inspectionOff()
	m.refresh()
}
func (m *agendaState) inspectionOff() {
	m.inspecting = false
	m.side.ScrollTo(0, 0)
}

func (a *state) calendarIntentPanel() {
	m := a.agenda
	choices := a.field.subjectChoices(m.date, "")
	search := ui.NewSignal("")
	input := ui.TextInput(search).Placeholder("搜索待办、目标、主线或想法")
	input.Label("查找要安排的条目").Style(textField())
	input.Focus()
	agendaSub("选一个条目，再拖选时间或找空档。保存日程后才会建立关联。")
	page := ui.NewSignal(0)
	input.OnChange(func() { page.Set(0) })
	ui.Dynamic(func() {
		terms := strings.Fields(strings.ToLower(search.Get()))
		matches := filterScheduleSubjects(choices, terms)
		if len(matches) == 0 {
			agendaSub("暂时没有匹配的条目。")
			return
		}
		start := min(page.Get()*8, len(matches)-1)
		for _, v := range matches[start:min(start+8, len(matches))] {
			calendarChoiceRow(v, v.id == m.intent, func() { a.selectCalendarSubject(v.id) })
		}
		calendarSubjectPages(page, len(matches), 8)
	})
}

func filterScheduleSubjects(choices []schedulingChoice, terms []string) []schedulingChoice {
	if len(terms) == 0 {
		return choices
	}
	var rows []schedulingChoice
	for _, choice := range choices {
		match := true
		for _, w := range terms {
			if !strings.Contains(choice.haystack, w) {
				match = false
				break
			}
		}
		if match {
			rows = append(rows, choice)
		}
	}
	return rows
}
func calendarSubjectPages(page *ui.Signal[int], total, size int) {
	if total <= size {
		return
	}
	i, n := page.Get(), (total+size-1)/size
	agendaRow(func() {
		agendaAction("上一页条目", "left", "", func() { page.Set(i - 1) }).Disabled(i == 0)
		agendaLine(fmt.Sprintf("%d / %d", i+1, n), 12, gray, s.Regular)
		agendaAction("下一页条目", "right", "", func() { page.Set(i + 1) }).Disabled(i >= n-1)
	})
}
func calendarChoiceRow(row schedulingChoice, on bool, choose func()) {
	ui.ButtonBase().Label("选择安排 "+row.title).OnClick(choose).KeepFocus().Style(s.Width(s.Fill), s.MinHeight(34), s.NoShrink(true),
		s.Hover(s.Background(white)), s.Cursor(s.CursorPointer), s.Padding(6), s.Gap(8), s.Radius(6)).Children(func() {
		if on {
			settingsIcon("circle-check", 14, todayInk)
		} else {
			settingsIcon(row.kind, 14, gray)
		}
		agendaLine(row.title, 13, body, s.Medium).Style(agendaGrow())
		if row.caption != "" {
			agendaLine(row.caption, 11.5, gray, s.Regular).Style(s.MaxWidth(s.Percent(40)))
		}
		if on {
			agendaLine("已选", 11.5, todayInk, s.Medium)
		}
	})
}

func (a *state) scheduleLinkControls(d *scheduleEditor) {
	p := d.subjects
	if d.scope == scheduleOne || p == nil {
		return
	}
	show := ui.NewSignal(false)
	view := ui.NewSignal(0)
	lookup := ui.NewSignal("")
	ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Wrap(true), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		agendaAction("关联条目", "link", "关联条目", func() { show.Set(!show.Peek()) })
		ui.Dynamic(func() {
			p.key.Get()
			for _, id := range p.selected {
				if e := a.field.entry(id); e != nil {
					agendaAction("取消关联 "+e.Title, "x", shortAgendaText(e.Title, 16), func() { p.toggle(id) }).Style(s.Background(insetColor))
				}
			}
		})
	})
	ui.Show(show.Get, func() {
		choices := a.field.subjectChoices(parseDay(d.start.Peek()), d.original.ID)
		ui.Column().Style(s.Width(s.Fill), s.Padding(10), s.Background(page), s.Radius(10), s.Gap(4), s.NoShrink(true)).Children(func() {
			agendaRow(func() {
				field := ui.TextInput(lookup).Placeholder("搜索主线、目标、待办、想法")
				field.Label("关联到条目").Style(textField(), agendaGrow())
				field.Focus()
				field.OnChange(func() { view.Set(0) })
				agendaAction("完成关联", "", "完成", func() { show.Set(false) })
			})
			ui.Dynamic(func() {
				p.key.Get()
				matches := filterScheduleSubjects(choices, strings.Fields(strings.ToLower(lookup.Get())))
				if len(matches) == 0 {
					agendaSub("没有结果")
					return
				}
				start := min(len(matches)-1, view.Get()*5)
				for _, item := range matches[start:min(start+5, len(matches))] {
					calendarChoiceRow(item, slices.Contains(p.selected, item.id), func() { p.toggle(item.id) })
				}
				calendarSubjectPages(view, len(matches), 5)
			})
		})
	})
}

func (a *state) applyCalendarIntent(d *scheduleEditor) {
	m := a.agenda
	if d.scope != scheduleCreate || d.duplicate || m.intent == "" {
		return
	}
	e := a.field.entry(m.intent)
	if !canSchedule(e) || a.field.Bin[m.intent] != "" {
		return
	}
	if !slices.Contains(d.subjects.selected, e.ID) {
		d.subjects.toggle(e.ID)
	}
	if m.placement.Subject == e.ID {
		if !d.allDay.Peek() && d.end.Peek() == "" {
			d.duration(m.placement.Minutes)
		}
		if d.note.Peek() == "" {
			d.note.Set(m.placement.Note)
		}
	}
	if d.title.Peek() == "" {
		d.title.Set(e.Title)
	}
	d.initial = ui.Untrack(d.read)
}
func (a *state) calendarIntentBar() {
	m := a.agenda
	e := a.field.entry(m.intent)
	if !canSchedule(e) {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(42), s.Padding(0, 12), s.Gap(8), s.Background(paper.Mix(todayInk, .08)), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		settingsIcon("link", 15, todayInk)
		agendaLine("安排", 12, calendarAccentText(), s.Medium)
		agendaLine(e.Title, 14, ink, s.Medium).Style(agendaGrow())
		if m.sideShown {
			agendaLine("拖选一段时间或查找空档，日程会关联到这条记录", 12, gray, s.Regular)
		}
		if m.placement != (WeekPlan{}) {
			agendaAction("编辑待安排", "calendar-days", "周计划", func() { a.showPlanSlots(m.placement) })
		} else {
			agendaAction("先放这周", "calendar-days", "先放这周", func() { a.openWeekPlan(m.intent) })
		}
		if m.sideShown {
			agendaAction("为空档安排条目", "clock", "找空档", func() { m.panel.Set("free") })
		}
		agendaAction("取消安排", "x", "", func() { a.selectCalendarSubject("") })
	})
}

func (a *state) recordAppointment(it agendaItem) {
	if it.kind != agendaEvent {
		return
	}
	m := a.agenda
	m.panel.Set("")
	m.returning = true
	a.newEntry()
	a.kind.Set("activity")
	a.linkedActivity = it.id
	when := day(it.date)
	if it.minute >= 0 {
		when += " " + it.when()
	}
	a.when.Set(when)
	a.input.Set(it.title(&a.field))
	a.beginProse()
}
