package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func relationRig(t *testing.T, id string) harness {
	t.Helper()
	h := setup(t)
	h.enter(id)
	h.settle()
	h.key(ui.KeyL)
	if h.relation == nil || h.relation.source != id || h.modal.Peek() != "" || !h.tt.Focused("查找关联条目") {
		t.Fatal("did not attach the native input to the canvas", h.v, h.tt.Texts())
	}
	return h
}
func TestRelationBranchKeyboard(t *testing.T) {
	h := relationRig(t, "rust")
	h.shot("relation-branch")
	original := syncFingerprint(h.field)
	before := h.v
	h.tt.Type("$type:track Mini-KV")
	h.settle()
	p := h.relation
	if c, ok := p.current(); !ok || c.id != "mini" {
		t.Fatal("filtered selection", p.rows)
	}
	h.do("relation.verb", "requires")
	h.shot("relation-cycle")
	if !strings.Contains(p.problem, "循环") {
		t.Fatal(p.problem)
	}
	h.key(ui.KeyEnter)
	if h.relation == nil || syncFingerprint(h.field) != original {
		t.Fatal("cyclic edge was applied")
	}
	h.tt.Key(ui.Shift, ui.KeyEnter)
	h.settle()
	if !p.reverse || !strings.Contains(p.problem, "已建立") {
		t.Fatal(p.reverse, p.problem)
	}
	h.key(ui.KeyTab)
	if p.verb != "supports" || p.problem != "" {
		t.Fatal(p.verb, p.problem)
	}
	h.shot("relation-reverse")
	h.key(ui.KeyEnter)
	if h.relation != nil || h.v != before || !slices.Contains(h.field.Board.Links, Link{From: "mini", To: "rust", Rel: "supports", By: "我"}) {
		t.Fatal(h.field.Board.Links, h.v)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if syncFingerprint(h.field) != original {
		t.Fatal("undo did not restore previous graph")
	}
}
func TestRelationBranchMouseAndSuggestion(t *testing.T) {
	h := setup(t)
	h.enter("sensitivity")
	h.settle()
	h.do("proposal", "rust")
	p := h.relation
	if p == nil || p.mode != relationSuggestions || h.modal.Peek() != "" {
		t.Fatal("proposal opened a modal")
	}
	h.shot("relation-suggestion")
	c, ok := p.current()
	if !ok || c.id != "rust" || c.original.By == "" || !strings.Contains(c.context, c.original.By) {
		t.Fatal(c)
	}
	prior := syncFingerprint(h.field)
	h.do("relation.remove", "")
	if slices.Contains(h.field.Board.Links, c.original) {
		t.Fatal("proposal was not ignored")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if syncFingerprint(h.field) != prior {
		t.Fatal("proposal did not restore")
	}
	h.do("proposal", "rust")
	h.do("relation.confirm", "")
	accepted := c.original
	accepted.Proposed = false
	if !slices.Contains(h.field.Board.Links, accepted) {
		t.Fatal("source not retained", h.field.Board.Links)
	}
	h.do("link", "sensitivity")
	h.do("relation.mode", relationLinked)
	h.tt.Type("$title:Rust")
	h.settle()
	h.shot("relation-accepted")
	old, ok := h.relation.current()
	if !ok || old.original != accepted {
		t.Fatal(old)
	}
	h.do("relation.verb", "part")
	h.do("relation.flip", "")
	v := h.relation.edge(old)
	h.do("relation.confirm", "")
	if !slices.Contains(h.field.Board.Links, v) || slices.Contains(h.field.Board.Links, accepted) {
		t.Fatal("edit duplicated relation", h.field.Board.Links)
	}
	h.key(ui.KeyL)
	h.do("relation.mode", relationLinked)
	h.tt.Type("$title:Rust")
	h.settle()
	h.do("relation.remove", "")
	if !h.relation.armed || !slices.Contains(h.field.Board.Links, v) {
		t.Fatal("deleted without a second action")
	}
	h.key(ui.KeyEscape)
	if h.relation == nil || h.relation.armed {
		t.Fatal("escape should disarm removal")
	}
	h.do("relation.remove", "")
	h.do("relation.remove", "")
	if slices.Contains(h.field.Board.Links, v) || h.relation != nil {
		t.Fatal("wrong relation removed")
	}
}
func TestRelationBranchCompactAndContext(t *testing.T) {
	h := setup(t)
	h.enter("mini")
	h.settle()
	h.preview("mini")
	h.settle()
	before := h.v
	history := slices.Clone(h.history)
	h.do("link", "mini")
	if h.relation == nil || h.v != before {
		t.Fatal(h.v)
	}
	p := h.relation
	for _, size := range [][2]float32{{850, 620}, {390, 844}, {320, 440}, {744, 390}, {713, 752}, {712, 620}, {1310, 820}} {
		h.tt.Resize(size[0], size[1])
		h.settle()
		if !h.tt.Focused("查找关联条目") {
			t.Fatal("focus lost on resize")
		}
		for _, hit := range h.hits {
			b := hit.rect
			if b.X < 0 || b.Y < 0 || b.X+b.W > size[0]+1 || b.Y+b.H > size[1]+1 || b.H < 1 || b.W < 1 {
				t.Fatalf("outside %v: %+v", size, hit)
			}
		}
		if size[0] == 390 || size[0] == 320 || size[0] == 744 {
			h.shot(fmt.Sprintf("relation-%d", int(size[0])))
		}
	}
	h.key(ui.KeyPageDown)
	if p.index < p.visible || p.first == 0 {
		t.Fatal(p.index, p.first, p.visible)
	}
	h.key(ui.KeyEscape)
	if h.relation != nil || h.v != before || !slices.Equal(h.history, history) || h.pane.W == 0 {
		t.Fatal("origin view or preview disappeared", h.v)
	}
}
func TestRelationBranchCreateTogether(t *testing.T) {
	h := relationRig(t, "mini")
	before := syncFingerprint(h.field)
	h.tt.Type("$type:idea 存储引擎读书札记")
	h.settle()
	h.do("relation.verb", "inspired")
	h.do("relation.flip", "")
	if len(h.relation.rows) != 0 {
		t.Fatal(h.relation.rows)
	}
	h.shot("relation-new")
	h.key(ui.KeyEnter)
	if h.modal.Peek() != "textEntry" || h.relation != nil || h.textEdit == nil || h.textEdit.prose == nil || h.textEdit.prose.value().Title != "存储引擎读书札记" {
		t.Fatal(h.modal.Peek(), h.tt.Texts())
	}
	h.shot("relation-write")
	if syncFingerprint(h.field) != before {
		t.Fatal("created entry before explicit save")
	}
	h.btn("保存条目")
	var id string
	for _, e := range h.field.Board.Entries {
		if e.Title == "存储引擎读书札记" {
			id = e.ID
		}
	}
	if id == "" || !slices.Contains(h.field.Board.Links, Link{From: id, To: "mini", Rel: "inspired", By: "我"}) {
		t.Fatal(h.field.Board.Links, h.tt.Texts())
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if syncFingerprint(h.field) != before {
		t.Fatal("new entry and edge were not one transaction")
	}
}
func TestRelationStaleAndHidden(t *testing.T) {
	h := relationRig(t, "mini")
	h.field.Bin = map[string]string{"rust": "2026-12-26"}
	p := h.relation
	p.indexEdges()
	p.loadRows("")
	for _, c := range p.rows {
		if c.id == "mini" || c.id == "rust" {
			t.Fatal("invalid candidate", c)
		}
	}
	h.do("relation.mode", relationLinked)
	c, ok := p.current()
	if !ok {
		t.Fatal("expected other links")
	}
	h.field.Board.Links[c.slot].By = "changed elsewhere"
	before := syncFingerprint(h.field)
	h.do("relation.remove", "")
	h.do("relation.remove", "")
	if !strings.Contains(p.saveError, "更新") || h.relation == nil || syncFingerprint(h.field) != before {
		t.Fatal("removed another edge", p.saveError)
	}
}
