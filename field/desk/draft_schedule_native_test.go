//go:build !js

package main

import (
	"bytes"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func scheduleDraftWindow(t *testing.T) (harness, WeekPlan) {
	t.Helper()
	syncTestHome(t)
	h := draftTestWindow(t)
	next := h.field.clone()
	next.Calendars = append(next.Calendars, LocalCalendar{ID: "research", Name: "读书会", Color: "sage"})
	plan := WeekPlan{Week: "2027-02-15", Subject: "mini", Minutes: 210, Window: "afternoon", Note: "留一个下午做实验"}
	next.WeekPlans = append(next.WeekPlans, plan)
	next.Board.Entries = append(next.Board.Entries, Entry{ID: "seminar", Kind: "event", Title: "数据库读书会", Note: "准备笔记", At: "2027-02-15T10:00"})
	next.storeSchedule("seminar", Schedule{
		End: "2027-02-15T11:00", Rule: ScheduleRule{Frequency: "weekly", Count: 6}, UID: "externally-owned", Calendar: "research",
		Exceptions: map[string]ScheduleException{
			"2027-02-22": {At: "2027-03-01T15:00", End: "2027-03-01T16:00", Title: "延期读书会"},
			"2027-03-15": {Canceled: true},
		},
	})
	if !next.link("seminar", "mini", "supports") {
		t.Fatal("cannot link test event")
	}
	if err := h.publishEdit(next); err != nil {
		t.Fatal(err)
	}
	h.startAgenda(plan.first(), "week")
	h.settle()
	return h, plan
}

func TestDraftBoxSchedulePlanRestart(t *testing.T) {
	h, plan := scheduleDraftWindow(t)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	h.selectCalendarSubject("mini")
	h.newAgendaEvent(parseDay("2027-02-17"), 13*60)
	h.settle()
	editor := h.agenda.editor
	if editor.note.Peek() != plan.Note || editor.end.Peek() != "2027-02-17 16:30" {
		t.Fatal("no plan", editor.initial)
	}
	draftTestWait(h)
	draftTestRecords(t, 0)
	before, _ := loadFile()
	editor.title.Set("实现 Mini-KV 的刷盘流程")
	editor.note.Set("")
	editor.location.Set("图书馆")
	editor.owner.Set("research")
	editor.subjects.toggle("os")
	editor.remind.Set("20, 5")
	editor.end.Set("16:")
	h.settle()
	draftTestWait(h)
	record := draftTestRecords(t, 1)[0]
	if record.Draft.Mode != "schedule" || !strings.Contains(record.Draft.markdown(), "图书馆") || record.Draft.Schedule.Placement != plan {
		t.Fatal(record.Draft)
	}
	editor.end.Set("16:45")
	if !h.checkpointForClose() {
		t.Fatal("schedule not checkpointed", h.draftBox.warning.Peek())
	}
	record = draftTestRecords(t, 1)[0]
	if record.Draft.Schedule.Input.End != "16:45" {
		t.Fatal("last keystroke lost")
	}
	other := draftTestWindow(t)
	other.openDraftBox()
	other.settle()
	other.btn("查看草稿 · " + record.ID)
	other.shot("draft-plan")
	other.btn("继续编辑")
	actual := other.agenda.editor
	if actual == nil || !other.hasDraft() || other.agenda.placement != plan || other.agenda.intent != "mini" ||
		ui.Untrack(actual.read) != ui.Untrack(editor.read) || actual.initial != editor.initial ||
		!slices.Equal(actual.subjects.selected, []string{"mini", "os"}) {
		t.Fatalf("lost editor state, placement %v, error %s", other.agenda.placement, other.draftBox.status.Peek())
	}
	if got, _ := loadFile(); !bytes.Equal(before, got) || len(other.undo) != 0 {
		t.Fatal("restoring prematurely changed workspace")
	}
	other.shot("draft-resumed-plan")
	other.btn("保存日程")
	if len(other.field.WeekPlans) != 0 || len(other.undo) != 1 {
		t.Fatal("could not commit event", other.field.WeekPlans, other.formError.Peek())
	}
	id := other.field.Board.Entries[len(other.field.Board.Entries)-1].ID
	spec := other.field.Schedules[id]
	if spec.Calendar != "research" || spec.Location != "图书馆" || spec.End != "2027-02-17T16:45" || spec.reminderText() != "20, 5" || !sameSubjects(other.field.scheduleSubjects(id), []string{"mini", "os"}) {
		t.Fatal("wrong published event", spec)
	}
	if kept := draftTestRecords(t, 1)[0]; kept.ID != record.ID || !kept.Draft.conflict(&other.field) {
		t.Fatal("original draft changed or plan can be consumed again")
	}
	other.btn("返回原野")
	other.tt.Key(ui.Cmd, ui.KeyZ)
	other.settle()
	if len(other.field.WeekPlans) != 1 || other.field.WeekPlans[0] != plan || other.field.entry(id) != nil {
		t.Fatal("undo did not return pending plan")
	}
}

func TestDraftBoxScheduleDiscardSwitchAndOptIn(t *testing.T) {
	h, _ := scheduleDraftWindow(t)
	h.newAgendaEvent(parseDay("2027-02-18"), 10*60)
	h.settle()
	h.tt.Type("不保留")
	draftTestWait(h)
	if h.checkpointForClose() {
		t.Fatal("draft box enabled by default")
	}
	h.key(ui.KeyEscape)
	h.btn("放弃")
	draftTestRecords(t, 0)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	h.newAgendaEvent(parseDay("2027-02-18"), 10*60)
	h.settle()
	h.tt.Type("本地暂存")
	draftTestWait(h)
	original := h.agenda.editor
	h.openSchedule(newScheduleEditor(&h.field, scheduleCreate, agendaItem{}, "2027-02-19"))
	if h.agenda.editor != original {
		t.Fatal("switched editor under an unsaved draft")
	}
	h.settle()
	h.btn("返回日历")
	if h.modal.Peek() != "discard" {
		t.Fatal("unsaved guard", h.modal.Peek(), h.hasDraft())
	}
	h.btn("继续编辑")
	if h.modal.Peek() != "schedule" || !h.hasDraft() || h.agenda.editor != original {
		t.Fatal("dismissal cancel lost draft")
	}
	original.note.Set("最后的改动")
	h.settle()
	h.btn("返回日历")
	h.btn("放弃")
	first := draftTestRecords(t, 1)[0]
	if !first.Trashed || first.Draft.Schedule.Input.Note != "最后的改动" || h.modal.Peek() != "agenda" {
		t.Fatal("discard", first)
	}
	h.newAgendaEvent(parseDay("2027-02-19"), 13*60)
	h.settle()
	h.tt.Type("另外一天的任务")
	draftTestWait(h)
	draftTestRecords(t, 2)
	h.btn("保存日程")
	if kept := draftTestRecords(t, 1)[0]; kept.ID != first.ID || !kept.Trashed {
		t.Fatal("new session overwrote the first")
	}
	h.btn("返回原野")
	h.openDraftBox()
	h.settle()
	h.btn("废稿")
	h.btn("查看草稿 · " + first.ID)
	h.btn("恢复草稿")
	h.btn("草稿")
	h.btn("查看草稿 · " + first.ID)
	h.btn("继续编辑")
	if h.agenda.editor.note.Peek() != "最后的改动" || h.agenda.editor.title.Peek() != "本地暂存" {
		t.Fatal("failed to restore discarded schedule")
	}
}

func scheduleDraftHit(t *testing.T, h harness, original string) agendaItem {
	t.Helper()
	for _, item := range h.field.scheduleDays(parseDay("2027-03-01"), parseDay("2027-03-02")) {
		if item.id == "seminar" && item.event.original == original {
			return item
		}
	}
	t.Fatal("missing fixture occurrence", original)
	return agendaItem{}
}

func TestDraftBoxScheduleDraggedOverrideKeepsOccurrence(t *testing.T) {
	h, _ := scheduleDraftWindow(t)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	it := scheduleDraftHit(t, h, "2027-02-22")
	h.moveAppointment(it, scheduleTarget{date: parseDay("2027-03-02"), minute: 13 * 60})
	h.settle()
	draftTestWait(h)
	record := draftTestRecords(t, 1)[0]
	if p := record.Draft.Schedule; p.Scope != scheduleOne || p.Occurrence != "2027-02-22" || p.Segment != "2027-03-01" {
		t.Fatal(p)
	}
	other := draftTestWindow(t)
	if err := other.recoverLocalDraft(record, false); err != nil {
		t.Fatal(err)
	}
	other.settle()
	d := other.agenda.editor
	if d.target.event == nil || d.target.event.original != it.event.original || d.initial != h.agenda.editor.initial || !other.hasDraft() {
		t.Fatal("wrong occurrence or lost drag")
	}
	other.btn("保存日程")
	changes := other.field.Schedules["seminar"].Exceptions
	if len(changes) != 2 || changes["2027-02-22"].At != "2027-03-02T13:00" || changes["2027-02-22"].End != "2027-03-02T14:00" || !changes["2027-03-15"].Canceled {
		t.Fatal(changes)
	}
	if other.field.entry("seminar").At != "2027-02-15T10:00" || len(other.undo) != 1 {
		t.Fatal("dragged entire series")
	}
}

func TestDraftBoxScheduleSeriesAndSplit(t *testing.T) {
	for _, scope := range []scheduleScope{scheduleSeries, scheduleFollowing} {
		t.Run((&draftSchedulePayload{Scope: scope}).scopeName(), func(t *testing.T) {
			h, _ := scheduleDraftWindow(t)
			if err := h.setDraftBoxEnabled(true); err != nil {
				t.Fatal(err)
			}
			it := scheduleDraftHit(t, h, "2027-03-01")
			d := newScheduleEditor(&h.field, scope, it, "")
			h.openSchedule(d)
			h.settle()
			d.title.Set("重读存储论文")
			d.subjects.toggle("mini")
			d.subjects.toggle("course")
			d.owner.Set(homeCalendarID)
			delete(d.exceptions, "2027-03-15")
			d.revision.Set(1)
			h.settle()
			draftTestWait(h)
			record := draftTestRecords(t, 1)[0]
			other := draftTestWindow(t)
			if err := other.recoverLocalDraft(record, false); err != nil {
				t.Fatal(err)
			}
			other.settle()
			restored := other.agenda.editor
			if restored.scope != scope || ui.Untrack(restored.read) != ui.Untrack(d.read) || !maps.Equal(restored.exceptions, d.exceptions) || !sameSubjects(restored.subjects.before, []string{"mini"}) {
				t.Fatal("restored incorrect series", restored)
			}
			other.btn("保存日程")
			if other.modal.Peek() != "agenda" {
				t.Fatal("save", other.formError.Peek(), restored.warning.Peek())
			}
			id := "seminar"
			if scope == scheduleFollowing {
				id = other.field.Board.Entries[len(other.field.Board.Entries)-1].ID
				if id == "seminar" || other.field.Schedules["seminar"].Rule.Until != "2027-02-28" || other.field.Schedules[id].Rule.Count != 4 || other.field.Schedules[id].UID != "" || !sameSubjects(other.field.scheduleSubjects("seminar"), []string{"mini"}) {
					t.Fatal("split changed earlier series", other.field.Schedules)
				}
			} else if other.field.Schedules[id].UID != "externally-owned" {
				t.Fatal("lost original UID")
			}
			if other.field.entry(id).Title != "重读存储论文" || other.field.Schedules[id].Calendar != "" || !sameSubjects(other.field.scheduleSubjects(id), []string{"course"}) {
				t.Fatal(id, other.field.Schedules[id], other.field.scheduleSubjects(id))
			}
		})
	}
}

func TestDraftBoxScheduleStaleSourceAndDetachedCopy(t *testing.T) {
	h, _ := scheduleDraftWindow(t)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	it := scheduleDraftHit(t, h, "2027-02-22")
	d := newScheduleEditor(&h.field, scheduleOne, it, "")
	h.openSchedule(d)
	h.settle()
	d.title.Set("新的讨论安排")
	d.note.Set("讨论缓存淘汰策略")
	h.settle()
	draftTestWait(h)
	record := draftTestRecords(t, 1)[0]
	f := h.field.clone()
	f.entry("os").Note = "与日程无关"
	if record.Draft.conflict(&f) {
		t.Fatal("unrelated changes blocked recovery")
	}
	for _, mutate := range []func(*Field){
		func(f *Field) { f.entry("seminar").Title = "别人已修改" },
		func(f *Field) { delete(f.Schedules["seminar"].Exceptions, "2027-02-22") },
		func(f *Field) { f.Bin = map[string]string{"seminar": "deleted"} },
		func(f *Field) { f.Bin = map[string]string{"mini": "deleted"} },
		func(f *Field) { f.Calendars = nil },
		func(f *Field) {
			f.Board.Entries = slices.DeleteFunc(f.Board.Entries, func(e Entry) bool { return e.ID == "seminar" })
		},
	} {
		next := f.clone()
		mutate(&next)
		if !record.Draft.conflict(&next) {
			t.Fatal("failed to block stale schedule")
		}
	}
	other := draftTestWindow(t)
	changed := other.field.clone()
	changed.Schedules["seminar"].Exceptions["2027-02-22"] = ScheduleException{Canceled: true}
	if err := other.publishEdit(changed); err != nil {
		t.Fatal(err)
	}
	h.btn("保存日程")
	if h.modal.Peek() != "schedule" || !h.hasDraft() || h.formError.Peek() == "" {
		t.Fatal("stale save lost active schedule")
	}
	if err := other.recoverLocalDraft(record, false); err == nil {
		t.Fatal("direct resume ignored changed exception")
	}
	other.openDraftBox()
	other.settle()
	other.btn("查看草稿 · " + record.ID)
	other.tt.Resize(390, 710)
	other.settle()
	other.shot("draft-schedule-conflict")
	other.btn("保留两版")
	copy := other.agenda.editor
	if copy.scope != scheduleCreate || !copy.duplicate || copy.frequency.Peek() != "" || len(copy.subjects.selected) > 0 || copy.note.Peek() != d.note.Peek() || !other.hasDraft() {
		t.Fatal("not an independent one-off", copy)
	}
	other.btn("保存日程")
	if !reflect.DeepEqual(other.field.Schedules["seminar"], changed.Schedules["seminar"]) {
		t.Fatal("changed original")
	}
	id := other.field.Board.Entries[len(other.field.Board.Entries)-1].ID
	if id == "seminar" || other.field.entry(id).Title != "新的讨论安排" || other.field.Schedules[id].UID != "" || len(other.field.WeekPlans) != 1 {
		t.Fatal("copy", other.field.Schedules[id])
	}
}
