//go:build !js

package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func templateRecoveryRig(t *testing.T) harness {
	t.Helper()
	syncTestHome(t)
	h := setup(t)
	h.persist = true
	h.flush()
	other := h.field.clone()
	other.entry("os").Note = "另一个窗口的笔记"
	if err := writeFile(syncJSON(t, other)); err != nil {
		t.Fatal(err)
	}
	return h
}

func checkTemplateControls(h harness, width, height float32, labels ...string) {
	h.t.Helper()
	var previous []ui.Rect
	for _, label := range labels {
		r, ok := h.tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.W <= 0 || r.H <= 0 || r.X+r.W > width+1 || r.Y+r.H > height+1 {
			h.t.Fatalf("control %q outside %v × %v at %+v", label, width, height, r)
		}
		for _, v := range previous {
			if r.X < v.X+v.W && r.X+r.W > v.X && r.Y < v.Y+v.H && r.Y+r.H > v.Y {
				h.t.Fatalf("control %q overlaps another control %v %v", label, r, v)
			}
		}
		previous = append(previous, r)
	}
}

func TestTemplateRecoveryNarrowEntry(t *testing.T) {
	h := templateRecoveryRig(t)
	h.tt.Resize(320, 480)
	h.editText("mini")
	h.settle()
	const draft = "# 写入路径 🐾\n\n分组：学习\n进度：第二周\n下一步：对照日志和源码\n\n未保存的正文。\n\n## 准备检查\n- [ ] 调整 `flush` 的顺序\n"
	h.replaceMarkdown(draft)
	h.shot("edit-compact")
	checkTemplateControls(h, 320, 480, "返回", "编辑模板", "实体文件", "保存条目", "粗体", "引用", "待办", "编辑", "预览与字段")
	if _, ok := h.tt.Find("复制草稿"); ok {
		t.Fatal("copy button shown before failure")
	}
	h.btn("预览与字段")
	h.shot("preview-compact")
	h.btn("保存条目")
	h.shot("entry-conflict")
	if h.readErr == "" || h.modal.Peek() != "textEntry" {
		t.Fatal("did not surface conflict")
	}
	checkTemplateControls(h, 320, 480, "返回", "编辑模板", "实体文件", "保存条目", "编辑", "预览与字段", "复制草稿")
	h.btn("复制草稿")
	if h.tt.Clipboard() != draft {
		t.Fatalf("clipboard changed Markdown %q", h.tt.Clipboard())
	}
	h.tt.FailClipboard(errors.New("not permitted"))
	h.btn("复制草稿")
	if !h.tt.HasText("复制失败") {
		t.Fatal(h.tt.Texts())
	}
	h.shot("entry-copy-failed")
	h.btn("编辑")
	d := h.textEdit.drafts["track"]
	if d.value() != draft || d.st.Cursor() != len(draft) {
		t.Fatal("copy affected text or caret", d.st.Cursor(), len(draft))
	}
	h.tt.Resize(1350, 860)
	h.settle()
	h.shot("entry-wide-conflict")
}

func TestTemplateRecoveryCapturesAllChangedDefinitions(t *testing.T) {
	h := templateRecoveryRig(t)
	h.tt.Resize(340, 540)
	h.openTemplates("track")
	h.settle()
	first := "# {{标题}}\n{{正文}}\n## 学习进展\n\n---\n"
	second := "# {{标题}}\n方向：{{下一步}}\n\n{{正文}}\n# 还需验证的想法\n"
	h.replaceMarkdown(first)
	h.btn("想法")
	h.replaceMarkdown(second)
	if _, ok := h.tt.Find("复制全部"); ok {
		t.Fatal("normal toolbar must remain uncluttered")
	}
	h.btn("保存模板")
	h.shot("templates-compact-conflict")
	if h.readErr == "" || h.modal.Peek() != "templates" {
		t.Fatal(h.modal.Peek())
	}
	checkTemplateControls(h, 340, 540, "返回", "保存并新建", "保存模板", "复制草稿", "复制全部", "恢复默认", "编辑", "预览与字段")
	h.btn("复制草稿")
	if h.tt.Clipboard() != second {
		t.Fatal("not the active template")
	}
	h.btn("日程")
	h.btn("预览与字段")
	h.btn("复制全部")
	h.shot("templates-compact-copy")
	var got struct {
		Templates map[string]string `json:"templates"`
	}
	if err := json.Unmarshal([]byte(h.tt.Clipboard()), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Templates) != 2 || got.Templates["track"] != first || got.Templates["idea"] != second {
		t.Fatal(got.Templates)
	}
	if len(h.field.Templates) != 0 || len(h.undo) != 0 || !h.textEdit.dirty() {
		t.Fatal("copy committed changes")
	}
	h.tt.Resize(1350, 860)
	h.settle()
	h.shot("templates-wide-conflict")
}

func TestTemplateRecoveryLongPreviewAndCRLF(t *testing.T) {
	h := templateRecoveryRig(t)
	h.tt.Resize(320, 440)
	e := h.field.entry("mini")
	e.Title = "复盘" + strings.Repeat("MiniLSM", 9)
	e.Next = "https://example.invalid/" + strings.Repeat("verylong", 10)
	e.Note = "第一行\r\n\r\n" + strings.Repeat("稍后阅读这一段 🐾。\r\n", 18) + "最后一行\r\n"
	original, err := renderTemplate("track", h.field.templateFor("track"), *e, false)
	if err != nil {
		t.Fatal(err)
	}
	h.editText("mini")
	h.settle()
	h.btn("预览与字段")
	h.btn("保存条目")
	h.btn("复制草稿")
	if got := h.tt.Clipboard(); got != original {
		t.Fatalf("CRLF copy changed\n%q\n%q", original, got)
	}
	r, ok := h.tt.Find("字段预览")
	if !ok || r.H < 150 || r.X+r.W > 320 {
		t.Fatal(r)
	}
	title, ok := h.tt.Find(e.Title)
	if !ok || title.H < 36 || title.X+title.W > 320 {
		t.Fatal("title did not wrap at the edge", title)
	}
	h.shot("entry-long-head")
	h.tt.Scroll(ui.Point{X: r.X + r.W*.5, Y: r.Y + r.H*.5}, 0, 3500)
	h.settle()
	h.shot("entry-long-tail")
	checkTemplateControls(h, 320, 440, "返回", "编辑模板", "预览与字段", "保存条目", "复制草稿")
	note, ok := h.tt.Find("正文排版")
	if !ok || note.Y+note.H > r.Y+r.H+1 || note.Y+note.H < r.Y {
		t.Fatal("body end cannot be reached", r, note, ok)
	}
}
