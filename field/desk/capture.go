package main

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The field header turns into a line of text. Enter commits a short note,
// Tab passes the same buffers to the full writing scene. A calendar phrase
// or a collection name goes to the corresponding interactive workspace.
type captureLine struct {
	field  *ui.TextInputElement
	key    *ui.Signal[string]
	extras *ui.Signal[bool]
	origin string
}

var captureTypes = []struct{ kind, label, hint, icon string }{
	{"idea", "想法", "刚才想到什么？", "idea"},
	{"todo", "待办", "想做的一件事", "square-check"},
	{"activity", "活动", "今天做了什么？", "activity"},
	{"track", "主线", "想持续跟进什么？", "route"},
	{"goal", "目标", "想达成什么？", "goal"},
	{"event", "日程", "下周三下午三点到五点 换书", "calendar-days"},
	{"collection", "集合", "给这组内容取个名字", "folders"},
}

func captureTypeIndex(key string) int {
	for i, t := range captureTypes {
		if t.kind == key {
			return i
		}
	}
	return 0
}
func (a *state) startCapture(kind string) {
	implicit := kind == ""
	if implicit {
		kind = "idea"
	}
	a.newEntry()
	c := &captureLine{key: ui.NewSignal(kind), extras: ui.NewSignal(false)}
	a.capture = c
	if a.v.Page == "collection" && a.field.collection(a.v.ID) != nil {
		c.origin = a.v.ID
		col := a.field.collection(a.v.ID)
		if implicit && slices.Contains(kinds, col.Query.Kind) {
			kind = col.Query.Kind
			c.key.Set(kind)
		}
		if col.Query.Group != "" {
			a.group.Set(col.Query.Group)
		}
		a.work.createIn = col.ID
	} else if kind == "activity" && a.v.Page == "entity" && canSchedule(a.field.entry(a.v.ID)) {
		a.linkedActivity = a.v.ID
	}
	if kind != "collection" {
		a.kind.Set(kind)
	}
	if date := a.v.Day; date != "" && !parseDay(date).IsZero() {
		a.when.Set(date)
	}
	a.modal.Set("capture")
}

func (a *state) captureAs(kind string) {
	c := a.capture
	if c == nil || c.field != nil && c.field.Composing() {
		return
	}
	c.key.Set(kind)
	c.extras.Set(false)
	if kind != "collection" {
		a.kind.Set(kind)
	}
	if c.field != nil {
		c.field.Focus()
	}
	a.formError.Set("")
}

// /目标 followed by a space is explicit. Ordinary text, pasted links and
// Chinese IME composition must remain verbatim.
func captureShortcut(raw string) (string, string) {
	first, rest, ok := strings.Cut(raw, " ")
	if !ok || !strings.HasPrefix(first, "/") {
		return "", raw
	}
	name := strings.TrimPrefix(first, "/")
	for _, t := range captureTypes {
		if name == t.label || strings.EqualFold(name, t.kind) {
			return t.kind, rest
		}
	}
	return "", raw
}

func (a *state) captureSubmit(expand bool) {
	c := a.capture
	if c == nil || c.field != nil && c.field.Composing() || a.modal.Peek() != "capture" {
		return
	}
	raw := a.input.Peek()
	title := strings.TrimSpace(raw)
	switch c.key.Peek() {
	case "collection":
		a.beginCollection(title)
	case "event":
		origin := c.origin
		a.openAgenda()
		m := a.agenda
		m.quickSeed = raw
		m.createIn = origin
		a.openCalendarQuick()
	default:
		if expand || title == "" {
			a.dirty = title != ""
			a.beginProse()
			return
		}
		kind := a.kind.Peek()
		if scaffold, err := parseEntryTemplate(kind, a.field.templateFor(kind)); err == nil {
			a.body.Set(entityStarter(a.formEntry(), scaffold.scaffold, a.today))
		} else {
			a.formError.Set(err.Error())
			return
		}
		a.saveEntry()
	}
}

