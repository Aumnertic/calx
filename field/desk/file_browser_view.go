package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type fileBrowserLayout struct{ narrow, compact bool }

func (a *state) fileBrowserPage() {
	b := a.fileBrowser
	if b == nil {
		return
	}
	size := ui.Current().Size()
	first := true
	ui.Watch(func() [2]string { return [2]string{b.query.Get(), b.kind.Get()} }, func(_, _ [2]string) {
		if first {
			first = false
			return
		}
		b.filter(entityFileKey{})
	})
	for _, mod := range []ui.Modifiers{ui.Ctrl, ui.Super} {
		ui.Shortcut(mod, ui.KeyF, func() {
			if b.canAct() {
				b.focusSearch()
			}
		})
		ui.Shortcut(mod, ui.KeyN, func() {
			if b.canAct() {
				b.newMenu.Set(true)
			}
		})
	}
	ui.Column().Label("工作区文件").OnFileDrop(func(paths []string) {
		if !a.dropWorkspaceFile(paths) {
			a.dropFilePack(paths)
		}
	}).Role(ui.RoleDialog).Style(agendaFill(), s.Background(paper), s.Overflow(s.Clip)).
		OnKey(func(k ui.KeyEvent) bool { return b.key(k.Key, k.Mods) }).Children(func() {
		ui.DynamicOn(func() fileBrowserLayout {
			v := size.Get()
			return fileBrowserLayout{narrow: v.Width < 760, compact: v.Width < 530 || v.Height < 500}
		}, func(l fileBrowserLayout) {
			b.header(l)
			writingRule(false)
			ui.Row().Style(s.Width(s.Fill), agendaVertical()).Children(func() {
				if l.narrow {
					ui.DynamicOn(b.detail.Get, func(detail bool) {
						if detail {
							b.preview(l)
						} else {
							b.catalog(l)
						}
					})
					return
				}
				b.catalog(l)
				ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(edge))
				b.preview(l)
			})
			ui.DynamicOn(b.notice.Get, func(msg string) {
				if msg == "" {
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Padding(7, 16), s.Gap(6), s.Background(insetColor), s.NoShrink(true)).Children(func() {
					ui.Text(msg).Style(agendaGrow(), s.FontSize(13), s.TextColor(body), s.MaxLines(2)).TooltipTruncated()
					writingButton("关闭文件提示", "x", "", "", func() { b.notice.Set("") }).Style(s.Height(24))
				})
			})
		})
	})
}

func (b *fileBrowser) header(l fileBrowserLayout) {
	pad := s.Padding(13, 22)
	label := func(s string) string {
		if l.compact {
			return ""
		}
		return s
	}
	if l.compact {
		pad = s.Padding(8, 9)
	}
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6), pad).Children(func() {
		ui.DynamicOn(func() bool { return l.narrow && b.detail.Get() }, func(back bool) {
			if back {
				writingButton("返回文件列表", "arrow-left", "", "Esc", b.focusSearch)
			} else {
				writingButton("关闭工作区文件", "arrow-left", "", "Esc", b.a.cancelModal)
			}
		})
		agendaLine("工作区文件", 17, ink, s.Semibold)
		spacer()
		b.mirrorButton(label("镜像"))
		writingButton("导出 ZIP", "archive", label("导出 ZIP"), "", b.exportZIP)
		ui.ButtonBase().Label("新建文件").Tooltip("新建文件   ⌘ N").
			Style(s.Height(32), s.Padding(0, 10), s.Gap(6), s.Cursor(s.CursorPointer), s.Background(whiteTint(violet, .15)), s.Radius(8), s.Hover(s.Background(whiteTint(violet, .24)))).
			Children(func() {
				writingIcon("plus", 16, deep)
				agendaLine("新建", 13, deep, s.Medium)
			}).PopoverMenuButton(func(m *ui.Menu) {
			for _, kind := range append(slices.Clone(kinds), "collection", "journal") {
				if kind == "collection" {
					m.Separator()
				}
				m.Item(fileKindName(kind)).OnClick(func() {
					if b.canAct() {
						b.create(kind)
					}
				})
			}
		}, b.menuOptions(b.newMenu))
	})
}

func (b *fileBrowser) menuOptions(open *ui.Signal[bool]) ui.PopoverMenuButtonOptions {
	return ui.PopoverMenuButtonOptions{Open: open, Placement: ui.Placement{Align: s.End, EdgeMargin: 8},
		Panel: s.Of(s.MinWidth(166), s.Radius(11), s.Background(writingRaised(insetColor)), s.BorderWidth(1), s.BorderColor(edge), s.Padding(5)),
		Item:  s.Of(s.TextColor(ink), s.FontSize(13), s.Height(31), s.Radius(6))}
}

