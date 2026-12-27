package main

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func directionText(t string, sz float32, color col) {
	ui.Text(t).Style(s.Width(s.Fill), s.NoShrink(true), s.FontSize(sz), s.TextColor(color), s.LineHeight(1.68)).Selectable()
}
func directionSubhead(label string, n int, hide bool) {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(7), s.Padding(3, 0)).Children(func() {
		reviewCaption(label, 14, body, s.Medium)
		if n > 0 && !hide {
			reviewCaption(fmt.Sprint(n), 12, gray, s.Regular)
		}
	})
}
func directionEmpty(msg string) {
	ui.Text(msg).Style(s.FontSize(14), s.TextColor(gray), s.Width(s.Fill), s.LineHeight(1.6), s.Padding(5, 0), s.NoShrink(true))
}

func (d *directionSession) content() {
	ui.Column().Style(d.inlineMotion(-22), s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(12), s.Dynamic(func() s.Attr {
		if d.size().single {
			return s.Padding(0, 2)
		}
		return s.Padding(0, 10, 0, 30)
	})).Hidden(func() bool { return d.size().single && !d.detail.Get() }).Children(func() {
		ui.Dynamic(func() {
			d.revision.Get()
			c := d.index.byID[d.selected.Get()]
			if c == nil {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(13)).Children(func() {
					writingIcon("route", 26, gray)
					msg := "选择一条主线或目标"
					if len(d.index.order) == 0 {
						msg = "从一条主线或一个目标开始"
					}
					reviewCaption(msg, 16, body, s.Medium)
					writingButton("创建方向", "plus", "新建方向", "⌘ N", func() { d.begin("new") }).Style(s.Background(insetColor))
				})
				return
			}
			ui.DynamicOn(d.size, func(l directionSize) { d.subjectHeader(c, l) })
			ui.Row().Role(ui.RoleTabList).Label("方向详情").Style(s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true), s.Gap(5)).Children(func() {
				for _, opt := range [][2]string{{"progress", "进展"}, {"links", "关联"}, {"journal", "手记"}, {"manage", "管理"}} {
					reviewPill(opt[1], func() bool { return d.tab.Get() == opt[0] }, func() { d.tab.Set(opt[0]) })
				}
			})
			writingRule(false)
			ui.DynamicOn(d.tab.Get, func(tab string) {
				ui.ScrollView().Label("方向内容").Style(d.inlineMotion(12), s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(0), s.Gap(15), s.Padding(3, 10, 35, 1)).Children(func() {
					switch tab {
					case "progress":
						d.progress(c)
					case "links":
						d.relationships(c)
					case "journal":
						d.journals(c)
					case "manage":
						d.manage(c)
					}
				})
			})
		})
	})
}

func (d *directionSession) subjectHeader(c *directionCard, l directionSize) {
	e := c.entry
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true), s.Gap(6)).Children(func() {
		if len(d.trail) > 0 {
			writingButton("上个方向", "arrow-left", "上个方向", "Esc", d.back)
			writingRule(true)
		} else if l.single {
			writingButton("方向列表", "arrow-left", "列表", "Esc", d.back)
			writingRule(true)
		}
		writingIcon(kindIcons[e.Kind], 15, gray)
		label := names[e.Kind]
		if e.Kind == "track" && e.Group != "" {
			label += " · " + groupNames[e.Group]
		}
		if !c.active() {
			label += "  ·  " + c.description()
		}
		reviewCaption(label, 13, gray, s.Regular)
		spacer()
		if d.unit == "week" && (c.active() || c.selected()) {
			icon := "circle-plus"
			if c.selected() {
				icon = "circle-check"
			}
			b := writingButton("切换本周关注", icon, d.weeklySummary(c), "", func() { d.toggleChoice(e.ID) })
			if c.selected() {
				b.Style(s.Background(whiteTint(violet, .14)))
			}
		} else if c.selected() {
			reviewCaption(d.weeklySummary(c), 12, gray, s.Regular)
		}
	})
	size := float32(29)
	if l.tiny || l.compact {
		size = 22
	}
	ui.Text(e.Title).Style(s.Width(s.Fill), s.NoShrink(true), s.TextColor(ink), s.FontSize(size), s.FontWeight(s.Semibold), s.LineHeight(1.32), s.MaxLines(2)).TooltipTruncated()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(5), s.NoShrink(true)).Children(func() {
		writingButton("记录进展", "plus", "记录进展", "⌘ ↵", func() { d.begin("log") }).Style(s.Background(whiteTint(violet, .13)))
		writingButton("编辑方向", "square-pen", "下一步", "", func() { d.begin("edit") })
		writingButton("建立关联", "link", "添加关联", "", func() { d.begin("link") })
		if !l.tiny && c.reminder != "" {
			spacer()
			writingButton("查看提醒", "calendar-clock", c.reminder, "", func() { d.tab.Set("manage") })
		}
	})
}

