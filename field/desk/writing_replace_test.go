package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func rewriteTestDocument(id, title, body string) rewriteDocument {
	return snapshotWriting(&sheetDraft{id: id, title: ui.NewSignal(title), text: ui.NewSignal(body)})
}

func TestRewriteLiteralRegexAndBoundaries(t *testing.T) {
	doc := rewriteTestDocument("one", "第一篇", "🐾Data  database DATA _data data2\n数据 数据库")
	docs := []rewriteDocument{doc}
	p := planReplacements(docs, rewriteRule{query: "data", replacement: "$1", whole: true})
	if len(p.hits) != 2 || p.hits[0].start != 1 || p.hits[1].after != "$1" {
		t.Fatal(p)
	}
	if got := p.changes(map[int]bool{1: true}); len(got) != 1 || got[0].after.body != "🐾$1  database DATA _data data2\n数据 数据库" {
		t.Fatal(got)
	}
	p = planReplacements(docs, rewriteRule{query: "data", replacement: "a", whole: true, exact: true})
	if len(p.hits) != 0 {
		t.Fatal(p.hits)
	}
	p = planReplacements(docs, rewriteRule{query: "数据", whole: true})
	if len(p.hits) != 1 || p.hits[0].line != 2 {
		t.Fatal(p.hits)
	}
	p = planReplacements(docs, rewriteRule{query: "(?P<term>data)([0-9])", replacement: "${term}-$2", regex: true})
	if len(p.hits) != 1 || p.hits[0].after != "data-2" {
		t.Fatal(p)
	}
	p = planReplacements(docs, rewriteRule{query: "(?m)^", replacement: "> ", regex: true})
	if len(p.hits) != 2 || !strings.HasPrefix(p.changes(nil)[0].after.body, "> 🐾") {
		t.Fatal(p)
	}
	for _, bad := range []string{"", "(", "["} {
		if p := planReplacements(docs, rewriteRule{query: bad, regex: true}); p.diagnostic == "" || len(p.hits) != 0 {
			t.Fatal(p)
		}
	}
}

func TestRewriteSelectionsAndStaleGuard(t *testing.T) {
	h := setup(t)
	h.field.entry("mini").Note = "🐾左左 右 左左"
	h.field.entry("os").Note = "左左"
	h.openDesk([]string{"mini", "os"})
	h.settle()
	w := h.writer
	left, right := w.docs[0], w.docs[1]
	left.editor.SetTextSelection(1, 3)
	right.editor.SetTextSelection(0, 2)
	f := w.finder
	docs := []rewriteDocument{snapshotWriting(left), snapshotWriting(right)}
	p := planReplacements(docs, rewriteRule{query: "左左", replacement: "正文🐾"})
	changes := p.changes(nil)
	if changes[0].after.start != 1 || changes[0].after.end != 4 || changes[1].after.end != 3 {
		t.Fatal(changes)
	}
	right.text.Set("外部编辑")
	if err := f.commit(changes, false); err == nil || left.text.Peek() != docs[0].body {
		t.Fatal("partial write despite a stale source")
	}
	right.text.Set(docs[1].body)
	if err := f.commit(changes, false); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if i, j := left.editor.TextSelection(); i != 1 || j != 4 {
		t.Fatal(i, j)
	}
	right.text.Set("更新后的版本")
	if err := f.commit(changes, true); err == nil || right.text.Peek() != "更新后的版本" || left.text.Peek() != changes[0].after.body {
		t.Fatal("unsafe undo")
	}
}

func TestRewriteRenameScopeAndEscapedLinks(t *testing.T) {
	field := wikiFixture()
	field.entry("source").Note = "[[数据库]]、[[数据库#日志|恢复章]]、`[[数据库]]`"
	field.entry("lsm").Note = "[[数据库]]"
	field.entry("db").Note = "## 日志\n\n[[#日志]]\n\n```md\n## 忽略\n```"
	source := rewriteTestDocument("source", "阅读提纲", field.entry("source").Note)
	target := rewriteTestDocument("db", "数据库", field.entry("db").Note)
	docs := []rewriteDocument{source, target}
	book := newWikiBook(field, target.doc, source.doc)
	p := planRename(docs, book, target.doc, nil, "数据库#基础")
	if len(p.hits) != 3 || p.external != 1 || p.hits[0].required != true {
		t.Fatal(p)
	}
	got := p.changes(nil)
	if len(got) != 2 || got[1].after.title != "数据库#基础" || got[0].after.body != "[[数据库\\#基础]]、[[数据库\\#基础#日志|恢复章]]、`[[数据库]]`" {
		t.Fatal(got)
	}
	if s := planRename(docs, book, target.doc, nil, "LSM").changes(nil)[0].after.body; !strings.HasPrefix(s, "[[id:db|LSM]]") {
		t.Fatal("ambiguous rename", s)
	}
	sections := draftHeadings(target)
	if len(sections) != 1 {
		t.Fatal(sections)
	}
	p = planRename(docs, book, target.doc, &sections[0], "重放日志")
	got = p.changes(nil)
	if len(got) != 2 || !strings.Contains(got[0].after.body, "[[数据库#重放日志|恢复章]]") || !strings.HasPrefix(got[1].after.body, "## 重放日志\n\n[[#重放日志]]") {
		t.Fatal(got, p)
	}
	locked := p.changes(map[int]bool{0: true, 1: true, 2: true})
	if len(locked) != 1 || !strings.HasPrefix(locked[0].after.body, "## 重放日志\n\n[[#日志]]") {
		t.Fatal("required heading was deselected", locked)
	}
}

