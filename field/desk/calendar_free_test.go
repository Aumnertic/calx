package main

import (
	"slices"
	"testing"
	"time"
)

func freeTestField() *Field {
	f := empty()
	f.Schedules = map[string]Schedule{}
	f.Bin = map[string]string{}
	return &f
}
func freeTestEvent(f *Field, id, at, end string) {
	f.Board.Entries = append(f.Board.Entries, Entry{ID: id, Kind: "event", Title: id, At: at})
	if end != "" {
		f.Schedules[id] = Schedule{End: end}
	}
}

func TestCalendarFreeOccupiedIntervalsAndMarkers(t *testing.T) {
	f := freeTestField()
	freeTestEvent(f, "跨日", "2026-12-27T23:00", "2026-12-28T09:15")
	freeTestEvent(f, "上午", "2026-12-28T09:00", "2026-12-28T10:00")
	freeTestEvent(f, "冲突", "2026-12-28T09:30", "2026-12-28T10:30")
	freeTestEvent(f, "相邻", "2026-12-28T10:30", "2026-12-28T11:00")
	freeTestEvent(f, "未标时长", "2026-12-28T14:00", "")
	freeTestEvent(f, "夜间", "2026-12-28T18:00", "2026-12-29T10:00")
	freeTestEvent(f, "全天", "2026-12-29", "")
	freeTestEvent(f, "已完成", "2026-12-28T11:00", "2026-12-28T13:00")
	f.entry("已完成").Status = "done"
	freeTestEvent(f, "已暂停", "2026-12-28", "")
	f.entry("已暂停").Status = "paused"
	freeTestEvent(f, "已回收", "2026-12-28", "")
	f.Bin["已回收"] = "2026-12-26"
	f.Board.Entries = append(f.Board.Entries, Entry{ID: "activity", Kind: "activity", At: "2026-12-28T12:00", Due: "2026-12-28", Review: "2026-12-29"})
	q, err := readFreeQuery("2026-12-28", "2026-12-29", "08:00", "19:00", "180", true, false)
	if err != nil {
		t.Fatal(err)
	}
	report := f.freeTime(q, time.Time{}, 0)
	date := parseDay("2026-12-28")
	want := []calendarOpening{
		{date, freeRange{660, 840}, freeRange{660, 840}},
		{date, freeRange{841, 1080}, freeRange{841, 1021}},
	}
	if !slices.Equal(report.slots, want) || report.points != 1 || report.allDay != 1 || report.conflicts < 1 {
		t.Fatal(report)
	}
	q.latest = true
	if got := f.freeTime(q, time.Time{}, 0).slots[1].proposed; got != (freeRange{900, 1080}) {
		t.Fatal(got)
	}
}

func TestCalendarFreeRecurringExceptionsAndMovedDays(t *testing.T) {
	f := freeTestField()
	freeTestEvent(f, "课程", "2026-12-21T13:00", "2026-12-21T16:00")
	f.Schedules["课程"] = Schedule{
		End: "2026-12-21T16:00", Rule: ScheduleRule{Frequency: "weekly", Interval: 1},
		Exceptions: map[string]ScheduleException{
			"2026-12-28": {Canceled: true},
			"2027-01-11": {At: "2026-12-29T13:00", End: "2026-12-29T15:30"},
		},
	}
	freeTestEvent(f, "跨年假期", "2026-12-30", "2027-01-02")
	q, err := readFreeQuery("2026-12-28", "2027-01-04", "13:00", "18:00", "210", false, false)
	if err != nil {
		t.Fatal(err)
	}
	r := f.freeTime(q, time.Time{}, 0)
	if r.skippedWeekends != 2 || r.allDay != 3 || len(r.slots) != 1 || day(r.slots[0].date) != "2026-12-28" || r.slots[0].proposed.end != 990 {
		t.Fatal(r)
	}
	q.weekends = true
	if r = f.freeTime(q, time.Time{}, 0); len(r.slots) != 3 || day(r.slots[1].date) != "2027-01-02" {
		t.Fatal(r)
	}
}

