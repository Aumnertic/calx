package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Compose a collection as a branch of the existing field, using the same
// left-to-right reading order: name, selection rule, resulting entries.
type composeLayout struct {
	narrow, short, tiny bool
	margin, top, gap    float32
}

func composeMeasure(sz ui.Size) composeLayout {
	l := composeLayout{narrow: sz.Width < 830, short: sz.Height < 660, tiny: sz.Width < 460, margin: 44, top: 38, gap: 46}
	if sz.Width < 1050 {
		l.gap = 23
		l.margin = 23
	}
	if l.short || l.narrow {
		l.top = 14
	}
	if l.tiny {
		l.margin = 13
		l.gap = 10
	}
	return l
}
func (c *collectionCanvas) pageView() {
	size := ui.Current().Size()
	for _, mod := range []ui.Modifiers{ui.Ctrl, ui.Super} {
		ui.Shortcut(mod, ui.KeyEnter, c.save)
		ui.Shortcut(mod, ui.KeyF, func() { c.openSection("members") })
		ui.Shortcut(mod, ui.KeyZ, func() { c.travel(-1) })
		ui.Shortcut(mod|ui.Shift, ui.KeyZ, func() { c.travel(1) })
		for i, key := range []ui.Key{ui.Key1, ui.Key2, ui.Key3} {
			ui.Shortcut(mod, key, func() { c.openSection([]string{"rules", "members", "display"}[i]) })
		}
	}
	ui.Column().Label("集合画布").Style(agendaFill(), s.Background(paper), s.Align(s.Center), s.Overflow(s.Clip)).
		Children(func() {
			ui.DynamicOn(func() composeLayout { return composeMeasure(size.Get()) }, func(l composeLayout) {
				c.toolbar(l)
				page := ui.Row().Style(s.Width(s.Fill), s.MaxWidth(1160), agendaVertical(), s.Gap(l.gap), s.Padding(l.top, l.margin, 17), s.Align(s.Start))
				if l.narrow {
					page.Style(s.Direction(s.Vertical), s.Gap(10))
				}
				page.Children(func() {
					c.directory(l)
					if !l.narrow {
						ui.Column().Style(s.Width(1), s.Height(s.Fill), s.Padding(12, 0, 20), s.NoShrink(true)).Children(func() {
							ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(edge))
						})
					}
					c.output(l)
				})
			})
			c.dragLayer()
		})
}

func (c *collectionCanvas) toolbar(l composeLayout) {
	a := c.a
	ui.Row().Style(s.Width(s.Fill), s.Height(62), s.NoShrink(true), s.Padding(0, l.margin), s.Gap(7), s.Align(s.Center)).
		Children(func() {
			agendaAction("关闭集合编辑", "arrow-left", "", a.cancelModal)
			if !l.tiny {
				agendaLine("集合", 14, gray, s.Medium)
				settingsIcon("right", 13, dim)
			}
			title := "新建集合"
			if a.edited != "" {
				title = "编辑集合"
			}
			if c.origin == "当前搜索" {
				title = "保存搜索"
			}
			agendaLine(title, 14, body, s.Medium)
			settingsSpacer()
			if !l.tiny {
				agendaAction("编辑集合文件", "file-text", "", c.asFile)
			}
			agendaAction("上一步", "undo", "", func() { c.travel(-1) }).Disabled(func() bool {
				a.revision.Get()
				a.input.Get()
				a.body.Get()
				return c.index == 0 && c.snapshot().equal(c.history[0])
			})
			agendaAction("下一步", "redo", "", func() { c.travel(1) }).Disabled(func() bool {
				a.revision.Get()
				return c.index == len(c.history)-1
			})
			label := "保存集合"
			if l.tiny {
				label = "保存"
			}
			agendaAction("保存集合", "", label, c.save).Style(s.Padding(0, 14), s.Radius(16), s.Background(paper.Mix(todayInk, .18)), s.Hover(s.Background(paper.Mix(todayInk, .3))))
		})
}

