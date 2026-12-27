//go:build !js

package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func draftCollectionWindow(t *testing.T) harness {
	t.Helper()
	syncTestHome(t)
	h := draftTestWindow(t)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestDraftBoxCollectionQuickHandoffUndoAndSave(t *testing.T) {
	h := draftCollectionWindow(t)
	h.do("new", "")
	h.tt.Type("近期值得回看的记录")
	draftTestWait(h)
	first := draftTestRecords(t, 1)[0]
	h.btn("新建集合")
	h.btn("学习")
	h.btn("移出 OS101")
	h.btn("手动成员")
	h.tt.Type("Blog")
	h.btn("Blog")
	h.btn("显示与位置")
	h.btn("本周")
	h.btn("收藏")
	h.btn("摘要")
	h.btn("下移 Mini-KV")
	expected := h.collectionEdit.snapshot()
	if h.modal.Peek() != "collection" || !h.hasDraft() || !h.checkpointForClose() {
		t.Fatal("did not protect unsaved collection", h.modal.Peek(), h.draftBox.warning.Peek())
	}
	before, _ := loadFile()
	saved := draftTestRecords(t, 1)[0]
	p := saved.Draft.Canvas
	if first.ID != saved.ID || saved.Draft.Mode != "collection" || !expected.equal(p.After.snapshot()) || p.Origin != "快速新建" || p.Section != "display" {
		t.Fatal("incorrect capture handoff", p)
	}
	if !slices.Contains(p.After.Definition.Query.Exclude, "os") || !slices.Contains(p.After.Definition.Query.Include, "blog") || len(p.After.Definition.Query.Order) < 2 {
		t.Fatal("member changes", p.After.Definition.Query)
	}
	other := draftTestWindow(t)
	other.openDraftBox()
	other.settle()
	other.btn("查看草稿 · " + saved.ID)
	other.shot("draft-collection")
	if !other.tt.HasText("按当前内容预览") || !other.tt.HasText("手动排序") {
		t.Fatal(other.tt.Texts())
	}
	other.btn("继续编辑")
	canvas := other.collectionEdit
	if other.modal.Peek() != "collection" || canvas.section.Peek() != "display" || !canvas.snapshot().equal(expected) || !other.hasDraft() || canvas.origin != "快速新建" {
		t.Fatal("did not restore collection", other.draftBox.status.Peek())
	}
	if raw, _ := loadFile(); !bytes.Equal(raw, before) || len(other.undo) != 0 {
		t.Fatal("recovery wrote workspace")
	}
	other.btn("上一步")
	if !canvas.snapshot().equal(p.Before.snapshot()) || other.hasDraft() {
		t.Fatal("local undo failed", canvas.snapshot())
	}
	other.btn("下一步")
	if !canvas.snapshot().equal(expected) || !other.hasDraft() {
		t.Fatal("local redo failed")
	}
	other.tt.Key(ui.Cmd, ui.KeyS)
	other.settle()
	row := other.field.collection(other.v.ID)
	if row == nil || !row.Star || row.Projection != "摘要" || other.field.card("week", row.ID) == nil || len(other.undo) != 1 {
		t.Fatal("wrong saved collection", other.v, other.formError.Peek(), row)
	}
	if got := other.field.run(row.Query, row.Sort, other.v.Week, other.today); !slices.Equal(got, expected.row.Query.Order) {
		t.Fatal("membership changed", got, expected.row.Query.Order)
	}
	if kept := draftTestRecords(t, 1)[0]; kept.ID != saved.ID {
		t.Fatal("recovery retired original")
	}
}

func TestDraftBoxCollectionSearchKeepsIncompleteExpression(t *testing.T) {
	h := draftCollectionWindow(t)
	h.search()
	h.settle()
	h.do("query.field", "")
	h.do("query.key", "in")
	h.tt.Type("学习")
	h.key(ui.KeyEnter)
	h.do("query.save", "")
	if h.modal.Peek() != "collection" || h.collectionEdit.origin != "当前搜索" || h.collectionEdit.expression.Peek() != "$in:@learn" {
		t.Fatal(h.v, h.modal.Peek())
	}
	h.tt.Type("学习素材")
	h.btn("检索表达式")
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("$in:@learn $title:")
	h.settle()
	draftTestWait(h)
	row := draftTestRecords(t, 1)[0]
	if row.Draft.summary() != "保存搜索" || !strings.Contains(row.Draft.markdown(), "$in:@learn $title:") {
		t.Fatal(row.Draft)
	}
	other := draftTestWindow(t)
	other.tt.Resize(370, 660)
	other.openDraftBox()
	other.settle()
	other.btn("查看草稿 · " + row.ID)
	other.shot("draft-saved-search")
	other.btn("继续编辑")
	if other.collectionEdit.origin != "当前搜索" || other.collectionEdit.expression.Peek() != "$in:@learn $title:" || !other.hasDraft() {
		t.Fatal("lost expression")
	}
	other.btn("保存集合")
	if other.modal.Peek() != "collection" || len(other.undo) > 0 || other.formError.Peek() == "" {
		t.Fatal("accepted malformed expression", other.formError.Peek())
	}
	toolbox, ok := other.tt.Find("集合规则")
	expression, shown := other.tt.Find("检索表达式")
	if !ok || !shown || expression.Y < toolbox.Y-1 || expression.Y+expression.H > toolbox.Y+toolbox.H+1 {
		t.Fatal("expression not visible without scrolling", toolbox, expression)
	}
	other.shot("draft-saved-search-edit")
	other.btn("检索表达式")
	other.tt.Key(ui.Cmd, ui.KeyA)
	other.tt.Type("$in:@learn $title:Mini")
	other.settle()
	other.btn("保存集合")
	saved := other.field.collection(other.v.ID)
	if saved == nil || saved.Query.Expression != "$in:@learn $title:Mini" || !saved.Star || !slices.Equal(other.field.run(saved.Query, saved.Sort, other.v.Week, other.today), []string{"mini"}) {
		t.Fatal(other.v, other.formError.Peek(), saved)
	}
}

func TestDraftBoxCollectionEditedElsewhereAndRemoved(t *testing.T) {
	h := draftCollectionWindow(t)
	h.do("open", "learn")
	h.tt.Key(ui.Cmd, ui.KeyR)
	h.settle()
	if h.modal.Peek() != "collection" || h.edited != "learn" || h.hasDraft() {
		t.Fatal("did not enter existing canvas", h.modal.Peek())
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("学习笔记")
	h.btn("移出 OS101")
	draftTestWait(h)
	row := draftTestRecords(t, 1)[0]
	if row.Draft.Subject != "learn" || row.Draft.conflict(&h.field) {
		t.Fatal("false conflict")
	}
	same := h.field.clone()
	same.entry("mini").Title = "新标题"
	if row.Draft.conflict(&same) {
		t.Fatal("member rename blocked recovery")
	}
	same.setCard("field", "learn", false)
	if !row.Draft.conflict(&same) {
		t.Fatal("placement conflict ignored")
	}
	gone := h.field.clone()
	gone.Collections = slices.DeleteFunc(gone.Collections, func(c Collection) bool { return c.ID == "learn" })
	if !row.Draft.conflict(&gone) {
		t.Fatal("source deletion ignored")
	}
	other := draftTestWindow(t)
	next := other.field.clone()
	next.collection("learn").Query.Scope = "recent"
	next.collection("ideas").Title = "学习笔记 · 草稿副本"
	if err := other.publishEdit(next); err != nil {
		t.Fatal(err)
	}
	h.btn("保存集合")
	if !h.hasDraft() || h.modal.Peek() != "collection" || h.formError.Peek() == "" {
		t.Fatal("stale save lost collection draft")
	}
	if err := other.recoverLocalDraft(row, false); err == nil {
		t.Fatal("stale source resumed directly")
	}
	other.openDraftBox()
	other.settle()
	other.btn("查看草稿 · " + row.ID)
	other.shot("draft-collection-conflict")
	other.btn("保留两版")
	if other.edited != "" || other.input.Peek() != "学习笔记 · 草稿副本 2" || other.draft.ID != "" || !other.hasDraft() {
		t.Fatal("copy reattached", other.input.Peek(), other.edited)
	}
	other.btn("保存集合")
	original := other.field.collection("learn")
	created := other.field.collection(other.v.ID)
	if created == nil || !slices.Contains(created.Query.Exclude, "os") || original.Query.Scope != "recent" || slices.Contains(original.Query.Exclude, "os") || created.ID == "learn" {
		t.Fatal("copy affected original", created, original)
	}
}

func TestDraftBoxCollectionDiscardAndRestoreSelection(t *testing.T) {
	h := draftCollectionWindow(t)
	h.work.picked = []string{"course", "mini", "os"}
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyN)
	h.settle()
	if h.modal.Peek() != "collection" || h.collectionEdit.section.Peek() != "display" {
		t.Fatal(h.modal.Peek())
	}
	h.tt.Type("从三条记录开始")
	h.btn("上移 Mini-KV")
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "discard" || !h.checkpointForClose() {
		t.Fatal("discard not protected")
	}
	h.btn("放弃")
	row := draftTestRecords(t, 1)[0]
	if !row.Trashed || !slices.Equal(row.Draft.Canvas.After.Definition.Query.Order, []string{"mini", "course", "os"}) || len(h.undo) != 0 {
		t.Fatal("discard", row)
	}
	h.openDraftBox()
	h.settle()
	h.btn("废稿")
	h.btn("查看草稿 · " + row.ID)
	h.btn("恢复草稿")
	h.btn("草稿")
	h.btn("查看草稿 · " + row.ID)
	h.btn("继续编辑")
	h.btn("保存集合")
	saved := h.field.collection(h.v.ID)
	if saved == nil || saved.Query.Kind != "manual" || !slices.Equal(saved.Query.Order, []string{"mini", "course", "os"}) {
		t.Fatal(saved)
	}
}

func TestDraftBoxCollectionSaveBeforeDebounce(t *testing.T) {
	h := draftCollectionWindow(t)
	h.do("new", "")
	h.tt.Type("一行进入集合")
	draftTestWait(h)
	draftTestRecords(t, 1)
	h.btn("新建集合")
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	draftTestRecords(t, 0)
	if c := h.field.collection(h.v.ID); c == nil || c.Title != "一行进入集合" {
		t.Fatal("didn't save")
	}
}
