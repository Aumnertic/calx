package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestWikiInlineInputAndKeyboard(t *testing.T) {
	h := setup(t)
	h.field = *wikiFixture()
	h.field.entry("source").Note = "🐾 "
	h.writeEntry("source")
	h.settle()
	d := h.textEdit.prose.sheet
	h.tt.Type("[[mini-")
	h.settle()
	h.shot("wiki-inline")
	if !h.tt.Focused("文稿正文") || !h.tt.HasText("内链候选") {
		t.Fatal("lost editor or no suggestion", h.tt.Texts())
	}
	h.key(ui.KeyEnter)
	if d.text.Peek() != "🐾 [[LSM|Mini-KV]]" {
		t.Fatal(d.text.Peek())
	}
	h.tt.Type(" 和 [[数据库#日")
	h.settle()
	h.key(ui.KeyTab)
	if d.text.Peek() != "🐾 [[LSM|Mini-KV]] 和 [[数据库#日志]]" {
		t.Fatal(d.text.Peek())
	}
	h.tt.Key(ui.Cmd, ui.KeyEnter)
	h.settle()
	if !h.tt.HasText("引用预览") || !h.tt.HasText("数据库") {
		t.Fatal("keyboard lookup failed", h.tt.Texts())
	}
	h.shot("wiki-keyboard")
	h.key(ui.KeyEscape)
	if !h.tt.Focused("文稿正文") || !h.hasDraft() {
		t.Fatal("did not restore draft")
	}
	h.tt.Type(" [[")
	h.settle()
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "textEntry" || h.tt.HasText("内链候选") {
		t.Fatal("escape did not dismiss candidates first")
	}
}

