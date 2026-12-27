//go:build !js

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Every caller isolates HOME before constructing a persistent window.
func draftTestWindow(t *testing.T) harness {
	t.Helper()
	path, err := deskFile()
	if err != nil || !strings.HasPrefix(path, os.TempDir()) && !strings.HasPrefix(path, "/private"+os.TempDir()) {
		t.Fatal("expected a temporary profile", path)
	}
	a := loadWorkspace()
	if a.persistedHash == "" {
		a.field = demo(now)
		a.flush()
		if a.readErr != "" {
			t.Fatal(a.readErr)
		}
	}
	a.today = now
	a.v.Week = monday(now)
	// The startup reminder poll must use the date chosen by this harness,
	// even when the test machine crosses midnight during a restart.
	tt := ui.NewTester(func() { a.mountWithWallClock(func() time.Time { return a.today }) }, 1280, 814)
	tt.Frame()
	t.Cleanup(func() {
		if v := tt.Untracked(); len(v) != 0 {
			t.Errorf("untracked reads: %v", v)
		}
		tt.Close()
	})
	return harness{a, tt, t}
}

func draftTestRecords(t *testing.T, n int) []storedDraft {
	t.Helper()
	rows, rejected, err := listLocalDrafts()
	if err != nil || len(rows) != n || rejected != 0 {
		t.Fatalf("expected %d drafts, got %d and %d unreadable (%v)", n, len(rows), rejected, err)
	}
	return rows
}
func draftTestWait(h harness) { h.tt.Advance(draftQuietTime + time.Millisecond*55); h.tt.Frame() }

func TestDraftBoxOptInQuietPeriodAndClose(t *testing.T) {
	syncTestHome(t)
	h := draftTestWindow(t)
	before, _ := loadFile()
	h.writeEntry("mini")
	h.settle()
	h.tt.Type("没有选择存草稿")
	draftTestWait(h)
	if h.checkpointForClose() {
		t.Fatal("opted in by default")
	}
	if _, err := localDraftRoot(false); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("created a draft directory while disabled", err)
	}
	h.key(ui.KeyEscape)
	h.btn("放弃")
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	h.writeEntry("mini")
	h.settle()
	h.tt.Type(" 本机草稿")
	h.tt.Advance(100 * time.Millisecond)
	draftTestRecords(t, 0)
	draftTestWait(h)
	first := draftTestRecords(t, 1)[0]
	if first.Draft.Mode != "prose" || !strings.Contains(first.Draft.Document.Note, "本机草稿") {
		t.Fatal(first.Draft)
	}
	h.tt.Type("最后几个字")
	if !h.checkpointForClose() {
		t.Fatal("close did not flush last change", h.draftBox.warning.Peek())
	}
	last := draftTestRecords(t, 1)[0]
	if last.ID != first.ID || !strings.HasSuffix(last.Draft.Document.Note, "最后几个字") {
		t.Fatal(last.Draft)
	}
	current, _ := loadFile()
	if !bytes.Equal(before, current) || len(h.undo) > 0 {
		t.Fatal("checkpoint edited workspace")
	}
	h.btn("保存条目")
	draftTestRecords(t, 0)
	if h.hasDraft() {
		t.Fatal("published document is still a draft")
	}
}

func TestDraftBoxSourceAndNestedTemplateAreIndependent(t *testing.T) {
	syncTestHome(t)
	h := draftTestWindow(t)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	h.writeEntry("mini")
	h.settle()
	h.tt.Type(" 翻到模板")
	draftTestWait(h)
	before := draftTestRecords(t, 1)[0]
	h.btn("模板文本")
	h.tt.Type(" 继续写作")
	draftTestWait(h)
	raw := draftTestRecords(t, 1)[0]
	if raw.ID != before.ID || raw.Draft.Mode != "textEntry" || !raw.Draft.FromProse || !strings.Contains(raw.Draft.Sheets[0].Text, "继续写作") {
		t.Fatal(raw.Draft)
	}
	h.btn("编辑模板")
	h.replaceMarkdown("# {{标题}}\n{{正文}}\n## 替换后的提纲")
	h.btn("想法")
	h.replaceMarkdown("想法：{{标题}}\n{{正文}}")
	draftTestWait(h)
	pair := draftTestRecords(t, 2)
	i := slices.IndexFunc(pair, func(r storedDraft) bool { return r.Draft.Mode == "templates" })
	if i < 0 || len(pair[i].Draft.Sheets) != 2 {
		t.Fatal("nested editor dropped a draft", pair)
	}
	h.btn("保存模板")
	if kept := draftTestRecords(t, 1)[0]; kept.ID != before.ID {
		t.Fatal("saving templates erased the parent")
	}
	h.btn("返回写作")
	draftTestWait(h)
	if kept := draftTestRecords(t, 1)[0]; kept.ID != before.ID || kept.Draft.Mode != "prose" {
		t.Fatal("mode switch forked or lost parent")
	}
	h.btn("保存条目")
	draftTestRecords(t, 0)
}

