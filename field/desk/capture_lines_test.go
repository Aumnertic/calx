package main

import (
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"testing"
	"time"
)

const sampleLines = "/集合 下周的阅读与写作\n  /主线 数据库索引\n    - [ ] 整理 B+ 树笔记\n    /活动 画了一张页分裂草图\n    /日程 2027-01-06 13:30-17:00 分享会\n  /想法 给文章加上示意图"

func TestOutlinePasteAndUndo(t *testing.T) {
	h := canvasRig(t)
	before := syncFingerprint(h.field)
	h.do("new", "")
	h.tt.SetClipboard(sampleLines)
	h.tt.Key(ui.Cmd, ui.KeyV)
	h.settle()
	if h.modal.Peek() != "outline" || !h.tt.Focused("逐行写下条目") {
		t.Fatal("paste", h.modal.Peek(), h.input.Peek())
	}
	plan := h.outline.parse(&h.field)
	if plan.total != 5 || plan.collections != 1 || plan.links != 3 || plan.issues != 0 || syncFingerprint(h.field) != before || len(h.undo) != 0 {
		t.Fatal(plan)
	}
	h.shot("outline")
	h.btn("第 6 行类型")
	h.btn("改为目标")
	if !strings.Contains(h.outline.text.Peek(), "/目标 给文章加上示意图") {
		t.Fatal("cannot change type", h.outline.text.Peek())
	}
	h.btn("创建这些条目")
	if len(h.undo) != 1 || h.v.Page != "collection" || h.modal.Peek() != "" {
		t.Fatal(h.modal.Peek(), len(h.undo), h.v, h.outline.message.Peek())
	}
	group := h.field.collection(h.v.ID)
	if group == nil || group.Query.Kind != "manual" || len(group.Query.Include) != 5 {
		t.Fatal(group)
	}
	ids := group.Query.Include
	if h.field.entry(ids[4]).Kind != "goal" || h.field.entry(ids[3]).Title != "分享会" || h.field.Schedules[ids[3]].End != "2027-01-06T17:00" {
		t.Fatal(ids, h.field.Schedules)
	}
	if !slices.Equal(h.field.scheduleSubjects(ids[3]), ids[:1]) || h.field.last(ids[0]) == "" {
		t.Fatal(h.field.adjacent(ids[0]))
	}
	h.tt.Advance(time.Second)
	h.shot("outline-result")
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if syncFingerprint(h.field) != before {
		t.Fatal("batch undo did not restore the original workspace")
	}
	if writes := h.tt.OwnedWrites(); len(writes) != 0 {
		t.Fatal(writes)
	}
}
func TestOutlineConflictsAndReuse(t *testing.T) {
	h := canvasRig(t)
	h.executeQueryCommand("lines")
	h.settle()
	h.tt.Type("/集合 试读\n  /主线 Mini-KV\n    /活动 读了一页\n  /日程 2027-01-06 14:00-17:00 分享\n  /日程 2027-01-06 15:00-16:00 练习")
	h.settle()
	h.btn("第 2 行复用本地")
	h.btn("创建这些条目")
	if len(h.undo) != 0 || !h.outline.confirm.Peek() {
		t.Fatal(h.outline.message.Peek())
	}
	h.btn("创建这些条目")
	c := h.field.collection(h.v.ID)
	if c == nil || c.Query.Include[0] != "mini" || len(c.Query.Include) != 4 || h.field.last("mini") == "" {
		t.Fatal(c)
	}
}
func TestOutlineSingleDocument(t *testing.T) {
	h := setup(t)
	h.startCapture("idea")
	h.openOutline("周末的读书会\n\n第一段\n- 第二段\n")
	h.settle()
	h.tt.Resize(390, 844)
	h.settle()
	h.shot("outline-narrow")
	h.btn("保留为一篇")
	if h.modal.Peek() != "textEntry" || h.textEdit.prose.value().Note != "\n第一段\n- 第二段\n" {
		t.Fatal(h.modal.Peek())
	}
	h.btn("保存条目")
	if len(h.undo) != 1 {
		t.Fatal(len(h.undo))
	}
}
func TestOutlineInvalidNeverApplies(t *testing.T) {
	h := setup(t)
	h.startCapture("")
	for _, raw := range []string{"/集合 学习主线\n想法", "/集合 A\n   /集合 B", "/日程 2月30日 讲座\n后面的内容", "- [ ]"} {
		h.openOutline(raw)
		if _, err := h.outline.prepare(h.field, now); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
	h.openOutline("多行一\n多行二")
	h.field.entry("mini").Note = "另一份"
	if _, err := h.outline.prepare(h.field, now); err == nil {
		t.Fatal("accepted changed workspace")
	}
}
