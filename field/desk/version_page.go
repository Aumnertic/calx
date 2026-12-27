package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *state) versionSettings() {
	v := &a.versions
	settingsGroup("本机版本历史", "history", func() {
		ui.DynamicOn(v.revision.Get, func(_ int) {
			label := "开启版本历史"
			info := "默认关闭。开启后，已保存的条目和手记变动会以明文保存在本机。"
			if v.pref.Enabled {
				label = "暂停版本历史"
				info = "已开启，容量 " + versionCapacityName(v.pref.Capacity) + "。暂停后已有记录仍会保留。"
			}
			settingsLink(label, info, "history", func() { _ = a.saveVersionPreference(!v.pref.Enabled, v.pref.Capacity) }).Disabled(!a.persist)
		})
		settingsRule()
		settingsLink("管理版本历史", "对照段落、调整容量或清理历史。已有恢复点单独管理。", "files", func() { a.preferenceAction("versionHistory") })
		ui.DynamicOn(v.warning.Get, func(msg string) {
			if msg != "" {
				ui.Text(msg).Style(s.FontSize(12), s.TextColor(colors["orange"]), s.Padding(6, 10))
			}
		})
	})
}

func (a *state) openVersionHistory() {
	if a.hasDraft() {
		a.flash("请从正在编辑的文稿中打开版本历史。")
		return
	}
	a.versions.viewer = a.newVersionBrowser(versionTarget{}, a.dismiss)
	a.open("versionHistory")
}

func (a *state) versionPage() {
	b := a.versions.viewer
	if b == nil {
		return
	}
	ui.OnCleanup(func() {
		if a.versions.viewer == b {
			a.versions.viewer = nil
		}
	})
	ui.Column().Role(ui.RoleDialog).Label("文稿版本历史").Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Right(0), s.Background(paper), s.Align(s.Center)).Children(func() {
		size := ui.Current().Size()
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1120), s.Height(s.Fill), s.Gap(13), s.Dynamic(func() s.Attr {
			if size.Get().Width < 660 {
				return s.Padding(12)
			}
			return s.Padding(26, 30)
		})).Children(b.view)
	})
}

func (a *state) versionButton(target func() versionTarget) {
	active := ui.NewSignal[*versionBrowser](nil)
	ui.DialogFor(active, func(b *versionBrowser, panel ui.Element) {
		size := ui.Current().Size()
		panel.Label("文稿版本历史").Style(s.MinWidth(0), s.MinHeight(0), s.MaxWidth(1010), s.Gap(11), s.BorderColor(border), s.Background(paper), s.Radius(15), s.Dynamic(func() s.Attr {
			v := size.Get()
			pad := float32(20)
			if v.Width < 640 {
				pad = 12
			}
			return s.Of(s.Width(s.Px(max(240, v.Width-24))), s.Height(s.Px(max(200, min(710, v.Height-26)))), s.Padding(pad))
		}))
		b.view()
	})
	show := func() {
		t := target()
		if t.key == "" {
			return
		}
		active.Set(a.newVersionBrowser(t, func() { active.Set(nil) }))
	}
	writingButton("版本历史", "history", "", "", show).Style(s.Padding(0, 6), s.MinWidth(28))
}

func (a *state) versionForSheet(current func() *sheetDraft) {
	mode := a.modal.Peek()
	if mode != "desk" && (mode != "textEntry" || a.textEdit == nil || a.textEdit.creating) {
		return
	}
	a.versionButton(func() versionTarget {
		d := current()
		if d == nil || d.id == "" || d.composing() {
			return versionTarget{}
		}
		t := versionTarget{key: "entry/" + d.id, sheet: d}
		if mode == "textEntry" {
			t.session = a.textEdit
		}
		return t
	})
}

func (b *versionBrowser) view() {
	size := ui.Current().Size()
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(5)).Children(func() {
		writingIcon("history", 17, gray)
		ui.Text("版本历史").Style(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(ink), s.NoShrink(true))
		spacer()
		ui.DynamicOn(b.changes.Get, func(_ int) {
			label := "载入恢复点"
			if b.backups {
				label = "隐藏恢复点"
			}
			writingButton(label, "", label, "", func() { b.backups = !b.backups; b.refresh() }).Style(s.Background(white))
		})
		writingButton("关闭版本历史", "x", "", "Esc", b.close)
	})
	writingRule(false)
	type viewKey struct {
		small bool
		rev   int
	}
	ui.DynamicOn(func() viewKey { return viewKey{size.Get().Width < 710, b.changes.Get()} }, func(k viewKey) {
		if b.key == "" {
			b.subjects(k.small)
		} else {
			b.subject(k.small)
		}
	})
	ui.Text(b.caption).Style(s.Width(s.Fill), s.NoShrink(true), s.TextColor(gray), s.FontSize(12), s.LineHeight(1.5), s.MaxLines(3)).TooltipTruncated()
	ui.DialogFor(b.confirm, b.confirmation)
}

