package main

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (r *reviewSession) sources() {
	entries := r.lineIndex()
	ui.Row().Role(ui.RoleTabList).Label("周回顾素材").Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(2)).Children(func() {
		for i, title := range []string{"活动", "回看", "承接", "下周", "暂存"} {
			tab := reviewSource(i)
			reviewPill(title, func() bool { return tab == r.source.Get() }, func() { r.selectSource(tab) }).Style(s.Grow(1), s.Padding(0, 5))
		}
	})
	ui.Row().Style(s.Width(s.Fill), s.Height(35), s.NoShrink(true), s.Align(s.Center), s.Padding(0, 8), s.Gap(7), s.Background(insetColor), s.Radius(9)).Children(func() {
		writingIcon("search", 15, gray)
		r.searchBox = ui.TextInputBase(r.search).Placeholder("查找这一页的素材").OnChange(func() {
			r.expanded.Set("")
			r.materials.ScrollTo(0, 0)
		})
		r.searchBox.Label("查找素材").OnFocus(func(on bool) {
			if on {
				r.writing.Set(false)
			}
		}).FocusRing(false).Style(s.Width(0), s.MinWidth(0), s.Grow(1), s.Height(32), s.FontSize(13.5), s.TextColor(ink))
		ui.DynamicOn(func() bool { return r.search.Get() == "" }, func(empty bool) {
			if empty {
				reviewCaption(ui.ShortcutText(ui.Cmd, ui.KeyF), 12, gray, s.Regular)
			} else {
				writingButton("清空查找", "x", "", "", func() { r.search.Set(""); r.searchBox.Focus(); r.materials.ScrollTo(0, 0) })
			}
		})
	})
	ui.DynamicOn(func() bool { return r.source.Get() == reviewCarry }, func(show bool) {
		if show {
			r.carryTabs()
		}
	})
	r.materials = ui.ScrollView().Label("周回顾素材列表").Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(0), s.Gap(16), s.Padding(4, 6, 18, 0))
	r.materials.Children(func() {
		ui.Dynamic(func() {
			source := r.source.Get()
			if source == reviewTray {
				r.trayRevision.Get()
			}
			if source == reviewActivity {
				r.weekStrip()
			}
			if source == reviewTray && len(r.tray) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
					reviewCaption(fmt.Sprintf("%d 条暂存", len(r.tray)), 13, gray, s.Regular)
					spacer()
					writingButton("带入全部暂存", "plus", "带入全部", "", r.insertTray).Style(s.Background(insetColor))
				})
			}
			filter := strings.TrimSpace(r.search.Get())
			if source == reviewCarry && r.carry.filter.Get() != "notes" {
				r.carryList(r.carry.filter.Get(), filter)
				return
			}
			groups := r.data.visible(source, &r.a.field, r.tray, filter, r.day.Get())
			if len(groups) == 0 {
				msg := []string{"这一周没有活动记录。", "没有待回看的条目。", "没有可延续的条目或手记。", "下周没有已记录的日程、截止或回看日期。", "暂存为空。展开一条素材，可以把它加入暂存。"}[source]
				if filter != "" {
					msg = "没有匹配的素材。"
				} else if source == reviewActivity && r.day.Get() >= 0 {
					msg = "这一天没有活动记录。"
				}
				ui.Text(msg).Style(s.Width(s.Fill), s.NoShrink(true), s.FontSize(14), s.TextColor(gray), s.Padding(12, 7), s.LineHeight(1.65))
				return
			}
			for groupIndex, group := range groups {
				ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(3)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(3, 8), s.Gap(7), s.Align(s.Center)).Children(func() {
						writingIcon(group.icon, 15, gray)
						reviewCaption(group.title, 13, gray, s.Medium)
						if !r.a.field.Settings.HideCounts {
							reviewCaption(fmt.Sprint(len(group.rows)), 12, dim, s.Regular)
						}
					})
					for i, fact := range group.rows {
						key := fmt.Sprintf("%d/%d/%d", source, groupIndex, i)
						r.materialRow(key, fact, entries)
					}
				})
			}
		})
	})
}

