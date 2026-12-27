package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Keep the direction list and period mounted while writing in the detail
// lane. Only the surrounding controls are reconstructed at a breakpoint.
func (d *directionSession) inlineHeader(f *directionForm) {
	ui.DynamicOn(d.size, func(l directionSize) {
		pad := s.Padding(16, 22)
		if l.single || l.compact {
			pad = s.Padding(9, 10)
		}
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(10), pad).Children(func() {
			writingButton("取消", "arrow-left", "返回", "Esc", d.cancelForm)
			writingRule(true)
			reviewCaption(f.label(), 15, ink, s.Medium)
			if !l.tiny {
				writingRule(true)
				reviewCaption(directionWindow(d.index.span), 13, gray, s.Regular)
			}
			spacer()
			label, title := "应用修改", "应用"
			switch f.mode {
			case "remove":
				label, title = "确认解除", "确认解除"
			case "link":
				title = "确认关联"
			case "log":
				title = "记下"
			}
			writingButton(label, "check", title, "⌘ ↵", func() { d.applyForm(f) }).Style(s.Padding(0, 12), s.Background(whiteTint(violet, .16))).Disabled(func() bool {
				return f.discard.Get() || f.mode == "link" && f.target.Get() == ""
			})
		})
	})
}

func (d *directionSession) inlineFooter(f *directionForm) {
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1260), s.NoShrink(true), s.Gap(7), s.Padding(7, 14, 12, 14)).Children(func() {
		ui.DynamicOn(f.error.Get, func(msg string) {
			if msg != "" {
				ui.Text(msg).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(colors["orange"]), s.LineHeight(1.46))
			}
		})
		ui.DynamicOn(f.discard.Get, func(check bool) {
			ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center)).Children(func() {
				if check {
					if !ui.Untrack(d.size).tiny {
						reviewCaption("放弃这次修改？", 14, body, s.Medium)
					}
					spacer()
					writingButton("放弃本次修改", "", "放弃本次修改", "", d.abandonForm)
					writingButton("继续修改", "", "继续修改", "Esc", func() { f.discard.Set(false) }).Style(s.Background(white))
					return
				}
				ui.Text(func() string {
					if f.mode == "link" {
						return "↑ ↓  选择    ↵  确认"
					}
					if d.size().tiny {
						return "⌘ ↵  应用"
					}
					return "⌘ ↵  应用到草稿       ⌘ S  保存全部"
				}).Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.FontSize(12), s.TextColor(gray))
				if f.mode != "remove" {
					writingButton("保存方向", "save", "保存全部", "⌘ S", d.save)
				}
			})
		})
	})
}

