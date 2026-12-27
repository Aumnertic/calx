package main

import (
	"cmp"
	"fmt"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type carryEditor struct {
	details                           *ui.Signal[bool]
	customLine                        bool
	id                                string
	action, title, reason, date, line *ui.Signal[string]
	focus, outlook, discard           *ui.Signal[bool]
	error, jump, revoke               *ui.Signal[string]
	inputs                            []func() bool
}

func (e *carryEditor) composing() bool {
	for _, read := range e.inputs {
		if read() {
			return true
		}
	}
	return false
}
func (e *carryEditor) modified() bool {
	return e.action.Peek() != "" || e.reason.Peek() != ""
}

func (r *reviewSession) inspectCarry(id string) {
	title := id
	if e := r.a.field.entry(id); e != nil {
		title = e.Title
	}
	if id == "" {
		return
	}
	r.carry.editor.Set(&carryEditor{id: id, details: ui.NewSignal(false), action: ui.NewSignal(""), title: ui.NewSignal(title), reason: ui.NewSignal(""),
		date: ui.NewSignal(day(r.data.next.start)), line: ui.NewSignal(title), focus: ui.NewSignal(false), outlook: ui.NewSignal(false),
		discard: ui.NewSignal(false), error: ui.NewSignal(""), jump: ui.NewSignal(""), revoke: ui.NewSignal("")})
}
func (r *reviewSession) closeInspector() {
	r.carry.editor.Set(nil)
	r.a.dirty = r.dirty()
}
func (r *reviewSession) cancelInspector() {
	editor := r.carry.editor.Peek()
	if editor == nil {
		return
	}
	if editor.jump.Peek() != "" {
		editor.jump.Set("")
		return
	}
	if editor.modified() {
		editor.discard.Set(!editor.discard.Peek())
		return
	}
	r.closeInspector()
}

func (r *reviewSession) applyDecision(e *carryEditor) bool {
	if e.composing() || e.discard.Peek() || r.carry.editor.Peek() != e {
		return false
	}
	source := r.a.field.entry(e.id)
	if source == nil || r.a.field.Bin[e.id] != "" {
		e.error.Set("原记录已移除，现有历史仍可查看。")
		return false
	}
	item := CarryDecision{Week: r.data.week.key(), EntryID: e.id, Subject: source.Title, Action: e.action.Peek(), Reason: e.reason.Peek()}
	switch item.Action {
	case "follow":
		item.Focus = e.focus.Peek()
	case "release":
	case "later":
		item.ReviewOn = e.date.Peek()
	case "todo":
		item.Title = strings.TrimSpace(e.title.Peek())
		if item.Title == "" {
			e.error.Set("请填写待办名称")
			return false
		}
	case "revoke":
		item.Reverts = e.revoke.Peek()
	default:
		e.error.Set("请选择一种处理方式")
		return false
	}
	if e.outlook.Peek() && item.Action != "release" && item.Action != "revoke" {
		line := strings.Join(strings.Fields(e.line.Peek()), " ")
		if line == "" {
			e.error.Set("请填写要带入展望的文字")
			return false
		}
		item.Outlook = "- " + line
	}
	if err := r.setCarry(item); err != nil {
		e.error.Set(err.Error())
		return false
	}
	r.closeInspector()
	return true
}

func (r *reviewSession) originalRecord(e *carryEditor, id string) {
	if id == "" || r.a.field.entry(id) == nil || r.a.field.Bin[id] != "" {
		return
	}
	if (r.dirty() || e.modified()) && e.jump.Peek() != id {
		e.jump.Set(id)
		return
	}
	if e.modified() && !r.applyDecision(e) {
		e.jump.Set("")
		return
	}
	r.closeInspector()
	r.save()
	if r.a.modal.Peek() == "" {
		r.a.enter(id)
	} else if r.a.modal.Peek() == "agenda" {
		r.a.agendaRelations(id)
	}
}

func (r *reviewSession) inspector(e *carryEditor) {
	if e == nil {
		return
	}
	e.inputs = nil
	ui.Watch(func() bool { return e.action.Get() != "" || e.reason.Get() != "" }, func(dirty, _ bool) {
		r.a.dirty = r.dirty() || dirty
	})
	ui.Shortcut(0, ui.KeyEscape, r.cancelInspector)
	source := r.a.field.entry(e.id)
	present := source != nil && r.a.field.Bin[e.id] == ""
	title := "已移除的记录"
	if source != nil {
		title = source.Title
	}
	ui.Column().Label("承接决定").Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Align(s.Center), r.a.writingMotion()).Children(func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxWidth(720), s.Height(s.Fill), s.MinHeight(0), s.Gap(13), s.Padding(3, 7, 32, 1)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(7)).Children(func() {
				writingIcon("calendar-range", 15, gray)
				reviewCaption(r.data.next.label(), 13, gray, s.Medium)
				spacer()
				if present {
					writingButton("打开原条目", "arrow-up-right", "原条目", "", func() { r.originalRecord(e, e.id) })
				}
			})
			ui.Text(title).Style(s.FontSize(21), s.FontWeight(s.Semibold), s.LineHeight(1.4), s.TextColor(ink), s.NoShrink(true), s.Width(s.Fill), s.MaxLines(3)).TooltipTruncated().Hidden(func() bool { return e.action.Get() == "todo" })
			if present {
				caption := names[source.Kind]
				if source.Due != "" {
					caption += " · " + source.Due + " 截止"
				}
				if source.Review != "" {
					caption += " · " + source.Review + " 回看"
				}
				reviewCaption(caption, 12.5, gray, s.Medium).Hidden(func() bool { return e.action.Get() == "todo" })
				bodyText := cmp.Or(source.Next, source.Note)
				if bodyText != "" {
					ui.Text(bodyText).Style(s.Width(s.Fill), s.FontSize(14), s.TextColor(body), s.LineHeight(1.6), s.MaxLines(3), s.NoShrink(true)).TooltipTruncated().Hidden(func() bool { return e.action.Get() == "todo" })
				}
				if item, ok := r.pendingCarry(e.id); ok {
					row(func() {
						reviewCaption("待保存 · "+item.label(), 13, deep, s.Medium)
						spacer()
						writingButton("撤销本次决定", "undo", "撤销本次", "", func() {
							if err := r.setCarry(CarryDecision{EntryID: e.id}); err != nil {
								e.error.Set(err.Error())
								return
							}
							r.closeInspector()
						})
					})
					if item.Reason != "" {
						directionText(item.Reason, 13, body)
					}
				}
				writingRule(false)
				r.carryOptions(e, source)
			}
			r.timeline(e, present)
		})
	})
}
func (r *reviewSession) inspectorActions(e *carryEditor, present bool) {
	ui.Dynamic(func() {
		if id := e.jump.Get(); id != "" {
			directionEmpty("打开条目前，先保存本次周回顾？")
			row(func() {
				settingsButton("留在这里", "", func() { e.jump.Set("") }, false)
				spacer()
				button("保存并打开", func() { r.originalRecord(e, id) }, true)
			})
			return
		}
		if e.discard.Get() {
			row(func() {
				settingsButton("放弃这次修改", "", r.closeInspector, false)
				spacer()
				button("继续编辑", func() { e.discard.Set(false) }, true)
			})
			return
		}
		row(func() {
			reviewCaption("⌘ ↵  应用到回顾", 12, gray, s.Regular)
			spacer()
			if present {
				writingButton("应用决定", "check", "应用决定", "⌘ ↵", func() { r.applyDecision(e) }).Style(s.Background(whiteTint(violet, .15)), s.Padding(0, 11)).Disabled(func() bool { return e.action.Get() == "" })
			}
		})
	})
}

