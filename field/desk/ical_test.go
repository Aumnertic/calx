package main

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func calendarTestText(body string) []byte {
	return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Cal tests//EN\r\n" + body + "\r\nEND:VCALENDAR\r\n")
}

func icalTestEvent(uid, start, extra string) string {
	return fmt.Sprintf("BEGIN:VEVENT\nUID:%s\nSUMMARY:读书会 %s\nDTSTAMP:20261201T000000Z\nDTSTART%s\n%s\nEND:VEVENT", uid, uid, start, extra)
}

func TestICalendarRoundTrip(t *testing.T) {
	lead := 15
	note := "本次调整\n同一个系列"
	title := strings.Repeat("存储引擎🐾", 14) + ",;\\"
	src := []icalRecord{
		{event: Entry{ID: "a", Kind: "event", Title: title, Note: "注释\n第二行；🍎", At: "2026-03-05T10:15"},
			spec: Schedule{UID: "series@cal", Location: "楼下, 会议室; A", Zone: "America/New_York", End: "2026-03-05T12:30",
				Rule: ScheduleRule{Frequency: "weekly", Interval: 1, Weekdays: []time.Weekday{time.Thursday, time.Saturday}, Until: "2026-05-30"},
				Exceptions: map[string]ScheduleException{
					"2026-03-07": {Canceled: true},
					"2026-03-12": {At: "2026-03-13T13:00", End: "2026-03-13T16:20", Title: "改为周五", Note: &note},
				}, Reminder: &lead}},
		{event: Entry{ID: "b", Kind: "event", Title: "全天", At: "2026-03-08"}, spec: Schedule{UID: "allday", End: "2026-03-10"}},
		{event: Entry{ID: "c", Kind: "event", Title: "未填写时长", At: "2026-03-08T00:00"}, spec: Schedule{UID: "clock", Zone: "UTC"}},
		{event: Entry{ID: "d", Kind: "event", Title: "浮动时间", At: "2026-03-08T14:55"}, spec: Schedule{UID: "floating"}},
	}
	raw, err := encodeICalendar(src, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range bytes.Split(raw, []byte("\r\n")) {
		if len(line) > 75 || !utf8.Valid(line) || bytes.ContainsAny(line, "\r\n") {
			t.Fatalf("invalid fold %q", line)
		}
	}
	for _, part := range []string{"BEGIN:VTIMEZONE", "BEGIN:DAYLIGHT", "TZOFFSETFROM:-0500", "EXDATE;TZID=America/New_York:20260307T101500", "RECURRENCE-ID;TZID=America/New_York:20260312T101500", "TRIGGER:-PT15M", "DTSTART:20260308T000000Z", "DTSTART;VALUE=DATE:20260308"} {
		if !strings.Contains(string(raw), part) {
			t.Fatal("missing", part)
		}
	}
	again, _, err := icalReadRows(raw)
	if err != nil || len(again) != len(src) {
		t.Fatal(err, len(again))
	}
	for i, r := range again {
		if r.problem != "" || r.event.At != src[i].event.At || r.event.Title != src[i].event.Title || r.event.Note != src[i].event.Note || !reflect.DeepEqual(r.spec, src[i].spec) {
			t.Fatalf("round trip %d: %+v\nwant %+v", i, r, src[i])
		}
	}
}

func TestICalendarOriginalStartAndZone(t *testing.T) {
	// The detached occurrence appears before its master. Its recurrence
	// ID is given in UTC rather than the master's local wall time.
	raw := calendarTestText(icalTestEvent("u", ":20261211T020000Z", "RECURRENCE-ID:20261210T013000Z\nDTEND:20261211T040000Z") + "\n" +
		icalTestEvent("u", ";TZID=\"Asia/Shanghai\":20261201T093000", "DURATION:PT45M\nRRULE:FREQ=DAILY;COUNT=12\nEXDATE:20261202T013000Z,20261203T013000Z"))
	rows, _, err := icalReadRows(raw)
	if err != nil || len(rows) != 1 || rows[0].problem != "" {
		t.Fatal(rows, err)
	}
	s := rows[0].spec
	if s.End != "2026-12-01T10:15" || len(s.Exceptions) != 3 || !s.Exceptions["2026-12-02"].Canceled || s.Exceptions["2026-12-10"].At != "2026-12-11T10:00" || s.Exceptions["2026-12-10"].End != "2026-12-11T12:00" {
		t.Fatal(s)
	}
}

func TestICalendarRejectsLossyData(t *testing.T) {
	for _, tc := range []struct{ start, extra, want string }{
		{":20261201T100000", "RRULE:FREQ=HOURLY", "重复"},
		{":20261201T100000", "RRULE:FREQ=MONTHLY;BYDAY=1MO", "月度星期"},
		{":20261201T100000", "RRULE:FREQ=DAILY;COUNT=1;UNTIL=20261202T100000", "结束日期"},
		{":20261201T100000", "RRULE:FREQ=DAILY;BYHOUR=10", "BYHOUR"},
		{":20261201T100000", "RDATE:20261202T110000", "RDATE"},
		{":20261201T100000", "DTEND:20261201T110000\nDURATION:PT1H", "DURATION"},
		{";TZID=Unmapped/Zone:20261201T100000", "", "时区"},
		{";TZID=America/New_York:20260308T023000", "", "夏令时"},
		{";VALUE=DATE:20261201", "DTEND:20261201T101010", "类型"},
		{";VALUE=DATE:20261201", "DURATION:PT24H", "全天"},
		{":20261201T100000", "BEGIN:VALARM\nACTION:DISPLAY\nTRIGGER;RELATED=END:-PT5M\nEND:VALARM", "开始时间"},
		{":20261201T100000", "STATUS:CANCELLED", "取消"},
		{":20261201T100000", "RECURRENCE-ID:20261202T100000", "主事件"},
	} {
		raw := calendarTestText(icalTestEvent("broken", tc.start, tc.extra))
		rows, _, err := icalReadRows(raw)
		if err != nil || len(rows) != 1 || !strings.Contains(rows[0].problem, tc.want) {
			t.Fatalf("%+v: %v %+v", tc, err, rows)
		}
	}
	for _, invalid := range [][]byte{nil, []byte("BEGIN:VEVENT"), []byte("BEGIN:VCALENDAR\nVERSION:2.0\nEND:OTHER"), calendarTestText("METHOD:CANCEL"), calendarTestText("BEGIN:VJOURNAL\nEND:VJOURNAL")} {
		if _, _, err := icalReadRows(invalid); err == nil {
			t.Fatal("accepted", string(invalid))
		}
	}
}

func TestICalendarSelectionAndDedup(t *testing.T) {
	f := empty()
	e := Entry{ID: "local", Kind: "event", Title: "本地记录", At: "2026-12-26"}
	f.Board.Entries = append(f.Board.Entries, e)
	raw := calendarTestText(strings.Join([]string{
		icalTestEvent(calendarUID(e, Schedule{}), ":20261226T103000", ""),
		icalTestEvent("one", ":20261226T110000", "DURATION:PT1H"),
		icalTestEvent("two", ":20261226T130000", ""),
		icalTestEvent("three", ":20261226T130000", "STATUS:CANCELLED"),
	}, "\n"))
	x := newICalExchange()
	x.preview(&f, raw)
	if len(x.chosen()) != 2 || x.rows[0].problem == "" || x.rows[3].problem == "" {
		t.Fatal(x.rows)
	}
	x.rows[2].selected = false
	next, err := x.candidate(f)
	if err != nil || len(next.Board.Entries) != 2 || *next.entry("local") != e || len(f.Board.Entries) != 1 {
		t.Fatal(err)
	}
	if _, err := x.candidate(next); err == nil {
		t.Fatal("accepted a second import after stale preview")
	}
	x.preview(&next, raw)
	if len(x.chosen()) != 1 || x.chosen()[0].spec.UID != "two" {
		t.Fatal(x.rows)
	}
	dup := icalTestEvent("same", ":20261226T100000", "")
	x.preview(&f, calendarTestText(dup+"\n"+dup))
	if len(x.chosen()) != 0 || len(x.rows) != 1 || x.rows[0].problem == "" {
		t.Fatal("repeated master UID")
	}
}

func TestICalendarPasteAndCommit(t *testing.T) {
	h := setup(t)
	raw := calendarTestText(icalTestEvent("A", ":20261226T113000", "DURATION:PT1H") + "\n" + icalTestEvent("B", ";VALUE=DATE:20261225", ""))
	h.openAgenda()
	h.settle()
	h.openICalendar()
	h.settle()
	h.shot("calendar-file")
	h.btn("日历文件内容")
	h.tt.Type(string(raw))
	h.btn("预览日历")
	h.shot("calendar-preview")
	h.btn("选择日程 读书会 B")
	count := len(h.field.Board.Entries)
	h.btn("导入所选日程")
	if len(h.field.Board.Entries) != count+1 || h.modal.Peek() != "agenda" || len(h.undo) != 1 {
		t.Fatal("wrong import result")
	}
	h.openICalendar()
	h.settle()
	h.btn("导出日历")
	x := h.agenda.exchange
	if x.mode != "export" || len(x.chosen()) < 1 {
		t.Fatal("export selection")
	}
	h.shot("calendar-export")
	if _, err := encodeICalendar(x.chosen(), now); err != nil {
		t.Fatal(err)
	}
	h.key(ui.KeyEscape)
}