func (c *collectionCanvas) directory(l composeLayout) {
	a := c.a
	base := s.Of(s.Width(s.Percent(43)), s.Height(s.Fill), s.NoShrink(true))
	if l.narrow {
		base = s.Of(s.Width(s.Fill), s.NoShrink(true), s.MaxHeight(s.Percent(55)))
	}
	ui.Column().Style(base, s.Gap(10)).Children(func() {
		if !l.narrow {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				title := "我的集合"
				if c.origin != "" {
					title = c.origin
				}
				agendaLine(title, 13, gray, s.Regular)
				settingsSpacer()
				if len(a.field.Collections) > 0 {
					agendaAction("从现有集合开始", "copy", "沿用已有规则", func() { c.togglePicker("borrow") })
				}
			})
		}
		ui.Row().Style(s.Width(s.Fill), s.Height(53), s.Align(s.Center), s.Gap(12), s.NoShrink(true)).
			Children(func() {
				ui.Dynamic(func() {
					a.revision.Get()
					icon := cmp.Or(a.draft.Icon, kindIcons[a.draft.Query.Kind], "folders")
					settingsIcon(icon, 24, todayInk)
				})
				c.title = ui.TextInputBase(a.input).Placeholder("给集合取个名字").OnSubmit(c.save).OnChange(c.dirty)
				fontSize := float32(27)
				if l.narrow {
					fontSize = 23
				}
				c.title.Label("集合名称").Style(agendaGrow(), s.Height(49), s.FontSize(fontSize), s.TextColor(pageInk), s.FontWeight(s.Semibold), s.Padding(0, 1), s.Background(paper), s.BorderWidth(0))
				c.title.Focus()
				ui.DynamicOn(func() bool { a.revision.Get(); return a.draft.Star }, func(star bool) {
					b := agendaAction("收藏", "star", "", func() { c.change(func() { a.draft.Star = !a.draft.Star }) })
					if star {
						b.Style(s.Background(paper.Mix(todayInk, .22)), s.Radius(16))
					}
				})
			})
		ui.Dynamic(func() {
			a.revision.Get()
			title := a.input.Get()
			msg := cmp.Or(a.formError.Get(), a.collectionIssue(title, a.edited))
			if msg != "" {
				agendaLine(msg, 12, colors["orange"], s.Medium).Style(s.Width(s.Fill))
			}
		})
		if !l.short && !l.tiny {
			ui.Dynamic(func() {
				a.revision.Get()
				a.body.Get()
				c.expression.Get()
				agendaLine(c.description(), 13, gray, s.Regular).Style(s.Width(s.Fill))
			})
		}
		if !l.narrow {
			ui.Box().Style(s.Height(8), s.NoShrink(true))
		}
		c.modeLinks(l)
		if l.short && l.narrow && c.expression.Peek() == "" {
			ui.DynamicOn(c.section.Get, func(active string) {
				if active == "rules" {
					agendaAction("调整筛选条件", "list-filter", "调整筛选条件", func() { c.openSection("rulesFull") })
				}
			})
		}
		rail := ui.ScrollView().Label("集合规则").TrackScroll(c.tools).Style(s.Width(s.Fill), s.Gap(16), s.Padding(1, 3, 14, 0), s.MinHeight(0))
		if l.narrow {
			rail.Style(s.MaxHeight(s.Px(max(74, ui.Untrack(ui.Current().Size().Get).Height*.51-139))))
		} else {
			rail.Style(agendaVertical())
		}
		rail.Children(func() {
			ui.DynamicOn(c.picker.Get, func(which string) {
				if which == "borrow" {
					c.borrowRules()
				}
			})
			ui.DynamicOn(c.section.Get, func(active string) {
				switch active {
				case "members":
					c.memberTools(l)
				case "display":
					c.appearance(l)
				default:
					if !l.short || !l.narrow || active == "rulesFull" || c.expression.Peek() != "" {
						c.ruleTools(l)
					}
				}
			})
		})
	})
}

