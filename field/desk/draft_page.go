package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *state) draftSettings() {
	b := &a.draftBox
	settingsGroup("本机草稿箱", "notebook-pen", func() {
		ui.DynamicOn(b.enabled.Get, func(on bool) {
			label, caption := "启用本机草稿箱", "默认关闭。开启后立即生效，未保存的文稿会以明文留在"+draftPrivacyLocation+"。"
			if on {
				label, caption = "停用本机草稿箱", "已开启。停用只停止保存，已有草稿和废稿仍可手动清理。"
			}
			ui.ButtonBase().Label(label).Style(settingsLineStyle()).OnClick(func() { _ = a.setDraftBoxEnabled(!on) }).Disabled(!a.persist).Children(func() {
				icon := "square"
				if on {
					icon = "square-check"
				}
				settingsIcon(icon, 18, body)
				settingsLine(label, caption)
			})
		})
		settingsRule()
		settingsLink("打开草稿箱", "对照正式内容，继续编辑或恢复废稿。", "files", func() { a.preferenceAction("draftBox") })
		ui.Text("本机独立存储，不随工作区导出。共享设备上的其他使用者可能看到草稿。").Style(s.Padding(5, 13, 12, 13), s.FontSize(12), s.TextColor(gray), s.LineHeight(1.5), s.NoShrink(true))
		ui.DynamicOn(b.warning.Get, func(msg string) {
			if msg != "" {
				ui.Text(msg).Style(s.Padding(7, 13), s.TextColor(colors["orange"]), s.FontSize(12), s.NoShrink(true))
			}
		})
	})
}

func (a *state) draftBoxPage() {
	b := &a.draftBox
	size := ui.Current().Size()
	ui.Column().Role(ui.RoleDialog).Label("本机草稿箱").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Background(paper), s.Align(s.Center)).Children(func() {
		ui.DynamicOn(func() bool { return size.Get().Width < 800 }, func(narrow bool) {
			pad := s.Padding(22, 30)
			if narrow {
				pad = s.Padding(12)
			}
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1250), s.Grow(1), s.MinHeight(0), pad, s.Gap(12)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(8)).Children(func() {
					writingButton("关闭草稿箱", "arrow-left", "", "Esc", a.dismiss)
					ui.Text("本机草稿箱").Style(s.TextColor(ink), s.FontWeight(s.Semibold), s.FontSize(19))
					spacer()
					ui.Text(func() string {
						if b.enabled.Get() {
							return "已开启"
						}
						return "已停用"
					}).Style(s.FontSize(12), s.TextColor(gray))
					writingButton("刷新草稿", "rotate-ccw", "", "", func() {
						b.selected.Set("")
						b.status.Set("")
						a.refreshDraftBox()
					})
				})
				writingRule(false)
				ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Height(0), s.MinHeight(0), s.Gap(18)).Children(func() {
					if narrow {
						ui.DynamicOn(func() bool { return b.selected.Get() != "" }, func(open bool) {
							if open {
								a.draftInspector(true)
							} else {
								a.draftShelf(true)
							}
						})
					} else {
						a.draftShelf(false)
						ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(edge))
						a.draftInspector(false)
					}
				})
				ui.Text(func() string {
					b.revision.Get()
					if warning := b.warning.Get(); warning != "" {
						return warning
					}
					if status := b.status.Get(); status != "" {
						return status
					}
					if b.unreadable > 0 {
						return fmt.Sprintf("跳过 %d 份无法读取的草稿，原文件保留。", b.unreadable)
					}
					return "仅存在" + draftPrivacyLocation + "，不含在工作区备份中。"
				}).Style(s.FontSize(12), s.TextColor(gray), s.LineHeight(1.45), s.MaxLines(3), s.NoShrink(true)).TooltipTruncated()
			})
		})
		ui.DialogFor(b.confirm, func(id string, panel ui.Element) {
			d, ok := b.get(id)
			if !ok || !d.Trashed {
				return
			}
			panel.Style(s.Width(s.Fill), s.MaxWidth(410), s.MinWidth(0), s.Padding(18), s.Background(writingRaised(white)), s.BorderColor(border), s.Gap(14), s.Radius(12))
			ui.Text("彻底删除「"+d.Draft.Name+"」？").Style(s.TextColor(ink), s.FontSize(16), s.FontWeight(s.Semibold), s.MaxLines(3))
			sub("仅删除这份本机废稿。删除后无法从草稿箱恢复。")
			row(func() {
				button("取消删除", func() { b.confirm.Set("") }, false).Focus()
				spacer()
				button("确认彻底删除", func() { a.moveDraft(d, true) }, true)
			})
		})
	})
}

