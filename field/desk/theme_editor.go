package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type paletteDraft struct {
	dark, light                 *ui.Signal[string]
	originalDark, originalLight string
	initial                     bool
	day                         *ui.Signal[bool]
	editor                      *ui.TextAreaElement
	status                      *ui.Signal[string]
	pending                     *ui.Signal[string]
	scene                       *ui.Signal[string]
}

func (a *state) openThemeEditor() {
	prefs := a.field.Settings
	light := prefs.Theme == "light"
	a.paletteEdit = &paletteDraft{
		day: ui.NewSignal(light), initial: light, originalDark: prefs.ThemeCSS, originalLight: prefs.LightThemeCSS,
		dark: ui.NewSignal(prefs.ThemeCSS), light: ui.NewSignal(prefs.LightThemeCSS),
		status: ui.NewSignal(""), pending: ui.NewSignal(""), scene: ui.NewSignal("week"),
	}
	a.open("themeEdit")
}
func (d *paletteDraft) dirty() bool {
	return d.day.Get() != d.initial || d.dark.Get() != d.originalDark || d.light.Get() != d.originalLight
}
func (d *paletteDraft) text(light bool) *ui.Signal[string] {
	if light {
		return d.light
	}
	return d.dark
}
func (d *paletteDraft) source() themeKey {
	light := d.day.Get()
	return themeKey{light, d.text(light).Get()}
}
func (d *paletteDraft) changeMode(light bool) {
	if d.editor != nil && d.editor.Composing() {
		return
	}
	d.day.Set(light)
	d.status.Set("")
	d.pending.Set("")
}
func (d *paletteDraft) replace(raw string) {
	if d.editor == nil || d.editor.Composing() {
		return
	}
	length := utf8.RuneCountInString(d.text(d.day.Peek()).Peek())
	d.editor.ReplaceText(0, length, raw)
	d.pending.Set("")
	d.status.Set("")
	d.editor.Focus()
}
func (d *paletteDraft) expand() {
	k := ui.Untrack(d.source)
	p, err := k.palette()
	if err != nil {
		d.status.Set(err.Error())
		return
	}
	d.replace(renderThemeCSS(p))
}
func (d *paletteDraft) export() {
	k := ui.Untrack(d.source)
	p, err := k.palette()
	if err != nil {
		d.status.Set(err.Error())
		return
	}
	name := "calx-dark.css"
	if k.light {
		name = "calx-light.css"
	}
	msg, err := saveDocument(name, "text/css;charset=utf-8", []byte(renderThemeCSS(p)))
	if err != nil {
		msg = err.Error()
	}
	d.status.Set(msg)
}
func (d *paletteDraft) importFile(files []string) {
	if len(files) != 1 || !strings.EqualFold(filepath.Ext(files[0]), ".css") {
		d.status.Set("请拖入一份 .css 文件")
		return
	}
	raw, err := readDroppedFile(files[0], maxPaletteCSSBytes)
	if err != nil {
		d.status.Set(err.Error())
		return
	}
	k := themeKey{d.day.Peek(), string(raw)}
	if _, err = k.palette(); err != nil {
		d.status.Set(err.Error())
		return
	}
	if strings.TrimSpace(k.css) == "" {
		d.status.Set("主题文件没有内容")
		return
	}
	d.pending.Set(k.css)
	d.status.Set("已检查 " + filepath.Base(files[0]) + "，可替换当前模式的草稿。")
}
func (a *state) saveTheme() {
	d := a.paletteEdit
	if d == nil || d.editor != nil && d.editor.Composing() {
		return
	}
	for _, light := range []bool{d.day.Peek(), !d.day.Peek()} {
		if _, err := (themeKey{light, d.text(light).Peek()}).palette(); err != nil {
			d.changeMode(light)
			d.status.Set(err.Error())
			return
		}
	}
	next := a.field.clone()
	next.Settings.Theme = ""
	if d.day.Peek() {
		next.Settings.Theme = "light"
	}
	next.Settings.ThemeCSS = d.dark.Peek()
	next.Settings.LightThemeCSS = d.light.Peek()
	if err := a.publishEdit(next); err != nil {
		d.status.Set(err.Error())
		return
	}
	a.dismiss()
	a.flash("主题已应用")
}

