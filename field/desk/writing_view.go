package main

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/syntax"
)

type writingLayout struct{ narrow, short, quiet, two bool }
type writingPane struct {
	d       *sheetDraft
	reading bool
}

func (a *state) writingMotion() s.Attr {
	if a.field.Settings.ReducedMotion {
		return s.Of()
	}
	return s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 145 * time.Millisecond, Ease: ui.EaseOut}}), s.Enter(s.Opacity(.4), s.Y(4)))
}

func writingIcon(key string, size float32, fg col) {
	if icon := glyphs[key]; icon != nil {
		ui.Icon(icon).Style(s.Width(s.Px(size)), s.Height(s.Px(size)), s.NoShrink(true), s.TextColor(fg))
	}
}

func writingButton(name, icon, caption, shortcut string, run func()) ui.Element {
	tip := name
	if shortcut != "" {
		tip += "   " + shortcut
	}
	return ui.ButtonBase().Label(name).KeepFocus().Tooltip(tip).OnClick(run).
		Style(s.Height(31), s.MinWidth(31), s.Gap(7), s.Padding(0, 8), s.Radius(7), s.Hover(s.Background(white)), s.Pressed(s.Background(border)), s.Cursor(s.CursorPointer)).
		Children(func() {
			if icon != "" {
				writingIcon(icon, 16, body)
			}
			if caption != "" {
				ui.Text(caption).Style(s.FontSize(13), s.TextColor(body), s.MaxLines(1))
			}
		})
}

func writingRule(vertical bool) {
	if vertical {
		ui.Box().Style(s.Height(15), s.Width(1), s.NoShrink(true), s.Background(border))
		return
	}
	ui.Box().Style(s.Height(1), s.Width(s.Fill), s.NoShrink(true), s.Background(edge))
}

func (a *state) writingShortcuts() {
	w := a.writer
	bind := func(mod ui.Modifiers, key ui.Key, fn func()) {
		for _, cmd := range []ui.Modifiers{ui.Ctrl, ui.Super} {
			ui.Shortcut(cmd|mod, key, func() {
				if w.panel.Peek() == "" && !w.focused.composing() {
					fn()
				}
			})
		}
	}
	bind(0, ui.KeyS, func() { a.saveDesk(false) })
	bind(0, ui.KeyP, func() { w.panel.Set("pick") })
	bind(0, ui.KeyO, func() { w.panel.Set("pick") })
	bind(0, ui.KeyF, w.beginFind)
	bind(0, ui.KeyG, a.findNext)
	bind(ui.Shift, ui.KeyG, func() { a.moveMatch(true) })
	bind(0, ui.KeyBackslash, a.writerSplit)
	bind(ui.Shift, ui.KeyF, w.toggleQuiet)
	bind(ui.Shift, ui.KeyO, func() { w.finder.begin("headings") })
	bind(ui.Shift, ui.KeyR, func() { w.toggleReading(w.focused) })
	bind(ui.Shift, ui.KeyBracketLeft, func() { w.cycle(-1) })
	bind(ui.Shift, ui.KeyBracketRight, func() { w.cycle(1) })
	bind(0, ui.KeyW, func() { a.closeDraft(w.focused) })
}