func (r *reviewSession) carryOptions(e *carryEditor, subject *Entry) {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(2)).Children(func() {
		for _, action := range []string{"follow", "release", "later", "todo"} {
			if action == "todo" && subject.Kind == "todo" {
				continue
			}
			reviewPill(carryNames[action], func() bool { return e.action.Get() == action }, func() {
				if !e.customLine {
					if action == "todo" {
						e.line.Set(e.title.Peek())
					} else {
						e.line.Set(subject.Title)
					}
				}
				e.action.Set(action)
				e.error.Set("")
				e.discard.Set(false)
				e.revoke.Set("")
			}).Style(s.Padding(0, 6))
		}
	})
	ui.DynamicOn(e.action.Get, func(action string) {
		e.inputs = nil
		switch action {
		case "follow":
			directionEmpty("下周回顾时可继续查看。")

		case "release":
			directionEmpty("停止这条跟进，保留原条目、日期和完成状态。")
		case "later":
			reviewCaption("下周回看日期", 13, gray, s.Medium)
			row(func() {
				for i, weekday := range []rune("一二三四五六日") {
					date := r.data.next.start.AddDate(0, 0, i)
					value := day(date)
					reviewPill("周"+string(weekday)+" "+date.Format("01.02"), func() bool { return value == e.date.Get() }, func() { e.date.Set(value) })
				}
			})
		case "todo":
			ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				writingIcon("link", 14, gray)
				reviewCaption(subject.Title, 13, gray, s.Medium).Style(s.Width(0), s.Grow(1))
				ui.DynamicOn(e.details.Get, func(show bool) {
					text := "详情"
					if show {
						text = "收起"
					}
					writingButton("待办详情", "sliders-horizontal", text, "", func() { e.details.Set(!show) })
				})
			})
			title := ui.TextInputBase(e.title).Placeholder("待办名称").OnChange(func() {
				e.error.Set("")
				if !e.customLine {
					e.line.Set(e.title.Peek())
				}
			})
			title.Label("新待办名称").Style(s.Width(s.Fill), s.FontSize(23), s.FontWeight(s.Semibold), s.TextColor(ink), s.Height(40), s.Padding(2), s.NoShrink(true)).FocusRing(false).Focus()
			title.SetTextSelection(0, utf8.RuneCountInString(e.title.Peek()))
			e.inputs = append(e.inputs, title.Composing)
		case "revoke":
			directionEmpty("撤回原决定，保留已建立的待办、周关注与展望文字。")
		default:
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(12)).Hidden(func() bool { return action == "todo" && !e.details.Get() }).Children(func() {
			if action != "release" && action != "revoke" {
				row(func() {
					if action == "follow" && directionKind(subject.Kind) && subject.Status == "" {
						carryChoice("加入下周关注", e.focus)
					}
					carryChoice("加入下周展望", e.outlook)
				})
				line := ui.TextInputBase(e.line).Placeholder("带入展望的文字").OnChange(func() { e.customLine = true; e.error.Set("") })
				line.Label("展望内容").Style(s.Width(s.Fill), s.Height(36), s.FontSize(15), s.TextColor(ink), s.NoShrink(true), s.Padding(2), s.Focused(s.Background(page))).Hidden(func() bool { return !e.outlook.Get() })
				e.inputs = append(e.inputs, line.Composing)
			}
			reason := ui.TextAreaBase(e.reason).Placeholder("原因或补充，可留空").Lines(2, 5)
			reason.Label("决定说明").Style(s.Width(s.Fill), s.FontSize(16), s.TextColor(body), s.Padding(2), s.MinHeight(68), s.NoShrink(true), s.LineHeight(1.65))
			e.inputs = append(e.inputs, reason.Composing)
		})
	})
}

