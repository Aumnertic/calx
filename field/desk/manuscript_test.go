package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestManuscriptMaterial(t *testing.T) {
	h := canvasRig(t)
	h.field.entry("mini").Note = "第一段\r\n\r\n第二段"
	h.field.entry("mini").Title = "Mini #1 | [LSM]"
	h.field.entry("os").Note = "操作系统"
	before := h.field.clone()
	h.openManuscript([]string{"mini", "os", "mini", "not-there"})
	h.settle()
	h.tt.Type("学习记录")
	h.settle()
	if len(h.manuscript.parts) != 2 || h.manuscript.title.Peek() != "学习记录" {
		t.Fatal("missing starting material")
	}
	h.btn("摘引原文")
	h.shot("manuscript")
	h.btn("下移段落")
	h.btn("移除这段")
	h.btn("撤销提纲")
	h.btn("写一段")
	h.tt.Type("这两条线在这里相遇。")
	h.settle()
	h.btn("预览成稿")
	h.shot("manuscript-preview")
	h.btn("复制成稿")
	m := h.manuscript
	if !strings.Contains(h.tt.Clipboard(), "> 第二段") || !strings.Contains(h.tt.Clipboard(), "这两条线") {
		t.Fatal(h.tt.Clipboard())
	}
	if !h.hasDraft() {
		t.Fatal("discard guard missing")
	}
	h.key(ui.KeyEscape)
	h.btn("继续编辑")
	h.btn("存为想法")
	e := h.field.entry(h.v.ID)
	if e == nil || e.Title != "学习记录" || e.Kind != "idea" || !strings.Contains(e.Note, "这两条线") || *before.entry("mini") != *h.field.entry("mini") {
		t.Fatalf("new idea %+v", e)
	}
	if len(h.field.adjacent(e.ID)) != 2 || !slices.Equal(m.mentionIDs(), []string{"os", "mini"}) {
		t.Fatal("links", h.field.adjacent(e.ID))
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if syncFingerprint(h.field) != syncFingerprint(before) {
		t.Fatal("cannot undo")
	}
}

func TestManuscriptPickAndRepair(t *testing.T) {
	h := canvasRig(t)
	h.do("menu", "learn")
	h.do("compose", "learn")
	if h.modal.Peek() != "manuscript" || len(h.manuscript.parts) != 5 {
		t.Fatal("collection should be available as material")
	}
	h.btn("找材料")
	h.shot("manuscript-library")
	h.btn("查看材料 · record/mini")
	h.btn("摘引第 1 段")
	if len(h.manuscript.parts) != 6 {
		t.Fatal("missing excerpt")
	}
	if len(h.manuscript.mentionIDs()) != 5 {
		t.Fatal("repeated quote duplicated the reference")
	}
	h.tt.Resize(375, 610)
	h.settle()
	h.shot("manuscript-mobile")
	h.btn("找材料")
	h.btn("手记")
	h.shot("manuscript-journal")
	h.btn("查看材料 · journal/week/2026-12-28")
	h.btn("摘引第 2 段")
	h.btn("存为想法")
	if h.modal.Peek() != "manuscript" || h.manuscript.status.Peek() == "" {
		t.Fatal("blank title accepted")
	}
	h.manuscript.title.Set("新篇目")
	h.settle()
	h.btn("存为想法")
	if e := h.field.entry(h.v.ID); e == nil || !strings.Contains(e.Note, "书目标签") {
		t.Fatal(e)
	}
}

func TestManuscriptBoundaries(t *testing.T) {
	lines := "Intro\n\n```go\n\nvar s=true\n```\n\n尾声"
	if got := sourceParagraphs(lines); !slices.Equal(got, []string{"Intro", "```go\n\nvar s=true\n```", "尾声"}) {
		t.Fatal(got)
	}
	h := canvasRig(t)
	h.openManuscript([]string{"mini"})
	h.settle()
	h.manuscript.title.Set("新文稿")
	h.field.Bin = map[string]string{"mini": "2026-12-26"}
	if _, _, err := h.manuscript.candidate(time.Now()); err == nil {
		t.Fatal("lost material committed")
	}
	h.readErr = "stale"
	h.manuscript.save()
	if h.modal.Peek() != "manuscript" || h.manuscript.title.Peek() != "新文稿" {
		t.Fatal("draft lost after conflict")
	}
}
