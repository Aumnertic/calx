package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The context line lives in the reading column. Opening a property
// changes only this line and the available body height. The mounted title,
// Markdown editor, undo history and selection remain in place.
func (c *proseComposer) contextLine(l proseLayout) {
	for _, mod := range []ui.Modifiers{ui.Ctrl, ui.Super} {
		ui.Shortcut(mod|ui.Shift, ui.KeyD, func() { c.openPanel("details") })
		ui.Shortcut(mod|ui.Alt, ui.KeyK, func() { c.openPanel("kind") })
		ui.Shortcut(mod|ui.Alt, ui.KeyL, func() { c.openPanel("link") })
		ui.Shortcut(mod|ui.Alt, ui.KeyP, func() { c.openPanel("templates") })
	}
	bottom := float32(12)
	if l.short {
		bottom = 5
	}
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6), s.Padding(0, 0, bottom, 0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Height(30), s.Align(s.Center), s.Gap(3)).Children(func() {
			ui.DynamicOn(c.ts.kind.Get, func(kind string) {
				c.trigger("kind", "切换类型", kindIcons[kind], names[kind], "⌥ ⌘ K", false)
			})
			writingRule(true)
			ui.Dynamic(func() {
				c.revision.Get()
				c.trigger("templates", "切换模板", "", c.currentTemplate().Name, "⌥ ⌘ P", true)
			})
			if !l.narrow {
				c.summary(false)
			} else {
				spacer()
			}
			writingButton("编辑详情", "sliders-horizontal", "详情", "⇧ ⌘ D", func() { c.openPanel("details") }).
				Style(s.Padding(0, 6), s.Height(28), s.NoShrink(true))
		})
		if l.narrow {
			ui.Show(func() bool { return c.panel.Get() == "" }, func() { c.summary(true) })
		}
		ui.DynamicOn(c.panel.Get, func(section string) {
			c.actions = nil
			if section == "" {
				return
			}
			height := float32(227)
			if l.short {
				height = 130
			}
			ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4), s.Padding(3, 0, 6, 0), c.a.writingMotion()).Children(func() {
				writingRule(false)
				ui.ScrollView().Label("就地编辑").Style(s.Width(s.Fill), s.MinHeight(28), s.MaxHeight(s.Px(height)), s.NoShrink(true), s.Gap(6), s.Padding(4, 0)).Children(func() {
					switch section {
					case "kind":
						c.typeChoices()
					case "templates":
						c.templateChoices()
					case "details":
						c.detailChoices()
					case "link", "collection":
						c.destination(section, l)
					default:
						c.editDetail(section)
					}
				})
				writingRule(false)
			})
		})
	})
}

func (c *proseComposer) trigger(section, label, icon, text, key string, compact bool) {
	width := s.NoShrink(true)
	if compact {
		width = s.Of(s.MaxWidth(s.Percent(34)), s.MinWidth(38))
	}
	ui.ButtonBase().Label(label).Tooltip(label+"  ·  "+text+"   "+key).KeepFocus().OnClick(func() { c.openPanel(section) }).
		Style(width, s.Height(28), s.Padding(0, 5), s.Gap(5), s.Radius(6), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
			if c.panel.Get() == section {
				return s.Background(insetColor)
			}
			return s.Background(paper)
		}), s.Hover(s.Background(white))).Children(func() {
		if icon != "" {
			writingIcon(icon, 14, body)
		}
		ui.Text(text).Style(s.MaxLines(1), s.MinWidth(0), s.FontSize(13), s.TextColor(body))
		writingIcon("chevron-down", 12, gray)
	})
}

func (c *proseComposer) badges() (string, string) {
	var parts []string
	action := "details"
	add := func(key, text string) {
		if text == "" {
			return
		}
		if len(parts) == 0 {
			action = key
		}
		parts = append(parts, text)
	}
	v := c.context()
	if v.Collection != "" {
		title := "集合已移除"
		if col := c.a.field.collection(v.Collection); col != nil {
			title = col.Title
		}
		add("collection", title)
	}
	links := c.chosenLinks()
	if len(links) > 0 {
		label := c.linkLabel(links[0])
		if len(links) > 1 {
			label += fmt.Sprintf(" 等 %d 条", len(links))
		}
		add("link", label)
	}
	kind := c.ts.kind.Peek()
	if datedProse(kind) {
		add(tplWhen, cmp.Or(v.When, "补上时间"))
	} else {
		if kind == "track" {
			add(tplGroup, groupNames[v.Group])
			add(tplProgress, v.Progress)
		}
		if v.Due != "" {
			add(tplDue, v.Due+" 截止")
		}
		if v.Review != "" {
			add(tplReview, v.Review+" 回看")
		}
		if v.Interval != "" {
			add(tplInterval, v.Interval+" 天后回看")
		}
	}
	add(tplNext, v.Next)
	return action, strings.Join(parts, "   ·   ")
}