func (d *directionSession) progress(c *directionCard) {
	e := c.entry
	if e.Next != "" {
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(5), s.Padding(0, 12), s.BorderWidth(0, 0, 0, 2), s.BorderColor(violet.Alpha(.66))).Children(func() {
			reviewCaption("下一步", 12.5, gray, s.Medium)
			directionText(e.Next, 16, ink)
		})
	}
	if e.Progress != "" {
		directionText(e.Progress, 14, body)
	}
	if c.reminder != "" {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7), s.NoShrink(true)).Children(func() {
			writingIcon("calendar-clock", 15, deep)
			reviewCaption(c.reminder, 13, deep, s.Medium)
			spacer()
			writingButton("查看回看设置", "chevron-right", "回看与截止", "", func() { d.begin("dates") })
		})
	}
	d.chart(c)
	ui.DynamicOn(d.day.Get, func(weekday int) {
		rows := c.activity
		if weekday >= 0 && d.unit == "week" && weekday < len(d.index.parts) {
			selected := d.index.parts[weekday]
			rows = slices.DeleteFunc(slices.Clone(rows), func(row directionTrace) bool { return !selected.contains(row.entry.At) })
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				reviewCaption(selected.start.Format("1 月 2 日"), 13, body, s.Medium)
				spacer()
				writingButton("显示整周", "rotate-ccw", "整周", "", func() { d.day.Set(-1) })
			})
		}
		if len(rows) == 0 {
			msg := "这段时间还没有关联活动。"
			if weekday >= 0 {
				msg = "这一天没有关联活动。"
			}
			directionEmpty(msg)
		} else {
			d.traceRows(rows)
		}
		if weekday < 0 && len(c.history) > len(c.activity) {
			more := ui.NewSignal(false)
			ui.DynamicOn(more.Get, func(show bool) {
				if show {
					outside := slices.DeleteFunc(slices.Clone(c.history), func(t directionTrace) bool { return d.index.span.contains(t.entry.At) })
					directionSubhead("其他时间的活动", len(outside), d.field().Settings.HideCounts)
					d.traceRows(outside)
				} else {
					writingButton("查看其他时间", "history", "查看其他时间的活动", "", func() { more.Set(true) })
				}
			})
		}
	})
	if e.Note != "" {
		writingRule(false)
		directionSubhead("说明", 0, true)
		directionText(e.Note, 14.5, body)
	}
}

// The bars encode actual record counts, with no progress denominator.
// A month uses the civil days in its first and last partial ISO weeks.
func (d *directionSession) chart(c *directionCard) {
	hide := d.field().Settings.HideCounts
	maxCount := 1
	for _, n := range c.counts {
		maxCount = max(maxCount, n)
	}
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(9)).Children(func() {
		label := "关联活动"
		if !hide && len(c.activity) > 0 {
			label = fmt.Sprintf("%d 条活动", len(c.activity))
			if c.inherited > 0 {
				label += fmt.Sprintf("  ·  直接 %d   经主线 %d", c.direct, c.inherited)
			}
		}
		reviewCaption(label, 13, gray, s.Medium)
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(3), s.Align(s.End)).Children(func() {
			for i, part := range d.index.parts {
				n := c.counts[i]
				title := part.start.Format("1 月 2 日")
				switch d.unit {
				case "month":
					title = part.start.Format("1 月 ") + part.label + " 日"
				case "year":
					title = part.start.Format("1 月")
				}
				tip := title
				if !hide {
					tip += fmt.Sprintf("   %d 条活动", n)
				}
				ui.ButtonBase().Label("查看 "+title).Tooltip(tip).OnClick(func() { d.drill(i) }).
					Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Height(78), s.Gap(4), s.Radius(7), s.Cursor(s.CursorPointer),
						s.Dynamic(func() s.Attr {
							if d.day.Get() == i {
								return s.Background(whiteTint(violet, .14))
							}
							return s.Background(page)
						}),
						s.Hover(s.Background(white))).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6, 1), s.Align(s.Center), s.Justify(s.End), s.Gap(5)).Children(func() {
						color, height := border, float32(2)
						if n > 0 {
							color = violet
							height = max(5, 33*float32(n)/float32(maxCount))
							if !hide {
								reviewCaption(fmt.Sprint(n), 11.5, body, s.Regular)
							}
						}
						ui.Box().Style(s.Height(s.Px(height)), s.Width(s.Percent(55)), s.MaxWidth(29), s.Radius(3), s.Background(color))
						reviewCaption(part.label, 11.5, gray, s.Regular)
					})
				})
			}
		})
	})
}

