package main

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type scheduleScope uint8

const (
	scheduleCreate scheduleScope = iota
	scheduleSeries
	scheduleOne
	scheduleFollowing
)

type scheduleInput struct {
	subjectKey                                                               string
	monthly                                                                  string
	owner, location                                                          string
	title, note, start, end, zone, frequency, interval, until, count, remind string
	weekdays                                                                 uint8
	allDay                                                                   bool
	revision                                                                 int
}

type scheduleEditor struct {
	draftBase                                                                string
	duplicate                                                                bool
	subjects                                                                 *scheduleLinks
	monthly                                                                  *ui.Signal[string]
	owner, location                                                          *ui.Signal[string]
	scope                                                                    scheduleScope
	target                                                                   agendaItem
	original                                                                 Entry
	title, note, start, end, zone, frequency, interval, until, count, remind *ui.Signal[string]
	weekdays                                                                 *ui.Signal[uint8]
	allDay                                                                   *ui.Signal[bool]
	exceptions                                                               map[string]ScheduleException
	revision                                                                 *ui.Signal[int]
	initial                                                                  scheduleInput
	warning                                                                  *ui.Signal[string]
	cachedStart, cachedEnd                                                   string
}

func (d *scheduleEditor) read() scheduleInput {
	return scheduleInput{
		subjectKey: d.subjects.key.Get(),
		monthly:    d.monthly.Get(),
		owner:      d.owner.Get(), location: d.location.Get(),
		title: d.title.Get(), note: d.note.Get(), start: d.start.Get(), end: d.end.Get(), zone: d.zone.Get(),
		frequency: d.frequency.Get(), interval: d.interval.Get(), until: d.until.Get(), count: d.count.Get(), remind: d.remind.Get(),
		weekdays: d.weekdays.Get(), allDay: d.allDay.Get(), revision: d.revision.Get(),
	}
}

func scheduleClockText(value string) string { return strings.Replace(value, "T", " ", 1) }

func newScheduleEditor(f *Field, scope scheduleScope, target agendaItem, at string) *scheduleEditor {
	e := Entry{Kind: "event", At: at}
	if old := f.entry(target.id); old != nil {
		e = *old
	}
	spec := f.Schedules[e.ID]
	if scope == scheduleCreate && f.localCalendar("").Hidden {
		for _, c := range f.localCalendars() {
			if !c.Hidden {
				spec.Calendar = c.ID
				break
			}
		}
	}
	start, end, title, note := e.At, spec.End, e.Title, e.Note
	exceptions := maps.Clone(spec.Exceptions)
	r := spec.Rule
	if hit := target.event; hit != nil && (scope == scheduleOne || scope == scheduleFollowing) {
		start, end = scheduleStamp(hit.start, hit.allDay), scheduleStamp(hit.end, hit.allDay)
		title, note = target.title(f), target.note(f)
		if scope == scheduleFollowing {
			if seed, err := parseSchedule(e.At, spec.End, spec.Zone); err == nil && r.Count > 0 {
				dayKey, _ := time.Parse(dateFormat, hit.original)
				r.Count -= max(0, r.ordinal(seed.start, dayKey)-1)
			}
			maps.DeleteFunc(exceptions, func(k string, _ ScheduleException) bool { return k <= hit.original })
		}
	}
	var mask uint8
	for _, wd := range r.Weekdays {
		mask |= 1 << wd
	}
	count, remind := "", spec.reminderText()
	if r.Count > 0 {
		count = strconv.Itoa(r.Count)
	}
	d := &scheduleEditor{
		subjects: f.eventLinks(e.ID),
		owner:    ui.NewSignal(localCalendarID(spec.Calendar)), location: ui.NewSignal(spec.Location),
		original: e, target: target, scope: scope,
		title: ui.NewSignal(title), note: ui.NewSignal(note),
		start: ui.NewSignal(scheduleClockText(start)), end: ui.NewSignal(scheduleClockText(end)), zone: ui.NewSignal(spec.Zone), allDay: ui.NewSignal(len(start) == 10),
		monthly: ui.NewSignal(r.Monthly), frequency: ui.NewSignal(r.Frequency), interval: ui.NewSignal(strconv.Itoa(max(1, r.Interval))),
		count: ui.NewSignal(count), until: ui.NewSignal(r.Until), remind: ui.NewSignal(remind), weekdays: ui.NewSignal(mask),
		exceptions: exceptions, revision: ui.NewSignal(0), warning: ui.NewSignal(""),
	}
	d.initial = ui.Untrack(d.read)
	return d
}

func (a *state) openSchedule(d *scheduleEditor) {
	if !a.bindScheduleDraft(d) {
		return
	}
	m := a.agenda
	if d.scope == scheduleCreate && m.createIn != "" && a.work.createIn == m.createIn {
		a.work.createIn = ""
	}
	m.panel.Set("")
	m.returning = true
	m.editor = d
	a.applyCalendarIntent(d)
	a.kind.Set("event")
	a.open("schedule")
}

