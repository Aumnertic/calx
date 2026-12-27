package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func scheduledField(t *testing.T, at string, s Schedule) Field {
	t.Helper()
	f := empty()
	f.Board.Entries = []Entry{{ID: "work", Title: "数据库读书会", Note: "手记", Kind: "event", At: at}}
	f.Schedules = map[string]Schedule{"work": s}
	if err := f.validateSchedules(); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestScheduleHalfOpenRanges(t *testing.T) {
	for _, tc := range []struct {
		at, end string
		want    []string
	}{
		{"2028-02-28", "", []string{"2028-02-28 全天"}},
		{"2028-02-28", "2028-03-01", []string{"2028-02-28 全天", "2028-02-29 全天"}},
		{"2028-02-28T23:40", "2028-02-29T00:00", []string{"2028-02-28 23:40 – 24:00"}},
		{"2028-02-28T23:40", "2028-03-01T01:15", []string{"2028-02-28 23:40 – 24:00", "2028-02-29 00:00 – 24:00", "2028-03-01 00:00 – 01:15"}},
		{"2028-02-28T23:40", "", []string{"2028-02-28 23:40"}},
	} {
		f := scheduledField(t, tc.at, Schedule{End: tc.end})
		var got []string
		for _, it := range f.scheduleDays(parseDay("2028-02-28"), parseDay("2028-03-02")) {
			got = append(got, day(it.date)+" "+it.clockRange())
		}
		if !slices.Equal(got, tc.want) {
			t.Fatal(tc, got)
		}
	}
}

func TestScheduleRepeatingWallTimes(t *testing.T) {
	for _, tc := range []struct {
		at, zone, end string
		rule          ScheduleRule
		want          []string
	}{
		{"2028-01-31T10:00", "", "2028-07-01", ScheduleRule{Frequency: "monthly", Count: 3}, []string{"2028-01-31", "2028-03-31", "2028-05-31"}},
		{"2028-02-29", "", "2040-01-01", ScheduleRule{Frequency: "yearly", Count: 3}, []string{"2028-02-29", "2032-02-29", "2036-02-29"}},
		{"2026-12-23T14:00", "", "2027-02-01", ScheduleRule{Frequency: "weekly", Interval: 2, Weekdays: []time.Weekday{time.Wednesday, time.Monday}, Until: "2027-01-06"}, []string{"2026-12-23", "2027-01-04", "2027-01-06"}},
		{"2026-03-07T02:30", "America/New_York", "2026-03-20", ScheduleRule{Frequency: "daily", Count: 3}, []string{"2026-03-07", "2026-03-09", "2026-03-10"}},
	} {
		v, err := parseSchedule(tc.at, "", tc.zone)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		tc.rule.walk(v.start, v.start, parseDay(tc.end), func(v time.Time, _ int) bool { got = append(got, day(v)); return true })
		if !slices.Equal(tc.want, got) {
			t.Fatal(tc, got)
		}
	}
	s := Schedule{Zone: "America/New_York", End: "2026-03-07T10:30", Rule: ScheduleRule{Frequency: "daily", Count: 3}}
	f := scheduledField(t, "2026-03-07T09:00", s)
	hits := f.scheduleDays(parseDay("2026-03-05"), parseDay("2026-03-12"))
	first := hits[0].event
	last := hits[len(hits)-1].event
	if first.start.Hour() != 9 || last.start.Hour() != 9 || last.start.Sub(first.start) != 47*time.Hour || first.end.Sub(first.start) != 90*time.Minute {
		t.Fatal("wall-time or duration drift", first, last)
	}
	if _, err := parseSchedule("2026-03-08T02:30", "", "America/New_York"); err == nil {
		t.Fatal("nonexistent time")
	}
}

func TestScheduleExceptionsOutsideViewport(t *testing.T) {
	spec := Schedule{End: "2026-01-02T11:00", Rule: ScheduleRule{Frequency: "weekly", Count: 4}, Exceptions: map[string]ScheduleException{
		"2026-01-02": {At: "2027-02-01T17:00", End: "2027-02-01T18:00", Title: "补课"},
		"2026-01-09": {Canceled: true},
	}}
	f := scheduledField(t, "2026-01-02T10:00", spec)
	hits := f.scheduleDays(parseDay("2026-01-01"), parseDay("2026-02-01"))
	if len(hits) != 2 || day(hits[0].date) != "2026-01-16" {
		t.Fatal(hits)
	}
	hits = f.scheduleDays(parseDay("2027-02-01"), parseDay("2027-02-02"))
	if len(hits) != 1 || hits[0].title(&f) != "补课" || hits[0].event.original != "2026-01-02" {
		t.Fatal(hits)
	}
}

func TestScheduleOneAndFollowing(t *testing.T) {
	spec := Schedule{End: "2026-12-26T16:00", Rule: ScheduleRule{Frequency: "daily", Count: 7}, Exceptions: map[string]ScheduleException{
		"2026-12-27": {Canceled: true}, "2026-12-31": {Canceled: true},
	}}
	f := scheduledField(t, "2026-12-26T15:00", spec)
	before := syncFingerprint(f)
	all := f.scheduleDays(now, now.AddDate(0, 0, 10))
	d := newScheduleEditor(&f, scheduleOne, all[1], "")
	d.title.Set("只改第三次")
	one, _, err := d.candidate(f)
	if err != nil {
		t.Fatal(err)
	}
	hits := one.scheduleDays(now, now.AddDate(0, 0, 10))
	if len(hits) != len(all) || hits[1].title(&one) != "只改第三次" || hits[0].title(&one) != "数据库读书会" {
		t.Fatal(hits)
	}
	d = newScheduleEditor(&one, scheduleFollowing, hits[2], "")
	d.title.Set("新系列")
	d.start.Set("2026-12-29 16:00")
	d.end.Set("2026-12-29 17:00")
	next, id, err := d.candidate(one)
	if err != nil {
		t.Fatal(err)
	}
	if err = next.validateSchedules(); err != nil {
		t.Fatal(err)
	}
	if next.Schedules["work"].Rule.Until != "2026-12-28" || next.Schedules[id].Rule.Count != 4 || len(next.Schedules["work"].Exceptions) != 2 || len(next.Schedules[id].Exceptions) != 1 {
		t.Fatal(next.Schedules)
	}
	hits = next.scheduleDays(now, now.AddDate(0, 0, 10))
	if len(hits) != len(all) || hits[1].id != "work" || hits[2].id != id || hits[2].minute != 16*60 || syncFingerprint(f) != before {
		t.Fatal(hits)
	}
	raw, err := json.Marshal(next)
	if err != nil {
		t.Fatal(err)
	}
	round, err := decode(raw)
	if err != nil || syncFingerprint(round) != syncFingerprint(next) {
		t.Fatal("round trip", err)
	}
}

func TestScheduleExternalChange(t *testing.T) {
	f := scheduledField(t, "2026-01-01T13:15", Schedule{End: "2026-01-01T14:00"})
	next := f.clone()
	next.entry("work").At = "2026-02-01T16:20"
	if err := next.reconcileSchedules(f); err != nil || next.Schedules["work"].End != "2026-02-01T17:05" {
		t.Fatal(err, next.Schedules)
	}
	next.entry("work").At = "2026-02-02"
	if err := next.reconcileSchedules(f); err == nil && next.validateSchedules() == nil {
		t.Fatal("incompatible date-only update")
	}
	f.Schedules["work"] = Schedule{Rule: ScheduleRule{Frequency: "daily"}, Exceptions: map[string]ScheduleException{"2026-01-03": {Canceled: true}}}
	next = f.clone()
	next.entry("work").At = "2026-01-04T13:00"
	if err := next.reconcileSchedules(f); err == nil || !strings.Contains(err.Error(), "保留原时间") {
		t.Fatal(err)
	}
}

func TestScheduleConflictsAndAlerts(t *testing.T) {
	lead := 60
	f := scheduledField(t, "2026-12-27T00:30", Schedule{End: "2026-12-27T01:30", Reminder: &lead})
	f.Board.Entries = append(f.Board.Entries,
		Entry{ID: "b", Kind: "event", At: "2026-12-27T01:20", Title: "冲突"},
		Entry{ID: "c", Kind: "event", At: "2026-12-27T01:30", Title: "紧接着"},
		Entry{ID: "d", Kind: "activity", At: "2026-12-27T01:30", Title: "活动"})
	hits := f.scheduleDays(now, now.AddDate(0, 0, 2))
	if len(hits) != 3 || !hits[0].conflict || !hits[1].conflict || hits[2].conflict {
		t.Fatal(hits)
	}
	at := now.Add(23*time.Hour + 30*time.Minute)
	if got := f.dueScheduleAlerts(at); len(got) != 1 || got[0].key.id != "work" {
		t.Fatal(got)
	}
	if len(f.dueScheduleAlerts(at.Add(-time.Second))) != 0 || len(f.dueScheduleAlerts(at.Add(6*time.Minute))) != 0 {
		t.Fatal("wrong reminder bounds")
	}
}

func TestScheduleCreateAndDrag(t *testing.T) {
	h := agendaRig(t)
	h.btn("新建 2026-12-22 11:30 日程")
	if h.modal.Peek() != "schedule" || !h.tt.Focused("标题") {
		t.Fatal(h.modal.Peek())
	}
	h.tt.Type("临时会议")
	h.btn("时长 1 小时")
	h.shot("agenda-create")
	h.btn("保存日程")
	if h.modal.Peek() != "agenda" || day(h.agenda.date) != "2026-12-22" || len(h.undo) != 1 {
		t.Fatal("saving", h.modal.Peek(), h.formError.Peek())
	}
	h.shot("agenda-created")
	source, ok := h.tt.Find("2026-12-22 日程 11:30 临时会议")
	if !ok {
		t.Fatal("new event missing")
	}
	target, ok := h.tt.Find("新建 2026-12-23 13:30 日程")
	if !ok {
		t.Fatal("empty slot missing")
	}
	h.tt.Drag(source.Center(), target.Center())
	h.settle()
	d := h.agenda.editor
	if d == nil || d.start.Peek() != "2026-12-23 13:30" || d.end.Peek() != "2026-12-23 14:30" {
		t.Fatal("drag did not move the appointment", h.modal.Peek(), d)
	}
	h.btn("保存日程")
	if len(h.undo) != 2 {
		t.Fatal("wrong history depth")
	}
	h.btn("2026-12-23 13:30 – 14:30 附近 2 条记录")
	h.btn("2026-12-23 日程 13:30 临时会议")
	h.btn("编辑日程")
	h.tt.Type("未保存")
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "discard" {
		t.Fatal("lost unsaved guard")
	}
	h.btn("放弃")
	if h.modal.Peek() != "agenda" || len(h.undo) != 2 {
		t.Fatal("did not return from discard")
	}
}

func TestScheduleRecurringEditor(t *testing.T) {
	h := agendaRig(t)
	h.btn("新建 2026-12-22 10:00 日程")
	h.tt.Type("读书会")
	h.btn("时长 30 分钟")
	h.btn("重复 · 每周")
	h.btn("周二")
	h.btn("周四")
	h.btn("重复次数")
	h.tt.Type("4")
	h.shot("agenda-repeat")
	h.btn("保存日程")
	if h.modal.Peek() != "agenda" {
		t.Fatal(h.formError.Peek())
	}
	h.btn("2026-12-24 日程 10:00 读书会")
	h.shot("agenda-series")
	h.btn("仅修改这一次")
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("假期读书会")
	h.btn("保存日程")
	h.btn("2026-12-24 日程 10:00 假期读书会")
	h.btn("跳过这一次")
	h.btn("确认更改")
	if len(h.undo) != 3 || h.tt.HasText("2026-12-24 日程 10:00 假期读书会") {
		t.Fatal("did not skip", len(h.undo))
	}
	h.btn("2026-12-22 日程 10:00 读书会")
	h.btn("编辑整个系列")
	h.tt.Scroll(ui.Point{X: 600, Y: 670}, 0, 510)
	h.settle()
	h.btn("恢复 2026-12-24")
	h.btn("保存日程")
	if !h.tt.HasText("2026-12-24 日程 10:00 读书会") {
		t.Fatal("restore exception", h.formError.Peek())
	}
}

func TestScheduleErrorPreviewAndUndo(t *testing.T) {
	h := agendaRig(t)
	h.btn("新建 2026-12-22 09:00 日程")
	h.tt.Type("学习计划")
	h.btn("结束")
	h.tt.Type("08:30")
	h.btn("保存日程")
	if !strings.Contains(h.formError.Peek(), "晚于") || len(h.undo) != 0 {
		t.Fatal("accepted inverted range")
	}
	h.btn("时长 2 小时")
	h.btn("保存日程")
	h.key(ui.KeyN)
	h.tt.Type("冲突会议")
	h.btn("保存日程")
	if len(h.undo) != 1 || h.agenda.editor == nil || h.agenda.editor.warning.Peek() == "" {
		t.Fatal("missing collision warning")
	}
	h.shot("agenda-warning")
	h.btn("仍然保存")
	if len(h.undo) != 2 {
		t.Fatal("confirmation")
	}
	h.btn("返回原野")
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	list := h.field.scheduleDays(parseDay("2026-12-22"), parseDay("2026-12-23"))
	if len(list) != 1 || list[0].title(&h.field) != "学习计划" || list[0].finish != 11*60 {
		t.Fatal("undo span", list)
	}
}

func TestScheduleAllDayUI(t *testing.T) {
	h := agendaRig(t)
	h.btn("新建 2026-12-22 全天 日程")
	h.tt.Type("调休")
	h.btn("结束")
	h.tt.Type("2026-12-24")
	h.btn("保存日程")
	if h.modal.Peek() != "agenda" || !h.tt.HasText("2026-12-23 日程 全天 调休") || h.tt.HasText("2026-12-24 日程 全天 调休") {
		t.Fatal("all-day range", h.modal.Peek(), h.formError.Peek())
	}
	h.tt.Resize(320, 480)
	h.btn("新建日程")
	h.shot("agenda-create-tiny")
	h.tt.Type("只占一个时间点")
	h.btn("保存日程")
	if h.modal.Peek() != "agenda" {
		t.Fatal("narrow save", h.formError.Peek())
	}
}
