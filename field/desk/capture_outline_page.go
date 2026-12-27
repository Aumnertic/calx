package main

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *state) capturePaste(text string) bool {
	if !strings.ContainsAny(strings.TrimSpace(text), "\r\n") || a.capture == nil || a.capture.field.Composing() {
		return false
	}
	input := []rune(a.input.Peek())
	from, to := a.capture.field.TextSelection()
	left := max(0, min(from, to, len(input)))
	right := max(0, min(max(from, to), len(input)))
	a.openOutline(string(input[:left]) + text + string(input[right:]))
	return true
}
func (a *state) openOutline(body string) {
	kind := a.kind.Peek()
	if a.capture != nil && a.modal.Peek() == "capture" && a.capture.key.Peek() != "collection" {
		kind = a.capture.key.Peek()
	}
	selected := parseDay(a.v.Day)
	if selected.IsZero() {
		selected = parseDay(day(a.today))
	}
	ctx := outlineContext{kind: kind, at: a.when.Peek(), group: a.group.Peek(), activity: a.linkedActivity, collection: a.work.createIn, today: a.today, selected: selected}
	o := a.newOutlineSession(body, ctx)
	a.outline = o
	a.dirty = body != ""
	a.modal.Set("outline")
}
func (a *state) newOutlineSession(body string, ctx outlineContext) *outlineSession {
	return &outlineSession{
		outlineContext: ctx,
		text:           ui.NewSignal(body), message: ui.NewSignal(""), revision: ui.NewSignal(0), page: ui.NewSignal(0),
		choices: map[int]outlineChoice{}, scroll: ui.NewScrollState(), confirm: ui.NewSignal(false), version: syncFingerprint(a.field), original: body,
	}
}
func (o *outlineSession) update() {
	o.revision.Set(o.revision.Peek() + 1)
	o.confirm.Set(false)
	o.message.Set("")
}
func (o *outlineSession) setChoice(row outlineLine, index int) {
	o.choices[row.number] = outlineChoice{row.source, index}
	o.update()
}
func (o *outlineSession) rewrite(row outlineLine, kind string) {
	if o.editor == nil || o.editor.Composing() {
		return
	}
	lines := strings.Split(o.text.Peek(), "\n")
	if row.number < 1 || row.number > len(lines) {
		return
	}
	raw := strings.TrimSuffix(lines[row.number-1], "\r")
	if raw != row.source {
		return
	}
	_, clean := indentation(raw)
	label := captureTypes[captureTypeIndex(kind)].label
	title, _, _ := outlineTitle(clean, o.kind)
	prefix := strings.TrimSuffix(raw, clean)
	replacement := prefix + "/" + label + " " + title
	at := 0
	for _, line := range lines[:row.number-1] {
		at += utf8.RuneCountInString(line) + 1
	}
	o.editor.ReplaceText(at, at+utf8.RuneCountInString(raw), replacement)
	delete(o.choices, row.number)
	o.update()
	o.editor.Focus()
}
func (a *state) outlineAsDocument() {
	o := a.outline
	if o == nil || o.editor.Composing() {
		return
	}
	raw := o.text.Peek()
	title, body, _ := strings.Cut(raw, "\n")
	title = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(title), "# "))
	kind := o.kind
	if kind == "event" || kind == "collection" {
		kind = "idea"
	}
	a.kind.Set(kind)
	a.input.Set(title)
	a.body.Set(body)
	a.dirty = true
	a.beginProse()
}
func (a *state) commitOutline() {
	o := a.outline
	if o == nil || o.editor == nil || o.editor.Composing() || a.modal.Peek() != "outline" {
		return
	}
	result, err := o.prepare(a.field, time.Now())
	if err != nil {
		o.message.Set(err.Error())
		return
	}
	if len(result.conflicts) > 0 && !o.confirm.Peek() {
		o.message.Set("有时间重叠，检查后再保存  ·  " + strings.Join(result.conflicts[:min(3, len(result.conflicts))], "、"))
		o.confirm.Set(true)
		return
	}
	if err = a.publishEdit(result.next); err != nil {
		o.message.Set(err.Error())
		return
	}
	a.work.createIn = ""
	a.dismiss()
	switch {
	case len(result.groups) > 0:
		a.visit("collection", result.groups[0])
	case len(result.entries) == 1:
		a.preview(result.entries[0])
	case len(result.entries) > 0:
		a.enter(result.entries[0])
	}
	a.flash(fmt.Sprintf("加入了 %d 条内容、%d 个集合", len(result.entries), len(result.groups)))
}
func (a *state) outlinePage() {
	o := a.outline
	size := ui.Current().Size()
	pick := ui.NewSignal(0)
	for _, mod := range []ui.Modifiers{ui.Super, ui.Ctrl} {
		ui.Shortcut(mod, ui.KeyS, a.commitOutline)
		ui.Shortcut(mod, ui.KeyEnter, a.commitOutline)
	}
	ui.Column().Style(agendaFill(), s.Background(paper), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(62), s.Padding(0, 15), s.NoShrink(true), s.Align(s.Center), s.Gap(9)).Children(func() {
			agendaAction("关闭多行新建", "arrow-left", "", a.cancelModal)
			agendaLine("分行整理", 15, ink, s.Medium)
			settingsSpacer()
			ui.Dynamic(func() {
				narrow := size.Get().Width < 510
				text := "保留为一篇"
				if narrow {
					text = "一篇"
				}
				agendaAction("保留为一篇", "file-text", text, a.outlineAsDocument)
				create := "创建这些条目"
				if narrow {
					create = "创建"
				}
				if o.confirm.Get() {
					create = "确认创建"
				}
				agendaAction("创建这些条目", "", create, a.commitOutline).Style(s.Background(paper.Mix(todayInk, .17)), s.Radius(16), s.Padding(0, 12))
			})
		})
		o.recoveryNotice()
		ui.DynamicOn(o.message.Get, func(say string) {
			if say != "" {
				ui.Text(say).Style(s.TextColor(todayInk), s.FontSize(13), s.LineHeight(1.4), s.MaxLines(3), s.Padding(4, 14), s.NoShrink(true))
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.MaxWidth(1220), agendaVertical(), s.Gap(20), s.Dynamic(func() s.Attr {
			v := size.Get()
			if v.Width < 795 {
				return s.Of(s.Padding(5, 15, 10), s.Direction(s.Vertical), s.Gap(9))
			}
			return s.Of(s.Padding(31, 34, 24), s.Direction(s.Horizontal))
		})).Children(func() {
			col := s.Dynamic(func() s.Attr {
				if size.Get().Width < 795 {
					return s.Of(s.Width(s.Fill), agendaVertical())
				}
				return s.Of(agendaGrow(), s.Height(s.Fill))
			})
			ui.Column().Style(col, s.Gap(9)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Height(34), s.Align(s.Center), s.Gap(9)).Children(func() {
					agendaLine("每行一条", 14, todayInk, s.Medium)
					settingsSpacer()
					agendaLine("用缩进表示归属", 12, gray, s.Regular)
				})
				settingsRule()
				o.editor = ui.TextAreaBase(o.text).Placeholder("例如\n/集合 阅读与写作\n  /主线 存储引擎\n    - [ ] 试写一篇索引笔记\n    /活动 看完了第一章").OnChange(func() {
					a.dirty = o.text.Peek() != ""
					pick.Set(0)
					o.page.Set(0)
					o.update()
				})
				o.editor.Label("逐行写下条目").Style(s.Width(s.Fill), agendaVertical(), s.LineHeight(1.76), s.FontSize(16), s.TextColor(ink), s.Background(paper), s.BorderWidth(0), s.Padding(7, 3))
				o.editor.Focus()
				o.recoveryPosition()
				agendaRow(func() {
					for _, t := range captureTypes {
						agendaAction("插入 "+t.label, "", t.label, func() {
							if o.editor.Composing() {
								return
							}
							left, right := o.editor.TextSelection()
							pos := min(left, right)
							buf := []rune(o.text.Peek())
							pos = min(pos, len(buf))
							for pos > 0 && buf[pos-1] != '\n' {
								pos--
							}
							for pos < len(buf) && (buf[pos] == ' ' || buf[pos] == '\t') {
								pos++
							}
							o.editor.ReplaceText(pos, pos, "/"+t.label+" ")
							o.editor.Focus()
						}).Style(s.Height(26), s.Padding(0, 5))
					}
				})
			})
			ui.Column().Style(col, s.Gap(9)).Children(func() {
				ui.Dynamic(func() {
					o.text.Get()
					o.revision.Get()
					p := o.parse(&a.field)
					ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Height(34), s.Align(s.Center), s.Gap(10)).Children(func() {
						agendaLine(fmt.Sprintf("%d 条内容", p.total), 14, todayInk, s.Medium)
						if p.collections > 0 {
							agendaLine(fmt.Sprintf("%d 个集合", p.collections), 13, gray, s.Regular)
						}
						if p.links > 0 {
							agendaLine(fmt.Sprintf("%d 个关联", p.links), 13, gray, s.Regular)
						}
						settingsSpacer()
						if p.issues > 0 {
							agendaLine(fmt.Sprintf("%d 项待确认", p.issues), 12, todayInk, s.Medium)
						}
					})
					settingsRule()
					if len(p.lines) == 0 {
						agendaSub("在编辑区输入或粘贴几行内容。点击预览中的类型就能改变一行的用途。")
						return
					}
					ui.DynamicOn(o.page.Get, func(page int) {
						per := 30
						start := min(page*per, len(p.lines)-1)
						end := min(start+per, len(p.lines))
						ui.ScrollView().Label("条目预览").TrackScroll(o.scroll).Style(s.Width(s.Fill), agendaVertical(), s.Gap(5)).Children(func() {
							for _, r := range p.lines[start:end] {
								a.outlineRow(o, p, pick, r)
							}
						})
						if len(p.lines) > per {
							calendarSubjectPages(o.page, len(p.lines), per)
						}
					})
				})
			})
		})
	})
}
func (a *state) outlineRow(o *outlineSession, p captureOutline, pick *ui.Signal[int], r outlineLine) {
	label := names[r.kind]
	if r.kind == "collection" {
		label = "集合"
	}
	if r.kind == "reference" {
		label = "复用"
	}
	icon := kindIcons[r.kind]
	if r.kind == "collection" {
		icon = "folders"
	}
	if r.kind == "reference" {
		icon = "link"
	}
	badge := r.summary
	if r.status == "done" {
		badge = appendDescription(badge, "已完成")
	}
	if r.parent >= 0 {
		verb := verbs[r.relation][0]
		if r.relation == "member" {
			verb = "收录到"
		}
		badge = appendDescription(badge, verb+"  "+shortAgendaText(p.lines[r.parent].title, 13))
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.Padding(4, 0, 5, min(39, float32(r.indent*5))), s.NoShrink(true)).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				agendaAction(fmt.Sprintf("第 %d 行类型", r.number), icon, label, func() {
					if pick.Peek() == r.number {
						pick.Set(0)
					} else {
						pick.Set(r.number)
					}
				}).Style(s.Background(page), s.MinWidth(65))
				agendaLine(r.title, 14, ink, s.Medium).Style(agendaGrow())
				if r.existing != "" && r.kind != "reference" {
					agendaAction(fmt.Sprintf("第 %d 行复用本地", r.number), "link", "复用", func() { o.setChoice(r, -1) })
				}
			})
			if badge != "" {
				agendaLine(badge, 12, gray, s.Regular).Style(s.Width(s.Fill), s.Padding(0, 6))
			}
			if r.reason != "" {
				agendaLine(r.reason, 13, todayInk, s.Medium).Style(s.Width(s.Fill))
			}
			if len(r.interpretations) > 1 {
				for i, alt := range r.interpretations {
					planChoice(fmt.Sprintf("第 %d 行时间 %d", r.number, i+1), alt.when(), func() bool { return r.when != nil && r.when.start == alt.start }, func() { o.setChoice(r, i) })
				}
			}
			ui.Show(func() bool { return pick.Get() == r.number }, func() {
				agendaRow(func() {
					for _, t := range captureTypes {
						agendaAction("改为"+t.label, "", t.label, func() { pick.Set(0); o.rewrite(r, t.kind) })
					}
				})
			})
		})
}
