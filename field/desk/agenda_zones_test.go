package main

import (
	"strings"
	"testing"
	"time"
)

func zoneForTest(t *testing.T, city string, hours [2]int, days uint8) zoneHours {
	t.Helper()
	z, err := newZoneHours(city)
	if err != nil {
		t.Fatal(err)
	}
	z.from, z.to, z.days = hours[0], hours[1], days
	return z
}

func TestAgendaZoneOvernightAndRealTransitions(t *testing.T) {
	tokyo := zoneForTest(t, "Asia/Tokyo", [2]int{22 * 60, 2 * 60}, 1<<time.Monday)
	mid := time.Date(2026, 12, 29, 0, 0, 0, 0, tokyo.loc)
	for _, tc := range []struct {
		start, length int
		ok            bool
	}{
		{-60, 180, true}, {-121, 30, false}, {0, 120, true}, {60, 61, false}, {120, 15, false}, {24 * 60, 60, false},
	} {
		at := mid.Add(time.Duration(tc.start) * time.Minute)
		if tokyo.available(at, at.Add(time.Duration(tc.length)*time.Minute)) != tc.ok {
			t.Fatal(tc)
		}
	}
	ny := zoneForTest(t, "America/New_York", [2]int{60, 90}, zoneEveryDay)
	// 01:15 twice on the fall-back morning. 01:30 to 01:59 crosses
	// the closed window even though both endpoints are acceptable.
	fold := time.Date(2027, 11, 7, 5, 15, 0, 0, time.UTC)
	if fold.In(ny.loc).Format("15:04") != "01:15" || fold.Add(time.Hour).In(ny.loc).Format("15:04") != "01:15" {
		t.Fatal(fold)
	}
	if ny.available(fold, fold.Add(time.Hour)) {
		t.Fatal("missed the unavailable interval during a fold")
	}
	ny.from, ny.to = 0, 1440
	if !ny.available(fold, fold.Add(5*time.Hour)) {
		t.Fatal("full-day window broke at offset change")
	}
	q := zoneMeeting{places: []zoneHours{ny}, minutes: 30, count: 3, interval: 1}
	if _, err := q.parseWhen("2027-03-14", "02:30"); err == nil {
		t.Fatal("accepted DST gap")
	}
	first, err := q.parseWhen("2027-03-07", "02:30")
	if err != nil || q.canBook(first, nil) {
		t.Fatal("repeated missing hour not rejected", err)
	}
	if _, err = q.occurrence(fold.Add(time.Hour), 0); err == nil {
		t.Fatal("ambiguous repeated hour")
	}
	v, err := q.parseWhen("2027-03-14", "01:45")
	if err != nil {
		t.Fatal(err)
	}
	r, err := q.occurrence(v, 0)
	if err != nil || r.until.Format("15:04") != "03:15" || r.until.Sub(r.at) != 30*time.Minute {
		t.Fatal(err, r)
	}
}

func TestAgendaZoneRecurringSuggestions(t *testing.T) {
	london := zoneForTest(t, "Europe/London", [2]int{8 * 60, 18 * 60}, zoneWorkdays)
	ny := zoneForTest(t, "America/New_York", [2]int{9 * 60, 10 * 60}, zoneWorkdays)
	q := zoneMeeting{places: []zoneHours{london, ny}, minutes: 30, count: 1, interval: 1}
	at, err := q.parseWhen("2027-03-08", "14:00")
	if err != nil || !q.canBook(at, nil) {
		t.Fatal(err)
	}
	q.count = 2
	if q.canBook(at, nil) {
		t.Fatal("following Monday shifted outside the New York window")
	}
	q.places[1].to = 11 * 60
	if !q.canBook(at, nil) {
		t.Fatal("two occurrences should fit")
	}
	block := zoneSpan{at: at.AddDate(0, 0, 7), until: at.AddDate(0, 0, 7).Add(15 * time.Minute), title: "忙碌"}
	options := q.options(at, []zoneSpan{block})
	if len(options) == 0 || options[0].first.Format("2006-01-02 15:04") != "2027-03-08 14:15" || options[0].last.Format("15:04") != "14:30" {
		t.Fatal(options)
	}
	f := empty()
	editor, err := q.prefill(&f, options[0].first)
	if err != nil || len(f.Board.Entries) != 0 {
		t.Fatal(err)
	}
	editor.title.Set("开源交流")
	candidate, id, err := editor.candidate(f)
	if err != nil {
		t.Fatal(err)
	}
	spec := candidate.Schedules[id]
	if spec.Zone != "Europe/London" || spec.Rule.Count != 2 || spec.Rule.Interval != 1 || spec.End != "2027-03-08T14:45" {
		t.Fatal(spec)
	}
	found := candidate.zoneBusy(at, at.AddDate(0, 0, 14))
	if len(found) != 2 || found[1].at.In(ny.loc).Format("15:04") != "10:15" || q.canBook(options[0].first, found) {
		t.Fatal("chosen event disagrees with suggested wall times", found)
	}
}

