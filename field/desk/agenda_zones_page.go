package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func zoneNotice(message string) {
	ui.Text(message).Style(s.Width(s.Fill), s.TextColor(colors["orange"]), s.FontSize(13), s.LineHeight(1.5), s.NoShrink(true))
}

func (a *state) timeZonesPage() {
	d := a.agenda.zones
	if d == nil {
		return
	}
	ui.DynamicOn(d.editing.Get, func(index int) {
		if index >= 0 {
			d.zoneEditor(index)
			return
		}
		size := ui.Current().Size()
		ui.DynamicOn(func() bool { return size.Get().Width < 455 }, func(narrow bool) {
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(8)).Children(func() {
				freeInput("基准日期", d.date, "YYYY-MM-DD")
				freeInput("基准时刻", d.clock, "HH:mm")
				if !narrow {
					freeInput("分钟", d.length, "30")
					freeInput("次数", d.count, "1")
				}
			})
			if narrow {
				ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(8)).Children(func() {
					freeInput("分钟", d.length, "30")
					freeInput("次数", d.count, "1")
				})
			}
		})
		agendaRow(func() {
			agendaAction("对照现在", "clock", "现在", func() { d.setTime(a.freeReference()) })
			for _, step := range []int{-30, 30} {
				label := fmt.Sprintf("%+d", step)
				agendaAction("对照 "+label+" 分钟", "", label+" 分", func() {
					_, at, err := d.query()
					if err == nil {
						d.setTime(at.Add(time.Duration(step) * time.Minute))
					}
				})
			}
			settingsSpacer()
			ui.Dynamic(func() {
				count, _ := strconv.Atoi(strings.TrimSpace(d.count.Get()))
				if count > 1 {
					templateChoice("每周", func() bool { return !d.fortnight.Get() }, func() { d.fortnight.Set(false) }, true)
					templateChoice("隔周", d.fortnight.Get, func() { d.fortnight.Set(true) }, true)
				}
			})
		})
		ui.Dynamic(func() {
			d.revision.Get()
			if msg := d.message.Get(); msg != "" {
				zoneNotice(msg)
			}
			q, at, err := d.query()
			if err != nil {
				zoneNotice(err.Error())
			}
			for i, z := range d.places {
				d.zoneRow(i, z, q, at, err == nil)
			}
			agendaRow(func() {
				if len(d.places) < 4 {
					agendaAction("添加对照时区", "plus", "添加城市", func() { d.editing.Set(len(d.places)) })
				}
				settingsSpacer()
				agendaLine("按"+d.places[d.anchor].name+"时间输入", 12, gray, s.Medium)
			})
			if err == nil {
				a.zoneMatches(d, q, at)
			}
		})
	})
}

func (d *timeZoneDraft) zoneRow(index int, z zoneHours, q zoneMeeting, at time.Time, valid bool) {
	anchor := index == d.anchor
	shade := paper
	if anchor {
		shade = whiteTint(violet, .1)
	}
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(10, 8), s.Gap(7), s.Radius(8), s.Align(s.Center), s.Background(shade)).Children(func() {
		ui.Column().Style(agendaGrow(), s.Gap(5)).Children(func() {
			agendaRow(func() {
				agendaLine(z.name, 14, ink, s.Semibold)
				if valid {
					agendaLine(zoneLabel(z.loc, at), 12, gray, s.Medium)
				}
				if anchor {
					agendaLine("基准", 12, deep, s.Medium)
				}
			})
			if valid {
				span := zoneSpan{at: at, until: at.Add(time.Duration(q.minutes) * time.Minute)}
				color := calendarCaption(colors["mint"])
				text := zoneTimeRange(z, span)
				if !z.available(span.at, span.until) {
					color = calendarCaption(colors["orange"])
					text += "  ·  不可约"
				}
				ui.Text(text).Style(s.Width(s.Fill), s.TextColor(color), s.FontSize(14), s.LineHeight(1.45), s.NoShrink(true))
			}
			agendaSub(z.summary())
		})
		ui.Column().Style(s.Gap(3)).Children(func() {
			agendaAction("设置"+z.name+"可约时间", "settings", "", func() { d.editing.Set(index) })
			if !anchor && valid {
				agendaAction("按"+z.name+"时间对照", "arrow-up-down", "", func() { d.useAnchor(index, at) })
			}
		})
	})
}

