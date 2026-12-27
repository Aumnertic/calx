//go:build !js

package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func carryRig(t *testing.T, id string) harness {
	t.Helper()
	h := setup(t)
	h.field.Board.Entries = append(h.field.Board.Entries, Entry{ID: "unlinked", Kind: "idea", Title: "待整理的想法", At: day(now)})
	h.field.Directions = map[string][]string{"week/2026-12-14": {"mini", "sketch", "join"}}
	h.openCarry(id)
	h.settle()
	if h.hasDraft() || h.modal.Peek() != "review" {
		t.Fatal(h.tt.Texts())
	}
	return h
}

func TestCarryMaterial(t *testing.T) {
	h := carryRig(t, "")
	ids := func(mode, filter string) []string {
		var out []string
		for _, group := range h.review.carryGroups(mode, filter) {
			for _, item := range group.rows {
				out = append(out, item.id)
			}
		}
		return out
	}
	if open := ids("open", ""); len(open) < 2 || open[0] != "mini" || open[1] != "join" || slices.Contains(open, "sketch") {
		t.Fatal(open)
	}
	if got := ids("due", ""); !slices.Contains(got, "guide") || !slices.Contains(got, "os") {
		t.Fatal("missed explicit or periodic reminder", got)
	}
	if got := ids("loose", ""); slices.Contains(got, "guard") || !slices.Contains(got, "unlinked") {
		t.Fatal("ignored a real relationship", got)
	}
	if got := ids("open", "Mini-KV"); !slices.Equal(got, []string{"mini"}) {
		t.Fatal(got)
	}
	h.shot("carry")
	h.btn("到期")
	h.shot("carry-due")
	h.btn("未关联")
	h.shot("carry-loose")
	h.btn("手记")
	if !h.tt.HasText("上周周报") {
		t.Fatal(h.tt.Texts())
	}
	h.btn("历史")
	h.btn("保存并退出")
	if len(h.undo) != 0 || len(h.field.Carry) != 0 {
		t.Fatal("visiting a suggestion created a decision")
	}
}

