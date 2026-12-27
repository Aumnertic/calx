package main

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type directionSize struct{ single, tiny, compact bool }

func (d *directionSession) size() directionSize {
	v := ui.Current().Size().Get()
	return directionSize{v.Width < 790, v.Width < 580, v.Height < 610 || d.field().Settings.Compact}
}
func (d *directionSession) page() {
	ui.Column().Role(ui.RoleDialog).Label("方向").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Background(paper)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center)).Children(func() {
			ui.DynamicOn(d.form.Get, func(f *directionForm) {
				if f == nil {
					ui.DynamicOn(d.size, d.header)
				} else {
					d.inlineHeader(f)
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.MaxWidth(1280), s.Height(0), s.Grow(1), s.MinHeight(0), s.Dynamic(func() s.Attr {
				l := d.size()
				if l.tiny {
					return s.Padding(3, 12)
				}
				if l.single || l.compact {
					return s.Padding(4, 20)
				}
				return s.Padding(18, 27, 8, 27)
			})).Children(func() {
				d.sidebar()
				ui.Box().Style(s.Height(s.Fill), s.NoShrink(true), s.Width(1), s.Background(edge)).Hidden(func() bool { return d.size().single })
				ui.DynamicOn(d.form.Get, func(f *directionForm) {
					if f == nil {
						d.content()
					} else {
						d.inlineEditor(f)
					}
				})
			})
			ui.DynamicOn(d.form.Get, func(f *directionForm) {
				if f == nil {
					d.footer()
				} else {
					d.inlineFooter(f)
				}
			})
		})
		d.shortcuts()
	})
	ui.Current().Post(func() {
		if d.a.modal.Peek() == "directions" && d.form.Peek() == nil {
			d.reveal()
			if d.list != nil && !d.narrow() {
				d.list.Focus(ui.FocusOptions{PreventScroll: true})
			}
		}
	})
}
func (d *directionSession) shortcuts() {
	ui.Shortcut(0, ui.KeyEscape, func() {
		if d.form.Peek() != nil {
			d.cancelForm()
			return
		}
		d.back()
	})
	for _, cmd := range []ui.Modifiers{ui.Ctrl, ui.Super} {
		ui.Shortcut(cmd, ui.KeyS, d.save)
		ui.Shortcut(cmd, ui.KeyEnter, func() {
			if f := d.form.Peek(); f != nil {
				d.applyForm(f)
				return
			}
			if d.subject() != nil {
				d.begin("log")
			}
		})
	}
	ui.DynamicOn(func() bool { return d.form.Get() == nil }, func(available bool) {
		if !available {
			return
		}
		for _, cmd := range []ui.Modifiers{ui.Ctrl, ui.Super} {
			ui.Shortcut(cmd, ui.KeyF, func() {
				d.detail.Set(false)
				ui.Current().Post(func() {
					if d.query != nil && d.a.modal.Peek() == "directions" {
						d.query.Focus()
					}
				})
			})
			ui.Shortcut(cmd, ui.KeyZ, func() { d.restore(-1) })
			ui.Shortcut(cmd|ui.Shift, ui.KeyZ, func() { d.restore(1) })
			ui.Shortcut(cmd, ui.KeyN, func() { d.begin("new") })
		}
		for _, key := range []struct {
			key  ui.Key
			step int
		}{{ui.KeyLeft, -1}, {ui.KeyRight, 1}} {
			ui.Shortcut(ui.Alt, key.key, func() { d.turn(key.step) })
		}
		ui.Shortcut(0, ui.KeyUp, func() { d.move(-1) })
		ui.Shortcut(0, ui.KeyDown, func() { d.move(1) })
		ui.Shortcut(0, ui.KeyEnter, func() {
			if c := d.subject(); c != nil {
				d.pick(c.entry.ID, false)
			}
		})
	})
}

