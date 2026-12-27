package main

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (x *icalExchange) previewCSV(f *Field, prefs csvCalendarOptions) {
	rows, notes, err := x.table.records(prefs)
	if err != nil {
		x.status.Set(err.Error())
		return
	}
	x.csvPrefs = prefs
	x.stage(f, rows, notes)
}

func (a *state) csvMapPage(x *icalExchange) {
	table := x.table
	zone := ui.NewSignal(x.csvPrefs.zone)
	dayFirst := ui.NewSignal(x.csvPrefs.dayFirst)
	exclusive := ui.NewSignal(x.csvPrefs.exclusive)
	format := map[rune]string{',': "逗号", ';': "分号", '\t': "制表符"}[table.delimiter]
	agendaLine(fmt.Sprintf("CSV  ·  %d 条记录  ·  %s分隔", len(table.rows), format), 15, ink, s.Semibold)
	var matched, unmapped []string
	for i, key := range table.fields {
		name := table.header[i]
		if key == csvUnknown {
			unmapped = append(unmapped, name)
		} else if csvCalendarLabels[key] != name {
			matched = append(matched, name+" → "+csvCalendarLabels[key])
		} else {
			matched = append(matched, name)
		}
	}
	agendaSub(strings.Join(matched, "   ·   "))
	if len(unmapped) > 0 {
		ui.Text("以下列不会导入  ·  "+strings.Join(unmapped, "、")).Style(s.Width(s.Fill), s.TextColor(colors["orange"]), s.LineHeight(1.5), s.FontSize(13), s.NoShrink(true))
	}
	scheduleField("未注明时区时使用", zone, "留空跟随设备，或填写 Asia/Shanghai、UTC")
	agendaSub("只有日、月在年份前面的日期需要指定顺序。以年份开头的日期始终按年、月、日识别。")
	agendaRow(func() {
		scheduleToggle("按日 / 月 / 年读取", dayFirst.Get, func() { dayFirst.Set(!dayFirst.Peek()) })
		scheduleToggle("全天结束日不计入", exclusive.Get, func() { exclusive.Set(!exclusive.Peek()) })
	})
	prefs := func() csvCalendarOptions {
		return csvCalendarOptions{zone: strings.TrimSpace(zone.Get()), dayFirst: dayFirst.Get(), exclusive: exclusive.Get()}
	}
	ui.DynamicOn(prefs, func(opt csvCalendarOptions) {
		order, boundary := "月 / 日 / 年", "含结束当天"
		if opt.dayFirst {
			order = "日 / 月 / 年"
		}
		if opt.exclusive {
			boundary = "结束当天不计入"
		}
		agendaLine(order+"  ·  "+boundary, 13, deep, s.Medium)
		sample := *table
		sample.rows = table.rows[:min(2, len(table.rows))]
		rows, _, err := sample.records(opt)
		if err != nil {
			agendaSub(err.Error())
			return
		}
		for _, r := range rows {
			if r.problem != "" {
				agendaSub(r.problem)
				continue
			}
			at := scheduleClockText(r.event.At)
			if r.spec.End != "" {
				at += "  –  " + scheduleClockText(r.spec.End)
				if len(r.event.At) == 10 {
					at += " 前"
				}
			}
			agendaSub(shortAgendaText(r.event.Title, 20) + "  ·  " + at + "  " + r.spec.Zone)
		}
	})
	if table.outlook {
		agendaSub("发现提醒日期或开关。关闭的提醒不会导入。请核对全天范围与来源日历一致。")
	}
	agendaRow(func() {
		settingsSpacer()
		agendaPrimary("核对 CSV 记录", "arrow-right", "核对记录", func() { x.previewCSV(&a.field, ui.Untrack(prefs)) })
	})
}

func (x *icalExchange) backToMapping() {
	x.mode, x.rows, x.notices, x.page = "mapping", nil, nil, 0
	x.status.Set("")
	x.changed()
}

func (x *icalExchange) saveCSV() {
	rows := x.chosen()
	data, err := encodeCalendarCSV(rows)
	if err != nil {
		x.status.Set(err.Error())
		return
	}
	name := "calx-" + time.Now().Format("2006-01-02-150405") + ".csv"
	message, err := saveDocument(name, "text/csv;charset=utf-8", data)
	if err != nil {
		x.status.Set(err.Error())
		return
	}
	x.status.Set(cmp.Or(message, "已取消导出"))
}