func TestDraftBoxDeskRestoresHiddenDraftsAndFocus(t *testing.T) {
	syncTestHome(t)
	h := draftTestWindow(t)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	h.openDesk([]string{"mini", "os", "course"})
	h.settle()
	h.tt.Type("第一份未保存的内容")
	h.btn("切换文稿")
	h.btn("打开文稿 · course")
	h.tt.Type("第三份未保存的内容")
	h.btn("阅读预览 · os")
	draftTestWait(h)
	d := draftTestRecords(t, 1)[0]
	if len(d.Draft.Sheets) != 3 || d.Draft.Sheets[1].Text != "" || d.Draft.Sheets[1].Changed {
		t.Fatal("unexpected clean document body", d.Draft)
	}
	other := draftTestWindow(t)
	if err := other.recoverLocalDraft(d, false); err != nil {
		t.Fatal(err)
	}
	other.settle()
	w := other.writer
	if w == nil || len(w.docs) != 3 || !w.docs[1].reading || w.focused.id != "os" || !w.split || !strings.Contains(w.docs[0].text.Peek(), "第一份未保存的内容") || !strings.Contains(w.docs[2].text.Peek(), "第三份未保存的内容") {
		t.Fatal("bad recovery", w)
	}
	other.btn("保存全部")
	if len(other.undo) != 1 || !strings.Contains(other.field.entry("mini").Note, "第一份未保存的内容") {
		t.Fatal("did not publish recovered sheets")
	}
	if kept := draftTestRecords(t, 1)[0]; kept.ID != d.ID {
		t.Fatal("one window erased another window's draft")
	}
}

func TestDraftBoxJournalPeriodsAndTwoWindows(t *testing.T) {
	syncTestHome(t)
	h := draftTestWindow(t)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	h.v.Period = "month"
	h.v.Pivot = now
	h.open("week")
	h.settle()
	h.input.Set("本月展望")
	h.body.Set("本月回顾")
	draftTestWait(h)
	other := draftTestWindow(t)
	other.v.Period = "year"
	other.v.Pivot = now
	other.open("week")
	other.settle()
	other.body.Set("全年回顾")
	draftTestWait(other)
	rows := draftTestRecords(t, 2)
	i := slices.IndexFunc(rows, func(d storedDraft) bool { return d.Draft.Period == "month/2026-12-01" })
	if i < 0 || rows[i].ID == rows[1-i].ID || rows[1-i].Draft.Period != "year/2026-01-01" {
		t.Fatal(rows)
	}
	recovered := draftTestWindow(t)
	if err := recovered.recoverLocalDraft(rows[i], false); err != nil {
		t.Fatal(err)
	}
	recovered.settle()
	if recovered.period().key() != rows[i].Draft.Period || recovered.body.Peek() != "本月回顾" || recovered.input.Peek() != "本月展望" || !recovered.hasDraft() {
		t.Fatal(recovered.period())
	}
	if err := h.setDraftBoxEnabled(false); err != nil {
		t.Fatal(err)
	}
	other.body.Set("已停用，不继续写入")
	if err := other.flushLocalDrafts(); !errors.Is(err, errDraftDisabled) {
		t.Fatal("another window ignored disabled setting", err)
	}
	for _, record := range draftTestRecords(t, 2) {
		if strings.Contains(record.Draft.markdown(), "不继续写入") {
			t.Fatal("continued saving after opt-out")
		}
	}
}