func (c *collectionCanvas) modeLinks(l composeLayout) {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Height(42), s.Align(s.Center), s.Gap(9), s.BorderWidth(0, 0, 1, 0), s.BorderColor(edge)).Children(func() {
		for _, t := range []struct{ key, icon, title string }{{"rules", "list-filter", "选择规则"}, {"members", "plus", "手动成员"}, {"display", "sliders-horizontal", "显示与位置"}} {
			ui.ButtonBase().Role(ui.RoleTab).Label(t.title).KeepFocus().OnClick(func() {
				c.openSection(t.key)
			}).Style(s.Height(39), s.Padding(0, 5), s.Gap(5), s.Hover(s.Background(white)), s.Radius(5), s.Cursor(s.CursorPointer)).
				Children(func() {
					ui.DynamicOn(c.section.Get, func(which string) {
						on := which == t.key || which == "rulesFull" && t.key == "rules"
						fg := gray
						if on {
							fg = todayInk
						}
						if !l.tiny {
							settingsIcon(t.icon, 14, fg)
						}
						agendaLine(t.title, 13, fg, s.Medium)
						if on {
							ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Height(1.5), s.Left(4), s.Right(4), s.Bottom(0), s.Background(todayInk))
						}
					})
				})
		}
	})
}

func (c *collectionCanvas) togglePicker(k string) {
	if c.picker.Peek() == k {
		c.picker.Set("")
	} else {
		c.picker.Set(k)
	}
}
func (c *collectionCanvas) choice(key, caption string, active func() bool, action func()) {
	ui.ButtonBase().KeepFocus().Label(key).Selected(active).OnClick(action).
		Style(s.Height(31), s.MinWidth(34), s.Padding(0, 10), s.Cursor(s.CursorPointer), s.Radius(17), s.Hover(s.Background(white)), s.Checked(s.Background(paper.Mix(body, .11)))).
		Children(func() {
			ui.DynamicOn(active, func(on bool) {
				fg := gray
				if on {
					fg = ink
				}
				agendaLine(caption, 13, fg, s.Medium)
			})
		})
}
func (c *collectionCanvas) choiceLine(keys []string, labels map[string]string, bound *string) {
	a := c.a
	agendaRow(func() {
		for _, key := range keys {
			caption := cmp.Or(labels[key], key)
			c.choice(caption, caption, func() bool { a.revision.Get(); return *bound == key }, func() {
				if *bound != key {
					c.change(func() { *bound = key })
				}
			})
		}
	})
}
func (c *collectionCanvas) ruleTools(l composeLayout) {
	a := c.a
	q := &a.draft.Query
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.NoShrink(true), a.writingMotion()).Children(func() {
		savedSearch := c.origin == "当前搜索" || c.expression.Peek() != ""
		if savedSearch {
			ui.Show(func() bool { a.revision.Get(); return q.Kind != "manual" }, func() { c.expressionLine() })
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			agendaLine("收录哪些内容", 13, body, s.Medium)
			settingsSpacer()
			if l.narrow {
				agendaAction("从现有集合开始", "copy", "沿用规则", func() { c.togglePicker("borrow") })
			}
		})
		agendaRow(func() {
			for _, kind := range types {
				label := cmp.Or(names[kind], "所有类型")
				if kind == "manual" {
					label = "仅手动"
				}
				c.choice(label, label, func() bool { a.revision.Get(); return q.Kind == kind }, func() { c.chooseKind(kind) })
			}
		})
		ui.DynamicOn(func() bool { a.revision.Get(); return q.Kind == "track" }, func(show bool) {
			if show {
				c.choiceLine([]string{"", "study", "oss", "project"}, groupNames, &q.Group)
			}
		})
		ui.DynamicOn(func() bool { a.revision.Get(); return q.Kind != "manual" }, func(automatic bool) {
			if !automatic {
				agendaAction("选择条目", "plus", "选择条目", func() { c.openSection("members") })
				return
			}
			settingsRule()
			c.choiceLine([]string{"", "weekly", "recent", "review", "all"}, scopeNames, &q.Scope)
			ui.TextInputBase(a.body).Placeholder("包含哪些词…").Label("匹配文本").Style(collectionRuleInput())
			ui.Watch(a.body.Get, func(v, prev string) {
				if prev != v {
					c.dirty()
					c.preview.ScrollTo(0, 0)
				}
			})
			if !savedSearch {
				c.expressionLine()
			}
		})
	})
}
func collectionRuleInput() s.Attr {
	return s.Of(s.Width(s.Fill), s.Height(37), s.NoShrink(true), s.Background(paper), s.BorderWidth(0, 0, 1, 0), s.BorderColor(border), s.Focused(s.BorderColor(todayInk)), s.FontSize(14), s.Padding(2, 4), s.TextColor(ink))
}
func (c *collectionCanvas) expressionLine() {
	a := c.a
	visible := ui.NewSignal(c.expression.Peek() != "")
	ui.DynamicOn(func() bool { return visible.Get() || c.expression.Get() != "" }, func(on bool) {
		if !on {
			agendaAction("添加检索表达式", "plus", "添加检索表达式", func() { visible.Set(true) })
			return
		}
		c.criteria = ui.TextInputBase(c.expression).Placeholder("例如  $type:track  $updated:7d").OnChange(func() {
			a.draft.Query.Expression = strings.TrimSpace(c.expression.Peek())
			c.dirty()
			c.preview.ScrollTo(0, 0)
		})
		c.criteria.TextRanges(func() []ui.TextRange { return queryHighlights(c.expression.Get()) }).Label("检索表达式").Style(collectionRuleInput())
		if c.expression.Peek() == "" {
			c.criteria.Focus()
		}
		agendaRow(func() {
			for _, x := range []struct{ label, key string }{{"这月有活动", "$updated:this-month"}, {"有下一步", "$has:next"}, {"有截止日", "$has:due"}} {
				agendaAction("加条件 "+x.label, "plus", x.label, func() {
					c.change(func() {
						s := strings.TrimSpace(c.expression.Peek() + " " + x.key)
						c.expression.Set(s)
						a.draft.Query.Expression = s
					})
				})
			}
		})
	})
}

