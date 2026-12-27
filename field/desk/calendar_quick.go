package main

import (
	"cmp"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *state) openCalendarQuick() {
	if m := a.agenda; m != nil {
		m.panel.Set("quick")
	}
}

func (p quickPlan) when() string {
	date := p.start.Format("2006.01.02") + "  周" + agendaWeekday(p.start)
	if p.allDay {
		if !p.end.IsZero() && p.end.After(p.start.AddDate(0, 0, 1)) {
			date += " – " + p.end.AddDate(0, 0, -1).Format("2006.01.02")
		}
		return date + "   全天"
	}
	date += "   " + p.start.Format("15:04")
	if !p.end.IsZero() {
		date += " – "
		if !p.end.Before(quickMidnight(p.start).AddDate(0, 0, 2)) {
			date += p.end.Format("2006.01.02") + " "
		} else if day(p.end) != day(p.start) {
			date += "次日 "
		}
		date += p.end.Format("15:04")
	}
	return date
}
func (p quickPlan) extra() string {
	var bits []string
	if !p.allDay && !p.end.IsZero() {
		minutes := int(p.end.Sub(p.start) / time.Minute)
		if minutes >= 60 && minutes%60 == 0 {
			bits = append(bits, fmt.Sprintf("%d 小时", minutes/60))
		} else {
			bits = append(bits, fmt.Sprintf("%d 分钟", minutes))
		}
	}
	if p.frequency != "" {
		repeat := map[string]string{"daily": "每天", "weekly": "每周", "monthly": "每月", "yearly": "每年"}[p.frequency]
		if p.frequency == "weekly" {
			var weekdays []string
			for i, wd := range []rune("一二三四五六日") {
				if p.weekdays&(1<<((i+1)%7)) != 0 {
					weekdays = append(weekdays, string(wd))
				}
			}
			repeat += strings.Join(weekdays, "、")
		}
		bits = append(bits, repeat)
	}
	if p.reminder != "" {
		bits = append(bits, "提前 "+p.reminder+" 分钟提醒")
	}
	return strings.Join(bits, "  ·  ")
}

// Check only the first occurrence's starting day. Use the same half-open
// overlap rule as the calendar and expand recurrences at the requested
// date, even if the user is looking several months away.
func (a *state) quickConflict(p quickPlan) string {
	if p.allDay {
		return ""
	}
	date := parseDay(day(p.start))
	end := date.AddDate(0, 0, 1)
	current := agendaRecordsBetween(&a.field, date, end)
	hit := scheduleHit{scheduleSpan: scheduleSpan{start: p.start, end: p.end}}
	var items []string
	hit.segments(Entry{}, date, end, func(candidate agendaItem) {
		for _, existing := range current.days[date] {
			if candidate.overlaps(existing) {
				items = append(items, existing.title(&a.field))
			}
		}
	})
	if len(items) == 0 {
		return ""
	}
	if len(items) == 1 {
		return "开始当天与「" + items[0] + "」时间重叠"
	}
	return fmt.Sprintf("开始当天与「%s」等 %d 项日程重叠", items[0], len(items))
}

// There is no event insertion here. The regular editor remains responsible
// for validation, draft safety, conflict handling and an explicit save.
func (a *state) editQuick(p quickPlan) error {
	m := a.agenda
	start, end := scheduleClockText(scheduleStamp(p.start, p.allDay)), scheduleClockText(scheduleStamp(p.end, p.allDay))
	if _, err := parseSchedule(start, end, ""); err != nil {
		return err
	}
	d := newScheduleEditor(&a.field, scheduleCreate, agendaItem{}, start)
	d.title.Set(p.title)
	d.end.Set(end)
	d.frequency.Set(p.frequency)
	d.weekdays.Set(p.weekdays)
	d.remind.Set(p.reminder)
	if p.title != "" {
		if _, _, err := scheduleValues(ui.Untrack(d.read), nil); err != nil {
			return err
		}
	}
	m.choose(parseDay(day(p.start)))
	if !p.allDay {
		m.minute = p.start.Hour()*60 + p.start.Minute()
	}
	a.openSchedule(d)
	return nil
}

