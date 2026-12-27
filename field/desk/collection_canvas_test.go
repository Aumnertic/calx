package main

import (
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCollectionCanvasDirect(t *testing.T) {
	h := canvasRig(t)
	before := syncFingerprint(h.field)
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyN)
	h.settle()
	if !h.tt.Focused("集合名称") {
		t.Fatal("name did not take focus")
	}
	h.tt.Type("数据库与写作")
	h.btn("学习")
	h.shot("new-collection")
	c := h.collectionEdit
	if rows := c.results(); len(rows.matches) != 5 || rows.issue != "" {
		t.Fatal(rows)
	}
	h.btn("移出 OS101")
	if c.results().present["os"] {
		t.Fatal("exclusion not previewed")
	}
	h.btn("手动成员")
	h.tt.Type("Blog")
	h.btn("Blog")
	h.shot("new-collection-picked")
	if !c.results().present["blog"] {
		t.Fatal("manual addition not previewed")
	}
	h.btn("显示与位置")
	h.btn("摘要")
	h.btn("收藏")
	h.shot("new-collection-display")
	if before != syncFingerprint(h.field) {
		t.Fatal("live preview touched workspace")
	}
	h.btn("上一步")
	if h.draft.Star {
		t.Fatal("no local undo")
	}
	h.btn("下一步")
	if !h.draft.Star {
		t.Fatal("no local redo")
	}
	h.btn("保存集合")
	if h.v.Page != "collection" || len(h.undo) != 1 {
		t.Fatal("commit", h.v, h.modal.Peek())
	}
	got := h.field.collection(h.v.ID)
	if got == nil || !got.Star || !slices.Equal(h.field.run(got.Query, got.Sort, h.v.Week, h.today), []string{"mini", "course", "rust", "eng", "blog"}) {
		t.Fatal(got)
	}
	if writes := h.tt.OwnedWrites(); len(writes) > 0 {
		t.Fatal(writes)
	}
}

func TestCollectionBorrowAndWidths(t *testing.T) {
	h := canvasRig(t)
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyN)
	h.settle()
	h.tt.Type("试着看开源")
	h.btn("从现有集合开始")
	h.btn("沿用 开源与社区")
	h.btn("添加检索表达式")
	h.tt.Type("$title:开放书目")
	h.settle()
	if ids := h.collectionEdit.results().matches; len(ids) != 1 || ids[0] != "catalog" {
		t.Fatal(ids)
	}
	h.shot("new-collection-query")
	h.tt.Resize(390, 844)
	h.settle()
	h.shot("new-collection-mobile")
	h.tt.Resize(320, 480)
	h.settle()
	h.shot("new-collection-tiny")
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	c := h.field.collection(h.v.ID)
	if c == nil || c.Query.Expression != "$title:开放书目" || h.field.collection("community").Query.Expression != "" {
		t.Fatal(c)
	}
}

func TestCaptureKeyboardAndPointer(t *testing.T) {
	h := canvasRig(t)
	h.do("new", "")
	if h.modal.Peek() != "capture" || !h.tt.Focused("快速新建标题") {
		t.Fatal(h.modal.Peek())
	}
	h.tt.Compose("新", 1)
	h.tt.Type("新的写作方向")
	h.settle()
	h.shot("new-line")
	h.key(ui.KeyDown)
	h.key(ui.KeyEnter)
	if got := h.field.entry(h.v.Selected); got == nil || got.Title != "新的写作方向" || got.Kind != "todo" {
		t.Fatal(got)
	}
	h.key(ui.KeyEscape)
	h.tt.Key(ui.Cmd, ui.KeyN)
	h.tt.Type("/目标 写完第一章")
	h.settle()
	if h.capture.key.Peek() != "goal" || h.input.Peek() != "写完第一章" {
		t.Fatal(h.capture.key.Peek(), h.input.Peek())
	}
	h.key(ui.KeyTab)
	if h.modal.Peek() != "textEntry" || h.textEdit.base.Title != "写完第一章" {
		t.Fatal(h.modal.Peek())
	}
	h.tt.Type("写一段关于数据库的判断。")
	h.tt.Advance(2 * time.Second)
	h.shot("new-writing")
	h.btn("保存条目")
	got := h.field.Board.Entries[len(h.field.Board.Entries)-1]
	if got.Title != "写完第一章" || !strings.Contains(got.Note, "关于数据库") {
		t.Fatal(got)
	}
	h.tt.Advance(time.Second)
	h.do("new", "")
	h.tt.Type("开源观察")
	h.btn("新建集合")
	h.tt.Advance(time.Second)
	if h.modal.Peek() != "collection" || h.input.Peek() != "开源观察" {
		t.Fatal(h.modal.Peek())
	}
	h.key(ui.KeyEscape)
	h.btn("放弃")
	h.tt.Advance(time.Second)
	if h.modal.Peek() != "" {
		t.Fatal(h.modal.Peek())
	}
	if writes := h.tt.OwnedWrites(); len(writes) > 0 {
		t.Fatal(writes)
	}
}
func TestCaptureNarrow(t *testing.T) {
	h := canvasRig(t)
	h.tt.Resize(390, 844)
	h.settle()
	h.do("new", "")
	h.tt.Type("阅读一本书")
	h.btn("新建主线")
	h.shot("new-line-mobile")
	h.btn("学习")
	h.btn("保存条目")
	if got := h.field.entry(h.v.Selected); got == nil || got.Kind != "track" || got.Group != "study" {
		t.Fatal(got)
	}
}

func TestCollectionDragAndInspection(t *testing.T) {
	h := canvasRig(t)
	h.do("create", "")
	h.tt.Type("储存与索引")
	h.btn("学习")
	h.btn("预览 Mini-KV")
	h.shot("new-collection-detail")
	h.btn("始终保留 Mini-KV")
	h.btn("收起成员详情")
	from := calendarPoint(h, "预览 Rust")
	to := calendarPoint(h, "预览 Mini-KV")
	to.Y -= 6
	h.tt.Drag(from, to)
	h.settle()
	h.shot("new-collection-drag")
	c := h.collectionEdit
	if got := c.results().matches; len(got) != 5 || got[0] != "rust" {
		t.Fatal(got)
	}
	h.btn("保存集合")
	v := h.field.collection(h.v.ID)
	if got := h.field.run(v.Query, v.Sort, now, now); got[0] != "rust" || !slices.Contains(v.Query.Include, "mini") {
		t.Fatal(got)
	}
}
func TestCollectionFromSelection(t *testing.T) {
	h := canvasRig(t)
	h.work.picked = []string{"os", "mini", "rust"}
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyN)
	h.settle()
	h.tt.Type("自选学习顺序")
	h.shot("new-collection-selected")
	h.btn("保存集合")
	c := h.field.collection(h.v.ID)
	if c == nil || !slices.Equal(c.Query.Include, []string{"os", "mini", "rust"}) || c.Query.Kind != "manual" {
		t.Fatal(c)
	}
}