func (c *collectionCanvas) memberTools(l composeLayout) {
	a := c.a
	c.search = ui.TextInputBase(c.librarySearch).Placeholder("输入关键词，回车增减成员").OnTextKey(c.memberKey).OnChange(func() { c.highlight.Set(""); c.page.Set(0); c.preview.ScrollTo(0, 0) })
	c.search.Label("查找条目").Style(collectionRuleInput())
	if !l.tiny {
		c.search.Focus()
	}
	ui.Dynamic(func() {
		a.revision.Get()
		n, m := len(a.draft.Query.Include), len(a.draft.Query.Exclude)
		agendaLine(fmt.Sprintf("手动加入 %d 条  ·  排除 %d 条", n, m), 13, gray, s.Regular)
		agendaRow(func() {
			if len(a.work.picked) > 0 {
				agendaAction("加入当前选择", "plus", "加入当前选择", c.addCurrentSelection)
			} else if len(a.field.Tray) > 0 {
				agendaAction("加入暂存条目", "tray", "加入暂存条目", c.addCurrentSelection)
			}
			if n+m > 0 {
				agendaAction("还原手动改动", "undo", "还原为规则结果", func() {
					c.change(func() { a.draft.Query.Include = nil; a.draft.Query.Exclude = nil })
				})
			}
		})
		if !l.narrow {
			for _, ids := range [][]string{a.draft.Query.Include, a.draft.Query.Exclude} {
				for _, id := range ids[:min(8, len(ids))] {
					e := a.field.entry(id)
					if e == nil {
						continue
					}
					prefix := "额外加入"
					if slices.Contains(a.draft.Query.Exclude, id) {
						prefix = "手动排除"
					}
					agendaAction("还原 "+e.Title, "x", prefix+"  "+shortAgendaText(e.Title, 16), func() { c.chooseMember(id) })
				}
			}
		}
	})
}
func (c *collectionCanvas) appearance(l composeLayout) {
	a := c.a
	agendaLine("在这里显示", 13, gray, s.Regular)
	agendaRow(func() {
		for _, target := range []struct {
			label string
			on    *bool
		}{{"原野", &a.draftHome}, {"本周", &a.draftWeek}} {
			c.choice(target.label, target.label, func() bool { a.revision.Get(); return *target.on }, func() { c.change(func() { *target.on = !*target.on }) })
		}
		agendaLine("星标会收入收藏", 12, gray, s.Regular)
	})
	settingsRule()
	agendaLine("预览字段", 13, gray, s.Regular)
	c.choiceLine(projections, nil, &a.draft.Projection)
	agendaLine("排列顺序", 13, gray, s.Regular)
	c.choiceLine(ordering, nil, &a.draft.Sort)
	if !l.narrow {
		agendaSub("用右侧条目旁的箭头手动排列。排序会切回默认顺序。")
	}
}

