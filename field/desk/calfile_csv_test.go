package main

import (
	"bytes"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"
)

func calendarCSVRows(t *testing.T, src string, prefs csvCalendarOptions) []icalRecord {
	t.Helper()
	table, err := readCalendarCSV([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	rows, _, err := table.records(prefs)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestCalendarCSVCommonHeadersAndQuotes(t *testing.T) {
	source := "\ufeffSubject,Start Date,Start Time,End Date,End Time,All Day Event,Description,Location,Private,UID,Time Zone,Reminder Minutes\r\n" +
		"\"报告, \"\"第 1 次\"\"\",12/26/2026,9:15 AM,12/26/2026,12:10 PM,False,\"第一行\r\n第二行\",实验室,True,report@cal,Asia/Shanghai,15\r\n" +
		"全天假期,12/27/2026,,12/28/2026,,True,,,False,rest@cal,,\r\n" +
		"读书会,12/26/2026,10:05:14 PM,,,,,,,,UTC,\r\n"
	rows := calendarCSVRows(t, source, csvCalendarOptions{})
	if len(rows) != 3 || rows[0].problem != "" || rows[1].problem != "" || rows[2].problem != "" {
		t.Fatal(rows)
	}
	r := rows[0]
	if r.event.Title != "报告, \"第 1 次\"" || r.event.Note != "第一行\n第二行" || r.spec.UID != "report@cal" || r.spec.Class != "PRIVATE" || r.spec.Location != "实验室" || r.event.At != "2026-12-26T09:15" || r.spec.End != "2026-12-26T12:10" || r.spec.Zone != "Asia/Shanghai" || *r.spec.Reminder != 15 {
		t.Fatal(r)
	}
	if rows[1].event.At != "2026-12-27" || rows[1].spec.End != "2026-12-29" {
		t.Fatal(rows[1])
	}
	if rows[2].event.At != "2026-12-26T22:05:14" || rows[2].spec.End != "" {
		t.Fatal(rows[2])
	}
	out, err := encodeCalendarCSV(rows)
	if err != nil || !bytes.HasPrefix(out, []byte{0xef, 0xbb, 0xbf}) {
		t.Fatal(err)
	}
	again := calendarCSVRows(t, string(out), csvCalendarOptions{})
	for i, r := range again {
		if !reflect.DeepEqual(r, rows[i]) {
			t.Fatalf("record %d\n%+v\n%+v", i, r, rows[i])
		}
	}
	ical, err := encodeICalendar(rows, now)
	if err != nil {
		t.Fatal(err)
	}
	items, _, err := icalReadRows(ical)
	if err != nil || len(items) != 3 || items[0].spec.Class != "PRIVATE" || items[0].event.Note != rows[0].event.Note {
		t.Fatal(err, items)
	}
}

func TestCalendarCSVChineseAndLocale(t *testing.T) {
	source := "sep=;\r\n主题;开始日期;开始时间;结束日期;结束时间;全天事件;提醒开/关;提醒日期;提醒时间;位置;说明;个人备注\r\n" +
		"小组例会;2026年12月28日;下午 2:15;2026/12/28;16:00;否;是;2026/12/28;13:45;教室;分享;不写入\r\n" +
		"假日;30/12/2026;上午 12:00;31/12/2026;00:00;是;关;30/12/2026;08:00;;;;\r\n"
	source = strings.ReplaceAll(source, "08:00;;;;", "08:00;;;")
	table, err := readCalendarCSV([]byte(source))
	if err != nil || table.delimiter != ';' || !table.outlook || table.fields[11] != csvUnknown {
		t.Fatal(err, table)
	}
	rows, notes, err := table.records(csvCalendarOptions{dayFirst: true, exclusive: true, zone: "Asia/Shanghai"})
	if err != nil || len(rows) != 2 || len(notes) != 1 {
		t.Fatal(err, rows)
	}
	first, second := rows[0], rows[1]
	if first.event.At != "2026-12-28T14:15" || first.spec.Zone != "Asia/Shanghai" || first.spec.Reminder == nil || *first.spec.Reminder != 30 || first.event.Note != "分享" || first.problem != "" {
		t.Fatal(first)
	}
	if second.event.At != "2026-12-30" || second.spec.End != "2026-12-31" || second.spec.Reminder != nil || second.spec.Zone != "" || second.problem != "" {
		t.Fatal(second)
	}
	if _, _, err := table.records(csvCalendarOptions{zone: "Not/AZone"}); err == nil {
		t.Fatal("invalid fallback zone")
	}
	iso := calendarCSVRows(t, "标题\t开始日期\t结束日期\n跨夜\t2026-12-26 23:30\t2026-12-27T01:00", csvCalendarOptions{})
	if iso[0].event.At != "2026-12-26T23:30" || iso[0].spec.End != "2026-12-27T01:00" {
		t.Fatal(iso)
	}
}

func TestCalendarCSVValidationIsPerRecord(t *testing.T) {
	for _, bad := range []string{"", "Title,Start Date", "Subject,标题,Start Date\nA,B,2026-12-25", "Subject,Start Date\n\"oops,12/03/2026", "Subject,Start Date\n\x80\x80\x80", "Date,Location\n2026-12-26,room"} {
		if _, err := readCalendarCSV([]byte(bad)); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	for _, tc := range []struct{ header, values, problem string }{
		{"Start Time,All Day Event", "10:00,TRUE", "全天"},
		{"Start Time,All Day Event", ",False", "缺少开始时间"},
		{"Start Time,End Date", "08:00,12/26/2026", "结束时间"},
		{"Start Time,End Time", "17:00,16:00", "晚于"},
		{"Start Time,End Time", "25:00,", "时刻"},
		{"Reminder On/Off", "True", "提醒"},
		{"Reminder Minutes", "-4", "提醒"},
		{"RRULE", "FREQ=WEEKLY", "重复"},
		{"Start Time,Time Zone", "12:00,Mars/Invalid", "时区"},
		{"Start Time,Time Zone,End Time Zone", "12:00,UTC,Asia/Shanghai", "时区"},
		{"Start Time", "09:00,extra", "列"},
		{"Status", "CANCELLED", "取消"},
	} {
		text := "Subject,Start Date," + tc.header + "\n异常,12/26/2026," + tc.values
		rows := calendarCSVRows(t, text, csvCalendarOptions{})
		if len(rows) != 1 || !strings.Contains(rows[0].problem, tc.problem) || !strings.Contains(rows[0].problem, "第 2 行") {
			t.Fatalf("%+v %+v", tc, rows)
		}
	}
	duplicates := calendarCSVRows(t, "标题,开始日期,UID\nA,2026-12-27,xx\nB,2026-12-30,xx\nC,2026-12-27,\nC,2026-12-27,", csvCalendarOptions{})
	if duplicates[0].problem == "" || duplicates[1].problem == "" || duplicates[2].problem != "" || duplicates[3].problem == "" {
		t.Fatal(duplicates)
	}
	for _, item := range []icalRecord{
		{event: Entry{Kind: "todo", Title: "待办"}},
		{event: Entry{Kind: "event", Title: "=2+3", At: "2026-12-26"}},
		{event: Entry{Kind: "event", Title: "记录", At: "2026-12-26", Note: "  +4"}},
		{event: Entry{Kind: "event", Title: "秘密", At: "2026-12-26"}, spec: Schedule{Class: "CONFIDENTIAL"}},
		{event: Entry{Kind: "event", Title: "重复", At: "2026-12-26"}, spec: Schedule{Rule: ScheduleRule{Frequency: "daily", Interval: 1}}},
	} {
		if _, err := encodeCalendarCSV([]icalRecord{item}); err == nil {
			t.Fatal("unsafe export", item)
		}
	}
}

func TestCalendarCSVUpdateAndConflicts(t *testing.T) {
	base := scheduledField(t, "2026-12-26T10:00", Schedule{End: "2026-12-26T11:00", Rule: ScheduleRule{Frequency: "weekly", Interval: 1, Weekdays: []time.Weekday{time.Saturday}}})
	x := newICalExchange()
	source := []byte("Subject,Start Date,Start Time,End Time,UID,Private\n读书会,2027-01-02,10:30,11:30,external-id,True\n练习,2027-01-02,12:00,,,False\n喝茶,2027-01-02,13:00,14:00,,False\n休息,2027-01-02,13:05,,,False")
	process := func(f *Field, payload []byte) {
		x.preview(f, payload)
		if x.mode != "mapping" || len(x.chosen()) != 0 {
			t.Fatalf("did not wait at mapping stage: %s", x.mode)
		}
		x.previewCSV(f, csvCalendarOptions{})
	}
	process(&base, source)
	if len(x.chosen()) != 4 || x.rows[0].conflict == "" || x.rows[1].conflict != "" || x.rows[2].conflict == "" || x.rows[3].conflict == "" {
		t.Fatal(x.rows)
	}
	next, err := x.candidate(base)
	if err != nil {
		t.Fatal(err)
	}
	process(&next, source)
	if len(x.chosen()) != 0 {
		t.Fatal("repeat produced duplicates", x.rows)
	}
	id := existingICalUIDs(&next)["external-id"]
	next.entry(id).Title = "本地改名"
	incoming := bytes.ReplaceAll(source, []byte("读书会"), []byte("课程"))
	incoming = bytes.ReplaceAll(incoming, []byte("10:30"), []byte("10:45"))
	process(&next, incoming)
	if len(x.chosen()) != 0 || x.rows[0].update == nil || len(x.rows[0].update.fields) != 2 {
		t.Fatal(x.rows)
	}
	x.rows[0].selected = true
	updated, err := x.candidate(next)
	if err != nil || updated.entry(id).Title != "本地改名" || updated.entry(id).At != "2027-01-02T10:45" || updated.Schedules[id].Class != "PRIVATE" || maps.Equal(next.Schedules[id].ImportBase, updated.Schedules[id].ImportBase) {
		t.Fatal(err, updated.entry(id))
	}
}

func TestCalendarCSVPaste(t *testing.T) {
	h := agendaRig(t)
	h.btn("日历文件")
	h.btn("日历文件内容")
	h.tt.Type("Subject,Start Date,Start Time,End Time,Other\n练习,01/02/2027,9:00 AM,10:00 AM,不导入")
	h.btn("预览日历")
	x := h.agenda.exchange
	if x.mode != "mapping" {
		t.Fatal(x.mode, x.status.Peek())
	}
	h.btn("按日 / 月 / 年读取")
	h.btn("未注明时区时使用")
	h.tt.Type("Asia/Shanghai")
	h.shot("calendar-csv-map")
	h.btn("核对 CSV 记录")
	if len(x.chosen()) != 1 || x.rows[0].event.At != "2027-02-01T09:00" || x.rows[0].spec.Zone != "Asia/Shanghai" {
		t.Fatal(x.rows)
	}
	h.btn("返回 CSV 字段映射")
	h.btn("核对 CSV 记录")
	h.shot("calendar-csv-review")
	h.btn("导入所选日程")
	if h.agenda.panel.Peek() != "" || len(h.undo) != 1 {
		t.Fatal("not installed")
	}
	e := h.field.Board.Entries[len(h.field.Board.Entries)-1]
	if e.Title != "练习" || e.Source != "CSV" || h.field.Schedules[e.ID].Zone != "Asia/Shanghai" {
		t.Fatal(e)
	}
}
