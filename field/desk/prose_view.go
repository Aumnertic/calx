package main

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Content stays at reading measure. The edge controls step back on input,
// return on hover or idle, and never move the page as they change.
type proseLayout struct {
	narrow, short, tiny  bool
	title, size, leading float32
}

func (a *state) proseMeasure(width, height float32) proseLayout {
	l := proseLayout{narrow: width < 580, tiny: width < 365, short: height < 540, title: 35, size: 19, leading: 1.80}
	if l.narrow {
		l.title, l.size = 27, 17
	}
	if l.short || a.field.Settings.Compact {
		l.title, l.size, l.leading = min(l.title, 28), 16, 1.64
	}
	return l
}

func (a *state) proseQuiet() (*ui.Signal[bool], func()) {
	ctx := ui.Current()
	quiet := ui.NewSignal(false)
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	return quiet, func() {
		if a.field.Settings.ReducedMotion {
			return
		}
		if cancel != nil {
			cancel()
		}
		quiet.Set(true)
		cancel = ctx.After(1800*time.Millisecond, func() { quiet.Set(false) })
	}
}

func (a *state) prosePage(ts *textSession) {
	p := ts.prose
	size := ui.Current().Size()
	quiet, typing := a.proseQuiet()
	links := a.wikiFor(p.sheet, ts)
	finder := a.findInWriting(nil, ts)
	changed := func() {
		ts.copyRequest++
		ts.copyStatus.Set("")
		if !ts.failed.Peek() {
			ts.message.Set("")
		}
		typing()
	}
	for _, cmd := range []ui.Modifiers{ui.Ctrl, ui.Super} {
		ui.Shortcut(cmd|ui.Shift, ui.KeyM, func() { a.showTemplateText(ts) })
		ui.Shortcut(cmd|ui.Shift, ui.KeyF, ts.toggleZen)
		ui.Shortcut(cmd|ui.Shift, ui.KeyP, func() {
			if size.Peek().Width >= 900 {
				ts.toggleCompare()
			}
		})
		ui.Shortcut(cmd|ui.Shift, ui.KeyR, func() {
			if !ts.composing() {
				p.toggleReading()
			}
		})
	}
	ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0),
		s.Background(paper), s.Align(s.Center)).Children(func() {
		// Only the surrounding chrome crosses breakpoints. Keeping the
		// editable nodes mounted preserves input composition, native undo,
		// the current line and selection while the window is resized.
		measure := func() proseLayout { v := size.Get(); return a.proseMeasure(v.Width, v.Height) }
		ui.DynamicOn(p.zen.Get, func(zen bool) {
			if zen {
				ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(12, 16), a.proseChrome(quiet, .73, .35)).Children(func() {
					writingButton("退出专注", "shrink", "退出专注", "Esc", ts.toggleZen)
					spacer()
					writingButton("保存条目", "save", "保存", "⌘ S", func() { a.applyText(false) })
				})
				return
			}
			ui.DynamicOn(measure, func(l proseLayout) { a.proseHeader(ts, l, quiet, links, finder) })
		})
		sideBySide := func() bool { return p.compare.Get() && !p.zen.Get() && !p.reading.Get() && size.Get().Width >= 900 }
		inset := s.Dynamic(func() s.Attr {
			v := size.Get()
			l := measure()
			side, top := float32(34), min(float32(84), max(24, (v.Height-570)*.20))
			if l.narrow {
				side = 20
				top = min(top, 38)
			}
			if l.short || a.field.Settings.Compact {
				top = 15
			}
			return s.Padding(top, side, 0, side)
		})
		column := s.Of(s.Width(0), s.MaxWidth(780), s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0), inset)
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Height(0), s.MinHeight(0), s.Justify(s.Center)).Children(func() {
			ui.Column().Style(column).Children(func() {
				ui.DynamicOn(p.reading.Get, func(reading bool) {
					if reading {
						ui.DynamicOn(measure, func(l proseLayout) { a.proseRead(p, l, links) })
						return
					}
					if c := ts.composer(); c != nil {
						ui.Column().Style(s.Width(s.Fill), s.NoShrink(true)).Hidden(p.zen).Children(func() { ui.DynamicOn(measure, c.contextLine) })
					}
					a.pageInputs(links, measure, changed, true)
				})
			})
			ui.Show(sideBySide, func() {
				ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(edge))
				ui.Column().Label("实时预览栏").Style(column).Children(func() {
					ui.DynamicOn(measure, func(l proseLayout) { a.proseRead(p, l, links) })
				})
				// The two renderers have different line heights. Follow the
				// edit pane's progress, but leave manual reading scroll alone.
				if page := p.sheet.page; page != nil {
					ui.Watch(func() float32 {
						return page.scroll.Y() / max(1, page.scroll.MaxY()) * p.sheet.scroll.MaxY()
					}, func(y, _ float32) { p.sheet.scroll.ScrollTo(0, y) })
				}
			})
		})
		ui.DynamicOn(measure, func(l proseLayout) { a.proseNotice(ts, l); a.proseFooter(ts, l, quiet) })
	})
}

