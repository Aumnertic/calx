//go:build !js

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func searchCalendarField() Field {
	f := empty()
	f.Board.Entries = []Entry{
		{ID: "weekly", Kind: "event", At: "2026-12-01T09:00", Title: "每周汇报", Note: "课题纪要"},
		{ID: "multi", Kind: "event", At: "2026-12-29", Title: "跨年安排"},
		{ID: "hidden", Kind: "event", At: "2026-12-26", Title: "已隐藏的日历"},
		{ID: "removed", Kind: "event", At: "2026-12-26", Title: "回收站"},
		{ID: "closed", Kind: "event", At: "2026-12-26", Title: "已结束", Status: "done"},
		{ID: "track", Kind: "track", At: "2026-12-01", Title: "Mini-KV", Review: "2026-12-27"},
		{ID: "goal", Kind: "goal", At: "2026-12-01", Title: "存储笔记"},
		{ID: "todo", Kind: "todo", At: "2026-12-02", Title: "提交截止", Due: "2026-12-31"},
		{ID: "work", Kind: "activity", At: "2026-12-02T18:40", Title: "练习", Note: "掌握 WAL", Source: "个人记录"},
	}
	f.Board.Links = []Link{{From: "work", To: "track", Rel: "progress"}, {From: "work", To: "goal", Rel: "progress", Proposed: true}}
	f.Bin = map[string]string{"removed": "2026-12-26"}
	f.Calendars = []LocalCalendar{{ID: "hide", Name: "隐藏来源", Color: "blue", Hidden: true}}
	note := "替代记录"
	f.Schedules = map[string]Schedule{
		"weekly": {Location: "二楼", End: "2026-12-01T11:00", Rule: ScheduleRule{Frequency: "weekly", Interval: 1}, Exceptions: map[string]ScheduleException{
			"2026-12-08": {Canceled: true}, "2026-12-15": {At: "2026-12-16T10:00", End: "2026-12-16T11:00", Title: "调整会议", Note: &note},
		}},
		"multi":  {End: "2027-01-02"},
		"hidden": {Calendar: "hide"},
	}
	return f
}

func TestCalendarSearchRecords(t *testing.T) {
	f := searchCalendarField()
	if _, err := decode(mustJSON(t, f)); err != nil {
		t.Fatal(err)
	}
	q := CalendarSearch{Window: "month"}
	w, err := q.bounds(now, now, 0)
	if err != nil {
		t.Fatal(err)
	}
	index := calendarSearchIndex(&f, w)
	ids := func(query CalendarSearch) []string {
		var ids []string
		for _, rec := range query.results(index) {
			ids = append(ids, rec.record.item.id)
		}
		return ids
	}
	for _, tc := range []struct {
		input string
		want  []string
	}{
		{"@Mini-KV", []string{"work"}},
		{"@存储笔记", nil},
		{"WAL 个人记录", []string{"work"}},
		{"截止", []string{"todo"}},
		{"回看", []string{"track"}},
		{"跨年", []string{"multi"}},
		{"已隐藏", nil}, {"回收站", nil}, {"已结束", nil},
		{"二楼", []string{"weekly", "weekly", "weekly", "weekly"}},
		{"替代", []string{"weekly"}},
		{"课题纪要 -调整", []string{"weekly", "weekly", "weekly"}},
	} {
		q.Text = tc.input
		if got := ids(q); !slices.Equal(got, tc.want) {
			t.Errorf("%s = %v", tc.input, got)
		}
	}
	q.Text = ""
	q.Repeating = true
	repeated := q.results(index)
	if len(repeated) != 4 || day(repeated[1].record.item.date) != "2026-12-16" || repeated[1].record.title != "调整会议" {
		t.Fatal(repeated)
	}
	q.Repeating = false
	q.IncludeDone = true
	q.Text = "已结束"
	if !slices.Equal(ids(q), []string{"closed"}) {
		t.Fatal(ids(q))
	}
	q.Text = ""
	q.Kinds = 1<<agendaReview | 1<<agendaDue
	if !slices.Equal(ids(q), []string{"track", "todo"}) {
		t.Fatal(ids(q))
	}
}
func TestCalendarSearchWindows(t *testing.T) {
	q := CalendarSearch{Window: "custom", From: "2027-01-03", Through: "2027-01-01"}
	if _, err := q.bounds(now, now, 0); err == nil {
		t.Fatal("inverted span")
	}
	q.From = "2026-12-31"
	w, err := q.bounds(now, now, 0)
	if err != nil || day(w.first) != "2026-12-31" || day(w.end) != "2027-01-02" {
		t.Fatal(w)
	}
	f := searchCalendarField()
	if got := calendarSearchIndex(&f, w); len(got) != 2 || got[0].item.id != "multi" || day(got[0].item.date) != "2026-12-31" {
		t.Fatal(got)
	}
	q.From, q.Through = "2027-01-01", "2029-12-31"
	first, _ := q.bounds(now, now, 0)
	second, _ := q.bounds(now, now, 1)
	last, _ := q.bounds(now, now, 50)
	if first.pages != 3 || !second.first.Equal(first.end) || day(last.end) != "2030-01-01" || last.page != 2 {
		t.Fatal(first, second, last)
	}
	q.Window = "recent"
	w, _ = q.bounds(now, now, 0)
	if civilDays(w.first, w.end) != 90 || day(w.end) != "2026-12-27" {
		t.Fatal(w)
	}
}

