package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

type manuscriptLayout struct {
	narrow, compact bool
}

func (a *state) manuscriptPage() {
	m := a.manuscript
	if m == nil {
		return
	}
	ui.Column().Role(ui.RoleDialog).Label("整理成稿").Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Right(0), s.Background(paper), s.Align(s.Center)).Children(func() {
		for _, cmd := range []ui.Modifiers{ui.Super, ui.Ctrl} {
			ui.Shortcut(cmd, ui.KeyS, m.save)
			ui.Shortcut(cmd|ui.Shift, ui.KeyR, m.toggleReading)
			ui.Shortcut(cmd|ui.Alt, ui.KeyUp, func() { m.move(m.active.Peek(), -1) })
			ui.Shortcut(cmd|ui.Alt, ui.KeyDown, func() { m.move(m.active.Peek(), 1) })
		}
		ui.Watch(func() string { return m.document(true) }, func(text, prior string) {
			a.dirty = text != m.initial
			if text != prior {
				m.status.Set("")
				m.request++
			}
		})
		size := ui.Current().Size()
		ui.DynamicOn(func() manuscriptLayout {
			v := size.Get()
			return manuscriptLayout{v.Width < 860, v.Width < 535 || v.Height < 550}
		}, func(l manuscriptLayout) {
			m.header(l)
			ui.Row().Style(s.Width(s.Fill), s.MaxWidth(1240), s.Grow(1), s.MinHeight(0), s.Padding(0, 10), s.Gap(14)).Children(func() {
				if l.narrow {
					ui.DynamicOn(m.library.Get, func(library bool) {
						if library {
							m.sourceList(true)
						} else {
							m.documentPane(l)
						}
					})
				} else {
					ui.DynamicOn(m.library.Get, func(library bool) {
						if library {
							m.sourceList(false)
						} else {
							m.outline()
						}
					})
					m.documentPane(l)
				}
			})
			m.footer(l)
		})
	})
}

func (m *manuscriptSession) toggleReading() {
	if m.composing() {
		return
	}
	m.library.Set(false)
	m.reading.Set(!m.reading.Peek())
}
func (m *manuscriptSession) header(l manuscriptLayout) {
	gap, pad := float32(7), float32(17)
	if l.compact {
		gap, pad = 3, 7
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(gap), s.Padding(pad), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		back := "返回"
		if l.compact {
			back = ""
		}
		writingButton("返回画布", "arrow-left", back, "Esc", m.a.cancelModal)
		if !l.compact {
			writingRule(true)
			settingsTextLine("整理成稿", 15, ink, s.Semibold)
		}
		spacer()
		ui.DynamicOn(m.library.Get, func(lib bool) {
			title, icon := "找材料", "library"
			if lib {
				title, icon = "看提纲", "list"
			}
			if lib && l.narrow {
				title, icon = "回文稿", "feather"
			}
			writingButton(title, icon, title, "", func() {
				if m.composing() {
					return
				}
				m.sourceID.Set("")
				m.library.Set(!lib)
			})
		})
		if !l.compact {
			writingButton("写一段", "plus", "写一段", "", func() { m.add(newExcerpt(manuscriptSource{})) })
		}
		spacer()
		ui.DynamicOn(m.reading.Get, func(yes bool) {
			title, icon := "预览成稿", "book-open"
			if yes {
				title, icon = "继续编辑", "square-pen"
			}
			writingButton(title, icon, "", "⇧ ⌘ R", m.toggleReading)
		})
		label := "存为想法"
		if l.compact {
			label = "保存"
		}
		writingButton("存为想法", "save", label, "⌘ S", m.save).Style(s.Background(whiteTint(violet, .15)))
	})
}

