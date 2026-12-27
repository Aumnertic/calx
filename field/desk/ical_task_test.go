package main

import (
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"
)

func taskICalendar(id, title, fields string) string {
	return "BEGIN:VTODO\nUID:" + id + "\nSUMMARY:" + title + "\nDTSTAMP:20261201T000000Z\n" + fields + "\nEND:VTODO"
}

const taskAlarm = "BEGIN:VALARM\nACTION:DISPLAY\nTRIGGER;RELATED=END:-PT30M\nDESCRIPTION:别忘了\nEND:VALARM"

func TestICalendarTaskMixedRoundTrip(t *testing.T) {
	raw := calendarTestText(strings.Join([]string{
		icalTestEvent("meeting", ":20261226T090000", "DURATION:PT30M"),
		taskICalendar("todo-1", "🚩 交报告", "DTSTART;TZID=Asia/Shanghai:20261226T121500\nDUE:20261227T160000Z\nPERCENT-COMPLETE:40\nSTATUS:IN-PROCESS\nPRIORITY:2\nLOCATION:机房\n"+taskAlarm),
		taskICalendar("todo-2", "已完成", "DUE;VALUE=DATE:20261228\nCOMPLETED:20261225T011500Z\nSTATUS:COMPLETED"),
		taskICalendar("todo-3", "无截止", "DESCRIPTION:第一行\\n第二行"),
	}, "\n"))
	f := empty()
	x := newICalExchange()
	x.preview(&f, raw)
	x.destination.Set(newCalendarChoice)
	x.name.Set("考核")
	added, err := x.candidate(f)
	if err != nil || len(added.Board.Entries) != 4 {
		t.Fatal(err, x.status.Peek(), x.rows)
	}
	ids := existingICalUIDs(&added)
	s := added.Schedules[ids["todo-1"]]
	if s.Task == nil || s.Task.Start != "2026-12-26T12:15" || s.Task.Due != "2026-12-28T00:00" || !s.Task.DueAlarm || s.Task.Progress == nil || *s.Task.Progress != 40 || s.Task.Priority != 2 || !s.Task.InProgress || s.Location != "机房" {
		t.Fatal(s)
	}
	deadline := time.Date(2026, 12, 27, 16, 0, 0, 0, time.UTC)
	local := deadline.In(time.Local)
	if e := added.entry(ids["todo-1"]); e.Due != day(local) || e.Kind != "todo" || e.Status != "" {
		t.Fatal(e)
	}
	if e := added.entry(ids["todo-2"]); e.Due != "2026-12-28" || e.Status != "done" {
		t.Fatal(e)
	}
	if e := added.entry(ids["todo-3"]); e.Due != "" || e.Note != "第一行\n第二行" || added.Schedules[e.ID].Task.Start != "" {
		t.Fatal(e)
	}
	index := agendaRecords(&added)
	found := false
	for _, it := range index.days[parseDay(day(local))] {
		if it.id == ids["todo-1"] && it.kind == agendaDue && it.clockRange() == local.Format("15:04") {
			found = true
		}
	}
	if !found {
		t.Fatal(index.days)
	}
	added.Calendars[0].Hidden = true
	if visible := (agendaFilter{done: true}).filter(index, &added); len(visible.dates) != 0 {
		t.Fatal("hidden tasks", visible)
	}
	alerts := added.alertsBetween(deadline.Add(-time.Hour), deadline)
	if len(alerts) != 1 || alerts[0].key.at != deadline.Add(-30*time.Minute).Unix() {
		t.Fatal(alerts)
	}
	x.preview(&added, raw)
	if len(x.chosen()) != 0 {
		t.Fatal("duplicate import", x.rows)
	}
	x.exportCalendar(&added, s.Calendar)
	if len(x.chosen()) != 4 {
		t.Fatal(x.rows)
	}
	out, err := encodeICalendar(x.chosen(), now)
	if err != nil {
		t.Fatal(err)
	}
	rows, _, err := icalReadRows(out)
	if err != nil || len(rows) != 4 {
		t.Fatal(err, string(out))
	}
	for _, r := range rows {
		id := ids[r.spec.UID]
		want := added.Schedules[id]
		want.ImportBase = nil
		want.Calendar = ""
		if r.problem != "" || !reflect.DeepEqual(r.spec, want) || r.event.Status != added.entry(id).Status || r.event.Due != added.entry(id).Due {
			t.Fatalf("roundtrip=%+v want=%+v", r, want)
		}
	}
}