func (d *scheduleEditor) toggleDay() {
	d.allDay.Set(!d.allDay.Peek())
	change := func(input *ui.Signal[string], cached *string) {
		value := input.Peek()
		if d.allDay.Peek() {
			if len(value) > 10 {
				*cached = value[10:]
				input.Set(value[:10])
			}
		} else if len(value) == 10 && *cached != "" {
			input.Set(value + *cached)
		}
	}
	change(d.start, &d.cachedStart)
	change(d.end, &d.cachedEnd)
}

func (d *scheduleEditor) duration(minutes int) {
	v, err := parseSchedule(d.start.Peek(), "", strings.TrimSpace(d.zone.Peek()))
	if err != nil || v.allDay {
		return
	}
	end := v.start.Add(time.Duration(minutes) * time.Minute)
	d.end.Set(scheduleClockText(scheduleStamp(end, false)))
}

func scheduleValues(input scheduleInput, exceptions map[string]ScheduleException) (Entry, Schedule, error) {
	e := Entry{Kind: "event", Title: strings.TrimSpace(input.title), Note: input.note}
	spec := Schedule{Zone: strings.TrimSpace(input.zone), Exceptions: maps.Clone(exceptions), Location: strings.TrimSpace(input.location)}
	if input.owner != homeCalendarID {
		spec.Calendar = input.owner
	}
	if e.Title == "" {
		return e, spec, errors.New("请填写日程标题")
	}
	e.At = strings.Replace(strings.TrimSpace(input.start), " ", "T", 1)
	spec.End = strings.Replace(strings.TrimSpace(input.end), " ", "T", 1)
	if input.allDay && len(e.At) != 10 {
		return e, spec, errors.New("全天日程请填写 YYYY-MM-DD 日期")
	}
	if !input.allDay && len(e.At) <= 10 {
		return e, spec, errors.New("定时日程请填写日期和时间，例如 2027-01-01 14:00")
	}
	if !input.allDay && len(spec.End) == 5 && spec.End[2] == ':' {
		spec.End = e.At[:10] + "T" + spec.End
	}
	if err := spec.readReminderText(input.remind); err != nil {
		return e, spec, err
	}
	if input.frequency != "" {
		n, err := strconv.Atoi(strings.TrimSpace(input.interval))
		if err != nil || n < 1 {
			return e, spec, errors.New("重复间隔请填写 1 到 999 的整数")
		}
		r := ScheduleRule{Frequency: input.frequency, Interval: n, Until: strings.TrimSpace(input.until)}
		if raw := strings.TrimSpace(input.count); raw != "" {
			if r.Count, err = strconv.Atoi(raw); err != nil || r.Count < 1 {
				return e, spec, errors.New("次数请填写正整数，留空则不限次数")
			}
		}
		if r.Frequency == "monthly" {
			r.Monthly = input.monthly
		}
		if r.Frequency == "weekly" {
			for i := range 7 {
				wd := time.Weekday((i + 1) % 7)
				if input.weekdays&(1<<wd) != 0 {
					r.Weekdays = append(r.Weekdays, wd)
				}
			}
		}
		spec.Rule = r
	}
	return e, spec, spec.validate(e.At)
}

func (f *Field) storeSchedule(id string, spec Schedule) {
	if spec.empty() {
		delete(f.Schedules, id)
		return
	}
	if f.Schedules == nil {
		f.Schedules = map[string]Schedule{}
	}
	spec.explicit = true
	f.Schedules[id] = spec
}

func (f *Field) newEventID() string {
	at := time.Now().UnixNano()
	for {
		id := fmt.Sprintf("e%d", at)
		if f.entry(id) == nil {
			return id
		}
		at++
	}
}

