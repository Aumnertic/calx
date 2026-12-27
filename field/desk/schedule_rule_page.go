package main

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (d *scheduleEditor) repeatFields() {
	agendaRow(func() {
		agendaLine("重复", 13, gray, s.Medium)
		for _, f := range scheduleFrequencies {
			agendaAction("重复 · "+f.label, "", f.label, func() { d.frequency.Set(f.key) }).
				Style(s.Dynamic(func() s.Attr {
					if d.frequency.Get() == f.key {
						return s.Background(whiteTint(violet, .21))
					}
					return s.Background(paper)
				}))
		}
		agendaAction("重复 · 工作日", "", "工作日", d.workdays)
	})
	ui.DynamicOn(d.frequency.Get, func(freq string) {
		if freq == "" {
			return
		}
		unit := ""
		for _, f := range scheduleFrequencies {
			if f.key == freq {
				unit = f.unit
			}
		}
		agendaRow(func() {
			agendaLine("每", 13, body, s.Regular)
			d.stepInterval(-1)
			ui.TextInputBase(d.interval).Label("重复间隔").Style(repeatInline(38))
			d.stepInterval(1)
			agendaLine(unit, 13, body, s.Regular)
			writingRule(true)
			agendaLine("共", 13, body, s.Regular)
			ui.TextInputBase(d.count).Placeholder("不限").OnChange(func() {
				if d.count.Peek() != "" {
					d.until.Set("")
				}
			}).Label("重复次数").Style(repeatInline(58))
			agendaLine("次", 13, body, s.Regular)
			agendaLine("或到", 13, gray, s.Regular)
			ui.TextInputBase(d.until).Placeholder("YYYY-MM-DD").OnChange(func() {
				if d.until.Peek() != "" {
					d.count.Set("")
				}
			}).Label("重复至").Style(repeatInline(118))
		})
		if freq == "weekly" {
			d.repeatWeekdays()
		}
		if freq == "monthly" {
			d.monthlyFields()
		}
		agendaRow(func() {
			for _, n := range []int{0, 4, 8, 12} {
				label := fmt.Sprintf("%d 次", n)
				value := strconv.Itoa(n)
				if n == 0 {
					label = "持续"
					value = ""
				}
				templateChoice(label, func() bool { return d.count.Get() == value && d.until.Get() == "" }, func() { d.until.Set(""); d.count.Set(value) }, true)
			}
			agendaAction("按选定月末截止", "", "到月底", func() {
				if start := parseDay(d.start.Peek()); !start.IsZero() {
					end := time.Date(start.Year(), start.Month()+1, 0, 0, 0, 0, 0, start.Location())
					d.until.Set(day(end))
					d.count.Set("")
				}
			})
		})
		d.repeatPreview()
	})
}

func repeatInline(width float32) s.Attr {
	return s.Of(s.Width(s.Px(width)), s.Height(30), s.FontSize(13), s.TextColor(ink), s.Padding(5, 6), s.Background(page), s.Radius(6))
}

func (d *scheduleEditor) stepInterval(step int) {
	title, icon := "增加重复间隔", "plus"
	if step < 0 {
		title, icon = "减少重复间隔", "minus"
	}
	agendaAction(title, icon, "", func() {
		current, _ := strconv.Atoi(strings.TrimSpace(d.interval.Peek()))
		d.interval.Set(strconv.Itoa(min(999, max(1, current+step))))
	})
}

func (d *scheduleEditor) repeatWeekdays() {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(5), s.MaxWidth(412)).Children(func() {
		for i := range 7 {
			wd := time.Weekday((i + 1) % 7)
			bit := uint8(1 << wd)
			name := "周" + string([]rune("日一二三四五六")[wd])
			on := func() bool {
				return d.weekdays.Get()&bit != 0 || parseDay(d.start.Get()).Weekday() == wd
			}
			ui.ButtonBase().Label(name).Role(ui.RoleCheckBox).Checked(on).KeepFocus().Tooltip("从"+name+"开始，选其他星期可增加日期").
				OnClick(func() {
					mask := d.weekdays.Peek()
					anchor := uint8(1 << parseDay(d.start.Peek()).Weekday())
					// The first date must stay in the set. Add it explicitly
					// when another day is picked in a previously implicit rule.
					if bit == anchor {
						mask = anchor
					} else {
						mask = (mask ^ bit) | anchor
					}
					d.weekdays.Set(mask)
				}).
				Style(agendaGrow(), s.Height(31), s.Radius(8), s.Cursor(s.CursorPointer), s.Background(page), s.Checked(s.Background(whiteTint(violet, .23))), s.Hover(s.Background(white))).
				Children(func() { agendaLine(name, 13, body, s.Medium) })
		}
	})
}