func (c *proseComposer) summary(narrow bool) {
	ui.Dynamic(func() {
		c.ts.kind.Get()
		c.observe()
		section, label := c.badges()
		if label == "" {
			if !narrow {
				spacer()
			}
			return
		}
		size := s.Of(s.Width(0), s.Grow(1))
		if narrow {
			size = s.Of(s.Width(s.Fill), s.NoShrink(true))
		}
		ui.ButtonBase().Label("当前上下文").KeepFocus().Tooltip(label).OnClick(func() { c.openPanel(section) }).
			Style(s.Height(24), size, s.Justify(s.Start), s.MinWidth(0), s.Padding(0, 6), s.Cursor(s.CursorPointer), s.Radius(5), s.Hover(s.Background(white))).Children(func() {
			ui.Text(label).Style(s.MinWidth(0), s.MaxLines(1), s.FontSize(12.5), s.TextColor(gray))
		})
	})
}

func proseOption(label, caption, icon string, active bool, run func()) ui.Element {
	tone := body
	bg := paper
	if active {
		tone = deep
		bg = whiteTint(violet, .12)
	}
	return ui.ButtonBase().Label(label).KeepFocus().Tooltip(caption).OnClick(run).Style(
		s.Padding(3, 8), s.Height(29), s.MaxWidth(s.Percent(100)), s.MinWidth(0), s.Gap(5), s.Radius(6), s.Background(bg),
		s.Hover(s.Background(white)), s.Cursor(s.CursorPointer)).Children(func() {
		if icon != "" {
			writingIcon(icon, 14, tone)
		}
		ui.Text(caption).Style(s.FontSize(13), s.TextColor(tone), s.MaxLines(1), s.MinWidth(0))
	})
}

func proseLine(children func()) {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.NoShrink(true), s.Gap(4)).Children(children)
}

func proseHint(text string) {
	ui.Text(text).Style(s.TextColor(gray), s.FontSize(12), s.LineHeight(1.5), s.Width(s.Fill), s.NoShrink(true), s.Padding(2, 6))
}

func (c *proseComposer) typeChoices() {
	proseLine(func() {
		for _, kind := range kinds {
			c.action("切换为"+names[kind], names[kind], kindIcons[kind], kind == c.ts.kind.Peek(), func() { c.changeType(kind) })
		}
	})
	proseHint("切换时保留标题和正文。专属属性可切回查看，保存时只写入当前类型的内容。")
}

func (c *proseComposer) templateChoices() {
	kind := c.ts.kind.Peek()
	current := c.currentTemplate()
	proseLine(func() {
		for _, v := range c.a.field.templateVariants(kind) {
			caption := v.Name
			if v.ID == c.a.field.TemplateSets[kind].Default {
				caption += " · 默认"
			}
			c.action("使用模板 · "+v.Name, caption, "", v.ID == current.ID && v.Source == current.Source, func() { c.selectFormat(kind, v) })
		}
		writingButton("管理同类模板", "notebook-pen", "编辑模板", "", func() {
			if c.ts.composing() {
				return
			}
			c.closePanel()
			c.a.openTemplates(kind)
		})
	})
	if c.managed && c.ts.prose.sheet.text.Peek() == c.starter {
		proseHint("选择模板会更新未改动的提纲。")
	} else {
		proseHint("已保留写过的正文。需要补充提纲时，可从文末工具栏追加。")
	}
}

type proseDetail struct{ key, label, icon, hint string }

func (c *proseComposer) details() []proseDetail {
	kind := c.ts.kind.Peek()
	var fields []proseDetail
	if datedProse(kind) {
		fields = append(fields, proseDetail{tplWhen, "日期时间", "calendar-days", "YYYY-MM-DD HH:mm"})
	}
	if kind == "track" {
		fields = append(fields, proseDetail{tplGroup, "分组", "folder", ""}, proseDetail{tplProgress, "进度", "route", "目前进展到哪一步？"})
	}
	fields = append(fields, proseDetail{tplNext, "下一步", "arrow-right", "留下一件接着做的事"})
	if !datedProse(kind) {
		fields = append(fields, proseDetail{tplDue, "截止日期", "calendar-days", "YYYY-MM-DD"}, proseDetail{tplReview, "回看日期", "clock", "YYYY-MM-DD"}, proseDetail{tplInterval, "回看间隔", "rotate-ccw", "没有新进展多少天后再看"})
	}
	return fields
}

func (c *proseComposer) detailChoices() {
	proseLine(func() {
		for _, f := range c.details() {
			label := f.label
			value := c.fields[f.key].Peek()
			if f.key == tplGroup {
				value = groupNames[value]
			}
			if value != "" {
				label += "  " + shortAgendaText(value, 18)
			}
			c.action("编辑"+f.label, label, f.icon, false, func() { c.openPanel(f.key) })
		}
		c.action("收录到集合", "收录到集合", "folders", false, func() { c.openPanel("collection") })
		c.action("添加关联", "关联条目", "link", false, func() { c.openPanel("link") })
	})
	c.linkChips()
}

