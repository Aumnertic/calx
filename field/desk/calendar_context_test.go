package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func contextTargets(c calendarContext) []string {
	var result []string
	for _, step := range c.steps {
		result = append(result, step.current().to)
	}
	return result
}

func TestCalendarContextExactEdges(t *testing.T) {
	f := demo(now)
	p := f.calendarContextFor("guard", calendarContextChoice{})
	if !slices.Equal(contextTargets(p), []string{"mini", "storage"}) || len(p.steps[0].options) != 3 {
		t.Fatal(p)
	}
	p = f.calendarContextFor("guard", p.advance(0, 1))
	if !slices.Equal(contextTargets(p), []string{"rust", "storage"}) || p.steps[1].current().label() != "支持" {
		t.Fatal(p)
	}
	p = f.calendarContextFor("guard", p.advance(0, 1))
	if !slices.Equal(contextTargets(p), []string{"storage"}) {
		t.Fatal("direct goal inherited a sibling", p)
	}
	p = f.calendarContextFor("guard", p.advance(0, 1))
	if p.steps[0].current().to != "mini" {
		t.Fatal("branch failed to wrap")
	}
	only := f.calendarContextFor("meet", calendarContextChoice{})
	if only.choice.mode != contextDirect || len(only.steps) != 1 || only.steps[0].current().label() != "关联" {
		t.Fatal("related became a parent", only)
	}
	if got := f.calendarContextFor("weekend", calendarContextChoice{}); len(got.steps) != 0 {
		t.Fatal("invented a relationship", got)
	}
}

func TestCalendarContextDirectionProposalsAndCycles(t *testing.T) {
	f := personal()
	f.Board.Links = append(f.Board.Links,
		Link{From: "cal", To: "review-ui", Rel: "supports"},
		Link{From: "exchange", To: "review-ui", Rel: "part"},
		Link{From: "review-ui", To: "restart", Rel: "requires"},
		Link{From: "review-ui", To: "exchange", Rel: "supports", Proposed: true},
		Link{From: "review-ui", To: "exchange", Rel: "supports", Proposed: true},
		Link{From: "review-ui", To: "cal", Rel: "progress", Proposed: true},
		Link{From: "review-ui", To: "cal", Rel: "progress"},
		Link{From: "review-ui", To: "missing", Rel: "progress"})
	p := f.calendarContextFor("review-ui", calendarContextChoice{})
	if !slices.Equal(contextTargets(p), []string{"cal"}) || p.counts[contextPath] != 1 || p.counts[contextPending] != 1 {
		t.Fatal("loop or false association", p)
	}
	s := p.choice
	s.mode = contextPending
	p = f.calendarContextFor("review-ui", s)
	if !slices.Equal(contextTargets(p), []string{"exchange"}) {
		t.Fatal("proposal expanded into confirmed goal", p)
	}
	s.mode = contextDirect
	p = f.calendarContextFor("review-ui", s)
	for _, expected := range []calendarHop{{"exchange", "part", true}, {"restart", "requires", false}} {
		if !slices.Contains(p.steps[0].options, expected) {
			t.Fatal(expected, p)
		}
	}
	if (calendarHop{verb: "part", reverse: true}).label() != "包含" {
		t.Fatal("inverse verb")
	}
	f.Bin = map[string]string{"exchange": "archived", "cal": "archived"}
	p = f.calendarContextFor("review-ui", p.choice)
	if p.counts[contextPath] != 0 || p.counts[contextPending] != 0 {
		t.Fatal("archived endpoint visible", p)
	}
	if got := f.calendarContextFor("exchange", calendarContextChoice{}); len(got.steps) != 0 {
		t.Fatal("archived source visible", got)
	}
}

func contextFixture() Field {
	f := personal()
	f.Board.Entries = append(f.Board.Entries,
		Entry{ID: "meeting", Kind: "event", At: "2026-12-26T14:30", Title: "市集现场布置", Note: "按平面图摆好桌椅，再走一遍参观路线。"},
		Entry{ID: "session", Kind: "activity", At: "2026-12-26T14:40", Title: "整理布置记录", Note: "把今天发现的差异写进说明。"},
		Entry{ID: "backup", Kind: "goal", At: "2026-12-20", Title: "整理场地示意图"})
	f.Schedules = map[string]Schedule{"meeting": {End: "2026-12-26T16:00"}}
	f.Board.Links = append(f.Board.Links,
		Link{From: "meeting", To: "exchange", Rel: "supports"},
		Link{From: "session", To: "meeting", Rel: "progress"},
		Link{From: "meeting", To: "blog", Rel: "supports"},
		Link{From: "exchange", To: "backup", Rel: "supports"},
		Link{From: "meeting", To: "cal", Rel: "related"},
		Link{From: "meeting", To: "guide", Rel: "supports", Proposed: true, By: "Agent"})
	return f
}