func TestCalendarFreeValidationPagingAndClock(t *testing.T) {
	for _, bad := range [][5]string{
		{"2026-02-29", "2026-12-31", "09:00", "17:00", "180"},
		{"2026-12-29", "2026-12-28", "09:00", "17:00", "180"},
		{"2026-12-29", "2026-12-30", "24:00", "17:00", "180"},
		{"2026-12-29", "2026-12-30", "08:60", "17:00", "180"},
		{"2026-12-29", "2026-12-30", "09:00", "08:00", "180"},
		{"2026-12-29", "2026-12-30", "09:00", "11:00", "180"},
		{"2026-12-29", "2026-12-30", "09:00", "17:00", "0"},
	} {
		if _, err := readFreeQuery(bad[0], bad[1], bad[2], bad[3], bad[4], false, false); err == nil {
			t.Fatal(bad)
		}
	}
	q, err := readFreeQuery("2026-12-01", "2027-03-30", "08:00", "24:00", "60", true, false)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.December, 26, 13, 15, 30, 0, time.Local)
	first := freeTestField().freeTime(q, now, 0)
	if first.pages < 3 || len(first.slots) != 14 || first.slots[0].proposed.start != 796 || day(first.first) != "2026-12-26" {
		t.Fatal(first)
	}
	last := freeTestField().freeTime(q, now, 200)
	if day(last.last) != "2027-03-30" || last.page+1 != last.pages {
		t.Fatal(last)
	}
	if freeStamp(last.last, 1440) != "2027-03-31 00:00" {
		t.Fatal("24:00 was not advanced")
	}
}

func TestCalendarFreeDST(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	old := time.Local
	time.Local = zone
	defer func() { time.Local = old }()
	q, err := readFreeQuery("2027-03-14", "2027-03-14", "01:00", "06:00", "180", true, false)
	if err != nil {
		t.Fatal(err)
	}
	result := freeTestField().freeTime(q, time.Time{}, 0)
	if len(result.slots) != 1 || result.slots[0].proposed != (freeRange{180, 360}) {
		t.Fatal(result)
	}
}

func TestCalendarFreeAgendaPickerAndEditor(t *testing.T) {
	h := setup(t)
	h.today = parseDay("2026-12-26")
	h.field = *freeTestField()
	freeTestEvent(&h.field, "课程", "2026-12-29T13:00", "2026-12-29T15:00")
	freeTestEvent(&h.field, "市集", "2026-12-30", "")
	before := syncFingerprint(h.field)
	h.startAgenda(parseDay("2026-12-28"), "month")
	h.settle()
	h.btn("找空档")
	h.shot("calendar-free")
	h.btn("4 小时")
	h.btn("靠后安排")
	h.shot("calendar-free-late")
	h.btn("选择空档 · 2026-12-28 14:00–18:00")
	d := h.agenda.editor
	if h.modal.Peek() != "schedule" || d == nil || d.start.Peek() != "2026-12-28 14:00" || d.end.Peek() != "2026-12-28 18:00" || h.dirty || syncFingerprint(h.field) != before {
		t.Fatal(h.modal.Peek(), d, h.dirty)
	}
	h.shot("calendar-free-editor")
	h.btn("返回日历")
	if h.modal.Peek() != "agenda" || syncFingerprint(h.field) != before || len(h.undo) != 0 {
		t.Fatal("canceled selection created event")
	}
	h.tt.Resize(350, 625)
	h.settle()
	h.agenda.panel.Set("free")
	h.settle()
	h.shot("calendar-free-small")
	if _, ok := h.tt.Find("时长（分）"); !ok {
		t.Fatal(h.tt.Texts())
	}
}

func TestCalendarFreeRechecksAtClick(t *testing.T) {
	h := setup(t)
	h.field = *freeTestField()
	h.today = parseDay("2026-12-15")
	h.startAgenda(parseDay("2026-12-28"), "month")
	h.settle()
	q, _ := readFreeQuery("2026-12-28", "2026-12-28", "13:00", "18:00", "180", true, false)
	offered := h.field.freeTime(q, h.today, 0).slots[0]
	freeTestEvent(&h.field, "新增会议", "2026-12-28T14:00", "2026-12-28T15:00")
	if err := h.openFreeTime(offered); err == nil || h.modal.Peek() != "agenda" {
		t.Fatal("double-booked after stale selection")
	}
}
