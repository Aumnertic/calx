package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTemplateStarterFieldsAndRoundtrip(t *testing.T) {
	date := parseDay("2027-01-01")
	ctx := templateContext{reference: date, today: now, unit: "week", kind: "activity", title: "实验 {{日期}}"}
	got := ctx.expand("{{日期}} {{今天}} {{星期}} {{周次}} {{年份}} {{月份}} {{周期开始}} {{周期结束}} {{当前标题}} {{类型}} \\{{日期}} {{未知}}")
	want := "2027-01-01 2026-12-26 周五 W53 2027 2027-01 2026-12-28 2027-01-03 实验 {{日期}} 活动 {{日期}} {{未知}}"
	if got != want {
		t.Fatalf("got %q", got)
	}
	src := "# {{标题}}\n{{正文}}\n## {{今天}} · {{周次}}\n{{标题}}"
	base := Entry{Kind: "idea", Title: "第一篇", At: "2027-01-01"}
	raw, err := renderTemplateAt("idea", src, base, true, now)
	if err != nil || raw != "# 第一篇\n## 2026-12-26 · W53\n{{标题}}" {
		t.Fatal(raw, err)
	}
	parsed, err := readTemplate("idea", src, raw, base)
	if err != nil || parsed.Note != "## 2026-12-26 · W53\n{{标题}}" {
		t.Fatal(parsed, err)
	}
	again, err := renderTemplateAt("idea", src, parsed, false, date)
	if err != nil || again != raw {
		t.Fatal("expanded twice", again)
	}
	parsed.Note = "{{今天}}\r\n\r\n{{未知}}"
	again, err = renderTemplateAt("idea", src, parsed, true, date)
	if err != nil || !strings.HasSuffix(again, parsed.Note) {
		t.Fatal("existing body changed", again)
	}
}