func (ts *textSession) toggleZen() {
	if !ts.writing() || ts.composing() {
		return
	}
	p := ts.prose
	if c := ts.composer(); c != nil {
		c.closePanel()
	}
	p.reading.Set(false)
	p.zen.Set(!p.zen.Peek())
}
func (ts *textSession) toggleCompare() {
	if !ts.writing() || ts.composing() {
		return
	}
	p := ts.prose
	p.reading.Set(false)
	p.zen.Set(false)
	p.compare.Set(!p.compare.Peek())
}

func (a *state) proseChrome(quiet *ui.Signal[bool], active, idle float32) s.Attr {
	if isLightPalette() {
		// Dimming translucent controls over paper otherwise erases the
		// smaller type just as the writer starts typing.
		active = 1
		idle = max(idle, .80)
	}
	if a.field.Settings.ReducedMotion {
		return s.Of()
	}
	return s.Of(s.Dynamic(func() s.Attr {
		if quiet.Get() {
			return s.Opacity(idle)
		}
		return s.Opacity(active)
	}), s.Hover(s.Opacity(1)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 175 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true}))
}

func (a *state) proseHeader(ts *textSession, l proseLayout, quiet *ui.Signal[bool], links *wikiHost, finder *writingFinder) {
	p := ts.prose
	kind := ts.base.Kind
	label := "返回"
	pad := s.Padding(16, 22)
	if l.narrow || l.short {
		pad = s.Padding(10, 9)
		label = ""
	}
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), pad, s.Gap(4), a.proseChrome(quiet, .86, .40)).Children(func() {
		writingButton("返回", "arrow-left", label, "Esc", func() {
			if !ts.composing() {
				a.cancelModal()
			}
		})
		if !l.narrow {
			writingRule(true)
		}
		ui.Row().Style(s.Gap(7), s.Padding(0, 5), s.MinWidth(0)).Children(func() {
			if ts.creating {
				if !l.narrow {
					ui.Text("新建").Style(s.FontSize(13), s.TextColor(gray))
				}
				return
			}
			if !l.narrow {
				writingIcon(kindIcons[kind], 15, gray)
			}
			description := names[kind]
			if !l.narrow {
				if group := groupNames[p.projected.Group]; kind == "track" && group != "" {
					description += "   ·   " + group
				}
				if (kind == "event" || kind == "activity") && !a.field.Settings.HideDate && p.projected.At != "" {
					date := strings.Replace(p.projected.At, "T", "  ", 1)
					description += "   ·   " + date[:min(17, len(date))]
				}
			}
			if !l.tiny {
				ui.Text(description).Style(s.FontSize(13), s.TextColor(gray), s.MaxLines(1), s.MinWidth(0))
			}
			if l.narrow {
				ui.Text(func() string {
					if p.dirtySignal() {
						return "•"
					}
					return ""
				}).Style(s.TextColor(deep), s.FontSize(13))
			}
		})
		spacer()
		writingButton("查找与替换", "search", "", "⌘ F", func() { finder.begin("find") })
		writingButton("内链", "link", "", "⇧ ⌘ L", links.overview)
		if !l.narrow {
			writingButton("专注书写", "expand", "", "⇧ ⌘ F", ts.toggleZen)
			size := ui.Current().Size()
			ui.Show(func() bool { return size.Get().Width >= 900 && !p.reading.Get() }, func() {
				writingButton("实时预览", "columns-2", "", "⇧ ⌘ P", ts.toggleCompare).Style(s.Dynamic(func() s.Attr {
					if p.compare.Get() {
						return s.Background(whiteTint(violet, .18))
					}
					return s.Background(paper)
				}))
			})
		}
		ui.DynamicOn(p.reading.Get, func(on bool) {
			icon, name := "book-open", "阅读预览"
			if on {
				icon, name = "square-pen", "编辑正文"
			}
			writingButton(name, icon, "", "⇧ ⌘ R", func() {
				if !ts.composing() {
					p.toggleReading()
				}
			})
		})
		templateIcon, saveIcon := "file-text", "save"
		if l.narrow {
			templateIcon, saveIcon = "", ""
		}
		if ts.fileOrigin != nil {
			writingButton("返回文件", templateIcon, "返回文件", "⇧ ⌘ M", func() { a.fileFromText(ts) })
		} else {
			if !l.tiny {
				writingButton("实体文件", "code", "", "", func() { a.fileFromText(ts) })
			}
			writingButton("模板文本", templateIcon, "模板文本", "⇧ ⌘ M", func() { a.showTemplateText(ts) })
		}
		writingButton("保存条目", saveIcon, "保存", "⌘ S", func() { a.applyText(false) }).
			Style(s.MinWidth(54), s.Padding(0, 11), s.Background(whiteTint(violet, .13)), s.Hover(s.Background(whiteTint(violet, .24))))
	})
}