func (a *state) deskPage() {
	w := a.writer
	if w == nil || len(w.docs) == 0 {
		return
	}
	ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Background(paper)).Children(func() {
		w.finder = a.findInWriting(w, nil)
		a.writingShortcuts()
		// Native undo/redo can replace a signal without an OnChange event.
		// Mirror the drafts themselves so the global exit guard stays exact.
		ui.Watch(w.dirtyCount, func(n, prev int) {
			a.dirty = n > 0
			if prev == 0 && n > 0 {
				w.message.Set("")
			}
		})
		windowSize := ui.Current().Size()
		ui.DynamicOn(func() writingLayout {
			w.tab.Get()
			size := windowSize.Get()
			return writingLayout{narrow: size.Width < 780, short: size.Height < 540, quiet: w.quiet, two: !w.quiet && w.split && w.peer != nil && size.Width >= 780}
		}, func(layout writingLayout) {
			a.writingHeader(layout)
			ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Height(0), s.MinHeight(0)).Children(func() {
				count := 1
				if layout.two {
					count = 2
				}
				for i := range count {
					if i == 1 {
						ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(edge), s.NoShrink(true))
					}
					// Leave the unfocused editor mounted throughout navigation.
					ui.DynamicOn(func() writingPane {
						w.tab.Get()
						d := w.current.Get()
						if layout.two {
							if i == 0 {
								d = w.docs[w.active]
							} else {
								d = w.peer
							}
						}
						return writingPane{d, d.reading}
					}, func(p writingPane) { a.writingColumn(p.d, layout) })
				}
			})
			a.writingFooter(layout)
		})
		ui.DialogFor(w.panel, a.writingPanel)
		ui.Watch(w.panel.Get, func(mode, prev string) {
			if mode == "" && prev != "" {
				w.closing = nil
				w.focusBody()
			}
		})
	})
}

func (a *state) writingHeader(l writingLayout) {
	w := a.writer
	spacing := s.Padding(13, 20)
	if l.narrow || l.short || a.field.Settings.Compact {
		spacing = s.Padding(8, 9)
	}
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4), spacing).Children(func() {
		if l.quiet {
			writingButton("退出专注", "shrink", "退出专注", "Esc", w.toggleQuiet)
		} else {
			back := "原野"
			if l.narrow {
				back = ""
			}
			writingButton("返回原野", "arrow-left", back, "Esc", a.cancelModal)
			if !l.narrow {
				writingRule(true)
			}
			ui.DynamicOn(func() int { w.tab.Get(); return len(w.docs) }, func(n int) {
				writingButton("切换文稿", "notebook-tabs", fmt.Sprintf("书桌  %d", n), "⌘ P", func() { w.panel.Set("pick") })
			})
			if !l.narrow {
				writingButton("上一篇", "left", "", "⇧ ⌘ [", func() { w.cycle(-1) })
				writingButton("下一篇", "right", "", "⇧ ⌘ ]", func() { w.cycle(1) })
			}
		}
		spacer()
		if !l.narrow && !l.quiet {
			a.writingSearch(false)
			spacer()
		} else {
			writingButton("查找文稿", "search", "", "⌘ F", w.beginFind)
		}
		if !l.quiet {
			if !l.narrow {
				split := writingButton("分栏", "columns-2", "分栏", "⌘ \\", a.writerSplit)
				if l.two {
					split.Style(s.Background(white))
				}
			}
			writingButton("专注", "expand", "", "⇧ ⌘ F", w.toggleQuiet)
		}
		writingButton("保存全部", "save", "", "⌘ S", func() { a.saveDesk(false) }).
			Style(s.Padding(0, 12), s.Background(whiteTint(violet, .13)), s.Hover(s.Background(whiteTint(violet, .22)))).
			Children(func() {
				if !l.narrow {
					ui.Text("保存全部").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(deep))
				}
			})
	})
	if l.quiet || l.narrow {
		ui.DynamicOn(func() bool { return w.searching.Get() || w.find.Get() != "" }, func(shown bool) {
			if shown {
				ui.Row().Style(s.Width(s.Fill), s.Padding(0, 12, 8, 12), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
					a.writingSearch(true)
				})
			}
		})
	}
	if !l.quiet {
		writingRule(false)
	}
}