func (m *manuscriptSession) footer(l manuscriptLayout) {
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1240), s.Padding(9, 14), s.NoShrink(true)).Children(func() {
		ui.Dynamic(func() {
			status := m.status.Get()
			if status != "" {
				ui.Text(status).Style(s.Width(s.Fill), s.TextColor(todayInk), s.MaxLines(3), s.FontSize(13), s.Padding(2))
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center)).Children(func() {
			writingButton("撤销提纲", "undo", "", "", func() { m.undo(true) }).Disabled(func() bool { m.revision.Get(); return len(m.history) == 0 })
			writingButton("重做提纲", "redo", "", "", func() { m.undo(false) }).Disabled(func() bool { m.revision.Get(); return len(m.forward) == 0 })
			if l.compact {
				writingButton("写一段", "plus", "", "", func() { m.add(newExcerpt(manuscriptSource{})) })
			}
			spacer()
			ui.Dynamic(func() {
				m.revision.Get()
				t := fmt.Sprintf("%d 段 · %d 个来源", len(m.parts), len(m.mentionIDs()))
				if !l.narrow {
					t += "    保存时将关联原条目"
				}
				settingsTextLine(t, 12, gray, s.Regular)
			})
			spacer()
			label := "复制 Markdown"
			if l.compact {
				label = ""
			}
			writingButton("复制成稿", "copy", label, "", m.copy)
		})
	})
}

func (m *manuscriptSession) tabs() {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Wrap(true), s.Gap(3)).Children(func() {
		for _, item := range [][2]string{{"selection", "所选"}, {"tray", "暂存"}, {"journals", "手记"}, {"all", "全部"}} {
			if item[0] == "selection" && len(m.selection) == 0 {
				continue
			}
			templateChoice(item[1], func() bool { return item[0] == m.group.Get() }, func() {
				m.group.Set(item[0])
				m.page.Set(0)
				m.sourceID.Set("")
			}, true)
		}
	})
}
func (m *manuscriptSession) sourceList(narrow bool) {
	width := s.Width(356)
	if narrow {
		width = s.Width(s.Fill)
	}
	ui.Column().Style(width, s.Height(s.Fill), s.MinHeight(0), s.MinWidth(0), s.Padding(13), s.Radius(12), s.Gap(10), s.Background(page)).Children(func() {
		m.tabs()
		ui.TextInput(m.query).Placeholder("标题、内容或日期").OnChange(func() { m.page.Set(0); m.sourceID.Set("") }).Label("查找材料").Style(textField())
		ui.DynamicOn(m.group.Get, func(group string) {
			if group == "journals" {
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Wrap(true), s.Gap(3)).Children(func() {
				for _, k := range []string{"", "track", "goal", "idea", "activity", "todo", "event"} {
					templateChoice(cmp.Or(names[k], "不限"), func() bool { return k == m.filter.Get() }, func() {
						m.filter.Set(k)
						m.page.Set(0)
						m.sourceID.Set("")
					}, true)
				}
			})
		})
		ui.Dynamic(func() {
			rows := m.choices()
			if len(rows) == 0 {
				sub("没有匹配的材料")
				return
			}
			if id := m.sourceID.Get(); id != "" {
				for _, src := range rows {
					if src.key() == id {
						m.sourceDetail(src)
						return
					}
				}
			}
			start := min(max(0, m.page.Get())*24, max(0, (len(rows)-1)/24)*24)
			end := min(len(rows), start+24)
			ui.ScrollView().Label("材料列表").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(4)).Children(func() {
				for _, src := range rows[start:end] {
					ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(3), s.Align(s.Center)).Children(func() {
						ui.ButtonBase().Label("查看材料 · "+src.key()).OnClick(func() { m.sourceID.Set(src.key()) }).
							Style(s.Grow(1), s.Width(0), s.Padding(9), s.Radius(7), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6)).Children(func() {
								settingsTextLine(src.title, 14, ink, s.Medium).TooltipTruncated()
								text := parseDay(src.stamp).Format("2006.01.02") + "   ·   " + names[src.kind]
								if src.journal != "" {
									text = parseDay(src.stamp).Format("2006.01.02") + "   ·   手记"
								}
								settingsTextLine(text, 12, gray, s.Regular)
							})
						})
						writingButton("插入材料 · "+src.key(), "plus", "", "", func() {
							p := newExcerpt(src)
							if src.journal != "" {
								p.mode.Set("quote")
								p.quote.Set(src.text)
							}
							m.add(p)
						})
					})
				}
			})
			if len(rows) > 24 {
				row(func() {
					writingButton("上一批材料", "left", "", "", func() { m.page.Set(start/24 - 1) }).Disabled(start == 0)
					spacer()
					settingsTextLine(fmt.Sprintf("%d–%d / %d", start+1, end, len(rows)), 12, gray, s.Regular)
					spacer()
					writingButton("下一批材料", "right", "", "", func() { m.page.Set(start/24 + 1) }).Disabled(end == len(rows))
				})
			}
		})
	})
}