func (p *proseDraft) dirtySignal() bool {
	p.sheet.title.Get()
	p.sheet.text.Get()
	if p.create != nil {
		p.create.observe()
	}
	return p.changed() || p.create != nil && p.create.ts.wasDirty
}

func (a *state) proseRead(p *proseDraft, l proseLayout, links *wikiHost) {
	ui.ScrollView().Label("阅读文稿").TrackScroll(p.sheet.scroll).Style(s.Width(s.Fill), s.MinHeight(0), s.Grow(1), s.Gap(20),
		s.Padding(2), a.writingMotion()).Children(func() {
		ui.Text(p.sheet.title).Style(s.NoShrink(true), s.FontSize(l.title), s.LineHeight(1.30), s.FontWeight(s.Semibold), s.TextColor(ink))
		ui.DynamicOn(p.sheet.text.Get, func(src string) {
			if strings.TrimSpace(src) == "" {
				sub("尚无正文")
				return
			}
			links.markdown(p.sheet.id, src, "", l.size, l.leading)
		})
	})
}

func (a *state) proseNotice(ts *textSession, l proseLayout) {
	ui.Dynamic(func() {
		msg := ts.message.Get()
		status := ts.copyStatus.Get()
		blocked := ts.failed.Get() || a.readErr != ""
		if blocked && msg == "" {
			msg = a.readErr
			if msg == "" {
				msg = a.formError.Get()
			}
		}
		if msg == "" && !blocked {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.MaxWidth(780), s.NoShrink(true), s.Padding(8, 20, 0, 20), s.Wrap(true), s.Gap(8)).Children(func() {
			space := s.Grow(1)
			if l.narrow && blocked {
				space = s.Of(s.Width(s.Fill), s.NoShrink(true))
			}
			ui.Text(msg).Style(space, s.MinWidth(0), s.TextColor(colors["orange"]), s.FontSize(12.5), s.LineHeight(1.45), s.MaxLines(4)).TooltipTruncated()
			if blocked {
				if status != "" {
					ui.Text(status).Style(s.TextColor(gray), s.FontSize(12))
				}
				writingButton("复制草稿", "copy", "复制草稿", "", func() { ts.copyDraft(false) }).Style(s.Background(white))
			}
		})
	})
}

