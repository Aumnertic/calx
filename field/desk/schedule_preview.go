package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// In the form, the dates belong to the appointment's zone. The preview
// belongs to the local calendar. Editing either representation preserves
// the duration, even if it moves the appointment into the next civil day.
type appointmentClock struct {
	start, end, zone string
	allDay           bool
}

func (d *scheduleEditor) readClock() appointmentClock {
	return appointmentClock{strings.TrimSpace(d.start.Get()), strings.TrimSpace(d.end.Get()), strings.TrimSpace(d.zone.Get()), d.allDay.Get()}
}
func (c appointmentClock) span() (scheduleSpan, error) {
	end := c.end
	if !c.allDay && len(end) == 5 && end[2] == ':' && len(c.start) >= 10 {
		end = c.start[:10] + " " + end
	}
	return parseSchedule(c.start, end, c.zone)
}
func (d *scheduleEditor) setSpan(value scheduleSpan) {
	if d.scope != scheduleOne && d.frequency.Peek() == "weekly" && d.weekdays.Peek() != 0 {
		mask := d.weekdays.Peek()
		oldDay := parseDay(d.start.Peek())
		nextDay := value.start.Weekday()
		if !oldDay.IsZero() && mask&(1<<nextDay) == 0 {
			// Moving the first meeting to an unselected weekday should
			// move its recurrence as well, leaving other weekdays intact.
			d.weekdays.Set((mask &^ (1 << oldDay.Weekday())) | (1 << nextDay))
		}
	}
	d.start.Set(scheduleClockText(scheduleStamp(value.start, value.allDay)))
	d.end.Set(scheduleClockText(scheduleStamp(value.end, value.allDay)))
}
func (d *scheduleEditor) chooseLocalDay(date time.Time, minute int) error {
	v, err := ui.Untrack(d.readClock).span()
	if err != nil {
		return err
	}
	local := v.start.In(time.Local)
	stamp := day(date)
	if !v.allDay {
		if minute < 0 {
			stamp += " " + local.Format("15:04:05.999999999")
		} else {
			stamp += " " + agendaClock(minute)
		}
	}
	t, err := scheduleParse(stamp, time.Local)
	if err != nil {
		return err
	}
	d.setSpan(v.starting(t.In(v.start.Location())))
	return nil
}
func (d *scheduleEditor) stepClock(delta int, end bool) error {
	v, err := ui.Untrack(d.readClock).span()
	if err != nil {
		return err
	}
	if !end {
		if v.allDay {
			v = v.starting(v.start.AddDate(0, 0, delta))
		} else {
			v = v.starting(v.start.Add(time.Duration(delta) * time.Minute))
		}
	} else {
		if v.end.IsZero() {
			v.end = v.start
			if v.allDay {
				v.end = v.end.AddDate(0, 0, 1)
			}
		}
		if v.allDay {
			v.end = v.end.AddDate(0, 0, delta)
		} else {
			v.end = v.end.Add(time.Duration(delta) * time.Minute)
		}
		if !v.end.After(v.start) {
			v.end = time.Time{}
		}
	}
	d.setSpan(v)
	return nil
}

func scheduleLength(span scheduleSpan) string {
	if span.allDay {
		if span.end.IsZero() {
			return "全天"
		}
		return fmt.Sprintf("%d 天", civilDays(span.start, span.end))
	}
	if span.end.IsZero() {
		return "只标开始"
	}
	duration := span.end.Sub(span.start)
	minutes := int(duration.Minutes())
	if minutes < 1 {
		return "不足 1 分钟"
	}
	if minutes < 60 {
		return fmt.Sprintf("%d 分钟", minutes)
	}
	if minutes%60 == 0 {
		return fmt.Sprintf("%d 小时", minutes/60)
	}
	return fmt.Sprintf("%d 小时 %d 分钟", minutes/60, minutes%60)
}

func (a *state) selectAppointmentDate(d *scheduleEditor, date time.Time, minute int) {
	if err := d.chooseLocalDay(date, minute); err != nil {
		a.formError.Set(err.Error())
	} else {
		a.formError.Set("")
	}
}