func (m *manuscriptSession) sourceDetail(src manuscriptSource) {
	writingButton("材料列表", "left", "返回材料", "", func() { m.sourceID.Set("") })
	ui.Text(src.title).Style(s.Width(s.Fill), s.MaxLines(3), s.FontWeight(s.Semibold), s.FontSize(17), s.TextColor(ink))
	insert := func(text string) {
		p := newExcerpt(src)
		p.mode.Set("quote")
		p.quote.Set(text)
		m.add(p)
	}
	row(func() {
		if src.id != "" {
			writingButton("插入内链", "link", "仅内链", "", func() { m.add(newExcerpt(src)) }).Style(s.Background(white))
		}
		if src.text != "" {
			writingButton("摘引全文", "copy", "摘引全文", "", func() { insert(src.text) }).Style(s.Background(white))
		}
	})
	ui.ScrollView().Label("选择原文段落").Style(s.Width(s.Fill), s.MinHeight(0), s.Grow(1), s.Gap(10)).Children(func() {
		if src.text == "" {
			sub("这条材料没有正文")
			return
		}
		sub("点击段落即可摘引")
		for i, para := range sourceParagraphs(src.text) {
			ui.ButtonBase().Label(fmt.Sprintf("摘引第 %d 段", i+1)).OnClick(func() { insert(para) }).
				Style(s.Padding(10), s.Radius(8), s.NoShrink(true), s.Width(s.Fill), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer)).
				Children(func() {
					ui.Text(para).Style(s.Width(s.Fill), s.TextColor(body), s.LineHeight(1.62), s.FontSize(14))
				})
		}
	})
}

func (m *manuscriptSession) outline() {
	ui.Column().Style(s.Width(292), s.Height(s.Fill), s.MinHeight(0), s.Padding(15), s.Background(page), s.Radius(12), s.Gap(14)).Children(func() {
		row(func() {
			settingsTextLine("提纲", 15, ink, s.Semibold)
			spacer()
			writingButton("添加材料", "plus", "材料", "", func() { m.library.Set(true) })
		})
		ui.Dynamic(func() {
			m.revision.Get()
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(5)).Children(func() {
				for i, p := range m.parts {
					m.outlineRow(i, p)
				}
				if len(m.parts) == 0 {
					sub("先添加材料，或写一段自己的想法。")
				}
			})
		})
	})
}
func (m *manuscriptSession) outlineRow(i int, p *excerpt) {
	name := cmp.Or(p.source.title, "自己的段落")
	label := fmt.Sprintf("%d · %s", i+1, name)
	ui.ButtonBase().Label("定位 · "+label).OnClick(func() { m.selectPart(p) }).Style(s.Width(s.Fill), s.NoShrink(true), s.Cursor(s.CursorPointer),
		s.Padding(11), s.Radius(8), s.Gap(7), s.Dynamic(func() s.Attr {
			if m.active.Get() == p {
				return s.Of(s.Background(whiteTint(violet, .12)))
			}
			return s.Of(s.Background(page))
		}), s.Hover(s.Background(white))).Children(func() {
		settingsTextLine(fmt.Sprintf("%02d", i+1), 11.5, dim, s.Regular)
		ui.Dynamic(func() {
			name := cmp.Or(p.source.title, firstThought(p.annotation.Get()), "自己的段落")
			settingsTextLine(name, 14, body, s.Medium).Style(s.Width(0), s.Grow(1)).TooltipTruncated()
		})
	})
}

