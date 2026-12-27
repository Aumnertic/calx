package main

import (
	"fmt"
	"maps"
	"slices"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var evidenceKinds = [][2]string{
	{"all", "全部"}, {"activity", "活动"}, {"plan", "计划"}, {"review", "回看"}, {"done", "完成"}, {"journal", "手记"},
}

func (r *periodReviewSession) workspace() {
	ui.Row().Style(s.Width(s.Fill), agendaVertical()).Hidden(func() bool { return r.stage.Get() != "material" }).Children(func() {
		ui.Column().Style(s.MinWidth(0), s.Height(s.Fill), s.Gap(9), s.Dynamic(func() s.Attr {
			if r.size().single {
				return s.Width(s.Fill)
			}
			return s.Of(s.Width(s.Percent(46)), s.Padding(0, 23, 0, 0))
		})).Hidden(func() bool { return r.size().single && r.writing.Get() }).Children(r.sources)
		ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(edge), s.NoShrink(true)).Hidden(func() bool { return r.size().single })
		ui.Column().Style(agendaGrow(), s.Height(s.Fill), s.Gap(13), s.Dynamic(func() s.Attr {
			if r.size().single {
				return s.Padding(0, 5)
			}
			return s.Padding(0, 8, 0, 30)
		})).Hidden(func() bool { return r.size().single && !r.writing.Get() }).Children(r.editor)
	})
}

func (r *periodReviewSession) chooseField() {
	ui.Row().Role(ui.RoleTabList).Label("写入位置").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7), s.NoShrink(true)).Children(func() {
		reviewCaption(r.span.label(), 14, body, s.Medium)
		spacer()
		for i := range r.lines {
			reviewPill(r.fieldLabel(i), func() bool { return r.target.Get() == i }, func() {
				if r.composing() {
					return
				}
				r.target.Set(i)
				r.message.Set("")
				if r.writing.Peek() {
					r.write(i)
				}
			}).Label("写入" + r.fieldLabel(i)).KeepFocus()
		}
	})
}

func (r *periodReviewSession) sources() {
	ui.DynamicOn(func() bool { return r.size().single }, func(single bool) {
		if single {
			r.chooseField()
		}
	})
	ui.DynamicOn(r.active.Get, func(p period) {
		ui.Row().Hidden(func() bool { return r.size().single && p == r.span && r.subject.Get() == "" }).Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(6)).Children(func() {
			if p != r.span {
				writingButton("返回上一级", "arrow-left", "", "", r.ascend)
			}
			reviewCaption(reviewUnitTitle(p), 14, body, s.Medium).Style(agendaGrow())
			ui.DynamicOn(r.subject.Get, func(id string) {
				if subject := directionRecord(&r.a.field, id); subject != nil {
					writingButton("取消方向筛选", "x", shortAgendaText(subject.Title, 8), "", func() { r.subject.Set(""); r.expanded.Set(-1) })
				}
			})
		})
	})
	ui.Row().Role(ui.RoleTabList).Label("记录类型").Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(2)).Children(func() {
		for _, kind := range evidenceKinds {
			reviewPill(kind[1], func() bool { return r.category.Get() == kind[0] }, func() {
				r.category.Set(kind[0])
				r.expanded.Set(-1)
				r.list.ScrollTo(0, 0)
			}).KeepFocus().Style(s.Grow(1), s.Height(29), s.Padding(0, 4))
		}
	})
	ui.Row().Style(s.Width(s.Fill), s.Height(37), s.NoShrink(true), s.Align(s.Center), s.Padding(0, 9), s.Gap(9), s.Background(insetColor), s.Radius(9)).Children(func() {
		writingIcon("search", 15, gray)
		r.search = ui.TextInputBase(r.query).Placeholder("按内容、日期或方向搜索").OnChange(func() { r.expanded.Set(-1); r.list.ScrollTo(0, 0) })
		r.search.Label("查找回顾记录").FocusRing(false).Style(agendaGrow(), s.Height(35), s.FontSize(14), s.TextColor(ink))
		ui.DynamicOn(func() bool { return r.query.Get() != "" }, func(typed bool) {
			if typed {
				writingButton("清空查找", "x", "", "", func() { r.query.Set(""); r.search.Focus(); r.list.ScrollTo(0, 0) })
			} else {
				reviewCaption(ui.ShortcutText(ui.Cmd, ui.KeyF), 12, gray, s.Regular)
			}
		})
	})
	available := ui.NewMemoFunc(r.filtered, slices.Equal)
	lines := ui.NewMemoFunc(func() map[string]bool { return reviewLines(r.lines[r.target.Get()].text.Get()) }, maps.Equal)
	ui.DynamicOn(r.expanded.Get, func(i int) {
		if i >= 0 && i < len(r.evidence.items) {
			r.detail(i, lines)
		}
	})
	ui.DynamicOn(func() bool { return len(available.Get()) == 0 }, func(empty bool) {
		if empty {
			directionEmpty("这个范围没有匹配的记录。")
		}
	})
	rows := ui.List(available.Get, func(id int) int { return id }, func(i int, row ui.ListRow) {
		item := r.evidence.items[i]
		fg := gray
		if item.kind == "activity" {
			fg = body
		}
		detail := item.caption()
		if duration := item.duration(r.active.Peek()); duration > 0 {
			detail += " · " + periodDuration(duration)
		}
		if names := item.subjects(&r.a.field); names != "" && item.title != names {
			detail += " · " + names
		}
		ui.Row().Style(s.Width(s.Fill), s.Height(65), s.Align(s.Center), s.Gap(7), s.Padding(1, 3), s.Radius(9), s.Hover(s.Background(insetColor))).Children(func() {
			ui.ButtonBase().Label("查看依据「"+item.title+"」").OnClick(func() { r.expanded.Set(i) }).
				Style(agendaGrow(), s.Height(s.Fill), s.Gap(8), s.Justify(s.Start), s.Padding(0, 5), s.Cursor(s.CursorPointer)).Children(func() {
				icon := map[string]string{"activity": "activity", "plan": "calendar", "reviewed": "check-check", "pending": "clock", "done": "square-check", "note": "book-open", "focus": "route", "carry": "history"}[item.kind]
				writingIcon(icon, 16, fg)
				ui.Column().Style(agendaGrow(), s.Gap(5)).Children(func() {
					reviewCaption(item.title, 14, ink, s.Medium).Style(s.Width(s.Fill))
					reviewCaption(detail, 12, gray, s.Regular).Style(s.Width(s.Fill))
				})
			})
			r.pickButton(i, lines, false)
		})
	}).RowHeight(67).RowLabel(func(i int) string { return r.evidence.items[i].title })
	r.list = rows.Label("回顾记录").Style(s.Width(s.Fill), agendaVertical()).Element
	r.list.Hidden(func() bool { return r.expanded.Get() >= 0 })
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6), s.Align(s.Center)).Hidden(func() bool { return r.expanded.Get() >= 0 }).Children(func() {
		ui.Text(func() string { return fmt.Sprintf("%d 条记录", len(available.Get())) }).Style(s.FontSize(12), s.TextColor(gray), s.MaxLines(1))
		spacer()
		ui.DynamicOn(r.target.Get, func(i int) {
			writingButton("加入全部筛选记录", "plus", "全部加入"+r.fieldLabel(i), "", func() {
				r.merge(ui.Untrack(available.Get))
			}).Disabled(func() bool { return len(available.Get()) == 0 })
		})
	})
}