func (d *scheduleEditor) matchesOccurrence(it agendaItem) bool {
	if d.original.ID != it.id {
		return false
	}
	if d.scope == scheduleSeries {
		return true
	}
	if d.target.event == nil || it.event == nil {
		return it.date == d.target.date && it.minute == d.target.minute
	}
	if d.scope == scheduleFollowing {
		return it.event.original >= d.target.event.original
	}
	return it.event.original == d.target.event.original
}

type schedulePreview struct {
	span     scheduleSpan
	day      time.Time
	anchor   time.Time
	byDay    map[time.Time][]agendaItem
	current  []agendaItem
	conflict []agendaItem
	series   bool
}

type schedulePreviewKey struct {
	clock                                      appointmentClock
	frequency, monthly, interval, until, count string
	weekdays                                   uint8
	revision                                   int
}

func (d *scheduleEditor) previewKey() schedulePreviewKey {
	return schedulePreviewKey{clock: d.readClock(), frequency: d.frequency.Get(), monthly: d.monthly.Get(), interval: d.interval.Get(), until: d.until.Get(), count: d.count.Get(), weekdays: d.weekdays.Get(), revision: d.revision.Get()}
}

func (f *Field) appointmentPreview(d *scheduleEditor, span scheduleSpan) schedulePreview {
	date := parseDay(day(span.start.In(time.Local)))
	p := schedulePreview{span: span, day: date, anchor: monday(date), byDay: map[time.Time][]agendaItem{}}
	start := p.anchor
	end := start.AddDate(0, 0, 7)
	add := func(hit *scheduleHit) {
		hit.segments(Entry{}, start, end, func(it agendaItem) { p.current = append(p.current, it) })
	}
	if d.scope != scheduleOne && d.frequency.Peek() != "" {
		in := ui.Untrack(d.read)
		in.title, in.remind = "日程", ""
		if e, spec, err := scheduleValues(in, d.exceptions); err == nil {
			p.series = true
			spec.occurrences(e.At, start, end, add)
		}
	}
	if !p.series {
		add(&scheduleHit{scheduleSpan: span})
	}
	for _, it := range f.scheduleDays(start, end) {
		if d.matchesOccurrence(it) || it.done {
			continue
		}
		p.byDay[it.date] = append(p.byDay[it.date], it)
		if slices.ContainsFunc(p.current, func(proposal agendaItem) bool { return proposal.date == it.date && it.overlaps(proposal) }) {
			p.conflict = append(p.conflict, it)
		}
	}
	return p
}

func (a *state) schedulePreviewPane(d *scheduleEditor) {
	ui.Column().Style(s.Width(s.Percent(36)), s.Height(s.Fill), s.NoShrink(true), s.Padding(27, 24, 16, 20), s.Gap(20)).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(30), s.Align(s.Center), s.Gap(8)).Children(func() {
				agendaAction("返回日历", "arrow-left", "日历", a.cancelModal)
				settingsSpacer()
				agendaLine("设备当地时间", 12, gray, s.Regular)
			})
			ui.DynamicOn(d.previewKey, func(key schedulePreviewKey) {
				v, err := key.clock.span()
				if err != nil {
					agendaSub("填好起止时间后，这里会显示同一周已有的日程。")
					return
				}
				preview := a.field.appointmentPreview(d, v)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.NoShrink(true)).Children(func() {
					agendaLine(preview.day.Format("02"), 44, todayInk, s.Regular).Style(s.Font("Georgia"))
					ui.Column().Style(s.Gap(5)).Children(func() {
						agendaLine(preview.day.Format("2006 年 1 月")+"   周"+agendaWeekday(preview.day), 14, body, s.Medium)
						text := scheduleLength(v)
						if !v.allDay {
							times := v.start.In(time.Local).Format("15:04")
							if !v.end.IsZero() {
								localEnd := v.end.In(time.Local)
								layout := "15:04"
								if day(localEnd) != day(preview.day) {
									layout = "01.02 15:04"
								}
								times += " – " + localEnd.Format(layout)
							}
							text = times + "   ·   " + text
						}
						agendaLine(text, 13, gray, s.Medium)
					})
				})
				ui.ScrollView().Label("日程上下文").Style(s.Width(s.Fill), agendaVertical(), s.Gap(12)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
						agendaAction("草稿移至上周", "left", "", func() { a.selectAppointmentDate(d, preview.day.AddDate(0, 0, -7), -1) })
						agendaAction("草稿移至今天", "", "今天", func() { a.selectAppointmentDate(d, a.today, -1) })
						agendaAction("草稿移至下周", "right", "", func() { a.selectAppointmentDate(d, preview.day.AddDate(0, 0, 7), -1) })
						settingsSpacer()
						agendaDot(todayInk, 6)
						label := "本次"
						if preview.series {
							label = "本系列"
						}
						agendaLine(label, 12, body, s.Medium)
						agendaDot(gray, 6)
						agendaLine("已有", 12, body, s.Medium)
					})
					a.previewWeek(d, preview)
					if len(preview.conflict) > 0 {
						first := preview.conflict[0]
						text := "时间重叠  ·  " + first.title(&a.field)
						if first.date != preview.day {
							text = first.date.Format("1 月 2 日 ") + text
						}
						if len(preview.conflict) > 1 {
							text += fmt.Sprintf(" 等 %d 项", len(preview.conflict))
						}
						ui.Text(text).Style(s.Width(s.Fill), s.TextColor(todayInk), s.FontSize(13), s.LineHeight(1.5))
					} else {
						agendaSub("点日期切换当天，点刻度调整开始时间。")
					}
					settingsRule()
					agendaLine("当天已有日程", 13, gray, s.Medium)
					if len(preview.byDay[preview.day]) == 0 {
						agendaLine("这一天没有其他日程", 13, calendarQuietText(), s.Regular)
					}
					for _, it := range preview.byDay[preview.day] {
						ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
							agendaDot(it.calendarColor(&a.field), 6)
							agendaLine(it.clockRange(), 12, body, s.Medium)
							agendaLine(it.title(&a.field), 13, body, s.Regular).Style(agendaGrow())
						})
					}
				})
			})
		})
}

