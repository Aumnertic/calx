package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (f *writingFinder) dialog(panel ui.Element) {
	size := ui.Current().Size()
	panel.Style(s.Dynamic(func() s.Attr {
		v := size.Get()
		return s.Of(s.Width(s.Px(max(240, min(730, v.Width-20)))), s.Height(s.Px(max(240, min(650, v.Height-26)))))
	}), s.MaxWidth(730), s.MinWidth(0), s.MinHeight(0), s.BorderWidth(1), s.BorderColor(border),
		s.Radius(15), s.Padding(12), s.Background(page), s.Gap(10), f.a.writingMotion())
	ui.Row().Style(s.Width(s.Fill), s.Gap(2), s.NoShrink(true)).Children(func() {
		for _, tab := range []struct{ key, name string }{{"find", "查找替换"}, {"headings", "标题导航"}, {"rename", "重命名"}} {
			templateChoice(tab.name, func() bool { return f.mode.Get() == tab.key }, func() {
				if tab.key == "rename" {
					f.rename(nil)
					return
				}
				f.mode.Set(tab.key)
			}, true)
		}
		spacer()
		writingButton("关闭查找替换", "x", "", "Esc", func() { f.open.Set(false) })
	})
	ui.DynamicOn(f.mode.Get, func(mode string) {
		field := func(q *ui.Signal[string], label, placeholder string, focus bool) {
			input := ui.TextInput(q).Placeholder(placeholder).OnTextKey(f.handleKey)
			input.Label(label).Style(textField(), s.Height(36), s.MinWidth(0), s.NoShrink(true))
			if focus {
				input.Focus()
				input.SetTextSelection(0, len([]rune(q.Peek())))
			}
		}
		switch mode {
		case "headings":
			field(f.filter, "搜索标题", "查找文稿中的 Markdown 标题", true)
		case "rename":
			name := "文稿标题"
			if f.heading != nil {
				name = "小标题"
			}
			ui.Text(name+" · "+f.target.title.Peek()).Style(s.TextColor(gray), s.FontSize(13), s.NoShrink(true), s.MaxLines(1))
			field(f.name, "新标题", "新的标题", true)
		default:
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0)).Children(func() { field(f.query, "查找内容", "查找正文", true) })
				ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0)).Children(func() { field(f.replacement, "替换为", "替换为", false) })
			})
		}
		if mode == "find" || len(f.docs) > 1 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(2), s.Wrap(true), s.NoShrink(true)).Children(func() {
				if len(f.docs) > 1 {
					ui.DynamicOn(f.all.Get, func(all bool) {
						caption := "仅本篇"
						if all {
							caption = "全部文稿"
						}
						writingButton("切换查找范围", "notebook-tabs", caption, "", func() { f.all.Set(!f.all.Peek()) }).Style(s.Background(white))
					})
				}
				if mode == "find" {
					for _, flag := range []struct {
						name  string
						value *ui.Signal[bool]
					}{{"正则", f.regex}, {"全词", f.whole}, {"区分大小写", f.exact}} {
						templateChoice(flag.name, flag.value.Get, func() { flag.value.Set(!flag.value.Peek()) }, true)
					}
				}
			})
		}
	})
	ui.WatchFunc(func() string {
		f.mode.Get()
		f.all.Get()
		f.query.Get()
		f.filter.Get()
		f.name.Get()
		f.replacement.Get()
		f.exact.Get()
		f.whole.Get()
		f.regex.Get()
		return f.mode.Peek()
	}, func(_, _ string) { f.refresh() }, nil)
	writingRule(false)
	ui.DynamicOn(f.plan.Get, func(p *rewritePreview) { f.rows(p) })
	writingRule(false)
	ui.Dynamic(func() {
		f.revision.Get()
		msg := f.message.Get()
		p := f.plan.Get()
		navigation := f.mode.Get() == "headings"
		if msg == "" {
			if navigation {
				msg = fmt.Sprintf("%d 个标题  ·  Enter 定位", len(p.hits))
			} else {
				msg = fmt.Sprintf("选择 %d / %d 处", f.selected(p), len(p.hits))
				if p.external > 0 {
					msg += fmt.Sprintf(" · 另有 %d 篇不在范围内", p.external)
				}
				if p.ambiguous > 0 {
					msg += fmt.Sprintf(" · 跳过 %d 处重名", p.ambiguous)
				}
			}
		}
		ui.Text(msg).Style(s.Width(s.Fill), s.TextColor(gray), s.FontSize(12.5), s.MaxLines(2), s.NoShrink(true)).TooltipTruncated()
		row(func() {
			if len(f.undo) > 0 {
				templateAction("撤销上次替换", f.undoLast, false, true)
			}
			spacer()
			if !navigation {
				templateAction("应用到草稿", f.apply, true, true).Disabled(p.diagnostic != "" || f.selected(p) == 0)
			}
		})
	})
}