func (a *state) proseFooter(ts *textSession, l proseLayout, quiet *ui.Signal[bool]) {
	p := ts.prose
	pad := s.Padding(12, 24, 23, 24)
	if l.narrow || l.short {
		pad = s.Padding(8, 8, 11, 8)
	}
	ui.Row().Hidden(p.zen).Style(s.Width(s.Fill), s.NoShrink(true), s.Justify(s.Center), pad, a.proseChrome(quiet, .93, .52)).Children(func() {
		if !l.narrow {
			ui.Row().Style(s.Width(0), s.Grow(1)).Children(func() {
				if !a.field.Settings.HideCounts {
					ui.Text(func() string { return fmt.Sprintf("%d 字符", utf8.RuneCountInString(p.sheet.text.Get())) }).
						Style(s.FontSize(12), s.TextColor(gray))
				}
			})
		}
		ui.DynamicOn(p.reading.Get, func(reading bool) {
			if reading {
				writingButton("返回编辑", "square-pen", "返回编辑", "⇧ ⌘ R", p.toggleReading).Style(s.Background(white))
				return
			}
			a.proseTools(l.narrow, func() *sheetDraft {
				if ts.composing() {
					return nil
				}
				return p.sheet
			})
		})
		if !l.narrow {
			ui.Row().Style(s.Width(0), s.Grow(1), s.Justify(s.End)).Children(func() {
				ui.Text(func() string {
					if p.dirtySignal() {
						return "未保存"
					}
					return ""
				}).Style(s.FontSize(12), s.TextColor(gray))
			})
		}
	})
}

func (a *state) proseTools(narrow bool, current func() *sheetDraft) {
	ui.Row().Style(s.Background(writingRaised(insetColor)), s.BorderWidth(1), s.BorderColor(edge), s.Radius(13), s.Padding(4, 6), s.Gap(2),
		s.Shadow(s.BoxShadow{Y: 4, Blur: 18, Color: writingShadow(.22)}), a.writingMotion()).Children(func() {
		for _, f := range []struct{ name, icon, caption, left, right, key string }{
			{"标题", "hash", "", "## ", "", ""},
			{"粗体", "", "B", "**", "**", "⌘ B"},
			{"斜体", "", "I", "*", "*", "⌘ I"},
			{"代码", "code", "", "`", "`", "⌘ `"},
			{"引用", "", "❝", "> ", "", ""},
			{"列表", "list", "", "- ", "", ""},
			{"待办", "square-check", "", "- [ ] ", "", ""},
		} {
			if f.name == "列表" {
				writingRule(true)
			}
			b := writingButton(f.name, f.icon, "", f.key, func() {
				a.formatText(current(), f.left, f.right)
			})
			if f.caption != "" {
				b.Children(func() {
					ui.Text(f.caption).Style(s.FontWeight(s.Semibold), s.FontSize(16), s.Italic(f.name == "斜体"), s.TextColor(body))
				})
			}
			if narrow {
				b.Style(s.Padding(0, 6), s.MinWidth(29))
			}
		}
		if !narrow && (a.modal.Peek() == "desk" || a.modal.Peek() == "textEntry") {
			writingRule(true)
			writingButton("打字机模式", "baseline", "", "⇧ ⌘ T", func() {
				if d := current(); d != nil && d.editor != nil && !d.composing() {
					d.editor.toggleCenter()
				}
			}).Style(s.Dynamic(func() s.Attr {
				var d *sheetDraft
				if a.modal.Get() == "desk" && a.writer != nil {
					d = a.writer.current.Get()
				} else if a.textEdit != nil && a.textEdit.prose != nil {
					d = a.textEdit.prose.sheet
				}
				if d != nil && d.page != nil && d.page.center.Get() {
					return s.Background(paper.Mix(violet, .2))
				}
				return s.Background(writingRaised(insetColor))
			}))
		}
		a.templateTool(current, narrow)
		a.versionForSheet(current)
	})
}
