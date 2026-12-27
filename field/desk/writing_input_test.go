package main

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func startWriting(t *testing.T, src string) (harness, *sheetDraft) {
	t.Helper()
	h := setup(t)
	h.field.entry("mini").Note = src
	h.writeEntry("mini")
	h.settle()
	return h, proseActive(t, h).sheet
}

func TestWritingPointerToolbarAndUndoAcrossViews(t *testing.T) {
	h, d := startWriting(t, "写下想法🦀\n\n## 下一节\n\n原文保留 **强调**。")
	r, _ := h.tt.Find("文稿正文")
	h.tt.Drag(ui.Point{X: r.X + 3, Y: r.Y + 15}, ui.Point{X: r.X + 78, Y: r.Y + 15})
	if _, ok := h.tt.Find("选区格式"); ok {
		t.Fatal("immediate tool appearance interrupts dragging")
	}
	h.settle()
	if i, j := d.editor.TextSelection(); i != 0 || j != 4 {
		t.Fatal("CJK selection", i, j, r)
	}
	h.shot("editor-selection")
	h.btn("选区粗体")
	if !strings.HasPrefix(d.text.Peek(), "**写下想法**🦀") || !h.tt.Focused("文稿正文") {
		t.Fatal(d.text.Peek(), h.tt.Texts())
	}
	h.btn("选区斜体")
	if !strings.HasPrefix(d.text.Peek(), "***写下想法***🦀") {
		t.Fatal("styles didn't compose", d.text.Peek())
	}
	h.key(ui.KeyEscape)
	if _, ok := h.tt.Find("选区格式"); ok || h.modal.Peek() != "textEntry" {
		t.Fatal("Esc did not dismiss only toolbar")
	}
	h.btn("阅读预览")
	h.btn("返回编辑")
	h.tt.Key(ui.Cmd, ui.KeyZ)
	if !strings.HasPrefix(d.text.Peek(), "**写下想法**🦀") {
		t.Fatal("undo after preview", d.text.Peek())
	}
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if !strings.HasPrefix(d.text.Peek(), "***写下想法***🦀") {
		t.Fatal("redo", d.text.Peek())
	}
	if i, j := d.editor.TextSelection(); i != 3 || j != 7 {
		t.Fatal("redo selection", i, j)
	}
	h.btn("模板文本")
	h.btn("返回写作")
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.tt.Key(ui.Cmd, ui.KeyZ)
	if d.dirty() || d.text.Peek() != d.originalText {
		t.Fatal("failed to reach pristine version across template", d.text.Peek())
	}
}

