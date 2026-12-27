//go:build !js

package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCaretModeDocuments(t *testing.T) {
	f := personal()
	f.Settings.Compact = true
	original := mustJSON(t, f)
	if bytes.Contains(original, []byte("caretMotion")) {
		t.Fatal("default changed JSON backup")
	}
	k := fileTokenKey("settings/workspace")
	src, err := workspaceFileText(&f, k)
	if err != nil || !strings.Contains(src, "caretMotion: smooth") {
		t.Fatal(src, err)
	}
	for _, mode := range []string{"gentle", "fast", "instant", "smooth"} {
		out, err := stageWorkspaceFile(&f, k, strings.Replace(src, "caretMotion: smooth", "caretMotion: "+mode, 1))
		if err != nil {
			t.Fatal(mode, err)
		}
		raw := mustJSON(t, out)
		saved, err := decode(raw)
		want := mode
		if mode == "smooth" {
			want = ""
		}
		if err != nil || saved.Settings.CaretMotion != want || !saved.Settings.Compact || bytes.Contains(raw, []byte(`"caretMotion"`)) != (want != "") {
			t.Fatal(mode, err, saved.Settings)
		}
	}
	old := strings.Replace(src, "  caretMotion: smooth\n", "", 1)
	if old == src {
		t.Fatal(src)
	}
	prior, err := stageWorkspaceFile(&f, k, old)
	if err != nil || prior.Settings != f.Settings {
		t.Fatal("legacy settings", err, prior.Settings)
	}
	if _, err := stageWorkspaceFile(&f, k, strings.Replace(src, "caretMotion: smooth", "caretMotion: invalid", 1)); err == nil || !strings.Contains(err.Error(), "caretMotion") {
		t.Fatal("invalid mode not rejected", err)
	}
	for _, bad := range []string{`"unknown"`, `"smooth"`, `null`, `42`} {
		var p Preferences
		if err := json.Unmarshal([]byte(`{"compact":true,"caretMotion":`+bad+`}`), &p); err != nil || p != (Preferences{Compact: true}) {
			t.Fatal("bad backup mode", err, p)
		}
	}
}

func TestCaretPreviewAndSettingsHistory(t *testing.T) {
	syncTestHome(t)
	h := setup(t)
	h.persist = true
	h.openSettings()
	h.settle()
	if err := h.tt.Focus("光标试写"); err != nil {
		t.Fatal(err)
	}
	h.tt.Compose("cai", 3)
	h.tt.Type("彩排留到周三。")
	h.settle()
	if h.settings.preview.doc.Text().String() != "彩排留到周三。" || h.dirty {
		t.Fatal("preview changed the workspace")
	}
	h.btn("光标 · 舒缓")
	if !h.tt.Focused("光标试写") || h.settings.preview.doc.Text().String() != "彩排留到周三。" {
		t.Fatal("switch lost the sample or focus")
	}
	h.shot("settings-caret")
	h.btn("恢复默认显示")
	if h.settings.current().CaretMotion != "" || h.dirty {
		t.Fatal("reset")
	}
	h.btn("撤销设置")
	if h.settings.current().CaretMotion != "gentle" {
		t.Fatal("undo")
	}
	h.btn("重做设置")
	if h.settings.current().CaretMotion != "" {
		t.Fatal("redo")
	}
	h.tt.Key(ui.Cmd, ui.KeyF)
	h.tt.Type("光标")
	h.settle()
	h.btn("光标 · 快速")
	h.shot("settings-caret-search")
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	if h.settings.preview.doc != nil || h.field.Settings.CaretMotion != "fast" || len(h.undo) != 1 {
		t.Fatal("settings not saved as a single change", h.modal.Peek(), h.settings.preview.doc)
	}
	raw, err := loadFile()
	if err != nil || bytes.Contains(raw, []byte("彩排留到周三")) {
		t.Fatal("preview persisted", err)
	}
	saved, err := decode(raw)
	if err != nil || saved.Settings.CaretMotion != "fast" {
		t.Fatal(err, saved.Settings)
	}
	h.openSettings()
	h.settle()
	if h.settings.preview.doc.Text().String() != "" {
		t.Fatal("old sample leaked")
	}
	h.btn("光标 · 即时")
	h.key(ui.KeyEscape)
	h.btn("放弃")
	if h.field.Settings.CaretMotion != "fast" {
		t.Fatal("cancel changed the saved mode")
	}
}

