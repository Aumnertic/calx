package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type settingsSize struct {
	column, narrow, tiny bool
}
type preferenceTab struct{ key, title, icon string }

var preferenceTabs = []preferenceTab{
	{"display", "显示", "monitor"},
	{"layout", "集合", "folders"},
	{"tools", "工具", "sliders-horizontal"},
	{"keys", "快捷键", "command"},
	{"data", "数据", "inbox"},
	{"calendar", "日历", "calendar-days"},
}

func settingsIcon(name string, d float32, c col) {
	if icon := glyphs[name]; icon != nil {
		ui.Icon(icon).Style(s.Width(s.Px(d)), s.Height(s.Px(d)), s.TextColor(c), s.NoShrink(true))
	}
}

func settingsTextLine(t string, sz float32, c col, weight s.Weight) ui.Element {
	return ui.Text(t).Style(s.TextColor(c), s.FontSize(sz), s.FontWeight(weight), s.MaxLines(1), s.Shrink(1), s.MinWidth(0))
}

func settingsButton(label, glyph string, fn func(), active bool) ui.Element {
	fg, bg := body, insetColor
	if active {
		fg, bg = deep, whiteTint(violet, .14)
	}
	return ui.ButtonBase().Label(label).OnClick(fn).Style(s.Padding(7, 11), s.Gap(6), s.Background(bg), s.Hover(s.Background(whiteTint(violet, .18))), s.Radius(8), s.Cursor(s.CursorPointer)).Children(func() {
		settingsIcon(glyph, 15, fg)
		settingsTextLine(label, 13, fg, s.Medium)
	})
}

func settingsIconAction(icon, label string, fn func()) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(label).OnClick(fn).
		Style(s.Width(30), s.Height(30), s.Radius(8), s.Hover(s.Background(border)), s.Cursor(s.CursorPointer)).
		Children(func() { settingsIcon(icon, 16, body) })
}

func settingsGroup(title, icon string, fn func()) {
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Padding(1, 4), s.NoShrink(true)).Children(func() {
			settingsIcon(icon, 15, gray)
			settingsTextLine(title, 13, gray, s.Medium)
		})
		ui.Column().Style(s.Width(s.Fill), s.Background(page), s.BorderWidth(1), s.BorderColor(edge), s.Radius(14), s.Padding(6), s.Gap(1), s.NoShrink(true)).Children(fn)
	})
}

func settingsPair(d settingsSize, left, right func()) {
	align := s.Of(s.Width(s.Fill), s.Gap(16), s.NoShrink(true))
	if d.column {
		ui.Column().Style(align).Children(func() { left(); right() })
	} else {
		ui.Row().Style(align, s.Align(s.Start)).Children(func() {
			for _, content := range []func(){left, right} {
				ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Gap(16)).Children(content)
			}
		})
	}
}

func settingsLine(title, caption string) {
	ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
		ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(ink), s.LineHeight(1.33), s.MaxLines(2))
		if caption != "" {
			ui.Text(caption).Style(s.TextColor(gray), s.FontSize(12.5), s.LineHeight(1.47), s.MaxLines(3))
		}
	})
}
func settingsLineStyle() s.Attr {
	return s.Of(s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.Justify(s.Start), s.Padding(12, 13), s.Radius(9), s.Cursor(s.CursorPointer), s.Hover(s.Background(insetColor)), s.NoShrink(true))
}
func settingsLink(title, caption, glyph string, fn func()) ui.Element {
	return ui.ButtonBase().Label(title).Style(settingsLineStyle()).OnClick(fn).Children(func() {
		settingsIcon(glyph, 18, body)
		settingsLine(title, caption)
		settingsIcon("arrow-up-right", 15, gray)
	})
}
func settingsSpacer() {
	ui.Box().Style(s.Grow(1), s.MinWidth(0))
}
func settingsRule() {
	ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(edge), s.NoShrink(true))
}

func (a *state) settingsPage() {
	assets()
	p := &a.settings
	if len(p.history) == 0 {
		return
	}
	ui.OnCleanup(func() { p.preview = caretPreview{} })
	ui.Column().Role(ui.RoleDialog).Label("calx 设置").Style(
		s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Background(paper), s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.DynamicOn(func() settingsSize {
			size := ui.Current().Size().Get()
			return settingsSize{column: size.Width < 795, narrow: size.Width < 630, tiny: size.Width < 430 || size.Height < 560}
		}, func(d settingsSize) {
			pad, gap := float32(28), float32(20)
			if d.column {
				pad, gap = 18, 15
			}
			if d.tiny {
				pad, gap = 12, 11
			}
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MaxWidth(978), s.MaxHeight(715), s.Padding(pad), s.Gap(gap), s.Align(s.Center)).Children(func() {
				a.preferencesHeader(d)
				a.preferencesTabs(d)
				p.scroll = ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Height(0), s.MinHeight(1), s.Padding(3, 5, 12, 5), s.Gap(16)).Role(ui.RoleTabPanel).Label("设置内容")
				p.scroll.Children(func() {
					ui.Dynamic(func() {
						a.revision.Get()
						search := strings.TrimSpace(a.filter.Get())
						if search != "" {
							a.preferenceResults(search)
							return
						}
						switch p.category {
						case "calendar":
							a.calendarPreferences(d)
						case "display":
							a.displayPreferences(d)
						case "layout":
							a.layoutPreferences(d)
						case "tools":
							a.toolPreferences(d)
						case "keys":
							a.keyboardPreferences(d)
						case "data":
							a.dataPreferences(d)
						}
					})
				})
				ui.Dynamic(func() { a.revision.Get(); a.preferencesFooter(d) })
			})
		})
		for _, mod := range []ui.Modifiers{ui.Ctrl, ui.Super} {
			ui.Shortcut(mod, ui.KeyF, func() { p.lookup.Focus() })
			ui.Shortcut(mod, ui.KeyS, a.savePreferences)
			ui.Shortcut(mod, ui.KeyZ, func() { a.editPreferencesBy(-1) })
			ui.Shortcut(mod|ui.Shift, ui.KeyZ, func() { a.editPreferencesBy(1) })
		}
	})
}