func (d *directionSession) header(l directionSize) {
	periodPicker := func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(5), s.NoShrink(true), s.Justify(s.Center)).Children(func() {
			for _, opt := range [][2]string{{"week", "周"}, {"month", "月"}, {"year", "年"}} {
				reviewPill(opt[1], func() bool { d.revision.Get(); return d.unit == opt[0] }, func() { d.changePeriod(opt[0], d.pivot) }).
					Style(s.Padding(0, 8), s.MinWidth(29), s.Height(30))
			}
			if !l.tiny {
				writingRule(true)
			}
			writingButton("上一周期", "left", "", "⌥ ←", func() { d.turn(-1) }).Style(s.MinWidth(25), s.Padding(0, 4))
			ui.DynamicOn(func() period { d.revision.Get(); return d.index.span }, func(p period) {
				text := directionWindow(p)
				if l.tiny && p.unit == "week" {
					text = weekRange(p.start)
				}
				writingButton("回到当前周期", "", text, "", func() { d.turn(0) }).Style(s.Padding(0, 3), s.MinWidth(0))
			})
			writingButton("下一周期", "right", "", "⌥ →", func() { d.turn(1) }).Style(s.MinWidth(25), s.Padding(0, 4))
		})
	}
	pad := s.Padding(16, 22)
	if l.single || l.compact {
		pad = s.Padding(9, 10)
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true), pad, s.Gap(4)).Children(func() {
		reviewSpace(func() {
			writingButton("返回", "arrow-left", "", "Esc", d.back)
			reviewCaption("方向", 17, ink, s.Semibold)
		})
		if !l.single {
			ui.Row().Style(s.Width(372), s.MinWidth(0)).Children(periodPicker)
		}
		tools := func() {
			writingButton("撤销修改", "undo", "", "⌘ Z", func() { d.restore(-1) }).Disabled(func() bool { d.revision.Get(); return d.at == 0 })
			writingButton("重做修改", "redo", "", "⇧ ⌘ Z", func() { d.restore(1) }).Disabled(func() bool { d.revision.Get(); return d.at+1 >= len(d.history) })
			writingRule(true)
			writingButton("新建方向", "plus", "", "⌘ N", func() { d.begin("new") })
			writingButton("保存方向", "save", "保存", "⌘ S", d.save).Style(s.Background(whiteTint(violet, .13)), s.Padding(0, 11), s.Hover(s.Background(whiteTint(violet, .22))))
		}
		if l.single {
			tools()
		} else {
			reviewSpace(func() { spacer(); tools() })
		}
	})
	if l.single {
		periodPicker()
		ui.Box().Style(s.Height(10), s.NoShrink(true))
	}
}
func (d *directionSession) sidebar() {
	ui.Column().Style(s.Height(s.Fill), s.MinWidth(0), s.Gap(9), s.Dynamic(func() s.Attr {
		if d.size().single {
			return s.Width(s.Fill)
		}
		return s.Of(s.Width(s.Percent(33)), s.MinWidth(328), s.MaxWidth(395), s.Padding(0, 18, 0, 0))
	})).Hidden(func() bool { return d.size().single && (d.detail.Get() || d.form.Get() != nil) }).Disabled(func() bool { return d.form.Get() != nil }).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(39), s.Align(s.Center), s.NoShrink(true), s.Gap(8), s.Padding(0, 10), s.Radius(10), s.Background(insetColor)).Children(func() {
			writingIcon("search", 16, gray)
			d.query = ui.TextInputBase(d.filter).Placeholder("查找主线、目标或下一步").OnChange(func() { d.refresh(false); d.reveal() }).
				OnTextKey(func(key ui.TextKey) bool {
					if key.Mods != 0 {
						return false
					}
					switch key.Key {
					case ui.KeyDown:
						d.move(1)
					case ui.KeyUp:
						d.move(-1)
					case ui.KeyEnter:
						if c := d.subject(); c != nil {
							d.pick(c.entry.ID, false)
						}
					case ui.KeyEscape:
						if d.filter.Peek() == "" {
							return false
						}
						d.filter.Set("")
						d.refresh(false)
					default:
						return false
					}
					return true
				})
			d.query.Label("查找方向").Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(34), s.FontSize(14), s.TextColor(ink)).FocusRing(false)
			ui.DynamicOn(func() bool { return d.filter.Get() == "" }, func(empty bool) {
				if empty {
					reviewCaption(ui.ShortcutText(ui.Cmd, ui.KeyF), 12, gray, s.Regular)
				} else {
					writingButton("清除查找", "x", "", "", func() { d.filter.Set(""); d.refresh(false); d.query.Focus() })
				}
			})
		})
		ui.Row().Role(ui.RoleTabList).Label("方向状态").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(1), s.NoShrink(true)).Children(func() {
			for _, opt := range [][2]string{{"working", "进行中"}, {"chosen", "关注"}, {"review", "回看"}, {"paused", "暂停"}, {"done", "完成"}, {"all", "全部"}} {
				reviewPill(opt[1], func() bool { d.revision.Get(); return d.scope == opt[0] }, func() {
					d.scope = opt[0]
					d.refresh(false)
					d.reveal()
				}).Style(s.Padding(0, 4), s.Grow(1), s.Height(29))
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true), s.Gap(2)).Children(func() {
			for _, k := range []string{"goal", "track"} {
				reviewPill(names[k], func() bool { d.revision.Get(); return d.kind == k }, func() {
					if d.kind == k {
						d.kind = ""
					} else {
						d.kind = k
					}
					d.refresh(false)
					d.reveal()
				}).Style(s.Height(29), s.Padding(0, 7))
			}
			spacer()
			ui.DynamicOn(func() string { d.revision.Get(); return d.sort }, func(current string) {
				order := []string{"", "recent", "quiet", "title"}
				names := []string{"默认顺序", "最近活动", "最久未动", "名称顺序"}
				i := slices.Index(order, current)
				writingButton("切换排序", "arrow-down-up", names[i], "", func() {
					d.sort = order[(i+1)%len(order)]
					d.refresh(false)
					d.reveal()
				})
			})
		})
		writingRule(false)
		d.list = ui.List(d.rows, func(id string) string { return id }, d.listRow).
			RowHeight(66).Overscan(3).RowLabel(func(id string) string {
			if c := d.index.byID[id]; c != nil {
				return c.entry.Title
			}
			return id
		}).
			OnActivate(func(id string) { d.pick(id, false) })
		d.list.Label("方向列表").SelectionColor(whiteTint(violet, .11)).SelectionTextColor(ink).Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(0))
		d.list.FocusRing(false)
		d.list.Hidden(func() bool { return len(d.rows.Get()) == 0 })
		ui.DynamicOn(func() bool { return len(d.rows.Get()) == 0 }, func(empty bool) {
			if empty {
				message := "没有符合条件的方向"
				if len(d.index.order) == 0 {
					message = "还没有主线或目标"
				}
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Gap(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					reviewCaption(message, 14, gray, s.Regular)
					if len(d.index.order) > 0 {
						writingButton("重置筛选", "rotate-ccw", "显示全部", "", func() { d.kind = ""; d.scope = "all"; d.filter.Set(""); d.refresh(false) })
					} else {
						writingButton("开始添加", "plus", "添加方向", "", func() { d.begin("new") }).Style(s.Background(white))
					}
				})
			}
		})
	})
}