func (d *directionSession) traceRows(items []directionTrace) {
	limit := ui.NewSignal(12)
	ui.DynamicOn(limit.Get, func(count int) {
		for _, item := range items[:min(count, len(items))] {
			e := item.entry
			note := item.route(d.field())
			if note == "" {
				note = names[e.Kind]
			}
			d.detailRow(e, e.At[:min(10, len(e.At))]+"  ·  "+note, func() {
				row(func() {
					for _, id := range item.via {
						if c := d.index.byID[id]; c != nil {
							writingButton("追溯「"+c.entry.Title+"」", "route", c.entry.Title, "", func() { d.pick(id, true) })
						}
					}
				})
			})
		}
		if count < len(items) {
			writingButton("显示更多", "chevron-down", "显示更多", "", func() { limit.Set(count + 24) })
		}
	})
}

func (d *directionSession) detailRow(e *Entry, label string, details func()) {
	open := ui.NewSignal(false)
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6), s.Radius(10), s.Dynamic(func() s.Attr {
		if open.Get() {
			return s.Background(page)
		}
		return s.Of()
	})).Children(func() {
		ui.ButtonBase().Label("查看「"+e.Title+"」").OnClick(func() { open.Set(!open.Peek()) }).
			Style(s.Width(s.Fill), s.Gap(10), s.Padding(6, 8), s.Justify(s.Start), s.Align(s.Center), s.Hover(s.Background(insetColor)), s.Cursor(s.CursorPointer), s.Radius(9)).
			Children(func() {
				writingIcon(kindIcons[e.Kind], 15, gray)
				ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Text(e.Title).Style(s.Width(s.Fill), s.FontSize(15.5), s.TextColor(ink), s.LineHeight(1.35), s.MaxLines(2)).TooltipTruncated()
					ui.Text(label).Style(s.Width(s.Fill), s.FontSize(12.5), s.TextColor(gray), s.LineHeight(1.4), s.MaxLines(2)).TooltipTruncated()
				})
				ui.DynamicOn(open.Get, func(on bool) {
					if on {
						writingIcon("chevron-up", 14, gray)
					} else {
						writingIcon("chevron-down", 14, gray)
					}
				})
			})
		ui.DynamicOn(open.Get, func(on bool) {
			if !on {
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 12, 12, 12), s.Gap(9)).Children(func() {
				if e.Note != "" {
					directionText(e.Note, 14, body)
				}
				if e.Next != "" {
					directionText("下一步 · "+e.Next, 14, body)
				}
				if e.Source != "" {
					reviewCaption("来源 · "+e.Source, 12, gray, s.Regular)
				}
				if details != nil {
					details()
				}
			})
		})
	})
}

func (d *directionSession) relationships(c *directionCard) {
	if len(c.peers) == 0 && len(c.ideas) == 0 {
		directionEmpty("还没有已确认的关联。")
	}
	grouped := map[string][]directionPeer{}
	for _, edge := range c.peers {
		k := edge.entry.Kind
		if k == "activity" || k == "idea" {
			continue
		}
		category := "其他关联"
		switch {
		case edge.link.Rel == "requires":
			category = "依赖关系"
		case directionKind(k) && (edge.link.Rel == "supports" || edge.link.Rel == "progress"):
			category = "主线与目标"
		case k == "todo" || k == "event":
			category = "待办与日程"
		}
		grouped[category] = append(grouped[category], edge)
	}
	for _, category := range []string{"主线与目标", "依赖关系", "待办与日程", "其他关联"} {
		peers := grouped[category]
		if len(peers) == 0 {
			continue
		}
		directionSubhead(category, len(peers), d.field().Settings.HideCounts)
		for _, edge := range peers {
			e := edge.entry
			label := edge.label
			if c.entry.Kind == "goal" && e.Kind == "track" && edge.link.To == c.entry.ID && category == "主线与目标" {
				label = "支持此目标"
			}
			if e.Status == "done" {
				label += " · 已完成"
			} else if e.Status == "paused" {
				label += " · 已暂停"
			}
			if e.Due != "" {
				label += " · " + e.Due + " 截止"
			}
			d.detailRow(e, label, func() {
				if directionKind(e.Kind) {
					row(func() {
						writingButton("前往「"+e.Title+"」", "arrow-right", "前往"+names[e.Kind], "", func() { d.pick(e.ID, true) })
						if edge.link.Rel == "requires" || edge.link.Rel == "supports" {
							writingButton("解除「"+e.Title+"」关联", "minus", "解除关联", "", func() { d.begin("remove").edge = edge })
						}
					})
				}
			})
		}
	}
	if len(c.ideas) > 0 {
		directionSubhead("想法", len(c.ideas), d.field().Settings.HideCounts)
		d.traceRows(c.ideas)
	}
	if c.pending > 0 {
		directionEmpty(fmt.Sprintf("另有 %d 条建议待确认，尚未计入活动。", c.pending))
	}
	if len(c.history) > 0 {
		writingButton("查看活动依据", "activity", "查看活动依据", "", func() { d.tab.Set("progress") })
	}
}