func TestNamedTemplateCompatibilityAndValidation(t *testing.T) {
	f := demo(now)
	raw, _ := json.Marshal(f)
	if strings.Contains(string(raw), "templateSets") || strings.Contains(string(raw), "journalTemplates") {
		t.Fatal("empty migration fields leaked")
	}
	base := "# {{标题}}\n{{正文}}\n历史提纲"
	f.Templates = map[string]string{"idea": base}
	alt := "想法 · {{标题}}\n{{正文}}\n新版"
	f.TemplateSets = map[string]TemplateSet{"idea": {Default: "a", Items: []NamedTemplate{{"a", "调研", alt}}}}
	f.JournalTemplates = map[string]Journal{"week": {Outlook: "展望 {{周次}}", Reflection: "回顾"}}
	saved := f.clone()
	if err := saved.validateTemplates(); err != nil || saved.templateFor("idea") != alt || saved.templateVariants("idea")[0].Source != base || saved.journalTemplate("week").Reflection != "回顾" {
		t.Fatal(err, saved.TemplateSets)
	}
	delete(saved.TemplateSets, "idea")
	if saved.templateFor("idea") != base || f.templateFor("idea") != alt {
		t.Fatal("base should survive deleting a default")
	}
	for _, bad := range []TemplateSet{
		{Default: "unknown"},
		{Items: []NamedTemplate{{"", "无标识", base}}},
		{Items: []NamedTemplate{{"a", "基础模板", base}}},
		{Items: []NamedTemplate{{"a", "注释", base}, {"a", "副本", alt}}},
		{Items: []NamedTemplate{{"a", "Work", base}, {"b", "work", alt}}},
		{Items: []NamedTemplate{{"a", "无正文", "只有一行"}}},
	} {
		f.TemplateSets["idea"] = bad
		if f.validateTemplates() == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func templateDuplicate(h harness, name string) {
	h.t.Helper()
	h.btn("模板库")
	if err := h.tt.Focus("模板名称"); err != nil {
		h.t.Fatal(err)
	}
	h.tt.Type(name)
	h.settle()
	h.btn("创建副本")
}

func TestNamedTemplateLibraryAndDefault(t *testing.T) {
	h := templateRig(t)
	h.btn("想法")
	templateDuplicate(h, "阅读笔记")
	const src = "笔记 · {{标题}}\n\n{{正文}}\n## {{今天}} · {{周次}}\n\n- 还没想通的问题"
	h.replaceMarkdown(src)
	h.shot("named-editor")
	h.btn("模板库")
	h.btn("设为默认 · 阅读笔记")
	h.shot("named-picker")
	if err := h.tt.Focus("模板名称"); err != nil {
		t.Fatal(err)
	}
	h.tt.Type("课程提纲")
	h.btn("重命名")
	h.btn("模板库")
	h.btn("选用模板 · 基础模板")
	if h.textEdit.drafts["idea"].value() != defaultTemplate("idea") {
		t.Fatal("named edit overwrote base")
	}
	h.btn("保存模板")
	if h.field.templateFor("idea") != src || h.field.TemplateSets["idea"].Items[0].Name != "课程提纲" || len(h.undo) != 1 {
		t.Fatal(h.field.TemplateSets, h.tt.Texts())
	}
	h.writeNew("idea")
	h.settle()
	p := proseActive(t, h)
	if got := p.value().Note; got != "## 2026-12-26 · W52\n\n- 还没想通的问题" {
		t.Fatal(got)
	}
	h.tt.Type("存储")
	h.btn("模板文本")
	if !strings.HasPrefix(h.textEdit.drafts["idea"].value(), "笔记 · 存储\n\n") {
		t.Fatal(h.textEdit.drafts["idea"].value())
	}
	h.btn("返回写作")
	h.btn("保存条目")
	h.openTemplates("idea")
	h.settle()
	h.btn("模板库")
	h.btn("移除模板")
	h.btn("确认移除模板")
	h.btn("保存模板")
	if h.field.templateFor("idea") != defaultTemplate("idea") {
		t.Fatal("did not fall back to base")
	}
}

func TestNamedTemplateHiddenInvalidSourceKeepsAllVariants(t *testing.T) {
	h := templateRig(t)
	templateDuplicate(h, "印象")
	h.replaceMarkdown("还没有占位符")
	h.btn("模板库")
	h.btn("选用模板 · 基础模板")
	h.btn("保存模板")
	if h.modal.Peek() != "templates" || h.textEdit.drafts["track"].value() != "还没有占位符" || !h.hasDraft() || len(h.undo) != 0 {
		t.Fatal("invalid hidden source was lost", h.tt.Texts())
	}
	h.btn("恢复默认")
	h.btn("保存模板")
	if len(h.field.TemplateSets["track"].Items) != 1 {
		t.Fatal("missing copy")
	}
}

func TestNamedTemplateAppendAndSourceSwitch(t *testing.T) {
	h := setup(t)
	const src = "》{{标题}}《\n{{正文}}\n## {{当前标题}} · {{今天}}"
	h.field.TemplateSets = map[string]TemplateSet{"track": {Items: []NamedTemplate{{"notes", "学习提纲", src}}}}
	h.field.entry("mini").Note = "原先内容\r\n第二行"
	original := h.field.entry("mini").Note
	h.writeEntry("mini")
	h.settle()
	p := h.textEdit.prose
	p.sheet.editor.SetTextSelection(0, 4)
	h.btn("模板与手记")
	h.btn("学习提纲")
	h.shot("named-insert")
	h.btn("追加提纲")
	expected := original + "\n\n## Mini-KV · 2026-12-26"
	if p.sheet.text.Peek() != expected || h.field.entry("mini").Note != original {
		t.Fatal("append mutated existing content", p.value())
	}
	h.btn("模板与手记")
	h.btn("学习提纲")
	h.btn("使用此格式")
	if got := h.textEdit.drafts["track"].value(); got != "》Mini-KV《\n"+expected {
		t.Fatal(got)
	}
	h.btn("返回写作")
	if p.sheet.text.Peek() != expected {
		t.Fatal("lost CRLF")
	}
	h.btn("保存条目")
	h.openDesk([]string{"mini", "os"})
	h.settle()
	h.btn("模板与手记")
	h.btn("学习提纲")
	h.btn("追加提纲")
	if got := h.writer.focused.text.Peek(); got != expected+"\n\n## Mini-KV · 2026-12-26" {
		t.Fatal(got)
	}
	if !h.dirty {
		t.Fatal("desk did not record an append")
	}
}

func TestTemplatePeriodExplicitAppendAndUndo(t *testing.T) {
	for _, unit := range []string{"week", "month", "year"} {
		t.Run(unit, func(t *testing.T) {
			h := setup(t)
			h.v.Period, h.v.Pivot = unit, now
			p := h.period()
			before := Journal{Outlook: "## 原先的展望\n\n文字保持不变", Reflection: "回顾一\r\n"}
			h.field.Board.Periods[p.key()] = before
			h.open("week")
			h.settle()
			if h.hasDraft() || h.input.Peek() != before.Outlook || h.body.Peek() != before.Reflection {
				t.Fatal("automatic insertion")
			}
			h.btn("手记模板")
			h.btn("展望提纲")
			h.btn("编辑提纲")
			if err := h.tt.Focus("手记提纲正文"); err != nil {
				t.Fatal(err)
			}
			h.tt.Key(ui.Cmd, ui.KeyA)
			h.tt.Type("从 {{周期开始}} 到 {{周期结束}}")
			h.settle()
			h.btn("保存模板")
			if h.field.Board.Periods[p.key()] != before {
				t.Fatal("template write modified journal")
			}
			h.btn("预览提纲")
			h.shot("period-" + unit)
			h.btn("追加到展望")
			expected := before.Outlook + "\n\n从 " + day(p.start) + " 到 " + day(p.end.AddDate(0, 0, -1))
			if h.input.Peek() != expected || h.body.Peek() != before.Reflection || !h.hasDraft() {
				t.Fatal(h.input.Peek(), h.body.Peek())
			}
			h.tt.Key(ui.Cmd, ui.KeyZ)
			h.settle()
			if h.input.Peek() != before.Outlook {
				t.Fatal("append undo should be atomic", h.input.Peek())
			}
			h.btn("手记模板")
			h.btn(p.name + "报提纲")
			h.btn("追加到" + p.name + "报")
			if !strings.HasPrefix(h.body.Peek(), before.Reflection+"\r\n") {
				t.Fatal(h.body.Peek())
			}
			h.btn("手记模板")
			h.btn("展望提纲")
			h.btn("恢复默认")
			h.btn("保存模板")
			h.btn("关闭手记模板")
			if _, ok := h.field.JournalTemplates[unit]; ok {
				t.Fatal("default should not be stored")
			}
			h.btn("保存手记")
			if !strings.HasPrefix(h.field.Board.Periods[p.key()].Reflection, before.Reflection) {
				t.Fatal(h.field.Board.Periods[p.key()])
			}
		})
	}
}

func TestEntityJournalFromTrackPreservesExistingWords(t *testing.T) {
	h := setup(t)
	key := weekKey(now)
	before := Journal{Outlook: "本周展望", Reflection: "本周回顾"}
	h.field.Board.Periods[key] = before
	h.writeEntry("mini")
	h.settle()
	h.btn("模板与手记")
	h.btn("加入周报")
	if h.modal.Peek() != "week" || h.body.Peek() != "本周回顾\n\n- [[id:mini|Mini-KV]]" || h.input.Peek() != before.Outlook || h.field.Board.Periods[key] != before {
		t.Fatal(h.modal.Peek(), h.body.Peek())
	}
	h.btn("保存手记")
	h.writeEntry("mini")
	h.settle()
	h.btn("模板与手记")
	h.btn("加入周报")
	if strings.Count(h.body.Peek(), "[[id:mini|") != 1 || h.hasDraft() {
		t.Fatal("duplicate journal reference")
	}
	if !slices.Contains(h.field.activities("mini"), "guard") {
		t.Fatal("changed links")
	}
}

func TestTemplatePeriodNarrowDismissal(t *testing.T) {
	h := setup(t)
	h.tt.Resize(346, 548)
	h.open("week")
	h.settle()
	h.btn("手记模板")
	h.btn("编辑提纲")
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("未保存的提纲")
	h.settle()
	h.shot("period-small")
	h.btn("关闭手记模板")
	if !h.tt.HasText("手记模板尚未保存") {
		t.Fatal(h.tt.Texts())
	}
	h.btn("继续改提纲")
	h.btn("插入{{周次}}")
	h.btn("预览提纲")
	if !h.tt.HasText("W52") {
		t.Fatal(h.tt.Texts())
	}
	h.btn("关闭手记模板")
	h.btn("放弃提纲修改")
	if h.hasDraft() {
		t.Fatal("discard retained dirty state")
	}
}