func (d *directionSession) listRow(id string, row ui.ListRow) {
	row.Element().Label("方向 · " + id)
	ui.Dynamic(func() {
		d.revision.Get()
		c := d.index.byID[id]
		if c == nil {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Height(63), s.Align(s.Center), s.Gap(3), s.Padding(0, 5), s.Radius(10), s.Dynamic(func() s.Attr {
			if d.selected.Get() == id {
				return s.Background(whiteTint(violet, .12))
			}
			return s.Background(paper)
		}), s.Hover(s.Background(insetColor))).Children(func() {
			ui.ButtonBase().Label("查看方向「"+c.entry.Title+"」").OnClick(func() { d.pick(id, false) }).
				Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(10), s.Justify(s.Start), s.Padding(0, 5), s.Cursor(s.CursorPointer)).Children(func() {
				color := gray
				if c.selected() {
					color = deep
				}
				writingIcon(kindIcons[c.entry.Kind], 17, color)
				ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(5), s.MinWidth(0)).Children(func() {
					reviewCaption(c.entry.Title, 14.5, ink, s.Medium).Style(s.Width(s.Fill))
					reviewCaption(c.description(), 12.5, gray, s.Regular).Style(s.Width(s.Fill))
				})
				if len(c.activity) > 0 && !d.field().Settings.HideCounts {
					reviewCaption(fmt.Sprint(len(c.activity)), 12, body, s.Medium)
				}
			})
			if d.unit == "week" && (c.active() || c.selected()) {
				glyph, label := "circle-dashed", "关注"
				if c.selected() {
					glyph, label = "circle-check", "取消关注"
				}
				target := writingButton(label+"「"+c.entry.Title+"」", glyph, "", "", func() { d.toggleChoice(id) })
				if c.selected() {
					target.Style(s.Background(whiteTint(violet, .14)))
				}
			} else if c.selected() {
				writingIcon("circle-check", 15, deep)
			}
		})
	})
}

func (d *directionSession) footer() {
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1260), s.Padding(9, 16, 13, 16), s.NoShrink(true), s.Gap(7)).Children(func() {
		ui.Dynamic(func() {
			msg := d.a.formError.Get()
			if msg == "" {
				msg = d.a.readErr
			}
			if msg != "" {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(msg).Style(s.Width(0), s.Grow(1), s.FontSize(13), s.LineHeight(1.4), s.TextColor(colors["orange"]))
					writingButton("复制草稿", "copy", "复制草稿", "", d.copy)
				})
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Text(func() string {
				d.revision.Get()
				if msg := d.message.Get(); msg != "" {
					return msg
				}
				if d.field().Settings.HideCounts {
					return d.index.span.label()
				}
				return fmt.Sprintf("%d 条方向   ·   %d 条活动", len(d.index.order), d.index.activityCount)
			}).Style(s.TextColor(gray), s.FontSize(12), s.Width(0), s.Grow(1), s.MaxLines(1)).TooltipTruncated()
			ui.Text(func() string {
				d.revision.Get()
				if d.modified() {
					return "未保存"
				}
				if !d.size().single {
					return "↑ ↓  切换方向     ⌥ ← →  切换周期"
				}
				return ""
			}).Style(s.TextColor(gray), s.FontSize(12), s.MaxLines(1))
		})
	})
}