func (d *directionSession) inlineEditor(f *directionForm) {
	f.fields = nil
	f.inputs = map[*ui.Signal[string]]*ui.TextInputElement{}
	ui.Watch(f.watch, func(_, _ bool) { d.syncDirty() })
	ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Align(s.Center), d.inlineMotion(34), s.Dynamic(func() s.Attr {
		if d.size().single {
			return s.Padding(0, 4)
		}
		return s.Padding(0, 8, 0, 30)
	})).Children(func() {
		ui.ScrollView().Label("方向书写区").Style(s.Width(s.Fill), s.MaxWidth(740), s.Height(s.Fill), s.MinHeight(0), s.Gap(14), s.Dynamic(func() s.Attr {
			l := d.size()
			top := float32(28)
			if l.single || l.compact {
				top = 7
			}
			return s.Padding(top, 6, 24, 2)
		})).Children(func() {
			switch f.mode {
			case "new", "log", "edit":
				d.inlineWrite(f)
			case "link":
				d.inlineLink(f)
			case "remove":
				d.inlineSubject(f)
				directionText("解除与「"+f.edge.entry.Title+"」的"+verbs[f.edge.link.Rel][0]+"关系？", 18, ink)
				directionText("两条记录和活动都会保留。", 14, gray)
			case "dates":
				d.inlineSubject(f)
				f.line("回看日期", "YYYY-MM-DD", f.date, true)
				f.line("回看间隔", "多少天没有新活动后回看", f.interval, false)
				f.line("截止日期", "YYYY-MM-DD", f.due, false)
				row(func() {
					writingButton("下周一回看", "calendar", "下周一回看", "", func() { f.date.Set(day(monday(d.a.today).AddDate(0, 0, 7))) })
					writingButton("清除回看", "", "清除回看", "", func() { f.date.Set(""); f.interval.Set("") })
				})
				directionText("指定日期优先。只填间隔时，从上次活动或回看开始计算。", 13, gray)
			case "journal":
				d.inlineSubject(f)
				reviewCaption("展望", 20, ink, s.Semibold)
				f.body("展望", "这周想把时间留给什么？", f.title, 4, true)
				writingRule(false)
				reviewCaption("周报", 20, ink, s.Semibold)
				f.body("周报", "这周发生了什么？", f.note, 5, false)
			}
		})
	})
}
func (d *directionSession) inlineSubject(f *directionForm) {
	if e := directionRecord(d.field(), f.subject); e != nil {
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(10)).Children(func() {
			writingIcon(kindIcons[e.Kind], 17, gray)
			reviewCaption(e.Title, 17, body, s.Medium).Style(s.Width(0), s.Grow(1))
		})
	}
}
func (f *directionForm) line(label, hint string, value *ui.Signal[string], focus bool) *ui.TextInputElement {
	var field *ui.TextInputElement
	ui.Row().Style(s.Width(s.Fill), s.Height(39), s.NoShrink(true), s.Gap(12), s.Align(s.Center)).Children(func() {
		reviewCaption(label, 13, gray, s.Medium).Style(s.Width(62))
		field = ui.TextInputBase(value).Placeholder(hint).OnChange(func() { f.error.Set("") })
		f.inputs[value] = field
		field.Label(label).Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(35), s.FontSize(15), s.TextColor(ink), s.Padding(0, 3), s.Focused(s.Background(page))).FocusRing(false)
		f.fields = append(f.fields, field.Composing)
		if focus {
			field.Focus()
		}
	})
	return field
}
func (f *directionForm) body(label, hint string, value *ui.Signal[string], lines int, focus bool) *ui.TextAreaElement {
	var syntax writingParser
	ed := ui.TextAreaBase(value).Lines(lines, 1<<20).Placeholder(hint).OnChange(func() { f.error.Set("") }).
		TextRanges(func() []ui.TextRange { spans, _ := syntax.markup(value.Get()); return spans })
	ed.Label(label).Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.FontSize(17), s.Padding(2), s.LineHeight(1.75), s.TextColor(body))
	f.fields = append(f.fields, ed.Composing)
	if focus {
		ed.Focus()
	}
	return ed
}