func TestCalendarContextFourHopsAndReorderedLinks(t *testing.T) {
	f := contextFixture()
	f.Board.Links = slices.DeleteFunc(f.Board.Links, func(l Link) bool { return l.From == "meeting" })
	f.link("meeting", "exchange-list", "supports")
	p := f.calendarContextFor("session", calendarContextChoice{})
	if !slices.Equal(contextTargets(p), []string{"meeting", "exchange-list", "exchange", "restart"}) {
		t.Fatal(p)
	}
	next := p.advance(3, 1)
	slices.Reverse(f.Board.Links)
	p = f.calendarContextFor("session", next)
	if !slices.Equal(contextTargets(p), []string{"meeting", "exchange-list", "exchange", "backup"}) {
		t.Fatal("stable choice changed after reordering", p)
	}
	f.Bin = map[string]string{"backup": "archived"}
	p = f.calendarContextFor("session", next)
	if p.steps[3].current().to != "restart" {
		t.Fatal("removed choice didn't fall back", p)
	}
}

func calendarContextHarness(t *testing.T, f Field, width, height float32) harness {
	t.Helper()
	a := fresh(now)
	a.field = f
	h := harness{state: a, tt: ui.NewTester(a.mount, width, height), t: t}
	t.Cleanup(func() {
		if events := h.tt.OwnedWrites(); len(events) > 0 {
			t.Error("signal writes", events)
		}
		h.tt.Close()
	})
	h.settle()
	h.openAgendaAt(now)
	h.settle()
	return h
}

func TestCalendarContextDesktopAndNarrow(t *testing.T) {
	for _, tc := range []struct {
		name, theme string
		w, h        float32
	}{
		{"night", "", 1410, 920}, {"day", "light", 1410, 920}, {"phone", "", 390, 790}, {"phone-light", "light", 340, 715},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := contextFixture()
			f.Settings.Theme = tc.theme
			h := calendarContextHarness(t, f, tc.w, tc.h)
			h.filterAgenda(agendaFilter{query: "市集现场", hidden: 1 << agendaActivity})
			h.settle()
			h.btn("2026-12-26 日程 14:30 市集现场布置")
			m := h.agenda
			if !h.tt.HasText("社区换书市集") || !h.tt.HasText("办好第一次换书会") || h.tt.HasText("关闭弹窗") {
				t.Fatal("missing inline path", h.tt.Texts())
			}
			h.shot("context-" + tc.name)
			h.btn("第 2 层下一项")
			if !h.tt.HasText("整理场地示意图") || h.tt.HasText("办好第一次换书会") {
				t.Fatal("did not switch only the goal")
			}
			guard := syncFingerprint(h.field)
			before := m.bookmark()
			h.btn("打开关系 整理场地示意图")
			if h.modal.Peek() != "" || h.v.Page != "entity" || h.v.ID != "backup" {
				t.Fatal("not centered on selected graph", h.v)
			}
			h.key(ui.KeyBackspace)
			h.settle()
			m = h.agenda
			if h.modal.Peek() != "agenda" || m.selected.id != "meeting" || m.filter != before.filter || m.date != before.date || m.zoom != before.zoom || m.view != before.view || m.bookmark().hours != before.hours || !h.tt.HasText("整理场地示意图") {
				t.Fatalf("lost return context, %s %s %+v", m.view, m.selected.id, m.bookmark())
			}
			h.btn("第 1 层下一项")
			if !h.tt.HasText("Blog") || h.tt.HasText("整理场地示意图") {
				t.Fatal("missing sibling")
			}
			h.btn("日历关系 · 待确认")
			if !h.tt.HasText("文档共写营") || h.tt.HasText("Blog") {
				t.Fatal("pending group", h.tt.Texts())
			}
			h.shot("pending-" + tc.name)
			h.btn("打开关系 文档共写营")
			if h.v.ID != "guide" {
				t.Fatal("proposal not navigable")
			}
			h.key(ui.KeyBackspace)
			h.settle()
			if !h.tt.HasText("文档共写营") {
				t.Fatal("proposal selection lost")
			}
			h.btn("日历关系 · 路径")
			if !h.tt.HasText("Blog") {
				t.Fatal("sibling lost across tabs")
			}
			h.key(ui.KeyEscape)
			if got := ui.Untrack(h.agenda.hours.Y); got != before.hours || h.modal.Peek() != "agenda" {
				t.Fatalf("grid position lost after second return, got %.1f want %.1f", got, before.hours)
			}
			if guard != syncFingerprint(h.field) || len(h.undo) != 0 {
				t.Fatal("navigation changed the graph")
			}
		})
	}
}

