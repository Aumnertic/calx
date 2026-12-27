//go:build !js

package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func periodEvidenceFixture() Field {
	f := empty()
	f.Board.Entries = []Entry{
		{ID: "track", Kind: "track", Title: "存储", At: "2026-11-11", Review: "2026-12-26"},
		{ID: "goal", Kind: "goal", Title: "整理写作", At: "2026-10-20", ReviewedAt: "2026-12-22"},
		{ID: "a", Kind: "activity", Title: "看锁实现", At: "2026-12-21T14:00"},
		{ID: "b", Kind: "activity", Title: "前一个月", At: "2026-11-30"},
		{ID: "bin", Kind: "activity", Title: "不可见", At: "2026-12-23"},
		{ID: "future", Kind: "activity", Title: "未来活动", At: "2027-01-15"},
		{ID: "task", Kind: "todo", Status: "done", Title: "整理边界", At: "2026-11-26", Due: "2026-12-20"},
		{ID: "real", Kind: "todo", Status: "done", Title: "已校验", At: "2026-11-01"},
		{ID: "a1", Kind: "event", Title: "重叠甲", At: "2026-12-02T09:00"},
		{ID: "a2", Kind: "event", Title: "重叠乙", At: "2026-12-02T10:00"},
		{ID: "before", Kind: "event", Title: "进入月初", At: "2026-11-30T23:00"},
		{ID: "after", Kind: "event", Title: "跨年", At: "2026-12-31T23:45"},
		{ID: "all", Kind: "event", Title: "全天", At: "2026-12-11"},
		{ID: "point", Kind: "event", Title: "时间点", At: "2026-12-03T18:30"},
		{ID: "private", Kind: "event", Title: "不显示的日历", At: "2026-12-03T12:00"},
	}
	f.Bin = map[string]string{"bin": "2026-12-23"}
	f.Board.Links = []Link{
		{From: "a", To: "track", Rel: "progress"},
		{From: "a", To: "track", Rel: "related"},
		{From: "a", To: "goal", Rel: "progress", Proposed: true},
		{From: "a1", To: "track", Rel: "related"},
		{From: "a2", To: "track", Rel: "related"},
	}
	f.Calendars = []LocalCalendar{{ID: "archive", Name: "已隐藏", Hidden: true, Color: "blue"}}
	f.Schedules = map[string]Schedule{
		"a1":      {End: "2026-12-02T11:00"},
		"a2":      {End: "2026-12-02T12:00"},
		"before":  {End: "2026-12-01T00:15"},
		"after":   {End: "2027-01-01T01:00"},
		"all":     {End: "2026-12-15"},
		"private": {End: "2026-12-03T13:00", Calendar: "archive"},
		"real":    {Task: &CalendarTask{Completed: "20261215T023000Z"}},
	}
	f.Board.Periods["month/2026-12-01"] = Journal{Outlook: "保持原有方向。", Reflection: "已有的观察。"}
	f.Board.Periods["week/2026-12-21"] = Journal{Reflection: "周记里的原文"}
	f.Directions = map[string][]string{"week/2026-12-21": {"track"}}
	return f
}

