package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func noCreationForm(t *testing.T, h harness) {
	t.Helper()
	if h.modal.Peek() != "textEntry" || h.textEdit == nil || !h.textEdit.creating {
		t.Fatal("creation left the writing scene", h.modal.Peek())
	}
	for _, label := range []string{"转到表单", "文本编辑", "设置回看或截止日"} {
		if _, found := h.tt.Find(label); found {
			t.Fatal("legacy form control", label)
		}
	}
}

func TestProseCreateMetadataAndGraph(t *testing.T) {
	h := setup(t)
	h.tt.Resize(1350, 860)
	before := syncFingerprint(h.field)
	h.writeNew("idea")
	h.settle()
	p := proseActive(t, h)
	noCreationForm(t, h)
	h.tt.Type("复现日志恢复路径")
	h.key(ui.KeyEnter)
	h.tt.Type("从一次普通的写入开始。\n\n## 验证\n\n观察恢复后的数据是否可见。")
	originalText := p.sheet.text.Peek()
	originalBody := p.sheet.editor
	h.btn("切换类型")
	h.shot("create-types")
	h.btn("切换为主线")
	if p.sheet.text.Peek() != originalText || p.sheet.editor != originalBody || p.value().Kind != "track" || !h.tt.Focused("文稿正文") {
		t.Fatal("type change replaced the body editor", p.value())
	}
	h.btn("编辑详情")
	h.shot("create-details")
	h.btn("编辑分组")
	h.btn("分组 · 开源")
	h.btn("编辑详情")
	h.btn("编辑进度")
	if !h.tt.Focused("进度") {
		t.Fatal("field is not ready")
	}
	h.tt.Type("读完 W2")
	h.key(ui.KeyTab)
	if !h.tt.Focused("下一步") {
		t.Fatal("Tab did not advance")
	}
	h.tt.Type("记录崩溃点")
	h.key(ui.KeyEnter)
	h.btn("编辑详情")
	h.btn("编辑截止日期")
	h.shot("create-dates")
	h.btn("截止日期 · 下周一")
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyD)
	h.settle()
	h.btn("编辑回看日期")
	h.btn("回看日期 · 明天")
	h.btn("编辑详情")
	h.btn("编辑回看间隔")
	h.btn("回看间隔 · 7 天")
	h.btn("编辑详情")
	h.btn("收录到集合")
	h.tt.Type("学习主线")
	h.key(ui.KeyEnter)
	if h.work.createIn != "learn" {
		t.Fatal("no collection target", h.work.createIn)
	}
	h.btn("编辑详情")
	h.btn("添加关联")
	h.btn("关系 · 依赖")
	h.tt.Type("Mini-KV")
	h.settle()
	h.shot("create-link")
	h.key(ui.KeyEnter)
	h.queueProseLink("os", "part", true)
	h.queueProseLink("os", "part", true)
	h.settle()
	if len(p.create.links) != 2 || p.create.links[0].Other != "mini" || p.create.links[0].Rel != "requires" {
		t.Fatal(p.create.links)
	}
	if before != syncFingerprint(h.field) || len(h.undo) != 0 {
		t.Fatal("uncommitted editor changed the graph")
	}
	h.shot("create-context")
	h.btn("模板文本")
	noCreationForm(t, h)
	if raw := h.textEdit.drafts["track"].value(); !strings.Contains(raw, "进度：读完 W2\n下一步：记录崩溃点") || !strings.HasSuffix(raw, originalText) {
		t.Fatal("wrong form projection", raw)
	}
	h.btn("返回写作")
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	e := h.field.entry(h.work.lastWritten)
	if e == nil || e.Title != "复现日志恢复路径" || e.Kind != "track" || e.Note != originalText || e.Progress != "读完 W2" || e.Group != "oss" || e.Due != "2026-12-28" || e.Review != "2026-12-27" || e.ReviewEvery != 7 || e.Next != "记录崩溃点" {
		t.Fatal("saved fields", e, h.formError.Peek())
	}
	if !slices.Contains(h.field.collection("learn").Query.Include, e.ID) || len(h.undo) != 1 {
		t.Fatal("missing membership or wrong undo count")
	}
	for _, edge := range []Link{{From: e.ID, To: "mini", Rel: "requires", By: "我"}, {From: "os", To: e.ID, Rel: "part", By: "我"}} {
		if !slices.Contains(h.field.Board.Links, edge) {
			t.Fatal("missing edge", edge, h.field.Board.Links)
		}
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.field.entry(e.ID) != nil || slices.Contains(h.field.collection("learn").Query.Include, e.ID) {
		t.Fatal("undo left part of new entry")
	}
}

