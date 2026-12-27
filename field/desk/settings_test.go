//go:build !js

package main

import (
	"bytes"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSettingsDataRoundTrip(t *testing.T) {
	f := empty()
	if b := mustJSON(t, f); bytes.Contains(b, []byte("\"settings\"")) {
		t.Fatal("empty preferences changed workspace bytes")
	}
	d := makePreferences(&f)
	d.Preferences = Preferences{Compact: true, HideCounts: true, HideDate: true, ReducedMotion: true}
	d.home.switchCard("learn")
	d.home.shift("community", -1)
	d.period.setOverride("learn", "摘要", "名称顺序")
	d.apply(&f)
	reopened, err := decode(mustJSON(t, f))
	if err != nil || !makePreferences(&reopened).equal(d) {
		t.Fatal(err, reopened.Settings)
	}
	if f.Views["field"][0].ID != "community" || f.card("field", "learn") != nil || f.card("week", "learn").Projection != "摘要" || f.collection("learn").Projection != "进度" {
		t.Fatal("leaked a view override")
	}
	orig := makePreferences(&f)
	d = orig.clone()
	d.period.switchCard("learn")
	d.period.switchCard("learn")
	if !d.equal(orig) {
		t.Fatal("toggling lost the override")
	}
	d.defaultView(&f, false)
	if !slices.Equal(d.home.visible(), empty().Views["field"]) || !slices.Equal(d.period.visible(), orig.period.visible()) || d.Preferences != orig.Preferences {
		t.Fatal("reset crossed view boundary")
	}
	f.Collections = f.Collections[1:]
	d.defaultView(&f, false)
	if d.home.find("learn") >= 0 {
		t.Fatal("reset resurrected a deleted collection")
	}
}

func TestSettingsDraft(t *testing.T) {
	f := personal()
	d := makePreferences(&f)
	p := preferenceState{initial: d, history: []preferenceDraft{d}}
	p.update(func(d *preferenceDraft) { d.home.shift("learn", -1) })
	if p.index != 0 {
		t.Fatal("moving past an edge created history")
	}
	p.update(func(d *preferenceDraft) { d.home.shift("learn", 1) })
	if p.initial.home[0].ID != "learn" || f.Views["field"][0].ID != "learn" {
		t.Fatal("history points at a later draft")
	}
	p.index = 0
	p.update(displayControls[0].toggle)
	if p.index != 1 || len(p.history) != 2 || !p.current().Compact || p.current().home[0].ID != "learn" {
		t.Fatal("edits after undo left a redo branch")
	}
	for range 100 {
		p.update(displayControls[0].toggle)
	}
	if p.index != 79 || len(p.history) != 80 || !p.dirty() {
		t.Fatal("draft history limit")
	}
}

func TestSettingsEditing(t *testing.T) {
	h := setup(t)
	h.field = personal()
	h.refresh()
	h.tt.Resize(1170, 785)
	h.settle()
	before := syncFingerprint(h.field)
	h.tt.Key(ui.Cmd, ui.KeyComma)
	h.settle()
	if h.modal.Peek() != "settings" || !h.tt.HasText("紧凑间距") {
		t.Fatal(h.tt.Texts())
	}
	h.shot("settings")
	h.btn("紧凑间距")
	h.btn("显示成员数")
	h.btn("显示首页日期")
	h.btn("减少动态效果")
	h.shot("settings-compact")
	if h.settings.current().Preferences != (Preferences{Compact: true, HideCounts: true, HideDate: true, ReducedMotion: true}) {
		t.Fatal(h.settings.current())
	}
	h.btn("恢复默认显示")
	if h.dirty || h.settings.current().Preferences != (Preferences{}) {
		t.Fatal("did not reset")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if !h.dirty || !h.settings.current().Compact {
		t.Fatal("local undo")
	}
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	h.settle()
	if h.dirty || h.settings.current().Compact {
		t.Fatal("local redo")
	}
	h.btn("撤销设置")
	h.btn("管理首页集合")
	h.shot("settings-layout")
	h.btn("学习主线")
	h.shot("settings-card")
	h.btn("字段 · 摘要")
	h.btn("排序 · 名称顺序")
	h.btn("学习主线")
	h.btn("下移「学习主线」")
	h.btn("隐藏「开源与社区」")
	h.btn("显示「待办」")
	if !h.dirty || syncFingerprint(h.field) != before {
		t.Fatal("edited live data")
	}
	h.btn("保存设置")
	if h.modal.Peek() != "" || len(h.undo) != 1 || !h.field.Settings.Compact || h.field.Views["field"][1] != (Card{ID: "learn", Projection: "摘要", Sort: "名称顺序"}) || h.field.card("field", "community") != nil || h.field.card("field", "todos") == nil || h.field.card("week", "learn").Projection != "本周次数" {
		t.Fatal(h.field.Views, h.field.Settings, len(h.undo))
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if syncFingerprint(h.field) != before {
		t.Fatal("save was not a single undoable edit")
	}
}

func TestSettingsNavigation(t *testing.T) {
	h := setup(t)
	h.tt.Key(ui.Cmd, ui.KeyComma)
	h.settle()
	h.btn("工具")
	h.shot("settings-tools")
	h.btn("快捷键")
	h.shot("settings-keys")
	h.btn("整理")
	if !h.tt.HasText("逐个选择") {
		t.Fatal(h.tt.Texts())
	}
	h.tt.Key(ui.Cmd, ui.KeyF)
	h.settle()
	if !h.tt.Focused("搜索设置") {
		t.Fatal("focus shortcut")
	}
	h.tt.Type("Cmd K")
	h.settle()
	if !h.tt.HasText("搜索条目和集合") {
		t.Fatal(h.tt.Texts())
	}
	h.btn("清除搜索")
	h.tt.Type("紧凑")
	h.settle()
	h.btn("紧凑间距")
	h.btn("工具")
	h.btn("实体模板")
	if h.modal.Peek() != "settings" || h.settings.pending != "templates" {
		t.Fatal(h.modal.Peek(), h.settings.pending)
	}
	h.shot("settings-leave")
	h.btn("留在设置")
	h.key(ui.KeyEscape)
	h.btn("继续编辑")
	if !h.settings.current().Compact {
		t.Fatal("continue lost draft")
	}
	h.btn("实体模板")
	h.btn("放弃并继续")
	if h.modal.Peek() != "templates" || h.field.Settings.Compact {
		t.Fatal(h.modal.Peek())
	}
	h.key(ui.KeyEscape)
	h.tt.Key(ui.Cmd, ui.KeyComma)
	h.settle()
	h.btn("工具")
	h.btn("还没写下一步的想法")
	if !h.typing.Peek() || len(h.query.rules) != 2 || !h.query.rules[1].negative {
		t.Fatal(h.v, h.query.rules)
	}
}

func TestSettingsNarrow(t *testing.T) {
	h := setup(t)
	h.tt.Resize(371, 710)
	h.settle()
	h.tt.Key(ui.Cmd, ui.KeyComma)
	h.settle()
	h.shot("settings-phone")
	h.btn("集合")
	h.btn("周期视图")
	h.btn("本周动态")
	h.shot("settings-phone-override")
	h.btn("字段 · 简洁")
	h.btn("恢复默认")
	if h.dirty {
		t.Fatal("reset did not match initial view")
	}
	h.tt.Resize(320, 530)
	h.settle()
	h.btn("显示")
	h.btn("紧凑间距")
	h.shot("settings-tiny")
	h.btn("保存设置")
	if !h.field.Settings.Compact {
		t.Fatal("could not save on narrow screen")
	}
}

func TestSettingsBackup(t *testing.T) {
	syncTestHome(t)
	h := setup(t)
	h.persist = true
	h.tt.Key(ui.Cmd, ui.KeyComma)
	h.settle()
	h.btn("显示成员数")
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	raw, err := loadFile()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := decode(raw)
	if err != nil || !saved.Settings.HideCounts {
		t.Fatal(err, saved.Settings)
	}
	h.tt.Key(ui.Cmd, ui.KeyComma)
	h.settle()
	h.btn("数据")
	h.shot("settings-data")
	h.btn("立即备份")
	h.btn("查看恢复点")
	if h.modal.Peek() != "sync" || h.syncUI.tab != "history" || len(h.syncUI.backups) != 1 {
		t.Fatal(h.modal.Peek(), h.syncUI)
	}
	f, err := syncRecover(h.syncUI.backups[0])
	if err != nil || syncFingerprint(f) != syncFingerprint(saved) {
		t.Fatal("backup lost preferences", err)
	}
}

func TestSettingsEntryPoints(t *testing.T) {
	h := setup(t)
	for _, tc := range []struct{ phrase, mode string }{{"设置", "settings"}, {"模板", "templates"}, {"操作与备份", "help"}} {
		choices := h.commandChoices(tc.phrase)
		if len(choices) != 1 || choices[0].key != tc.mode {
			t.Fatal(tc.phrase, choices)
		}
		h.tt.Key(ui.Cmd, ui.KeyK)
		h.settle()
		h.tt.Type(">" + tc.phrase)
		h.key(ui.KeyEnter)
		if h.modal.Peek() != tc.mode {
			t.Fatal(tc.phrase, h.modal.Peek(), h.find.Peek())
		}
		h.key(ui.KeyEscape)
	}
	h.do("help", "")
	if h.modal.Peek() != "settings" {
		t.Fatal("gear entry")
	}
	h.btn("数据")
	h.btn("操作与备份")
	if h.modal.Peek() != "help" {
		t.Fatal("legacy help entry")
	}
}

func TestSettingsHiddenCardsSurviveReopen(t *testing.T) {
	h := setup(t)
	original := h.field.card("field", "learn")
	original.Sort = "名称顺序"
	original.Projection = "摘要"
	h.field.Templates = map[string]string{"idea": "# {{标题}}\n{{正文}}"}
	before := syncFingerprint(h.field)
	for _, action := range []string{"隐藏", "显示"} {
		h.tt.Key(ui.Cmd, ui.KeyComma)
		h.settle()
		h.btn("管理首页集合")
		h.btn(action + "「学习主线」")
		h.btn("保存设置")
		if h.modal.Peek() != "" {
			t.Fatal(h.tt.Texts())
		}
		reopened, err := decode(mustJSON(t, h.field))
		if err != nil {
			t.Fatal(err)
		}
		h.field = reopened
		if action == "隐藏" {
			if h.field.Settings.Hidden == nil || h.field.card("field", "learn") != nil || h.field.card("week", "learn") == nil {
				t.Fatal("missing hidden settings")
			}
		}
	}
	if syncFingerprint(h.field) != before {
		t.Fatal("hiding changed other data", h.field.Settings, h.field.Views, h.field.Templates)
	}
	// Hiding through the collection editor uses the same path as the card menu.
	h.field.setCard("week", "learn", false)
	h.field.setCard("field", "learn", false)
	h.field = h.field.clone()
	h.field.setCard("week", "learn", true)
	h.field.setCard("field", "learn", true)
	if syncFingerprint(h.field) != before {
		t.Fatal("menu lost positions or overrides")
	}
	h.field.setCard("field", "learn", false)
	h.edited = "learn"
	h.open("deleteCollection")
	h.settle()
	h.btn("移除集合")
	if h.field.Settings.Hidden != nil || h.field.collection("learn") != nil || h.field.card("week", "learn") != nil {
		t.Fatal("deleted card retained a reference")
	}
}

func TestSettingsSaveFailureRetainsDraft(t *testing.T) {
	syncTestHome(t)
	h := setup(t)
	h.persist = true
	h.flush()
	h.tt.Key(ui.Cmd, ui.KeyComma)
	h.settle()
	h.btn("紧凑间距")
	h.btn("实体模板")
	before := syncFingerprint(h.field)
	other := h.field.clone()
	other.entry("mini").Title = "其他窗口的改动"
	if err := writeFile(mustJSON(t, other)); err != nil {
		t.Fatal(err)
	}
	h.btn("保存并继续")
	if h.modal.Peek() != "settings" || h.settings.pending != "" || !h.settings.dirty() || !h.settings.current().Compact || h.settings.initial.Compact || h.settings.notice == "" || len(h.undo) != 0 || syncFingerprint(h.field) != before {
		t.Fatal("write failure lost the draft", h.modal.Peek(), h.settings.notice)
	}
	h.shot("settings-conflict")
	h.btn("复制草稿")
	copied, err := decode([]byte(h.tt.Clipboard()))
	if err != nil || !copied.Settings.Compact || syncFingerprint(h.field) != before {
		t.Fatal("export did not preserve draft", err)
	}
	h.tt.FailClipboard(errSyncChanged)
	h.btn("数据")
	h.btn("复制工作区 JSON")
	h.settle()
	if !h.tt.HasText("无法写入剪贴板") {
		t.Fatal("clipboard failure not reported", h.tt.Texts())
	}
	h.btn("保存设置")
	raw, err := loadFile()
	if err != nil {
		t.Fatal(err)
	}
	stored, err := decode(raw)
	if err != nil || syncFingerprint(stored) != syncFingerprint(other) || !h.settings.dirty() || h.modal.Peek() != "settings" {
		t.Fatal("retry overwrote another writer", err)
	}
}

func TestSettingsCollectionSearch(t *testing.T) {
	h := setup(t)
	h.do("help", "")
	h.btn("集合")
	h.btn("周期视图")
	h.tt.Key(ui.Cmd, ui.KeyF)
	h.tt.Type("本周动态")
	h.settle()
	h.btn("隐藏「本周动态」")
	h.btn("清除搜索")
	h.btn("首页")
	if h.field.card("week", "weeklog") == nil || !h.settings.current().home.equal(h.settings.initial.home) {
		t.Fatal("edited wrong view")
	}
	h.btn("取消")
	h.btn("放弃")
	if h.field.card("week", "weeklog") == nil || len(h.undo) > 0 || h.modal.Peek() != "" {
		t.Fatal("cancel changed workspace")
	}
}

func TestSettingsNarrowLeave(t *testing.T) {
	h := setup(t)
	h.tt.Resize(320, 530)
	h.settle()
	h.tt.Key(ui.Cmd, ui.KeyComma)
	h.settle()
	h.btn("紧凑间距")
	h.btn("工具")
	h.btn("实体模板")
	h.shot("settings-phone-leave")
	h.btn("保存并继续")
	if !h.field.Settings.Compact || h.modal.Peek() != "templates" {
		t.Fatal("did not commit before opening template", h.modal.Peek())
	}
}