func (b *versionBrowser) subjects(narrow bool) {
	ui.TextInput(b.query).Placeholder("搜索标题、正文或版本来源").Label("检索本机历史").Style(textField(), s.MinWidth(0), s.NoShrink(true))
	ui.DynamicOn(b.query.Get, func(query string) {
		keys := b.catalog.matching(query)
		if len(keys) == 0 {
			message := "没有匹配的文稿"
			if query == "" {
				message = "还没有本机版本。开启后，每次保存会记录有变化的条目和手记。"
			}
			ui.Text(message).Style(s.FontSize(15), s.TextColor(gray), s.LineHeight(1.5), s.Grow(1), s.Padding(10))
			return
		}
		ui.List(keys, func(key string) string { return key }, func(key string, _ ui.ListRow) {
			points := b.catalog.points[key]
			ui.ButtonBase().Label("文稿历史 · "+key).OnClick(func() { b.selectSubject(key) }).Style(s.Width(s.Fill), s.Height(65), s.Radius(10), s.Gap(10), s.Padding(9, 12), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer)).Children(func() {
				writingIcon("file-text", 16, gray)
				ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
					ui.Text(b.identity(key)).Style(s.FontSize(15), s.FontWeight(s.Medium), s.TextColor(ink), s.MaxLines(1), s.MinWidth(0))
					ui.Text(points[0].At.Local().Format("2006.01.02  15:04")+"   ·   "+points[0].Origin).Style(s.FontSize(12), s.TextColor(gray), s.MaxLines(1))
				})
				ui.Text(fmt.Sprintf("%d 个版本", len(points))).Style(s.FontSize(12), s.TextColor(gray), s.NoShrink(true))
				writingIcon("right", 15, gray)
			})
		}).RowHeight(68).Label("文稿历史列表").Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(0))
	})
	writingRule(false)
	v := &b.a.versions
	ui.Text("本机版本占用 "+versionBytes(b.catalog.size)+" / "+versionCapacityName(v.pref.Capacity)+"。达到上限后先移除最早的记录。").Style(s.TextColor(body), s.FontSize(13), s.LineHeight(1.5), s.NoShrink(true))
	row(func() {
		for _, c := range versionCapacities {
			templateChoice(c.name, func() bool { v.revision.Get(); return v.pref.Capacity == c.bytes }, func() {
				if c.bytes != v.pref.Capacity {
					b.confirm.Set(c.name)
				}
			}, true)
		}
		spacer()
		templateAction("清理版本", func() { b.confirm.Set("clear") }, false, narrow).Disabled(b.catalog.size == 0)
	})
}

func (b *versionBrowser) subject(narrow bool) {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6)).Children(func() {
		if b.target.standalone() {
			writingButton("所有文稿", "arrow-left", "", "", func() { b.selectSubject("") })
		}
		ui.Text(b.identity(b.key)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(ink), s.MaxLines(1))
		if narrow && len(b.catalog.points[b.key]) > 0 {
			text := "选择版本"
			if b.listOnly {
				text = "对照"
			}
			writingButton(text, "", text, "", func() { b.listOnly = !b.listOnly; b.changes.Set(b.changes.Peek() + 1) })
		}
	})
	if len(b.catalog.points[b.key]) == 0 {
		ui.Text("这篇文稿还没有历史版本。可加载已有恢复点，或在设置的「数据」中开启本机版本历史。").Style(s.TextColor(gray), s.FontSize(14), s.LineHeight(1.6), s.Padding(10), s.Grow(1))
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Height(0), s.MinHeight(0), s.Gap(12)).Children(func() {
		if !narrow || b.listOnly {
			b.timeline(narrow)
		}
		if !narrow || !b.listOnly {
			b.diffView(narrow)
		}
	})
}

func (b *versionBrowser) timeline(narrow bool) {
	width := s.Width(209)
	if narrow {
		width = s.Width(s.Fill)
	}
	ui.List(b.timelineIDs(), func(i int) int { return i }, func(i int, _ ui.ListRow) {
		p := b.catalog.points[b.key][i]
		bg := paper
		if b.index == i {
			bg = whiteTint(violet, .13)
		}
		ui.ButtonBase().Label(fmt.Sprintf("版本 · %d", i+1)).OnClick(func() {
			b.index = i
			b.listOnly = false
			b.updateComparison()
		}).Style(s.Width(s.Fill), s.Height(66), s.Radius(9), s.Background(bg), s.Padding(9, 11), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Text(p.At.Local().Format("2006.01.02  15:04:05")).Style(s.FontSize(13.5), s.TextColor(ink), s.MaxLines(1))
				ui.Text(p.Origin).Style(s.FontSize(12), s.TextColor(gray), s.MaxLines(1), s.MinWidth(0)).TooltipTruncated()
			})
		})
	}).RowHeight(70).Label("时间线").Style(width, s.Height(s.Fill), s.MinHeight(0))
}