func TestWritingSlashAndEsc(t *testing.T) {
	h, d := startWriting(t, "")
	h.tt.Type("/")
	h.settle()
	if _, ok := h.tt.Find("段落命令"); !ok {
		t.Fatal("missing picker", h.tt.Texts())
	}
	h.shot("editor-slash")
	h.tt.Type("待")
	h.settle()
	if _, ok := h.tt.Find("插入待办"); !ok {
		t.Fatal("localized filter", h.tt.Texts())
	}
	h.key(ui.KeyEnter)
	h.tt.Type("观察恢复过程")
	h.key(ui.KeyEnter)
	if d.text.Peek() != "- [ ] 观察恢复过程\n- [ ] " {
		t.Fatal(d.text.Peek())
	}
	h.key(ui.KeyTab)
	if !strings.HasSuffix(d.text.Peek(), "\n  - [ ] ") {
		t.Fatal("tab indent", d.text.Peek())
	}
	h.tt.Key(ui.Shift, ui.KeyTab)
	h.key(ui.KeyEnter)
	h.tt.Type("/h")
	h.key(ui.KeyDown)
	h.key(ui.KeyTab)
	if d.text.Peek() != "- [ ] 观察恢复过程\n# " {
		t.Fatal("arrow choice", d.text.Peek())
	}
	h.tt.Type("验证")
	h.key(ui.KeyEnter)
	h.tt.Type("/code")
	h.settle()
	h.btn("插入代码块")
	h.tt.Type("/todo")
	h.settle()
	if _, ok := h.tt.Find("段落命令"); ok || !strings.HasSuffix(d.text.Peek(), "```\n/todo\n```") {
		t.Fatal("literal code", d.text.Peek())
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("/list")
	h.key(ui.KeyEscape)
	if d.text.Peek() != "/list" || h.modal.Peek() != "textEntry" {
		t.Fatal("Esc changed text or closed the page")
	}
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "discard" {
		t.Fatal("second Esc bypassed dirty guard")
	}
}

func TestWritingIMEAndPlainPaste(t *testing.T) {
	h, d := startWriting(t, "🦀")
	h.tt.Compose("zhong", 5)
	if !d.composing() {
		t.Fatal("marked text was not observed")
	}
	h.tt.Key(ui.Cmd, ui.KeyB)
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyR)
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.key(ui.KeyEnter)
	h.settle()
	if !d.composing() || d.text.Peek() != "🦀" || h.modal.Peek() != "textEntry" || h.textEdit.prose.reading.Peek() {
		t.Fatal("a command stole the composition", d.text.Peek(), h.modal.Peek())
	}
	h.tt.Type("中文")
	if d.text.Peek() != "🦀中文" || d.composing() {
		t.Fatal("wrong commit", d.text.Peek())
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	const raw = "## 题目\r\n\r\n> 文字和 [[条目]] \n\n- [x] 已完成\n"
	h.tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.HTML, []byte("<p>网页片段</p>")), transfer.Bytes(transfer.Text, []byte(raw)))))
	if !h.tt.Command("paste") || d.text.Peek() != raw {
		t.Fatalf("paste reinterpreted Markdown %q", d.text.Peek())
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	if d.text.Peek() != "🦀中文" {
		t.Fatal("paste wasn't atomic", d.text.Peek())
	}
	h.tt.Key(ui.Cmd, ui.KeyV)
	if d.text.Peek() != raw {
		t.Fatalf("keyboard paste %q", d.text.Peek())
	}
	if err := h.tt.Focus("文稿标题"); err != nil {
		t.Fatal(err)
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.SetClipboard("第一行\r\n第二行")
	h.tt.Key(ui.Cmd, ui.KeyV)
	h.key(ui.KeyEnter)
	if !h.tt.Focused("文稿正文") || d.title.Peek() != "第一行 第二行" {
		t.Fatal("title transition", d.title.Peek())
	}
	h.key(ui.KeyUp)
	if !h.tt.Focused("文稿标题") {
		t.Fatal("first paragraph did not return to title")
	}
	h.key(ui.KeyDown)
	if !h.tt.Focused("文稿正文") {
		t.Fatal("title end did not return to first paragraph")
	}
}

func TestWritingClickTaskAndSplitMiddle(t *testing.T) {
	h, d := startWriting(t, "- [ ] 打开日志\n\n> 复核步骤\n\n最后一行")
	r, _ := h.tt.Find("文稿正文")
	h.tt.ClickAt(ui.Point{X: r.X + 11, Y: r.Y + 17})
	h.settle()
	if !strings.HasPrefix(d.text.Peek(), "- [x] 打开日志") {
		t.Fatal("checkbox", d.text.Peek())
	}
	h.tt.ClickAt(ui.Point{X: r.X + 11, Y: r.Y + 17})
	h.settle()
	if d.text.Peek() != d.originalText {
		t.Fatal("second checkbox click", d.text.Peek())
	}
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyEnter)
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyEnter)
	if d.text.Peek() != d.originalText {
		t.Fatal("toggle shortcut", d.text.Peek())
	}
	d.editor.SetTextSelection(8, 8)
	h.key(ui.KeyEnter)
	if !strings.HasPrefix(d.text.Peek(), "- [ ] 打开\n- [ ] 日志") {
		t.Fatal("split", d.text.Peek())
	}
	h.key(ui.KeyBackspace)
	if !strings.HasPrefix(d.text.Peek(), "- [ ] 打开\n日志") {
		t.Fatal("backspace prefix", d.text.Peek())
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.SetClipboard("1. 一\r\n2. 二")
	h.tt.Command("paste")
	h.key(ui.KeyRight)
	h.key(ui.KeyEnter)
	if d.text.Peek() != "1. 一\r\n2. 二\r\n3. " {
		t.Fatalf("line ending changed %q", d.text.Peek())
	}
}

