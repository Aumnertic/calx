package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestAgendaRecords(t *testing.T) {
	f := empty()
	f.Board.Entries = []Entry{
		{ID: "same", Kind: "event", At: "2028-02-29T00:00", Title: "读书会", Due: "2028-02-29"},
		{ID: "activity", Kind: "activity", At: "2028-02-29T00:00", Title: "已经做过"},
		{ID: "meeting", Kind: "event", At: "2028-02-29T00:00:30.001+08:00", Title: "另一个活动"},
		{ID: "idea", Kind: "idea", At: "2028-02-26", Title: "想法", Review: "2028-02-29", ReviewEvery: 2},
		{ID: "track", Kind: "track", Title: "开源学习", At: "2028-02-28", ReviewEvery: 7},
		{ID: "other", Kind: "activity", At: "2028-03-02", Title: "另一条"},
		{ID: "done", Kind: "todo", Status: "done", Due: "2028-03-03", Review: "2028-03-01"},
		{ID: "paused", Kind: "event", At: "2028-02-29", Status: "paused"},
		{ID: "trash", Kind: "event", At: "2028-02-29"},
	}
	f.Board.Links = []Link{{From: "activity", To: "track", Rel: "progress"}, {From: "other", To: "track", Rel: "progress", Proposed: true}}
	f.Bin = map[string]string{"trash": "2028-03-02"}
	before := syncFingerprint(f)
	index := agendaRecords(&f)
	all, timed := agendaDayParts(index.days[parseDay("2028-02-29")])
	if len(all) != 2 || all[0].kind != agendaDue || all[1].kind != agendaReview || all[1].derived {
		t.Fatal(all)
	}
	if len(timed) != 3 || !timed[0].conflict || !timed[1].conflict || timed[2].conflict || timed[2].kind != agendaActivity {
		t.Fatal(timed)
	}
	if list := index.days[parseDay("2028-03-07")]; len(list) != 1 || !list[0].derived || list[0].id != "track" {
		t.Fatal(list)
	}
	if len(index.days[parseDay("2028-03-01")]) != 0 {
		t.Fatal("completed review")
	}
	filtered := agendaFilter{query: "学习 开源"}.filter(index, &f)
	if len(filtered.dates) != 1 || day(filtered.dates[0]) != "2028-03-07" || syncFingerprint(f) != before {
		t.Fatal(filtered)
	}
	f.entry("track").ReviewedAt = "2028-03-01"
	reviewed := agendaRecords(&f)
	if len(reviewed.days[parseDay("2028-03-08")]) != 1 {
		t.Fatal("ignored review history")
	}
	if _, minute, ok := agendaTime("2028-02-29 22:15"); !ok || minute != 1335 {
		t.Fatal(minute)
	}
}

func TestAgendaPlacement(t *testing.T) {
	timed := []agendaItem{{minute: 0}, {minute: 8}, {minute: 17}, {minute: 39}, {minute: 45}, {minute: 86}, {minute: 1439}}
	for _, capacity := range []int{1, 2, 3, 9} {
		layout := agendaPlace(timed, 30, capacity)
		var all []agendaItem
		for i, p := range layout {
			all = append(all, p.items...)
			if p.lanes > capacity || p.lane >= p.lanes {
				t.Fatal("bad lane", p)
			}
			for _, q := range layout[i+1:] {
				if p.lane == q.lane && q.items[0].minute-p.items[0].minute < 30 {
					t.Fatal("overlap", p, q)
				}
			}
		}
		if !slices.Equal(timed, all) {
			t.Fatal("lost records", capacity)
		}
		if capacity >= 3 && (layout[0].lanes != 3 || layout[3].lane != 0 || layout[len(layout)-1].lanes != 1) {
			t.Fatal(layout)
		}
	}
}

