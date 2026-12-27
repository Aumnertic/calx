//go:build !js

package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func directionRig(t *testing.T, id string) harness {
	t.Helper()
	h := setup(t)
	h.openDirections(id)
	h.settle()
	if h.modal.Peek() != "directions" || h.hasDraft() {
		t.Fatal("opening changed data", h.tt.Texts())
	}
	return h
}

func TestDirectionEvidence(t *testing.T) {
	f := demo(now)
	// guard directly progressed storage and two of its supporting tracks.
	f.Board.Links = append(f.Board.Links,
		Link{From: "guard", To: "mini", Rel: "related"},
		Link{From: "resume", To: "storage", Rel: "progress", Proposed: true},
		Link{From: "pr", To: "storage", Rel: "progress", Proposed: true})
	f.Directions = map[string][]string{weekKey(now): {"sketch", "absent", "mini", "storage", "storage"}}
	idx := buildDirections(&f, span("week", now), now)
	c := idx.byID["storage"]
	if c.direct != 1 || c.inherited != 3 || len(c.activity) != 4 || c.pending != 2 || len(c.activity[0].via) != 2 {
		t.Fatal(c)
	}
	if len(c.ideas) == 0 || c.ideas[0].entry.Kind != "idea" {
		t.Fatal("missing ideas via supporting tracks")
	}
	if c.counts[5] != 1 || c.counts[4] != 1 || c.counts[3] != 1 {
		t.Fatal(c.counts)
	}
	if idx.selected != 3 || idx.activityCount > 8 || !slices.Equal(idx.filtered("chosen", "", "", ""), []string{"sketch", "mini", "storage"}) {
		t.Fatal(idx.selected, idx.activityCount)
	}
	if got := idx.filtered("working", "", "mini", ""); !slices.Contains(got, "mini") || slices.Contains(got, "sketch") {
		t.Fatal(got)
	}
	if len(idx.journals(c)) != 1 || !idx.journals(c)[0].selected {
		t.Fatal(idx.journals(c))
	}
	f.Bin = map[string]string{"mini": "2026-12-27", "guard": "2026-12-27"}
	after := buildDirections(&f, span("week", now), now)
	if after.byID["mini"] != nil || len(after.byID["storage"].activity) != 2 || after.byID["storage"].activity[0].entry.ID != "review" {
		t.Fatal("archived contribution leaked", after.byID["storage"])
	}
}

func TestDirectionCivilPeriods(t *testing.T) {
	for _, tc := range []struct {
		unit, day string
		parts, n  int
	}{
		{"month", "2028-02-18", 5, 29},
		{"month", "2026-03-01", 6, 31},
		{"week", "2027-01-01", 7, 7},
		{"year", "2028-05-21", 12, 366},
	} {
		p := span(tc.unit, parseDay(tc.day))
		parts := directionParts(p)
		if len(parts) != tc.parts {
			t.Fatal(tc, parts)
		}
		n := 0
		for i, b := range parts {
			if i > 0 && !parts[i-1].end.Equal(b.start) {
				t.Fatal("calendar gap")
			}
			n += daysBetween(b.start, b.end)
		}
		if n != tc.n || !parts[0].start.Equal(p.start) || !parts[len(parts)-1].end.Equal(p.end) {
			t.Fatal(tc, n)
		}
	}
}

