package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestThemeEditorAppliesToBothLayersAndUndoes(t *testing.T) {
	h := canvasRig(t)
	h.tt.Key(ui.Cmd, ui.KeyComma)
	h.settle()
	h.btn("亮色主题")
	if isLightPalette() || h.field.Settings.Theme != "" {
		t.Fatal("a preview modified the field")
	}
	h.shot("preferences-light-preview")
	h.btn("自定义主题")
	h.btn("保存并继续")
	if h.modal.Peek() != "themeEdit" || !isLightPalette() || !h.tt.Focused("主题 CSS") {
		t.Fatal(h.modal.Peek(), h.field.Settings)
	}
	d := h.paletteEdit
	const raw = "/* 中文 } */ :root { --accent: #365f4a /* 主色 */; --mint: var(--accent) }"
	h.tt.Type(raw)
	h.settle()
	h.btn("定位 --accent")
	h.tt.Type("#345644")
	h.settle()
	if got := d.light.Peek(); got != strings.Replace(raw, "#365f4a", "#345644", 1) {
		t.Fatal(got)
	}
	h.btn("预览原野")
	h.btn("预览写作")
	h.shot("theme-writing")
	h.btn("编辑暗色")
	h.btn("定位 --today")
	h.tt.Type("#e9bf83")
	h.settle()
	if !strings.Contains(d.dark.Peek(), "--today: #e9bf83;") {
		t.Fatal(d.dark.Peek())
	}
	h.btn("编辑亮色")
	h.btn("预览日历")
	h.shot("theme-calendar")
	h.tt.Key(ui.Cmd, ui.KeyS)
	h.settle()
	h.settle()
	if h.modal.Peek() != "" || h.field.Settings.LightThemeCSS != d.light.Peek() || h.field.Settings.ThemeCSS != d.dark.Peek() || violet != hex("#345644") || colors["mint"] != violet || len(h.undo) != 2 {
		t.Fatal(h.modal.Peek(), h.field.Settings, d.status.Peek(), len(h.undo), violet)
	}
	h.shot("field-light")
	h.do("theme", "")
	if isLightPalette() || todayInk != hex("#e9bf83") {
		t.Fatal(h.field.Settings, todayInk)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if !isLightPalette() || violet != hex("#345644") {
		t.Fatal("undo", h.field.Settings, violet)
	}
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	h.settle()
	if isLightPalette() || todayInk != hex("#e9bf83") {
		t.Fatal("redo", h.field.Settings)
	}
	rawJSON, err := json.Marshal(h.field)
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := decode(rawJSON)
	if err != nil || reopened.Settings.ThemeCSS != d.dark.Peek() || reopened.Settings.LightThemeCSS != d.light.Peek() {
		t.Fatal(err, reopened.Settings)
	}
}

func TestThemeEditorNoPartialSave(t *testing.T) {
	h := canvasRig(t)
	h.openThemeEditor()
	h.settle()
	h.tt.Type(":root { --ink: #171716; }")
	h.settle()
	h.btn("编辑亮色")
	h.btn("展开全部变量")
	if !strings.Contains(h.paletteEdit.light.Peek(), "--title:") {
		t.Fatal("did not expand variables")
	}
	h.btn("应用主题")
	if h.modal.Peek() != "themeEdit" || h.paletteEdit.day.Peek() || !strings.Contains(h.paletteEdit.status.Peek(), "--ink 与 --paper") || isLightPalette() || len(h.undo) != 0 {
		t.Fatal(h.paletteEdit.status.Peek(), h.modal.Peek())
	}
	h.shot("theme-invalid")
	h.btn("恢复模式默认")
	h.tt.Resize(372, 730)
	h.settle()
	h.shot("theme-narrow")
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "discard" {
		t.Fatal("no discard confirmation", h.modal.Peek())
	}
	h.btn("放弃")
	if h.field.Settings.LightThemeCSS != "" || len(h.undo) != 0 || h.modal.Peek() != "" {
		t.Fatal(h.field.Settings, h.modal.Peek())
	}
}

func TestThemeStoredUnreadableRulesFallBack(t *testing.T) {
	a := fresh(now)
	a.field.Settings.Theme = "light"
	a.field.Settings.LightThemeCSS = ":root { --body: #f7f6f1; }"
	tt := ui.NewTester(a.mount, 1050, 760)
	defer tt.Close()
	tt.Frame()
	if !isLightPalette() || body != baseTheme(true)["body"] || a.field.Settings.LightThemeCSS == "" {
		t.Fatal(body, a.field.Settings)
	}
}
