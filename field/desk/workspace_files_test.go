package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWorkspaceFileRoundTrips(t *testing.T) {
	f := personal()
	f.CalendarSearches = []CalendarSearch{{ID: "ask", Name: "会议", Text: "组会", Window: "week", Kinds: 5, IncludeDone: true}}
	f.Directions = map[string][]string{"week/2026-12-21": {"direction", "mini"}}
	f.Tray = []string{"os", "exchange"}
	f.WeekPlans = []WeekPlan{{Week: "2026-12-28", Subject: "exchange", Minutes: 210, Window: "afternoon", Weekdays: 31, Note: "市集\n"}}
	f.TemplateSets = map[string]TemplateSet{"track": {Default: "variant", Items: []NamedTemplate{{ID: "variant", Name: "学习报告", Source: "# {{标题}}\n\n{{正文}}\n"}}}}
	keys := entityFileKeys(&f)
	seen := map[string]bool{}
	orig := syncFingerprint(f)
	for _, k := range keys {
		if seen[entityFileName(k)] {
			t.Fatal("name collision", k)
		}
		seen[entityFileName(k)] = true
		doc, err := workspaceFileText(&f, k)
		if err != nil {
			t.Fatal(k, err)
		}
		if identity, err := workspaceFileIdentity(doc); err != nil || identity != k {
			t.Fatalf("%v identity %v %v %s", k, identity, err, doc)
		}
		out, err := stageWorkspaceFile(&f, k, doc)
		if err != nil || syncFingerprint(out) != orig || syncFingerprint(f) != orig {
			t.Fatalf("roundtrip %v: %v\n%s", k, err, doc)
		}
		updated, err := stageWorkspaceFile(&f, k, strings.Replace(doc, "---\n", "---\n# 测试注释\n", 1))
		if err != nil {
			t.Fatalf("%v comments %v\n%s", k, err, doc)
		}
		copyBack, _ := workspaceFileText(&updated, k)
		if !strings.Contains(copyBack, "# 测试注释") {
			t.Fatal(k, copyBack)
		}
		updated.FileHeaders = nil
		if syncFingerprint(updated) != orig {
			t.Fatal("format changed model", k, doc)
		}
	}
	if len(keys) < 42 {
		t.Fatal("not enough actual file types", len(keys))
	}
}
func TestWorkspaceFileConfigChanges(t *testing.T) {
	f := personal()
	f.WeekPlans = []WeekPlan{{Week: "2026-12-28", Subject: "exchange", Minutes: 210, Window: "afternoon", Weekdays: 31, Note: "市集"}}
	f.CalendarSearches = []CalendarSearch{{ID: "ask", Name: "上午", Window: "week", Kinds: 5}}
	f.Directions = map[string][]string{"week/2026-12-21": {"mini", "os"}}
	change := func(token, before, after string) {
		t.Helper()
		k := fileTokenKey(token)
		src, err := workspaceFileText(&f, k)
		if err != nil || !strings.Contains(src, before) {
			t.Fatal(token, err, src)
		}
		out, err := stageWorkspaceFile(&f, k, strings.Replace(src, before, after, 1))
		if err != nil {
			t.Fatalf("%s: %v\n%s", token, err, src)
		}
		raw, _ := json.Marshal(out)
		f, err = decode(raw)
		if err != nil {
			t.Fatal(token, err)
		}
	}
	change("settings/workspace", "theme: dark", "theme: light")
	change("theme/light", "---\nkind: theme\nid: light\n---\n", "---\nkind: theme\nid: light\n---\n:root { --today: #3c5d5b; }")
	change("view/field", "collection: learn", "collection: check")
	change("calendar-search/ask", "name: 上午", "name: 下午")
	change("template/idea", "{{正文}}", "{{正文}}\n## 来源")
	change("plan/2026-12-28/exchange", "minutes: 210", "minutes: 180")
	change("directions/week/2026-12-21", "- os", "- rust")
	if f.Settings.Theme != "light" || !strings.Contains(f.Settings.LightThemeCSS, "3c5d5b") || f.Views["field"][0].ID != "check" || f.CalendarSearches[0].Name != "下午" || !strings.Contains(f.templateFor("idea"), "来源") || f.WeekPlans[0].Minutes != 180 || !slices.Contains(f.Directions["week/2026-12-21"], "rust") {
		t.Fatal("metadata edit not mapped")
	}
	for _, bad := range []string{"  unknown: true", "  theme: light", "  compact: false", "  other: &x [x,y]"} {
		k := fileTokenKey("settings/workspace")
		raw, _ := workspaceFileText(&f, k)
		if _, err := stageWorkspaceFile(&f, k, strings.Replace(raw, "data:\n", "data:\n"+bad+"\n", 1)); err == nil {
			t.Fatal(bad)
		}
	}
}
func TestSourceEditorDirectAndTemplate(t *testing.T) {
	h := canvasRig(t)
	h.enter("mini")
	h.settle()
	h.key(ui.KeyE)
	if h.modal.Peek() != "file" || !h.tt.Focused("文件源码") || h.hasDraft() {
		t.Fatal(h.modal.Peek(), h.hasDraft(), h.tt.Texts())
	}
	if h.tt.HasText("转到表单") || h.tt.HasText("编辑主线") {
		t.Fatal("unexpected legacy form")
	}
	h.shot("source-edit")
	h.tt.Type("Mini-KV · 第二周")
	h.settle()
	h.btn("字段")
	h.btn("定位 progress")
	h.tt.Type("W2D3")
	h.settle()
	h.shot("source-fields")
	h.btn("预览")
	h.shot("source-preview")
	h.btn("关联")
	h.tt.Type("OS101")
	h.settle()
	h.shot("source-choose")
	h.btn("插入关联 os")
	h.btn("比较修改")
	h.shot("source-diff")
	if !h.hasDraft() || len(h.undo) != 0 {
		t.Fatal("premature mutation")
	}
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	e := h.field.entry("mini")
	if h.modal.Peek() != "" || e.Title != "Mini-KV · 第二周" || e.Progress != "W2D3" || !slices.ContainsFunc(h.field.adjacent("mini"), func(x Adj) bool { return x.ID == "os" }) {
		t.Fatal(h.modal.Peek(), h.tt.Texts(), e)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.field.entry("mini").Progress != "" || h.field.entry("mini").Title != "Mini-KV" {
		t.Fatal("failed undo")
	}
	h.key(ui.KeyE)
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("---\nkind: track\nid: mini\ntitle: 示例\nat: 2026-12-26\nreview: 2026-02-31\n---\n保留草稿")
	h.settle()
	h.btn("保存文件")
	if h.modal.Peek() != "file" || h.sourceFile.status.Peek().err == nil || !h.hasDraft() {
		t.Fatal("invalid field saved")
	}
	h.shot("source-problem")
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "discard" {
		t.Fatal("no confirmation", h.modal.Peek(), h.sourceFile.panel.Peek(), h.tt.Focused("文件源码"))
	}
	h.btn("继续编辑")
	if !strings.Contains(h.sourceFile.text(), "保留草稿") {
		t.Fatal("lost source")
	}
	h.key(ui.KeyEscape)
	h.btn("放弃")
}
func TestSourceEditorCreateAndNavigate(t *testing.T) {
	h := canvasRig(t)
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyO)
	h.settle()
	if h.modal.Peek() != "files" {
		t.Fatal(h.modal.Peek())
	}
	h.tt.Type("OS101")
	h.key(ui.KeyEnter)
	if h.modal.Peek() != "file" || h.sourceFile.key.ID != "os" {
		t.Fatal("open from browser", h.modal.Peek())
	}
	h.tt.Type("OS 周记")
	h.btn("保存文件")
	if h.modal.Peek() != "files" || h.field.entry("os").Title != "OS 周记" {
		t.Fatal("return to files", h.modal.Peek(), h.tt.Texts())
	}
	h.dismiss()
	h.settle()
	h.createWorkspaceFile("collection")
	h.settle()
	h.tt.Type("跟读")
	h.settle()
	h.btn("保存文件")
	if h.v.Page != "collection" || h.field.collection(h.v.ID).Title != "跟读" {
		t.Fatal("new collection", h.v, h.tt.Texts())
	}
	h.key(ui.KeyE)
	if h.modal.Peek() != "file" || h.sourceFile.key.Kind != "collection" {
		t.Fatal("open collection", h.v, h.modal.Peek())
	}
	h.tt.Resize(360, 665)
	h.settle()
	h.shot("source-small")
	h.btn("预览")
	h.shot("source-small-preview")
	h.btn("关闭辅助栏")
	h.tt.Type("跟读日志")
	h.settle()
	h.btn("保存文件")
	if h.field.collection(h.v.ID).Title != "跟读日志" {
		t.Fatal("mobile save", h.field.collection(h.v.ID), h.tt.Texts())
	}
}
func TestSourceEditorLinkInsertion(t *testing.T) {
	for _, links := range []string{"", "links: []\n", "links:\n  - to: rust\n    rel: related\n", "links: [{to: rust, rel: related}]\n"} {
		src := "---\nkind: track\nid: mini\ntitle: 主题\nat: 2026-12-26\n" + links + "---\n# links: []"
		start, end, value, err := insertLinkText(src, "os", "related")
		if err != nil {
			t.Fatal(links, err)
		}
		s := src[:start] + value + src[end:]
		f := personal()
		out, err := applyEntityDocument(&f, entityFileKey{"track", "mini"}, s)
		if err != nil || !strings.Contains(out.entry("mini").Note, "# links") || !slices.ContainsFunc(out.adjacent("mini"), func(x Adj) bool { return x.ID == "os" }) {
			t.Fatal(err, s)
		}
	}
}

