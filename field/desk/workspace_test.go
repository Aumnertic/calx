//go:build !js

package main

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPersonalWorkspace(t *testing.T) {
	f := personal()
	if _, err := decode(mustJSON(t, f)); err != nil {
		t.Fatal(err)
	}
	for _, e := range f.Board.Entries {
		if e.Kind == "track" && e.Progress != "" {
			t.Errorf("invented progress for %v", e)
		}
	}
	if f.entry("sketch").Status != "paused" || !strings.Contains(f.Board.Periods["week/2026-12-28"].Outlook, "换书市集") {
		t.Fatal("outline")
	}
	if len(f.activities("mini")) != 0 {
		t.Fatal("starter workspace should not record progress on this track")
	}
}
func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func TestPeriodDrilldownAndNotes(t *testing.T) {
	h := setup(t)
	h.do("view", "week")
	h.do("unit", "month")
	if h.period().key() != "month/2026-12-01" {
		t.Fatal(h.period())
	}
	h.do("unit", "year")
	h.do("next", "")
	if h.period().key() != "year/2027-01-01" {
		t.Fatal(h.period())
	}
	h.do("week", "")
	h.tt.Type("方向")
	h.btn("保存手记")
	if v := h.field.Board.Periods["year/2027-01-01"]; v.Outlook != "方向" {
		t.Fatal(v)
	}
	h.do("pivot", "2027-02-01")
	if h.period().key() != "month/2027-02-01" {
		t.Fatal(h.period())
	}
	h.do("pivot", "2027-02-28")
	if h.period().key() != "week/2027-02-22" {
		t.Fatal(h.period())
	}
	if k := span("month", parseDay("2024-02-29")); daysBetween(k.start, k.end) != 29 {
		t.Fatal(k)
	}
}
func TestDayRecordAndRecovery(t *testing.T) {
	h := setup(t)
	h.do("view", "week")
	h.do("day", "2026-12-22/os")
	if h.kind.Peek() != "activity" || h.when.Peek() != "2026-12-22" {
		t.Fatal(h.kind.Peek(), h.when.Peek())
	}
	h.tt.Type("跟踪虚拟地址转换")
	h.btn("保存条目")
	id := h.v.Selected
	if h.field.last("os") != "2026-12-22" || h.field.activityCount("os", h.v.Week) != 1 {
		t.Fatal(h.field.last("os"))
	}
	h.do("paneClose", "")
	h.do("day", "2026-12-22/os")
	if h.v.Selected != id {
		t.Fatal("click a day must open its activity")
	}
	h.key(ui.KeyDelete)
	if h.field.Bin[id] == "" || len(h.field.activities("os")) != 1 {
		t.Fatal("archive left an edge visible")
	}
	h.do("view", "trash")
	h.do("restoreEntry", id)
	if h.field.Bin[id] != "" || h.field.activityCount("os", h.v.Week) != 1 {
		t.Fatal("restore lost link")
	}
}
func TestSelectionAndEditor(t *testing.T) {
	h := setup(t)
	h.do("open", "learn")
	pick := func(id string, m ui.Modifiers) {
		pt := h.pos("row", id)
		h.tt.Press(pt, m)
		h.tt.Release(pt)
		h.settle()
	}
	pick("mini", ui.Cmd)
	pick("os", ui.Cmd)
	if !slices.Equal(h.work.picked, []string{"mini", "os"}) {
		t.Fatal(h.work.picked)
	}
	h.do("batchDesk", "")
	w := h.writer
	if w == nil || !w.split || len(w.docs) != 2 {
		t.Fatal("expected split editor")
	}
	h.tt.Type("对照阅读")
	h.btn("保存全部")
	if !strings.Contains(h.field.entry("mini").Note, "对照阅读") {
		t.Fatal("sheet not saved", h.field.entry("mini"))
	}
	h.key(ui.KeyEscape)
	h.key(ui.KeyEscape)
	h.tt.Key(ui.Cmd, ui.KeyZ)
	if strings.Contains(h.field.entry("mini").Note, "对照阅读") {
		t.Fatal("desk save not reversible")
	}
	h.key(ui.Key0)
	h.do("view", "shelf")
	h.key(ui.KeyBackspace)
	if h.v.Page != "field" {
		t.Fatal(h.v)
	}
	h.do("forward", "")
	if h.v.Page != "shelf" {
		t.Fatal(h.v)
	}
}
func TestCollectionDragAndKeyboard(t *testing.T) {
	h := setup(t)
	h.do("open", "learn")
	p := h.pos("row", "mini")
	h.tt.Press(p, 0)
	h.tt.MoveTo(ui.Point{X: p.X - 40, Y: p.Y})
	h.settle()
	to := h.pos("dropInto", "community")
	h.tt.MoveTo(to)
	h.tt.Release(to)
	h.settle()
	if !slices.Contains(h.field.collection("community").Query.Include, "mini") {
		t.Fatal("drag lost")
	}
	if !slices.Contains(h.field.run(h.field.collection("learn").Query, "", now, now), "mini") {
		t.Fatal("drag changed original membership")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	h.do("list", "")
	h.key(ui.KeyDown)
	if h.work.chosen != "mini" {
		t.Fatal("wrong initial selection", h.work.chosen)
	}
	h.tt.Key(ui.Alt, ui.KeyDown)
	h.settle()
	if h.blocksCache[0].IDs[0] != "os" {
		t.Fatal("local list order", h.blocksCache)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.blocksCache[0].IDs[0] != "mini" {
		t.Fatal(h.blocksCache)
	}
}

func TestWorkspaceStaleWriter(t *testing.T) {
	syncTestHome(t)
	a := fresh(time.Now())
	a.persist = true
	tt := ui.NewTester(a.mount, 1350, 860)
	defer tt.Close()
	tt.Frame()
	a.flush()
	if a.readErr != "" {
		t.Fatal(a.readErr)
	}
	other := a.field.clone()
	other.entry("mini").Note = "另一窗口"
	if err := writeFile(mustJSON(t, other)); err != nil {
		t.Fatal(err)
	}
	a.field.entry("mini").Note = "过期窗口"
	a.flush()
	if a.readErr == "" {
		t.Fatal("stale overwrite")
	}
	path, _ := deskFile()
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "另一窗口") {
		t.Fatal("concurrent file clobbered", err)
	}
}

func TestReviewAndRestore(t *testing.T) {
	h := setup(t)
	h.do("open", "learn")
	h.do("peek", "mini")
	h.key(ui.KeyE)
	h.btn("字段")
	h.btn("定位 reviewEvery")
	h.tt.Type("7")
	h.settle()
	h.btn("保存文件")
	if e := h.field.entry("mini"); e.ReviewEvery != 7 || e.Review != "" {
		t.Fatal(e)
	}
	if h.field.last("mini") == "" {
		t.Fatal("lost actual progress")
	}
	h.key(ui.Key0)
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyN)
	h.tt.Type("可移除的集合")
	h.settle()
	h.btn("保存集合")
	id := h.v.ID
	h.do("menu", id)
	h.do("deleteCollection", id)
	h.btn("移除集合")
	if h.field.collection(id) != nil || h.field.entry("mini") == nil {
		t.Fatal("removed wrong collection or entry")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	if h.field.collection(id) == nil {
		t.Fatal("removal did not undo")
	}
}

func TestShortcutLookupAndContext(t *testing.T) {
	h := setup(t)
	h.do("open", "learn")
	h.do("peek", "mini")
	h.tt.Key(ui.Cmd, ui.KeySlash)
	h.settle()
	h.tt.Type("alt")
	h.settle()
	if h.modal.Peek() != "keys" || !slices.Contains(h.tt.Texts(), "聚焦一跳关系") || slices.Contains(h.tt.Texts(), "进入条目") {
		t.Fatal(h.modal.Peek(), h.tt.Texts())
	}
	h.key(ui.KeyEscape)
	if h.v.Selected != "mini" {
		t.Fatal(h.v)
	}
	h.tt.Key(ui.Cmd, ui.KeyD)
	h.settle()
	dup := h.v.Selected
	if dup == "mini" || h.field.entry(dup) == nil || h.field.entry(dup).Title != "Mini-KV · 副本" {
		t.Fatal(h.v)
	}
	h.tt.Key(ui.Cmd, ui.KeyBackspace)
	h.settle()
	if h.field.Bin[dup] == "" || h.field.Bin["mini"] != "" {
		t.Fatal(h.field.Bin)
	}
}

func TestInvalidReminderCannotCompleteTodo(t *testing.T) {
	h := setup(t)
	var id string
	for _, e := range h.field.Board.Entries {
		if e.Kind == "todo" && e.Status == "" {
			id = e.ID
			break
		}
	}
	if id == "" {
		t.Fatal("missing to-do fixture")
	}
	h.openRecordedFile(id)
	h.settle()
	h.btn("字段")
	h.btn("定位 status")
	h.tt.Type("done")
	h.btn("定位 due")
	h.tt.Type("2026-02-30")
	h.settle()
	h.btn("保存文件")
	if h.modal.Peek() != "file" || h.field.entry(id).Status != "" {
		t.Fatal(h.v)
	}
	h.btn("定位 due")
	h.tt.Type("2026-12-31")
	h.settle()
	h.btn("保存文件")
	if h.field.entry(id).Status != "done" || h.field.entry(id).Due != "2026-12-31" {
		t.Fatal(h.field.entry(id))
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.field.entry(id).Status != "" || h.field.entry(id).Due == "2026-12-31" {
		t.Fatal("expected a single edit")
	}
}

func TestStableSlotsDuringResizeAndEditing(t *testing.T) {
	h := setup(t)
	h.do("view", "week")
	before := slices.Clone(h.work.layout.slots)
	if len(before) < 6 || !slices.ContainsFunc(before, func(s slot) bool { return s.above }) {
		t.Fatal(before)
	}
	h.blocksCache[0].IDs = nil
	compact := h.arrange(b(60, 50, 1200, 452), 70, 10)
	if !slices.Equal(before, compact.slots) {
		t.Fatalf("moved while measuring %v -> %v", before, compact.slots)
	}
	narrow := h.arrange(b(0, 50, 370, 452), 24, 24)
	for _, s := range narrow.slots {
		if s.column != 0 || s.above {
			t.Fatal("narrow view cannot keep wide columns", narrow.slots)
		}
	}
	h.blocksCache[0], h.blocksCache[1] = h.blocksCache[1], h.blocksCache[0]
	if h.work.layout.keepsSlots(h.state, 3, false) {
		t.Fatal("explicit rearrangement must choose slots again")
	}
}

func TestWriterFindAcrossColumnsAndWraps(t *testing.T) {
	h := setup(t)
	h.field.entry("mini").Note = "左侧"
	h.field.entry("os").Note = "右侧🐾方向、新方向"
	h.field.entry("course").Note = "方向"
	h.openDesk([]string{"mini", "os", "course"})
	h.settle()
	w := h.writer
	w.find.Set("方向")
	for _, v := range []struct{ i, pos int }{{1, 3}, {1, 7}, {2, 0}, {1, 3}} {
		h.btn("下一处")
		d := w.docs[v.i]
		if w.focused != d || d.editor == nil {
			t.Fatal("incorrect sheet", v.i, w.active)
		}
		start, end := d.editor.TextSelection()
		if start != v.pos || end != v.pos+2 {
			t.Fatalf("got %d:%d want %v", start, end, v)
		}
	}
	h.formatText(w.focused, "**", "**")
	h.settle()
	if w.focused.text.Peek() != "右侧🐾**方向**、新方向" {
		t.Fatal(w.focused.text.Peek())
	}
	h.btn("保存全部")
	h.key(ui.KeyEscape)
	if h.field.entry("os").Note != "右侧🐾**方向**、新方向" {
		t.Fatal("wrong sheet saved")
	}
}
