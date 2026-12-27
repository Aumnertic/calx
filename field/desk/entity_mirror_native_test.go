//go:build darwin || linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func mirrorTestField(t *testing.T) (*Field, entityFileKey, string) {
	t.Helper()
	syncTestHome(t)
	f := empty()
	k := entityFileKey{"idea", "../fresh/A"}
	f.Board.Entries = []Entry{
		{ID: k.ID, Kind: k.Kind, Title: "同名", Note: "一段正文 · ✍️\n\n原稿", At: "2026-12-26"},
		{ID: "../fresh/a", Kind: "idea", Title: "同名", At: "2026-12-26"},
		{ID: "target", Kind: "track", Title: "项目", At: "2026-12-10"},
		{ID: "event", Kind: "event", Title: "会议", At: "2026-12-26T10:00"},
	}
	f.Board.Periods["week/2026-12-21"] = Journal{Outlook: "本周", Reflection: "复盘\n\n## 后续"}
	f.Board.Links = []Link{{From: k.ID, To: "target", Rel: "part"}}
	dir, err := mirrorDirectory()
	if err != nil {
		t.Fatal(err)
	}
	return &f, k, filepath.Join(dir, entityFileName(k))
}

func mirrorTestSave(t *testing.T, f *Field) {
	t.Helper()
	raw := syncJSON(t, f)
	if _, err := decode(raw); err != nil {
		t.Fatal("invalid fixture", err)
	}
	if err := writeFile(raw); err != nil {
		t.Fatal(err)
	}
}

func mirrorTestSync(t *testing.T, f *Field, written int, conflicts ...entityFileKey) {
	t.Helper()
	mirrorTestSave(t, f)
	before := syncFingerprint(f)
	r, err := syncEntityMirror(f)
	if err != nil || r.Written != written || r.Unchanged != len(entityFileKeys(f))-written-len(conflicts) || !slices.Equal(r.Conflicts, conflicts) {
		t.Fatalf("sync report %+v, error %v, want %d writes and conflicts %v", r, err, written, conflicts)
	}
	if syncFingerprint(f) != before {
		t.Fatal("sync changed in-memory model")
	}
}

