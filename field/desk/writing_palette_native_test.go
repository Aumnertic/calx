//go:build !js

package main

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/syntax"
)

// Use the mounted application, including the native editor, instead of a
// hand-painted palette swatch. The persistent fixture never sees user data.
func writingPaletteHarness(t *testing.T, appearance, css string) harness {
	t.Helper()
	syncTestHome(t)
	a := loadWorkspace()
	a.field = demo(now)
	a.today = now
	a.v.Week = monday(now)
	a.field.Settings.Theme = appearance
	a.field.Settings.setCSS(css)
	a.field.entry("mini").Note = "想把写入请求沿着 `WAL` 再跟一遍。\n\n## 确认写入\n\n落盘之前，怎样保证 **可恢复性**？参见 [[OS101]]。\n\n> 日志记录和数据页可能在不同时间写入。\n\n- [x] 对照写入顺序\n- [ ] 尝试单元测试\n\n```go\n// 检查写入错误\nif err != nil { return err }\n```"
	a.field.entry("os").Note = "## 日志与恢复\n\n文件系统把一次更新分为多个步骤。\n\n> 哪些步骤之间可以安全地断电？\n\n| 状态 | 重启后 |\n| --- | --- |\n| 已提交 | 重放 |\n| 未提交 | 跳过 |"
	a.field.TemplateSets = map[string]TemplateSet{"track": {Items: []NamedTemplate{{"reading", "阅读笔记", "# {{标题}}\n进度：{{进度}}\n{{正文}}\n## {{今天}}"}}}}
	a.field.Board.Periods[weekKey(now)] = Journal{Outlook: "## 实验\n\n本周继续看 **Mini-KV**。", Reflection: "- [x] 观察写入\n- [ ] 补一篇 `WAL` 笔记"}
	a.flush()
	if a.readErr != "" {
		t.Fatal(a.readErr)
	}
	tt := ui.NewTester(a.mount, 1270, 842)
	tt.Frame()
	t.Cleanup(func() {
		if v := tt.Untracked(); len(v) != 0 {
			t.Errorf("untracked: %v", v)
		}
		if v := tt.OwnedWrites(); len(v) != 0 {
			t.Errorf("render wrote signals: %v", v)
		}
		tt.Close()
	})
	return harness{a, tt, t}
}

func TestWritingPaletteReadable(t *testing.T) {
	for _, tc := range []struct{ name, key string }{{"dark", ""}, {"light", "light"}} {
		t.Run(tc.name, func(t *testing.T) {
			h := writingPaletteHarness(t, tc.key, "")
			if isLightPalette() != (tc.key == "light") {
				t.Fatal("mount did not apply palette")
			}
			opts := readingOptions(18, 1.75)
			th := opts.Theme
			if th.CodeColors == nil || th.CodeColors.Text != body || th.Headings[0].Color != ink {
				t.Fatal("preview discarded field colors")
			}
			check := func(name string, fg, bg col, required float64) {
				t.Helper()
				ratio := themeContrast(fg, bg)
				if ratio < required {
					t.Errorf("%s has %.2f contrast, expected >= %.1f", name, ratio, required)
				}
			}
			check("body", th.Text, paper, 4.5)
			check("heading", th.Headings[0].Color, paper, 4.5)
			check("quote", th.QuoteText, page, 4.5)
			check("link", th.Link, paper, 4.5)
			check("inline code", th.Code, th.CodeBackground, 4.5)
			for _, kind := range []syntax.TokenKind{syntax.TokenKeyword, syntax.TokenComment, syntax.TokenString, syntax.TokenNumber, syntax.TokenType, syntax.TokenFunction} {
				check("code block", th.CodeColors.Tokens[kind].Color, th.CodeBlockBackground, 4.5)
			}
			h.writeEntry("mini")
			h.settle()
			p := h.textEdit.prose
			p.sheet.editor.SetTextSelection(0, 9)
			h.settle()
			img := h.tt.Image()
			if got := color.NRGBAModel.Convert(img.At(12, img.Bounds().Dy()/2)).(color.NRGBA); got.R != paper.R || got.G != paper.G || got.B != paper.B {
				t.Fatalf("wrong writing background %v, expected %v", got, paper)
			}
			h.shot("writing-" + tc.name + "-selection")
			h.btn("阅读预览")
			h.shot("writing-" + tc.name + "-preview")
			h.btn("返回编辑")
			h.btn("模板文本")
			raw := h.textEdit.drafts["track"].st
			theme := raw.Theme
			check("template text", theme.Text, theme.Background, 4.5)
			check("template keywords", theme.Tokens[editor.TokenKeyword].Color, theme.Selection.Over(theme.ActiveLine), 4.5)
			check("template cursor", theme.Cursor, theme.ActiveLine, 4.5)
			raw.Select(0, len("# Mini-KV"))
			h.settle()
			h.shot("writing-" + tc.name + "-template")
		})
	}
}