func TestCalendarContextScrollAndSelection(t *testing.T) {
	f := contextFixture()
	f.entry("session").Note = strings.Repeat("这次活动留下的多行记录。\n", 85)
	h := calendarContextHarness(t, f, 1360, 710)
	h.filterAgenda(agendaFilter{query: "布置记录"})
	h.settle()
	h.btn("2026-12-26 活动 14:40 整理布置记录")
	m := h.agenda
	m.side.ScrollTo(0, 48)
	m.hours.ScrollTo(0, 244)
	h.settle()
	before := m.bookmark()
	if before.side <= 0 || before.hours <= 0 {
		t.Fatal("not enough scroll in fixture")
	}
	h.btn("打开关系 社区换书市集")
	h.key(ui.KeyBackspace)
	h.settle()
	after := h.agenda.bookmark()
	if before.side != after.side || before.hours != after.hours || after.selected.id != "session" || after.filter != before.filter {
		t.Fatalf("scroll or activity lost, %+v -> %+v", before, after)
	}
}

func TestCalendarContextIdenticalStarts(t *testing.T) {
	f := contextFixture()
	f.Schedules["meeting"] = Schedule{End: "2026-12-26T16:00", Rule: ScheduleRule{Frequency: "daily", Interval: 1, Count: 2}, Exceptions: map[string]ScheduleException{
		"2026-12-27": {At: "2026-12-26T14:30", End: "2026-12-26T16:00", Title: "临时布展"},
	}}
	h := calendarContextHarness(t, f, 1240, 800)
	m := h.agenda
	rows := f.scheduleDays(now, now.AddDate(0, 0, 1))
	if len(rows) != 2 {
		t.Fatal(rows)
	}
	m.showItems(now, rows)
	h.settle()
	h.btn("2026-12-26 日程 14:30 临时布展")
	h.btn("打开关系 社区换书市集")
	h.key(ui.KeyBackspace)
	h.settle()
	m = h.agenda
	if m.panel.Peek() != "entry" || m.selected.event == nil || m.selected.event.original != "2026-12-27" || len(m.group) != 2 || !h.tt.HasText("临时布展") {
		t.Fatal("returned to wrong instance", m.selected, m.group)
	}
	h.btn("返回明细")
	if m.panel.Peek() != "items" {
		t.Fatal("stack lost")
	}
}

func TestCalendarContextAfterArchival(t *testing.T) {
	f := contextFixture()
	h := calendarContextHarness(t, f, 1300, 830)
	h.btn("2026-12-26 日程 14:30 市集现场布置")
	h.btn("打开关系 社区换书市集")
	h.field.Bin = map[string]string{"meeting": time.Now().Format(time.RFC3339)}
	h.key(ui.KeyBackspace)
	if h.modal.Peek() != "agenda" || h.agenda.inspecting || h.agenda.panel.Peek() != "" || h.agenda.selected.id != "" {
		t.Fatal("stale record restored")
	}
}

func TestCalendarContextFocusedOrigin(t *testing.T) {
	h := setup(t)
	h.focus("mini")
	h.focus("rust")
	h.togglePin("course")
	h.settle()
	before := h.v
	trail, pins := slices.Clone(h.trail), slices.Clone(h.pins)
	h.openAgendaAt(now)
	h.settle()
	h.btn("2026-12-26 活动 09:46 跟进开放书目的分类讨论")
	h.btn("打开关系 开放书目")
	if h.modal.Peek() != "" || h.v.ID != "catalog" {
		t.Fatal("wrong graph", h.v)
	}
	// Returning with the pointer still over a title reopens the MyGo
	// tooltip. Move it off the link before testing the Esc stack.
	h.tt.MoveTo(ui.Point{X: 2, Y: 2})
	h.key(ui.KeyBackspace)
	h.settle()
	if h.modal.Peek() != "agenda" || h.agenda.selected.id != "pr" || !h.agenda.inspecting {
		t.Fatal("lost calendar in focus mode", h.modal.Peek(), h.v)
	}
	h.key(ui.KeyEscape)
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "" || h.v != before || h.origin == nil || !slices.Equal(h.trail, trail) || !slices.Equal(h.pins, pins) {
		t.Fatalf("underlying focus context lost: modal %q origin %v, trail %v→%v, pins %v→%v, changed %v", h.modal.Peek(), h.origin, trail, h.trail, pins, h.pins, before != h.v)
	}
}

func TestCalendarContextSingleLongTitle(t *testing.T) {
	f := personal()
	f.entry("review-goals").Title = strings.Repeat("每周回顾与新想法 · ", 8)
	f.entry("direction").Title += " · 回顾本周的开源活动与学习目标"
	h := calendarContextHarness(t, f, 325, 600)
	h.filterAgenda(agendaFilter{query: "每周回顾与新想法"})
	h.settle()
	rows := h.agenda.visible.days[now]
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	h.agenda.inspect(rows[0])
	h.settle()
	if _, ok := h.tt.Find("第 1 层下一项"); ok {
		t.Fatal("single branch should not have a switch")
	}
	h.shot("context-long")
	h.btn("打开关系 " + f.entry("direction").Title)
	if h.v.ID != "direction" {
		t.Fatal(h.v)
	}
	h.key(ui.KeyBackspace)
	h.settle()
	h.btn("月视图")
	if h.agenda.panel.Peek() != "" || h.agenda.view != "month" {
		t.Fatal("inline details hid the new month view")
	}
}