func mirrorTestStat(t *testing.T, path string) os.FileInfo {
	t.Helper()
	i, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func mirrorTestWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func mirrorTestRead(t *testing.T, k entityFileKey) string {
	t.Helper()
	got, err := readEntityMirror(k)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestEntityMirrorSnapshotAndIncrementalWrites(t *testing.T) {
	f, k, path := mirrorTestField(t)
	dir := filepath.Dir(path)
	if r, err := syncEntityMirror(f); err != nil || r.Written+r.Unchanged+len(r.Conflicts) != 0 {
		t.Fatal("uncommitted model should not sync", r, err)
	}
	if _, err := os.Lstat(filepath.Dir(dir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("auto-created a workspace", err)
	}
	if err := restoreMissingEntityMirror(k, f); err == nil {
		t.Fatal("restored unsaved model")
	}

	keys := entityFileKeys(f)
	mirrorTestSync(t, f, len(keys))
	if f.byID != nil {
		t.Fatal("changed caller's private index")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != len(keys) {
		t.Fatal("unexpected files", len(files), err)
	}
	original := map[string]os.FileInfo{}
	for _, key := range keys {
		target := filepath.Join(dir, entityFileName(key))
		original[target] = mirrorTestStat(t, target)
		if original[target].Mode().Perm()&0077 != 0 {
			t.Fatal("document is not private", target)
		}
		got := mirrorTestRead(t, key)
		want, err := workspaceFileText(f, key)
		if err != nil || got != want {
			t.Fatal("file doesn't match source", key, err)
		}
		id, err := workspaceFileIdentity(got)
		if err != nil || id != key {
			t.Fatal("invalid identity", id, key, err)
		}
	}
	indexPath := filepath.Join(filepath.Dir(dir), mirrorIndexName)
	original[indexPath] = mirrorTestStat(t, indexPath)
	mirrorTestSync(t, f, 0)
	for target, before := range original {
		if after := mirrorTestStat(t, target); !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
			t.Fatal("rewrote unchanged file", target)
		}
	}

	f.Board.Entries[0].Title = "重命名"
	mirrorTestSync(t, f, 1)
	if !strings.Contains(mirrorTestRead(t, k), "重命名") || os.SameFile(original[path], mirrorTestStat(t, path)) {
		t.Fatal("rename did not update same destination")
	}
	f.Board.Links = append(f.Board.Links, Link{From: k.ID, To: "event", Rel: "related", Proposed: true})
	mirrorTestSync(t, f, 0)
	f.Board.Links[1].Proposed = false
	mirrorTestSync(t, f, 1)
	if !strings.Contains(mirrorTestRead(t, k), "event") {
		t.Fatal("missing new outgoing link")
	}
	f.Schedules = map[string]Schedule{"event": {End: "2026-12-26T10:30", Location: "图书馆"}}
	f.Board.Periods["week/2026-12-21"] = Journal{Outlook: "阅读", Reflection: "回来写"}
	f.Collections[0].Title = "主线变更"
	f.Settings.Theme = "light"
	f.Templates = map[string]string{"idea": "标题 {{标题}}\n{{正文}}\n## 思考"}
	mirrorTestSync(t, f, 5)
	mirrorTestSync(t, f, 0)
}

func TestEntityMirrorChangedExternallyAndExplicitAcceptance(t *testing.T) {
	f, k, path := mirrorTestField(t)
	mirrorTestSync(t, f, len(entityFileKeys(f)))
	orig := mirrorTestRead(t, k)
	changed := strings.Replace(orig, "原稿", "外稿", 1)
	stamp := mirrorTestStat(t, path).ModTime()
	mirrorTestWrite(t, path, changed)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	mirrorTestSync(t, f, 0, k)
	f.Board.Entries[0].Note = "新版本"
	mirrorTestSync(t, f, 0, k)
	if mirrorTestRead(t, k) != changed {
		t.Fatal("external edit was overwritten")
	}
	later := changed + "\n又改了"
	mirrorTestWrite(t, path, later)
	if err := acceptEntityMirror(k, changed, f); !errors.Is(err, errEntityMirrorConflict) {
		t.Fatal("stale confirmation accepted", err)
	}
	if mirrorTestRead(t, k) != later {
		t.Fatal("overwrote second save")
	}
	if err := acceptEntityMirror(k, later, f); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(mirrorTestRead(t, k), "新版本") {
		t.Fatal("explicit save failed")
	}
	mirrorTestSync(t, f, 0)
	wrong := mirrorTestRead(t, entityFileKey{"track", "target"})
	mirrorTestWrite(t, path, wrong)
	if err := acceptEntityMirror(k, wrong, f); !errors.Is(err, errEntityMirrorConflict) {
		t.Fatal("accepted wrong identity", err)
	}
	mirrorTestSync(t, f, 0, k)
	if mirrorTestRead(t, k) != wrong {
		t.Fatal("foreign document changed")
	}
}

func TestEntityMirrorEquivalentSpellingAndComments(t *testing.T) {
	f, k, path := mirrorTestField(t)
	mirrorTestSync(t, f, len(entityFileKeys(f)))
	orig := mirrorTestRead(t, k)
	annotated := strings.Replace(orig, "---\n", "---\n# 保留我\n", 1)
	mirrorTestWrite(t, path, annotated)
	before := mirrorTestStat(t, path)
	mirrorTestSync(t, f, 0)
	mirrorTestSync(t, f, 0)
	if !os.SameFile(before, mirrorTestStat(t, path)) || mirrorTestRead(t, k) != annotated {
		t.Fatal("rewrote equivalent file")
	}
	f.Board.Entries[0].Note += "\n另一段"
	mirrorTestSync(t, f, 0, k)
	if mirrorTestRead(t, k) != annotated {
		t.Fatal("discarded unimported comments")
	}
	accepted, err := stageWorkspaceFile(f, k, annotated)
	if err != nil {
		t.Fatal(err)
	}
	mirrorTestSave(t, &accepted)
	if err = acceptEntityMirror(k, annotated, &accepted); err != nil {
		t.Fatal(err)
	}
	accepted.Board.Entries[0].Note += "\n新正文"
	mirrorTestSync(t, &accepted, 1)
	if after := mirrorTestRead(t, k); after != annotated+"\n新正文" {
		t.Fatal("lost imported spelling", after)
	}
}

func TestEntityMirrorMissingRestoreAndBin(t *testing.T) {
	f, k, path := mirrorTestField(t)
	mirrorTestSync(t, f, len(entityFileKeys(f)))
	initial := mirrorTestRead(t, k)
	if err := os.Rename(path, path+".moved"); err != nil {
		t.Fatal(err)
	}
	mirrorTestSync(t, f, 0, k)
	if _, err := readEntityMirror(k); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("resurrected deleted file", err)
	}
	mirrorTestWrite(t, path, "外部文件")
	if err := restoreMissingEntityMirror(k, f); !errors.Is(err, errEntityMirrorConflict) {
		t.Fatal("restored over existing file", err)
	}
	if mirrorTestRead(t, k) != "外部文件" {
		t.Fatal("damaged external file")
	}
	if err := os.Rename(path, path+".external"); err != nil {
		t.Fatal(err)
	}
	if err := restoreMissingEntityMirror(k, f); err != nil {
		t.Fatal(err)
	}
	if mirrorTestRead(t, k) != initial {
		t.Fatal("did not restore expected bytes")
	}
	f.Bin = map[string]string{k.ID: "2026-12-26"}
	mirrorTestSync(t, f, 0)
	if mirrorTestRead(t, k) != initial {
		t.Fatal("bin removed document")
	}
	if err := acceptEntityMirror(k, initial, f); err == nil {
		t.Fatal("accepted inactive document")
	}
	mirrorTestWrite(t, path, initial+"\n归档后外部编辑")
	f.Bin = nil
	mirrorTestSync(t, f, 0, k)
	if !strings.HasSuffix(mirrorTestRead(t, k), "归档后外部编辑") {
		t.Fatal("lost edit made while in bin")
	}
	dir := filepath.Dir(path)
	if err := os.Rename(dir, dir+"-moved"); err != nil {
		t.Fatal(err)
	}
	mirrorTestSync(t, f, 0, entityFileKeys(f)...)
	if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("moved directory recreated without consent", err)
	}
	if err := restoreMissingEntityMirror(k, f); err != nil {
		t.Fatal(err)
	}
	if mirrorTestRead(t, k) != initial {
		t.Fatal("explicit restore to new folder failed")
	}
}

func TestEntityMirrorStaleWindowAndBlockedWrites(t *testing.T) {
	f, k, path := mirrorTestField(t)
	mirrorTestSync(t, f, len(entityFileKeys(f)))
	orig := mirrorTestRead(t, k)
	f.Board.Entries[0].Note = "尚未保存"
	if _, err := syncEntityMirror(f); !errors.Is(err, errSyncChanged) {
		t.Fatal("synced stale view", err)
	}
	if err := acceptEntityMirror(k, orig, f); !errors.Is(err, errSyncChanged) {
		t.Fatal("manual stale model accepted", err)
	}
	mirrorTestSave(t, f)
	if err := withEntityMirror(f, func(_ *entityMirror) error {
		_, err := syncEntityMirror(f)
		return err
	}); !errors.Is(err, errSyncChanged) {
		t.Fatal("another mirror already held the directory lock", err)
	}
	if err := os.Chmod(path, 0400); err != nil {
		t.Fatal(err)
	}
	if _, err := syncEntityMirror(f); !errors.Is(err, os.ErrPermission) {
		t.Fatal("read-only target was replaced", err)
	}
	if mirrorTestRead(t, k) != orig {
		t.Fatal("blocked write changed file")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	mirrorTestSync(t, f, 1)
	indexPath := filepath.Join(filepath.Dir(filepath.Dir(path)), mirrorIndexName)
	index, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	previous := mirrorTestRead(t, k)
	f.Board.Entries[0].Note = "又改了一次"
	mirrorTestSave(t, f)
	mirrorTestWrite(t, indexPath, strings.Replace(string(index), "Checksum", "Invalid", 1))
	if _, err := syncEntityMirror(f); err == nil {
		t.Fatal("ignored corrupted index")
	}
	if mirrorTestRead(t, k) != previous {
		t.Fatal("changed document despite broken index")
	}
	if err := os.Rename(indexPath, indexPath+".bad"); err != nil {
		t.Fatal(err)
	}
	mirrorTestSync(t, f, 0, k)
	if mirrorTestRead(t, k) != previous {
		t.Fatal("missing index allowed overwrite")
	}
}

func TestEntityMirrorPreexistingForeignFile(t *testing.T) {
	f, k, path := mirrorTestField(t)
	mirrorTestSave(t, f)
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	mirrorTestWrite(t, path, "先到的文件，尚未导入")
	mirrorTestSync(t, f, len(entityFileKeys(f))-1, k)
	mirrorTestSync(t, f, 0, k)
	if mirrorTestRead(t, k) != "先到的文件，尚未导入" {
		t.Fatal("clobbered unknown file")
	}
	// Copying a complete workspace into a fresh directory should adopt an
	// equivalent document without modifying its inode or spelling.
	model, err := workspaceFileText(f, k)
	if err != nil {
		t.Fatal(err)
	}
	equivalent := strings.Replace(model, "---\n", "---\n# imported separately\n", 1)
	mirrorTestWrite(t, path, equivalent)
	stat := mirrorTestStat(t, path)
	mirrorTestSync(t, f, 0)
	if !os.SameFile(stat, mirrorTestStat(t, path)) || mirrorTestRead(t, k) != equivalent {
		t.Fatal("didn't adopt compatible file")
	}
}

func TestEntityMirrorRefusesLinks(t *testing.T) {
	for _, kind := range []string{"app", "entities", "lock", "desk", "ledger", "symlink", "hardlink", "directory"} {
		t.Run(kind, func(t *testing.T) {
			f, k, path := mirrorTestField(t)
			mirrorTestSave(t, f)
			desk, err := deskFile()
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Dir(path)
			outside := t.TempDir()
			other := filepath.Join(outside, "other.md")
			mirrorTestWrite(t, other, "原件不应修改")
			createLink := func(target, link string) {
				t.Helper()
				if err := os.Symlink(target, link); err != nil {
					t.Fatal(err)
				}
			}
			switch kind {
			case "app", "desk":
				target := desk
				if kind == "app" {
					target = filepath.Dir(desk)
				}
				if err := os.Rename(target, target+"-moved"); err != nil {
					t.Fatal(err)
				}
				createLink(target+"-moved", target)
			case "entities":
				createLink(outside, dir)
			case "lock":
				createLink(other, desk+".lock")
			case "ledger":
				createLink(other, filepath.Join(filepath.Dir(dir), mirrorIndexName))
			default:
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				switch kind {
				case "symlink":
					createLink(other, path)
				case "directory":
					if err := os.Mkdir(path, 0700); err != nil {
						t.Fatal(err)
					}
				case "hardlink":
					if err := os.Link(other, path); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := readEntityMirror(k); !errors.Is(err, errEntityMirrorConflict) {
					t.Fatal("read through link or directory", err)
				}
				if err := restoreMissingEntityMirror(k, f); !errors.Is(err, errEntityMirrorConflict) {
					t.Fatal("wrote over link or directory", err)
				}
			}
			r, err := syncEntityMirror(f)
			if err == nil && !slices.Contains(r.Conflicts, k) {
				t.Fatal("unsafe path accepted", r)
			}
			if got, err := os.ReadFile(other); err != nil || string(got) != "原件不应修改" {
				t.Fatal("damaged outside file", err)
			}
			if list, err := os.ReadDir(outside); err != nil || len(list) != 1 {
				t.Fatal("wrote outside directory", list, err)
			}
		})
	}
}

func TestEntityMirrorPublishChecksOriginalEvenWhenRevisionMatches(t *testing.T) {
	root := t.TempDir()
	dir, err := openMirrorRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	file := "record.md"
	publish := func(text string, expected *mirrorSnapshot) (mirrorSnapshot, error) {
		return mirrorPublishChecked(dir, file, text, expected, func() error { return nil })
	}
	old, err := publish("first", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := publish("should not appear", nil); !errors.Is(err, errEntityMirrorConflict) {
		t.Fatal("exclusive create clobbered existing file", err)
	}
	mirrorTestWrite(t, filepath.Join(root, file), "later")
	if _, err := publish("new", &old); !errors.Is(err, errEntityMirrorConflict) {
		t.Fatal("stale write succeeded", err)
	}
	// Simulate an intervening save that the initial stat could not
	// distinguish. The displaced inode must be verified and rolled back.
	old.rev, err = mirrorStatAt(dir, file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := publish("new", &old); !errors.Is(err, errEntityMirrorConflict) {
		t.Fatal("displaced file wasn't rechecked", err)
	}
	if got, err := mirrorRead(dir, file); err != nil || got.text != "later" {
		t.Fatal("rollback failed", got.text, err)
	}
	if list, err := os.ReadDir(root); err != nil || len(list) != 1 {
		t.Fatal("staging file leaked after rollback", list, err)
	}
}

func TestEntityMirrorAllowsMainSaveAndResumesInterruptedExport(t *testing.T) {
	f, k, _ := mirrorTestField(t)
	mirrorTestSync(t, f, len(entityFileKeys(f)))
	second := entityFileKey{f.Board.Entries[1].Kind, f.Board.Entries[1].ID}
	before := mirrorTestRead(t, second)
	f.Board.Entries[0].Note = "临时版本 A"
	f.Board.Entries[1].Note = "临时版本 B"
	mirrorTestSave(t, f)
	newer := *f
	newer.Board.Entries = slices.Clone(f.Board.Entries)
	newer.Board.Entries[0].Note = "保存后的 A"
	newer.Board.Entries[1].Note = "保存后的 B"
	err := withEntityMirror(f, func(m *entityMirror) error {
		if written, err := m.syncOne(k); err != nil || !written {
			t.Fatal("first update", written, err)
		}
		// Commit a newer main file while the slower writer is fsyncing
		// its second document. It must have priority over the mirror.
		name := entityFileName(second)
		old, err := mirrorRead(m.files, name)
		if err != nil {
			t.Fatal(err)
		}
		next, err := workspaceFileText(f, second)
		if err != nil {
			t.Fatal(err)
		}
		_, err = mirrorPublishChecked(m.files, name, next, &old, func() error {
			if err := withWorkspaceLock(func() error {
				return writeFile(syncJSON(t, newer))
			}); err != nil {
				t.Fatal("mirror blocked a main workspace save", err)
			}
			return m.checkLocation()
		})
		return err
	})
	if !errors.Is(err, errSyncChanged) || mirrorTestRead(t, second) != before {
		t.Fatal("stale export published after newer save", err)
	}
	if r, err := syncEntityMirror(&newer); err != nil || r.Written != 2 || len(r.Conflicts) > 0 {
		t.Fatal("failed to continue interrupted job", r, err)
	}
	for _, key := range []entityFileKey{k, second} {
		if !strings.Contains(mirrorTestRead(t, key), "保存后的") {
			t.Fatal("lost newer record", key)
		}
	}
}
