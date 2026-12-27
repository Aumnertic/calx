//go:build !js

package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDraftBoxProseCreationHandoffAndRestart(t *testing.T) {
	syncTestHome(t)
	h := draftTestWindow(t)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	h.startCapture("track")
	h.settle()
	h.tt.Type("新的存储实验")
	draftTestWait(h)
	first := draftTestRecords(t, 1)[0]
	if first.Draft.Mode != "capture" || first.Draft.Document.Title != "新的存储实验" {
		t.Fatal(first.Draft)
	}
	other := draftTestWindow(t)
	if err := other.recoverLocalDraft(first, false); err != nil {
		t.Fatal(err)
	}
	other.settle()
	noCreationForm(t, other)
	if !other.tt.Focused("文稿正文") || !other.hasDraft() {
		t.Fatal("prefilled capture should resume in the body")
	}
	h.key(ui.KeyTab)
	p := proseActive(t, h)
	h.tt.Type("以一条写请求为起点")
	h.btn("编辑详情")
	h.btn("编辑进度")
	h.tt.Type("第一阶段")
	h.key(ui.KeyEnter)
	h.btn("编辑详情")
	h.btn("编辑回看间隔")
	h.tt.Type("1x")
	h.btn("切换类型")
	h.btn("切换为想法")
	h.queueProseLink("mini", "part", true)
	h.work.createIn = "learn"
	h.settle()
	draftTestWait(h)
	if !h.checkpointForClose() {
		t.Fatal("cannot recover composition", h.draftBox.warning.Peek())
	}
	record := draftTestRecords(t, 1)[0]
	if first.ID != record.ID || record.Draft.Mode != "prose" || record.Draft.Document.Kind != "idea" || record.Draft.Composition.Values.Interval != "1x" || len(record.Draft.Composition.Links) != 1 {
		t.Fatal("lost dormant attributes", record.Draft, p.value())
	}
	fresh := draftTestWindow(t)
	if err := fresh.recoverLocalDraft(record, false); err != nil {
		t.Fatal(err)
	}
	fresh.settle()
	restored := proseActive(t, fresh)
	fresh.btn("切换类型")
	fresh.btn("切换为主线")
	if restored.value().Progress != "第一阶段" || restored.value().Title != "新的存储实验" || restored.value().Note != "以一条写请求为起点" || fresh.work.createIn != "learn" {
		t.Fatal("lost user text", restored.value())
	}
	fresh.btn("保存条目")
	if !fresh.tt.Focused("回看间隔") || !fresh.tt.HasText("3660") || len(fresh.undo) != 0 {
		t.Fatal("did not catch incomplete number", fresh.tt.Texts())
	}
	fresh.tt.Type("14")
	fresh.key(ui.KeyEnter)
	fresh.btn("模板文本")
	noCreationForm(t, fresh)
	fresh.btn("保存条目")
	entry := fresh.field.entry(fresh.work.lastWritten)
	if entry == nil || entry.ReviewEvery != 14 || entry.Kind != "track" || !slices.Contains(fresh.field.Board.Links, Link{From: "mini", To: entry.ID, Rel: "part", By: "我"}) {
		t.Fatal("save lost relation", entry)
	}
	if kept := draftTestRecords(t, 1)[0]; kept.ID != first.ID {
		t.Fatal("recovered document took over another window's file")
	}
}

func TestDraftBoxProseCreationKeepsRemovedLinkForReview(t *testing.T) {
	syncTestHome(t)
	h := draftTestWindow(t)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	h.writeNew("idea")
	h.queueProseLink("os", "related", false)
	h.settle()
	h.tt.Type("测试内存回收")
	draftTestWait(h)
	item := draftTestRecords(t, 1)[0]
	other := draftTestWindow(t)
	next := other.field.clone()
	next.Bin = map[string]string{"os": "2027-01-01T14:08"}
	if err := other.publishEdit(next); err != nil {
		t.Fatal(err)
	}
	if err := other.recoverLocalDraft(item, false); err != nil {
		t.Fatal(err)
	}
	other.settle()
	before := syncFingerprint(other.field)
	other.btn("保存条目")
	if !other.hasDraft() || !other.tt.HasText("关联的条目已移除") || before != syncFingerprint(other.field) {
		t.Fatal("stale link saved or body lost", other.tt.Texts())
	}
	other.btn("编辑详情")
	other.btn("移除关联 · os")
	other.btn("保存条目")
	if e := other.field.entry(other.work.lastWritten); e == nil || e.Title != "测试内存回收" || other.hasDraft() {
		t.Fatal("repair did not save document", e)
	}
}
