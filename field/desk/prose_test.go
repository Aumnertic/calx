package main

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func proseActive(t *testing.T, h harness) *proseDraft {
	t.Helper()
	ts := h.textEdit
	if h.modal.Peek() != "textEntry" || ts == nil || !ts.writing() || ts.prose == nil {
		t.Fatalf("expected writing page, got %q", h.modal.Peek())
	}
	if _, ok := h.tt.Find("Markdown 正文"); ok || h.tt.HasText("Tab 切换字段") {
		t.Fatal("template controls visible in writing mode")
	}
	return ts.prose
}

func TestProseExistingTemplateAndIdentity(t *testing.T) {
	h := setup(t)
	h.field.Templates = map[string]string{"track": "读书笔记 · {{标题}} 🐾\n进度是「{{进度}}」\n\n{{正文}}\n### 提纲"}
	e := h.field.entry("mini")
	e.Group = "自定义分组"
	e.Ref = "aumn://course"
	e.Source = "本地导入"
	e.ReviewEvery = 14
	e.Due = "2027-01-06"
	e.Review = "2026-12-31"
	e.Note = "第一行\r\n\r\n第二行\r\n"
	original := *e
	links := slices.Clone(h.field.Board.Links)
	h.writeEntry("mini")
	h.settle()
	p := proseActive(t, h)
	if h.hasDraft() || !h.tt.Focused("文稿正文") {
		t.Fatal("existing document did not focus body", h.tt.Texts())
	}
	if i, j := p.sheet.editor.TextSelection(); i != utf8.RuneCountInString(e.Note) || i != j {
		t.Fatal("wrong append position", i, j)
	}
	h.tt.Type("🐾补记")
	if err := h.tt.Focus("文稿标题"); err != nil {
		t.Fatal(err)
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("写放大")
	h.settle()
	changed := original
	changed.Title = "写放大"
	changed.Note += "🐾补记"
	if got := p.value(); got != changed || !h.hasDraft() {
		t.Fatalf("editing changed metadata %#v", got)
	}
	h.btn("模板文本")
	want, err := renderTemplate("track", p.source, changed, false)
	if err != nil {
		t.Fatal(err)
	}
	if doc := h.textEdit.drafts["track"]; doc == nil || doc.value() != want || doc.st.Cursor() != len("读书笔记 · 写放大") {
		t.Fatalf("incorrect projection or cursor %q %d", doc.value(), doc.st.Cursor())
	}
	if !h.hasDraft() {
		t.Fatal("switching to source lost dirty state")
	}
	h.btn("返回写作")
	if got := proseActive(t, h).value(); got != changed {
		t.Fatal("lost CRLF or hidden fields", got)
	}
	h.btn("模板文本")
	h.replaceMarkdown("读书笔记 · 写放大 🐾\n进度是「W2」\n\n正文含有 {{标题}} 和 **测试**")
	h.btn("返回写作")
	changed.Progress = "W2"
	changed.Note = "正文含有 {{标题}} 和 **测试**"
	if got := proseActive(t, h).value(); got != changed {
		t.Fatalf("did not keep template edits %#v", got)
	}
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	if h.hasDraft() || h.modal.Peek() != "" || len(h.undo) != 1 || *h.field.entry("mini") != changed || !slices.Equal(links, h.field.Board.Links) {
		t.Fatal("wrong save", h.modal.Peek(), *h.field.entry("mini"), h.tt.Texts())
	}
}

func TestProseNewScaffoldAndCloseGuard(t *testing.T) {
	h := setup(t)
	const scaffold = "## 想法\n\n## 验证\n"
	h.field.Templates = map[string]string{"idea": "题目：{{标题}}\n{{正文}}\n" + scaffold}
	h.writeNew("idea")
	h.settle()
	p := proseActive(t, h)
	if !h.tt.Focused("文稿标题") || p.sheet.text.Peek() != scaffold || h.hasDraft() {
		t.Fatal("new scaffold", h.tt.Texts(), p.value())
	}
	h.btn("保存条目")
	if !h.tt.HasText("请先写下标题") || !h.tt.Focused("文稿标题") {
		t.Fatal("blank title was not handled", h.tt.Texts())
	}
	h.tt.Type("分享列表")
	h.key(ui.KeyEnter)
	if !h.tt.Focused("文稿正文") {
		t.Fatal("Enter did not advance to body")
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.key(ui.KeyBackspace)
	if p.sheet.text.Peek() != "" {
		t.Fatal("could not clear scaffold")
	}
	h.btn("模板文本")
	if strings.Contains(h.textEdit.drafts["idea"].value(), scaffold) {
		t.Fatal("erased scaffold was added back")
	}
	h.btn("返回写作")
	h.tt.Type("正文中的字段不会被解析。")
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "discard" || !h.hasDraft() {
		t.Fatal("Escape discarded changes", h.modal.Peek())
	}
	h.btn("继续编辑")
	if got := proseActive(t, h).sheet.text.Peek(); got != "正文中的字段不会被解析。" {
		t.Fatal(got)
	}
	h.btn("保存条目")
	if h.modal.Peek() != "" || !slices.ContainsFunc(h.field.Board.Entries, func(e Entry) bool {
		return e.Title == "分享列表" && e.Note == "正文中的字段不会被解析。" && e.Kind == "idea"
	}) {
		t.Fatal(h.modal.Peek())
	}
}

func TestProsePreconfiguredLinkedActivity(t *testing.T) {
	h := setup(t)
	h.newEntry()
	h.linkedActivity = "mini"
	h.when.Set("2026-12-22 16:45")
	h.kind.Set("activity")
	h.beginProse()
	h.settle()
	h.tt.Type("测试压实策略")
	h.key(ui.KeyEnter)
	h.tt.Type("只跑小规模测试")
	h.tt.Key(ui.Ctrl, ui.KeyS)
	h.settle()
	if h.modal.Peek() != "" {
		t.Fatal(h.tt.Texts())
	}
	for _, id := range h.field.activities("mini") {
		e := h.field.entry(id)
		if e.Title == "测试压实策略" && e.Note == "只跑小规模测试" && e.At == "2026-12-22T16:45" {
			return
		}
	}
	t.Fatal("lost activity target or timestamp")
}

func TestProseShortcutsPreviewAndLiteralBody(t *testing.T) {
	h := setup(t)
	h.field.entry("mini").Note = "🐾方向"
	h.writeEntry("mini")
	h.settle()
	p := proseActive(t, h)
	p.sheet.editor.SetTextSelection(1, 3)
	h.tt.Key(ui.Cmd, ui.KeyB)
	h.settle()
	if p.sheet.text.Peek() != "🐾**方向**" {
		t.Fatal(p.value())
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.hasDraft() {
		t.Fatal("undo left a false dirty marker")
	}
	p.sheet.editor.SetTextSelection(1, 3)
	h.btn("斜体")
	h.btn("阅读预览")
	if _, ok := h.tt.Find("阅读文稿"); !ok || !h.hasDraft() {
		t.Fatal("preview lost the draft")
	}
	h.btn("返回编辑")
	if i, j := p.sheet.editor.TextSelection(); i != 2 || j != 4 {
		t.Fatal("lost selection", i, j)
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	const literal = "# 这是正文\n\n分组：学习\n进度：W3\n下一步：记录\n\n不会替换标题"
	h.tt.Type(literal)
	h.settle()
	if !h.textEdit.writing() || p.sheet.text.Peek() != literal {
		t.Fatal("pasted Markdown was reinterpreted")
	}
	h.btn("保存条目")
	if e := h.field.entry("mini"); e.Title != "Mini-KV" || e.Note != literal {
		t.Fatal(e)
	}
}

func TestProseLayout(t *testing.T) {
	h := setup(t)
	h.tt.Resize(1350, 860)
	e := h.field.entry("mini")
	e.Title = "Mini-KV 的写入路径"
	e.Note = "从一次普通写入开始。数据进入内存后，读请求已经能找到它，但进程此时退出，重启后还能找到吗？\n\n## 看清两次落盘\n\n先让 `MemTable` 接住写入，再沿着日志追一次恢复。这里最值得确认的是**哪一步允许返回成功**。\n\n- [x] 对照正常写入和批量写入\n- [ ] 记录一次冻结前后的可见性\n\n> 下次带着同一组问题读 OS101 的日志章节。"
	h.writeEntry("mini")
	h.settle()
	check := func(w, height float32, labels ...string) {
		t.Helper()
		for _, label := range labels {
			r, ok := h.tt.Find(label)
			if !ok || r.X < 0 || r.Y < 0 || r.W <= 0 || r.H <= 0 || r.X+r.W > w+1 || r.Y+r.H > height+1 {
				t.Fatalf("offscreen %q %v", label, r)
			}
		}
	}
	check(1350, 860, "文稿标题", "文稿正文", "保存条目", "模板文本", "待办")
	for _, label := range []string{"文稿标题", "文稿正文", "保存条目", "模板文本"} {
		r, _ := h.tt.Find(label)
		t.Log(label, r)
	}
	h.shot("prose")
	h.tt.Type(" 🐾")
	h.settle()
	h.shot("prose-typing")
	h.tt.Advance(2 * time.Second)
	h.settle()
	h.btn("阅读预览")
	h.shot("prose-reading")
	h.btn("返回编辑")
	h.btn("模板文本")
	h.shot("prose-source")
	h.btn("返回写作")
	h.tt.Resize(390, 788)
	h.settle()
	check(390, 788, "文稿标题", "文稿正文", "保存条目", "模板文本", "待办")
	h.shot("prose-small")
	h.tt.Resize(320, 440)
	h.settle()
	check(320, 440, "文稿标题", "文稿正文", "保存条目", "模板文本", "待办")
	h.shot("prose-compact")
	h.btn("模板文本")
	check(320, 440, "返回写作", "保存条目", "编辑模板", "实体文件")
	h.shot("prose-compact-source")
	h.btn("返回写作")
	h.btn("保存条目")
	h.tt.Resize(1350, 860)
	h.writeNew("idea")
	h.settle()
	h.shot("prose-new")
}