func (c *collectionCanvas) borrowRules() {
	a := c.a
	agendaLine("从下列集合沿用条件与显示方式", 13, body, s.Medium)
	agendaRow(func() {
		for _, r := range a.field.Collections {
			if r.ID == a.edited {
				continue
			}
			agendaAction("沿用 "+r.Title, r.Icon, r.Title, func() {
				c.change(func() {
					copy := collectionVersion{row: r}.clone().row
					a.draft.Query = copy.Query
					a.body.Set(copy.Query.Match)
					c.expression.Set(copy.Query.Expression)
					a.draft.Projection, a.draft.Sort = copy.Projection, copy.Sort
					a.draft.Icon, a.draft.Tone = copy.Icon, copy.Tone
				})
				c.picker.Set("")
			})
		}
	})
	settingsRule()
}

func (c *collectionCanvas) output(l composeLayout) {
	a := c.a
	base := s.Of(agendaGrow(), s.Height(s.Fill))
	if l.narrow {
		base = s.Of(s.Width(s.Fill), agendaVertical())
	}
	ui.Column().Style(base, s.Gap(9)).Children(func() {
		ui.Dynamic(func() {
			a.revision.Get()
			a.body.Get()
			a.input.Get()
			c.expression.Get()
			c.librarySearch.Get()
			section := c.section.Get()
			p := c.results()
			ui.Row().Style(s.Width(s.Fill), s.Height(42), s.Gap(10), s.NoShrink(true), s.Align(s.Center)).
				Children(func() {
					label := "集合预览"
					if section == "members" {
						label = "挑选条目"
					}
					agendaLine(label, 14, body, s.Medium)
					if p.issue == "" {
						agendaLine(fmt.Sprintf("%d 条", len(p.matches)), 15, todayInk, s.Medium)
					}
					settingsSpacer()
					if section != "members" {
						agendaAction("增减成员", "plus", "增减成员", func() { c.openSection("members") })
					} else {
						agendaAction("查看结果", "arrow-left", "查看结果", func() { c.openSection("rules") })
					}
				})
			settingsRule()
			if p.issue != "" {
				ui.Text(p.issue).Style(s.Width(s.Fill), s.FontSize(14), s.TextColor(todayInk), s.LineHeight(1.55))
				return
			}
			if len(p.visible) == 0 {
				c.emptyResults(section)
				return
			}
			// Bound mounted rows even for an unfiltered ten-year archive.
			const batch = collectionBatch
			ui.DynamicOn(c.page.Get, func(n int) {
				last := (len(p.visible) - 1) / batch
				n = min(n, last)
				start := n * batch
				end := min(len(p.visible), start+batch)
				c.anchors = nil
				c.list = ui.ScrollView().Label("实时成员").TrackScroll(c.preview).Style(s.Width(s.Fill), agendaVertical(), s.Gap(2))
				c.list.Children(func() {
					for i, id := range p.visible[start:end] {
						c.entryLine(l, p, section, id, i+start)
						if section != "members" {
							c.inlineDetail(*a.field.entry(id))
						}
					}
				})
				if last > 0 {
					agendaRow(func() {
						agendaAction("上一页", "left", "", func() { c.preview.ScrollTo(0, 0); c.page.Set(n - 1) }).Disabled(n == 0)
						agendaLine(fmt.Sprintf("%d–%d / %d", start+1, end, len(p.visible)), 12, gray, s.Medium)
						agendaAction("下一页", "right", "", func() { c.preview.ScrollTo(0, 0); c.page.Set(n + 1) }).Disabled(n == last)
					})
				}
			})
		})
	})
}