func (d *scheduleEditor) exceptionFields() {
	ui.Show(func() bool { return d.frequency.Get() != "" }, func() {
		bulk := ui.NewSignal(false)
		agendaRow(func() {
			agendaAction("批量跳过日期", "calendar-range", "批量跳过", func() { bulk.Set(!bulk.Peek()) })
		})
		ui.Show(bulk.Get, d.skipDates)
	})
	ui.DynamicOn(d.revision.Get, func(int) {
		if len(d.exceptions) == 0 {
			return
		}
		agendaLine("单次调整", 13, gray, s.Medium)
		if len(d.exceptions) > 1 {
			confirm := ui.NewSignal(false)
			ui.DynamicOn(confirm.Get, func(ready bool) {
				if !ready {
					agendaAction("恢复全部例外", "rotate-ccw", "全部恢复", func() { confirm.Set(true) })
					return
				}
				agendaSub("移除全部跳过和单次修改。保存系列后生效。")
				agendaRow(func() {
					agendaAction("保留单次调整", "", "取消", func() { confirm.Set(false) })
					agendaPrimary("确认全部恢复", "check", "确认全部恢复", func() { d.exceptions = nil; d.revision.Set(d.revision.Peek() + 1) })
				})
			})
		}
		for _, key := range slices.Sorted(maps.Keys(d.exceptions)) {
			x := d.exceptions[key]
			label := "已跳过"
			if !x.Canceled {
				label = "改至 " + scheduleClockText(x.At)
			}
			agendaRow(func() {
				agendaLine(key+"  ·  "+label, 13, body, s.Regular).Style(agendaGrow())
				agendaAction("恢复 "+key, "rotate-ccw", "恢复", func() { delete(d.exceptions, key); d.revision.Set(d.revision.Peek() + 1) })
			})
		}
	})
}

func scheduleSummary(s Schedule) string {
	if s.Rule.Frequency == "" {
		return "单次"
	}
	freq := ""
	for _, f := range scheduleFrequencies {
		if s.Rule.Frequency == f.key {
			freq = f.unit
		}
	}
	text := fmt.Sprintf("每 %d %s", max(1, s.Rule.Interval), freq)
	if s.Rule.Monthly != "" {
		text += "  ·  " + monthlyLabel(s.Rule.Monthly, time.Time{})
	}
	if len(s.Rule.Weekdays) > 0 {
		text += "  · "
		for _, w := range s.Rule.Weekdays {
			text += " " + [...]string{"日", "一", "二", "三", "四", "五", "六"}[w]
		}
	}
	if s.Rule.Count > 0 {
		text += fmt.Sprintf("  ·  共 %d 次", s.Rule.Count)
	}
	if s.Rule.Until != "" {
		text += "  ·  至 " + s.Rule.Until
	}
	return text
}

func monthlyLabel(rule string, start time.Time) string {
	switch rule {
	case monthLast:
		return "月末最后一天"
	case monthLastWorkday:
		return "最后一个工作日"
	case monthNth:
		if start.IsZero() {
			return "按星期序号"
		}
		return fmt.Sprintf("第 %d 个周%s", (start.Day()-1)/7+1, agendaWeekday(start))
	case monthLastWeekday:
		if start.IsZero() {
			return "当月最后一个同星期日"
		}
		return "最后一个周" + agendaWeekday(start)
	default:
		if start.IsZero() {
			return "按日期"
		}
		return fmt.Sprintf("每月 %d 日", start.Day())
	}
}

func (d *scheduleEditor) moveAnchor(rule string, workdays bool) {
	v, err := parseSchedule(d.start.Peek(), d.end.Peek(), strings.TrimSpace(d.zone.Peek()))
	if err != nil {
		return
	}
	anchor := civilDay(v.start)
	next := anchor
	if workdays {
		if isoDay(anchor.Weekday()) >= 5 {
			next = anchor.AddDate(0, 0, 7-isoDay(anchor.Weekday()))
		}
	} else {
		r := ScheduleRule{Monthly: rule}
		first := anchor.AddDate(0, 0, 1-anchor.Day())
		next = r.monthCandidate(first, anchor)
		if next.Before(anchor) {
			next = r.monthCandidate(first.AddDate(0, 1, 0), anchor)
		}
	}
	if next.Equal(anchor) {
		return
	}
	shift := v.start.AddDate(0, 0, civilDays(anchor, next))
	if shift.Hour() != v.start.Hour() || shift.Minute() != v.start.Minute() {
		return
	}
	changed := v.starting(shift)
	d.start.Set(scheduleClockText(scheduleStamp(changed.start, v.allDay)))
	d.end.Set(scheduleClockText(scheduleStamp(changed.end, v.allDay)))
}

