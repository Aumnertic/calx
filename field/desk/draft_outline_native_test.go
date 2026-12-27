//go:build !js

package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDraftBoxOutlineChoicesAndRestart(t *testing.T) {
	h := draftCollectionWindow(t)
	h.startCapture("activity")
	h.linkedActivity = "course"
	h.work.createIn = "learn"
	h.when.Set("2026-12-24 15:45")
	h.v.Day = "2027-02-12"
	h.settle()
	h.tt.Type("复习课程")
	draftTestWait(h)
	first := draftTestRecords(t, 1)[0]
	h.tt.Key(ui.Cmd, ui.KeyA)
	text := "/主线 Mini-KV\n  /待办 整理 WAL 实验\n/日程 明天三点开会\n/活动 写完页分裂手记"
	h.tt.SetClipboard(text)
	h.tt.Key(ui.Cmd, ui.KeyV)
	h.settle()
	if h.modal.Peek() != "outline" {
		t.Fatal(h.modal.Peek())
	}
	h.btn("第 1 行复用本地")
	h.btn("第 3 行时间 2")
	h.outline.editor.SetTextSelection(1, 4)
	if !h.checkpointForClose() {
		t.Fatal(h.draftBox.warning.Peek())
	}
	record := draftTestRecords(t, 1)[0]
	p := record.Draft.Outline
	if record.ID != first.ID || record.Draft.markdown() != text || p == nil || p.Selected != "2027-02-12" || len(p.Choices) != 2 || p.Choices[0].Reuse.ID != "mini" || !strings.Contains(p.Choices[1].Time, "15:00") {
		t.Fatal("wrong outline", p)
	}
	before, _ := loadFile()
	other := draftTestWindow(t)
	other.today = parseDay("2027-01-05")
	other.openDraftBox()
	other.settle()
	other.btn("查看草稿 · " + record.ID)
	other.shot("draft-outline")
	other.btn("继续编辑")
	o := other.outline
	got := o.parse(&other.field)
	if o.needsDraftReview() || o.confirm.Peek() || o.activity != "course" || o.collection != "learn" || day(o.today) != "2026-12-26" || day(o.selected) != "2027-02-12" || !other.hasDraft() || got.issues != 0 || got.lines[0].kind != "reference" || got.lines[2].when.start.Format("2006-01-02 15:04") != "2026-12-27 15:00" {
		t.Fatal(o, got)
	}
	if x, y := o.editor.TextSelection(); x != 1 || y != 4 {
		t.Fatal("selection", x, y)
	}
	if after, _ := loadFile(); !bytes.Equal(before, after) || len(other.undo) != 0 {
		t.Fatal("recovery created entries")
	}
	other.btn("创建这些条目")
	if len(other.undo) != 1 || len(other.field.Board.Entries) != len(h.field.Board.Entries)+3 {
		t.Fatal("wrong publication", o.message.Peek())
	}
	added := other.field.Board.Entries[len(h.field.Board.Entries):]
	if !slices.Contains(other.field.Board.Links, Link{From: added[0].ID, To: "mini", Rel: "part", By: "我"}) ||
		!slices.Contains(other.field.activities("course"), added[2].ID) || added[2].At != "2026-12-24T15:45" ||
		!slices.Contains(other.field.collection("learn").Query.Include, added[1].ID) {
		t.Fatal("lost handoff", added)
	}
	if kept := draftTestRecords(t, 1)[0]; kept.ID != record.ID {
		t.Fatal("claimed previous session")
	}
}

func TestDraftBoxOutlineChangedIdentityRequiresReview(t *testing.T) {
	h := draftCollectionWindow(t)
	h.startCapture("activity")
	h.linkedActivity = "os"
	h.work.createIn = "learn"
	h.openOutline("/主线 Mini-KV\r\n  /待办 复习索引\r\n/活动 做完练习\r\n")
	h.settle()
	h.btn("第 1 行复用本地")
	draftTestWait(h)
	record := draftTestRecords(t, 1)[0]
	other := draftTestWindow(t)
	next := other.field.clone()
	next.Bin = map[string]string{"mini": "2027-01-01T12:00", "os": "2027-01-01T12:00"}
	next.Board.Entries = append(next.Board.Entries, Entry{ID: "different", Kind: "track", Title: "Mini-KV", At: "2027-01-01"})
	next.collection("learn").Title = "学习课件"
	if err := other.publishEdit(next); err != nil {
		t.Fatal(err)
	}
	if !record.Draft.conflict(&other.field) {
		t.Fatal("stale references trusted")
	}
	other.openDraftBox()
	other.settle()
	other.btn("查看草稿 · " + record.ID)
	other.btn("重新核对")
	other.tt.Resize(375, 720)
	other.settle()
	other.shot("draft-outline-recheck")
	o := other.outline
	if !o.needsDraftReview() || len(o.choices) != 0 || o.activity != "" || o.collection != "" || o.text.Peek() != record.Draft.Sheets[0].Text || len(o.recovery.issues) != 3 {
		t.Fatal(o)
	}
	before := syncFingerprint(other.field)
	other.tt.Key(ui.Cmd, ui.KeyS)
	other.settle()
	if other.modal.Peek() != "outline" || syncFingerprint(other.field) != before || !strings.Contains(o.message.Peek(), "核对") {
		t.Fatal("skipped review")
	}
	if !other.checkpointForClose() {
		t.Fatal("pending review not checkpointed")
	}
	rows := draftTestRecords(t, 2)
	recovered := slices.IndexFunc(rows, func(v storedDraft) bool { return v.ID != record.ID })
	if recovered < 0 || len(rows[recovered].Draft.Outline.Pending) != 3 {
		t.Fatal("approval leaked on restart")
	}
	third := draftTestWindow(t)
	if err := third.recoverLocalDraft(rows[recovered], false); err != nil {
		t.Fatal(err)
	}
	third.settle()
	if !third.outline.needsDraftReview() || len(third.undo) != 0 {
		t.Fatal("restart bypassed review")
	}
	other.btn("已核对变化")
	if other.modal.Peek() != "outline" || o.needsDraftReview() || syncFingerprint(other.field) != before {
		t.Fatal("review wrote the workspace")
	}
	other.btn("第 1 行复用本地")
	other.btn("创建这些条目")
	if other.modal.Peek() != "" || len(other.undo) != 2 || !slices.ContainsFunc(other.field.Board.Links, func(l Link) bool { return l.To == "different" && l.Rel == "part" }) {
		t.Fatal("reconfirmed target was not applied", o.message.Peek())
	}
}

func TestDraftBoxOutlineDiscardOrKeepAsDocument(t *testing.T) {
	h := draftCollectionWindow(t)
	h.startCapture("idea")
	h.openOutline("第一行标题\n\n# 第二行\n- [ ] 第三行")
	h.settle()
	draftTestWait(h)
	first := draftTestRecords(t, 1)[0]
	h.btn("保留为一篇")
	noCreationForm(t, h)
	draftTestWait(h)
	next := draftTestRecords(t, 1)[0]
	if first.ID != next.ID || next.Draft.Mode != "prose" || next.Draft.Document.Note != "\n# 第二行\n- [ ] 第三行" {
		t.Fatal(next.Draft)
	}
	h.btn("保存条目")
	draftTestRecords(t, 0)
	h.startCapture("idea")
	h.openOutline("保留草稿\n/目标 未完成的检查")
	h.settle()
	h.btn("关闭多行新建")
	h.btn("放弃")
	if discarded := draftTestRecords(t, 1)[0]; !discarded.Trashed || discarded.Draft.Mode != "outline" {
		t.Fatal("discarded wrong session", discarded)
	}
}
