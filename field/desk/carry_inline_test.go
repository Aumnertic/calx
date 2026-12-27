//go:build !js

package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCarryInlineTitleAndDraft(t *testing.T) {
	h := carryRig(t, "")
	h.btn("处理「Mini-KV」")
	h.btn("转为待办")
	if !h.tt.Focused("新待办名称") {
		t.Fatal(h.tt.Texts())
	}
	h.tt.Type("验证恢复后的写入顺序")
	h.settle()
	r := h.review
	e := r.carry.editor.Peek()
	if e.title.Peek() != "验证恢复后的写入顺序" || e.details.Peek() {
		t.Fatal("expected direct replacement of original title", e.title.Peek())
	}
	h.tt.Resize(355, 675)
	h.settle()
	h.btn("待办详情")
	h.btn("加入下周展望")
	if e.line.Peek() != e.title.Peek() {
		t.Fatal(e.line.Peek())
	}
	h.btn("展望内容")
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("继续写入测试")
	h.btn("新待办名称")
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("调整故障恢复测试")
	h.settle()
	h.shot("carry-inline-task-mobile")
	if e.line.Peek() != "继续写入测试" {
		t.Fatal("overwrote a custom outlook line")
	}
	h.tt.Key(ui.Cmd, ui.KeyEnter)
	h.settle()
	if len(h.field.Carry) != 0 || len(r.carry.pending) != 1 || !strings.Contains(r.drafts[1].text.Peek(), "- 继续写入测试") {
		t.Fatal("incorrect pending task", r.carry.pending)
	}
	h.btn("保存并退出")
	if len(h.field.Carry) != 1 || h.field.entry(h.field.Carry[0].TaskID).Title != "调整故障恢复测试" {
		t.Fatal(h.field.Carry)
	}
}
