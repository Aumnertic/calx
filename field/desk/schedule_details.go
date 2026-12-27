package main

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A time drawn on the rail already answers "when". Only the name is
// required. Expand optional details in the same document, retaining
// the input buffers and scroll position when the section closes.
func (a *state) appointmentOptions(d *scheduleEditor) {
	opened := ui.NewSignal("")
	toggle := func(key string) {
		if opened.Peek() == key {
			opened.Set("")
		} else {
			opened.Set(key)
		}
	}
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.NoShrink(true), s.Gap(8)).Children(func() {
		if d.scope != scheduleOne {
			ui.Dynamic(func() {
				label := "提醒"
				raw := strings.TrimSpace(d.remind.Get())
				switch raw {
				case "0":
					label = "开始时提醒"
				case "":
				default:
					if n, err := strconv.Atoi(raw); err == nil && n > 0 {
						label = "提前 " + freeDuration(n)
					} else {
						label = shortAgendaText(raw, 14) + " 分钟"
					}
				}
				el := agendaAction("编辑日程提醒", "bell", label, func() { toggle("alarm") })
				if opened.Get() == "alarm" || raw != "" {
					el.Style(s.Background(insetColor))
				}
			})
			ui.Dynamic(func() {
				label := strings.TrimSpace(d.location.Get())
				text := "地点"
				if label != "" {
					text = shortAgendaText(label, 20)
				}
				el := agendaAction("编辑地点", "pin", text, func() { toggle("place") })
				if opened.Get() == "place" || label != "" {
					el.Style(s.Background(insetColor))
				}
			})
		}
		ui.DynamicOn(opened.Get, func(v string) {
			label := "写备注"
			if v == "note" {
				label = "收起备注"
			}
			agendaAction("编辑备注", "square-pen", label, func() { toggle("note") })
		})
	})
	ui.DynamicOn(opened.Get, func(current string) {
		switch current {
		case "alarm":
			ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.NoShrink(true), a.writingMotion()).Children(func() {
				agendaRow(func() {
					for _, t := range []struct{ name, value string }{{"不提醒", ""}, {"开始时", "0"}, {"提前 10 分钟", "10"}, {"提前半小时", "30"}, {"提前 1 小时", "60"}, {"提前一天", "1440"}} {
						planChoice("日程提醒 · "+t.name, t.name, func() bool { return d.remind.Get() == t.value }, func() { d.remind.Set(t.value) })
					}
				})
				ui.TextInputBase(d.remind).Placeholder("也可按分钟输入多次提醒，例如 30, 10, 0").Label("提前提醒（分钟）").Style(collectionRuleInput())
				agendaSub("仅在 calx 窗口运行时提醒。全天从零点计算，留空关闭。")
			})
		case "place":
			field := ui.TextInputBase(d.location).Placeholder("地点或会议地址")
			field.Label("地点").Style(collectionRuleInput())
			field.Focus()
			frequent := a.field.recentVenues(d.original.ID)
			if len(frequent) > 0 {
				agendaRow(func() {
					for _, place := range frequent {
						agendaAction("选用地点 "+place, "", shortAgendaText(place, 19), func() { d.location.Set(place) })
					}
				})
			}
		case "note":
			input := ui.TextArea(d.note).Placeholder("准备什么，带上什么，回来再看什么…")
			input.Label("备注").Style(s.Width(s.Fill), s.Height(156), s.NoShrink(true), s.Padding(5, 4), s.FontSize(16), s.LineHeight(1.7), s.Background(paper), s.TextColor(body), s.BorderWidth(0))
			input.Focus()
		}
	})
	ui.Dynamic(func() {
		if opened.Get() == "note" || d.note.Get() == "" {
			return
		}
		ui.ButtonBase().Label("展开已有备注").OnClick(func() { toggle("note") }).
			Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(6), s.Justify(s.Start), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer)).Children(func() {
			ui.Text(d.note.Peek()).Style(s.Width(s.Fill), s.TextColor(body), s.LineHeight(1.55), s.MaxLines(5), s.FontSize(15))
		})
	})
}
func (f *Field) recentVenues(self string) []string {
	var result []string
	seen := map[string]bool{}
	// Most recent local additions first, retaining the user's exact spelling.
	for i := len(f.Board.Entries) - 1; i >= 0 && len(result) < 5; i-- {
		e := f.Board.Entries[i]
		if e.ID == self || e.Kind != "event" || f.Bin[e.ID] != "" || !f.calendarVisible(e.ID) {
			continue
		}
		name := strings.TrimSpace(f.Schedules[e.ID].Location)
		if name == "" || seen[name] || strings.ContainsAny(name, "\n\r") {
			continue
		}
		seen[name] = true
		result = append(result, name)
	}
	return result
}

func (a *state) appointmentDurations(d *scheduleEditor) {
	agendaRow(func() {
		scheduleToggle("全天", d.allDay.Get, d.toggleDay)
		ui.Show(func() bool { return !d.allDay.Get() }, func() {
			for _, duration := range []int{30, 60, 120, 180, 210, 240} {
				label := freeDuration(duration)
				if duration == 210 {
					label = "3.5 小时"
				}
				planChoice("时长 "+label, label, func() bool {
					span, err := d.readClock().span()
					return err == nil && !span.end.IsZero() && span.end.Sub(span.start).Minutes() == float64(duration)
				}, func() { d.duration(duration) })
			}
		})
	})
}

func (a *state) inlineDateNote(d *scheduleEditor) {
	ui.Dynamic(func() {
		clock := d.readClock()
		if clock.allDay {
			if span, err := clock.span(); err == nil && !span.end.IsZero() {
				agendaLine(fmt.Sprintf("共 %d 天，最后一天是 %s", civilDays(span.start, span.end), span.end.AddDate(0, 0, -1).Format("1 月 2 日")), 12, todayInk, s.Medium)
			} else {
				agendaLine("只占一天可留空结束日期，结束当天不计入。", 12, gray, s.Regular)
			}
		} else if clock.end == "" {
			agendaLine("目前只记开始时刻。选择时长可留出一整段时间。", 12, gray, s.Regular)
		}
	})
}