func (c *collectionCanvas) emptyResults(section string) {
	a := c.a
	if section == "members" {
		agendaSub("没有匹配的条目。")
		if c.librarySearch.Peek() != "" {
			agendaAction("清除查找", "x", "清除查找", func() { c.librarySearch.Set("") })
		}
		return
	}
	if len(a.field.Board.Entries) == 0 {
		agendaSub("可以先保存空集合。之后在集合里新建条目，会直接收录在这里。")
		return
	}
	agendaSub("现在没有匹配的条目。保存后，符合条件的新内容会自动出现在这里。")
	agendaAction("手动挑选", "plus", "手动挑选", func() { c.openSection("members") })
}

func (c *collectionCanvas) entryLine(l composeLayout, p collectionPreview, section, id string, i int) {
	a := c.a
	e := a.field.entry(id)
	if e == nil {
		return
	}
	icon, fg := entryIcon(*e), body
	status := names[e.Kind]
	action := "点击展开，拖动排序"
	caption := c.previewSubtitle(e)
	mark := "minus"
	if section == "members" {
		action = "排除"
		caption = ""
		if p.present[id] {
			mark, fg = "circle-check", todayInk
		} else {
			mark, fg = "plus", gray
		}
		switch {
		case slices.Contains(a.draft.Query.Include, id):
			status, action = "已加入", "还原"
		case slices.Contains(a.draft.Query.Exclude, id):
			status, action = "已排除", "还原"
		case p.present[id]:
			status = "匹配"
		default:
			status, action = "", "加入集合"
		}
	}
	label := e.Title
	if section != "members" {
		label = "预览 " + label
	}
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(46), s.Gap(3), s.NoShrink(true), s.Align(s.Center), s.Radius(8), s.Hover(s.Background(white))).
		Children(func() {
			c.dropCue(id)
			btn := ui.ButtonBase().Label(label).Tooltip(action+" · "+e.Title).KeepFocus().Style(s.Dynamic(func() s.Attr {
				if c.highlight.Get() == id || c.inspect.Get() == id {
					return s.Of(s.Background(insetColor), s.Radius(8))
				}
				return s.Of()
			})).
				Style(agendaGrow(), s.MinHeight(43), s.Gap(11), s.Padding(6, 8), s.Justify(s.Start), s.Align(s.Center), s.Cursor(s.CursorPointer)).Children(func() {
				settingsIcon(icon, 16, fg)
				ui.Column().Style(agendaGrow(), s.Gap(5)).Children(func() {
					agendaLine(e.Title, 14.5, ink, s.Medium).Style(s.Width(s.Fill))
					if caption != "" {
						agendaLine(caption, 12, gray, s.Regular).Style(s.Width(s.Fill))
					}
				})
				if status != "" && !l.tiny {
					agendaLine(status, 12, fg, s.Regular)
				}
				if section == "members" {
					settingsIcon(mark, 15, fg)
				}
			})
			c.memberPointers(btn, id, section == "members")
			if section == "display" {
				agendaAction("上移 "+e.Title, "arrow-up", "", func() { c.shiftMember(id, -1) }).Disabled(i == 0)
				agendaAction("下移 "+e.Title, "arrow-down", "", func() { c.shiftMember(id, 1) }).Disabled(i == len(p.visible)-1)
			} else if section != "members" {
				agendaAction("移出 "+e.Title, "minus", "", func() { c.exclude(id) })
			}
		})
}
