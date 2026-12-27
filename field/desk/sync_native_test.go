//go:build !js

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Never open a real profile.
func syncTestHome(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData", "APPDATA"} {
		t.Setenv(name, root)
	}
	name, err := deskFile()
	if err != nil || !strings.HasPrefix(name, root+string(os.PathSeparator)) {
		t.Fatal("cannot isolate native storage for test", name, err)
	}
}
func TestSyncRecoveryCheckpoints(t *testing.T) {
	syncTestHome(t)
	f := demo(parseDay("2026-12-26"))
	next := syncApply(t, f, syncTestPlan(t, f, syncAgent(1)))
	if err := syncPersist(f, next, "TEST"); err != nil {
		t.Fatal(err)
	}
	history, bad, err := syncHistory()
	if err != nil || bad != 0 || len(history) != 1 {
		t.Fatal(history, bad, err)
	}
	first := history[0]
	prior, err := syncRecover(first)
	if err != nil || syncFingerprint(prior) != syncFingerprint(f) {
		t.Fatal("unreadable recovery point", err)
	}
	if err = syncPersist(f, next, "stale"); !errors.Is(err, errSyncChanged) {
		t.Fatal("overwrote a concurrent edit", err)
	}
	if err = syncPersist(next, prior, "recover"); err != nil {
		t.Fatal(err)
	}
	stored, err := loadFile()
	if err != nil {
		t.Fatal(err)
	}
	roundtrip, err := decode(stored)
	if err != nil || syncFingerprint(prior) != syncFingerprint(roundtrip) {
		t.Fatal(err)
	}
	old, err := syncBackupPath(first.Key)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(old, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := syncRecover(first); err == nil {
		t.Fatal("restored a corrupt backup")
	}
	if good, bad, err := syncHistory(); err != nil || bad != 1 || len(good) != 1 {
		t.Fatal(good, bad, err)
	}
	if _, err := readSyncBackup("../../unrelated.json"); err == nil {
		t.Fatal("unsafe backup key")
	}
	for range syncRetention + 2 {
		if err = syncBackupField(prior, "rotation"); err != nil {
			t.Fatal(err)
		}
	}
	syncTrimBackups()
	if good, bad, err := syncHistory(); err != nil || bad != 1 || len(good) != syncRetention {
		t.Fatal(len(good), bad, err)
	}
}
func TestSyncUIDropAndConflict(t *testing.T) {
	syncTestHome(t)
	a := fresh(parseDay("2026-12-26"))
	a.persist = true
	tt := ui.NewTester(a.mount, 1190, 830)
	defer tt.Close()
	settle := func() { tt.Advance(300 * time.Millisecond); tt.Frame() }
	settle()
	btn := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatalf("%s: %v %+v", name, err, tt.Texts())
		}
		settle()
	}
	drop := func(doc any) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "archive.json")
		if err := os.WriteFile(path, syncJSON(t, doc), 0600); err != nil {
			t.Fatal(err)
		}
		if !tt.DropFiles(ui.Point{X: 100, Y: 200}, path) {
			t.Fatal("drop rejected")
		}
		settle()
	}
	before := syncFingerprint(a.field)
	batch := syncAgent(1)
	drop(batch)
	if a.modal.Peek() != "sync" || syncFingerprint(a.field) != before {
		t.Fatal(a.modal.Peek())
	}
	btn("保存副本并合并")
	if a.modal.Peek() != "" || a.field.entry("agent/reading/idea") == nil || a.persistedHash != syncFingerprint(a.field) {
		t.Fatal(tt.Texts())
	}
	a.field.entry("agent/reading/idea").Note = "本地"
	a.flush()
	batch.Sequence = 2
	batch.Entries[1].Note = "外部"
	drop(batch)
	btn("下一处冲突")
	if !tt.HasText("本地") || !tt.HasText("外部") {
		t.Fatal(tt.Texts())
	}
	btn("采用归档")
	btn("保存副本并合并")
	if a.field.entry("agent/reading/idea").Note != "外部" || a.persistedHash != syncFingerprint(a.field) {
		t.Fatal(tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if a.field.entry("agent/reading/idea").Note != "本地" || a.field.Sync.Feeds["agent/reading"].Cursor != 1 {
		t.Fatal("undo did not include cursor")
	}
	drop(syncAgent(1))
	btn("返回归档")
	btn("恢复点")
	btn("查看副本")
	btn("确认恢复")
	if a.modal.Peek() != "" {
		t.Fatal(tt.Texts())
	}
	if v := tt.Untracked(); len(v) != 0 {
		t.Fatal(v)
	}
}
