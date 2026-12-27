//go:build !js

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWeeklyReviewGrouping(t *testing.T) {
	f := empty()
	f.Board.Entries = []Entry{
		{ID: "a", Kind: "track", Title: "存储", At: "2026-12-14", ReviewEvery: 6},
		{ID: "b", Kind: "goal", Title: "跑通一篇笔记", At: "2026-12-20"},
		{ID: "quiet", Kind: "track", Title: "英语", At: "2026-12-20", Review: "2026-12-25"},
		{ID: "paused", Kind: "track", Title: "暂停", At: "2026-10-01", Status: "paused"},
		{ID: "later", Kind: "track", Title: "后来的主线", At: "2027-01-10"},
		{ID: "first", Kind: "activity", Title: "读源码", At: "2026-12-21T10:00"},
		{ID: "last", Kind: "activity", Title: "整理周记", At: "2026-12-27T23:55"},
		{ID: "future", Kind: "activity", Title: "后一周", At: "2026-12-28"},
		{ID: "deleted", Kind: "activity", Title: "回收站", At: "2026-12-26"},
		{ID: "prev", Kind: "activity", Title: "前一周", At: "2026-12-20"},
		{ID: "task", Kind: "todo", Title: "上周的问题", At: "2026-12-18"},
		{ID: "done", Kind: "todo", Title: "已经处理", At: "2026-12-18", Status: "done"},
		{ID: "n", Kind: "event", Title: "跨年", At: "2027-01-01T12:00", Due: "2027-01-01"},
		{ID: "due", Kind: "todo", Title: "提交", At: "2026-12-25", Due: "2026-12-29"},
	}
	f.Board.Links = []Link{
		{From: "first", To: "a", Rel: "progress"},
		{From: "a", To: "first", Rel: "related"},
		{From: "first", To: "b", Rel: "progress"},
		{From: "last", To: "quiet", Rel: "progress", Proposed: true},
		{From: "deleted", To: "quiet", Rel: "progress"},
		{From: "future", To: "a", Rel: "progress"},
	}
	f.Bin = map[string]string{"deleted": "2026-12-26"}
	f.Board.Periods["week/2026-12-14"] = Journal{Outlook: "之前的目标", Reflection: "上周记下的问题"}
	now := parseDay("2026-12-27")
	m := collectReview(&f, now, now)
	if m.days != [7]int{1, 0, 0, 0, 0, 0, 1} || m.activities != 2 {
		t.Fatal("shared activities counted twice", m.days)
	}
	ids := func(source reviewSource) []string {
		var out []string
		for _, g := range m.sources[source] {
			for _, row := range g.rows {
				if row.id != "" {
					out = append(out, row.id)
				}
			}
		}
		return out
	}
	if !slices.Equal(ids(reviewActivity), []string{"first", "first", "last"}) || !slices.Equal(ids(reviewQuiet), []string{"quiet", "a"}) {
		t.Fatal(m.sources)
	}
	if got := ids(reviewCarry); !slices.Equal(got, []string{"b", "task"}) {
		t.Fatal("carried a finished or upcoming item", got)
	}
	if got := ids(reviewUpcoming); !slices.Equal(got, []string{"due", "n"}) {
		t.Fatal(got)
	}
	if len(m.visible(reviewActivity, &f, nil, "存储", 0)) != 1 || len(m.visible(reviewActivity, &f, nil, "存储", 1)) != 0 {
		t.Fatal("date filter")
	}
	if len(m.visible(reviewCarry, &f, nil, "上周记下", -1)) != 1 {
		t.Fatal("last week's reflection unavailable")
	}
	if len(m.groups(reviewTray, &f, []string{"deleted", "absent"})) != 0 {
		t.Fatal("included an archived item")
	}
}