func (b *versionBrowser) diffView(narrow bool) {
	ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(9)).Children(func() {
		if narrow {
			ui.Text(b.prior.At.Local().Format("2006.01.02  15:04")+"   ·   "+b.prior.Origin).Style(s.TextColor(gray), s.FontSize(12), s.NoShrink(true), s.MaxLines(1))
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.NoShrink(true)).Children(func() {
			templateChoice(fmt.Sprintf("差异 %d", len(b.patches)), func() bool { return !b.full.Get() }, func() { b.full.Set(false) }, true)
			templateChoice("历史全文", b.full.Get, func() { b.full.Set(true) }, true)
			spacer()
			writingButton("复制历史全文", "copy", "复制全文", "", func() { b.copy(false) })
		})
		ui.DynamicOn(b.full.Get, func(full bool) {
			if full {
				ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Height(0), s.MinHeight(0), s.Background(page), s.Padding(15), s.Radius(10)).Children(func() {
					ui.Text(b.prior.Doc.markdown()).Selectable().Style(s.Width(s.Fill), s.FontSize(15), s.LineHeight(1.63), s.TextColor(body), s.NoShrink(true))
				})
			} else if len(b.patches) == 0 {
				ui.Text("与当前内容一致。").Style(s.FontSize(14), s.TextColor(gray), s.Grow(1))
			} else {
				b.patchList()
			}
		})
		if b.missing() {
			button("另存为新想法", b.asCopy, true)
			return
		}
		row(func() {
			if b.undo != nil {
				templateAction("撤销恢复", b.undoRestore, false, true)
			}
			if len(b.patches) > 0 {
				templateAction("选择全部", b.chooseAll, false, true)
				templateAction("复制片段", func() { b.copy(true) }, false, true).Disabled(func() bool { return b.selection.Get() == 0 })
				spacer()
				templateAction("恢复所选", func() { b.confirm.Set("restore") }, true, true).Disabled(func() bool { b.selection.Get(); return !b.canRestore() })
			}
		})
	})
}

func versionExcerpt(s string) string {
	if s == "" {
		return "（空）"
	}
	return strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\n")
}

func (b *versionBrowser) patchList() {
	ids := make([]int, len(b.patches))
	for i := range ids {
		ids[i] = i
	}
	ui.List(ids, func(i int) int { return i }, func(i int, _ ui.ListRow) {
		change := b.patches[i]
		title := change.label
		if !b.target.allowed(b.live, change.key) {
			title += " · 仅可复制"
		}
		ui.ButtonBase().Label(fmt.Sprintf("勾选片段 · %d", i+1)).OnClick(func() { b.toggle(i) }).Style(s.Width(s.Fill), s.Height(127), s.Radius(10), s.Padding(9), s.Gap(8), s.Align(s.Start), s.Cursor(s.CursorPointer),
			s.Dynamic(func() s.Attr {
				b.selection.Get()
				if b.selected[i] {
					return s.Background(whiteTint(violet, .12))
				}
				return s.Background(page)
			}),
			s.Hover(s.Background(white))).Children(func() {
			ui.DynamicOn(func() bool { b.selection.Get(); return b.selected[i] }, func(yes bool) {
				icon := "square"
				if yes {
					icon = "square-check"
				}
				writingIcon(icon, 15, gray)
			})
			ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
				ui.Text(title).Style(s.FontSize(13), s.TextColor(deep), s.MaxLines(1))
				ui.Text("当前   "+versionExcerpt(change.current)).Style(s.FontSize(13), s.LineHeight(1.4), s.TextColor(gray), s.MaxLines(2), s.MinWidth(0)).TooltipTruncated()
				ui.Text("历史   "+versionExcerpt(change.past)).Style(s.FontSize(13), s.LineHeight(1.4), s.TextColor(ink), s.MaxLines(2), s.MinWidth(0)).TooltipTruncated()
			})
		})
	}).RowHeight(133).Label("版本差异").Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(0))
}

func (b *versionBrowser) confirmation(action string, panel ui.Element) {
	panel.Style(s.MinWidth(0), s.Width(s.Fill), s.MaxWidth(438), s.Padding(19), s.Radius(12), s.Gap(14), s.Background(writingRaised(white)), s.BorderColor(border))
	title, label := "调整为 "+action+"？", "应用容量"
	explanation := "超出预算的最早版本将被移除。工作区和恢复点保持不变。"
	switch action {
	case "restore":
		title = fmt.Sprintf("恢复 %d 处到草稿？", len(b.selected))
		label = "应用历史片段"
		explanation = "仅替换已勾选的部分。未选中的当前文字会保留，正式内容仍须另行保存。"
	case "clear":
		title, label = "清理本机版本历史？", "确认清理版本"
		explanation = "将永久删除本机记录的有效历史版本。不会删除正式内容、草稿或独立恢复点。"
	}
	ui.Text(title).Style(s.FontSize(17), s.TextColor(ink), s.FontWeight(s.Semibold))
	sub(explanation)
	row(func() {
		button("取消操作", func() { b.confirm.Set("") }, false).Focus()
		spacer()
		button(label, func() {
			if action == "restore" {
				b.restore()
			} else {
				b.manage(action)
			}
		}, true)
	})
}