func (a *state) themeEditorPage() {
	d := a.paletteEdit
	size := ui.Current().Size()
	ui.Watch(d.dirty, func(changed, _ bool) { a.dirty = changed })
	for _, mod := range []ui.Modifiers{ui.Super, ui.Ctrl} {
		ui.Shortcut(mod, ui.KeyS, a.saveTheme)
	}
	ui.Column().Style(agendaFill(), s.Background(paper), s.Align(s.Center)).Label("主题配色").OnFileDrop(d.importFile).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(63), s.NoShrink(true), s.Align(s.Center), s.Gap(6), s.Padding(0, 15)).Children(func() {
			agendaAction("关闭主题编辑", "arrow-left", "", a.cancelModal)
			ui.Show(func() bool { return size.Get().Width >= 575 }, func() { agendaLine("自定义主题", 16, ink, s.Semibold) })
			settingsSpacer()
			planChoice("编辑暗色", "暗色", func() bool { return !d.day.Get() }, func() { d.changeMode(false) })
			planChoice("编辑亮色", "亮色", d.day.Get, func() { d.changeMode(true) })
			settingsSpacer()
			agendaAction("应用主题", "", "应用主题", a.saveTheme).Style(s.Background(paper.Mix(todayInk, .19)), s.Padding(0, 12))
		})
		ui.Row().Style(s.Width(s.Fill), s.MaxWidth(1210), agendaVertical(), s.Dynamic(func() s.Attr {
			if size.Get().Width < 780 {
				return s.Of(s.Padding(2, 15, 12), s.Direction(s.Vertical), s.Gap(10))
			}
			return s.Of(s.Padding(24, 35, 34), s.Direction(s.Horizontal), s.Gap(38))
		})).Children(func() {
			col := s.Dynamic(func() s.Attr {
				if size.Get().Width < 780 {
					return s.Of(s.Width(s.Fill), agendaVertical())
				}
				return s.Of(agendaGrow(), s.Height(s.Fill))
			})
			ui.Column().Style(col, s.Gap(10), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(3), s.NoShrink(true)).Children(func() {
					agendaLine("CSS 变量", 14, body, s.Medium)
					settingsSpacer()
					agendaAction("展开全部变量", "list", "全部变量", d.expand)
					agendaAction("恢复模式默认", "rotate-ccw", "重置", func() { d.replace("") })
					agendaAction("导出 CSS", "files", "", d.export)
				})
				settingsRule()
				ui.DynamicOn(d.day.Get, func(day bool) {
					hint := ":root {\n  --today: #edb879;\n  --accent: #99b9a6;\n  --iris: var(--accent);\n}"
					if day {
						hint = ":root {\n  --today: #8f4b14;\n  --accent: #40685d;\n  --iris: var(--accent);\n}"
					}
					input := ui.TextAreaBase(d.text(day)).Placeholder(hint).OnChange(func() {
						d.status.Set("")
						d.pending.Set("")
					})
					d.editor = input
					input.Label("主题 CSS").Style(s.Width(s.Fill), agendaVertical(), s.Background(page), s.Font("Menlo"), s.LineHeight(1.67),
						s.Padding(14), s.Radius(10), s.TextColor(ink), s.FontSize(14), s.PlaceholderColor(dim), s.BorderWidth(1), s.BorderColor(edge), s.Focused(s.BorderColor(border)))
					input.Focus()
				})
				ui.Dynamic(func() {
					k := d.source()
					msg := d.status.Get()
					tone := gray
					if _, err := k.palette(); err != nil {
						msg = err.Error()
						tone = colors["orange"]
					}
					if msg == "" {
						msg = "直接写颜色或拖入 CSS，留空使用本模式默认值。"
					}
					ui.Text(msg).Style(s.Width(s.Fill), s.FontSize(12.5), s.TextColor(tone), s.MaxLines(3), s.LineHeight(1.4), s.NoShrink(true))
				})
				ui.Show(func() bool { return d.pending.Get() != "" }, func() {
					agendaRow(func() {
						agendaAction("使用文件内容", "files", "使用文件内容", func() { d.replace(d.pending.Peek()) })
						agendaAction("取消文件导入", "x", "取消", func() { d.pending.Set(""); d.status.Set("") })
					})
				})
			})
			ui.Column().Style(col, s.Gap(9)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true), s.Align(s.Center)).Children(func() {
					agendaLine("实时预览", 14, body, s.Medium)
					settingsSpacer()
					for _, choice := range []struct{ mode, label string }{{"week", "日历"}, {"field", "原野"}, {"editor", "写作"}} {
						planChoice("预览"+choice.label, choice.label, func() bool { return choice.mode == d.scene.Get() }, func() { d.scene.Set(choice.mode) })
					}
				})
				settingsRule()
				ui.Dynamic(func() {
					k := d.source()
					v, err := k.palette()
					if err != nil {
						v = baseTheme(k.light)
					}
					mode := d.scene.Get()
					ui.ScrollView().Style(s.Width(s.Fill), agendaVertical(), s.Gap(12)).Children(func() {
						a.themeSample(v, mode, err == nil)
						d.colorTable(v)
					})
				})
			})
		})
	})
}