func TestWikiLiteralCodeAndPicker(t *testing.T) {
	h := setup(t)
	h.field = *wikiFixture()
	h.field.entry("source").Note = "示例：\n\n```\n"
	h.writeEntry("source")
	h.settle()
	h.tt.Type("[[数据")
	h.settle()
	if h.tt.HasText("内链候选") {
		t.Fatal("completion inside a fence")
	}
	h.tt.Type("]]\n```\n\n我的课程")
	h.settle()
	d := h.textEdit.prose.sheet
	n := len([]rune(d.text.Peek()))
	d.editor.SetTextSelection(n-4, n)
	h.tt.Key(ui.Cmd, ui.KeyK)
	h.settle()
	if !h.tt.Focused("搜索内链") {
		t.Fatal("manual picker did not open", h.tt.Texts())
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("数据库")
	h.settle()
	h.key(ui.KeyEnter)
	if !strings.HasSuffix(d.text.Peek(), "[[数据库|我的课程]]") {
		t.Fatal(d.text.Peek())
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if !strings.HasSuffix(d.text.Peek(), "我的课程") {
		t.Fatal("undo lost original text", d.text.Peek())
	}
}

func TestWikiBrokenLinksBacklinksAndMultiSelect(t *testing.T) {
	h := setup(t)
	h.field = *wikiFixture()
	original := h.field.entry("source").Note
	h.writeEntry("source")
	h.settle()
	d := h.textEdit.prose.sheet
	h.btn("内链")
	h.shot("wiki-index")
	h.btn("反向链接")
	if !h.tt.HasText("数据库") || h.tt.HasText("失效") {
		t.Fatal("invalid backlink", h.tt.Texts())
	}
	h.shot("wiki-incoming")
	h.btn("待修复")
	h.shot("wiki-missing")
	h.btn("修复引用 · 重复")
	h.shot("wiki-ambiguous")
	h.btn("选择内链 · dup/2")
	if !strings.Contains(d.text.Peek(), "[[id:dup/2|重复]]") || h.field.entry("source").Note != original {
		t.Fatal("ambiguous link auto-committed", d.text.Peek())
	}
	h.btn("内链")
	h.btn("修复引用 · 失效")
	h.tt.Type("重放")
	h.settle()
	h.key(ui.KeyEnter)
	if !strings.Contains(d.text.Peek(), "[[重放]]") {
		t.Fatal("repair failed", d.text.Peek())
	}
	h.btn("内链")
	h.btn("选择文稿 · lsm")
	h.btn("选择文稿 · db")
	h.btn("建立关联")
	h.shot("wiki-confirm")
	if len(h.field.Board.Links) != 0 {
		t.Fatal("created relationships before confirmation")
	}
	h.btn("确认建立关联")
	if len(h.field.Board.Links) != 2 || len(h.undo) != 1 || h.field.entry("source").Note != original || !h.hasDraft() {
		t.Fatal("wrong commit scope", h.field.Board.Links)
	}
	h.btn("实体关联")
	if !h.tt.HasText("数据库") {
		t.Fatal(h.tt.Texts())
	}
	h.btn("关闭内链")
	h.btn("保存条目")
	if len(h.undo) != 2 || h.field.entry("source").Note != d.text.Peek() {
		t.Fatal("draft missing after link commit")
	}
}

func TestWikiReadClickAndComparison(t *testing.T) {
	h := setup(t)
	h.field = *wikiFixture()
	h.field.entry("source").Note = "[[LSM|阅读存储引擎]]"
	h.writeEntry("source")
	h.settle()
	h.tt.Type(" 还需复习事务")
	h.settle()
	h.btn("阅读预览")
	h.shot("wiki-read")
	r, ok := h.tt.Find("阅读文稿")
	if !ok {
		t.Fatal(h.tt.Texts())
	}
	h.tt.ClickAt(ui.Point{X: r.X + 34, Y: r.Y + 80})
	h.settle()
	if !h.tt.HasText("引用预览") {
		t.Fatal("click did not open the rendered link", h.tt.Texts(), r)
	}
	h.shot("wiki-popover")
	h.btn("保存并对照")
	if h.modal.Peek() != "desk" || !h.writer.split || h.writer.focused.id != "lsm" || !strings.Contains(h.field.entry("source").Note, "还需复习事务") {
		t.Fatal(h.modal.Peek(), h.field.entry("source"))
	}
}

func TestWikiDeskUsesLiveDraftsAndKeepsChanges(t *testing.T) {
	h := setup(t)
	h.field = *wikiFixture()
	h.openDesk([]string{"source", "db"})
	h.settle()
	h.tt.Type("草稿 [[重放]]")
	h.settle()
	h.btn("内链 · source")
	h.btn("查看引用 · other")
	h.btn("打开文稿")
	if h.writer.focused.id != "other" || len(h.writer.docs) != 3 || !h.dirty {
		t.Fatal("lost active draft or new peer")
	}
	h.btn("内链 · other")
	h.btn("反向链接")
	if !h.tt.HasText("阅读提纲") {
		t.Fatal("backlinks ignored open unsaved draft", h.tt.Texts())
	}
	h.btn("关闭内链")
	h.btn("保存全部")
	if !strings.Contains(h.field.entry("source").Note, "草稿 [[重放]]") {
		t.Fatal("desk dropped draft")
	}
}

func TestWikiNarrowView(t *testing.T) {
	h := setup(t)
	h.field = *wikiFixture()
	h.tt.Resize(320, 466)
	h.writeEntry("source")
	h.settle()
	h.btn("内链")
	h.shot("wiki-small")
	h.btn("待修复")
	h.btn("修复引用 · 重复")
	h.shot("wiki-small-repair")
	h.btn("选择内链 · dup/1")
	h.tt.Advance(2200 * time.Millisecond)
	h.settle()
	h.btn("内链")
	h.btn("选择文稿 · db")
	h.btn("建立关联")
	h.shot("wiki-small-confirm")
	h.btn("确认建立关联")
	h.key(ui.KeyEscape)
	h.btn("保存条目")
	if !strings.Contains(h.field.entry("source").Note, "id:dup/1") || len(h.field.Board.Links) != 1 {
		t.Fatal("narrow-screen repair did not persist")
	}
}

func TestWikiModifierClickAndCompletionPosition(t *testing.T) {
	h := setup(t)
	h.field = *wikiFixture()
	h.field.entry("source").Note = "[[LSM]]"
	h.writeEntry("source")
	h.settle()
	r, _ := h.tt.Find("文稿正文")
	p := ui.Point{X: r.X + 25, Y: r.Y + 17}
	h.tt.Press(p, ui.Cmd)
	h.tt.Release(p)
	h.settle()
	if !h.tt.HasText("引用预览") {
		t.Fatal("modifier click failed", h.tt.Texts())
	}
	h.key(ui.KeyEscape)
	h.textEdit.prose.sheet.editor.SetTextSelection(7, 7)
	h.tt.Type(" [[数据")
	h.settle()
	box, ok := h.tt.Find("内链候选")
	if !ok || box.Y < r.Y || box.Y > r.Y+75 || box.X < r.X || box.X+box.W > r.X+r.W+1 {
		t.Fatal("not adjacent to text", r, box)
	}
	h.btn("选择内链 · db")
	if got := h.textEdit.prose.sheet.text.Peek(); got != "[[LSM]] [[数据库]]" {
		t.Fatal(got)
	}
}