func (r *reviewSession) timeline(e *carryEditor, present bool) {
	history := r.carryHistory(e.id)
	if len(history) == 0 {
		return
	}
	writingRule(false)
	directionSubhead("决定记录", len(history), r.a.field.Settings.HideCounts)
	revoked := map[string]bool{}
	for _, item := range history {
		if item.Reverts != "" {
			revoked[item.Reverts] = true
		}
	}
	for _, item := range history {
		caption := item.label()
		if revoked[item.ID] {
			caption += "  ·  已撤回"
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
			directionText(caption, 14.5, ink)
			directionText(fmt.Sprintf("回顾 %s 那周   ·   %s 记录", strings.TrimPrefix(item.Week, "week/"), carryWhen(item.At)), 12.5, gray)
			if item.Reason != "" {
				directionText(item.Reason, 14, body)
			}
			if item.Outlook != "" {
				directionText("展望 · "+item.Outlook, 13, gray)
			}
			row(func() {
				peer := item.TaskID
				caption := "查看关联待办"
				if item.TaskID == e.id {
					peer, caption = item.EntryID, "查看来源"
				}
				if peer != "" && r.a.field.entry(peer) != nil && r.a.field.Bin[peer] == "" {
					writingButton(caption, "arrow-up-right", caption, "", func() { r.originalRecord(e, peer) })
				}
				if present && item.EntryID == e.id && item.Action != "revoke" && !revoked[item.ID] {
					writingButton("撤回决定 · "+item.ID, "undo", "撤回", "", func() {
						e.revoke.Set(item.ID)
						e.action.Set("revoke")
						e.error.Set("")
					})
				}
			})
		})
	}
}

func carryChoice(title string, on *ui.Signal[bool]) {
	ui.DynamicOn(on.Get, func(yes bool) {
		icon := "circle-dashed"
		if yes {
			icon = "circle-check"
		}
		b := writingButton(title, icon, title, "", func() { on.Set(!on.Peek()) })
		if yes {
			b.Style(s.Background(whiteTint(violet, .12)))
		}
	})
}
