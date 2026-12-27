package main

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func exchangePlan() WeekPlan {
	return WeekPlan{Week: "2026-12-28", Subject: "exchange", Minutes: 210, Window: "afternoon", Weekdays: 31, Note: "市集布展"}
}
func TestWeekPlanFindTimeAndUndo(t *testing.T) {
	h := canvasRig(t)
	h.planFromEntry("exchange")
	h.settle()
	h.btn("下一周")
	h.btn("先放这周")
	h.btn("预计 210 分钟")
	h.btn("时段 下午")
	h.btn("方便的日期 · 周一至五")
	h.btn("周计划备注")
	h.tt.Type("市集布展")
	h.settle()
	h.shot("week-plan-set")
	h.btn("保存周计划")
	if len(h.field.WeekPlans) != 1 || h.field.WeekPlans[0] != exchangePlan() || len(h.undo) != 1 {
		t.Fatal(h.field.WeekPlans)
	}
	first := parseDay("2026-12-28")
	if len(h.field.scheduleDays(first, first.AddDate(0, 0, 7))) != 0 {
		t.Fatal("created an event for a flexible plan")
	}
	h.shot("week-plan-pending")
	h.btn("安排周计划 社区换书市集")
	h.shot("week-plan-slots")
	h.btn("靠后安排")
	h.btn("选择空档 · 2026-12-30 14:30–18:00")
	h.shot("week-plan-check")
	if len(h.field.WeekPlans) != 1 || h.agenda.editor.note.Peek() != "市集布展" {
		t.Fatal(h.field.WeekPlans)
	}
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "agenda" || len(h.field.WeekPlans) != 1 {
		t.Fatal("losing a pending plan")
	}
	h.btn("安排周计划 社区换书市集")
	h.btn("选择空档 · 2026-12-30 13:00–16:30")
	h.btn("保存日程")
	if len(h.field.WeekPlans) != 0 || len(h.undo) != 2 {
		t.Fatal("placing", h.field.WeekPlans, h.formError.Peek())
	}
	hits := h.field.scheduleDays(first, first.AddDate(0, 0, 7))
	if len(hits) != 1 || hits[0].minute != 780 || hits[0].finish != 990 || len(h.field.scheduleSubjects(hits[0].id)) != 1 {
		t.Fatal(hits)
	}
	h.btn("返回原野")
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if len(h.field.WeekPlans) != 1 || h.field.WeekPlans[0] != exchangePlan() || h.field.entry(hits[0].id) != nil {
		t.Fatal("undo did not restore plan")
	}
}
func TestWeekPlanRetainedOnSeparateSchedule(t *testing.T) {
	f := personal()
	p := exchangePlan()
	f, err := f.weekPlanCandidate(WeekPlan{}, p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.weekPlanCandidate(WeekPlan{}, p); err == nil {
		t.Fatal("duplicate")
	}
	d := newScheduleEditor(&f, scheduleCreate, agendaItem{}, "2026-12-31 12:00")
	if err = f.consumeWeekPlan(p, d); err != nil || len(f.WeekPlans) != 1 {
		t.Fatal("dropped unrelated plan")
	}
	d.subjects.toggle(p.Subject)
	d.start.Set("2027-01-06 13:00")
	if err = f.consumeWeekPlan(p, d); err != nil || len(f.WeekPlans) != 1 {
		t.Fatal("dropped another week")
	}
	moved := p
	moved.Week = "2027-01-04"
	f, err = f.weekPlanCandidate(p, moved)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.pendingWeek(now)) != 0 || len(f.pendingWeek(parseDay("2027-01-07"))) != 1 {
		t.Fatal("move between weeks")
	}
	if _, err = f.weekPlanCandidate(p, WeekPlan{}); err == nil {
		t.Fatal("stale deletion")
	}
	if len(f.priorPlans(parseDay("2027-01-11"))) != 1 {
		t.Fatal("lost previous week")
	}
	blob, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := decode(blob)
	if err != nil || restored.WeekPlans[0] != moved {
		t.Fatal(err)
	}
}
func TestWeekPlanHiddenBusyAndBoundaries(t *testing.T) {
	f := personal()
	p := exchangePlan()
	f.Board.Entries = append(f.Board.Entries,
		Entry{ID: "closed", Kind: "event", At: "2026-12-28", Title: "全天有事"},
		Entry{ID: "part", Kind: "event", At: "2026-12-29T14:20", Title: "临时"},
		Entry{ID: "mid", Kind: "event", At: "2026-12-30T13:01", Title: "一项安排"},
	)
	f.Schedules = map[string]Schedule{"part": {End: "2026-12-29T15:30"}, "mid": {End: "2026-12-30T13:16"}}
	slots := f.weekPlanSlots(p, now, false)
	if len(slots) != 3 || day(slots[0].date) != "2026-12-30" || slots[0].proposed.start != 13*60+30 {
		t.Fatal(slots)
	}
	if slots = f.weekPlanSlots(p, parseDay("2026-12-31").Add(15*time.Hour), true); len(slots) != 1 || day(slots[0].date) != "2027-01-01" {
		t.Fatal(slots)
	}
	for _, invalid := range []WeekPlan{
		{Week: p.Week, Subject: "exchange", Minutes: 61, Window: "late"},
		{Week: p.Week, Subject: "exchange", Minutes: 301, Window: "afternoon"},
		{Week: p.Week, Subject: "exchange", Minutes: -40},
		{Week: "2026-12-31", Subject: "exchange", Minutes: 70},
	} {
		if invalid.validate() == nil {
			t.Fatal("invalid", invalid)
		}
	}
}