func (d *timeZoneDraft) zoneEditor(index int) {
	creating := index >= len(d.places)
	z, _ := newZoneHours("Asia/Tokyo")
	if !creating {
		z = d.places[index]
	}
	key := ui.NewSignal(z.key)
	from, to := ui.NewSignal(agendaClock(z.from)), ui.NewSignal(agendaClock(z.to))
	days := ui.NewSignal(z.days)
	warning := ui.NewSignal("")
	save := func() {
		if err := d.applyPlace(index, key.Peek(), from.Peek(), to.Peek(), days.Peek()); err != nil {
			warning.Set(err.Error())
		}
	}
	if index == 0 {
		agendaSub("本地  ·  跟随设备时区")
	} else {
		if creating {
			for _, city := range zoneCities[1:] {
				found := false
				for _, other := range d.places {
					if other.key == city.key {
						found = true
					}
				}
				if !found {
					key = ui.NewSignal(city.key)
					break
				}
			}
		}
		agendaRow(func() {
			for _, city := range zoneCities[1:] {
				templateChoice(city.title, func() bool { return key.Get() == city.key }, func() { key.Set(city.key) }, true)
			}
		})
		scheduleField("IANA 时区", key, "城市时区名，例如 Europe/Paris")
	}
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(9)).Children(func() {
		freeInput("当地开始", from, "09:00")
		freeInput("当地结束", to, "18:00")
	})
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4)).Children(func() {
		calendarClockStrip("当地时间窗", func() (int, int) {
			first, err := freeClock(from.Get(), false)
			last, second := freeClock(to.Get(), true)
			if err != nil || second != nil {
				return -1, -1
			}
			return first, last
		}, func(first, last int) {
			if first == last {
				return
			}
			from.Set(agendaClock(first))
			to.Set(agendaClock(last))
		})
	})
	agendaRow(func() {
		for _, day := range []int{1, 2, 3, 4, 5, 6, 0} {
			bit := uint8(1 << day)
			templateChoice("周"+string([]rune("日一二三四五六")[day]), func() bool { return days.Get()&bit != 0 }, func() { days.Set(days.Peek() ^ bit) }, true)
		}
	})
	agendaRow(func() {
		agendaAction("周一到周五", "", "工作日", func() { days.Set(zoneWorkdays) })
		agendaAction("周六和周日", "", "周末", func() { days.Set(zoneEveryDay ^ zoneWorkdays) })
		agendaAction("所有星期", "", "每天", func() { days.Set(zoneEveryDay) })
		agendaAction("全天可约", "", "全天", func() { from.Set("00:00"); to.Set("24:00") })
	})
	agendaSub("按这座城市的当地时间计算。结束早于开始表示跨午夜，按开始当天的星期判断。")
	ui.Show(func() bool { return warning.Get() != "" }, func() { ui.Text(warning).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(colors["orange"])) })
	agendaRow(func() {
		agendaAction("取消城市设置", "arrow-left", "取消", func() { d.editing.Set(-1) })
		if index > 0 && !creating {
			agendaAction("移除"+z.name, "x", "移除", func() { d.remove(index) })
		}
		settingsSpacer()
		agendaPrimary("应用城市设置", "check", "应用", save)
	})
}