func (b *fileBrowser) mirrorButton(label string) {
	open := ui.NewSignal(false)
	trigger := ui.ButtonBase().Label("镜像状态").Tooltip("镜像位置与状态").KeepFocus().
		OnClick(func() { open.Set(!open.Peek()) }).
		Style(s.Height(31), s.MinWidth(31), s.Padding(0, 7), s.Gap(6), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer), s.Radius(7)).
		Children(func() {
			writingIcon("folder", 16, body)
			if label != "" {
				agendaLine(label, 13, body, s.Regular)
			}
			ui.Show(func() bool { return len(b.mirror.Get().conflicts) > 0 }, func() { agendaDot(colors["orange"], 6) })
		})
	size := ui.Current().Size()
	ui.PopoverBase(trigger, open, func(panel ui.Element) {
		panel.Label("镜像位置与状态").Style(s.Padding(15), s.Gap(10), s.Radius(12), s.Background(writingRaised(insetColor)), s.BorderWidth(1), s.BorderColor(edge),
			s.Shadow(s.BoxShadow{Y: 5, Blur: 22, Color: writingShadow(.34)}), s.Overflow(s.Scroll), s.Dynamic(func() s.Attr {
				v := size.Get()
				return s.Of(s.Width(s.Px(min(389, max(190, v.Width-24)))), s.MaxHeight(s.Px(max(135, v.Height-90))))
			}))
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
			agendaLine("镜像位置与状态", 15, ink, s.Semibold)
			spacer()
			writingButton("刷新镜像状态", "rotate-ccw", "", "", func() {
				b.inspectMirror()
				if b.kind.Peek() == fileConflict {
					if len(b.mirror.Peek().conflicts) == 0 {
						b.kind.Set("")
					} else {
						b.filter(entityFileKey{})
					}
				}
			})
		})
		ui.DynamicOn(b.mirror.Get, func(m *fileBrowserMirror) {
			if m.dir != "" {
				ui.Text(m.dir).Selectable().Style(s.Width(s.Fill), s.NoShrink(true), s.LineHeight(1.5), s.FontSize(13), s.TextColor(body))
			} else {
				ui.Text("当前环境没有本机镜像目录。可导出 ZIP 保存全部文件。").Style(s.Width(s.Fill), s.NoShrink(true), s.LineHeight(1.5), s.FontSize(13), s.TextColor(body))
			}
			if m.status != "" {
				ui.Text(m.status).Style(s.Width(s.Fill), s.NoShrink(true), s.FontSize(13), s.LineHeight(1.55), s.TextColor(gray))
			}
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6), s.Wrap(true)).Children(func() {
				if m.dir != "" {
					writingButton("复制镜像目录", "copy", "复制目录", "", func() { b.copyPath(""); open.Set(false) })
				}
				if n := len(m.conflicts); n > 0 {
					writingButton("查看冲突", "files", fmt.Sprintf("查看 %d 份冲突", n), "", func() {
						open.Set(false)
						b.query.Set("")
						b.kind.Set(fileConflict)
						b.focusSearch()
					}).Style(s.Background(whiteTint(colors["orange"], .17)))
				}
			})
		})
	}, ui.Placement{Align: s.End, EdgeMargin: 9})
}

