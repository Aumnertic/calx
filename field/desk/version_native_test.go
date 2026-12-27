//go:build !js

package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func versionWindow(t *testing.T) harness {
	t.Helper()
	syncTestHome(t)
	h := draftTestWindow(t)
	if err := h.saveVersionPreference(true, defaultVersionCapacity); err != nil {
		t.Fatal(err)
	}
	h.field.entry("mini").Title = "旧标题"
	h.field.entry("mini").Note = "原来第一段\n\n稳定段\n\n原来第三段"
	h.flush()
	next := h.field.clone()
	next.entry("mini").Title = "新标题"
	next.entry("mini").Note = "目前第一段\n\n稳定段\n\n目前第三段"
	if err := h.publishEdit(next); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestVersionOptInAndSourceLabels(t *testing.T) {
	syncTestHome(t)
	h := draftTestWindow(t)
	n := h.field.clone()
	n.entry("mini").Note = "首次改动"
	if err := h.publishEdit(n); err != nil {
		t.Fatal(err)
	}
	if keys, err := versionFiles.ids(); err != nil || len(keys) > 0 {
		t.Fatal(keys, err)
	}
	h.openSettings()
	h.settle()
	h.btn("数据")
	h.settings.scroll.ScrollTo(0, 1600)
	h.settle()
	h.btn("开启版本历史")
	h.shot("version-settings")
	h.key(ui.KeyEscape)
	if !h.versions.pref.Enabled || h.dirty {
		t.Fatal("opt-in must not edit workspace settings")
	}
	n = h.field.clone()
	n.entry("mini").Note = "外部摘要"
	if err := h.publishEditAs(n, "外部导入"); err != nil {
		t.Fatal(err)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	h.settle()
	c := h.loadVersionCatalog("entry/mini", false)
	pts := c.points["entry/mini"]
	if len(pts) != 4 || pts[0].Origin != "重做" || pts[1].Origin != "撤销" || pts[2].Origin != "外部导入" || pts[3].Doc.Entry.Note != "首次改动" {
		t.Fatal(pts)
	}
	if err := h.saveVersionPreference(false, defaultVersionCapacity); err != nil {
		t.Fatal(err)
	}
	n = h.field.clone()
	n.entry("mini").Note = "已暂停"
	if err := h.publishEdit(n); err != nil {
		t.Fatal(err)
	}
	if keys, _ := versionFiles.ids(); len(keys) != 3 {
		t.Fatal(keys)
	}
}

func TestVersionLiveDraftParagraphsAndUndo(t *testing.T) {
	h := versionWindow(t)
	h.writeEntry("mini")
	h.settle()
	h.tt.Type(" 另有未保存的笔记")
	h.settle()
	p := h.textEdit.prose
	before := p.value()
	raw, _ := loadFile()
	h.btn("版本历史")
	h.btn("版本 · 2")
	h.shot("version-compare")
	h.btn("勾选片段 · 2")
	h.btn("复制片段")
	if h.tt.Clipboard() != "原来第一段\n\n" {
		t.Fatal(h.tt.Clipboard())
	}
	h.btn("恢复所选")
	h.btn("取消操作")
	if p.value() != before {
		t.Fatal("cancel changed document")
	}
	h.btn("恢复所选")
	h.btn("应用历史片段")
	if !strings.HasPrefix(p.value().Note, "原来第一段") || !strings.HasSuffix(p.value().Note, "另有未保存的笔记") || p.value().Title != before.Title {
		t.Fatal(p.value(), h.tt.Texts())
	}
	h.btn("撤销恢复")
	if p.value() != before {
		t.Fatal("did not restore the draft")
	}
	h.btn("勾选片段 · 2")
	h.btn("恢复所选")
	h.btn("应用历史片段")
	h.btn("关闭版本历史")
	after, _ := loadFile()
	if !bytes.Equal(raw, after) || !h.hasDraft() {
		t.Fatal("unexpected workspace commit")
	}
	h.btn("保存条目")
	c := h.loadVersionCatalog("entry/mini", false)
	if got := c.points["entry/mini"][0].Origin; got != "恢复历史片段" {
		t.Fatal(got)
	}
}

func TestVersionDeskRawAndJournalTargets(t *testing.T) {
	h := versionWindow(t)
	h.openDesk([]string{"mini", "os"})
	h.settle()
	h.btn("版本历史")
	h.btn("选择全部")
	h.btn("恢复所选")
	h.btn("应用历史片段")
	h.btn("关闭版本历史")
	if h.writer.docs[0].title.Peek() != "旧标题" || h.writer.docs[1].dirty() || !h.hasDraft() {
		t.Fatal("wrong target")
	}
	h.key(ui.KeyEscape)
	h.btn("放弃")
	h.editText("mini")
	h.settle()
	h.btn("版本历史")
	h.btn("勾选片段 · 1")
	h.btn("恢复所选")
	h.btn("应用历史片段")
	h.btn("关闭版本历史")
	got, err := h.textEdit.read()
	if err != nil || got.Title != "旧标题" || got.Note != h.field.entry("mini").Note {
		t.Fatal(got, err)
	}
	h.key(ui.KeyEscape)
	h.btn("放弃")
	h.v.Period = "month"
	h.v.Pivot = now
	key := h.period().key()
	next := h.field.clone()
	next.Board.Periods[key] = Journal{Outlook: "展望", Reflection: "原来的结论"}
	if err = h.publishEdit(next); err != nil {
		t.Fatal(err)
	}
	next = h.field.clone()
	next.Board.Periods[key] = Journal{Outlook: "展望", Reflection: "现在的结论"}
	if err = h.publishEdit(next); err != nil {
		t.Fatal(err)
	}
	h.open("week")
	h.settle()
	h.input.Set("未保存的展望")
	h.settle()
	h.btn("版本历史")
	h.btn("版本 · 2")
	h.shot("version-journal")
	h.btn("勾选片段 · 2")
	h.btn("恢复所选")
	h.btn("应用历史片段")
	h.btn("关闭版本历史")
	if h.body.Peek() != "原来的结论" || h.input.Peek() != "未保存的展望" || h.field.Board.Periods[key].Reflection != "现在的结论" {
		t.Fatal("journal state lost")
	}
}

func TestVersionArchiveCheckpointsAndCleaning(t *testing.T) {
	h := versionWindow(t)
	if err := syncBackupField(h.field, "手动备份"); err != nil {
		t.Fatal(err)
	}
	c := h.loadVersionCatalog("entry/mini", false)
	if len(c.points["entry/mini"]) != 2 {
		t.Fatal("eager checkpoint load")
	}
	h.openVersionHistory()
	h.settle()
	h.btn("载入恢复点")
	h.shot("version-catalog")
	if err := h.tt.Focus("检索本机历史"); err != nil {
		t.Fatal(err)
	}
	h.tt.Type("entry/mini")
	h.settle()
	h.btn("文稿历史 · entry/mini")
	h.tt.Resize(360, 604)
	h.settle()
	h.shot("version-small")
	if !h.tt.HasText("恢复点 · 手动备份") {
		t.Fatal(h.tt.Texts())
	}
	h.btn("所有文稿")
	h.btn("清理版本")
	h.btn("确认清理版本")
	if keys, _ := versionFiles.ids(); len(keys) > 0 {
		t.Fatal("history was not cleared")
	}
	checkpoints, bad, err := syncHistory()
	if err != nil || bad != 0 || len(checkpoints) != 1 {
		t.Fatal("cleared other data", err)
	}
	if !h.versions.pref.Enabled {
		t.Fatal("clearing toggled the preference")
	}
}

func TestVersionBudgetFailureAndRevocation(t *testing.T) {
	h := versionWindow(t)
	other := draftTestWindow(t)
	h2 := other.state
	if len(h2.versions.warning.Peek()) != 0 || !h2.versions.pref.Enabled {
		t.Fatal("preference did not persist")
	}
	for _, issue := range other.tt.OwnedWrites() {
		if strings.Contains(issue, "draft_box.go") || strings.Contains(issue, "version_storage.go") {
			t.Fatal(issue)
		}
	}
	if err := h.saveVersionPreference(true, 1400); err != nil {
		t.Fatal(err)
	}
	for _, note := range []string{"一", "二", "三"} {
		n := h.field.clone()
		n.entry("mini").Note = note
		if err := h.publishEdit(n); err != nil {
			t.Fatal(err)
		}
	}
	c := h.loadVersionCatalog("", false)
	if c.size > 1400 || len(c.points["entry/mini"]) == 0 {
		t.Fatal(c.size, c.points)
	}
	next := h.field.clone()
	next.entry("mini").Note = strings.Repeat("大", 2400)
	if err := h.publishEdit(next); err != nil || h.readErr != "" || h.versions.warning.Peek() == "" || h.field.entry("mini").Note != next.entry("mini").Note {
		t.Fatal("history failure blocked workspace", err, h.readErr)
	}
	if err := h.saveVersionPreference(false, defaultVersionCapacity); err != nil {
		t.Fatal(err)
	}
	d := entryVersion(*h.field.entry("os"), false)
	err := h2.versions.write(versionBatch{ID: draftUniqueID(), At: time.Now(), Format: versionFormat, Origin: "另一个窗口", Changes: []versionPair{{After: d}}})
	if err == nil || h2.versions.pref.Enabled {
		t.Fatal("ignored opt out")
	}
	if err = versionFiles.write(draftUniqueID(), []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if got := h.loadVersionCatalog("", false); got.skipped != 1 {
		t.Fatal("invalid file accepted")
	}
	if _, err := versionFiles.read("../../../desk"); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}
