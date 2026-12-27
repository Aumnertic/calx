package main

import (
	"github.com/egoist/mygo/ui"
	"slices"
	"testing"
	"time"
)

func TestCalendarDeleteAndRestore(t *testing.T) {
	h := agendaRig(t)
	m := h.agenda
	h.btn("新建 2026-12-22 12:00 日程")
	h.tt.Type("临时的研究会")
	h.btn("时长 1 小时")
	h.btn("保存日程")
	rows := m.visible.days[m.date]
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	id := rows[0].id
	h.btn(rows[0].label(&h.field))
	h.btn("移至回收站")
	h.btn("保留日程")
	if h.field.Bin[id] != "" || !m.inspecting {
		t.Fatal("confirmed without consent")
	}
	h.btn("移至回收站")
	h.btn("确认移至回收站")
	if h.field.Bin[id] == "" || len(m.visible.days[m.date]) != 0 {
		t.Fatal("not removed")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.field.Bin[id] != "" || len(m.visible.days[m.date]) != 1 || day(m.date) != "2026-12-22" {
		t.Fatal("undo lost date or item")
	}
	h.btn("更多日历操作")
	h.shot("calendar-overflow")
	h.btn("重做日历修改")
	if h.field.Bin[id] == "" || len(m.visible.days[m.date]) != 0 {
		t.Fatal("redo failed")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	h.btn(rows[0].label(&h.field))
	h.btn("复制为单次日程")
	h.btn("改到 2026-12-23")
	h.btn("保存日程")
	if m.editor != nil || h.modal.Peek() != "agenda" {
		t.Fatal("not saved", h.formError.Peek())
	}
	n := 0
	for _, e := range h.field.Board.Entries {
		if e.Title == "临时的研究会" {
			n++
		}
	}
	if n != 2 {
		t.Fatal(n)
	}
}
func TestCalendarCopyModifiedInstanceOnly(t *testing.T) {
	frequency := ScheduleRule{Frequency: "weekly", Interval: 1}
	note := "只属于改动的这次"
	rem := 25
	f := scheduledField(t, "2026-12-26T20:00", Schedule{
		UID: "read@calendar.test", Rule: frequency, End: "2026-12-26T21:00", Reminder: &rem, Location: "线上",
		Exceptions: map[string]ScheduleException{"2027-01-02": {At: "2027-01-03T14:00", End: "2027-01-03T16:00", Title: "单次安排", Note: &note}},
	})
	hits := f.scheduleDays(now, now.AddDate(0, 0, 14))
	if len(hits) != 2 {
		t.Fatal(hits)
	}
	f.Board.Entries = append(f.Board.Entries, Entry{ID: "learnMore", Kind: "track", Title: "周末学习"})
	f.link(hits[1].id, "learnMore", "supports")
	d, err := f.copyOccurrence(hits[1])
	if err != nil || d.title.Peek() != "单次安排" || d.note.Peek() != note || d.start.Peek() != "2027-01-03 14:00" || d.end.Peek() != "2027-01-03 16:00" {
		t.Fatal(err, d)
	}
	if err = d.chooseLocalDay(parseDay("2027-01-05"), -1); err != nil {
		t.Fatal(err)
	}
	next, id, err := d.candidate(f)
	spec := next.Schedules[id]
	if err != nil || spec.UID != "" || len(spec.Exceptions) > 0 || spec.Rule.Frequency != "" || spec.End != "2027-01-05T16:00" || !slices.Equal(next.scheduleSubjects(id), []string{"learnMore"}) {
		t.Fatal(err, spec)
	}
	if next.Schedules[hits[1].id].UID != "read@calendar.test" || next.Schedules[hits[1].id].Rule.Frequency != "weekly" {
		t.Fatal("changed original series")
	}
}

func TestCalendarMobileInspectorAndReturn(t *testing.T) {
	h := agendaRig(t)
	h.btn("2026-12-26 活动 09:46 跟进开放书目的分类讨论")
	h.tt.Resize(390, 844)
	h.settle()
	h.settle()
	if h.agenda.panel.Peek() != "entry" || h.agenda.inspecting {
		t.Fatal(h.agenda.panel.Peek())
	}
	h.shot("calendar-preview-mobile")
	h.key(ui.KeyEscape)
	h.btn("更多日历操作")
	h.btn("日历偏好")
	if h.modal.Peek() != "settings" || h.settings.category != "calendar" {
		t.Fatal(h.modal.Peek())
	}
	h.key(ui.KeyEscape)
	h.tt.Advance(time.Second)
	if h.modal.Peek() != "agenda" || h.agenda.date != now {
		t.Fatal(h.modal.Peek())
	}
}
