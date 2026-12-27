//go:build !js

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestEditorConflictLeavesDocumentAndUndoUntouched(t *testing.T) {
	for _, mode := range []string{"templates", "textEntry", "file", "week"} {
		t.Run(mode, func(t *testing.T) {
			syncTestHome(t)
			h := setup(t)
			h.persist = true
			h.flush()
			switch mode {
			case "templates":
				h.do("new", "")
				h.btn("更多新建操作")
				h.btn("实体模板")
				h.replaceMarkdown("# {{标题}}\n{{正文}}\n提纲")
			case "textEntry", "file":
				h.do("open", "learn")
				h.do("peek", "mini")
				if mode == "textEntry" {
					h.editText("mini")
					h.settle()
					h.replaceMarkdown("# 草稿\n\n分组：学习\n进度：W1\n下一步：测试\n\n未保存")
				}
				if mode == "file" {
					h.key(ui.KeyE)
					h.tt.Type("改名")
				}
			case "week":
				h.do("view", "week")
				h.do("week", "")
				h.tt.Type("回顾")
			}
			old := syncFingerprint(h.field)
			next := h.field.clone()
			next.entry("mini").Note = "来自新窗口的内容"
			if err := writeFile(syncJSON(t, next)); err != nil {
				t.Fatal(err)
			}
			action := map[string]string{"templates": "保存模板", "textEntry": "保存条目", "file": "保存文件", "week": "保存手记"}[mode]
			h.btn(action)
			h.btn(action)
			if h.readErr == "" || h.modal.Peek() != mode || len(h.undo) != 0 || syncFingerprint(h.field) != old {
				t.Fatal("changed client after failed write", h.readErr, h.modal.Peek())
			}
			saved, err := loadFile()
			if err != nil || string(saved) != string(syncJSON(t, next)) {
				t.Fatal("overwrote the other edit", err)
			}
		})
	}
}
func TestImportKeepsTemplateError(t *testing.T) {
	h := setup(t)
	d := h.field.clone()
	d.Templates = map[string]string{"track": "# {{标题}}\n{{不存在}}\n{{正文}}"}
	dest := filepath.Join(t.TempDir(), "draft.json")
	if err := os.WriteFile(dest, syncJSON(t, d), 0600); err != nil {
		t.Fatal(err)
	}
	if !h.tt.DropFiles(ui.Point{X: 320, Y: 70}, dest) {
		t.Fatal("drop rejected")
	}
	h.settle()
	if !strings.Contains(h.toast, "第 2 行") || h.pending != nil || h.modal.Peek() != "" {
		t.Fatal(h.toast)
	}
}
func TestTemplateEditingPreservesUntouchedImportedText(t *testing.T) {
	h := setup(t)
	h.field.Templates = map[string]string{"event": "# {{标题}}\n{{正文}}"}
	e := h.field.entry("mini")
	e.Kind = "event"
	e.At = "2026-12-31 10:00"
	e.Title = "  课程调整   "
	e.Note = "一行\r\n\r\n另一行\r\n"
	before := *e
	h.editText("mini")
	h.settle()
	h.btn("保存条目")
	if got := *h.field.entry("mini"); got != before {
		t.Fatalf("unaltered draft was normalized\n%+v\n%+v", before, got)
	}
}
func TestTemplateTabWithRelaxedDelimiter(t *testing.T) {
	h := setup(t)
	h.field.Templates = map[string]string{"track": "# {{标题}}\n方向： {{下一步}}（未完成）\n{{正文}}"}
	h.do("open", "learn")
	h.do("peek", "mini")
	h.tt.Key(ui.Shift, ui.KeyE)
	h.settle()
	h.btn("模板文本")
	h.replaceMarkdown("# Hi\n方向：中文（未完成）\n正文")
	d := h.textEdit.drafts["track"]
	d.st.Select(2, 2)
	h.key(ui.KeyTab)
	if d.st.SelectedText() != "中文" {
		t.Fatal("invalid selection", d.st.SelectedText())
	}
	h.tt.Type("新内容")
	h.settle()
	if d.st.Buffer.String() != "# Hi\n方向：新内容（未完成）\n正文" {
		t.Fatal(d.st.Buffer.String())
	}
}