// Sample the rendered insertion bar over a run of blank glyphs. Verify
// that each speed moves different distances on the same display tick.
func TestCaretPreviewSpeeds(t *testing.T) {
	h := setup(t)
	h.openSettings()
	h.settle()
	h.tt.Advance(time.Second)
	if h.tt.FrameRequested() {
		t.Fatal("unfocused preview kept rendering")
	}
	var last float32
	probe := func(mode string, immediate, marked bool) float32 {
		t.Helper()
		h.btn("光标 · " + mode)
		if !h.tt.Focused("光标试写") {
			t.Fatal("preview not focused", mode)
		}
		h.tt.Key(ui.Cmd, ui.KeyA)
		h.tt.Type("　")
		h.settle()
		start, _ := h.tt.TextCaret()
		if marked {
			h.tt.Compose("　　　　", 4)
			defer h.tt.Compose("", 0)
		} else {
			h.tt.Type("　　　　")
		}
		goal, ok := h.tt.TextCaret()
		if !ok || goal.X-start.X < 20 {
			t.Fatal("no typing", start, goal)
		}
		h.tt.Frame()
		img := h.tt.Image()
		var x0, x1 int
		for x := int(start.X) - 2; x <= int(goal.X)+3; x++ {
			px := img.RGBAAt(x, int(goal.Y+goal.H/2))
			if abs(float32(px.R)-float32(paper.R)) > 40 {
				if x0 == 0 {
					x0 = x
				}
				x1 = x
			}
		}
		if x0 == 0 || x1-x0 > 3 {
			t.Fatal("expected a single bar", mode, x0, x1, start, goal)
		}
		if immediate != (abs(float32(x0)-goal.X) < 2) {
			t.Fatal("wrong motion", mode, x0, goal.X, immediate)
		}
		return float32(x0) - start.X
	}
	for _, mode := range []string{"舒缓", "平滑", "快速", "即时"} {
		moved := probe(mode, mode == "即时", false)
		preedit := probe(mode, mode == "即时", true)
		if abs(preedit-moved) > 1 {
			t.Fatal("composition changed the selected speed", mode, preedit, moved)
		}
		if moved <= last {
			t.Fatal("speeds out of order", mode, moved, last)
		}
		t.Log(mode, moved)
		last = moved
	}
	h.tt.SetReduceMotion(true)
	probe("舒缓", true, true)
	h.shot("settings-caret-reduced")
	h.tt.SetReduceMotion(false)
	h.btn("减少动态效果")
	probe("快速", true, true)
}

func TestCaretPreferenceNarrow(t *testing.T) {
	h := setup(t)
	h.field.Settings.Theme = "light"
	h.syncTheme()
	h.tt.Resize(371, 710)
	h.openSettings()
	h.settle()
	h.btn("光标 · 舒缓")
	h.tt.Type("在这里试试中文和 English")
	h.settle()
	h.shot("settings-caret-narrow")
	if h.settings.current().CaretMotion != "gentle" || !h.tt.Focused("光标试写") {
		t.Fatal("narrow mode")
	}
}

func TestCaretPreviewPointer(t *testing.T) {
	h := setup(t)
	h.openSettings()
	h.settle()
	h.btn("光标 · 舒缓")
	h.tt.Type("　　　　　　　　")
	h.settle()
	start, _ := h.tt.TextCaret()
	p := ui.Point{X: start.X - 85, Y: start.Y + start.H/2}
	h.tt.PressButton(p, 0, 1)
	goal, ok := h.tt.TextCaret()
	if !ok || goal.X > start.X-60 {
		t.Fatal("click didn't move the insertion point", start, goal)
	}
	h.tt.Frame()
	// The native insertion point moves immediately. The animated bar
	// should still be travelling from the end of the line to the pointer.
	img := h.tt.Image()
	n := 0
	for x := int(goal.X) + 3; x < int(start.X)-1; x++ {
		px := img.RGBAAt(x, int(p.Y))
		if abs(float32(px.R)-float32(paper.R)) > 40 {
			n++
		}
	}
	if n < 1 || n > 3 {
		t.Fatal("no moving caret", n, start, goal)
	}
	end := ui.Point{X: p.X + 60, Y: p.Y}
	h.tt.MoveTo(end)
	h.tt.ReleaseButton(end, 0)
	a, b := h.settings.preview.doc.Selection()
	if a == b {
		t.Fatal("dragging failed to select")
	}
}