func TestCarryExplicitFollow(t *testing.T) {
	h := carryRig(t, "")
	before := syncFingerprint(h.field)
	key := "week/2026-12-28"
	original := h.field.Board.Periods[key]
	h.btn("处理「Mini-KV」")
	h.btn("继续跟进")
	h.btn("加入下周关注")
	h.btn("加入下周展望")
	h.btn("决定说明")
	h.tt.Type("下周有时间继续读")
	h.settle()
	h.shot("carry-follow")
	h.btn("应用决定")
	r := h.review
	if !h.hasDraft() || !strings.Contains(r.drafts[1].text.Peek(), "- Mini-KV") || syncFingerprint(h.field) != before {
		t.Fatal("pending", r.drafts[1].text.Peek(), r.carry.pending)
	}
	h.btn("处理「Mini-KV」")
	h.btn("撤销本次决定")
	if h.hasDraft() || r.drafts[1].text.Peek() != original.Outlook || len(r.carry.pending) != 0 {
		t.Fatal("pending undo", r.drafts[1].text.Peek())
	}
	h.btn("处理「Mini-KV」")
	h.btn("继续跟进")
	h.btn("加入下周关注")
	h.btn("加入下周展望")
	h.btn("应用决定")
	h.btn("校阅")
	h.shot("carry-summary")
	h.btn("完成回顾")
	if len(h.undo) != 1 || len(h.field.Carry) != 1 || h.field.Carry[0].Action != "follow" || !slices.Equal(h.field.Directions[key], []string{"mini"}) || !strings.Contains(h.field.Board.Periods[key].Outlook, "- Mini-KV") {
		t.Fatal("save", h.field.Carry, h.field.Directions)
	}
	if h.field.Board.Periods[key].Reflection != original.Reflection {
		t.Fatal("overwrote next week's reflection")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if syncFingerprint(h.field) != before {
		t.Fatal("whole-workspace undo did not revert all effects")
	}
}

func TestCarryReviewDateAndRelease(t *testing.T) {
	h := carryRig(t, "guide")
	original := *h.field.entry("guide")
	h.tt.Resize(355, 675)
	h.settle()
	h.btn("下周再看")
	h.btn("周二 12.29")
	h.shot("carry-mobile")
	h.btn("应用决定")
	h.btn("保存并退出")
	if *h.field.entry("guide") != original || h.field.carryReminders()["guide"] != "2026-12-29" {
		t.Fatal("changed the original reminder", h.field.entry("guide"), h.field.Carry)
	}
	m := collectReview(&h.field, now, now)
	if len(m.visible(reviewUpcoming, &h.field, nil, "承接回看", -1)) != 1 {
		t.Fatal("chosen date not in next week", m.sources[reviewUpcoming])
	}
	h.openCarry("guide")
	h.settle()
	h.shot("carry-history")
	h.btn("放下")
	h.btn("应用决定")
	h.btn("保存并退出")
	if h.field.carryCount("guide") != 2 || h.field.carryReminders()["guide"] != "" || *h.field.entry("guide") != original {
		t.Fatal("release changed source or left reminder")
	}
}

func TestCarryCreateTaskAndTrace(t *testing.T) {
	h := carryRig(t, "guard")
	original := *h.field.entry("guard")
	originalCount := len(h.field.Board.Entries)
	h.btn("转为待办")
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("整理交错测试")
	h.settle()
	h.shot("carry-task")
	h.btn("应用决定")
	h.btn("保存并退出")
	if len(h.field.Carry) != 1 || len(h.field.Board.Entries) != originalCount+1 || *h.field.entry("guard") != original {
		t.Fatal(h.field.Carry)
	}
	item := h.field.Carry[0]
	task := h.field.entry(item.TaskID)
	if task == nil || task.Title != "整理交错测试" || task.Kind != "todo" || task.Status != "" || task.Due != "" || h.field.carryCount(task.ID) != 1 {
		t.Fatal(task)
	}
	if _, err := time.Parse(time.RFC3339Nano, item.At); err != nil || item.At != task.At {
		t.Fatal(item)
	}
	if links := h.field.adjacent(task.ID); len(links) != 1 || links[0].ID != "guard" {
		t.Fatal("unlinked task", links)
	}
	h.openCarry("guard")
	h.settle()
	h.btn("查看关联待办")
	if h.v.ID != task.ID || h.modal.Peek() != "" {
		t.Fatal("could not follow task", h.v)
	}
	h.openCarry(task.ID)
	h.settle()
	h.btn("查看来源")
	if h.v.ID != "guard" {
		t.Fatal("could not return to source", h.v)
	}
	h.openCarry("guard")
	h.settle()
	h.btn("撤回决定 · " + item.ID)
	h.btn("应用决定")
	h.btn("保存并退出")
	if h.field.entry(task.ID) == nil || len(h.field.Carry) != 2 || h.field.Carry[1].Reverts != item.ID {
		t.Fatal("revocation removed a task", h.field.Carry)
	}
}

func TestCarryPreservesUserText(t *testing.T) {
	h := carryRig(t, "")
	r := h.review
	original := r.drafts[1].text.Peek()
	h.btn("处理「Mini-KV」")
	h.btn("继续跟进")
	h.btn("加入下周展望")
	h.btn("应用决定")
	h.btn("下一步")
	h.tt.Key(ui.Cmd, ui.KeyDown)
	h.tt.Type("，我的补充")
	h.settle()
	h.btn("承接")
	h.btn("处理「Mini-KV」")
	h.btn("撤销本次决定")
	if text := r.drafts[1].text.Peek(); !strings.Contains(text, "我的补充") || !strings.Contains(text, original) {
		t.Fatal("undo clobbered edits", text)
	}
}

func TestCarryInvalidRestoreAndConflict(t *testing.T) {
	syncTestHome(t)
	h := carryRig(t, "mini")
	h.persist = true
	h.flush()
	h.btn("继续跟进")
	h.btn("应用决定")
	invalid := h.review.carryDraft()
	invalid[0].Week = "week/2026-12-28"
	if err := validateCarryDraft(&h.field, h.review.data.week.key(), invalid); err == nil {
		t.Fatal("admitted decision from a different week")
	}
	other := h.field.clone()
	other.entry("mini").Next = "另一个窗口修改了下一步"
	if err := writeFile(mustJSON(t, other)); err != nil {
		t.Fatal(err)
	}
	h.btn("保存并退出")
	if h.modal.Peek() != "review" || !h.hasDraft() || len(h.field.Carry) > 0 || len(h.undo) > 0 {
		t.Fatal("failed save lost draft")
	}
	h.btn("复制草稿")
	if !strings.Contains(h.tt.Clipboard(), "继续跟进") {
		t.Fatal(h.tt.Clipboard())
	}
	b, err := loadFile()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := decode(b)
	if err != nil || syncFingerprint(saved) != syncFingerprint(other) {
		t.Fatal("clobbered newer writer", err)
	}
}

func TestCarryExactOutlookUndo(t *testing.T) {
	for _, original := range []string{"", "新的一周", "段落\n", "空行\r\n\r\n", "- Mini-KV\n"} {
		t.Run(strings.ReplaceAll(original, "\n", "/"), func(t *testing.T) {
			h := setup(t)
			h.field.Board.Periods["week/2026-12-28"] = Journal{Outlook: original}
			h.openCarry("mini")
			h.settle()
			h.btn("继续跟进")
			h.btn("加入下周展望")
			h.btn("应用决定")
			if err := h.review.setCarry(CarryDecision{EntryID: "mini"}); err != nil {
				t.Fatal(err)
			}
			h.settle()
			if after := h.review.drafts[reviewPlan].text.Peek(); after != original || h.hasDraft() {
				t.Fatalf("%q changed to %q", original, after)
			}
		})
	}
}