func (d *scheduleEditor) workdays() {
	d.moveAnchor("", true)
	d.interval.Set("1")
	d.weekdays.Set(0b0111110)
	d.frequency.Set("weekly")
}

func (d *scheduleEditor) monthlyFields() {
	ui.DynamicOn(d.start.Get, func(raw string) {
		start := parseDay(raw)
		agendaSub("选月末规则会把开始日和结束日移到第一次匹配的位置。工作日按周一至周五计算。")
		agendaRow(func() {
			for _, key := range []string{"", monthNth, monthLast, monthLastWeekday, monthLastWorkday} {
				label := monthlyLabel(key, start)
				agendaAction("每月规则 · "+label, "", label, func() {
					d.moveAnchor(key, false)
					d.monthly.Set(key)
				}).Style(s.Dynamic(func() s.Attr {
					if d.monthly.Get() == key {
						return s.Background(whiteTint(violet, .2))
					}
					return s.Background(page)
				}))
			}
		})
	})
}

const repeatStripSize = 7

func (d *scheduleEditor) toggleSkips(dates []time.Time) {
	if len(dates) == 0 {
		return
	}
	if d.exceptions == nil {
		d.exceptions = map[string]ScheduleException{}
	}
	for _, date := range dates {
		k := day(date)
		old, ok := d.exceptions[k]
		if ok && !old.Canceled {
			continue
		}
		if ok {
			delete(d.exceptions, k)
		} else {
			d.exceptions[k] = ScheduleException{Canceled: true}
		}
	}
	d.revision.Set(d.revision.Peek() + 1)
}

func repeatDates(input scheduleInput, page int) ([]time.Time, bool, error) {
	if strings.TrimSpace(input.title) == "" {
		input.title = "日程"
	}
	e, spec, err := scheduleValues(input, nil)
	if err != nil {
		return nil, false, err
	}
	span, err := parseSchedule(e.At, spec.End, spec.Zone)
	if err != nil {
		return nil, false, err
	}
	var dates []time.Time
	spec.Rule.walk(span.start, span.start, time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC), func(t time.Time, n int) bool {
		if n > page*repeatStripSize {
			dates = append(dates, t)
		}
		return len(dates) <= repeatStripSize
	})
	return dates[:min(len(dates), repeatStripSize)], len(dates) > repeatStripSize, nil
}

// A short strip of actual occurrences doubles as the exception editor.
// Dragging toggles a run of dates. Detached edits stay protected and
// still need their explicit Restore action in the exception list.
func (d *scheduleEditor) repeatPreview() {
	type signature struct {
		start, end, zone, frequency, interval, count, until, monthly string
		days                                                         uint8
	}
	ui.DynamicOn(func() signature {
		return signature{d.start.Get(), d.end.Get(), d.zone.Get(), d.frequency.Get(), d.interval.Get(), d.count.Get(), d.until.Get(), d.monthly.Get(), d.weekdays.Get()}
	}, func(_ signature) {
		page := ui.NewSignal(0)
		ui.Dynamic(func() {
			n := page.Get()
			d.revision.Get()
			dates, more, err := repeatDates(ui.Untrack(d.read), n)
			if err != nil {
				zoneNotice(err.Error())
				return
			}
			if len(dates) == 0 {
				return
			}
			agendaRow(func() {
				agendaLine(fmt.Sprintf("%d 年  ·  第 %d 至 %d 次", dates[0].Year(), n*repeatStripSize+1, n*repeatStripSize+len(dates)), 12.5, gray, s.Medium)
				settingsSpacer()
				agendaAction("更早的重复日期", "left", "", func() { page.Set(n - 1) }).Disabled(n == 0)
				agendaAction("更晚的重复日期", "right", "", func() { page.Set(n + 1) }).Disabled(!more)
			})
			d.drawRepeatDates(dates)
			agendaSub("点击或拖过日期，跳过或恢复这些安排。已改期的记录不会被覆盖。")
		})
	})
}

