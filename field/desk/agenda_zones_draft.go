package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// Availability belongs to the current calendar session. A meeting becomes
// part of the Field only after it is confirmed in the regular event editor.
type timeZoneDraft struct {
	places                     []zoneHours
	anchor                     int
	date, clock, length, count *ui.Signal[string]
	fortnight, expanded        *ui.Signal[bool]
	editing, revision          *ui.Signal[int]
	message                    *ui.Signal[string]
}

func newTimeZoneDraft(date time.Time, minute int) *timeZoneDraft {
	here, _ := newZoneHours("")
	there, _ := newZoneHours("America/New_York")
	if here.loc.String() == there.key {
		there, _ = newZoneHours("Asia/Tokyo")
	}
	return &timeZoneDraft{
		places: []zoneHours{here, there}, date: ui.NewSignal(day(date)), clock: ui.NewSignal(agendaClock(minute)),
		length: ui.NewSignal("30"), count: ui.NewSignal("1"), fortnight: ui.NewSignal(false), expanded: ui.NewSignal(false),
		editing: ui.NewSignal(-1), revision: ui.NewSignal(0), message: ui.NewSignal(""),
	}
}

func (a *state) openTimeZones() {
	if a.modal.Peek() == "" {
		a.openAgenda()
	}
	if a.modal.Peek() != "agenda" || a.agenda == nil {
		return
	}
	m := a.agenda
	if m.zones == nil {
		minute := m.minute
		if !m.showCursor || minute >= 1440 || minute < 0 {
			minute = 21 * 60
		}
		m.zones = newTimeZoneDraft(m.date, minute)
	} else {
		m.zones.editing.Set(-1)
		m.zones.message.Set("")
	}
	m.panel.Set("zones")
}

func (d *timeZoneDraft) query() (zoneMeeting, time.Time, error) {
	d.revision.Get()
	minutes, _ := strconv.Atoi(strings.TrimSpace(d.length.Get()))
	count, _ := strconv.Atoi(strings.TrimSpace(d.count.Get()))
	interval := 1
	if d.fortnight.Get() {
		interval = 2
	}
	q := zoneMeeting{places: slices.Clone(d.places), anchor: d.anchor, minutes: minutes, count: count, interval: interval}
	at, err := q.parseWhen(d.date.Get(), d.clock.Get())
	return q, at, err
}

func (d *timeZoneDraft) setTime(at time.Time) {
	loc := d.places[d.anchor].loc
	at = at.In(loc)
	if at.Year() < 1 || at.Year() > 9999 {
		d.message.Set("无法再移动日期")
		return
	}
	wall := scheduleStamp(at.Truncate(time.Minute), false)
	back, err := scheduleParse(wall, loc)
	if err != nil || !back.Equal(at.Truncate(time.Minute)) {
		d.message.Set("该时刻在夏令时重复小时内，请使用 UTC 基准对照")
		return
	}
	d.message.Set("")
	d.date.Set(day(at))
	d.clock.Set(at.Format("15:04"))
}

func (d *timeZoneDraft) useAnchor(index int, at time.Time) {
	if index < 0 || index >= len(d.places) {
		return
	}
	before := d.anchor
	d.anchor = index
	d.setTime(at)
	if d.message.Peek() != "" {
		d.anchor = before
		return
	}
	d.revision.Set(d.revision.Peek() + 1)
}

func (d *timeZoneDraft) applyPlace(index int, key, start, end string, days uint8) error {
	if index < 0 || index > len(d.places) || index >= 4 {
		return errors.New("最多同时对照四地")
	}
	key = strings.TrimSpace(key)
	if index != 0 && (key == "" || key == "Local") {
		return errors.New("请输入 IANA 名称或选择城市")
	}
	if index == 0 {
		key = ""
	}
	z, err := newZoneHours(key)
	if err != nil {
		return err
	}
	for i, other := range d.places {
		if i != index && other.key == z.key {
			return errors.New("已添加该时区")
		}
	}
	if z.from, err = freeClock(start, false); err != nil {
		return err
	}
	if z.to, err = freeClock(end, true); err != nil {
		return err
	}
	if z.from == z.to {
		return errors.New("如全天可约，请使用 00:00 到 24:00")
	}
	if days == 0 {
		return errors.New("请至少选择一周中的一天")
	}
	z.days = days
	if index == len(d.places) {
		d.places = append(d.places, z)
	} else {
		d.places[index] = z
	}
	d.editing.Set(-1)
	d.message.Set("")
	d.revision.Set(d.revision.Peek() + 1)
	return nil
}

func (d *timeZoneDraft) remove(index int) {
	if index <= 0 || index >= len(d.places) {
		return
	}
	_, at, err := d.query()
	d.places = slices.Delete(d.places, index, index+1)
	if index == d.anchor {
		d.anchor = 0
		if err == nil {
			d.setTime(at)
		}
	} else if index < d.anchor {
		d.anchor--
	}
	d.editing.Set(-1)
	d.revision.Set(d.revision.Peek() + 1)
}

func (q zoneMeeting) prefill(f *Field, at time.Time) (*scheduleEditor, error) {
	if err := q.valid(); err != nil {
		return nil, err
	}
	first, err := q.occurrence(at, 0)
	if err != nil {
		return nil, err
	}
	for i := 1; i < q.count; i++ {
		if _, err := q.occurrence(at, i); err != nil {
			return nil, err
		}
	}
	editor := newScheduleEditor(f, scheduleCreate, agendaItem{}, scheduleStamp(first.at, false))
	editor.zone.Set(q.places[q.anchor].key)
	editor.end.Set(scheduleClockText(scheduleStamp(first.until, false)))
	if q.count > 1 {
		editor.frequency.Set("weekly")
		editor.weekdays.Set(1 << first.at.Weekday())
		editor.interval.Set(strconv.Itoa(q.interval))
		editor.count.Set(strconv.Itoa(q.count))
	}
	editor.initial = ui.Untrack(editor.read)
	return editor, nil
}

func (a *state) startZoneMeeting(q zoneMeeting, at time.Time) {
	m := a.agenda
	editor, err := q.prefill(&a.field, at)
	if err != nil {
		m.zones.message.Set(err.Error())
		return
	}
	local := at.In(time.Local)
	m.choose(parseDay(day(local)))
	m.minute = local.Hour()*60 + local.Minute()
	a.openSchedule(editor)
}

func zoneLabel(loc *time.Location, at time.Time) string {
	name, offset := at.In(loc).Zone()
	sign := "+"
	if offset < 0 {
		sign = "−"
		offset = -offset
	}
	if name == "" || strings.HasPrefix(name, "+") || strings.HasPrefix(name, "-") {
		name = "UTC"
	}
	if offset == 0 {
		return name
	}
	if offset%3600 == 0 {
		return fmt.Sprintf("%s %s%d", name, sign, offset/3600)
	}
	return fmt.Sprintf("%s %s%d:%02d", name, sign, offset/3600, offset/60%60)
}

func zoneTimeRange(z zoneHours, t zoneSpan) string {
	a, b := t.at.In(z.loc), t.until.In(z.loc)
	text := a.Format("01.02") + " 周" + agendaWeekday(a) + "  " + a.Format("15:04") + " – "
	if day(a) != day(b) {
		text += b.Format("01.02 ")
	}
	text += b.Format("15:04")
	_, x := a.Zone()
	_, y := b.Zone()
	if x != y {
		text += "  " + zoneLabel(z.loc, a) + " → " + zoneLabel(z.loc, b)
	}
	return text
}
