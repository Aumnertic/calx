package main

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var scheduleFrequencies = []struct{ key, label, unit string }{
	{"", "不重复", ""}, {"daily", "每天", "天"}, {"weekly", "每周", "周"}, {"monthly", "每月", "个月"}, {"yearly", "每年", "年"},
}

func scheduleField(label string, value *ui.Signal[string], hint string) *ui.TextInputElement {
	agendaLine(label, 12.5, gray, s.Medium)
	input := ui.TextInput(value).Placeholder(hint)
	input.Label(label).Style(textField(), s.NoShrink(true))
	return input
}

func scheduleToggle(label string, on func() bool, run func()) {
	ui.ButtonBase().Role(ui.RoleCheckBox).Label(label).Checked(on).KeepFocus().OnClick(run).
		Style(s.Gap(6), s.Height(30), s.Padding(0, 7), s.Radius(7), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).
		Children(func() {
			ui.DynamicOn(on, func(active bool) {
				if active {
					settingsIcon("square-check", 15, deep)
				} else {
					settingsIcon("square", 15, gray)
				}
			})
			agendaLine(label, 13, body, s.Medium)
		})
}

func (a *state) schedulePage() {
	if a.agenda == nil || a.agenda.editor == nil {
		return
	}
	d := a.agenda.editor
	mode := [...]string{"新建日程", "编辑日程", "仅修改这一次", "修改此次及以后"}[d.scope]
	size := ui.Current().Size()
	ui.Watch(d.read, func(in, prev scheduleInput) {
		a.dirty = in != d.initial
		if in != prev {
			d.warning.Set("")
			a.formError.Set("")
		}
	})
	for _, mod := range []ui.Modifiers{ui.Super, ui.Ctrl} {
		ui.Shortcut(mod, ui.KeyS, a.saveSchedule)
	}
	ui.Row().Role(ui.RoleDialog).Label(mode).Style(agendaFill(), s.Background(paper), s.Justify(s.Center)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.MaxWidth(1290), s.Justify(s.Center)).Children(func() {
			ui.Show(func() bool { return size.Get().Width >= 965 }, func() {
				a.schedulePreviewPane(d)
				ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(edge))
			})
			motion := s.Of()
			if !a.field.Settings.ReducedMotion && !ui.Untrack(ui.Current().Preferences).ReduceMotion {
				motion = s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: panelMotion, Ease: ui.EaseOut}}), s.Enter(s.X(56), s.Opacity(.45)))
			}
			ui.Column().Style(agendaGrow(), s.MaxWidth(780), motion, s.Height(s.Fill), s.Dynamic(func() s.Attr {
				if size.Get().Width < 540 {
					return s.Padding(9, 12)
				}
				return s.Padding(24, 33)
			})).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
					ui.Show(func() bool { return size.Get().Width < 965 }, func() { agendaAction("返回日历", "arrow-left", "", a.cancelModal) })
					agendaLine(mode, 16, ink, s.Semibold).Style(agendaGrow())
					ui.DynamicOn(func() bool { return d.warning.Get() != "" }, func(warn bool) {
						label := "保存日程"
						if warn {
							label = "仍然保存"
						}
						agendaAction(label, "save", label, a.saveSchedule).Style(s.Background(paper.Mix(todayInk, .18)), s.Hover(s.Background(paper.Mix(todayInk, .25))), s.Padding(0, 12))
					})
				})
				ui.Dynamic(func() {
					if msg := a.formError.Get(); msg != "" {
						ui.Text(msg).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(colors["orange"]), s.LineHeight(1.5), s.Padding(9, 2), s.NoShrink(true))
					} else if warn := d.warning.Get(); warn != "" {
						ui.Text(warn+"。请调整时间或确认仍然保存。").Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(colors["orange"]), s.LineHeight(1.5), s.Padding(9, 2), s.NoShrink(true))
					}
				})
				ui.ScrollView().Style(s.Width(s.Fill), agendaVertical(), s.Padding(20, 2, 40, 2), s.Gap(11)).Children(func() {
					field := ui.TextInput(d.title).Placeholder("这段时间做什么？")
					field.OnSubmit(func() {
						if field.Composing() || d.warning.Peek() != "" {
							return
						}
						a.saveSchedule()
					})
					field.Label("标题").Style(s.FontSize(26), s.FontWeight(s.Semibold), s.Width(s.Fill), s.NoShrink(true), s.Background(paper), s.TextColor(ink), s.Padding(7, 0), s.BorderWidth(0))
					field.Focus()
					a.scheduleLinkControls(d)
					if d.scope != scheduleOne && len(a.field.Calendars) > 0 {
						agendaLine("所属日历", 13, gray, s.Medium)
						a.field.calendarChoices(d.owner)
						ui.Show(func() bool { return a.field.localCalendar(d.owner.Get()).Hidden }, func() { agendaSub("这个日历已隐藏。可从「管理日历」重新显示。") })
					}
					settingsRule()
					a.appointmentDurations(d)
					ui.DynamicOn(d.allDay.Get, func(all bool) {
						hint := "YYYY-MM-DD HH:mm"
						if all {
							hint = "YYYY-MM-DD"
						}
						a.scheduleEndpoints(d, hint, all)
						a.inlineDateNote(d)
						if !all {
							if d.scope != scheduleOne {
								a.scheduleZoneChoices(d)
							} else if d.zone.Peek() != "" {
								agendaSub("使用系列时区 " + d.zone.Peek())
							}
							ui.Dynamic(func() {
								v, err := parseSchedule(d.start.Get(), d.end.Get(), strings.TrimSpace(d.zone.Get()))
								if err == nil && d.zone.Get() != "" {
									text := scheduleClockText(scheduleStamp(v.start.In(time.Local), false))
									if !v.end.IsZero() {
										text += "  –  " + scheduleClockText(scheduleStamp(v.end.In(time.Local), false))
									}
									agendaSub("设备时间  ·  " + text)
								}
							})
						}
					})
					if d.scope != scheduleOne {
						settingsRule()
						d.repeatFields()
						settingsRule()
						d.exceptionFields()
					}
					a.appointmentOptions(d)
				})
			})
		})
	})
}