func TestDraftBoxStorageRejectsCorruptionAndLinks(t *testing.T) {
	syncTestHome(t)
	dir, err := localDraftRoot(true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	id := draftUniqueID()
	if err = dir.WriteFile(id+".json", []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	name := draftUniqueID() + ".json"
	target := filepath.Join(t.TempDir(), "unrelated")
	if err = os.WriteFile(target, []byte("unrelated data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(target, filepath.Join(dir.Name(), name)); err != nil {
		t.Fatal(err)
	}
	if records, bad, err := listLocalDrafts(); err != nil || len(records) != 0 || bad != 2 {
		t.Fatal(records, bad, err)
	}
	if _, err := draftStorageRead("../desk"); !errors.Is(err, errDraftKey) {
		t.Fatal(err)
	}
	if err := draftStorageWrite("../desk", []byte("bad")); !errors.Is(err, errDraftKey) {
		t.Fatal(err)
	}
}

func TestDraftBoxSettingsManagerAndTrash(t *testing.T) {
	syncTestHome(t)
	h := draftTestWindow(t)
	h.openSettings()
	h.settle()
	h.btn("数据")
	h.settings.scroll.ScrollTo(0, 1000)
	h.settle()
	h.shot("draft-settings")
	h.btn("启用本机草稿箱")
	if h.dirty || !h.draftBox.enabled.Peek() {
		t.Fatal("local opt-in edited workspace settings")
	}
	h.btn("打开草稿箱")
	if h.modal.Peek() != "draftBox" {
		t.Fatal(h.modal.Peek(), h.tt.Texts())
	}
	h.btn("关闭草稿箱")
	h.writeEntry("mini")
	h.settle()
	h.tt.Type(" 跟踪缓存淘汰的三个问题")
	h.key(ui.KeyEscape)
	h.btn("放弃")
	first := draftTestRecords(t, 1)[0]
	if !first.Trashed {
		t.Fatal("discard did not retain a recoverable trash record")
	}
	h.openDraftBox()
	h.settle()
	h.btn("废稿")
	h.btn("查看草稿 · " + first.ID)
	h.shot("draft-trash")
	h.btn("复制草稿")
	if !strings.Contains(h.tt.Clipboard(), "缓存淘汰") {
		t.Fatal("missing body in clipboard")
	}
	h.btn("恢复草稿")
	h.btn("草稿")
	h.btn("查看草稿 · " + first.ID)
	h.shot("draft-detail")
	h.btn("继续编辑")
	if !h.textEdit.writing() || !h.hasDraft() || !strings.Contains(h.textEdit.prose.value().Note, "缓存淘汰") {
		t.Fatal("did not restore")
	}
	h.btn("保存条目")
	if !strings.Contains(h.field.entry("mini").Note, "缓存淘汰") {
		t.Fatal("not published")
	}
	h.openDraftBox()
	h.settle()
	h.btn("查看草稿 · " + first.ID)
	h.btn("废弃草稿")
	h.btn("废稿")
	h.btn("查看草稿 · " + first.ID)
	h.btn("彻底删除")
	h.btn("取消删除")
	draftTestRecords(t, 1)
	h.btn("彻底删除")
	h.btn("确认彻底删除")
	draftTestRecords(t, 0)
}

func TestDraftBoxConflictForkAndNarrow(t *testing.T) {
	syncTestHome(t)
	h := draftTestWindow(t)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	h.writeEntry("mini")
	h.settle()
	h.tt.Type(" 我写的草稿")
	draftTestWait(h)
	original := draftTestRecords(t, 1)[0]
	next := h.field.clone()
	next.entry("mini").Note = "另一窗口保存的内容"
	if err := writeFile(syncJSON(t, next)); err != nil {
		t.Fatal(err)
	}
	recovered := draftTestWindow(t)
	if err := recovered.recoverLocalDraft(original, false); err == nil {
		t.Fatal("restored stale draft over newer content")
	}
	recovered.openDraftBox()
	recovered.settle()
	recovered.btn("查看草稿 · " + original.ID)
	recovered.shot("draft-conflict")
	recovered.tt.Resize(355, 568)
	recovered.settle()
	recovered.shot("draft-small")
	recovered.btn("正式内容")
	if !recovered.tt.HasText("另一窗口保存的内容") {
		t.Fatal(recovered.tt.Texts())
	}
	recovered.btn("保留两版")
	if !recovered.hasDraft() || recovered.textEdit == nil || !recovered.textEdit.creating || len(recovered.field.Board.Entries) != len(next.Board.Entries) {
		t.Fatal("fork published immediately")
	}
	recovered.btn("保存条目")
	if recovered.field.entry("mini").Note != "另一窗口保存的内容" || len(recovered.field.Board.Entries) != len(next.Board.Entries)+1 {
		t.Fatal("fork changed existing entry")
	}
	if !strings.Contains(recovered.field.Board.Entries[len(next.Board.Entries)].Note, "我写的草稿") {
		t.Fatal("fork did not preserve content")
	}
}

func TestDraftBoxRecoveryOfRawTemplateAndFileHandoff(t *testing.T) {
	syncTestHome(t)
	h := draftTestWindow(t)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	h.writeEntry("mini")
	h.settle()
	h.btn("模板文本")
	h.replaceMarkdown("标题行此时还没写完\n{{正文}}")
	draftTestWait(h)
	record := draftTestRecords(t, 1)[0]
	resumed := draftTestWindow(t)
	resumed.openDraftBox()
	resumed.settle()
	resumed.btn("查看草稿 · " + record.ID)
	resumed.btn("继续编辑")
	if resumed.modal.Peek() != "textEntry" || resumed.textEdit.writing() || resumed.textEdit.drafts["track"].value() != "标题行此时还没写完\n{{正文}}" || !resumed.hasDraft() {
		t.Fatal("lost invalid source text")
	}
	resumed.replaceMarkdown("# 新标题\n\n分组：学习\n进度：W5\n下一步：待定\n\n正文")
	resumed.btn("实体文件")
	draftTestWait(resumed)
	rows := draftTestRecords(t, 2)
	index := slices.IndexFunc(rows, func(s storedDraft) bool { return s.Draft.Mode == "file" })
	if index < 0 || !strings.Contains(rows[index].Draft.markdown(), "title: 新标题") {
		t.Fatal(rows)
	}
	third := draftTestWindow(t)
	if err := third.recoverLocalDraft(rows[index], false); err != nil {
		t.Fatal(err)
	}
	third.settle()
	if third.modal.Peek() != "file" || !strings.Contains(third.sourceFile.text(), "title: 新标题") || !strings.Contains(third.sourceFile.text(), "progress: W5") || !third.hasDraft() {
		t.Fatal(third.tt.Texts())
	}
}

func TestDraftBoxReviewRestoresSeparateWeeksAndPendingDecisions(t *testing.T) {
	syncTestHome(t)
	h := draftTestWindow(t)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	h.openReviewAt(now)
	h.settle()
	r := h.review
	before := syncFingerprint(h.field)
	r.drafts[0].text.Set("这周看了 WAL。")
	draftTestWait(h)
	item := draftTestRecords(t, 1)[0]
	if item.Draft.Mode != "review" || item.Draft.Sheets[0].Text != "这周看了 WAL。" {
		t.Fatal(item.Draft)
	}
	r.drafts[1].text.Set("下周跑一次恢复测试。")
	draftTestWait(h)
	next := draftTestRecords(t, 1)[0]
	if next.Draft.Sheets[1].Text != "下周跑一次恢复测试。" || next.ID != item.ID {
		t.Fatal("second field not observed")
	}
	r.toggleTray("mini")
	r.restoreCarryDraft([]CarryDecision{{ID: "draft-follow", EntryID: "mini", Week: r.data.week.key(), Action: "follow", At: "2026-12-26T13:00", Reason: "下一周继续"}})
	draftTestWait(h)
	saved := draftTestRecords(t, 1)[0]
	if len(saved.Draft.Review.Pending) != 1 || !strings.Contains(saved.Draft.markdown(), "下一周继续") {
		t.Fatal(saved.Draft)
	}
	other := draftTestWindow(t)
	if err := other.recoverLocalDraft(saved, false); err != nil {
		t.Fatal(err)
	}
	other.settle()
	if other.review.drafts[0].text.Peek() != "这周看了 WAL。" || other.review.drafts[1].text.Peek() != "下周跑一次恢复测试。" || !slices.Equal(other.review.tray, r.tray) || !slices.Equal(other.review.carryDraft(), r.carryDraft()) {
		t.Fatal("lost pending state")
	}
	if !other.hasDraft() || syncFingerprint(other.field) != before || len(other.undo) != 0 {
		t.Fatal("recovery changed workspace")
	}
	other.field.Carry = append(other.field.Carry, CarryDecision{ID: "another-window"})
	if !saved.Draft.conflict(&other.field) {
		t.Fatal("missed changed carry decision")
	}
}

func TestDraftBoxPeriodReviewUsesSelectedMonth(t *testing.T) {
	syncTestHome(t)
	h := draftTestWindow(t)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	h.openCalendarReview("month", parseDay("2027-02-18"))
	h.settle()
	h.input.Set("二月展望")
	h.body.Set("二月回顾")
	draftTestWait(h)
	rows := draftTestRecords(t, 1)
	if d := rows[0].Draft; d.Mode != "week" || d.Period != "month/2027-02-01" {
		t.Fatal(d)
	}
	other := draftTestWindow(t)
	if err := other.recoverLocalDraft(rows[0], false); err != nil {
		t.Fatal(err)
	}
	other.settle()
	if other.period().key() != "month/2027-02-01" || other.input.Peek() != "二月展望" || other.body.Peek() != "二月回顾" {
		t.Fatal(other.tt.Texts())
	}
}