func (r *periodReviewSession) pickButton(i int, lines *ui.Memo[map[string]bool], verbose bool) {
	item := r.evidence.items[i]
	text := item.line(&r.a.field)
	ui.Dynamic(func() {
		field := r.target.Get()
		label, icon := "加入"+r.fieldLabel(field), "plus"
		if lines.Get()[text] {
			if _, owned := r.added[field][text]; owned {
				label = "移出" + r.fieldLabel(field)
			} else {
				label = "定位原文"
			}
			icon = "check"
		}
		caption := ""
		if verbose {
			caption = label
		}
		b := writingButton(label+"「"+item.title+"」", icon, caption, "", func() { r.toggle(i) })
		if icon == "check" {
			b.Style(s.Background(whiteTint(violet, .15)))
		}
	})
}

func (r *periodReviewSession) detail(i int, lines *ui.Memo[map[string]bool]) {
	item := r.evidence.items[i]
	ui.ScrollView().Label("记录依据").Style(s.Width(s.Fill), agendaVertical(), s.Gap(13), s.Padding(4, 6, 12, 6)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			writingButton("返回记录列表", "arrow-left", "返回", "", func() { r.expanded.Set(-1) })
			spacer()
			r.pickButton(i, lines, true)
		})
		directionText(item.title, 18, ink)
		directionText(item.caption(), 13, gray)
		if duration := item.duration(r.active.Peek()); duration > 0 {
			directionText("所选时段内的计划时长 · "+periodDuration(duration), 13, body)
		}
		if item.note != "" {
			directionText(item.note, 14, body)
		}
		if len(item.related) > 0 {
			directionSubhead("明确关联", len(item.related), r.a.field.Settings.HideCounts)
			row(func() {
				for _, id := range item.related {
					if e := directionRecord(&r.a.field, id); e != nil {
						writingButton("查看相关记录「"+e.Title+"」", kindIcons[e.Kind], e.Title, "", func() { r.showEvidence("all", id) })
					}
				}
			})
		}
		writingRule(false)
		reviewCaption("准备加入的文字", 13, gray, s.Medium)
		directionText(item.line(&r.a.field), 14, body)
	})
}

func (r *periodReviewSession) editor() {
	r.chooseField()
	for i := range r.lines {
		d := &r.lines[i]
		ui.Column().Style(s.Width(s.Fill), agendaVertical(), s.Gap(13)).Hidden(func() bool { return r.target.Get() != i }).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(9)).Children(func() {
				reviewCaption(r.fieldLabel(i), 24, ink, s.Semibold)
				spacer()
				ui.Text(func() string { return fmt.Sprintf("%d 字符", utf8.RuneCountInString(d.text.Get())) }).Style(s.FontSize(12), s.TextColor(gray))
			})
			hint := "实际发生了什么？"
			if i == 0 {
				hint = "想把时间留给什么？"
			}
			var parser writingParser
			editor := ui.TextAreaBase(d.text).Placeholder(hint).OnChange(r.edited).
				OnTextKey(func(k ui.TextKey) bool { return r.a.writingKey(d, k) }).
				TextRanges(func() []ui.TextRange { highlights, _ := parser.markup(d.text.Get()); return highlights })
			d.editor = sheetArea(editor)
			d.editor.Label("周期"+r.fieldLabel(i)).FocusRing(false).Style(s.Width(s.Fill), s.MinWidth(0), agendaVertical(), s.Padding(2), s.TextColor(body),
				s.Dynamic(func() s.Attr {
					size := ui.Current().Size().Get()
					l := r.a.proseMeasure(size.Width, size.Height)
					return s.Of(s.FontSize(l.size), s.LineHeight(l.leading))
				}))
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.NoShrink(true), s.Padding(0, 0, 10, 0)).Children(func() {
				r.a.proseTools(true, func() *sheetDraft {
					if r.composing() {
						return nil
					}
					return d
				})
			})
		})
	}
}
