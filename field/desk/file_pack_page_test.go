//go:build !js

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func dropTestPack(h harness, b []byte) {
	h.t.Helper()
	path := filepath.Join(h.t.TempDir(), "calx-工作区文稿.zip")
	if err := os.WriteFile(path, b, 0600); err != nil {
		h.t.Fatal(err)
	}
	if !h.tt.DropFiles(ui.Point{X: 120, Y: 90}, path) {
		h.t.Fatal("drop not handled")
	}
	h.settle()
}
func TestFilePackCompareUI(t *testing.T) {
	h := setup(t)
	files := testPackFiles(t, &h.field)
	first := filePackPath(entityFileKey{"track", "mini"})
	second := filePackPath(entityFileKey{"track", "os"})
	files[first] = strings.Replace(files[first], "title: Mini-KV", "title: 存储引擎实验笔记", 1) + "\n\n## 下一步\n\n对比两次写入的结果。\n"
	files[second] += "\n\n本周先读第 16 章。"
	h.field.entry("mini").Note += "\n先梳理 WriteBatch。"
	before := syncFingerprint(h.field)
	zipData := testPackZip(t, files, nil)
	dropTestPack(h, zipData)
	if h.modal.Peek() != "filePack" || h.filePack == nil || h.filePack.plan == nil || len(h.filePack.plan.changes) != 2 {
		t.Fatalf("session %s %+v", h.modal.Peek(), h.filePack)
	}
	h.shot("file-pack")
	h.tt.Key(ui.Super, ui.KeyEnter)
	h.settle()
	if h.modal.Peek() != "filePack" || syncFingerprint(h.field) != before || len(h.undo) != 0 {
		t.Fatal("committed unresolved conflicts")
	}
	h.btn("保留本地")
	h.btn("文件")
	h.btn("差异")
	h.btn("下一份文稿")
	h.btn("上一份文稿")
	h.btn("只看冲突")
	h.btn("所有改动")
	h.btn("确认应用文稿")
	if h.modal.Peek() != "" || len(h.undo) != 1 || !strings.HasSuffix(h.field.entry("mini").Note, "先梳理 WriteBatch。") || !strings.HasSuffix(h.field.entry("os").Note, "本周先读第 16 章。") {
		t.Fatalf("commit failed: %+v", h.filePack)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if syncFingerprint(h.field) != before {
		t.Fatal("one-step undo did not restore working copy")
	}
	h.tt.Resize(380, 670)
	h.appearance.ctx.Post(func() { h.useTheme(true) })
	h.settle()
	dropTestPack(h, zipData)
	h.shot("file-pack-small")
	h.btn("对照 track/mini")
	h.shot("file-pack-review-small")
	h.tt.Resize(320, 440)
	h.settle()
	checkTemplateControls(h, 320, 440, "返回文件清单", "保留本地", "采用文件", "取消文件导入", "确认应用文稿")
	h.btn("采用文件")
	h.btn("返回文件清单")
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "" || h.field.entry("mini").Title == "存储引擎实验笔记" {
		t.Fatal("cancel applied files")
	}
}
func TestFilePackInvalidDrop(t *testing.T) {
	h := setup(t)
	before := syncFingerprint(h.field)
	files := testPackFiles(t, &h.field)
	files[filePackPath(entityFileKey{"track", "mini"})] = "---\nkind: track\nid: mini\n---\n"
	dropTestPack(h, testPackZip(t, files, nil))
	if h.modal.Peek() != "filePack" || h.filePack.problem == "" || h.filePack.plan != nil {
		t.Fatalf("bad file preview %+v", h.filePack)
	}
	h.btn("关闭文件对照")
	if syncFingerprint(h.field) != before || len(h.undo) != 0 {
		t.Fatal("invalid package was published")
	}
	portable, err := h.field.portableZip(h.field.portableAll("文稿", true))
	if err != nil {
		t.Fatal(err)
	}
	dropTestPack(h, portable)
	if h.modal.Peek() != "sync" {
		t.Fatal("old package did not reach ordinary sync")
	}
}

func TestFilePackFailedCommit(t *testing.T) {
	h := setup(t)
	files := testPackFiles(t, &h.field)
	files[filePackPath(entityFileKey{"track", "mini"})] += "\n\n补充内容。"
	before := syncFingerprint(h.field)
	dropTestPack(h, testPackZip(t, files, nil))
	h.readErr = "写入失败"
	h.btn("确认应用文稿")
	if h.modal.Peek() != "filePack" || h.filePack.feedback.Peek() != "写入失败" || len(h.undo) > 0 || syncFingerprint(h.field) != before {
		t.Fatal("failed commit changed state")
	}
	h.readErr = ""
	h.btn("确认应用文稿")
	if h.modal.Peek() != "" || len(h.undo) != 1 || !strings.HasSuffix(h.field.entry("mini").Note, "补充内容。") {
		t.Fatal("retry did not apply saved selection")
	}
}