func (b *draftBoxState) get(id string) (storedDraft, bool) {
	for _, row := range b.rows {
		if row.ID == id {
			return row, true
		}
	}
	return storedDraft{}, false
}

func (a *state) draftShelf(narrow bool) {
	b := &a.draftBox
	width := s.Width(294)
	if narrow {
		width = s.Width(s.Fill)
	}
	ui.Column().Style(width, s.Height(s.Fill), s.MinWidth(0), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(7)).Children(func() {
			for _, discarded := range []bool{false, true} {
				name := "草稿"
				if discarded {
					name = "废稿"
				}
				choice(name, func() bool { return b.discarded.Get() == discarded }, func() {
					b.discarded.Set(discarded)
					b.selected.Set("")
					b.status.Set("")
					b.filter.Set("")
				})
			}
		})
		ui.TextInput(b.filter).Placeholder("搜索标题或正文").Label("搜索本机草稿").Style(textField(), s.MinWidth(0), s.NoShrink(true))
		ui.Dynamic(func() {
			b.revision.Get()
			discarded, q := b.discarded.Get(), strings.TrimSpace(b.filter.Get())
			var rows []storedDraft
			for _, record := range b.rows {
				if record.Trashed != discarded {
					continue
				}
				if q != "" && !matches(q, record.Draft.Name, record.Draft.summary(), record.Draft.markdown()) {
					continue
				}
				rows = append(rows, record)
			}
			if len(rows) == 0 {
				msg := "还没有未保存的草稿"
				if discarded {
					msg = "没有废稿"
				}
				if q != "" {
					msg = "没有匹配的文稿"
				}
				ui.Text(msg).Style(s.TextColor(gray), s.FontSize(14), s.Padding(15))
				return
			}
			ui.List(rows, func(d storedDraft) string { return d.ID }, func(d storedDraft, _ ui.ListRow) {
				ui.ButtonBase().Label("查看草稿 · "+d.ID).Style(s.Width(s.Fill), s.Height(73), s.Padding(8, 10), s.Gap(8), s.Radius(10),
					s.Dynamic(func() s.Attr {
						if b.selected.Get() == d.ID {
							return s.Background(whiteTint(violet, .14))
						}
						return s.Background(paper)
					}), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer)).OnClick(func() {
					b.selected.Set(d.ID)
					b.status.Set("")
					b.source.Set(false)
				}).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
						ui.Text(d.Draft.Name).Style(s.TextColor(ink), s.FontSize(14), s.MaxLines(1), s.MinWidth(0)).TooltipTruncated()
						ui.Text(d.Draft.summary()+"   ·   "+d.Updated.Local().Format("01.02  15:04")).Style(s.TextColor(gray), s.FontSize(12), s.MaxLines(1))
					})
					if d.Draft.conflict(&a.field) {
						ui.Text("有变化").Style(s.FontSize(12), s.TextColor(colors["orange"]))
					}
				})
			}).RowHeight(76).Label("草稿列表").Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(0))
		})
	})
}