func (a *state) writingSearch(full bool) {
	w := a.writer
	width := s.Of(s.Width(320), s.MinWidth(205))
	if full {
		width = s.Of(s.Width(s.Fill), s.MaxWidth(560), s.MinWidth(0))
	}
	ui.Row().Style(width, s.Height(33), s.Padding(0, 2, 0, 10), s.Gap(2), s.Background(insetColor), s.Radius(8)).Children(func() {
		writingButton("查找与替换", "search", "", "⇧ ⌘ H", func() { w.finder.begin("find") }).Style(s.MinWidth(21), s.Height(27), s.Padding(0, 2))
		search := ui.TextInputBase(w.find).Placeholder("查找正文").OnSubmit(a.findNext).OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEscape && k.Mods == 0 {
				w.endFind()
				return true
			}
			if k.Key == ui.KeyEnter && k.Mods == ui.Shift {
				a.moveMatch(true)
				return true
			}
			return false
		}).OnChange(func() { w.match.Set(0); w.message.Set("") })
		search.Label("查找正文").OnFocus(func(on bool) {
			if on {
				w.searching.Set(true)
			}
		}).
			Style(s.Grow(1), s.MinWidth(0), s.Height(30), s.Padding(0, 6), s.FontSize(13), s.TextColor(ink))
		w.search = search
		ui.OnCleanup(func() {
			if w.search == search {
				w.search = nil
			}
		})
		ui.Text(func() string {
			q := w.find.Get()
			if q == "" {
				return ""
			}
			w.tab.Get()
			total := 0
			for _, d := range w.docs {
				total += strings.Count(strings.ToLower(d.text.Get()), strings.ToLower(q))
			}
			if w.match.Get() == 0 {
				return fmt.Sprintf("%d 处", total)
			}
			return fmt.Sprintf("%d / %d", w.match.Get(), total)
		}).Style(s.FontSize(12), s.MaxLines(1), s.TextColor(gray))
		writingButton("上一处", "chevron-up", "", "⇧ ⌘ G", func() { a.moveMatch(true) }).Style(s.MinWidth(26), s.Padding(0, 5), s.Height(27))
		writingButton("下一处", "chevron-down", "", "⌘ G", a.findNext).Style(s.MinWidth(26), s.Padding(0, 5), s.Height(27))
		ui.DynamicOn(func() bool { return w.searching.Get() || w.find.Get() != "" }, func(on bool) {
			if on {
				writingButton("结束查找", "x", "", "Esc", w.endFind).Style(s.MinWidth(26), s.Padding(0, 5), s.Height(27))
			}
		})
		if full && w.searching.Peek() {
			search.Focus()
		}
	})
}

func (a *state) writingColumn(d *sheetDraft, l writingLayout) {
	links := a.wikiFor(d, nil)
	w := a.writer
	e := a.field.entry(d.id)
	if e == nil {
		return
	}
	size, title, leading := float32(19), float32(34), float32(1.80)
	inset := s.Padding(34, 48, 0, 48)
	if l.two {
		size, title, leading = 17, 28, 1.75
		inset = s.Padding(32, 30, 0, 30)
	}
	if a.field.Settings.Compact || l.short {
		size, title, leading = 16, 25, 1.58
		inset = s.Padding(14, 26, 0, 26)
	} else if l.narrow {
		size, title = 17, 26
		inset = s.Padding(22, 22, 0, 22)
	} else if l.quiet {
		inset = s.Padding(56, 40, 0, 40)
	}
	ui.Column().Style(s.Grow(1), s.Width(0), s.Height(s.Fill), s.MinWidth(0), s.Align(s.Center), a.writingMotion(),
		s.Dynamic(func() s.Attr {
			if l.two && w.current.Get() != d {
				if isLightPalette() {
					return s.Opacity(.92)
				}
				return s.Opacity(.77)
			}
			return s.Opacity(1)
		})).Children(func() {
		if !l.quiet {
			ui.Row().Style(s.Width(s.Fill), s.Padding(9, 14), s.Gap(3), s.NoShrink(true)).Children(func() {
				writingButton("更换文稿 · "+d.id, kindIcons[e.Kind], names[e.Kind], "⌘ P", func() { w.selectDraft(d); w.panel.Set("pick") })
				if !a.field.Settings.HideDate && !l.narrow {
					ui.Text(parseDay(e.At).Format("2006.01.02")).Style(s.FontSize(12), s.TextColor(dim))
				}
				ui.Text(func() string {
					w.tab.Get()
					if d.text.Get() != d.originalText || d.title.Get() != d.originalTitle {
						return "  •"
					}
					return ""
				}).Style(s.FontSize(14), s.TextColor(deep))
				spacer()
				writingButton("内链 · "+d.id, "link", "", "⇧ ⌘ L", links.overview)
				writingButton("关联文稿 · "+d.id, "network", "", "", func() { w.selectDraft(d); w.panel.Set("near") })
				if d.reading {
					writingButton("编辑正文 · "+d.id, "square-pen", "编辑", "⇧ ⌘ R", func() { w.toggleReading(d) }).Style(s.Background(white))
				} else {
					writingButton("阅读预览 · "+d.id, "book-open", "", "⇧ ⌘ R", func() { w.toggleReading(d) })
				}
				writingButton("关闭文稿 · "+d.id, "x", "", "⌘ W", func() { a.closeDraft(d) })
			})
		}
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(826), s.Height(0), s.MinHeight(0), s.Grow(1), inset).Children(func() {
			if d.reading {
				preview := ui.ScrollView().Focusable().FocusRing(false).Label("预览 · "+d.id).TrackScroll(d.scroll).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(20)).
					OnFocus(func(on bool) {
						if on {
							w.selectDraft(d)
						}
					}).OnClick(func() { w.selectDraft(d) }).Children(func() {
					ui.Text(d.title).Style(s.FontSize(title), s.TextColor(ink), s.FontWeight(s.Semibold), s.LineHeight(1.3), s.NoShrink(true))
					if strings.TrimSpace(d.text.Peek()) == "" {
						sub("尚无正文")
					}
					ui.DynamicOn(d.text.Get, func(src string) { links.markdown(d.id, src, "", size, leading) })
				})
				d.preview = &preview
				ui.OnCleanup(func() {
					if d.preview == &preview {
						d.preview = nil
					}
				})
				if w.focused == d && w.panel.Peek() == "" {
					preview.Focus()
				}
				return
			}
			a.pageInputs(links, func() proseLayout {
				return proseLayout{narrow: l.narrow, short: l.short, title: title, size: size, leading: leading}
			}, a.deskChanged, w.focused == d && w.panel.Peek() == "")
		})
	})
}