func TestWritingCompareAndZenWithoutRemount(t *testing.T) {
	h, d := startWriting(t, "## 时序\n\n先写日志，再刷数据。\n\n- [x] 确认写入顺序\n- [ ] 测试断电恢复\n\n> 哪个时刻允许返回成功？\n\n")
	editor := d.editor
	h.btn("实时预览")
	h.tt.Type("这个段落正在同步")
	h.settle()
	if !h.tt.HasText("这个段落正在同步") || !h.tt.Focused("文稿正文") || d.editor != editor {
		t.Fatal("live preview lost edit focus", h.tt.Texts())
	}
	h.shot("editor-compare")
	h.tt.Resize(390, 716)
	h.settle()
	if _, ok := h.tt.Find("实时预览栏"); ok || d.editor != editor {
		t.Fatal("narrow collapsed editor")
	}
	h.tt.Resize(1320, 820)
	h.settle()
	h.btn("专注书写")
	h.shot("editor-zen")
	if _, ok := h.tt.Find("实时预览栏"); ok || d.editor != editor || !h.tt.Focused("文稿正文") {
		t.Fatal("zen remounted editor")
	}
	h.key(ui.KeyEscape)
	if _, ok := h.tt.Find("实时预览栏"); !ok {
		t.Fatal("did not return to split preview")
	}
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "textEntry" || h.textEdit.prose.compare.Peek() {
		t.Fatal("split did not close first")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	if d.text.Peek() != d.originalText {
		t.Fatal("undo after zen", d.text.Peek())
	}
}

func TestWritingDeskRetainsSelectionHistoryAndScroll(t *testing.T) {
	h := setup(t)
	h.field.entry("mini").Note = strings.Repeat("## 检查点\n\n判断数据是否已经持久化。\n\n", 42)
	h.openDesk([]string{"mini", "os", "course"})
	h.settle()
	d := h.writer.focused
	n := utf8.RuneCountInString(d.originalText)
	d.editor.SetTextSelection(n, n)
	h.tt.Type("末尾")
	h.settle()
	if d.page.scroll.Y() <= 0 {
		t.Fatal("long document did not reveal caret")
	}
	h.btn("打字机模式")
	h.settle()
	h.tt.Advance(250 * time.Millisecond)
	h.shot("editor-typewriter")
	r, ok := d.page.doc.CaretRect()
	if !ok || r.Y > d.editor.Bounds().H*.72 {
		t.Fatal("typewriter did not lift the last line", r, d.editor.Bounds(), d.page.scroll.Y(), d.page.scroll.MaxY())
	}
	h.btn("专注")
	h.key(ui.KeyEscape)
	h.btn("切换文稿")
	h.btn("打开文稿 · course")
	h.btn("切换文稿")
	h.btn("打开文稿 · mini")
	if i, j := d.editor.TextSelection(); i != n+2 || j != n+2 {
		t.Fatal("caret lost", i, j)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	if d.text.Peek() != d.originalText {
		t.Fatal("remount lost undo")
	}
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if d.text.Peek() != d.originalText+"末尾" {
		t.Fatal("redo after cycling")
	}
}

func TestWritingLiteralPasteAndReverseSelection(t *testing.T) {
	h, d := startWriting(t, "")
	h.tt.SetClipboard("/todo")
	h.tt.Command("paste")
	h.settle()
	if _, ok := h.tt.Find("段落命令"); ok {
		t.Fatal("paste unexpectedly opened a command")
	}
	h.key(ui.KeyEnter)
	if d.text.Peek() != "/todo\n" {
		t.Fatal("paste turned into a task", d.text.Peek())
	}
	h.tt.Type("光标🦀")
	d.editor.SetTextSelection(9, 6)
	h.tt.Command("bold")
	if a, b := d.editor.TextSelection(); a != 11 || b != 8 {
		t.Fatal("format lost the anchor", a, b)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	if a, b := d.editor.TextSelection(); a != 9 || b != 6 {
		t.Fatal("undo lost the anchor", a, b)
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("/code")
	h.key(ui.KeyEnter)
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if _, ok := h.tt.Find("段落命令"); ok || d.text.Peek() != "/code" {
		t.Fatal("undo reopened the picker", d.text.Peek())
	}
}

func TestWritingImmersiveSmallScreenAndIME(t *testing.T) {
	h, d := startWriting(t, "")
	h.tt.Resize(320, 440)
	h.settle()
	h.tt.Type("/")
	h.settle()
	box, ok := h.tt.Find("段落命令")
	if !ok || box.X < 0 || box.X+box.W > 320 || box.Y < 0 || box.Y+box.H > 440 {
		t.Fatal("picker outside viewport", box)
	}
	h.tt.Compose("dai", 3)
	if _, ok := h.tt.Find("段落命令"); ok || !d.composing() {
		t.Fatal("slash picker captured the IME")
	}
	h.tt.Type("待办")
	h.settle()
	h.key(ui.KeyEnter)
	if d.text.Peek() != "- [ ] " {
		t.Fatal("Chinese slash command", d.text.Peek())
	}
	h.tt.Type("确认")
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	h.settle()
	if !h.textEdit.prose.zen.Peek() {
		t.Fatal("narrow zen shortcut")
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.settle()
	tools, ok := h.tt.Find("选区格式")
	if !ok || tools.X < 0 || tools.X+tools.W > 320 || tools.Y < 0 || tools.Y+tools.H > 440 {
		t.Fatal("formatting outside viewport", tools)
	}
	h.shot("editor-small")
	h.key(ui.KeyEscape)
	if !h.textEdit.prose.zen.Peek() {
		t.Fatal("toolbar and focus mode closed together")
	}
	h.key(ui.KeyEscape)
	if h.textEdit.prose.zen.Peek() || h.modal.Peek() != "textEntry" {
		t.Fatal("wrong escape order")
	}
}
