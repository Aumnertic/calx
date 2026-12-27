//go:build !js

package main

import "testing"

func TestDraftBoxNamedTemplateRecovery(t *testing.T) {
	syncTestHome(t)
	h := draftTestWindow(t)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	h.openTemplates("goal")
	h.settle()
	templateDuplicate(h, "实验目标")
	h.replaceMarkdown("## {{标题}}\n{{正文}}\n日期 {{今天}}")
	h.btn("模板库")
	h.btn("设为默认 · 实验目标")
	h.btn("关闭模板库")
	draftTestWait(h)
	draft := draftTestRecords(t, 1)[0]
	if len(draft.Draft.TemplateSets["goal"].After.Items) != 1 {
		t.Fatal("hidden variant missing in recovery")
	}
	h2 := draftTestWindow(t)
	h2.openDraftBox()
	h2.settle()
	h2.btn("查看草稿 · " + draft.ID)
	h2.btn("继续编辑")
	if !h2.hasDraft() || h2.textEdit.library.active("goal").name != "实验目标" {
		t.Fatal(h2.tt.Texts())
	}
	h2.btn("保存模板")
	if h2.field.templateFor("goal") != "## {{标题}}\n{{正文}}\n日期 {{今天}}" {
		t.Fatal("template not persisted")
	}
}