func (a *state) writingFooter(l writingLayout) {
	w := a.writer
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(8, 12, 14, 12), s.Gap(5)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Gap(5)).Children(func() {
			if !l.narrow {
				ui.Row().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Gap(4)).Children(func() {
					writingButton("文稿大纲", "list-tree", "大纲", "⇧ ⌘ O", func() { w.finder.begin("headings") })
					if !a.field.Settings.HideCounts {
						ui.Text(func() string {
							d := w.current.Get()
							return fmt.Sprintf("%d 字符", utf8.RuneCountInString(d.text.Get()))
						}).Style(s.FontSize(12), s.TextColor(gray), s.MaxLines(1))
					}
				})
			}
			ui.DynamicOn(func() bool { w.tab.Get(); return w.current.Get().reading }, func(reading bool) {
				if reading {
					writingButton("返回编辑", "square-pen", "返回编辑", "⇧ ⌘ R", func() { w.toggleReading(w.focused) }).Style(s.Background(white))
				} else if !l.quiet {
					a.writingDock(l)
				}
			})
			if !l.narrow {
				ui.Row().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Justify(s.End), s.Gap(6)).Children(func() {
					a.writingStatus()
					writingButton("保存并编辑条目", "file-pen-line", "", "", a.writingTemplate)
				})
			}
		})
		if l.narrow {
			ui.Row().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				writingButton("文稿大纲", "list-tree", "", "⇧ ⌘ O", func() { w.finder.begin("headings") })
				a.writingStatus()
				spacer()
				writingButton("保存并编辑条目", "file-pen-line", "", "", a.writingTemplate)
			})
		}
	})
}

func (a *state) writingTemplate() {
	id := a.writer.focused.id
	if a.saveDesk(true) {
		a.openRecordedFile(id)
	}
}

func (a *state) writingStatus() {
	w := a.writer
	ui.DynamicOn(func() bool { return w.failed.Get() && w.dirtyCount() > 0 }, func(needCopy bool) {
		if needCopy {
			writingButton("复制未保存的文稿", "copy", "复制草稿", "", w.copyDirtyDrafts)
		}
	})
	ui.Text(func() string {
		if msg := w.message.Get(); msg != "" {
			return msg
		}
		n := w.dirtyCount()
		if n > 0 {
			return fmt.Sprintf("%d 篇未保存", n)
		}
		return ""
	}).Style(s.MinWidth(0), s.TextColor(gray), s.FontSize(12), s.MaxLines(2)).TooltipTruncated()
}