func (a *state) zoneMatches(d *timeZoneDraft, q zoneMeeting, at time.Time) {
	anchor := q.places[q.anchor]
	startOfDay := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, anchor.loc)
	floor := a.freeReference().In(anchor.loc)
	if floor.Before(startOfDay) {
		floor = startOfDay
	}
	current := civilDay(floor).Before(civilDay(at).AddDate(0, 0, 7))
	last := at
	if current && floor.After(last) {
		last = floor
	}
	busy := a.field.zoneBusy(startOfDay, q.horizon(last))
	var rows []string
	shifted := false
	problem, fatal := "", false
	for i := range q.count {
		span, err := q.occurrence(at, i)
		if err != nil {
			problem = err.Error()
			fatal = true
			break
		}
		var text []string
		for _, p := range q.places {
			local := span.at.In(p.loc)
			_, here := local.Zone()
			_, original := at.In(p.loc).Zone()
			if here != original {
				shifted = true
			}
			text = append(text, p.name+" "+local.Format("01.02 15:04"))
		}
		if reason := q.problem(span, busy); reason != "" {
			if problem == "" {
				problem = fmt.Sprintf("第 %d 次，%s", i+1, reason)
			}
			text = append(text, reason)
		}
		rows = append(rows, strings.Join(text, "  ·  "))
	}
	if problem != "" {
		zoneNotice(problem)
	}
	if shifted {
		agendaSub("期间有地区切换时区偏移。安排以" + anchor.name + "的钟面时刻为准，展开可检查每一次。")
	}
	if q.count > 1 {
		scheduleToggle(fmt.Sprintf("逐次对照 · 共 %d 次", q.count), d.expanded.Get, func() { d.expanded.Set(!d.expanded.Peek()) })
		ui.Show(d.expanded.Get, func() {
			for _, row := range rows {
				agendaSub(row)
			}
		})
	}
	agendaRow(func() {
		if problem == "" {
			agendaLine("各地都在可约时段", 13, body, s.Medium)
		}
		settingsSpacer()
		agendaPrimary("按对照时刻新建", "calendar-days", "预填日程", func() { a.startZoneMeeting(q, at) }).Disabled(fatal)
	})
	settingsRule()
	agendaLine("共同空档  ·  "+anchor.name+"可开始的时刻", 14, ink, s.Medium)
	if !current {
		agendaSub("所选日期已过去一周以上，点击「现在」查看近期建议。")
		return
	}
	options := q.options(floor, busy)
	if len(options) == 0 {
		agendaSub("未来七天没有共同空档。可放宽某地的可约时间，或减少时长、重复次数。")
	}
	page := ui.NewSignal(0)
	const limit = 4
	ui.DynamicOn(page.Get, func(v int) {
		for _, slot := range options[v:min(len(options), v+limit)] {
			first, last := slot.first, slot.last
			agendaRow(func() {
				agendaLine(first.Format("01.02")+" 周"+agendaWeekday(first), 13, body, s.Medium)
				agendaAction("对照空档 "+scheduleClockText(scheduleStamp(first, false)), "", first.Format("15:04"), func() { d.setTime(first) })
				if !first.Equal(last) {
					agendaLine("至", 12, gray, s.Regular)
					agendaAction("对照空档 "+scheduleClockText(scheduleStamp(last, false)), "", last.Format("15:04"), func() { d.setTime(last) })
				}
				settingsSpacer()
				agendaAction("安排空档 "+scheduleClockText(scheduleStamp(first, false)), "plus", "", func() { d.setTime(first); a.startZoneMeeting(q, first) })
			})
		}
		if len(options) > limit {
			agendaRow(func() {
				agendaAction("更早空档", "left", "", func() { page.Set(max(0, v-limit)) }).Disabled(v == 0)
				agendaLine(fmt.Sprintf("%d / %d", v/limit+1, (len(options)+limit-1)/limit), 12, gray, s.Medium)
				agendaAction("更多空档", "right", "", func() { page.Set(v + limit) }).Disabled(v+limit >= len(options))
			})
		}
	})
	agendaSub("从所选日或今天起查七天，按 15 分钟取样。点时刻对照，点加号预填最早一档。只核对各地时间窗和本地日历，不读取他人安排。")
}