func TestRewriteAcrossOpenDraftsUndoAndCancel(t *testing.T) {
	h := setup(t)
	h.field.entry("mini").Note = "先写 WAL，校验 WAL"
	h.field.entry("os").Note = "wal 的持久性"
	h.field.entry("course").Note = "恢复 WAL"
	original := syncFingerprint(h.field)
	h.openDesk([]string{"mini", "os", "course"})
	h.settle()
	w := h.writer
	h.btn("查找与替换")
	if !h.tt.Focused("查找内容") {
		t.Fatal(h.tt.Texts())
	}
	h.tt.Type("WAL")
	h.settle()
	if err := h.tt.Focus("替换为"); err != nil {
		t.Fatal(err)
	}
	h.tt.Type("日志")
	h.settle()
	if p := w.finder.plan.Peek(); len(p.hits) != 4 {
		t.Fatal(p, h.tt.Texts())
	}
	h.shot("replace-open")
	h.btn("选择匹配 · 2")
	h.btn("应用到草稿")
	if w.docs[0].text.Peek() != "先写 日志，校验 WAL" || w.docs[1].text.Peek() != "日志 的持久性" || w.docs[2].text.Peek() != "恢复 日志" {
		t.Fatal(h.tt.Texts())
	}
	if syncFingerprint(h.field) != original || len(h.undo) != 0 || !h.hasDraft() {
		t.Fatal("replacement committed the workspace")
	}
	h.btn("撤销上次替换")
	if h.hasDraft() || syncFingerprint(h.field) != original {
		t.Fatal("undo lost original drafts")
	}
	h.btn("切换查找范围")
	if len(w.finder.plan.Peek().hits) != 2 {
		t.Fatal("scope did not narrow")
	}
	h.btn("区分大小写")
	h.key(ui.KeyEscape)
	if w.finder.open.Peek() || h.modal.Peek() != "desk" || h.hasDraft() {
		t.Fatal("cancel affected desk")
	}
}

func TestRewriteOutlineJumpAndRename(t *testing.T) {
	h := setup(t)
	h.field = *wikiFixture()
	h.openDesk([]string{"db", "source"})
	h.settle()
	w := h.writer
	h.btn("文稿大纲")
	h.btn("重命名小标题 · 事务")
	if err := h.tt.Focus("新标题"); err != nil {
		t.Fatal(err)
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("提交与恢复")
	h.settle()
	h.shot("rename-impact")
	h.btn("应用到草稿")
	if !strings.Contains(w.docs[0].text.Peek(), "# 提交与恢复") || !strings.Contains(w.docs[1].text.Peek(), "[[数据库#提交与恢复]]") {
		t.Fatal(h.tt.Texts(), w.docs[0].text.Peek(), w.docs[1].text.Peek())
	}
	h.btn("关闭查找替换")
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyH)
	h.settle()
	h.btn("重命名")
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("数据库原理")
	h.settle()
	h.btn("应用到草稿")
	if w.docs[0].title.Peek() != "数据库原理" || !strings.Contains(w.docs[1].text.Peek(), "[[数据库原理#提交与恢复]]") {
		t.Fatal(h.tt.Texts(), w.docs[0].title.Peek())
	}
	h.btn("关闭查找替换")
	if h.field.entry("db").Title != "数据库" {
		t.Fatal("rename escaped drafts")
	}
	h.btn("保存全部")
	if h.field.entry("db").Title != "数据库原理" || len(h.undo) != 1 || !slices.Equal(h.field.Recent, []string{"db", "source"}) {
		t.Fatal("save did not publish exactly once")
	}
}

func TestRewriteSingleNarrowSearch(t *testing.T) {
	h := setup(t)
	h.tt.Resize(320, 468)
	h.field.entry("mini").Note = "第 1 周\n第 2 周"
	h.writeEntry("mini")
	h.settle()
	h.tt.Key(ui.Cmd, ui.KeyF)
	h.settle()
	h.tt.Type("第 ([0-9]) 周")
	h.settle()
	h.btn("正则")
	if err := h.tt.Focus("替换为"); err != nil {
		t.Fatal(err)
	}
	h.tt.Type("W$1")
	h.settle()
	h.shot("replace-small")
	h.btn("应用到草稿")
	h.btn("关闭查找替换")
	if got := h.textEdit.prose.value().Note; got != "W1\nW2" {
		t.Fatal(got)
	}
	h.btn("查找与替换")
	h.btn("撤销上次替换")
	h.key(ui.KeyEscape)
	if h.hasDraft() {
		t.Fatal("single document undo did not restore original")
	}
}
