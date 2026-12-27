package main

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func TestWritingUnicodeMarkup(t *testing.T) {
	if got := writingMatches("🐾Kelvin 与 Kelvin", "kelvin"); !slices.Equal(got, []writingMatch{{1, 7}, {10, 16}}) {
		t.Fatal(got)
	}
	if got := writingMatches("aaA", "AA"); !slices.Equal(got, []writingMatch{{0, 2}}) {
		t.Fatal(got)
	}
	if got := writingMatches("🐾", ""); len(got) > 0 {
		t.Fatal(got)
	}
	src := "## 数据库🐾\n\n**事务** 和 `WAL`\n\n```md\n# 示例标题\n```\n\n### 重放"
	spans, titles := writingMarkup(src)
	if len(titles) != 2 || titles[0].title != "数据库🐾" || titles[1].offset != utf8.RuneCountInString(strings.Split(src, "###")[0]) {
		t.Fatal(titles)
	}
	text := []rune(src)
	for _, r := range spans {
		if r.Start < 0 || r.Start >= r.End || r.End > len(text) {
			t.Fatal(r)
		}
	}
	if !slices.ContainsFunc(spans, func(r ui.TextRange) bool { return string(text[r.Start:r.End]) == "**事务**" }) {
		t.Fatal(spans)
	}
}

func TestWritingPickerAndHiddenDraft(t *testing.T) {
	h := setup(t)
	h.openDesk([]string{"mini", "os", "mini"})
	h.settle()
	w := h.writer
	h.tt.Type("不在源记录里")
	h.tt.Key(ui.Cmd, ui.KeyP)
	h.settle()
	if !h.tt.Focused("搜索文稿") {
		t.Fatal("picker did not take focus", w.panel.Peek())
	}
	h.tt.Type("LAB")
	h.settle()
	h.key(ui.KeyEnter)
	if len(w.docs) != 3 || w.focused.id != "course" || w.peer.id != "os" || w.docs[0].editor != nil {
		t.Fatal(w.docs, w.focused.id, w.peer.id)
	}
	if !h.tt.Focused("正文 · course") {
		t.Fatal("did not focus the selected sheet")
	}
	h.tt.Type("课程笔记")
	h.btn("切换文稿")
	h.tt.Type("不在源记录里")
	h.settle()
	h.key(ui.KeyEnter)
	if w.focused.id != "mini" || !strings.Contains(w.focused.text.Peek(), "不在源记录里") {
		t.Fatal("hidden draft missing")
	}
	h.btn("关闭文稿 · mini")
	h.key(ui.KeyEscape)
	if len(w.docs) != 3 || w.panel.Peek() != "" || !h.dirty {
		t.Fatal("cancelled close lost draft")
	}
	h.btn("关闭文稿 · mini")
	h.btn("放弃这篇")
	if len(w.docs) != 2 || !h.dirty {
		t.Fatal("closing a sheet lost its neighbor", w.docs)
	}
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	if !strings.Contains(h.field.entry("course").Note, "课程笔记") || strings.Contains(h.field.entry("mini").Note, "不在源记录里") || h.dirty {
		t.Fatal("wrong draft saved")
	}
}

func TestWritingTransactionAndExit(t *testing.T) {
	h := setup(t)
	h.openDesk([]string{"mini", "os"})
	h.settle()
	w := h.writer
	before := *h.field.entry("mini")
	h.tt.Type("未保存内容")
	w.docs[1].title.Set("   ")
	if h.saveDesk(false) || *h.field.entry("mini") != before || !h.dirty || len(h.undo) != 0 {
		t.Fatal("invalid title partially committed")
	}
	w.docs[1].title.Set("OS101 新标题")
	h.field.entry("os").Note = "其他修改"
	if h.saveDesk(false) || *h.field.entry("mini") != before || len(h.undo) != 0 {
		t.Fatal("stale document overwritten")
	}
	h.field.entry("os").Note = w.docs[1].originalText
	h.field.Bin = map[string]string{"os": "2026-12-23"}
	if h.saveDesk(false) || *h.field.entry("mini") != before || len(h.undo) != 0 {
		t.Fatal("archived document overwritten")
	}
	delete(h.field.Bin, "os")
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "discard" {
		t.Fatal(h.modal.Peek())
	}
	h.btn("继续编辑")
	h.btn("保存全部")
	if len(h.undo) != 1 || h.dirty || !strings.Contains(h.field.entry("mini").Note, "未保存内容") || h.field.entry("os").Title != "OS101 新标题" {
		t.Fatal("saved draft mismatch")
	}
	h.btn("保存全部")
	if len(h.undo) != 1 {
		t.Fatal("saved a new undo frame for a no-op")
	}
	h.key(ui.KeyEscape)
	h.tt.Key(ui.Cmd, ui.KeyZ)
	if *h.field.entry("mini") != before || h.field.entry("os").Title == "OS101 新标题" {
		t.Fatal("undo did not restore both entries")
	}
}