func (m *manuscriptSession) documentPane(l manuscriptLayout) {
	pad := float32(24)
	if l.compact {
		pad = 5
	}
	ui.Column().Style(s.Width(0), s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Padding(pad), s.Gap(19)).Children(func() {
		ui.DynamicOn(m.reading.Get, func(read bool) {
			if read {
				ui.ScrollView().Label("成稿预览").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					markdown.View(func() string { return m.document(true) }, readingOptions(16, 1.72))
				})
				return
			}
			m.heading = ui.TextInput(m.title).Placeholder("为这篇文章起个标题").OnChange(m.edited)
			m.heading.Label("成稿标题").
				Style(s.Width(s.Fill), s.Padding(6), s.FontSize(25), s.FontWeight(s.Semibold), s.TextColor(ink), s.BorderWidth(0), s.Background(paper))
			if m.title.Peek() == "" {
				m.heading.Focus()
			}
			ui.DynamicOn(func() *excerpt { m.revision.Get(); return m.active.Get() }, func(p *excerpt) {
				if p == nil {
					sub("从素材中挑选段落，或先写一段。")
					button("添加材料", func() { m.library.Set(true) }, false)
					return
				}
				m.editPart(p, l)
			})
		})
	})
}
func (m *manuscriptSession) edited() {
	m.status.Set("")
	m.request++
	m.a.dirty = m.document(false) != m.initial
}
func (m *manuscriptSession) editPart(p *excerpt, l manuscriptLayout) {
	ui.Column().Style(s.Width(s.Fill), s.MinHeight(0), s.Grow(1), s.Gap(13)).Children(func() {
		ui.Dynamic(func() {
			m.revision.Get()
			i := slices.Index(m.parts, p)
			row(func() {
				if l.narrow {
					writingButton("上一段", "left", "", "", func() {
						if i > 0 {
							m.selectPart(m.parts[i-1])
						}
					}).Disabled(i <= 0)
				}
				settingsTextLine(fmt.Sprintf("%d / %d", i+1, len(m.parts)), 12.5, gray, s.Regular)
				if l.narrow {
					writingButton("下一段", "right", "", "", func() {
						if i >= 0 && i+1 < len(m.parts) {
							m.selectPart(m.parts[i+1])
						}
					}).Disabled(i+1 >= len(m.parts))
				}
				spacer()
				writingButton("上移段落", "arrow-up", "", "⌥ ⌘ ↑", func() { m.move(p, -1) }).Disabled(i <= 0)
				writingButton("下移段落", "arrow-down", "", "⌥ ⌘ ↓", func() { m.move(p, 1) }).Disabled(i+1 >= len(m.parts))
				writingButton("移除这段", "minus", "移除", "", func() { m.remove(p) })
			})
		})
		if p.source.title != "" {
			ui.Text(p.source.title).Style(s.Width(s.Fill), s.FontSize(19), s.TextColor(ink), s.FontWeight(s.Medium), s.MaxLines(2))
			if p.source.text != "" {
				row(func() {
					if p.source.id != "" {
						templateChoice("仅引用", func() bool { return p.mode.Get() == "reference" }, func() { p.mode.Set("reference"); m.edited() }, true)
					}
					templateChoice("摘引原文", func() bool { return p.mode.Get() == "quote" }, func() {
						if p.quote.Peek() == "" {
							p.quote.Set(p.source.text)
						}
						p.mode.Set("quote")
						m.edited()
					}, true)
					writingButton("挑选其他段落", "list", "挑一段", "", func() {
						m.query.Set("")
						m.filter.Set("")
						group := "all"
						if p.source.journal != "" {
							group = "journals"
						}
						m.group.Set(group)
						m.sourceID.Set(p.source.key())
						m.library.Set(true)
					})
				})
				ui.Dynamic(func() {
					text := p.source.text
					if p.mode.Get() == "quote" {
						text = p.quote.Get()
					}
					h := float32(143)
					if l.compact {
						h = 72
					}
					ui.ScrollView().Label("引用原文").Style(s.Width(s.Fill), s.MaxHeight(h), s.MinHeight(22), s.Background(page), s.Padding(13), s.Radius(9)).
						Children(func() {
							ui.Text(text).Style(s.Width(s.Fill), s.TextColor(body), s.FontSize(14), s.LineHeight(1.56))
						})
				})
			}
		}
		writingRule(false)
		var parser writingParser
		d := &sheetDraft{text: p.annotation}
		editor := ui.TextAreaBase(p.annotation).OnChange(m.edited).Placeholder("写下自己的观点…").
			TextRanges(func() []ui.TextRange { ranges, _ := parser.markup(p.annotation.Get()); return ranges }).
			OnTextKey(func(k ui.TextKey) bool { return m.a.writingKey(d, k) })
		d.editor = sheetArea(editor)
		m.item = editor
		d.editor.Label("段落内容").Style(s.Height(0), s.Grow(1), s.MinHeight(44), s.Padding(5), s.Width(s.Fill), s.FontSize(17), s.LineHeight(1.7), s.TextColor(body))
		ui.OnCleanup(func() {
			if m.item == editor {
				m.item = nil
			}
		})
		if strings.TrimSpace(m.title.Peek()) != "" {
			d.editor.Focus()
		}
	})
}