func TestAgendaCalendarMath(t *testing.T) {
	for _, tc := range []struct {
		date, first string
		weeks       int
	}{
		{"2021-02-11", "2021-02-01", 4}, {"2028-02-29", "2028-01-31", 5}, {"2026-03-01", "2026-02-23", 6},
	} {
		first, weeks := agendaMonth(parseDay(tc.date))
		if day(first) != tc.first || weeks != tc.weeks {
			t.Fatal(day(first), weeks)
		}
	}
	m := agendaState{date: parseDay("2028-01-31"), wantedDay: 31, view: "month", version: ui.NewSignal(0), side: ui.NewScrollState(), month: ui.NewScrollState()}
	m.move(1)
	if m.date.Day() != 29 {
		t.Fatal(m.date)
	}
	m.move(1)
	if m.date.Day() != 31 || m.date.Month() != time.March {
		t.Fatal(m.date)
	}
}

func agendaRig(t *testing.T) harness {
	h := setup(t)
	h.openAgenda()
	h.settle()
	if h.modal.Peek() != "agenda" {
		t.Fatal("calendar was not mounted")
	}
	return h
}

func TestAgendaScreens(t *testing.T) {
	h := agendaRig(t)
	h.shot("agenda-week")
	h.btn("日视图")
	h.shot("agenda-day")
	h.btn("月视图")
	h.shot("agenda-month")
	h.tt.Resize(390, 844)
	h.settle()
	h.shot("agenda-month-narrow")
	h.btn("周视图")
	h.shot("agenda-week-narrow")
	h.btn("筛选日历")
	h.shot("agenda-filter")
	h.key(ui.KeyEscape)
	h.tt.Resize(320, 480)
	h.settle()
	h.shot("agenda-tiny")
	h.btn("新建日程")
	if h.kind.Peek() != "event" {
		t.Fatal("narrow create")
	}
}

func TestAgendaNavigationAndFilters(t *testing.T) {
	h := agendaRig(t)
	m := h.agenda
	h.btn("下一周")
	if day(m.date) != "2027-01-02" {
		t.Fatal(m.date)
	}
	h.key(ui.KeyT)
	h.key(ui.KeyD)
	h.key(ui.KeyLeft)
	if m.view != "day" || day(m.date) != "2026-12-25" {
		t.Fatal(m.view, m.date)
	}
	h.key(ui.KeyG)
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("2027-02-29")
	h.key(ui.KeyEnter)
	if m.panel.Peek() != "jump" {
		t.Fatal("accepted invalid date")
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("2026-12-26")
	h.key(ui.KeyEnter)
	if m.date != now || m.panel.Peek() != "" {
		t.Fatal(m.date, m.panel.Peek())
	}
	h.btn("筛选日历")
	h.tt.Type("开放书目")
	h.btn("应用筛选")
	if len(m.visible.days[now]) != 1 || m.visible.days[now][0].kind != agendaActivity {
		t.Fatal("filter failed", m.visible.days[now])
	}
	h.btn("显示活动")
	if len(m.visible.days[now]) != 0 {
		t.Fatal("filter switch did not hide activity")
	}
	h.btn("筛选日历")
	h.btn("清除筛选")
	if m.filter != (agendaFilter{}) || len(m.visible.days[now]) != 4 {
		t.Fatal("could not reset filters")
	}
	h.btn("放大时间刻度")
	if m.zoom != 2 {
		t.Fatal(m.zoom)
	}
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "" {
		t.Fatal(h.modal.Peek())
	}
}

func TestAgendaEntryPreviewAndWriting(t *testing.T) {
	h := agendaRig(t)
	m := h.agenda
	h.btn("2026-12-26 活动 09:46 跟进开放书目的分类讨论")
	if m.panel.Peek() != "entry" && !(m.inspecting && m.sideShown && h.tt.HasText("记录详情")) {
		t.Fatal("missing preview")
	}
	h.shot("agenda-preview")
	id := m.selected.id
	h.btn("进入写作")
	h.tt.Type("新增注释")
	h.btn("保存条目")
	if h.modal.Peek() != "agenda" || h.agenda != m || m.date != now || h.field.entry(id).Note == "" {
		t.Fatal("did not return", h.modal.Peek(), m.date)
	}
	h.btn("2026-12-26 活动 09:46 跟进开放书目的分类讨论")
	h.btn("查看关系")
	if h.modal.Peek() != "" || h.v.ID != id {
		t.Fatal("relationship navigation", h.v)
	}
}