func (c *proseComposer) focusInput(input *ui.TextInputElement) {
	c.active = input
	input.Focus()
	ui.OnCleanup(func() {
		if c.active == input {
			c.active = nil
		}
	})
}

func (c *proseComposer) editDetail(key string) {
	list := c.details()
	index := slices.IndexFunc(list, func(d proseDetail) bool { return d.key == key })
	if index < 0 {
		return
	}
	f := list[index]
	field := c.fields[key]
	if key == tplGroup {
		proseLine(func() {
			writingButton("返回详情", "arrow-left", "分组", "", func() { c.openPanel("details") })
			for _, group := range groups {
				c.action("分组 · "+groupNames[group], groupNames[group], "", group == field.Peek(), func() {
					field.Set(group)
					c.bump()
					c.closePanel()
				})
			}
		})
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(6)).Children(func() {
		writingButton("返回详情", "arrow-left", f.label, "", func() { c.openPanel("details") }).Style(s.Padding(0, 4), s.NoShrink(true))
		input := ui.TextInputBase(field).Placeholder(f.hint).OnChange(c.bump).OnSubmit(c.closePanel).
			OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyTab || c.ts.composing() {
					return false
				}
				dir := 1
				if k.Mods == ui.Shift {
					dir = -1
				}
				i := index + dir
				if i < 0 || i >= len(list) {
					c.closePanel()
				} else {
					c.openPanel(list[i].key)
				}
				return true
			})
		input.Label(f.label).Style(s.FontSize(15), s.TextColor(ink), s.Grow(1), s.Width(0), s.Height(33), s.MinWidth(0), s.Padding(0, 1))
		c.focusInput(input)
		input.SetTextSelection(0, utf8.RuneCountInString(field.Peek()))
		writingButton("完成详情", "check", "", "↵", c.closePanel)
	})
	set := func(value string) {
		if c.ts.composing() {
			return
		}
		field.Set(value)
		c.bump()
		c.closePanel()
	}
	proseLine(func() {
		switch key {
		case tplReview, tplDue, tplWhen:
			now := c.a.today
			for _, item := range []struct{ label, date string }{
				{"今天", day(now)}, {"明天", day(now.AddDate(0, 0, 1))}, {"本周日", day(monday(now).AddDate(0, 0, 6))}, {"下周一", day(monday(now).AddDate(0, 0, 7))},
			} {
				proseOption(f.label+" · "+item.label, item.label, "", false, func() {
					selected := item.date
					if current := field.Peek(); key == tplWhen && len(current) > 10 && !parseDay(current).IsZero() {
						selected += current[10:]
					}
					set(selected)
				})
			}
			if key == tplWhen {
				proseOption("只记日期", "只记日期", "", false, func() {
					if v := parseDay(field.Peek()); !v.IsZero() {
						set(day(v))
					}
				})
			}
		case tplInterval:
			for _, v := range []string{"3", "7", "14", "30"} {
				proseOption("回看间隔 · "+v+" 天", v+" 天", "", false, func() { set(v) })
			}
		}
		if key != tplWhen {
			ui.Show(func() bool { return field.Get() != "" }, func() { proseOption("清除"+f.label, "清除", "x", false, func() { set("") }) })
		}
	})
}

// The writing caret keeps focus while choosing a kind or format. Arrow
// keys move a separate highlight, Enter accepts, Escape simply folds it.
func (c *proseComposer) action(label, caption, icon string, selected bool, run func()) {
	index := len(c.actions)
	view := proseOption(label, caption, icon, selected, run).Style(s.Dynamic(func() s.Attr {
		if c.cursor.Get() == index {
			return s.Background(whiteTint(violet, .19))
		}
		return s.Of()
	}))
	c.actions = append(c.actions, proseAction{view, run})
}

func (c *proseComposer) menuKey(k ui.TextKey) bool {
	if c.panel.Peek() == "" || c.ts.composing() || k.Mods != 0 || len(c.actions) == 0 {
		return false
	}
	index := c.cursor.Peek()
	switch k.Key {
	case ui.KeyEnter:
		if index < 0 || index >= len(c.actions) {
			index = 0
		}
		c.actions[index].invoke()
		return true
	case ui.KeyLeft, ui.KeyUp:
		if index < 0 {
			index = 0
		}
		index = (index + len(c.actions) - 1) % len(c.actions)
	case ui.KeyRight, ui.KeyDown, ui.KeyTab:
		index = (index + 1) % len(c.actions)
	default:
		return false
	}
	c.cursor.Set(index)
	c.actions[index].view.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
	return true
}