func (a *state) preferencesHeader(d settingsSize) {
	p := &a.settings
	search := func() {
		width := s.Width(355)
		if d.narrow {
			width = s.Width(s.Fill)
		} else if d.column {
			width = s.Width(289)
		}
		ui.Row().Style(width, s.Height(40), s.Background(page), s.Radius(20), s.BorderWidth(1), s.BorderColor(border), s.Padding(3, 9, 3, 14), s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			settingsIcon("search", 16, gray)
			p.lookup = ui.TextInput(a.filter).Placeholder("搜索设置、集合或快捷键").OnChange(func() {
				p.pending = ""
				p.notice = ""
				p.scroll.ScrollTo(0, 0)
				a.update()
			}).Label("搜索设置").Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Padding(0), s.BorderWidth(0), s.TextColor(ink), s.Background(page), s.FontSize(14)).FocusRing(false)
			ui.Dynamic(func() {
				if a.filter.Get() == "" {
					if !d.tiny {
						settingsTextLine(ui.ShortcutText(ui.Cmd, ui.KeyF), 12, gray, s.Regular)
					}
				} else {
					settingsIconAction("close", "清除搜索", func() { a.filter.Set(""); p.scroll.ScrollTo(0, 0); p.lookup.Focus() })
				}
			})
		})
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Width(0), s.Grow(1), s.Align(s.Center), s.Gap(10)).Children(func() {
			settingsIconAction("arrow-left", "关闭设置", a.cancelModal)
			settingsTextLine("设置", 20, ink, s.Semibold)
		})
		if !d.narrow {
			search()
		}
		ui.Row().Style(s.Width(0), s.Grow(1), s.Align(s.Center), s.Justify(s.End), s.Gap(4)).Children(func() {
			settingsIconAction("undo", "撤销设置", func() { a.editPreferencesBy(-1) }).Disabled(func() bool { a.revision.Get(); return p.index == 0 })
			settingsIconAction("redo", "重做设置", func() { a.editPreferencesBy(1) }).Disabled(func() bool { a.revision.Get(); return p.index+1 >= len(p.history) })
		})
	})
	if d.narrow {
		search()
	}
}
func (a *state) preferencesTabs(d settingsSize) {
	p := &a.settings
	ui.Row().Role(ui.RoleTabList).Label("设置分类").Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Gap(3)).Children(func() {
		for _, tab := range preferenceTabs {
			style := s.Of(s.Height(34), s.Padding(5, 15), s.Align(s.Center), s.Gap(7), s.Radius(17), s.Cursor(s.CursorPointer), s.Hover(s.Background(insetColor)))
			if d.narrow {
				style = s.Of(style, s.Grow(1), s.Padding(5, 6))
			}
			on := func() bool { a.revision.Get(); return p.category == tab.key && strings.TrimSpace(a.filter.Get()) == "" }
			ui.ButtonBase().Role(ui.RoleTab).Label(tab.title).Selected(on).OnClick(func() { a.openPreferenceTab(tab.key) }).
				Style(style, s.Checked(s.Background(whiteTint(violet, .14)), s.TextColor(deep))).
				Children(func() {
					ui.DynamicOn(on, func(active bool) {
						fg := gray
						if active {
							fg = deep
						}
						if !d.narrow {
							settingsIcon(tab.icon, 16, fg)
						}
						settingsTextLine(tab.title, 13.5, fg, s.Medium)
					})
				})
		}
	})
}

func (a *state) preferencesFooter(d settingsSize) {
	p := &a.settings
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(10)).Children(func() {
		settingsRule()
		if p.pending != "" {
			if d.narrow {
				settingsTextLine("离开前保存修改？", 13, ink, s.Medium)
			}
			row(func() {
				if !d.narrow {
					settingsTextLine("离开前保存修改？", 13, ink, s.Medium)
				}
				settingsSpacer()
				settingsButton("留在设置", "", func() { p.pending = ""; a.update() }, false)
				settingsButton("放弃并继续", "", func() { action := p.pending; a.dismiss(); a.runPreferenceAction(action) }, false)
				button("保存并继续", a.savePreferences, true)
			})
			return
		}
		notice := p.notice != "" || a.readErr != ""
		if notice {
			sub(a.settingsCaption())
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			if a.readErr != "" && p.dirty() {
				settingsButton("复制草稿", "copy", func() { a.preferenceAction("copy") }, false)
			} else if (p.category == "display" || p.category == "layout") && strings.TrimSpace(a.filter.Peek()) == "" {
				title := "恢复默认显示"
				if p.category == "layout" {
					title = "恢复默认布局"
				}
				if d.tiny {
					title = "恢复默认"
				}
				settingsButton(title, "rotate-ccw", a.resetPreferences, false)
			}
			settingsSpacer()
			if !d.narrow && !notice {
				settingsTextLine(a.settingsCaption(), 12.5, gray, s.Regular).Style(s.MaxWidth(245))
			}
			settingsButton("取消", "", a.cancelModal, false)
			button("保存设置", a.savePreferences, true).Disabled(!p.dirty())
		})
	})
}