func (d *scheduleEditor) drawRepeatDates(dates []time.Time) {
	selected := ui.NewSignal([2]int{-1, -1})
	buttons := make([]ui.Element, len(dates))
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(3), s.MaxWidth(642)).Children(func() {
		for i, date := range dates {
			key := day(date)
			x, exists := d.exceptions[key]
			edited := exists && !x.Canceled
			verb, note := "跳过预览日期 ", "周"+agendaWeekday(date)
			tone := body
			if x.Canceled {
				verb, note, tone = "恢复预览日期 ", "跳过", calendarQuietText()
			}
			if edited {
				verb, note, tone = "改期预览日期 ", "改期", deep
			}
			label := date.Format("1/2")
			if date.Year() != dates[0].Year() {
				note = date.Format("2006")
			}
			var dragged bool
			btn := ui.ButtonBase().Label(verb+key).KeepFocus().Tooltip(key+"  "+note).
				Style(agendaGrow(), s.Height(52), s.Radius(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(white)), s.Dynamic(func() s.Attr {
					v := selected.Get()
					if v[0] >= 0 && v[0] <= i && i <= v[1] {
						return s.Background(whiteTint(violet, .32))
					}
					if x.Canceled {
						return s.Of(s.BorderColor(border), s.BorderWidth(1), s.Background(paper))
					}
					return s.Background(page)
				})).
				OnClick(func() {
					if !dragged && !edited {
						d.toggleSkips(dates[i : i+1])
					}
					dragged = false
				})
			buttons[i] = btn
			btn.OnPointer(func(ev ui.PointerEvent) {
				if ev.Button != 0 {
					return
				}
				switch ev.Kind {
				case ui.PointerPress:
					dragged = false
					selected.Set([2]int{i, i})
				case ui.PointerMove, ui.PointerRelease:
					if selected.Peek()[0] < 0 {
						return
					}
					for j, other := range buttons {
						if !other.Valid() || !inside(other.Bounds(), Pt{ev.Window.X, ev.Window.Y}) {
							continue
						}
						if i != j {
							dragged = true
						}
						selected.Set([2]int{min(i, j), max(i, j)})
						break
					}
					if ev.Kind == ui.PointerRelease {
						rangeAt := selected.Peek()
						selected.Set([2]int{-1, -1})
						if dragged {
							d.toggleSkips(dates[rangeAt[0] : rangeAt[1]+1])
						}
					}
				case ui.PointerCancel:
					selected.Set([2]int{-1, -1})
					dragged = false
				}
			})
			btn.Children(func() {
				ui.Column().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					agendaLine(label, 13, tone, s.Medium)
					agendaLine(note, 11, gray, s.Regular)
				})
			})
		}
		for n := len(dates); n < repeatStripSize; n++ {
			ui.Box().Style(agendaGrow())
		}
	})
}

func (d *scheduleEditor) skipDates() {
	raw := ui.NewSignal("")
	errorText := ui.NewSignal("")
	add := func() {
		in := ui.Untrack(d.read)
		if in.title == "" {
			in.title = "日程"
		}
		e, spec, err := scheduleValues(in, d.exceptions)
		if err != nil {
			errorText.Set(err.Error())
			return
		}
		v, err := parseSchedule(e.At, spec.End, spec.Zone)
		if err != nil {
			errorText.Set(err.Error())
			return
		}
		keys := strings.FieldsFunc(raw.Peek(), func(r rune) bool { return strings.ContainsRune(" ,，、\n\t", r) })
		if len(keys) == 0 {
			errorText.Set("请填写至少一个日期。")
			return
		}
		for _, k := range keys {
			date, err := time.Parse(dateFormat, k)
			if err != nil || spec.Rule.ordinal(v.start, date) == 0 {
				errorText.Set(k + " 不属于当前系列")
				return
			}
			if old, exists := d.exceptions[k]; exists && !old.Canceled {
				errorText.Set(k + " 已有单次修改，请先恢复后再跳过")
				return
			}
		}
		if d.exceptions == nil {
			d.exceptions = map[string]ScheduleException{}
		}
		for _, k := range keys {
			d.exceptions[k] = ScheduleException{Canceled: true}
		}
		errorText.Set("")
		raw.Set("")
		d.revision.Set(d.revision.Peek() + 1)
	}
	agendaLine("跳过指定日期", 13, gray, s.Medium)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
		ui.TextInput(raw).Placeholder("YYYY-MM-DD，多天用逗号隔开").OnSubmit(add).Label("跳过日期").Style(textField(), agendaGrow())
		agendaAction("添加跳过日期", "plus", "添加", add)
	})
	ui.Show(func() bool { return errorText.Get() != "" }, func() {
		ui.Text(errorText).Style(s.TextColor(colors["orange"]), s.Width(s.Fill), s.FontSize(13), s.LineHeight(1.5))
	})
}