func (a *state) calendarQuick() {
	m := a.agenda
	text := ui.NewSignal(m.quickSeed)
	m.quickSeed = ""
	// A collection belongs only to this capture. Keep it with the input
	// until that exact phrase is accepted. Switching tools or escaping
	// before Enter must not collect the next unrelated event.
	captureIn := m.createIn
	if captureIn != "" {
		m.createIn = ""
		if a.work.createIn == captureIn {
			a.work.createIn = ""
		}
	}
	choice := ui.NewSignal(-1)
	warning := ui.NewSignal("")
	var field *ui.TextInputElement
	parse := func() quickPreview { return parseCalendarQuick(text.Peek(), m.today, m.date) }
	selected := func(p quickPreview, index int) int {
		if !p.requireChoice && len(p.choices) == 1 {
			return 0
		}
		if index >= 0 && index < len(p.choices) {
			return index
		}
		return -1
	}
	use := func() {
		if field.Composing() {
			return
		}
		p := parse()
		i := selected(p, choice.Peek())
		if i < 0 {
			warning.Set(cmp.Or(p.issue, "请先选中一个时间"))
			return
		}
		m.createIn = captureIn
		if err := a.editQuick(p.choices[i]); err != nil {
			m.createIn = ""
			warning.Set(err.Error())
		}
	}

	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4), s.Background(page), s.Padding(8, 14)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			settingsIcon("square-pen", 17, deep)
			field = ui.TextInputBase(text).Placeholder("明天 10:00 开会").OnSubmit(use).OnChange(func() {
				warning.Set("")
				choice.Set(-1)
			}).OnTextKey(func(k ui.TextKey) bool {
				if k.Mods != 0 || k.Key != ui.KeyUp && k.Key != ui.KeyDown {
					return false
				}
				p := parse()
				n := len(p.choices)
				if n == 0 || !p.requireChoice {
					return false
				}
				i := choice.Peek()
				if k.Key == ui.KeyDown {
					i = (i + 1) % n
				} else if i <= 0 {
					i = n - 1
				} else {
					i--
				}
				choice.Set(i)
				warning.Set("")
				return true
			})

			field.Label("日程语句").Style(agendaGrow(), s.Height(38), s.TextColor(ink), s.Padding(7, 5), s.BorderWidth(0), s.Background(page), s.FontSize(16)).Focus()
			if text.Peek() != "" {
				n := utf8.RuneCountInString(text.Peek())
				field.SetTextSelection(n, n)
			}
			ui.Show(func() bool { return text.Get() != "" }, func() {
				agendaAction("清空语句", "rotate-ccw", "", func() { text.Set(""); choice.Set(-1); warning.Set(""); field.Focus() })
				agendaPrimary("进入日程编辑器", "arrow-right", "", use).Disabled(func() bool {
					p := parseCalendarQuick(text.Get(), m.today, m.date)
					return selected(p, choice.Get()) < 0
				})
			})
			agendaAction("收起快速录入", "x", "", func() { m.panel.Set("") })
		})
		ui.Dynamic(func() {
			m.version.Get()
			raw := text.Get()
			if strings.TrimSpace(raw) == "" {
				size := ui.Current().Size().Get().Width
				samples := []string{"明天 10:00 开会", "12月30日 全天", "下周三下午三点到五点 换书", "每周五 19:00 读书会 提前15分钟提醒"}
				if size < 540 {
					samples = samples[:2]
				} else if size < 840 {
					samples = samples[:3]
				}
				agendaRow(func() {
					for _, sample := range samples {
						agendaAction(sample, "arrow-up-right", sample, func() {
							text.Set(sample)
							choice.Set(-1)
							warning.Set("")
							field.Focus()
							end := utf8.RuneCountInString(sample)
							field.SetTextSelection(end, end)
						})
					}
				})
				return
			}
			p := parseCalendarQuick(raw, m.today, m.date)
			if p.issue != "" {
				agendaSub(p.issue)
				return
			}
			idx := selected(p, choice.Get())
			wider := ui.Current().Size().Get().Width >= 785
			agendaRow(func() {
				for i, option := range p.choices {
					active := func() bool { return selected(p, choice.Get()) == i }
					ui.ButtonBase().Label("选择 "+option.when()).KeepFocus().Role(ui.RoleRadio).Checked(active).
						OnClick(func() { choice.Set(i); warning.Set(""); field.Focus() }).
						Style(s.MaxWidth(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Padding(6, 8), s.Gap(7), s.Radius(7), s.Cursor(s.CursorPointer),
							s.Hover(s.Background(white)), s.Checked(s.Background(whiteTint(violet, .15)))).
						Children(func() {
							ui.DynamicOn(active, func(on bool) {
								if on {
									settingsIcon("circle-check", 15, deep)
								} else {
									settingsIcon("circle", 15, gray)
								}
							})
							ui.Text(option.when()).Style(s.MinWidth(0), s.TextColor(ink), s.FontSize(13), s.LineHeight(1.4))
						})
				}
				if idx >= 0 {
					if extra := p.choices[idx].extra(); extra != "" {
						agendaLine(extra, 13, gray, s.Medium)
					}
				} else {
					agendaLine("↑ ↓ 选择时间", 12, gray, s.Regular)
				}
				if wider {
					settingsSpacer()
					agendaLine("↵  继续编辑", 12, gray, s.Medium)
				}
			})
			info := append([]string{}, p.tips...)
			if idx >= 0 {
				if conflict := a.quickConflict(p.choices[idx]); conflict != "" {
					info = append(info, conflict)
				}
			}
			if msg := warning.Get(); msg != "" {
				info = append(info, msg)
			}
			if len(info) > 0 {
				ui.Text(strings.Join(info, "  ·  ")).Style(s.Width(s.Fill), s.TextColor(colors["orange"]), s.FontSize(12.5), s.LineHeight(1.4), s.NoShrink(true))
			}
		})
	})
	settingsRule()
}
