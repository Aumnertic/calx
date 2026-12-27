//go:build !js

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func (h harness) dropImportJSON(raw []byte) {
	h.t.Helper()
	path := filepath.Join(h.t.TempDir(), "backup.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		h.t.Fatal(err)
	}
	if !h.tt.DropFiles(ui.Point{X: 320, Y: 70}, path) {
		h.t.Fatal("file drop rejected")
	}
	h.settle()
}

func TestWorkspaceImportDispatch(t *testing.T) {
	h := setup(t)
	before := syncFingerprint(h.field)
	f := personal()
	f.Templates = map[string]string{"track": "# {{标题}}\n{{正文}}\n## 下一步"}
	h.dropImportJSON(syncJSON(t, f))
	if h.modal.Peek() != "import" || h.pending == nil || h.pending.templateFor("track") != f.Templates["track"] {
		t.Fatal("current workspace lost its template")
	}
	h.btn("取消")
	h.dropImportJSON(sample)
	if h.modal.Peek() != "import" || h.pending == nil || h.pending.entry("mini") == nil {
		t.Fatal("plain Board backup was rejected")
	}
	h.btn("取消")

	// The entire flat copy remains valid. Neither a damaged nested Board nor
	// a missing one makes it safe to discard all the workspace-only fields.
	mixed := map[string]any{"entries": f.Board.Entries, "links": f.Board.Links, "periods": f.Board.Periods,
		"views": f.Views, "collections": f.Collections, "board": f.Board, "templates": map[string]string{"track": "# {{标题}}\n{{错别字}}\n{{正文}}"}}
	h.dropImportJSON(syncJSON(t, mixed))
	if !strings.Contains(h.toast, "第 2 行") || h.pending != nil || h.modal.Peek() != "" {
		t.Fatalf("invalid template fell through to the flat copy: %s", h.toast)
	}
	delete(mixed, "board")
	h.dropImportJSON(syncJSON(t, mixed))
	if h.pending != nil || h.modal.Peek() != "" || syncFingerprint(h.field) != before {
		t.Fatal("incomplete workspace was offered for replacement")
	}
}

func TestWorkspaceImportPreviewErrors(t *testing.T) {
	h := setup(t)
	h.openSync()
	h.settle()
	before := syncFingerprint(h.field)
	f := personal()
	f.Templates = map[string]string{"goal": "# {{标题}}\n\n{{错误}}\n{{正文}}"}
	bad := syncJSON(t, f)
	point := syncCheckpoint{Format: syncRecoveryFormat, SavedAt: now, Hash: syncFingerprint(f), Data: bad}
	check := func(want string) {
		t.Helper()
		d := h.syncUI
		if h.modal.Peek() != "sync" || d.tab != "import" || d.selected != nil || d.detached != nil || d.plan != nil || h.pending != nil || !strings.Contains(d.message, want) {
			t.Fatalf("expected blocked preview and %q, got %q (%s)", want, d.message, d.tab)
		}
		if syncFingerprint(h.field) != before || len(h.undo) != 0 {
			t.Fatal("preview changed the active workspace")
		}
	}
	h.input.Set(string(bad))
	h.settle()
	h.btn("预览改动")
	check("目标模板，第 3 行")

	h.dropImportJSON(syncJSON(t, syncAgent(1)))
	if h.syncUI.plan == nil {
		t.Fatal("valid archive did not create a plan")
	}
	h.dropImportJSON(bad)
	check("目标模板，第 3 行")
	h.dropImportJSON(syncJSON(t, point))
	check("目标模板，第 3 行")
	h.dropImportJSON(syncJSON(t, h.field))
	check("退出归档窗口")
}

func TestWorkspaceImportMalformedArchiveMarkers(t *testing.T) {
	h := setup(t)
	for _, tc := range []struct {
		key   string
		value any
	}{{"format", nil}, {"format", ""}, {"FORMAT", 1}, {"format", "future"}, {"cursor_ms", nil}, {"cursor_ms", "invalid"}} {
		raw := map[string]json.RawMessage{}
		if err := json.Unmarshal(syncJSON(t, h.field), &raw); err != nil {
			t.Fatal(err)
		}
		raw[tc.key] = syncJSON(t, tc.value)
		h.dropImportJSON(syncJSON(t, raw))
		if h.pending != nil || h.modal.Peek() != "sync" || h.syncUI.tab != "import" || h.syncUI.message == "" || h.syncUI.plan != nil {
			t.Fatalf("%s=%v reached replacement or merge", tc.key, tc.value)
		}
		h.key(ui.KeyEscape)
	}
}