func (a *state) draftInspector(narrow bool) {
	b := &a.draftBox
	ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Height(s.Fill), s.Gap(12)).Children(func() {
		ui.Dynamic(func() {
			b.revision.Get()
			item, ok := b.get(b.selected.Get())
			if !ok {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(560), s.Gap(13), s.Padding(28, 16)).Children(func() {
					ui.Text("找回未完成的文稿").Style(s.TextColor(ink), s.FontSize(22), s.FontWeight(s.Semibold))
					sub("从左侧选择一份草稿，对照正式版本再继续编辑。旧草稿会留下，直到你手动移除。")
					sub("草稿以明文保存在此设备上。共享设备请谨慎开启，清除浏览器数据或卸载应用可能导致草稿丢失。")
				})
				return
			}
			d := item.Draft
			conflict := d.conflict(&a.field)
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6)).Children(func() {
				if narrow {
					writingButton("返回草稿列表", "arrow-left", "", "", func() { b.selected.Set("") })
				}
				ui.Text(d.Name).Style(s.FontWeight(s.Semibold), s.FontSize(19), s.TextColor(ink), s.Grow(1), s.MinWidth(0), s.MaxLines(1)).TooltipTruncated()
				writingButton("复制草稿", "copy", "复制草稿", "", func() {
					ui.Current().WriteClipboardThen(d.markdown(), func(err error) {
						if b.selected.Peek() != item.ID {
							return
						}
						if err != nil {
							b.status.Set("复制失败，请手动选择文字")
							return
						}
						b.status.Set("已复制草稿")
					})
				})
			})
			note := "继续编辑只打开草稿，正式版本和原草稿均会保留。"
			if conflict {
				note = "正式内容已变化。保留两版将打开一个独立的想法副本，确认保存后才新建。"
				if d.Mode == "outline" {
					note = "上下文已变化。恢复会移除失效的选择，核对预览后才能创建。"
				}
				if d.Mode == "collection" {
					note = "保留两版会打开独立的集合副本，略过永久删除的条目。原集合和草稿都会保留。"
				}
				if d.Mode == "schedule" {
					note = "保留两版将打开独立的新日程，不带入关联或周计划。原日程和草稿仍会保留。"
				}
			}
			if item.Trashed {
				note = "这份废稿可以恢复。彻底删除后无法找回。"
			}
			ui.Text(note).Style(s.FontSize(13), s.TextColor(body), s.LineHeight(1.5), s.NoShrink(true))
			var diffs []draftDifference
			if d.Mode == "collection" {
				diffs = a.collectionComparison(d)
			} else {
				diffs = d.differences(&a.field)
			}
			if narrow {
				ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6)).Children(func() {
					choice("草稿内容", func() bool { return !b.source.Get() }, func() { b.source.Set(false) })
					choice("正式内容", b.source.Get, func() { b.source.Set(true) })
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(0), s.Gap(12)).Children(func() {
				if narrow {
					ui.DynamicOn(b.source.Get, func(current bool) { a.draftComparison(diffs, current) })
					return
				}
				a.draftComparison(diffs, false)
				a.draftComparison(diffs, true)
			})
			row(func() {
				if item.Trashed {
					button("彻底删除", func() { b.confirm.Set(item.ID) }, false)
					spacer()
					button("恢复草稿", func() { a.moveDraft(item, false) }, true)
					return
				}
				button("废弃草稿", func() { a.moveDraft(item, false) }, false)
				spacer()
				if conflict {
					label := "保留两版"
					if d.Mode == "outline" {
						label = "重新核对"
					}
					button(label, func() {
						if err := a.recoverLocalDraft(item, d.Mode != "outline"); err != nil {
							b.status.Set(err.Error())
						}
					}, true)
				} else {
					button("继续编辑", func() {
						if err := a.recoverLocalDraft(item, false); err != nil {
							b.status.Set(err.Error())
						}
					}, true)
				}
			})
		})
	})
}

func (a *state) draftComparison(diffs []draftDifference, current bool) {
	role := "草稿"
	if current {
		role = "正式版本"
	}
	ui.ScrollView().Label("对照 · "+role).Style(s.Width(0), s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Background(page), s.Padding(14), s.Radius(11), s.Gap(12)).Children(func() {
		ui.Text(role).Style(s.TextColor(deep), s.FontSize(13), s.NoShrink(true))
		for _, diff := range diffs {
			if len(diffs) > 1 {
				writingRule(false)
				ui.Text(diff.title).Style(s.TextColor(ink), s.FontWeight(s.Medium), s.FontSize(15), s.NoShrink(true))
			}
			text := diff.local
			if current {
				text = diff.current
			}
			if text == "" {
				text = "（空白）"
			}
			ui.Text(text).Selectable().Style(s.Width(s.Fill), s.TextColor(body), s.FontSize(14), s.LineHeight(1.6), s.NoShrink(true))
		}
	})
}