func TestICalendarTaskStatusAndReview(t *testing.T) {
	f := empty()
	x := newICalExchange()
	file := func(status, date string) []byte {
		return calendarTestText(taskICalendar("T", "任务", "DUE:"+date+"T090000Z\nSTATUS:"+status+"\n"+taskAlarm))
	}
	x.preview(&f, file("NEEDS-ACTION", "20261226"))
	base, err := x.candidate(f)
	if err != nil {
		t.Fatal(err)
	}
	id := base.Board.Entries[0].ID
	local := base.clone()
	local.entry(id).Status = "done"
	local.entry(id).Due = day(parseDay(base.entry(id).Due).AddDate(0, 0, 1))
	if err := local.reconcileSchedules(base); err != nil {
		t.Fatal(err)
	}
	task := local.Schedules[id].Task
	if task.Completed == "" || task.Due != "2026-12-27T09:00" || len(local.alertsBetween(parseDay("2026-12-25"), parseDay("2026-12-30"))) != 0 {
		t.Fatal(task)
	}
	x.preview(&local, file("IN-PROCESS", "20261228"))
	u := x.rows[0].update
	if u == nil || len(u.fields) != 2 || x.rows[0].selected {
		t.Fatal(x.rows)
	}
	for i, d := range u.fields {
		if d.take || !d.conflict {
			t.Fatal("local edits not protected", d)
		}
		u.fields[i].take = d.key == "timing"
	}
	x.rows[0].selected = true
	after, err := x.candidate(local)
	if err != nil {
		t.Fatal(err)
	}
	if after.entry(id).Status != "done" || after.Schedules[id].Task.Due != "2026-12-28T09:00" || after.Schedules[id].Task.Completed != task.Completed {
		t.Fatal(after.entry(id))
	}
	x.preview(&after, file("IN-PROCESS", "20261228"))
	if len(x.rows[0].update.fields) != 1 || x.rows[0].update.fields[0].key != "status" {
		t.Fatal(x.rows[0].update)
	}
	clear := after.clone()
	clear.entry(id).Due = ""
	if clear.reconcileSchedules(after) == nil {
		t.Fatal("silently removed alarm")
	}
	if err := (calendarTaskInput{done: false}).apply(&clear, id); err != nil {
		t.Fatal(err)
	}
	if clear.Schedules[id].Reminder != nil || clear.entry(id).Status != "" || clear.Schedules[id].Task.Completed != "" || !maps.Equal(clear.Schedules[id].ImportBase, after.Schedules[id].ImportBase) {
		t.Fatal(clear.Schedules[id])
	}
}

func TestICalendarTaskErrors(t *testing.T) {
	for _, fields := range []string{"DUE;VALUE=DATE:20261226\nDTSTART:20261225T100000", "DUE;VALUE=DATE:20261226\nDURATION:P1D", "DTSTART:20261225T100000\nDUE:20261225T090000", "PERCENT-COMPLETE:101", "PRIORITY:10", "RRULE:FREQ=DAILY", "COMPLETED:20261225T090000", "STATUS:CANCELLED", taskAlarm, "UID:X"} {
		rows, _, err := icalReadRows(calendarTestText(taskICalendar("T", "错误", fields)))
		if err != nil || len(rows) != 1 || rows[0].problem == "" {
			t.Fatal(fields, err, rows)
		}
	}
	f := empty()
	x := newICalExchange()
	x.preview(&f, calendarTestText(taskICalendar("T", "短任务", "DTSTART;VALUE=DATE:20261227\nDURATION:P1D")))
	if len(x.chosen()) != 1 || x.chosen()[0].event.Due != "2026-12-28" {
		t.Fatal(x.rows)
	}
}

func TestICalendarTaskUI(t *testing.T) {
	h := agendaRig(t)
	h.btn("日历文件")
	h.agenda.exchange.preview(&h.field, calendarTestText(taskICalendar("due-item", "整理实验日志", "")))
	h.settle()
	h.btn("新建导入日历")
	h.tt.Type("课程")
	h.btn("导入所选日程")
	h.btn("管理日历")
	h.btn("管理日历待办")
	h.btn("管理待办 整理实验日志")
	h.btn("归入 本地日历")
	h.btn("待办截止")
	if !h.tt.Focused("待办截止") {
		t.Fatal("deadline input not focused")
	}
	h.tt.Type("2026-12-27 16:00")
	h.settle()
	if !h.tt.HasText("2026-12-27 16:00") {
		t.Fatalf("first edit missing with panel %s focus %v", h.agenda.panel.Peek(), h.tt.Focused("待办截止"))
	}
	h.btn("提前提醒分钟")
	if !h.tt.Focused("提前提醒分钟") {
		t.Fatal("reminder input not focused")
	}
	h.tt.Type("15")
	h.shot("calendar-task-edit")
	h.btn("保存待办日历")
	id := existingICalUIDs(&h.field)["due-item"]
	spec := h.field.Schedules[id]
	if spec.Calendar != "" || spec.Task.Due != "2026-12-27T16:00" || !spec.Task.DueAlarm || spec.Reminder == nil || *spec.Reminder != 15 || day(h.agenda.date) != "2026-12-27" {
		t.Fatal(spec, h.agenda.date)
	}
}