func TestDirectionDraftIsolation(t *testing.T) {
	f := demo(now)
	before := syncFingerprint(f)
	draft := directionEdit{f}
	if err := draft.connect("storage", "os", "supports"); err != nil {
		t.Fatal(err)
	}
	if err := draft.connect("os", "storage", "supports"); err == nil {
		t.Fatal("accepted duplicate support")
	}
	if err := draft.connect("rust", "mini", "requires"); err == nil {
		t.Fatal("accepted dependency cycle")
	}
	if err := draft.connect("storage", "join", "supports"); err == nil {
		t.Fatal("accepted support between two goals")
	}
	if err := draft.toggleChoice(now, "sketch"); err == nil {
		t.Fatal("added paused track")
	}
	if err := draft.toggleChoice(now, "mini"); err != nil {
		t.Fatal(err)
	}
	if err := draft.toggleChoice(now, "storage"); err != nil {
		t.Fatal(err)
	}
	if err := draft.shiftChoice(now, "storage", -1); err != nil || draft.Directions[weekKey(now)][0] != "storage" {
		t.Fatal(draft.Directions)
	}
	if err := draft.revise("mini", func(e *Entry) { e.Next = "留给下周" }); err != nil {
		t.Fatal(err)
	}
	if err := draft.record("mini", Entry{ID: "new", Kind: "activity", At: day(now), Title: "今天的记录"}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := draft.addToOutlook(now, "mini"); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Count(draft.Board.Periods[weekKey(now)].Outlook, "留给下周") != 1 {
		t.Fatal("duplicated note")
	}
	if syncFingerprint(f) != before {
		t.Fatal("changed another history entry")
	}
	old := draft.Field
	draft = directionEdit{old}
	snapshot := syncFingerprint(old)
	if err := draft.acknowledge("guide", now); err != nil || draft.entry("guide").Review != "" || draft.entry("guide").ReviewedAt != day(now) || syncFingerprint(old) != snapshot {
		t.Fatal("review modified prior version")
	}
	if len(draft.Board.Entries) != len(old.Board.Entries) {
		t.Fatal("review invented progress")
	}
}

func TestDirectionWorkspace(t *testing.T) {
	h := directionRig(t, "mini")
	before := syncFingerprint(h.field)
	h.shot("directions")
	h.btn("关注「Mini-KV」")
	h.btn("编辑方向")
	h.shot("directions-edit")
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("核对写入顺序")
	h.btn("应用修改")
	if h.directions.field().entry("mini").Next != "核对写入顺序" || !h.hasDraft() {
		t.Fatal(h.tt.Texts())
	}
	h.btn("记录进展")
	h.shot("directions-log")
	h.tt.Type("检查恢复日志")
	h.btn("应用修改")
	if h.directions.subject().direct != 4 {
		t.Fatal(h.directions.subject(), h.tt.Texts())
	}
	h.btn("手记")
	h.btn("加入本周展望")
	h.shot("directions-journal")
	h.btn("撤销修改")
	if strings.Contains(h.directions.field().Board.Periods[weekKey(now)].Outlook, "核对写入顺序") {
		t.Fatal("undo")
	}
	h.btn("重做修改")
	if syncFingerprint(h.field) != before {
		t.Fatal("local edits leaked")
	}
	h.btn("保存方向")
	if h.modal.Peek() != "" || len(h.undo) != 1 || h.hasDraft() || h.field.activityCount("mini", now) != 4 || !strings.Contains(h.field.Board.Periods[weekKey(now)].Outlook, "核对写入顺序") || !slices.Equal(h.field.Directions[weekKey(now)], []string{"mini"}) {
		t.Fatal(h.tt.Texts(), h.field.Directions)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if syncFingerprint(h.field) != before {
		t.Fatal("saving must be one edit")
	}
}

func TestDirectionRelationships(t *testing.T) {
	h := directionRig(t, "storage")
	h.shot("directions-goal")
	h.btn("建立关联")
	h.shot("directions-link")
	h.tt.Type("OS101")
	h.settle()
	h.btn("选择「OS101」")
	h.btn("应用修改")
	h.shot("directions-relations")
	if !slices.Contains(h.directions.subject().supports, "os") {
		t.Fatal(h.tt.Texts())
	}
	h.btn("查看「OS101」")
	h.btn("前往「OS101」")
	if h.directions.selected.Peek() != "os" {
		t.Fatal(h.directions.selected.Peek())
	}
	h.btn("上个方向")
	h.btn("关联")
	h.btn("查看「OS101」")
	h.btn("解除「OS101」关联")
	h.btn("确认解除")
	if slices.Contains(h.directions.subject().supports, "os") || h.hasDraft() {
		t.Fatal("detach did not restore original")
	}
	h.btn("进展")
	h.btn("年")
	h.shot("directions-year")
	h.btn("查看 12 月")
	if h.directions.unit != "month" {
		t.Fatal(h.directions.unit)
	}
	h.btn("查看 12 月 21–27 日")
	if h.directions.index.span.key() != weekKey(now) {
		t.Fatal("month drill")
	}
}

func TestDirectionResponsive(t *testing.T) {
	h := directionRig(t, "")
	h.tt.Resize(370, 720)
	h.settle()
	h.shot("directions-mobile")
	h.tt.Key(ui.Cmd, ui.KeyF)
	h.settle()
	h.tt.Type("文档共写营")
	h.key(ui.KeyEnter)
	h.shot("directions-mobile-detail")
	h.btn("管理")
	h.shot("directions-mobile-manage")
	h.btn("已回看")
	h.btn("编辑提醒")
	h.tt.Resize(320, 510)
	h.settle()
	h.shot("directions-mobile-reminders")
	h.tt.Type("2028-02-30")
	h.btn("应用修改")
	if !h.tt.HasText("YYYY-MM-DD") {
		t.Fatal("invalid date")
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("2028-02-29")
	h.btn("应用修改")
	if h.directions.field().entry("guide").Review != "2028-02-29" {
		t.Fatal(h.tt.Texts())
	}
	h.btn("保存方向")
	if h.field.entry("guide").ReviewedAt != day(now) {
		t.Fatal(h.field.entry("guide"))
	}
}

func TestDirectionMany(t *testing.T) {
	h := setup(t)
	h.field = empty()
	for i := range 1500 {
		id := fmt.Sprintf("d%04d", i)
		h.field.Board.Entries = append(h.field.Board.Entries, Entry{ID: id, Kind: "track", Title: "主线 " + id, At: day(now)})
	}
	h.openDirections("d1499")
	h.settle()
	h.shot("directions-many")
	if h.directions.selected.Peek() != "d1499" {
		t.Fatal("lost deep item")
	}
	first, last := h.directions.list.Visible()
	if last-first > 40 || last < 1499 {
		t.Fatal("list not windowed", first, last)
	}
	h.tt.Key(ui.Cmd, ui.KeyF)
	h.settle()
	h.tt.Type("d030")
	h.settle()
	h.key(ui.KeyDown)
	if len(h.directions.rows.Peek()) != 10 || h.directions.selected.Peek() != "d0301" {
		t.Fatal(h.directions.selected.Peek(), h.directions.rows.Peek())
	}
	h.tt.Advance(300 * time.Millisecond)
}

func TestDirectionBlankWorkspace(t *testing.T) {
	h := setup(t)
	h.field = empty()
	h.openDirections("")
	h.settle()
	h.shot("directions-empty")
	h.btn("新建方向")
	h.tt.Type("一条新的主线")
	h.btn("应用修改")
	id := h.directions.selected.Peek()
	if id == "" || h.directions.subject().entry.Kind != "track" {
		t.Fatal(h.tt.Texts())
	}
	h.btn("切换本周关注")
	h.btn("管理")
	h.btn("暂停方向")
	h.btn("暂停")
	if h.directions.subject() == nil || h.directions.subject().entry.ID != id {
		t.Fatal("lost paused")
	}
	h.btn("恢复进行")
	h.btn("进行中")
	h.btn("手记")
	h.btn("编辑周手记")
	h.tt.Type("给这条主线留出时间。")
	h.btn("应用修改")
	h.btn("保存方向")
	if h.field.Board.Periods[weekKey(now)].Outlook != "给这条主线留出时间。" || h.field.entry(id).Status != "" || h.field.Directions[weekKey(now)][0] != id {
		t.Fatal(h.field)
	}
}

func TestDirectionGuardAndKeyboard(t *testing.T) {
	h := directionRig(t, "mini")
	h.key(ui.KeyDown)
	if h.directions.selected.Peek() != "os" {
		t.Fatal("arrow selection", h.directions.selected.Peek())
	}
	h.tt.Key(ui.Cmd, ui.KeyEnter)
	h.settle()
	h.tt.Type("只写进草稿")
	h.settle()
	if !h.hasDraft() {
		t.Fatal("window close guard")
	}
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "directions" || !h.tt.HasText("继续修改") {
		t.Fatal(h.modal.Peek(), h.tt.Texts())
	}
	h.btn("继续修改")
	h.btn("取消")
	h.btn("放弃本次修改")
	if h.hasDraft() {
		t.Fatal("abandoned input")
	}
	h.btn("切换本周关注")
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.hasDraft() {
		t.Fatal("local undo")
	}
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	h.settle()
	if !h.hasDraft() {
		t.Fatal("local redo")
	}
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "discard" {
		t.Fatal(h.modal.Peek())
	}
	h.btn("继续编辑")
	if !h.directions.subject().selected() {
		t.Fatal("discard dialog lost selection")
	}
	h.key(ui.KeyEscape)
	h.btn("放弃")
	if len(h.field.Directions) > 0 || len(h.undo) != 0 {
		t.Fatal("discarded edit persisted")
	}
}

func TestDirectionSaveConflict(t *testing.T) {
	syncTestHome(t)
	h := directionRig(t, "mini")
	h.persist = true
	h.flush()
	h.btn("切换本周关注")
	h.btn("记录进展")
	h.tt.Type("暂存修改")
	other := h.field.clone()
	other.entry("mini").Next = "其他窗口的改动"
	if err := writeFile(mustJSON(t, other)); err != nil {
		t.Fatal(err)
	}
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	h.shot("directions-conflict")
	if h.modal.Peek() != "directions" || !h.hasDraft() || len(h.undo) != 0 || h.formError.Peek() == "" {
		t.Fatal(h.tt.Texts())
	}
	h.btn("复制草稿")
	f, err := decode([]byte(h.tt.Clipboard()))
	if err != nil || !slices.Equal(f.Directions[weekKey(now)], []string{"mini"}) || f.Board.Entries[len(f.Board.Entries)-1].Title != "暂存修改" {
		t.Fatal(err)
	}
	h.btn("保存方向")
	data, err := loadFile()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := decode(data)
	if err != nil || syncFingerprint(saved) != syncFingerprint(other) || !h.hasDraft() {
		t.Fatal("overwrote another editor", err)
	}
}