func (r *reviewSession) weekStrip() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 5), s.Gap(8), s.NoShrink(true)).Children(func() {
			if !r.a.field.Settings.HideCounts {
				reviewCaption(fmt.Sprintf("%d 条活动", r.data.activities), 14, body, s.Medium)
			}
			spacer()
			ui.DynamicOn(func() bool { return r.day.Get() >= 0 }, func(selected bool) {
				if selected {
					writingButton("显示整周", "rotate-ccw", "整周", "", func() { r.day.Set(-1); r.expanded.Set("") })
				} else {
					reviewCaption(weekRange(r.data.week.start), 12.5, gray, s.Regular).Style(s.Height(26))
				}
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.NoShrink(true)).Children(func() {
			for i, n := range r.data.days {
				label := r.data.dayLabel(i)
				active := func() bool { return r.day.Get() == i }
				tip := label
				if !r.a.field.Settings.HideCounts {
					tip += fmt.Sprintf("   %d 条活动", n)
				}
				ui.ButtonBase().Label(label).Tooltip(tip).Selected(active).Style(s.Grow(1), s.Width(0), s.MinWidth(0),
					s.Radius(9), s.Cursor(s.CursorPointer), s.Background(page), s.Hover(s.Background(white)), s.Checked(s.Background(whiteTint(violet, .16)))).
					OnClick(func() {
						if r.day.Peek() == i {
							r.day.Set(-1)
						} else {
							r.day.Set(i)
						}
						r.expanded.Set("")
					}).Children(func() {
					ui.Column().Style(s.Align(s.Center), s.Padding(8, 2), s.Gap(4), s.NoShrink(true)).Children(func() {
						reviewCaption(string([]rune("一二三四五六日")[i]), 11.5, gray, s.Regular)
						reviewCaption(r.data.week.start.AddDate(0, 0, i).Format("2"), 14, ink, s.Medium)
						color := border
						if n > 0 {
							color = violet
						}
						ui.Box().Style(s.Height(3), s.Width(10), s.Radius(2), s.Background(color))
					})
				})
			}
		})
	})
}

func (r *reviewSession) materialRow(key string, f reviewFact, entries *ui.Memo[map[string]bool]) {
	open := func() bool { return r.expanded.Get() == key }
	line := f.line()
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Radius(10), s.Dynamic(func() s.Attr {
		if open() {
			return s.Background(page)
		}
		return s.Of()
	})).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(4), s.Padding(1, 3), s.Radius(9), s.Hover(s.Background(insetColor))).Children(func() {
			ui.ButtonBase().Label("查看「"+f.title+"」").OnClick(func() {
				if r.expanded.Peek() == key {
					r.expanded.Set("")
				} else {
					r.expanded.Set(key)
				}
			}).Style(s.Grow(1), s.MinWidth(0), s.Width(0), s.Padding(8, 4), s.Gap(7), s.Justify(s.Start), s.Cursor(s.CursorPointer)).Children(func() {
				ui.DynamicOn(open, func(expanded bool) {
					if expanded {
						writingIcon("chevron-down", 14, gray)
					} else {
						writingIcon("chevron-right", 14, dim)
					}
				})
				ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(f.title).Style(s.TextColor(ink), s.FontSize(14.5), s.LineHeight(1.42), s.Dynamic(func() s.Attr {
						if open() {
							return s.MaxLines(0)
						}
						return s.MaxLines(2)
					})).TooltipTruncated()
					if f.detail != "" && f.kind != "activity" {
						reviewCaption(f.detail, 12, gray, s.Regular)
					}
				})
				if f.detail != "" && f.kind == "activity" {
					reviewCaption(f.detail, 12, gray, s.Regular)
				}
			})
			ui.DynamicOn(func() bool { return entries.Get()[line] }, func(included bool) {
				if included {
					writingButton("已写入「"+f.title+"」", "check", "", "", func() { r.showWriting(true) }).Style(s.Background(whiteTint(violet, .13)))
				} else {
					writingButton("写入「"+f.title+"」", "plus", "", "", func() { r.insert(r.stage.Peek(), line) })
				}
			})
		})
		ui.DynamicOn(open, func(expanded bool) {
			if !expanded {
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 12, 12, 17), s.Gap(8), s.NoShrink(true)).Children(func() {
				if f.note != "" {
					ui.Text(f.note).Style(s.FontSize(13.5), s.TextColor(body), s.Width(s.Fill), s.LineHeight(1.6)).Selectable()
				}
				if f.next != "" {
					writingButton("写入下一步「"+f.title+"」", "arrow-right", "写入下一步", "", func() {
						r.insert(r.stage.Peek(), "- "+f.title+" · "+f.next)
					})
					if f.next != f.detail {
						ui.Text(f.next).Style(s.FontSize(13), s.TextColor(gray), s.Width(s.Fill), s.LineHeight(1.55))
					}
				}
				row(func() {
					for i, title := range []string{"写入周报", "带到下周"} {
						writingButton(title+"「"+f.title+"」", "", title, "", func() { r.insert(i, line) }).Style(s.Background(insetColor))
					}
					if f.id != "" {
						writingButton("处理「"+f.title+"」", "arrow-right", "承接", "", func() { r.inspectCarry(f.id) })
						ui.DynamicOn(func() bool { r.trayRevision.Get(); return slices.Contains(r.tray, f.id) }, func(staged bool) {
							text := "暂存"
							if staged {
								text = "取出"
							}
							writingButton(text+"「"+f.title+"」", "tray", text, "", func() { r.toggleTray(f.id) })
						})
					}
				})
			})
		})
	})
}