func (a *state) writingDock(l writingLayout) {
	a.proseTools(l.narrow, func() *sheetDraft { return a.writer.focused })
}

// Floating tools need a softer shadow over a light writing surface.
// The raised surface remains separate from the pointer's hover tint.
func writingShadow(opacity float32) col {
	if isLightPalette() {
		opacity *= .35
	}
	return black.Alpha(opacity)
}

func writingRaised(dark col) col {
	if isLightPalette() {
		return page
	}
	return dark
}

// A custom accent may be intended for large symbols rather than body
// type. Move just the difficult text toward ink on its actual surface,
// without altering the user's stored palette.
func writingForeground(fg, bg col) col {
	contrast := themeContrast(fg, bg)
	if contrast >= 4.5 {
		return fg
	}
	best := fg
	for step := 1; step <= 8; step++ {
		candidate := fg.Mix(ink, float32(step)/8)
		if ratio := themeContrast(candidate, bg); ratio > contrast {
			best, contrast = candidate, ratio
			if ratio >= 4.5 {
				break
			}
		}
	}
	return best
}

// Fenced code follows the page's accent instead of a second syntax
// palette. Leave ordinary identifiers in the body color.
func writingCodeColors() *markdown.CodeColors {
	c := &markdown.CodeColors{Text: body}
	for _, token := range []syntax.TokenKind{syntax.TokenKeyword, syntax.TokenMeta, syntax.TokenType, syntax.TokenTag, syntax.TokenHeading, syntax.TokenLink} {
		c.Tokens[token].Color = deep
	}
	for _, token := range []syntax.TokenKind{syntax.TokenString, syntax.TokenRegexp, syntax.TokenInserted} {
		c.Tokens[token].Color = colors["mint"].Mix(body, .38)
	}
	for _, token := range []syntax.TokenKind{syntax.TokenNumber, syntax.TokenConstant, syntax.TokenEscape} {
		c.Tokens[token].Color = colors["orange"].Mix(body, .32)
	}
	c.Tokens[syntax.TokenFunction].Color = ink
	c.Tokens[syntax.TokenComment].Color = gray.Mix(body, .32)
	c.Tokens[syntax.TokenInvalid].Color = colors["rose"].Mix(body, .22)
	c.Tokens[syntax.TokenDeleted].Color = c.Tokens[syntax.TokenInvalid].Color
	c.Tokens[syntax.TokenHeading].Bold = true
	c.Tokens[syntax.TokenStrong].Bold = true
	c.Tokens[syntax.TokenEmphasis].Italic = true
	for i := range c.Tokens {
		if token := &c.Tokens[i]; token.Color.IsSet() {
			token.Color = writingForeground(token.Color, insetColor)
		}
	}
	return c
}

// Entity templates, their live document previews, and the reading desk use
// the same renderer. No image loader or external link handler is installed.
func readingOptions(size, leading float32) *markdown.Options {
	theme := &markdown.Theme{
		FontSize: size, LineHeight: leading, Text: body, Muted: gray, Strong: ink, Link: writingForeground(deep, paper), Rule: edge,
		Code: writingForeground(deep, white), CodeBackground: white, CodeBlockBackground: insetColor, CodeBlockBorder: edge,
		TableBorder: border, TableHeader: white, TableStripe: page, Checkbox: violet.Mix(paper, .25), QuoteBar: violet, QuoteText: gray,
		CodeColors: writingCodeColors(), Mark: violet.Alpha(.17),
		Alerts: [5]col{colors["blue"], colors["mint"], deep, colors["orange"], colors["rose"]},
	}
	for i := range theme.Headings {
		theme.Headings[i].Color = ink
	}
	if isLightPalette() {
		theme.QuoteText = gray.Mix(body, .25)
		theme.Checkbox = theme.Link
	}
	return &markdown.Options{PreserveLineBreaks: true, Theme: theme}
}