func (a *state) scheduleEndpoints(d *scheduleEditor, hint string, all bool) {
	size := ui.Current().Size()
	ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.NoShrink(true), s.Dynamic(func() s.Attr {
		if size.Get().Width < 560 {
			return s.Direction(s.Vertical)
		}
		return s.Direction(s.Horizontal)
	})).Children(func() {
		for _, edge := range []struct {
			title string
			v     *ui.Signal[string]
			end   bool
		}{{"开始", d.start, false}, {"结束", d.end, true}} {
			ui.Column().Style(s.Gap(5), s.NoShrink(true), s.Dynamic(func() s.Attr {
				if size.Get().Width < 560 {
					return s.Width(s.Fill)
				}
				return agendaGrow()
			})).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(2)).Children(func() {
					agendaLine(edge.title, 13, body, s.Medium)
					settingsSpacer()
					delta := 15
					unit := "15 分钟"
					if all {
						delta = 1
						unit = "1 天"
					}
					for _, dir := range []int{-1, 1} {
						icon, op := "minus", "减少"
						if dir > 0 {
							icon, op = "plus", "增加"
						}
						agendaAction(edge.title+op+unit, icon, "", func() {
							if err := d.stepClock(delta*dir, edge.end); err != nil {
								a.formError.Set(err.Error())
							} else {
								a.formError.Set("")
							}
						}).Style(s.Height(23), s.MinWidth(23), s.Padding(1))
					}
				})
				placeholder := hint
				if edge.end {
					placeholder = "可选  ·  " + hint
				}
				field := ui.TextInputBase(edge.v).Placeholder(placeholder)
				field.Label(edge.title).Style(collectionRuleInput(), s.FontSize(16), s.FontWeight(s.Medium))
			})
		}
	})
}

func (a *state) scheduleZoneChoices(d *scheduleEditor) {
	editing := ui.NewSignal(false)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
		settingsIcon("clock", 15, gray)
		agendaLine("时区", 13, gray, s.Medium)
		ui.Dynamic(func() {
			label := strings.TrimSpace(d.zone.Get())
			if label == "" {
				label = "设备本地时间"
			}
			agendaAction("更改时区", "chevron-down", label, func() { editing.Set(!editing.Peek()) })
		})
	})
	ui.Show(editing.Get, func() {
		scheduleField("时区", d.zone, "输入 IANA 名称，例如 Asia/Shanghai")
		agendaRow(func() {
			for _, z := range []struct{ label, zone string }{{"本地", ""}, {"上海", "Asia/Shanghai"}, {"纽约", "America/New_York"}, {"伦敦", "Europe/London"}, {"UTC", "UTC"}} {
				agendaAction("时区 "+z.label, "", z.label, func() { d.zone.Set(z.zone) })
			}
		})
		agendaSub("切换时区时保留上方输入的钟点。日历中的位置按设备时间换算。")
	})
}