func (b *fileBrowser) catalog(l fileBrowserLayout) {
	width := s.Dynamic(func() s.Attr {
		if l.narrow {
			return s.Width(s.Fill)
		}
		return s.Width(s.Px(min(354, max(278, ui.Current().Size().Get().Width*.264))))
	})
	ui.Column().Style(width, s.Height(s.Fill), s.MinHeight(0), s.Padding(15, 13, 9, 13), s.Background(page), s.NoShrink(true), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Height(38), s.Gap(8), s.Padding(0, 7, 0, 12),
			s.Background(insetColor), s.Radius(9), s.BorderWidth(1), s.BorderColor(edge)).Children(func() {
			writingIcon("search", 16, gray)
			input := ui.TextInputBase(b.query).Placeholder("标题、ID、文件名或类型").
				OnTextKey(func(k ui.TextKey) bool { return b.key(k.Key, k.Mods) })
			b.search = input
			input.Label("搜索工作区文件").Style(agendaGrow(), s.Height(33), s.FontSize(14), s.TextColor(ink), s.CaretColor(deep), s.Padding(0, 1)).Focus()
			ui.OnCleanup(func() {
				if b.search == input {
					b.search = nil
				}
			})
			ui.Show(func() bool { return b.query.Get() != "" }, func() {
				writingButton("清空文件搜索", "x", "", "Esc", func() { b.query.Set(""); b.focusSearch() }).Style(s.MinWidth(24), s.Padding(0, 3))
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(0, 6, 0, 0), s.Gap(6)).Children(func() {
			ui.ButtonBase().Label("筛选文件类型").Style(s.Height(30), s.Padding(0, 8), s.Gap(6), s.Radius(6), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer)).
				Children(func() {
					writingIcon("list-filter", 15, gray)
					ui.Text(func() string {
						switch kind := b.kind.Get(); kind {
						case "":
							return "全部类型"
						case fileConflict:
							return "冲突文件"
						default:
							return fileKindName(kind)
						}
					}).
						Style(s.FontSize(13), s.TextColor(body), s.FontWeight(s.Medium))
					writingIcon("chevron-down", 13, gray)
				}).PopoverMenuButton(b.filterMenu, b.menuOptions(nil))
			spacer()
			if !b.a.field.Settings.HideCounts {
				ui.Text(b.countLabel).Style(s.FontSize(12), s.TextColor(gray), s.MaxLines(1))
			}
		})
		b.list = ui.List(b.rows, func(r *fileBrowserRow) entityFileKey { return r.key }, func(r *fileBrowserRow, row ui.ListRow) {
			b.indexRow(r, row, l)
		}).RowHeight(57).RowLabel(func(r *fileBrowserRow) string { return r.title })
		list := b.list
		ui.OnCleanup(func() {
			if b.list == list {
				b.list = nil
			}
		})
		list.Label("文件索引").Style(s.Width(s.Fill), agendaVertical()).Children(func() {
			ui.Show(func() bool { return len(b.rows.Get()) == 0 }, func() {
				ui.Column().Style(agendaFill(), s.Align(s.Center), s.Justify(s.Center), s.Gap(11)).Children(func() {
					agendaLine("没有匹配的文件", 14, gray, s.Regular)
					writingButton("清除文件筛选", "", "清除筛选", "", func() { b.query.Set(""); b.kind.Set(""); b.focusSearch() })
				})
			})
		})
		if b.cursor.Peek() > 0 {
			list.ScrollTo(b.cursor.Peek(), 0)
		}
		if !l.compact {
			ui.Text("↑ ↓ 选择     ↵ 打开     ⌘ F 搜索").Style(s.Padding(3, 10), s.FontSize(12), s.TextColor(gray), s.NoShrink(true))
		}
	})
}

func (b *fileBrowser) filterMenu(m *ui.Menu) {
	choice := func(kind, label string, n int) {
		item := m.Item(label).Checked(b.kind.Peek() == kind).OnClick(func() { b.kind.Set(kind); b.focusSearch() })
		if !b.a.field.Settings.HideCounts {
			item.Trailing(strconv.Itoa(n))
		}
	}
	choice("", "全部类型", len(b.index))
	if n := len(b.mirror.Peek().conflicts); n > 0 {
		choice(fileConflict, "冲突文件", n)
	}
	m.Separator()
	for _, k := range append(slices.Clone(kinds), "collection", "journal", "plan", "directions", "calendar", "calendar-search", "view", "shelf", "template", "journal-template", "theme", "settings") {
		if b.counts[k] > 0 {
			choice(k, fileKindName(k), b.counts[k])
		}
	}
}

func (b *fileBrowser) indexRow(r *fileBrowserRow, row ui.ListRow, l fileBrowserLayout) {
	key := r.key
	icon := fileBrowserIcon(key.Kind)
	tone := colors[cmp.Or(kindTones[key.Kind], "gray")]
	selected := func() bool { return row.Index() == b.cursor.Get() }
	bg := page.Mix(violet, .16)
	var double bool
	ui.ButtonBase().Label("文件 · "+fileToken(key)).KeepFocus().OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress {
			double = ev.Clicks > 1
		}
	}).OnClick(func() {
		if !b.canAct() {
			return
		}
		b.cursor.Set(row.Index())
		b.notice.Set("")
		if double {
			b.openSelected()
			return
		}
		if l.narrow {
			b.detail.Set(true)
		}
	}).Style(s.Width(s.Fill), s.Height(55), s.Padding(0, 11), s.Gap(11), s.Radius(9), s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			if selected() {
				return s.Background(bg)
			}
			return s.Background(page)
		}),
		s.Hover(s.Background(white))).Children(func() {
		writingIcon(icon, 17, writingForeground(tone, page))
		ui.Column().Style(agendaGrow(), s.Gap(4)).Children(func() {
			agendaLine(r.title, 14.5, ink, s.Medium).Style(s.Width(s.Fill)).TooltipTruncated()
			agendaLine(fileKindName(key.Kind)+"    "+strings.TrimSpace(key.ID), 12, gray, s.Regular).Style(s.Width(s.Fill)).TooltipTruncated()
		})
		ui.Show(func() bool { return b.mirror.Get().conflicts[key] }, func() { agendaDot(colors["orange"], 7) })
		if l.narrow {
			writingIcon("right", 14, gray)
		}
	})
}
