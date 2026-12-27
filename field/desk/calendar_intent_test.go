package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCalendarPersonalProject(t *testing.T) {
	h := setup(t)
	h.field = personal()
	h.refreshModel()
	h.settle()
	before := syncFingerprint(h.field)
	h.planFromEntry("exchange")
	h.settle()
	h.btn("下一周")
	h.shot("calendar-project")
	if h.agenda.intent != "exchange" || before != syncFingerprint(h.field) {
		t.Fatal("uncommitted plan modified workspace")
	}
	from := calendarPoint(h, "新建 2026-12-30 13:30 日程")
	to := calendarPoint(h, "新建 2026-12-30 16:30 日程")
	h.tt.Drag(from, to)
	h.settle()
	d := h.agenda.editor
	if h.modal.Peek() != "schedule" || d.title.Peek() != "社区换书市集" || d.end.Peek() != "2026-12-30 17:00" {
		t.Fatal("linked drag", h.modal.Peek(), d)
	}
	h.btn("关联条目")
	h.tt.Type("换书")
	h.settle()
	h.btn("选择安排 整理换书清单")
	h.btn("完成关联")
	h.btn("结束增加15 分钟")
	h.btn("改到 2026-12-31")
	if d.start.Peek() != "2026-12-31 13:30" || d.end.Peek() != "2026-12-31 17:15" {
		t.Fatal(d.start.Peek(), d.end.Peek())
	}
	h.btn("改到 2026-12-30")
	h.btn("结束减少15 分钟")
	h.shot("calendar-project-draft")
	h.btn("保存日程")
	if h.modal.Peek() != "agenda" {
		t.Fatal("save", h.formError.Peek())
	}
	it := h.agenda.visible.days[parseDay("2026-12-30")][0]
	if !slices.Equal(h.field.scheduleSubjects(it.id), []string{"exchange", "exchange-list"}) || h.field.last("exchange") != "" {
		t.Fatal(it, h.field.scheduleSubjects(it.id))
	}
	if h.agenda.intent != "" || len(h.undo) != 1 {
		t.Fatal(h.agenda.intent, len(h.undo))
	}
	h.shot("calendar-project-saved")
	h.btn(it.label(&h.field))
	h.shot("calendar-project-links")
	h.btn("记录这次活动")
	if h.modal.Peek() != "textEntry" || h.linkedActivity != it.id {
		t.Fatal("linked log", h.modal.Peek())
	}
	h.tt.Type("已完成一次布展")
	h.btn("保存条目")
	if h.modal.Peek() != "agenda" || len(h.undo) != 2 || h.field.last(it.id) != "2026-12-30T13:30" {
		t.Fatal("written", h.modal.Peek(), h.field.last(it.id))
	}
	h.key(ui.KeyD)
	h.shot("calendar-plan-actual")
	h.btn("返回原野")
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.field.last(it.id) != "" || h.field.entry(it.id) == nil {
		t.Fatal("undo activity")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.field.entry(it.id) != nil || h.field.entry("exchange") == nil {
		t.Fatal("undo appointment")
	}
}

func TestCalendarAppointmentLinkEdit(t *testing.T) {
	f := personal()
	f.Board.Entries = append(f.Board.Entries, Entry{ID: "reading", Kind: "event", At: "2026-12-27T10:00", Title: "读书会"})
	f.link("reading", "mini", "supports")
	f.link("reading", "rust", "related")
	d := newScheduleEditor(&f, scheduleSeries, agendaItem{id: "reading"}, "")
	d.subjects.toggle("mini")
	d.subjects.toggle("course")
	next, _, err := d.candidate(f)
	if err != nil || !slices.Equal(next.scheduleSubjects("reading"), []string{"course"}) || !slices.Equal(f.scheduleSubjects("reading"), []string{"mini"}) {
		t.Fatal(err)
	}
	if list := next.adjacent("reading"); len(list) != 2 || list[0].ID != "rust" {
		t.Fatal(list)
	}
	changed := f.clone()
	changed.link("reading", "indexer", "supports")
	if _, _, err = d.candidate(changed); err == nil {
		t.Fatal("replaced independently edited links")
	}
}
func TestCalendarPreviewClockAndZone(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	f := personal()
	d := newScheduleEditor(&f, scheduleCreate, agendaItem{}, "2027-01-01 20:00")
	d.zone.Set(loc.String())
	d.end.Set("21:05")
	span, err := ui.Untrack(d.readClock).span()
	if err != nil || scheduleLength(span) != "1 小时 5 分钟" {
		t.Fatal(err, span)
	}
	newDay := parseDay("2027-03-15")
	if err = d.chooseLocalDay(newDay, 780); err != nil {
		t.Fatal(err)
	}
	span, err = ui.Untrack(d.readClock).span()
	if err != nil || day(span.start.In(time.Local)) != day(newDay) || span.start.In(time.Local).Hour() != 13 || span.end.Sub(span.start) != 65*time.Minute {
		t.Fatal(err, span)
	}
	d.start.Set("2027-03-14 02:30")
	if _, err = ui.Untrack(d.readClock).span(); err == nil {
		t.Fatal("invalid local time")
	}
}