func TestWeeklyReviewDesktop(t *testing.T) {
	h := setup(t)
	h.field.Tray = []string{"mini"}
	h.field.Board.Periods["week/2026-12-28"] = Journal{Outlook: "原有的展望", Reflection: "另一篇周报"}
	before := syncFingerprint(h.field)
	h.openReview()
	h.settle()
	if h.modal.Peek() != "review" || h.hasDraft() || !h.tt.Focused("本周周报") {
		t.Fatal(h.tt.Texts())
	}
	h.shot("review")
	h.tt.Type("这周的笔记")
	h.settle()
	title := h.field.entry("guard").Title
	h.btn("写入「" + title + "」")
	if h.review.drafts[0].text.Peek() != "这周的笔记\n- "+title {
		t.Fatal(h.review.drafts[0].text.Peek())
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.review.drafts[0].text.Peek() != "这周的笔记" {
		t.Fatal("could not undo single import", h.review.drafts[0].text.Peek())
	}
	h.btn("查看「" + title + "」")
	h.shot("review-expand")
	h.btn("写入周报「" + title + "」")
	h.btn("暂存「" + title + "」")
	h.btn("带到下周「" + title + "」")
	if !strings.Contains(h.review.drafts[1].text.Peek(), title) {
		t.Fatal("could not transfer to hidden editor")
	}
	h.btn("暂存")
	h.btn("带入全部暂存")
	if got := h.review.drafts[0].text.Peek(); strings.Count(got, title) != 1 || !strings.Contains(got, "Mini-KV") {
		t.Fatal("tray dedup", got)
	}
	h.btn("回看")
	h.shot("review-quiet")
	h.btn("下一步")
	h.shot("review-plan")
	h.btn("承接")
	h.shot("review-carry")
	h.btn("下一步")
	h.shot("review-read")
	if !h.hasDraft() || syncFingerprint(h.field) != before {
		t.Fatal("preview mutated workspace")
	}
	h.btn("完成回顾")
	if h.hasDraft() || h.modal.Peek() != "" || len(h.undo) != 1 || !slices.Contains(h.field.Tray, "guard") {
		t.Fatal("save", h.tt.Texts())
	}
	current := h.field.Board.Periods["week/2026-12-21"]
	next := h.field.Board.Periods["week/2026-12-28"]
	if current.Outlook == "" || !strings.Contains(current.Reflection, title) || next.Reflection != "另一篇周报" || next.Outlook != "原有的展望\n- "+title {
		t.Fatal(current, next)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if syncFingerprint(h.field) != before {
		t.Fatal("not one workspace edit")
	}
}

func TestWeeklyReviewMobile(t *testing.T) {
	h := canvasRig(t)
	h.tt.Resize(375, 705)
	h.settle()
	h.openReview()
	h.settle()
	h.shot("review-mobile")
	h.btn("周六 · 12 月 26 日")
	h.btn("显示整周")
	h.btn("编辑本周周报")
	h.tt.Type("这周有一个变化。")
	h.settle()
	h.shot("review-mobile-editor")
	h.btn("下一步")
	h.tt.Resize(320, 520)
	h.settle()
	h.shot("review-mobile-next")
	h.btn("写入「社区换书市集」")
	h.btn("编辑下周展望")
	h.tt.Key(ui.Cmd, ui.KeyDown)
	h.tt.Type(" 下次继续。")
	h.settle()
	h.btn("下一步")
	h.shot("review-mobile-read")
	h.btn("修改本周周报")
	h.tt.Key(ui.Cmd, ui.KeyDown)
	h.tt.Type(" 补上一条。")
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	if h.modal.Peek() != "" || h.field.Board.Periods["week/2026-12-21"].Reflection != "这周有一个变化。 补上一条。" {
		t.Fatal("mobile save", h.field.Board.Periods, h.tt.Texts())
	}
	plan := h.field.Board.Periods["week/2026-12-28"].Outlook
	if !strings.Contains(plan, "书目标签") || !strings.Contains(plan, "换书") || !strings.HasSuffix(plan, "下次继续。") {
		t.Fatal(plan)
	}
}

func TestWeeklyReviewEmptyAndBrowse(t *testing.T) {
	h := setup(t)
	h.field = empty()
	h.v.Week = parseDay("2027-01-04")
	h.openReview()
	h.settle()
	if h.review.data.week.key() != "week/2027-01-04" || h.hasDraft() {
		t.Fatal(h.review.data.week)
	}
	for _, name := range []string{"回看", "承接", "暂存", "下周", "下一步", "下一步", "完成回顾"} {
		h.btn(name)
	}
	if len(h.field.Board.Periods) != 0 || len(h.undo) > 0 || h.modal.Peek() != "" {
		t.Fatal("browsing created journal content")
	}
}

func TestWeeklyReviewRecovery(t *testing.T) {
	h := setup(t)
	h.openReview()
	h.settle()
	h.tt.Key(ui.Cmd, ui.KeyF)
	h.settle()
	h.tt.Type("Mini-KV")
	h.settle()
	if !h.tt.HasText("梳理 Freeze") || h.tt.HasText("跟进开放书目") {
		t.Fatal(h.tt.Texts())
	}
	h.btn("清空查找")
	h.btn("下一步")
	h.btn("下周展望")
	h.tt.Type("待核对")
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "discard" {
		t.Fatal("missing guard", h.tt.Texts())
	}
	h.btn("继续编辑")
	h.readErr = "另一个窗口已经改动工作区。"
	h.btn("保存并退出")
	if h.modal.Peek() != "review" || !h.hasDraft() || !h.tt.HasText(h.readErr) || len(h.undo) > 0 {
		t.Fatal("failure lost draft", h.tt.Texts())
	}
	h.btn("复制草稿")
	if !strings.Contains(h.tt.Clipboard(), "待核对") {
		t.Fatal("copy lost edits")
	}
	h.key(ui.KeyEscape)
	h.btn("放弃")
	if h.modal.Peek() != "" || strings.Contains(h.field.Board.Periods["week/2026-12-28"].Outlook, "待核对") {
		t.Fatal("guard changed workspace")
	}
}

func TestWeeklyReviewStaleStorage(t *testing.T) {
	syncTestHome(t)
	h := canvasRig(t)
	h.persist = true
	h.flush()
	initial := syncFingerprint(h.field)
	h.openReview()
	h.settle()
	h.tt.Type("这一周的发现")
	h.tt.Key(ui.Cmd, ui.KeyEnter)
	h.settle()
	if !h.tt.Focused("下周展望") {
		t.Fatal("stage jump did not focus the editor", h.tt.Texts())
	}
	h.tt.Key(ui.Cmd, ui.KeyDown)
	h.tt.Type("\n下周的问题")
	h.tt.Resize(360, 600)
	h.settle()
	if !h.tt.Focused("下周展望") {
		t.Fatal("resize replaced the editor")
	}
	newer := h.field.clone()
	newer.entry("mini").Title = "另一台设备的修改"
	if err := writeFile(mustJSON(t, newer)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		h.tt.Key(ui.Cmd, ui.KeyS)
		h.settle()
		if !h.hasDraft() || syncFingerprint(h.field) != initial || len(h.undo) != 0 || h.modal.Peek() != "review" {
			t.Fatal("stale save changed workspace")
		}
	}
	h.btn("复制草稿")
	h.settle()
	h.shot("review-recovery")
	if text := h.tt.Clipboard(); !strings.Contains(text, "这一周的发现") || !strings.Contains(text, "下周的问题") {
		t.Fatal(text)
	}
	bytes, err := loadFile()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := decode(bytes)
	if err != nil || syncFingerprint(saved) != syncFingerprint(newer) {
		t.Fatal("clobbered another editor", err)
	}
}