// These controls retain the caret in the title or body when clicked.
func (d *directionSession) directionToggle(label, title string, active func() bool, fn func()) ui.Element {
	return ui.ButtonBase().KeepFocus().Label(label).Role(ui.RoleTab).Selected(active).OnClick(fn).
		Style(d.choiceMotion(), s.Height(30), s.Padding(0, 9), s.MinWidth(0), s.Radius(8), s.Cursor(s.CursorPointer), s.Checked(s.Background(whiteTint(violet, .14))), s.Hover(s.Background(white))).
		Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.MaxLines(1), s.Dynamic(func() s.Attr {
				if active() {
					return s.TextColor(deep)
				}
				return s.TextColor(gray)
			}))
		})
}
func (d *directionSession) inlineWrite(f *directionForm) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(5), s.NoShrink(true)).Children(func() {
		if f.mode == "edit" || f.parent != nil && f.parent.kind.Peek() == "supports" {
			writingIcon(kindIcons[f.kind.Peek()], 16, gray)
			reviewCaption(names[f.kind.Peek()], 13, gray, s.Medium)
		} else {
			options := []string{"track", "goal"}
			if f.mode == "log" {
				options = []string{"activity", "idea"}
			}
			for _, k := range options {
				d.directionToggle("切换为"+names[k], names[k], func() bool { return f.kind.Get() == k }, func() { f.kind.Set(k); f.error.Set("") })
			}
		}
		spacer()
		if f.mode == "new" && d.unit == "week" {
			d.directionToggle("新方向加入本周", "本周关注", f.choose.Get, func() { f.choose.Set(!f.choose.Peek()) })
		}
		ui.DynamicOn(f.details.Get, func(visible bool) {
			title := "详情"
			if visible {
				title = "收起"
			}
			icon := "sliders-horizontal"
			if f.mode == "log" {
				icon = "calendar-days"
				if !visible {
					title = "时间"
				}
			}
			writingButton("展开方向详情", icon, title, "", func() { f.details.Set(!visible) })
		})
	})
	if f.mode == "log" || f.parent != nil {
		if e := directionRecord(d.field(), f.subject); e != nil {
			ui.Text(func() string {
				if f.parent != nil {
					return directionSentence(f.parent.kind.Peek(), e.Kind, e.Title, firstDirectionName(f.title.Get(), f.kind.Get()))
				}
				verb := "推进"
				if f.kind.Get() == "idea" {
					verb = "关联"
				}
				date := f.date.Get()
				if date == day(d.a.today) {
					date = "今天"
				}
				return strings.TrimSpace(date+" "+f.clock.Get()) + "   ·   " + verb + "  " + e.Title
			}).Style(s.Width(s.Fill), s.NoShrink(true), s.FontSize(13), s.TextColor(gray), s.MaxLines(2)).TooltipTruncated()
		}
	}
	var bodyInput *ui.TextAreaElement
	heading := ui.TextAreaBase(f.title).Lines(1, 3).OnChange(func() { f.error.Set("") }).Placeholder(func() string {
		switch f.kind.Get() {
		case "goal":
			return "希望达成什么？"
		case "activity":
			return "这次有什么进展？"
		case "idea":
			return "写下想法"
		default:
			return "给主线起个名字"
		}
	}).OnTextKey(func(k ui.TextKey) bool {
		if k.Mods == 0 && (k.Key == ui.KeyEnter || k.Key == ui.KeyTab) && bodyInput != nil {
			bodyInput.Focus()
			return true
		}
		return false
	})
	f.heading = heading
	heading.OnPaste(func(raw string) bool {
		if !strings.ContainsAny(raw, "\n\r") {
			return false
		}
		i, j := heading.TextSelection()
		heading.ReplaceText(min(i, j), max(i, j), strings.Join(strings.Fields(raw), " "))
		return true
	})
	name := "方向名称"
	if f.mode == "log" {
		name = "记录标题"
	}
	heading.Label(name).Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Padding(2), s.FontWeight(s.Semibold), s.TextColor(ink), s.LineHeight(1.3), s.Dynamic(func() s.Attr {
		if d.size().tiny {
			return s.Of(s.FontSize(23), s.MinHeight(34))
		}
		return s.Of(s.FontSize(29), s.MinHeight(42))
	}))
	f.fields = append(f.fields, heading.Composing)
	if f.mode != "edit" {
		heading.Focus()
	}
	if f.mode == "edit" {
		reviewCaption("下一步", 13, gray, s.Medium)
		f.body("下一步", "接下来想做什么？", f.next, 2, true)
		writingRule(false)
	}
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(7), s.Padding(0, 1, 7, 1)).Hidden(func() bool { return !f.details.Get() }).Children(func() {
		writingRule(false)
		if f.mode == "log" {
			f.line("日期", "YYYY-MM-DD", f.date, false)
			f.line("时间", "HH:MM，可留空", f.clock, false)
		} else {
			if f.mode == "new" {
				f.line("下一步", "接下来想做什么？", f.next, false)
				f.line("截止日期", "YYYY-MM-DD，可留空", f.due, false)
			}
			ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6)).Hidden(func() bool { return f.kind.Get() != "track" }).Children(func() {
				f.line("进度说明", "写下已有进度", f.progress, false)
				ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(3)).Children(func() {
					for _, v := range [][2]string{{"", "未分组"}, {"study", "学习"}, {"oss", "开源"}, {"project", "个人项目"}} {
						d.directionToggle(v[1], v[1], func() bool { return f.group.Get() == v[0] }, func() { f.group.Set(v[0]) }).Style(s.Padding(0, 7))
					}
				})
			})
		}
		writingRule(false)
	})
	label, placeholder := "说明", "写下想法或下一步…"
	if f.mode == "log" {
		label, placeholder = "记录正文", "补充细节、过程或链接…"
	}
	bodyInput = f.body(label, placeholder, f.note, 5, false)
	bodyInput.OnTextKey(func(k ui.TextKey) bool {
		if k.Key == ui.KeyTab && k.Mods == ui.Shift {
			heading.Focus()
			return true
		}
		return false
	})
}