func (d *paletteDraft) colorTable(p map[string]col) {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.NoShrink(true)).Children(func() {
		for _, name := range paletteCSSKeys {
			value := p[name]
			text := fmt.Sprintf("#%02x%02x%02x", value.R, value.G, value.B)
			hint := "--" + name + ": " + text
			ui.ButtonBase().Label("定位 --"+name).Tooltip(hint).KeepFocus().
				Style(s.Height(27), s.Gap(5), s.Padding(0, 7), s.Radius(6), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer)).
				OnClick(func() { d.reveal(name, text) }).Children(func() {
				ui.Box().Style(s.Width(14), s.Height(14), s.Radius(7), s.BorderWidth(1), s.BorderColor(border), s.Background(value))
				agendaLine(name, 11.5, body, s.Medium)
			})
		}
	})
}
func (d *paletteDraft) reveal(name, value string) {
	if d.editor == nil || d.editor.Composing() {
		return
	}
	src := d.text(d.day.Peek()).Peek()
	if _, err := compileThemeCSS(src, baseTheme(d.day.Peek())); err != nil {
		d.status.Set(err.Error())
		return
	}
	start, end := findColorValue(src, name)
	if start < 0 {
		if strings.TrimSpace(src) == "" {
			src = ":root {\n}"
		}
		pos := lastCSSBrace(src)
		if pos < 0 {
			d.status.Set("请在 :root 中添加变量")
			return
		}
		sep := ""
		if !strings.HasSuffix(src[:pos], "\n") {
			sep = "\n"
		}
		before := strings.TrimSpace(stripThemeComments(src[:pos]))
		if !strings.HasSuffix(before, "{") && !strings.HasSuffix(before, ";") {
			sep = ";" + sep
		}
		src = src[:pos] + sep + "  --" + name + ": " + value + ";\n" + src[pos:]
		d.replace(src)
		start, end = findColorValue(src, name)
	}
	if start >= 0 {
		d.editor.SetTextSelection(utf8.RuneCountInString(src[:start]), utf8.RuneCountInString(src[:end]))
		d.editor.Focus()
	}
}

// Blank comments with the same byte length so source offsets remain valid
// even when a comment contains Chinese text, variable names or braces.
func stripThemeComments(src string) string {
	b := []byte(src)
	for i := 0; i < len(b); {
		if i+1 >= len(b) || b[i] != '/' || b[i+1] != '*' {
			i++
			continue
		}
		n := strings.Index(src[i+2:], "*/")
		if n < 0 {
			break
		}
		for end := i + 4 + n; i < end; i++ {
			b[i] = ' '
		}
	}
	return string(b)
}
func lastCSSBrace(src string) int { return strings.LastIndexByte(stripThemeComments(src), '}') }
func findColorValue(src, name string) (int, int) {
	masked := stripThemeComments(src)
	start := strings.IndexByte(masked, '{') + 1
	for start < len(masked) {
		n := strings.IndexAny(masked[start:], ";}")
		if n < 0 {
			break
		}
		row := masked[start : start+n]
		lhs, rhs, ok := strings.Cut(row, ":")
		if ok && strings.TrimSpace(lhs) == "--"+name {
			leading := len(rhs) - len(strings.TrimLeft(rhs, " \t\n\r"))
			i := start + len(lhs) + 1
			return i + leading, i + len(strings.TrimRight(rhs, " \t\n\r"))
		}
		start += n + 1
	}
	return -1, -1
}

func paletteToday(t time.Time) string {
	return t.Format("1 月 2 日") + "  ·  周" + agendaWeekday(t)
}