func (a *state) captureLinePage(discard bool) {
	c := a.capture
	if c == nil {
		return
	}
	size := ui.Current().Size()
	bind := func() {
		for _, mod := range []ui.Modifiers{ui.Ctrl, ui.Super} {
			ui.Shortcut(mod, ui.KeyS, func() { a.captureSubmit(false) })
			ui.Shortcut(mod, ui.KeyEnter, func() { a.captureSubmit(true) })
		}
	}
	if !discard {
		bind()
	}
	// The previous page is still visible at its original scale and offset.
	// Only its toolbar is replaced; the line does not float in a dialog box.
	ui.Column().Style(agendaFill(), s.Background(black.Alpha(.26))).Children(func() {
		enter := s.Of()
		if !a.field.Settings.ReducedMotion && !ui.Untrack(ui.Current().Preferences).ReduceMotion {
			enter = s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: controlMotion, Ease: ui.EaseOut}}), s.Enter(s.Y(-14), s.Opacity(.72)))
		}
		ui.Column().Style(s.Width(s.Fill), s.Background(paper), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), s.BorderColor(border), s.Align(s.Center), enter).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1120), s.Gap(10), s.Dynamic(func() s.Attr {
				if size.Get().Width < 650 {
					return s.Padding(12, 14, 16)
				}
				return s.Padding(20, 28, 19)
			})).Children(func() {
				if discard {
					agendaRow(func() {
						agendaLine("放弃刚写的内容？", 15, ink, s.Medium)
						settingsSpacer()
						agendaAction("放弃", "x", "放弃", a.dismiss)
						agendaPrimary("继续编辑", "arrow-left", "继续编辑", a.cancelModal)
					})
					agendaLine(a.input.Peek(), 20, body, s.Regular).Style(s.Width(s.Fill))
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(9)).Children(func() {
					agendaAction("退出快速新建", "arrow-left", "", a.cancelModal)
					ui.DynamicOn(c.key.Get, func(k string) {
						t := captureTypes[captureTypeIndex(k)]
						settingsIcon(t.icon, 18, todayInk)
					})
					c.field = ui.TextInputBase(a.input).Placeholder("写下标题，或用 / 切换类型").OnSubmit(func() { a.captureSubmit(false) }).
						OnChange(func() {
							if kind, rest := captureShortcut(a.input.Peek()); kind != "" && !c.field.Composing() {
								a.captureAs(kind)
								a.input.Set(rest)
							}
							a.dirty = a.input.Peek() != ""
							a.formError.Set("")
						}).OnTextKey(func(k ui.TextKey) bool {
						if k.Mods != 0 || c.field.Composing() {
							return false
						}
						switch k.Key {
						case ui.KeyTab:
							a.captureSubmit(true)
							return true
						case ui.KeyUp, ui.KeyDown:
							i := captureTypeIndex(c.key.Peek())
							if k.Key == ui.KeyDown {
								i++
							} else {
								i--
							}
							a.captureAs(captureTypes[(i+len(captureTypes))%len(captureTypes)].kind)
							return true
						}
						return false
					})
					c.field.OnPaste(a.capturePaste)
					c.field.Label("快速新建标题").Style(agendaGrow(), s.Height(44), s.Padding(1, 3), s.FontSize(21), s.FontWeight(s.Medium), s.TextColor(ink), s.Background(paper), s.BorderWidth(0))
					c.field.Focus()
					ui.Dynamic(func() {
						k := c.key.Get()
						if size.Get().Width >= 570 && k != "collection" && k != "event" {
							agendaAction("展开写作", "file-pen-line", "展开写作  ⇥", func() { a.captureSubmit(true) })
						}
						name := "记下"
						if k == "collection" || k == "event" {
							name = "继续"
						}
						agendaAction("保存条目", "", name+"  ↵", func() { a.captureSubmit(false) }).Style(s.Background(paper.Mix(todayInk, .17)), s.Padding(0, 10))
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(3), s.Wrap(true)).Children(func() {
					for _, t := range captureTypes {
						ui.ButtonBase().Label("新建"+t.label).KeepFocus().Selected(func() bool { return c.key.Get() == t.kind }).
							Style(s.Height(32), s.Radius(8), s.Gap(6), s.Padding(0, 9), s.Cursor(s.CursorPointer), s.Hover(s.Background(white)), s.Checked(s.Background(insetColor))).
							OnClick(func() {
								if c.key.Peek() == t.kind || t.kind == "collection" || t.kind == "event" {
									a.captureAs(t.kind)
									a.captureSubmit(true)
								} else {
									a.captureAs(t.kind)
								}
							}).
							Children(func() {
								ui.Dynamic(func() {
									fg := gray
									if c.key.Get() == t.kind {
										fg = todayInk
									}
									if size.Get().Width >= 700 {
										settingsIcon(t.icon, 15, fg)
									}
									agendaLine(t.label, 13, fg, s.Medium)
								})
							})
					}
					settingsSpacer()
					ui.Dynamic(func() {
						if size.Get().Width < 570 {
							agendaAction("展开写作", "file-pen-line", "", func() { a.captureSubmit(true) })
						}
						if size.Get().Width >= 790 {
							caption := "↑ ↓  选择类型"
							if col := a.field.collection(c.origin); col != nil {
								caption = "收录到  " + shortAgendaText(col.Title, 14)
							} else if e := a.field.entry(a.linkedActivity); c.key.Get() == "activity" && e != nil {
								caption = "推进  " + e.Title
							}
							agendaLine(caption, 12, gray, s.Regular)
						}
					})
					ui.Show(func() bool { return size.Get().Width > 865 }, func() { agendaAction("分行整理", "list", "分行整理", func() { a.openOutline(a.input.Peek()) }) })
					agendaAction("更多新建操作", "more", "", func() { c.extras.Set(!c.extras.Peek()) })
				})
				ui.DynamicOn(c.key.Get, func(k string) {
					switch k {
					case "track":
						agendaRow(func() {
							agendaLine("主线分组", 12, gray, s.Regular)
							for _, group := range groups {
								planChoice(groupNames[group], groupNames[group], func() bool { return a.group.Get() == group }, func() { a.group.Set(group) })
							}
						})
					case "event", "collection":
						agendaLine(captureTypes[captureTypeIndex(k)].hint, 12, gray, s.Regular)
					}
				})
				ui.Show(c.extras.Get, func() {
					agendaRow(func() {
						if a.input.Peek() != "" {
							agendaLine("先保存这一行，再打开其他工具。", 13, gray, s.Regular)
							return
						}
						for _, opt := range []struct {
							label, icon string
							run         func()
						}{
							{"写手记", "notebook-pen", func() { a.open("week") }},
							{"整理成稿", "files", func() { a.openManuscript(a.field.Tray) }},
							{"实体模板", "files", func() { a.openTemplates("") }},
							{"书桌", "book-open", func() { a.openDesk(nil) }},
							{"归档与恢复", "inbox", a.openSync},
						} {
							agendaAction(opt.label, opt.icon, opt.label, func() {
								if a.input.Peek() == "" {
									opt.run()
								}
							})
						}
					})
				})
				ui.DynamicOn(a.formError.Get, func(err string) {
					if err != "" {
						agendaSub(err)
					}
				})
			})
		})
		ui.Box().Style(s.Width(s.Fill), agendaVertical()).KeepFocus().OnClick(a.cancelModal)
	})
}

func (a *state) beginCollection(title string) {
	if len(a.work.picked) > 0 {
		a.composeSelection()
	} else {
		a.collectionForm("")
	}
	if title != "" {
		a.collectionEdit.origin = "快速新建"
		a.input.Set(title)
		a.touch()
	}
}