func TestProseCreateNamedStarterAndSwitchAcrossKinds(t *testing.T) {
	h := setup(t)
	h.field.TemplateSets = map[string]TemplateSet{
		"idea": {Items: []NamedTemplate{{"pick", "研究札记", "題 · {{标题}}\n{{正文}}\n## {{当前标题}} · {{今天}}\n\n"}}},
		"goal": {Default: "goal", Items: []NamedTemplate{{"goal", "目标分解", "# {{标题}}\n截止日 {{截止日期}}\n{{正文}}\n## 下周推进"}}},
	}
	h.writeNew("idea")
	h.settle()
	p := proseActive(t, h)
	h.tt.Type("观察")
	h.btn("切换模板")
	h.shot("create-template")
	h.btn("使用模板 · 研究札记")
	if p.sheet.text.Peek() != "## 观察 · 2026-12-26\n\n" {
		t.Fatal(p.value())
	}
	h.btn("切换类型")
	h.btn("切换为目标")
	if p.sheet.text.Peek() != "## 下周推进" || p.sheet.title.Peek() != "观察" {
		t.Fatal("untouched starter", p.value())
	}
	h.key(ui.KeyEnter)
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.key(ui.KeyBackspace)
	h.btn("切换类型")
	h.btn("切换为想法")
	if p.sheet.text.Peek() != "" || p.create.currentTemplate().ID != "pick" {
		t.Fatal("cleared outline returned", p.value())
	}
	h.tt.Type("🐾 自己的段落")
	h.btn("切换模板")
	h.btn("使用模板 · 基础模板")
	h.btn("切换类型")
	h.btn("切换为目标")
	if p.sheet.text.Peek() != "🐾 自己的段落" {
		t.Fatal("template stole body", p.value())
	}
	h.btn("模板文本")
	h.replaceMarkdown("# 观察行为\n截止日 2027-01-04\n🐾 自己的段落")
	h.btn("返回写作")
	if p.value().Due != "2027-01-04" {
		t.Fatal("metadata not reflected after raw edit", p.value())
	}
	h.btn("保存条目")
	if e := h.field.entry(h.work.lastWritten); e == nil || e.Kind != "goal" || e.Title != "观察行为" || e.Note != "🐾 自己的段落" || e.Due != "2027-01-04" {
		t.Fatal(e)
	}
}

func TestProseCreateWithTitleIMEAndInvalidDate(t *testing.T) {
	h := setup(t)
	h.newEntry()
	h.kind.Set("activity")
	h.input.Set("阅读课件")
	h.linkedActivity = "course"
	h.when.Set("2026-12-24 15:13")
	h.beginProse()
	h.settle()
	p := proseActive(t, h)
	if !h.hasDraft() || !h.tt.Focused("文稿正文") {
		t.Fatal("prefilled title did not give body focus and protection")
	}
	h.tt.Compose("实", 1)
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	if h.modal.Peek() != "textEntry" || !h.textEdit.composing() {
		t.Fatal("saved before IME confirmed")
	}
	h.tt.Type("实验记录")
	h.btn("编辑详情")
	h.btn("编辑日期时间")
	h.tt.Type("2026-12-3")
	h.key(ui.KeyEscape)
	if p.create.panel.Peek() != "" || h.modal.Peek() != "textEntry" || !h.tt.Focused("文稿正文") {
		t.Fatal("Escape must only collapse the active line", h.modal.Peek(), p.create.panel.Peek())
	}
	h.btn("保存条目")
	if !h.tt.Focused("日期时间") || !h.tt.HasText("时间无效") || len(h.undo) != 0 {
		t.Fatal("invalid time", h.tt.Texts())
	}
	h.tt.Type("2026-12-28 19:32")
	h.key(ui.KeyEnter)
	h.btn("保存条目")
	e := h.field.entry(h.work.lastWritten)
	if e == nil || e.At != "2026-12-28T19:32" || e.Note != "实验记录" || !slices.Contains(h.field.activities("course"), e.ID) {
		t.Fatal("lost timestamp or progress edge", e)
	}
}

