package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func templateRig(t *testing.T) harness {
	h := setup(t)
	h.do("new", "")
	h.btn("更多新建操作")
	h.btn("实体模板")
	if h.modal.Peek() != "templates" {
		t.Fatal("new menu did not open template manager")
	}
	return h
}
func (h harness) replaceMarkdown(text string) {
	h.t.Helper()
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type(text)
	h.settle()
	if d := h.textEdit; d == nil || d.drafts[d.kind.Peek()].st.Buffer.String() != text {
		h.t.Fatal("editor did not receive text")
	}
}

func TestTemplatePageCreateEditAndPreserveIdentity(t *testing.T) {
	h := templateRig(t)
	h.shot("templates")
	h.btn("想法")
	custom := "# {{标题}}\n方向：{{下一步}}\n\n{{正文}}\n## 观察\n\n## 初步实验"
	h.replaceMarkdown(custom)
	h.shot("template-modified")
	h.btn("保存并新建")
	if h.field.templateFor("idea") != custom || h.modal.Peek() != "textEntry" {
		t.Fatal(h.modal.Peek())
	}
	h.tt.Type("分层压实")
	h.settle()
	h.shot("new-text")
	doc := h.textEdit.drafts["idea"]
	if !strings.HasPrefix(doc.st.Buffer.String(), "# 分层压实\n") {
		t.Fatal("initial caret must land on the title", doc.st.Buffer.String())
	}
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	if h.modal.Peek() != "" {
		t.Fatal(h.modal.Peek(), h.tt.Texts())
	}
	id := h.v.Selected
	e := h.field.entry(id)
	if e == nil || e.Note != "## 观察\n\n## 初步实验" || e.Title != "分层压实" || e.Kind != "idea" {
		t.Fatal(e)
	}
	links := slices.Clone(h.field.Board.Links)
	h.tt.Key(ui.Shift, ui.KeyE)
	h.settle()
	h.btn("模板文本")
	h.replaceMarkdown("# 分层压实 📚\n方向：画出层间读写\n\n包含 {{标题}} 的正文\n\n**写放大**")
	h.btn("实体文件")
	if h.modal.Peek() != "file" {
		t.Fatal("file editor did not open")
	}
	check := h.sourceFile.validate()
	if check.err != nil || check.candidate.entry(id).Title != "分层压实 📚" || check.candidate.entry(id).Next != "画出层间读写" {
		t.Fatal(check.err, h.sourceFile.text())
	}
	h.btn("保存文件")
	if v := h.field.entry(id); v == nil || !strings.Contains(v.Note, "**写放大**") || !slices.Equal(links, h.field.Board.Links) {
		t.Fatal("text edit changed the graph", v)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.field.entry(id).Title != "分层压实" {
		t.Fatal("text edit undo")
	}
}

func TestTextEntryRetainsDraftAcrossTemplateEditor(t *testing.T) {
	h := setup(t)
	h.do("open", "learn")
	h.do("peek", "mini")
	h.editText("mini")
	h.settle()
	h.shot("track-text")
	d := h.textEdit.drafts["track"]
	h.tt.Type(" 🦀")
	h.settle()
	if d.st.Buffer.String() != d.original+" 🦀" {
		t.Fatal("editing must continue after the body, not before the header", d.st.Buffer.String())
	}
	h.replaceMarkdown("# 读写路径\n\n分组：学习\n进度：W1D6\n下一步：整理笔记\n\n未提交的正文")
	h.btn("编辑模板")
	h.replaceMarkdown("# {{标题}}\n{{正文}}")
	h.btn("保存模板")
	if h.modal.Peek() != "textEntry" {
		t.Fatal(h.modal.Peek())
	}
	h.btn("保存条目")
	e := h.field.entry("mini")
	if e == nil || e.Progress != "W1D6" || e.Next != "整理笔记" || e.Note != "未提交的正文" || e.Group != "study" {
		t.Fatal(e)
	}
	h.tt.Key(ui.Shift, ui.KeyE)
	h.settle()
	h.btn("模板文本")
	h.replaceMarkdown("# 再改标题\n正文")
	h.btn("保存条目")
	e = h.field.entry("mini")
	if e == nil || e.Progress != "W1D6" || e.Group != "study" || e.Next != "整理笔记" || e.Note != "正文" {
		t.Fatal("omitted fields lost", e)
	}
}
func TestTemplateInvalidDraftCancelAndReload(t *testing.T) {
	h := templateRig(t)
	old := syncFingerprint(h.field)
	h.replaceMarkdown("# {{标题}}\n{{未知}}\n{{正文}}")
	h.btn("目标")
	h.btn("保存模板")
	if h.textEdit == nil || h.textEdit.kind.Peek() != "track" || syncFingerprint(h.field) != old {
		t.Fatal("partially applied invalid set")
	}
	h.shot("template-warning")
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "discard" {
		t.Fatal(h.modal.Peek())
	}
	h.btn("继续编辑")
	h.btn("恢复默认")
	h.tt.Resize(390, 844)
	h.settle()
	h.shot("template-narrow")
	h.btn("预览与字段")
	h.shot("template-preview")
	h.btn("编辑")
	h.btn("保存模板")
	if h.modal.Peek() != "" || syncFingerprint(h.field) != old {
		t.Fatal(h.modal.Peek())
	}
	f := h.field.clone()
	f.Templates = map[string]string{"goal": "# {{标题}}\n{{正文}}\n- [ ] 实验"}
	restored, err := decode(syncJSON(t, f))
	if err != nil || restored.templateFor("goal") != f.Templates["goal"] {
		t.Fatal(err)
	}
	f.Templates["track"] = "{{未知}}"
	if _, err := decode(syncJSON(t, f)); err == nil {
		t.Fatal("invalid template in backup")
	}
}

func TestTemplatePageFieldPickerAndTab(t *testing.T) {
	h := templateRig(t)
	h.btn("想法")
	h.btn(tplDue)
	h.btn(tplDue)
	src := h.textEdit.drafts["idea"].st.Buffer.String()
	if strings.Count(src, tplDue) != 1 || checkTemplate("idea", src) != nil {
		t.Fatal(src)
	}
	h.btn("保存并新建")
	h.tt.Type("写作计划")
	h.key(ui.KeyTab)
	h.tt.Type("提纲")
	h.key(ui.KeyTab)
	h.tt.Type("2027-01-02")
	h.key(ui.KeyTab)
	h.tt.Type("内容 ✨")
	h.btn("保存条目")
	e := h.field.entry(h.v.Selected)
	if e == nil || e.Title != "写作计划" || e.Next != "提纲" || e.Due != "2027-01-02" || e.Note != "内容 ✨" {
		t.Fatal(e, h.tt.Texts())
	}
}