func (d *directionSession) journals(c *directionCard) {
	if d.unit == "week" {
		row(func() {
			writingButton("编辑周手记", "file-pen-line", "编辑手记", "", func() { d.begin("journal") }).Style(s.Background(insetColor))
			writingButton("加入本周展望", "plus", "加入展望", "", func() {
				d.edit("已加入展望", c.entry.ID, func(next *directionEdit) error { return next.addToOutlook(d.pivot, c.entry.ID) })
			})
		})
	}
	weeks := d.index.journals(c)
	if len(weeks) == 0 {
		directionEmpty("所选周期内还没有与这条方向相关的周记录。")
	}
	for i, j := range weeks {
		if i > 0 {
			writingRule(false)
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
			reviewCaption(directionWindow(span("week", j.week)), 13, body, s.Medium)
			spacer()
			if d.unit != "week" {
				writingButton("打开 "+weekKey(j.week), "arrow-right", "查看", "", func() { d.openWeek(weekKey(j.week)) })
			}
		})
		var why []string
		if j.selected {
			why = append(why, "选入当周")
		}
		if j.activity > 0 {
			why = append(why, "有关联活动")
		}
		if len(why) > 0 {
			reviewCaption(strings.Join(why, "  ·  "), 12, deep, s.Medium)
		}
		for _, item := range [][2]string{{"展望", j.journal.Outlook}, {"周报", j.journal.Reflection}} {
			if item[1] == "" {
				continue
			}
			reviewCaption(item[0], 13, gray, s.Medium)
			directionText(item[1], 15, body)
		}
		if j.journal == (Journal{}) {
			directionEmpty("这周还没有手记。")
		}
	}
}

func (d *directionSession) manage(c *directionCard) {
	e := c.entry
	directionSubhead("当前状态", 0, true)
	row(func() {
		if c.active() {
			settingsButton("暂停", "", func() { d.status(e.ID, "paused") }, false).Label("暂停方向")
			if e.Kind == "goal" {
				settingsButton("完成目标", "check", func() { d.status(e.ID, "done") }, false)
			}
		} else {
			settingsButton("恢复进行", "rotate-ccw", func() { d.status(e.ID, "") }, false)
		}
		settingsButton("编辑方向", "square-pen", func() { d.begin("edit") }, false)
	})
	writingRule(false)
	directionSubhead("回看与截止", 0, true)
	if c.reviewAt != "" {
		directionText("回看 · "+c.reviewAt, 14, body)
	}
	if e.ReviewEvery > 0 {
		directionText(fmt.Sprintf("没有新活动时，每 %d 天回看", e.ReviewEvery), 14, body)
	}
	if e.ReviewedAt != "" {
		directionText("上次回看 · "+e.ReviewedAt, 14, body)
	}
	if e.Due != "" {
		directionText("截止 · "+e.Due, 14, body)
	}
	row(func() {
		settingsButton("编辑提醒", "calendar", func() { d.begin("dates") }, false)
		if c.active() && c.reviewAt != "" && c.reviewAt <= day(d.a.today) {
			settingsButton("已回看", "check", func() {
				d.edit("已记录回看", e.ID, func(next *directionEdit) error { return next.acknowledge(e.ID, d.a.today) })
			}, false)
		}
	})
	if d.unit == "week" {
		writingRule(false)
		directionSubhead("周关注", 0, true)
		if c.selected() {
			row(func() {
				settingsButton("上移", "arrow-up", func() { d.shift(e.ID, -1) }, false).Disabled(c.rank <= 1)
				settingsButton("下移", "arrow-down", func() { d.shift(e.ID, 1) }, false).Disabled(c.rank >= d.index.selected)
			})
		}
		for _, offset := range []int{-1, 0, 1} {
			week := d.index.span.start.AddDate(0, 0, 7*offset)
			on := slices.Contains(d.field().Directions[weekKey(week)], e.ID)
			label := "加入"
			if on {
				label = "移除"
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7), s.NoShrink(true)).Children(func() {
				reviewCaption(weekRange(week), 13, body, s.Medium)
				spacer()
				settingsButton(label, "", func() {
					d.edit("已调整周关注", e.ID, func(next *directionEdit) error { return next.toggleChoice(week, e.ID) })
				}, on).Label(label + " " + weekKey(week)).Disabled(!on && !c.active())
			})
		}
	}
}