func TestProseCreateInlineNarrowLayout(t *testing.T) {
	h := setup(t)
	h.tt.Resize(320, 440)
	h.writeNew("track")
	h.settle()
	h.tt.Type("多次实验后复查读写放大")
	h.key(ui.KeyEnter)
	h.tt.Type(strings.Repeat("第一行\n", 65) + "最后一行")
	h.shot("create-small")
	for _, label := range []string{"文稿标题", "文稿正文", "切换类型", "切换模板", "编辑详情", "模板文本", "保存条目"} {
		r, ok := h.tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.W < 1 || r.H < 1 || r.X+r.W > 321 || r.Y+r.H > 441 {
			t.Fatalf("offscreen %q %v", label, r)
		}
	}
	h.btn("编辑详情")
	h.shot("create-small-details")
	h.btn("编辑进度")
	h.tt.Type("已完成首轮")
	h.shot("create-small-edit")
	h.key(ui.KeyEnter)
	h.tt.Resize(390, 720)
	h.settle()
	h.btn("编辑详情")
	h.btn("添加关联")
	h.shot("create-small-link")
	h.tt.Type("mini")
	h.key(ui.KeyEnter)
	h.btn("模板文本")
	noCreationForm(t, h)
	h.btn("返回写作")
	p := proseActive(t, h)
	if !strings.HasSuffix(p.sheet.text.Peek(), "最后一行") || p.value().Progress != "已完成首轮" || len(p.create.links) != 1 {
		t.Fatal("lost text on resize", p.value())
	}
}

func TestProseExplicitSourceNewCanEnterWriting(t *testing.T) {
	h := setup(t)
	h.newText("idea")
	h.settle()
	noCreationForm(t, h)
	h.tt.Type("启发")
	h.btn("进入写作")
	p := proseActive(t, h)
	if p.value().Title != "启发" || !h.tt.Focused("文稿正文") {
		t.Fatal(p.value())
	}
	h.tt.Type("直接写")
	h.btn("模板文本")
	noCreationForm(t, h)
	h.btn("保存条目")
	if e := h.field.entry(h.work.lastWritten); e == nil || e.Note != "直接写" || e.Title != "启发" {
		t.Fatal(e)
	}
}

func TestProseCreateKeyboardSelectionAndResize(t *testing.T) {
	h := setup(t)
	h.writeNew("idea")
	h.settle()
	p := proseActive(t, h)
	h.tt.Type("键盘操作")
	h.tt.Key(ui.Cmd|ui.Alt, ui.KeyK)
	h.settle()
	h.key(ui.KeyLeft)
	h.key(ui.KeyEnter)
	if p.value().Kind != "goal" || !h.tt.Focused("文稿标题") {
		t.Fatal("could not pick kind by keyboard", p.value())
	}
	h.key(ui.KeyEnter)
	h.tt.Type("第一段")
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyD)
	h.settle()
	h.key(ui.KeyDown)
	h.key(ui.KeyEnter)
	if !h.tt.Focused("下一步") {
		t.Fatal("keyboard details", h.tt.Texts())
	}
	h.tt.Type("复盘")
	h.key(ui.KeyEnter)
	editor := p.sheet.editor
	editor.SetTextSelection(1, 3)
	h.tt.Resize(320, 490)
	h.settle()
	if i, j := editor.TextSelection(); editor != p.sheet.editor || i != 1 || j != 3 || !h.tt.Focused("文稿正文") {
		t.Fatal("resize reset active writer", i, j)
	}
	h.tt.Type("二段")
	h.tt.Resize(1140, 844)
	h.settle()
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if p.value().Note != "第一段" || p.value().Next != "复盘" {
		t.Fatal("resize lost undo", p.value())
	}
	h.btn("保存条目")
	if e := h.field.entry(h.work.lastWritten); e == nil || e.Next != "复盘" || e.Kind != "goal" {
		t.Fatal(e)
	}
}