func (f *writingFinder) rows(p *rewritePreview) {
	if len(p.hits) == 0 {
		msg := p.diagnostic
		if msg == "" {
			msg = "没有匹配的内容"
		}
		if f.mode.Peek() == "headings" {
			msg = "可在正文输入 ## 和空格建立小标题。"
		}
		ui.Text(msg).Style(s.Grow(1), s.Width(s.Fill), s.Padding(12), s.TextColor(gray), s.FontSize(14), s.LineHeight(1.55), s.MaxLines(4))
		return
	}
	nav := f.mode.Peek() == "headings"
	if !nav {
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4)).Children(func() {
			writingButton("全选替换项", "", "全选", "", func() { f.selectAll(true) })
			writingButton("取消全选", "", "取消全选", "", func() { f.selectAll(false) })
			spacer()
			if f.mode.Peek() == "find" && f.regex.Peek() {
				ui.Text("$1 引用分组").Style(s.TextColor(gray), s.FontSize(12))
			}
		})
	}
	height := float32(72)
	if nav {
		height = 54
	}
	ids := make([]int, len(p.hits))
	for i := range ids {
		ids[i] = i
	}
	f.list = ui.List(ids, func(i int) int { return i }, func(i int, _ ui.ListRow) {
		hit := p.hits[i]
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Px(height-2)), s.MinWidth(0), s.Gap(6), s.Padding(0, 6), s.Radius(8),
			s.Dynamic(func() s.Attr {
				if f.index.Get() == i {
					return s.Background(whiteTint(violet, .14))
				}
				return s.Background(page)
			}), s.Hover(s.Background(white))).Children(func() {
			if !nav {
				if hit.required {
					writingIcon("pin", 15, gray)
				} else {
					ui.DynamicOn(func() bool { f.revision.Get(); return !f.omit[i] }, func(selected bool) {
						icon := "square"
						if selected {
							icon = "square-check"
						}
						writingButton(fmt.Sprintf("选择匹配 · %d", i+1), icon, "", "", func() { f.toggle(i) })
					})
				}
			}
			ui.ButtonBase().Label(fmt.Sprintf("定位匹配 · %d", i+1)).OnClick(func() {
				if hit.title {
					return
				}
				f.jump(i)
			}).Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Cursor(s.CursorPointer)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(4)).Children(func() {
					title := hit.doc.title.Peek()
					if hit.line > 0 {
						title += fmt.Sprintf("   ·   第 %d 行", hit.line)
					}
					if hit.tag != "" {
						title += "   ·   " + hit.tag
					}
					ui.Text(title).Style(s.FontSize(12), s.TextColor(gray), s.MaxLines(1), s.MinWidth(0)).TooltipTruncated()
					if nav {
						ui.Text(hit.heading.name).Style(s.Padding(0, 0, 0, float32(hit.heading.level-1)*9), s.TextColor(ink), s.FontSize(14), s.MaxLines(1), s.MinWidth(0)).TooltipTruncated()
					} else {
						ui.Text(hit.context).Style(s.FontSize(14), s.TextColor(ink), s.MaxLines(1), s.MinWidth(0)).TooltipTruncated()
						after := strings.ReplaceAll(hit.after, "\n", " ↵ ")
						if after == "" {
							after = "删除匹配内容"
						}
						ui.Text("→  "+after).Style(s.FontSize(13), s.TextColor(deep), s.MaxLines(1), s.MinWidth(0)).TooltipTruncated()
					}
				})
			})
			if nav {
				writingButton("重命名小标题 · "+hit.heading.name, "file-pen-line", "", "", func() { f.rename(hit.heading) })
			}
		})
	}).RowHeight(height)
	f.list.Label("跨文稿匹配").Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(0))
}