func TestSourceWritingRoundTrip(t *testing.T) {
	h := canvasRig(t)
	h.enter("mini")
	h.settle()
	h.key(ui.KeyE)
	src := strings.Replace(h.sourceFile.text(), "title: Mini-KV", "title: Mini-KV  # 保留这一行\nnext: 读日志", 1)
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type(src)
	h.settle()
	h.btn("编辑正文")
	if !h.tt.Focused("文稿正文") || h.modal.Peek() != "textEntry" || len(h.undo) > 0 {
		t.Fatal("source to prose", h.modal.Peek(), h.tt.Texts())
	}
	h.tt.Type("再验证一次")
	if err := h.tt.Focus("文稿标题"); err != nil {
		t.Fatal(err)
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("记录 #1: 存储")
	h.btn("返回文件")
	if h.modal.Peek() != "file" || h.field.entry("mini").Next != "" {
		t.Fatal("intermediate save")
	}
	text := h.sourceFile.text()
	if !strings.Contains(text, "# 保留这一行") || !strings.HasSuffix(text, "再验证一次") {
		t.Fatal(text)
	}
	h.btn("编辑正文")
	if !h.tt.Focused("文稿标题") {
		t.Fatal("lost title focus across source switch")
	}
	if err := h.tt.Focus("文稿正文"); err != nil {
		t.Fatal(err)
	}
	h.tt.Type("🦀")
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	e := h.field.entry("mini")
	if e.Next != "读日志" || e.Title != "记录 #1: 存储" || !strings.HasSuffix(e.Note, "再验证一次🦀") || len(h.undo) != 1 {
		t.Fatal(e, h.modal.Peek(), h.tt.Texts())
	}
	h.key(ui.KeyE)
	if !strings.Contains(h.sourceFile.text(), "# 保留这一行") {
		t.Fatal("lost source comments", h.sourceFile.text())
	}
}
func TestSourceWritingPendingTitleAndLinks(t *testing.T) {
	h := canvasRig(t)
	h.logActivity("mini", "2026-12-26")
	h.settle()
	h.tt.Type("手写一段新的活动")
	h.key(ui.KeyEnter)
	h.tt.Type("检查记录")
	h.btn("实体文件")
	if h.modal.Peek() != "file" || !h.hasDraft() || !strings.Contains(h.sourceFile.text(), "to: mini") {
		t.Fatal("missing link", h.modal.Peek(), h.tt.Texts())
	}
	k := h.sourceFile.key
	h.btn("保存文件")
	if h.field.entry(k.ID) == nil || h.field.entry(k.ID).Title != "手写一段新的活动" || !slices.Contains(h.field.activities("mini"), k.ID) {
		t.Fatal(k, h.modal.Peek(), h.tt.Texts())
	}
}
func TestSourceJournalAndCollectionDrafts(t *testing.T) {
	h := canvasRig(t)
	h.open("week")
	h.settle()
	h.tt.Type("下周继续")
	h.btn("手记文件")
	if h.modal.Peek() != "file" || h.sourceFile.key.Kind != "journal" || !strings.Contains(h.sourceFile.text(), "下周继续") {
		t.Fatal(h.tt.Texts())
	}
	h.btn("保存文件")
	h.collectionForm("learn")
	h.settle()
	h.btn("编辑集合文件")
	if h.modal.Peek() != "file" || h.sourceFile.key.Kind != "collection" {
		t.Fatal(h.tt.Texts())
	}
	h.tt.Type("存储课程")
	h.btn("保存文件")
	if h.field.collection("learn").Title != "存储课程" {
		t.Fatal(h.tt.Texts())
	}
}