// An individual occurrence is an exception keyed by its original date.
// Editing this one and the remainder instead makes one new series and
// closes the prior series just before that date, in one undoable change.
func (d *scheduleEditor) candidate(base Field) (Field, string, error) {
	input := ui.Untrack(d.read)
	exceptions := d.exceptions
	if d.scope == scheduleOne {
		input.frequency = ""
		input.remind = ""
		exceptions = nil
	}
	update, spec, err := scheduleValues(input, exceptions)
	if err != nil {
		return Field{}, "", err
	}
	f := base.clone()
	id := d.original.ID
	spec.UID, spec.ImportBase = f.Schedules[id].UID, f.Schedules[id].ImportBase
	spec.Class = f.Schedules[id].Class
	e := f.entry(id)
	if d.scope != scheduleCreate && (e == nil || *e != d.original || f.Bin[id] != "") {
		return Field{}, "", errors.New("这条日程已经变化，请重新打开")
	}
	if d.scope == scheduleCreate {
		id = f.newEventID()
		update.ID = id
		f.Board.Entries = append(f.Board.Entries, update)
		f.storeSchedule(id, spec)
		return d.applySubjects(f, id)
	}
	if d.scope == scheduleOne || d.scope == scheduleFollowing {
		original := f.Schedules[id]
		if d.target.event == nil || original.Rule.Frequency == "" {
			return Field{}, "", errors.New("未找到原始重复日程")
		}
		key := d.target.event.original
		if d.scope == scheduleOne {
			if original.Exceptions == nil {
				original.Exceptions = map[string]ScheduleException{}
			}
			x := ScheduleException{At: update.At, End: spec.End}
			if update.Title != e.Title {
				x.Title = update.Title
			}
			if update.Note != e.Note {
				x.Note = &update.Note
			}
			original.Exceptions[key] = x
			if err := original.validate(e.At); err != nil {
				return Field{}, "", err
			}
			f.storeSchedule(id, original)
			return f, id, nil
		}
		seed, err := parseSchedule(e.At, original.End, original.Zone)
		if err != nil {
			return Field{}, "", err
		}
		if key > day(seed.start) {
			oldID := id
			cut, _ := time.Parse(dateFormat, key)
			original.Rule.Count = 0
			original.Rule.Until = day(cut.AddDate(0, 0, -1))
			maps.DeleteFunc(original.Exceptions, func(k string, _ ScheduleException) bool { return k >= key })
			f.storeSchedule(oldID, original)
			child := *e
			id = f.newEventID()
			child.ID, child.Source, child.Ref = id, "本地拆分", ""
			spec.UID = ""
			spec.ImportBase = nil
			f.Board.Entries = append(f.Board.Entries, child)
			e = f.entry(id)
			// Keep outgoing links and explicit collection memberships. Do
			// not duplicate incoming activities from before the split.
			for _, link := range f.Board.Links {
				if link.From == oldID {
					link.From = id
					f.Board.Links = append(f.Board.Links, link)
				}
			}
			for i := range f.Collections {
				q := &f.Collections[i].Query
				if slices.Contains(q.Include, oldID) {
					q.Include = append(q.Include, id)
				}
				if slices.Contains(q.Exclude, oldID) {
					q.Exclude = append(q.Exclude, id)
				}
			}
		}
	}
	e.Title, e.Note, e.At = update.Title, update.Note, update.At
	f.storeSchedule(id, spec)
	return d.applySubjects(f, id)
}

func (a *state) saveSchedule() {
	m := a.agenda
	d := m.editor
	if d.scope != scheduleCreate && ui.Untrack(d.read) == d.initial {
		a.dismiss()
		return
	}
	next, id, err := d.candidate(a.field)
	if err != nil {
		a.formError.Set(err.Error())
		return
	}
	if d.warning.Peek() == "" {
		if text := scheduleWarning(&next, id, d); text != "" {
			a.formError.Set("")
			d.warning.Set(text)
			return
		}
	}
	if d.scope == scheduleCreate && m.createIn != "" {
		if c := next.collection(m.createIn); c != nil {
			if e := next.entry(id); e != nil && !next.accepts(c.Query, *e, a.v.Week, a.today) {
				c.Query.Include = append(c.Query.Include, id)
			}
		}
	}
	if err := next.consumeWeekPlan(m.placement, d); err != nil {
		a.formError.Set(err.Error())
		return
	}
	if err := a.publishEdit(next); err != nil {
		a.formError.Set(err.Error())
		return
	}
	if d.scope == scheduleCreate && !d.duplicate {
		m.createIn = ""
		m.intent = ""
		m.placement = WeekPlan{}
	}
	// A series editor shows the original anchor, often many months
	// before the selected occurrence. Keep that view in place.
	if d.scope != scheduleSeries || d.target.event == nil || next.Schedules[id].Rule.Frequency == "" {
		if v, err := parseSchedule(d.start.Peek(), "", strings.TrimSpace(d.zone.Peek())); err == nil {
			when := v.start.In(time.Local)
			m.choose(parseDay(day(when)))
			if !v.allDay {
				m.minute = when.Hour()*60 + when.Minute()
				if m.view == "day" {
					m.hours.ScrollTo(0, max(0, float32(m.minute-60)/60*m.hourHeight()))
				}
			}
		}
	}
	a.dismiss()
	a.flash("日程已保存")
}

func scheduleWarning(f *Field, id string, d *scheduleEditor) string {
	v, err := parseSchedule(d.start.Peek(), "", strings.TrimSpace(d.zone.Peek()))
	if err != nil {
		return ""
	}
	start := parseDay(day(v.start.In(time.Local)))
	end := start.AddDate(0, 0, 1)
	if x := f.Schedules[id]; x.Rule.Frequency != "" && d.scope != scheduleOne {
		end = start.AddDate(0, 3, 0)
	}
	list := f.scheduleDays(start, end)
	for _, it := range list {
		if it.id != id || !it.conflict {
			continue
		}
		if d.scope == scheduleOne && (it.event == nil || it.event.original != d.target.event.original) {
			continue
		}
		for _, other := range list {
			if it != other && it.overlaps(other) {
				return fmt.Sprintf("%s %s 与「%s」时间冲突", day(it.date), it.clockRange(), other.title(f))
			}
		}
	}
	return ""
}