func TestWritingLightPaletteSurfaces(t *testing.T) {
	h := writingPaletteHarness(t, "light", "")
	h.openDesk([]string{"mini", "os"})
	h.settle()
	h.btn("阅读预览 · os")
	h.shot("writing-light-desk")
	h.btn("切换文稿")
	h.shot("writing-light-picker")
	h.btn("关闭选择器")
	h.key(ui.KeyEscape)
	h.tt.Advance(time.Second)
	h.openTemplates("track")
	h.settle()
	h.btn("模板库")
	h.shot("writing-light-named")
	h.btn("关闭模板库")
	h.key(ui.KeyEscape)
	h.tt.Advance(time.Second)
	h.open("week")
	h.settle()
	h.shot("writing-light-journal")
	h.btn("手记模板")
	h.shot("writing-light-journal-templates")
	h.btn("关闭手记模板")
	h.key(ui.KeyEscape)
	h.tt.Advance(time.Second)
	if err := h.saveVersionPreference(true, defaultVersionCapacity); err != nil {
		t.Fatal(err)
	}
	if err := h.setDraftBoxEnabled(true); err != nil {
		t.Fatal(err)
	}
	next := h.field.clone()
	next.entry("mini").Title = "写入完成前的验证"
	if err := h.publishEdit(next); err != nil {
		t.Fatal(err)
	}
	h.writeEntry("mini")
	h.settle()
	h.tt.Type("\n\n补记一次写入。")
	h.settle()
	h.shot("writing-light-quiet")
	draftTestWait(h)
	h.btn("版本历史")
	h.btn("版本 · 2")
	h.shot("writing-light-history")
	h.btn("关闭版本历史")
	h.key(ui.KeyEscape)
	h.btn("放弃")
	h.tt.Advance(time.Second)
	row := draftTestRecords(t, 1)[0]
	if !row.Trashed || !strings.Contains(row.Draft.markdown(), "补记") {
		t.Fatal("draft guard changed")
	}
	h.openDraftBox()
	h.settle()
	h.btn("废稿")
	h.btn("查看草稿 · " + row.ID)
	h.shot("writing-light-drafts")
	h.tt.Resize(390, 760)
	h.settle()
	h.shot("writing-light-drafts-narrow")
	h.btn("彻底删除")
	h.shot("writing-light-confirm")
	h.btn("取消删除")
}

func TestWritingPaletteCustomAccent(t *testing.T) {
	const css = ":root { --strong: #efeee0; --mint:#e0e2e2; --orange: var(--inset); --accent: #416768; }"
	h := writingPaletteHarness(t, "light", css)
	th := readingOptions(18, 1.7).Theme
	if deep != hex("#efeee0") || h.field.Settings.LightThemeCSS != css || themeContrast(th.Link, paper) < 4.5 || themeContrast(th.Code, th.CodeBackground) < 4.5 {
		t.Fatal("low contrast custom links or settings changed")
	}
	for _, kind := range []syntax.TokenKind{syntax.TokenKeyword, syntax.TokenNumber, syntax.TokenString} {
		if themeContrast(th.CodeColors.Tokens[kind].Color, th.CodeBlockBackground) < 4.5 {
			t.Fatal("lost syntax contrast", kind)
		}
	}
	h.writeEntry("mini")
	h.settle()
	h.btn("阅读预览")
	h.shot("writing-custom-preview")
}