func TestAgendaZoneHiddenAppointments(t *testing.T) {
	f := scheduledField(t, "2026-12-28", Schedule{End: "2026-12-30"})
	if _, err := f.putCalendar(LocalCalendar{ID: homeCalendarID, Name: "隐藏", Color: "blue", Hidden: true}); err != nil {
		t.Fatal(err)
	}
	f.Board.Entries = append(f.Board.Entries, Entry{ID: "point", Kind: "event", Title: "稍等", At: "2026-12-30T10:00"})
	busy := f.zoneBusy(parseDay("2026-12-29"), parseDay("2027-01-03"))
	if len(busy) != 2 {
		t.Fatal(busy)
	}
	local := zoneForTest(t, "", [2]int{10 * 60, 11 * 60}, zoneEveryDay)
	q := zoneMeeting{places: []zoneHours{local}, minutes: 30, count: 1, interval: 1}
	result := q.options(parseDay("2026-12-29"), busy)
	if len(result) == 0 || scheduleStamp(result[0].first, false) != "2026-12-30T10:15" {
		t.Fatal(result)
	}
}

func TestAgendaZoneDraftGuard(t *testing.T) {
	d := newTimeZoneDraft(now, 10*60)
	for _, bad := range []struct {
		key, start, end string
		days            uint8
	}{
		{"Mars/City", "09:00", "18:00", 1}, {"UTC", "09:00", "09:00", 1}, {"UTC", "09:00", "24:01", 1}, {"UTC", "09:00", "10:00", 0},
	} {
		if err := d.applyPlace(2, bad.key, bad.start, bad.end, bad.days); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	if err := d.applyPlace(2, "UTC", "09:00", "18:00", zoneWorkdays); err != nil {
		t.Fatal(err)
	}
	if err := d.applyPlace(3, "UTC", "09:00", "17:00", zoneWorkdays); err == nil {
		t.Fatal("duplicate")
	}
	if err := d.applyPlace(3, "Europe/Paris", "09:00", "17:00", zoneWorkdays); err != nil {
		t.Fatal(err)
	}
	if err := d.applyPlace(4, "Pacific/Auckland", "09:00", "17:00", zoneWorkdays); err == nil {
		t.Fatal("more than four places")
	}
	_, at, err := d.query()
	if err != nil {
		t.Fatal(err)
	}
	d.useAnchor(2, at)
	_, back, err := d.query()
	if err != nil || !back.Equal(at) {
		t.Fatal("anchor altered absolute time", err, back)
	}
	d.remove(2)
	_, back, err = d.query()
	if err != nil || !back.Equal(at) || d.anchor != 0 {
		t.Fatal("removed anchor lost absolute time", err, back)
	}
}

func TestAgendaZonePanel(t *testing.T) {
	h := agendaRig(t)
	h.btn("更多日历操作")
	h.btn("多时区对照")
	d := h.agenda.zones
	if d == nil {
		t.Fatal("missing zones page")
	}
	d.date.Set("2027-03-08")
	d.clock.Set("22:00")
	h.settle()
	h.shot("calendar-zones")
	h.btn("添加对照时区")
	h.btn("东京")
	h.btn("所有星期")
	h.btn("全天可约")
	h.shot("calendar-zone-editor")
	h.btn("应用城市设置")
	if len(d.places) != 3 || d.places[2].key != "Asia/Tokyo" {
		t.Fatal(d.places)
	}
	h.btn("按东京时间对照")
	d.count.Set("3")
	h.settle()
	h.btn("隔周")
	h.btn("逐次对照 · 共 3 次")
	h.shot("calendar-zone-series")
	h.tt.Resize(360, 640)
	h.settle()
	h.shot("calendar-zone-narrow")
	h.tt.Resize(1410, 920)
	h.settle()
	h.btn("逐次对照 · 共 3 次")
	h.btn("按对照时刻新建")
	if h.modal.Peek() != "schedule" || len(h.undo) != 0 || h.agenda.editor.zone.Peek() != "Asia/Tokyo" || h.agenda.editor.interval.Peek() != "2" {
		t.Fatal("unexpected prefill", h.modal.Peek())
	}
	h.tt.Type("社区讨论")
	h.btn("保存日程")
	if len(h.undo) != 1 || h.modal.Peek() != "agenda" {
		t.Fatal(h.modal.Peek(), h.formError.Peek())
	}
	e := h.field.Board.Entries[len(h.field.Board.Entries)-1]
	if e.Title != "社区讨论" || !strings.HasPrefix(e.At, "2027-03-") || h.field.Schedules[e.ID].Rule.Count != 3 {
		t.Fatal(e)
	}
}
