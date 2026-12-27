package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (l *templateLibrary) trigger(kind string) {
	ui.ButtonBase().Label("模板库").KeepFocus().Tooltip("切换命名模板或选择默认模板").OnClick(func() {
		if l.owner.composing() {
			return
		}
		l.name.Set("")
		l.warning.Set("")
		l.panel.Set("choose")
	}).Style(s.MinWidth(0), s.Shrink(1), s.MaxWidth(s.Percent(63)), s.Padding(6, 8), s.Hover(s.Background(white)), s.Radius(7), s.Gap(6)).Children(func() {
		ui.Text(func() string {
			l.revision.Get()
			active := l.active(kind)
			if active.id == "" {
				return names[kind] + "模板"
			}
			return active.name
		}).Style(s.MinWidth(0), s.MaxLines(1), s.FontSize(13), s.TextColor(body)).TooltipTruncated()
		writingIcon("chevron-down", 14, gray)
	})
}

func (l *templateLibrary) dialog(mode string, panel ui.Element) {
	kind := l.owner.kind.Peek()
	active := l.active(kind)
	size := ui.Current().Size()
	panel.Label("命名模板").Style(s.MinWidth(0), s.MinHeight(0), s.MaxWidth(532), s.Background(insetColor), s.BorderColor(border), s.Padding(15), s.Gap(12), s.Dynamic(func() s.Attr {
		v := size.Get()
		return s.Of(s.Width(s.Px(max(250, v.Width-24))), s.MaxHeight(s.Px(max(160, v.Height-28))))
	}))
	if mode == "remove" {
		ui.Text("移除「"+active.name+"」？").Style(s.TextColor(ink), s.FontSize(16), s.FontWeight(s.Semibold), s.MaxLines(3))
		sub("此操作会丢弃该模板当前的编辑。保存模板后才会移除正式版本。已有文稿保持原样。")
		row(func() {
			button("取消移除", func() { l.panel.Set("choose") }, false).Focus()
			spacer()
			button("确认移除模板", l.removeActive, true)
		})
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.NoShrink(true)).Children(func() {
		ui.Text(names[kind]+"模板库").Style(s.FontSize(17), s.TextColor(ink), s.FontWeight(s.Semibold))
		spacer()
		writingButton("关闭模板库", "x", "", "Esc", func() { l.panel.Set("") })
	})
	sub("选择一份继续编辑。默认模板用于下次打开和新建，保存前均为草稿。")
	ui.ScrollView().Label("同类模板").Style(s.Width(s.Fill), s.Gap(5), s.MaxHeight(224), s.MinHeight(44)).Children(func() {
		for _, v := range l.groups[kind] {
			fg, bg := body, page
			if active == v {
				fg, bg = ink, whiteTint(violet, .13)
			}
			ui.Row().Style(s.Width(s.Fill), s.Radius(8), s.Background(bg), s.Gap(4), s.NoShrink(true), s.Padding(4)).Children(func() {
				ui.ButtonBase().Label("选用模板 · "+v.name).OnClick(func() { l.selectItem(kind, v) }).Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Padding(8), s.Gap(8), s.Cursor(s.CursorPointer)).Children(func() {
					writingIcon("file-text", 15, gray)
					ui.Text(v.name).Style(s.FontSize(14), s.TextColor(fg), s.MaxLines(1), s.MinWidth(0), s.Grow(1)).TooltipTruncated()
				})
				ui.DynamicOn(func() bool { l.revision.Get(); return l.preferred[kind] == v.id }, func(selected bool) {
					if selected {
						ui.Text("默认").Style(s.FontSize(12), s.TextColor(deep), s.Padding(6, 9))
						return
					}
					writingButton("设为默认 · "+v.name, "", "设为默认", "", func() {
						l.preferred[kind] = v.id
						l.revision.Set(l.revision.Peek() + 1)
					})
				})
			})
		}
	})
	writingRule(false)
	ui.TextInput(l.name).Placeholder("模板名称").OnSubmit(func() { l.setName(true) }).Label("模板名称").Style(textField(), s.MinWidth(0), s.NoShrink(true))
	ui.DynamicOn(l.warning.Get, func(warning string) {
		if warning != "" {
			ui.Text(warning).Style(s.FontSize(13), s.TextColor(colors["orange"]))
		}
	})
	row(func() {
		if active.id != "" {
			templateAction("移除模板", func() { l.panel.Set("remove") }, false, true)
			templateAction("重命名", func() { l.setName(false) }, false, true)
		}
		spacer()
		templateAction("创建副本", func() { l.setName(true) }, true, true)
	})
}