func TestWritingShortcutsAndNativeUndo(t *testing.T) {
	h := setup(t)
	h.field.entry("mini").Note = "🐾文本\n行二"
	h.openDesk([]string{"mini"})
	h.settle()
	d := h.writer.focused
	d.editor.SetTextSelection(1, 3)
	h.tt.Key(ui.Cmd, ui.KeyB)
	h.settle()
	if d.text.Peek() != "🐾**文本**\n行二" {
		t.Fatal(d.text.Peek())
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.dirty || d.text.Peek() != d.originalText {
		t.Fatal("native undo", d.text.Peek(), h.dirty, d.dirty())
	}
	d.editor.SetTextSelection(0, 6)
	h.btn("待办")
	if d.text.Peek() != "- [ ] 🐾文本\n- [ ] 行二" {
		t.Fatal(d.text.Peek())
	}
	h.btn("待办")
	if d.text.Peek() != d.originalText {
		t.Fatal("toggle off", d.text.Peek())
	}
	d.editor.SetTextSelection(6, 6)
	h.btn("列表")
	h.key(ui.KeyEnter)
	if d.text.Peek() != "🐾文本\n- 行二\n- " {
		t.Fatal(d.text.Peek())
	}
	h.key(ui.KeyEnter)
	if d.text.Peek() != "🐾文本\n- 行二\n" {
		t.Fatal("list did not terminate", d.text.Peek())
	}
}

func TestWritingFocusSearchAndOutline(t *testing.T) {
	h := setup(t)
	h.field.entry("mini").Note = "## 起点\n🐾寻找"
	h.field.entry("os").Note = "🐾🐾寻找\n## 另一个标题"
	h.openDesk([]string{"mini", "os"})
	h.settle()
	w := h.writer
	h.btn("专注")
	if !w.quiet || w.docs[1].editor != nil {
		t.Fatal("focus mode left a neighbor visible")
	}
	h.tt.Key(ui.Cmd, ui.KeyF)
	h.settle()
	h.tt.Type("寻找")
	h.settle()
	h.tt.Key(ui.Shift, ui.KeyEnter)
	h.settle()
	if w.focused.id != "os" || w.focused.editor == nil {
		t.Fatal("reverse search selected wrong sheet", w.find.Peek(), w.focused.id)
	}
	if i, j := w.focused.editor.TextSelection(); i != 2 || j != 4 {
		t.Fatal(i, j)
	}
	h.key(ui.KeyEscape)
	if w.find.Peek() != "" || !w.quiet {
		t.Fatal("search did not close first", w.find.Peek(), w.searching.Peek(), w.quiet, h.modal.Peek())
	}
	h.key(ui.KeyEscape)
	if w.quiet || w.docs[0].editor == nil || w.docs[1].editor == nil {
		t.Fatal("lost split during quiet mode")
	}
	h.btn("阅读预览 · os")
	if !w.focused.reading || w.focused.editor != nil || w.docs[0].editor == nil {
		t.Fatal("read mode affected both sides")
	}
	h.btn("文稿大纲")
	h.key(ui.KeyEnter)
	if w.focused.reading || w.focused.editor == nil {
		t.Fatal("outline did not return to source")
	}
	if i, j := w.focused.editor.TextSelection(); i != 5 || j != 5 {
		t.Fatal("wrong outline jump", i, j)
	}
}

func TestWritingAssociationsAndCandidates(t *testing.T) {
	h := setup(t)
	h.field.Board.Links = []Link{{From: "mini", To: "os", Rel: "related"}, {From: "mini", To: "course", Rel: "related", Proposed: true}, {From: "mini", To: "rust", Rel: "related"}}
	h.field.Bin = map[string]string{"rust": "2026-12-23"}
	h.openDesk([]string{"mini"})
	h.settle()
	w := h.writer
	if rows := h.writingCandidates("near", ""); len(rows) != 1 || rows[0].id != "os" || rows[0].reason != "关联" {
		t.Fatal(rows)
	}
	h.btn("关联文稿 · mini")
	h.btn("并排打开 · os")
	if !w.split || w.docs[w.active].id != "mini" || w.peer.id != "os" || w.focused != w.peer {
		t.Fatal(w)
	}
	h.tt.Type("并排修改")
	h.btn("分栏")
	if w.split || w.focused.id != "os" || w.docs[0].editor != nil {
		t.Fatal("wrong column kept")
	}
	h.btn("关闭文稿 · os")
	h.btn("保存全部并关闭")
	if h.dirty || len(w.docs) != 1 || !strings.Contains(h.field.entry("os").Note, "并排修改") {
		t.Fatal("not saved")
	}
}

func TestWritingLayout(t *testing.T) {
	h := setup(t)
	h.tt.Resize(1350, 860)
	h.field.entry("mini").Note = "MemTable 在内存中接住写入。要让一次写入在进程退出后仍然可见，需要先把它记在哪里？\n\n## 观察一次 flush\n\n- [x] 记录写入顺序\n- [ ] 对照 `flush` 前后的 SST 文件\n\n> 下一步，比较主动触发和容量触发的两条路径。"
	h.field.entry("os").Note = "文件系统如何在崩溃后恢复一致的状态？\n\n## 日志的边界\n\n先写入数据，再提交事务。**提交记录** 标记了哪些内容能在恢复时重放。\n\n|阶段|持久化对象|\n|---|---|\n|写入|日志块|\n|提交|提交记录|\n|回写|目标块|"
	h.openDesk([]string{"mini", "os", "course"})
	h.settle()
	check := func(label string, width, height float32) ui.Rect {
		t.Helper()
		rect, ok := h.tt.Find(label)
		if !ok || rect.X < 0 || rect.Y < 0 || rect.W <= 0 || rect.H <= 0 || rect.X+rect.W > width+1 || rect.Y+rect.H > height+1 {
			t.Fatalf("off screen %s at %v", label, rect)
		}
		return rect
	}
	screenshot := func(name string) {
		t.Helper()
		root := os.Getenv("AUMN_WRITING_SHOTS")
		if root == "" {
			return
		}
		if err := os.MkdirAll(root, 0755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(root, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, h.tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	left := check("正文 · mini", 1350, 860)
	right := check("正文 · os", 1350, 860)
	save := check("保存全部", 1350, 860)
	t.Log("left", left, "right", right, "save", save)
	if left.X+left.W > right.X || left.W < 450 || left.H < 430 {
		t.Fatal(left, right)
	}
	screenshot("write")
	h.btn("阅读预览 · os")
	screenshot("read")
	h.btn("切换文稿")
	screenshot("switch")
	h.key(ui.KeyEscape)
	h.btn("专注")
	screenshot("quiet")
	h.key(ui.KeyEscape)
	if err := h.tt.Focus("正文 · mini"); err != nil {
		t.Fatal(err)
	}
	h.settle()
	h.tt.Resize(375, 732)
	h.settle()
	check("保存全部", 375, 732)
	check("待办", 375, 732)
	check("正文 · mini", 375, 732)
	screenshot("narrow")
	h.btn("查找文稿")
	h.tt.Type("写入")
	h.settle()
	screenshot("narrow-find")
	h.key(ui.KeyEscape)
	h.tt.Resize(320, 480)
	h.settle()
	check("保存全部", 320, 480)
	check("待办", 320, 480)
	check("正文 · mini", 320, 480)
	h.tt.Resize(1350, 860)
	h.settle()
	check("预览 · os", 1350, 860)
}

func TestWritingPreservesUntouchedNewlinesAndHandsOff(t *testing.T) {
	h := setup(t)
	first := h.field.entry("mini")
	first.Note = "第一行\r\n第二行\r\n  第三行\n\r\n"
	second := h.field.entry("os")
	second.Progress = "一个进度\r\n另一个进度"
	second.Next = "\r\n下一步\r\n"
	second.Note = "无改动\r\n\r\n"
	untouched := *second
	original := *first
	h.openDesk([]string{"mini", "os"})
	h.settle()
	if err := h.tt.Focus("标题 · mini"); err != nil {
		t.Fatal(err)
	}
	h.tt.Type("更新标题")
	h.btn("保存并编辑条目")
	got := *h.field.entry("mini")
	if !strings.Contains(got.Title, "更新标题") {
		t.Fatal(got.Title)
	}
	original.Title = got.Title
	if got != original || *h.field.entry("os") != untouched {
		t.Fatal("untouched CRLF fields changed", original, got)
	}
	if h.modal.Peek() != "file" || h.sourceFile.key.ID != "mini" {
		t.Fatal("entry file did not open", h.modal.Peek())
	}
}

func TestWritingSelectionAndPreviewFocus(t *testing.T) {
	h := setup(t)
	h.field.entry("mini").Note = "方向和进展"
	h.openDesk([]string{"mini", "os"})
	h.settle()
	d := h.writer.focused
	d.editor.SetTextSelection(1, 3)
	h.btn("阅读预览 · os")
	h.tt.Type("不该落入左栏")
	if d.text.Peek() != "方向和进展" || h.dirty {
		t.Fatal("preview typed into other pane")
	}
	h.btn("编辑正文 · os")
	if !h.tt.Focused("正文 · os") {
		t.Fatal("editor was not restored")
	}
	h.btn("切换文稿")
	h.btn("打开文稿 · mini")
	if !h.tt.Focused("正文 · mini") || h.writer.focused != d {
		t.Fatal("picker did not route keyboard to selected column")
	}
	h.btn("阅读预览 · mini")
	h.btn("返回编辑")
	if i, j := d.editor.TextSelection(); i != 1 || j != 3 {
		t.Fatalf("selection lost %d..%d", i, j)
	}
}

func TestWritingSavedAndReopenedNeighbor(t *testing.T) {
	h := setup(t)
	h.openDesk([]string{"mini"})
	h.settle()
	h.btn("分栏")
	h.tt.Type("OS101")
	h.settle()
	h.key(ui.KeyEnter)
	if !h.writer.split || h.writer.focused.id != "os" || !h.tt.Focused("正文 · os") {
		t.Fatal("split picker target")
	}
	h.tt.Type("刚写的内容")
	h.tt.Key(ui.Cmd, ui.KeyW)
	h.settle()
	h.btn("保存全部并关闭")
	h.btn("切换文稿")
	h.tt.Type("刚写的内容")
	h.settle()
	h.tt.Key(ui.Shift, ui.KeyEnter)
	h.settle()
	if !h.writer.split || !h.tt.Focused("正文 · os") || !strings.Contains(h.writer.focused.text.Peek(), "刚写的内容") {
		t.Fatal("reopen failed")
	}
}

func TestWritingLookupKeepsRightColumnMounted(t *testing.T) {
	h := setup(t)
	h.openDesk([]string{"mini", "os", "course"})
	h.settle()
	if err := h.tt.Focus("正文 · os"); err != nil {
		t.Fatal(err)
	}
	h.tt.Type("比较和记录")
	h.settle()
	right := h.writer.focused
	originalEditor := right.editor
	h.btn("切换文稿")
	h.btn("并排打开 · course")
	w := h.writer
	if w.focused.id != "course" || w.peer != right || right.editor != originalEditor {
		t.Fatal("navigation remounted the reference column")
	}
	if err := h.tt.Focus("正文 · os"); err != nil {
		t.Fatal(err)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if right.text.Peek() != right.originalText {
		t.Fatal("lost undo after changing other pane")
	}
}

func TestWritingTinyLayoutAndReducedMotion(t *testing.T) {
	h := setup(t)
	h.field.Settings.Compact = true
	h.field.Settings.ReducedMotion = true
	h.field.Settings.HideCounts = true
	h.field.Settings.HideDate = true
	h.tt.Resize(328, 408)
	h.openDesk([]string{"mini", "os"})
	h.settle()
	h.tt.Type("草稿")
	h.btn("关闭文稿 · mini")
	for _, label := range []string{"放弃这篇", "取消关闭", "保存全部并关闭"} {
		r, ok := h.tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 329 || r.Y+r.H > 409 {
			t.Fatal(label, r)
		}
	}
	h.btn("取消关闭")
	h.btn("切换文稿")
	h.tt.Type("不存在的搜索词")
	h.settle()
	if !h.tt.HasText("没有匹配的文稿") {
		t.Fatal(h.tt.Texts())
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.tt.HasText("没有匹配的文稿") {
		t.Fatal("picker did not respond to undo")
	}
	h.tt.ClickAt(ui.Point{X: 2, Y: 3})
	h.settle()
	if h.writer.panel.Peek() != "" || !h.tt.Focused("正文 · mini") {
		t.Fatal("modal did not restore keyboard focus")
	}
	h.btn("保存全部")
	if !strings.Contains(h.field.entry("mini").Note, "草稿") {
		t.Fatal("narrow screen lost the draft")
	}
}

func TestWritingMarkupAfterEditingMultibyteParagraphs(t *testing.T) {
	var edit writingParser
	for _, src := range []string{
		"## 起点\n🐾\n\n**事务**\n\n# 日志",
		"## 起点\n🐾 写入\n\n**事务**\n\n# 日志",
		"## 起点\n🐾 写入\n\n**事务**\n\n# 日志\n\n`SST`",
		"",
		"## 其他\n\n> 引用\n",
	} {
		got, titles := edit.markup(src)
		want, outline := writingMarkup(src)
		if !slices.Equal(got, want) || !slices.Equal(titles, outline) {
			t.Fatalf("incremental parse diverged after %q", src)
		}
	}
}