func TestPeriodReviewEvidence(t *testing.T) {
	f := periodEvidenceFixture()
	if _, err := decode(mustJSON(t, f)); err != nil {
		t.Fatal(err)
	}
	p := span("month", now)
	index := collectPeriodEvidence(&f, p, now)
	total := index.summarize(p)
	if total.activities != 1 || total.plans != 6 || total.done != 2 || total.reviewed != 1 || total.pending != 1 || total.allDay != 1 || total.points != 1 {
		t.Fatal(total)
	}
	if total.planned != 210*time.Minute || total.total != 270*time.Minute {
		t.Fatal(total.planned, total.total)
	}
	if total.subjects["track"].activities != 1 || total.subjects["track"].planned != 3*time.Hour || total.subjects["goal"].activities != 0 {
		t.Fatal(total.subjects)
	}
	if !slices.ContainsFunc(index.items, func(e periodEvidence) bool { return e.kind == "done" && e.id == "real" && e.label == "已完成" }) {
		t.Fatal("missing completion date")
	}
	if !slices.ContainsFunc(index.items, func(e periodEvidence) bool {
		return e.kind == "done" && e.id == "task" && strings.Contains(e.label, "截止日")
	}) {
		t.Fatal("completion inferred without date")
	}
	if first := index.summarize(total.parts()[0]); first.activities != 1 || first.planned != 255*time.Minute {
		t.Fatal("week crossing month cut off", first)
	}
	if last := index.summarize(total.parts()[4]); last.planned != 75*time.Minute {
		t.Fatal("whole ISO week must retain adjacent days", last)
	}
	after := span("month", parseDay("2027-01-04"))
	future := collectPeriodEvidence(&f, after, now).summarize(after)
	if future.activities != 0 || future.done != 0 || future.planned != time.Hour {
		t.Fatal("future progress invented", future)
	}
}
func TestPeriodReviewMonthlyCommit(t *testing.T) {
	h := setup(t)
	h.field = periodEvidenceFixture()
	before := syncFingerprint(h.field)
	h.openAgenda()
	h.agenda.switchView("month")
	h.settle()
	h.btn("回顾这个月")
	if h.modal.Peek() != "periodReview" || h.hasDraft() {
		t.Fatal(h.modal.Peek(), h.tt.Texts())
	}
	h.shot("period-month")
	h.btn("展开 " + weekLabelForReview(now))
	h.shot("period-week")
	h.btn("查看活动记录")
	h.shot("period-picker")
	h.btn("查看依据「看锁实现」")
	h.shot("period-source")
	h.btn("加入月报「看锁实现」")
	if text := h.body.Peek(); !strings.Contains(text, "已有的观察。") || !strings.Contains(text, "存储") || !strings.Contains(text, "看锁实现") || !h.hasDraft() {
		t.Fatal(h.body.Peek())
	}
	h.btn("移出月报「看锁实现」")
	if h.hasDraft() || h.body.Peek() != "已有的观察。" {
		t.Fatal("selection undo lost original")
	}
	h.btn("加入月报「看锁实现」")
	h.btn("预览合并")
	h.btn("对照原月报")
	h.shot("period-preview")
	if syncFingerprint(h.field) != before {
		t.Fatal("preview persisted changes")
	}
	h.btn("确认保存手记")
	if h.modal.Peek() != "agenda" || h.agenda.view != "month" || day(h.agenda.date) != day(now) || h.hasDraft() {
		t.Fatal("did not return to calendar", h.modal.Peek())
	}
	current := h.field.Board.Periods["month/2026-12-01"]
	if current.Outlook != "保持原有方向。" || strings.Count(current.Reflection, "看锁实现") != 1 || len(h.undo) != 1 || h.field.Board.Periods[weekKey(now)].Reflection != "周记里的原文" {
		t.Fatal(current)
	}
}
func weekLabelForReview(t time.Time) string { return span("week", t).label() }

func TestPeriodReviewYear(t *testing.T) {
	h := setup(t)
	h.openCalendarReview("year", now)
	h.settle()
	h.shot("period-year")
	h.btn("展开 12 月")
	h.btn("查看活动记录")
	h.tt.Key(ui.Cmd, ui.KeyF)
	h.tt.Type("锁周期")
	h.settle()
	h.btn("加入全部筛选记录")
	if strings.Count(h.body.Peek(), "梳理 Freeze") != 1 {
		t.Fatal("search merge", h.body.Peek(), h.tt.Texts())
	}
	h.btn("写入展望")
	h.btn("加入全部筛选记录")
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	year := h.field.Board.Periods["year/2026-01-01"]
	if !strings.Contains(year.Outlook, "锁周期") || !strings.Contains(year.Reflection, "锁周期") || len(h.undo) != 1 {
		t.Fatal(year, h.tt.Texts())
	}
}
func TestPeriodReviewMobile(t *testing.T) {
	h := setup(t)
	h.tt.Resize(375, 700)
	h.openCalendarReview("month", now)
	h.settle()
	h.shot("period-mobile")
	h.btn("查看活动记录")
	h.shot("period-mobile-picker")
	h.btn("加入月报「梳理 Freeze 和 Flush 的锁周期」")
	h.btn("编辑手记")
	h.tt.Resize(320, 540)
	h.settle()
	h.shot("period-mobile-editor")
	if !h.tt.Focused("周期月报") {
		t.Fatal("missing focus", h.tt.Texts())
	}
	h.key(ui.KeyEscape)
	h.btn("继续编辑")
	if !strings.Contains(h.body.Peek(), "锁周期") {
		t.Fatal("lost draft")
	}
	h.btn("退出周期回顾")
	h.btn("放弃")
	if len(h.undo) != 0 {
		t.Fatal("discard committed")
	}
}
func TestPeriodReviewEmptyAndFailure(t *testing.T) {
	h := setup(t)
	h.field = empty()
	h.openCalendarReview("month", parseDay("2028-02-05"))
	h.settle()
	h.shot("period-empty")
	h.btn("保存手记")
	if len(h.undo) != 0 || len(h.field.Board.Periods) != 0 {
		t.Fatal("browse created content")
	}
	h.openCalendarReview("year", parseDay("2028-12-01"))
	h.settle()
	h.btn("撰写年报")
	h.tt.Type("这是一条手动记录")
	h.readErr = "工作区已有其他修改"
	h.btn("保存手记")
	if !h.hasDraft() || h.modal.Peek() != "periodReview" || len(h.undo) != 0 {
		t.Fatal(h.tt.Texts())
	}
	h.btn("复制草稿")
	if !strings.Contains(h.tt.Clipboard(), "这是一条手动记录") {
		t.Fatal("copy draft")
	}
}