func (a *state) previewWeek(d *scheduleEditor, p schedulePreview) {
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(25), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(60))
			for _, label := range []string{"00", "06", "12", "18"} {
				agendaLine(label, 11, calendarQuietText(), s.Regular).Style(agendaGrow())
			}
		})
		for i := range 7 {
			date := p.anchor.AddDate(0, 0, i)
			bg, fg := paper, body
			if date == p.day {
				bg, fg = paper.Mix(todayInk, .07), calendarAccentText()
			}
			ui.Row().Style(s.Width(s.Fill), s.Height(39), s.Background(bg), s.Align(s.Center), s.NoShrink(true), s.Radius(6)).Children(func() {
				ui.ButtonBase().Label("改到 "+day(date)).KeepFocus().OnClick(func() { a.selectAppointmentDate(d, date, -1) }).
					Style(s.Width(60), s.Height(s.Fill), s.Gap(5), s.Hover(s.Background(white)), s.Radius(6), s.Cursor(s.CursorPointer)).Children(func() {
					agendaLine(agendaWeekday(date), 11, gray, s.Regular)
					agendaLine(date.Format("02"), 14, fg, s.Medium)
				})
				ui.Row().Style(agendaGrow(), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
					for j := range 24 {
						at := agendaClock(60 * j)
						label := day(date)
						if !p.span.allDay {
							label += " " + at
						}
						button := ui.Box().Role(ui.RoleButton).Label("预览改至 "+label).Tooltip(label).
							OnClick(func() { a.selectAppointmentDate(d, date, 60*j) }).
							Style(agendaGrow(), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer))
						button.Children(func() {
							height := float32(5)
							if j%6 == 0 {
								height = 15
							}
							ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(0), s.Width(1), s.Height(s.Px(height)), s.Background(border))
						})
					}
					draw := func(item agendaItem, color col, level float32) {
						begin, duration := max(0, item.minute), max(0, item.finish-item.minute)
						if item.minute < 0 {
							begin, duration = 0, 1440
						}
						ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(s.Percent(float32(begin)/14.4)), s.Top(s.Px(level)), s.Width(s.Percent(float32(duration)/14.4)), s.MinWidth(3), s.Height(6), s.Background(color), s.Radius(3))
					}
					for _, it := range p.byDay[date] {
						draw(it, gray, 12)
					}
					for _, it := range p.current {
						if it.date == date {
							draw(it, todayInk, 21)
						}
					}
				})
			})
		}
	})
}