func calendarSearchRig(t *testing.T, width, height float32) harness {
	h := setup(t)
	h.field = searchCalendarField()
	h.tt.Resize(width, height)
	h.openAgenda()
	h.settle()
	h.tt.Key(ui.Cmd, ui.KeyF)
	h.settle()
	if h.agenda.panel.Peek() != "calendarSearch" || !h.tt.Focused("日历检索词") {
		t.Fatal(h.tt.Texts())
	}
	return h
}
func TestCalendarSearchNavigate(t *testing.T) {
	h := calendarSearchRig(t, 1300, 830)
	h.shot("calendar-search")
	h.tt.Type("@Mini-KV")
	h.settle()
	h.shot("calendar-related")
	if !h.tt.HasText("练习") || h.tt.HasText("跨年安排") {
		t.Fatal(h.tt.Texts())
	}
	h.btn("定位到日视图")
	h.key(ui.KeyEnter)
	if h.agenda.view != "day" || day(h.agenda.date) != "2026-12-02" || h.agenda.selected.id != "work" || h.agenda.panel.Peek() != "" || h.agenda.minute != 1120 {
		t.Fatal(h.agenda.date, h.agenda.view, h.agenda.selected)
	}
	h.shot("calendar-result-day")
	h.tt.Key(ui.Cmd, ui.KeyF)
	h.settle()
	h.btn("清空关键词")
	h.btn("仅重复")
	h.key(ui.KeyDown)
	h.btn("定位到周视图")
	h.key(ui.KeyEnter)
	if h.agenda.view != "week" || day(h.agenda.date) != "2026-12-16" || h.agenda.selected.title(&h.field) != "调整会议" {
		t.Fatal(h.tt.Texts())
	}
	h.tt.Key(ui.Cmd, ui.KeyF)
	h.settle()
	h.btn("全部")
	h.btn("截止")
	h.btn("定位到月视图")
	h.btn("定位 2026-12-31 截止 提交截止")
	if h.agenda.view != "month" || day(h.agenda.date) != "2026-12-31" {
		t.Fatal(h.tt.Texts())
	}
}
func TestCalendarSearchSaveAndDelete(t *testing.T) {
	h := calendarSearchRig(t, 375, 700)
	before := syncFingerprint(h.field)
	h.btn("仅重复")
	h.shot("calendar-mobile-search")
	h.btn("保存查询")
	h.tt.Type("汇报日程")
	h.key(ui.KeyEnter)
	if len(h.field.CalendarSearches) != 1 || len(h.undo) != 1 {
		t.Fatal(h.tt.Texts())
	}
	loaded, err := decode(mustJSON(t, h.field))
	if err != nil || !loaded.CalendarSearches[0].Repeating || loaded.CalendarSearches[0].Name != "汇报日程" {
		t.Fatal(loaded.CalendarSearches, err)
	}
	h.btn("已存查询")
	h.shot("calendar-mobile-saved")
	h.btn("重命名查询「汇报日程」")
	h.tt.Type("所有汇报")
	h.btn("更新查询")
	h.btn("已存查询")
	h.btn("打开查询「所有汇报」")
	h.btn("保存查询")
	h.btn("另存查询")
	if !h.tt.HasText("已有名为") {
		t.Fatal("saved over existing name", h.tt.Texts())
	}
	h.btn("取消")
	h.btn("已存查询")
	h.btn("删除查询「所有汇报」")
	h.btn("确认删除查询")
	if len(h.field.CalendarSearches) != 0 || syncFingerprint(h.field) != before {
		t.Fatal("deleting a query changed calendar data")
	}
}
func TestCalendarSearchFromFilters(t *testing.T) {
	h := setup(t)
	h.tt.Resize(320, 515)
	h.openAgenda()
	h.settle()
	h.key(ui.KeyF)
	h.tt.Type("锁周期")
	h.btn("跨日期搜索")
	h.shot("calendar-mobile-filter")
	if h.agenda.lookup == nil || h.agenda.lookup.spec.Text != "锁周期" || !h.tt.HasText("梳理 Freeze") {
		t.Fatal(h.tt.Texts())
	}
	h.btn("切换搜索条件")
	h.btn("自定")
	h.shot("calendar-mobile-custom")
}
func TestCalendarSearchFailure(t *testing.T) {
	syncTestHome(t)
	h := calendarSearchRig(t, 1220, 785)
	h.persist = true
	h.flush()
	h.btn("保存查询")
	h.tt.Type("原来的查询")
	newer := h.field.clone()
	newer.entry("track").Title = "外部编辑"
	if err := writeFile(mustJSON(t, newer)); err != nil {
		t.Fatal(err)
	}
	h.btn("保存查询")
	if len(h.field.CalendarSearches) > 0 || len(h.undo) > 0 || !h.tt.HasText("其他窗口") {
		t.Fatal(h.tt.Texts())
	}
	raw, err := loadFile()
	if err != nil || !strings.Contains(string(raw), "外部编辑") {
		t.Fatal("stale save", err)
	}
}
func TestCalendarCommandRoutes(t *testing.T) {
	for _, pair := range []struct{ command, panel string }{{"打开日历", ""}, {"日历文件", "ical"}, {"搜索日历", "calendarSearch"}, {"快速录入日程", "quick"}} {
		t.Run(pair.command, func(t *testing.T) {
			h := setup(t)
			h.tt.Key(ui.Cmd, ui.KeyK)
			h.settle()
			h.tt.Type(">" + pair.command)
			h.key(ui.KeyEnter)
			if h.modal.Peek() != "agenda" || h.agenda == nil || h.agenda.panel.Peek() != pair.panel {
				t.Fatal(pair, h.modal.Peek(), h.tt.Texts())
			}
		})
	}
}
