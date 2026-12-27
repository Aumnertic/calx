package main

import (
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type freeForm struct {
	start, end, lo, hi, minutes *ui.Signal[string]
	weekends, latest            *ui.Signal[bool]
	page                        *ui.Signal[int]
	warning                     *ui.Signal[string]
}

func (a *state) calendarFree() {
	m := a.agenda
	thisWeek := monday(m.today)
	nextWeek := thisWeek.AddDate(0, 0, 7)
	initial := monday(m.date)
	if initial.Before(thisWeek) || initial.Equal(thisWeek) && (m.today.Weekday() == time.Saturday || m.today.Weekday() == time.Sunday) {
		initial = nextWeek
	}
	form := &freeForm{
		start: ui.NewSignal(day(initial)), end: ui.NewSignal(day(initial.AddDate(0, 0, 6))),
		lo: ui.NewSignal("13:00"), hi: ui.NewSignal("18:00"), minutes: ui.NewSignal("180"),
		weekends: ui.NewSignal(false), latest: ui.NewSignal(false), page: ui.NewSignal(0), warning: ui.NewSignal(""),
	}
	size := ui.Current().Size()
	ui.WatchFunc(func() string {
		form.start.Get()
		form.end.Get()
		form.lo.Get()
		form.hi.Get()
		form.minutes.Get()
		form.weekends.Get()
		form.latest.Get()
		return ""
	}, func(_, _ string) { form.page.Set(0); form.warning.Set("") }, nil)
	agendaSub("仅按已有日程估算空档。点选后进入日程编辑，确认保存才会排入日历。")
	agendaRow(func() {
		for _, preset := range []struct {
			label string
			first time.Time
			extra int
		}{
			{"本周", thisWeek, 6}, {"下周", nextWeek, 6}, {"所选日", m.date, 0},
		} {
			lo, hi := day(preset.first), day(preset.first.AddDate(0, 0, preset.extra))
			templateChoice(preset.label, func() bool { return form.start.Get() == lo && form.end.Get() == hi }, func() {
				form.start.Set(lo)
				form.end.Set(hi)
				if preset.extra == 0 && (preset.first.Weekday() == time.Saturday || preset.first.Weekday() == time.Sunday) {
					form.weekends.Set(true)
				}
			}, true)
		}
		scheduleToggle("包含周末", form.weekends.Get, func() { form.weekends.Set(!form.weekends.Peek()) })
	})
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(9)).Children(func() {
		freeInput("开始日期", form.start, "YYYY-MM-DD")
		freeInput("结束日期", form.end, "YYYY-MM-DD")
	})
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(9)).Children(func() {
		freeInput("每天开始", form.lo, "13:00")
		freeInput("每天结束", form.hi, "18:00")
		freeInput("时长（分）", form.minutes, "180")
	})
	agendaRow(func() {
		for _, n := range []int{60, 120, 180, 210, 240} {
			value := strconv.Itoa(n)
			name := freeDuration(n)
			if n == 210 {
				name = "3.5 小时"
			}
			templateChoice(name, func() bool { return form.minutes.Get() == value }, func() { form.minutes.Set(value) }, true)
		}
		scheduleToggle("靠后安排", form.latest.Get, func() { form.latest.Set(!form.latest.Peek()) })
	})
	settingsRule()
	ui.Dynamic(func() {
		a.revision.Get()
		q, err := readFreeQuery(form.start.Get(), form.end.Get(), form.lo.Get(), form.hi.Get(), form.minutes.Get(), form.weekends.Get(), form.latest.Get())
		if err != nil {
			ui.Text(err.Error()).Style(s.FontSize(13), s.TextColor(colors["orange"]), s.LineHeight(1.5), s.NoShrink(true))
			return
		}
		v := a.field.freeTime(q, a.freeReference(), form.page.Get())
		if text := form.warning.Get(); text != "" {
			agendaSub(text)
		}
		if v.pages == 0 {
			agendaSub("所选日期已经过去，请选择其他日期。")
			return
		}
		if v.pages > 1 {
			agendaRow(func() {
				agendaAction("上一页日期", "left", "", func() { form.page.Set(v.page - 1) }).Disabled(v.page == 0)
				agendaLine(fmt.Sprintf("%s – %s   %d / %d", v.first.Format("01.02"), v.last.Format("01.02"), v.page+1, v.pages), 13, body, s.Medium)
				agendaAction("下一页日期", "right", "", func() { form.page.Set(v.page + 1) }).Disabled(v.page+1 >= v.pages)
			})
		}
		if len(v.slots) == 0 {
			message := "没有足够长的连续空档。"
			if v.best > 0 {
				message += "最长一段是 " + freeDuration(v.best) + "。"
			}
			if !q.weekends && v.skippedWeekends > 0 {
				message += "可尝试包含周末。"
			}
			agendaSub(message)
		} else {
			ui.Text(fmt.Sprintf("%d 天内有 %d 段空档，可留出 %s", v.usableDays, len(v.slots), freeDuration(q.duration))).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(ink), s.NoShrink(true))
			for _, slot := range v.slots {
				a.freeSlotRow(form, q, slot, size.Get().Width < 490)
			}
		}
		info := "按本地时间计算，忽略日历筛选。全天日程占满当日，重叠时间只扣一次。"
		if v.points > 0 {
			info += "未注明结束时间的定时日程只占开始那一分钟。"
		}
		if v.conflicts > 0 {
			info += fmt.Sprintf("有 %d 处重叠。", v.conflicts)
		}
		agendaSub(info)
	})
}

func freeInput(label string, field *ui.Signal[string], hint string) {
	ui.Column().Style(s.Width(0), s.MinWidth(0), s.Grow(1), s.Gap(5)).Children(func() {
		agendaLine(label, 12, gray, s.Medium)
		ui.TextInput(field).Placeholder(hint).Label(label).Style(textField(), s.MinWidth(0), s.Padding(8, 7), s.FontSize(13))
	})
}

func (a *state) freeSlotRow(form *freeForm, q freeQuery, slot calendarOpening, narrow bool) {
	start, end := agendaClock(slot.proposed.start), agendaClock(slot.proposed.end)
	ui.ButtonBase().Label(slot.label()).Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(11, 12), s.Radius(10), s.Background(insetColor),
		s.Hover(s.Background(whiteTint(violet, .14))), s.Cursor(s.CursorPointer)).OnClick(func() {
		if err := a.openFreeTime(slot); err != nil {
			form.warning.Set(err.Error())
			a.update()
		}
	}).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(7)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
				agendaLine(slot.date.Format("01.02")+"  周"+agendaWeekday(slot.date), 13, body, s.Medium)
				spacer()
				agendaLine(start+" – "+end, 14, ink, s.Semibold)
				settingsIcon("plus", 15, gray)
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Radius(3), s.Overflow(s.Clip), s.Height(5)).Children(func() {
					prev := q.after
					for _, piece := range []struct {
						at    int
						color col
					}{
						{slot.available.start, border}, {slot.proposed.start, paper.Mix(violet, .4)},
						{slot.proposed.end, violet}, {slot.available.end, paper.Mix(violet, .4)}, {q.before, border},
					} {
						if n := piece.at - prev; n > 0 {
							ui.Box().Style(s.Width(0), s.Grow(float32(n)), s.Height(s.Fill), s.Background(piece.color))
						}
						prev = piece.at
					}
				})
				label := "空档 " + agendaClock(slot.available.start) + " – " + agendaClock(slot.available.end)
				if narrow {
					label = "共 " + freeDuration(slot.available.end-slot.available.start)
				}
				agendaLine(label, 12, gray, s.Regular)
			})
		})
	})
}
