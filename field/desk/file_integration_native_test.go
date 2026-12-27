//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSourceExternalFileGuard(t *testing.T) {
	syncTestHome(t)
	h := draftTestWindow(t)
	k := entityFileKey{"track", "mini"}
	path, err := mirrorDirectory()
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(path, entityFileName(k))
	text := mirrorTestRead(t, k)
	external := text + "\n新的外部段落\n"
	if err = os.WriteFile(path, []byte(external), 0600); err != nil {
		t.Fatal(err)
	}
	h.openWorkspaceFile(k)
	h.settle()
	h.btn("对照本机文件")
	h.shot("source-external")
	h.btn("使用本机文件")
	h.btn("保存文件")
	if !strings.Contains(h.field.entry(k.ID).Note, "新的外部段落") || h.mirrorError != "" {
		t.Fatal("did not accept", h.mirrorError, h.tt.Texts())
	}
	h.openWorkspaceFile(k)
	h.settle()
	h.tt.Type("只在编辑器")
	other := external + "其他进程正在改\n"
	if err = os.WriteFile(path, []byte(other), 0600); err != nil {
		t.Fatal(err)
	}
	h.btn("保存文件")
	if !h.hasDraft() || h.modal.Peek() != "file" || h.field.entry(k.ID).Title == "只在编辑器" || mirrorTestRead(t, k) != other {
		t.Fatal("concurrent change")
	}
	h.btn("关闭文件")
	h.btn("放弃")
	h.openWorkspaceFile(k)
	h.settle()
	h.btn("保留工作区内容")
	h.btn("保存文件")
	if h.mirrorError != "" || strings.Contains(mirrorTestRead(t, k), "其他进程") {
		t.Fatal("explicit overwrite", h.mirrorError)
	}
	name := entityFileName(k)
	h.openWorkspaceFile(k)
	h.settle()
	h.tt.Type("改名存储")
	h.btn("保存文件")
	if entityFileName(k) != name || !strings.Contains(mirrorTestRead(t, k), "改名存储") {
		t.Fatal("unstable file")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if strings.Contains(mirrorTestRead(t, k), "改名存储") {
		t.Fatal("undo missed file")
	}
}

func TestSourceInvalidFileDraft(t *testing.T) {
	syncTestHome(t)
	h := draftTestWindow(t)
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	h.openRecordedFile("mini")
	h.settle()
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("---\nkind: track\nid: mini\ntitle: [没写完")
	draftTestWait(h)
	row := draftTestRecords(t, 1)[0]
	other := draftTestWindow(t)
	if err := other.recoverLocalDraft(row, false); err != nil {
		t.Fatal(err)
	}
	other.settle()
	if other.modal.Peek() != "file" || !strings.HasSuffix(other.sourceFile.text(), "[没写完") || !other.hasDraft() {
		t.Fatal("invalid draft lost")
	}
	other.btn("保存文件")
	if other.sourceFile == nil || other.sourceFile.status.Peek().err == nil || len(other.undo) != 0 {
		t.Fatal("invalid draft was published")
	}
}
