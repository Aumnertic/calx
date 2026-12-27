//go:build !js

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDirectionInlineNewGoal(t *testing.T) {
	h := directionRig(t, "mini")
	d := h.directions
	original := syncFingerprint(h.field)
	h.btn("新建方向")
	if h.modal.Peek() != "directions" || !h.tt.Focused("方向名称") || d.form.Peek().details.Peek() {
		t.Fatal(h.tt.Texts())
	}
	h.tt.Type("给恢复流程补一个实验")
	h.btn("切换为目标")
	h.btn("新方向加入本周")
	if !h.tt.Focused("方向名称") {
		t.Fatal("changing kind stole input focus")
	}
	h.key(ui.KeyEnter)
	if !h.tt.Focused("说明") {
		t.Fatal("Enter should move into the note")
	}
	h.tt.Type("只比较已完成的写入。")
	h.settle()
	h.shot("directions-inline-goal")
	h.tt.Resize(390, 700)
	h.settle()
	h.shot("directions-inline-goal-mobile")
	if !h.tt.Focused("说明") {
		t.Fatal("lost caret on resize")
	}
	h.btn("展开方向详情")
	h.btn("下一步")
	h.tt.Type("整理实验记录")
	h.btn("截止日期")
	h.tt.Type("2026-02-30")
	h.btn("展开方向详情")
	h.btn("应用修改")
	if d.form.Peek() == nil || !d.form.Peek().details.Peek() || !h.tt.Focused("截止日期") || !h.tt.HasText("YYYY-MM-DD") {
		t.Fatal(h.tt.Texts())
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("2026-12-28")
	h.settle()
	h.shot("directions-inline-goal-details")
	h.tt.Key(ui.Cmd, ui.KeyEnter)
	h.settle()
	if d.at != 1 || d.form.Peek() != nil || syncFingerprint(h.field) != original {
		t.Fatal("wrong draft boundary", h.tt.Texts())
	}
	e := d.subject().entry
	if e.Kind != "goal" || e.Due != "2026-12-28" || e.Next != "整理实验记录" || e.Title != "给恢复流程补一个实验" || e.Note != "只比较已完成的写入。" || !d.subject().selected() {
		t.Fatal(e, d.field().Directions)
	}
	h.btn("撤销修改")
	if d.field().entry(e.ID) != nil || len(d.field().Directions) != 0 {
		t.Fatal("undo left a weekly assignment")
	}
	h.btn("重做修改")
	h.btn("保存方向")
	if h.field.entry(e.ID) == nil || !slices.Contains(h.field.Directions[weekKey(now)], e.ID) {
		t.Fatal(h.field.Directions)
	}
}
func TestDirectionInlineActivityTitleFirst(t *testing.T) {
	h := directionRig(t, "os")
	h.tt.Resize(320, 460)
	h.settle()
	h.btn("记录进展")
	d := h.directions
	f := d.form.Peek()
	if f == nil || !h.tt.Focused("记录标题") || f.details.Peek() {
		t.Fatal(h.tt.Texts())
	}
	h.tt.Type("完成地址空间实验")
	h.key(ui.KeyEnter)
	h.tt.Type("检查页表")
	h.settle()
	h.shot("directions-inline-activity-mobile")
	h.btn("展开方向详情")
	h.btn("日期")
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("2026-12-24")
	h.btn("时间")
	h.tt.Type("14:35")
	h.settle()
	h.shot("directions-inline-activity-time")
	h.btn("应用修改")
	e := d.field().Board.Entries[len(d.field().Board.Entries)-1]
	if e.Kind != "activity" || e.At != "2026-12-24T14:35" || e.Title != "完成地址空间实验" || e.Note != "检查页表" ||
		!slices.Contains(d.field().Board.Links, Link{From: e.ID, To: "os", Rel: "progress", By: "我"}) {
		t.Fatal(e, h.tt.Texts())
	}
	h.btn("记录进展")
	h.btn("切换为想法")
	h.tt.Type("页表缓存的边界情况")
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	last := h.field.Board.Entries[len(h.field.Board.Entries)-1]
	if last.Kind != "idea" || !slices.Contains(h.field.Board.Links, Link{From: last.ID, To: "os", Rel: "related", By: "我"}) {
		t.Fatal(last)
	}
}
func TestDirectionInlineLinkedCreation(t *testing.T) {
	h := directionRig(t, "storage")
	d := h.directions
	base := syncFingerprint(*d.field())
	h.btn("建立关联")
	if !h.tt.Focused("查找要关联的方向") {
		t.Fatal(h.tt.Texts())
	}
	h.tt.Type("验证多版本读取")
	h.key(ui.KeyEnter)
	if !h.tt.Focused("方向名称") || d.form.Peek().title.Peek() != "验证多版本读取" || d.form.Peek().kind.Peek() != "track" {
		t.Fatal(h.tt.Texts())
	}
	h.shot("directions-inline-create-link")
	h.key(ui.KeyEscape)
	if d.form.Peek() == nil || d.form.Peek().mode != "link" || d.form.Peek().query.Peek() != "验证多版本读取" {
		t.Fatal("return did not restore the search")
	}
	h.btn("新建并关联方向")
	h.btn("展开方向详情")
	h.btn("学习")
	h.btn("应用修改")
	c := d.subject()
	edge := Link{From: c.entry.ID, To: "storage", Rel: "supports", By: "我"}
	if !slices.Contains(d.field().Board.Links, edge) || c.entry.Group != "study" || d.at != 1 {
		t.Fatal(c.entry, d.at)
	}
	h.btn("撤销修改")
	if base != syncFingerprint(*d.field()) {
		t.Fatal("creating a linked direction should undo together")
	}
}
func TestDirectionInlineDependencyCycle(t *testing.T) {
	h := directionRig(t, "rust")
	h.btn("建立关联")
	h.btn("依赖")
	h.tt.Type("Mini-KV")
	h.key(ui.KeyEnter)
	d := h.directions
	f := d.form.Peek()
	if f == nil || !strings.Contains(f.error.Peek(), "循环") || d.at != 0 {
		t.Fatal("cycle accepted", h.tt.Texts())
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("OS101")
	h.btn("被依赖")
	h.settle()
	h.shot("directions-inline-inverse")
	if !h.tt.HasText("OS101   依赖   Rust") {
		t.Fatal(h.tt.Texts())
	}
	h.key(ui.KeyEnter)
	if !slices.Contains(d.field().Board.Links, Link{From: "os", To: "rust", Rel: "requires", By: "我"}) {
		t.Fatal(d.field().Board.Links)
	}
}
