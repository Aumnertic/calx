package main

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *state) paletteControls() {
	p := a.settings.current().Preferences
	settingsGroup("主题", "sun", func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Padding(3, 5), s.NoShrink(true)).Children(func() {
			for _, option := range []struct{ key, name string }{{"", "暗色"}, {"light", "亮色"}} {
				key := p
				key.Theme = option.key
				palette, err := key.themeKey().palette()
				if err != nil {
					palette = baseTheme(option.key == "light")
				}
				active := p.Theme == option.key
				stroke := border
				if active {
					stroke = todayInk
				}
				ui.ButtonBase().Label(option.name+"主题").AccessSelected(active).OnClick(func() {
					a.modifyPreferences(func(d *preferenceDraft) { d.Theme = option.key })
				}).Style(agendaGrow(), s.Padding(6, 9), s.Gap(7), s.Height(47), s.Background(palette["paper"]), s.Justify(s.Start), s.Align(s.Center), s.Radius(8), s.BorderWidth(1.5), s.BorderColor(stroke), s.Hover(s.BorderColor(palette["today"])), s.Cursor(s.CursorPointer)).
					Children(func() {
						agendaDot(palette["today"], 9)
						agendaLine(option.name, 14, palette["ink"], s.Medium)
						settingsSpacer()
						if active {
							settingsIcon("circle-check", 14, palette["accent"])
						}
					})
			}
		})
		settingsLink("自定义主题", "编辑 CSS 颜色变量，预览日历与正文。", "sliders-horizontal", func() { a.preferenceAction("themeEdit") })
	})
}

func (a *state) themeSample(p map[string]col, mode string, valid bool) {
	ui.Column().Style(s.Width(s.Fill), s.Background(p["paper"]), s.BorderWidth(1), s.BorderColor(p["border"]), s.Radius(12), s.Gap(16), s.Padding(22, 20), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.Center)).Children(func() {
			settingsIcon("sun", 17, p["today"])
			agendaLine("calx", 16, p["title"], s.Medium).Style(s.Font("Georgia"))
			settingsSpacer()
			if !valid {
				agendaLine("默认配色", 12, p["muted"], s.Medium)
			} else {
				agendaLine(paletteToday(a.today), 12, p["muted"], s.Medium)
			}
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p["edge"]))
		switch mode {
		case "editor":
			agendaLine("阅读笔记", 23, p["title"], s.Semibold)
			ui.Text("一周读过的片段，哪些想法值得再看一遍？").Style(s.Width(s.Fill), s.FontSize(16), s.LineHeight(1.6), s.TextColor(p["body"]))
			ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.Center)).Children(func() {
				settingsIcon("link", 14, p["strong"])
				agendaLine("打开关联文稿", 13, p["strong"], s.Medium)
			})
			ui.Row().Style(s.Width(s.Fill), s.Background(p["inset"]), s.Padding(10), s.Radius(6), s.Gap(13), s.Align(s.Center)).Children(func() {
				for _, icon := range []string{"pen", "list", "link", "files"} {
					settingsIcon(icon, 14, p["body"])
				}
				settingsSpacer()
				ui.Box().Style(s.Padding(5, 10), s.Background(p["accent"]), s.Radius(6)).Children(func() { agendaLine("保存", 12, contrastingText(p["accent"]), s.Medium) })
			})
		case "field":
			agendaLine("这周想做什么？", 22, p["title"], s.Semibold)
			for _, row := range []struct{ name, icon, tone string }{{"学习主线", "graduation-cap", "iris"}, {"最近动态", "activity", "mint"}, {"开源与社区", "git-fork", "blue"}} {
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Padding(7, 1), s.Align(s.Center)).Children(func() {
					settingsIcon(row.icon, 16, p[row.tone])
					agendaLine(row.name, 14, p["body"], s.Medium)
					ui.Box().Style(agendaGrow(), s.Height(1), s.Background(p["border"]))
					settingsIcon("right", 14, p["muted"])
				})
			}
		default:
			base := monday(a.today)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				for i := range 7 {
					d := base.AddDate(0, 0, i)
					ui.Column().Style(agendaGrow(), s.Gap(7), s.Align(s.Center)).Children(func() {
						agendaLine(agendaWeekday(d), 11, p["muted"], s.Medium)
						dayMark(d, a.today, p)
					})
				}
			})
			for i, event := range []struct{ name, start, tone string }{{"读书会", "09:30", "purple"}, {"整理开源笔记", "14:00", "mint"}, {"本周回顾", "19:00", "orange"}} {
				bg := p["page"]
				if i == 1 {
					bg = p["hover"]
				}
				ui.Row().Style(s.Width(s.Fill), s.Padding(9, 10), s.Align(s.Center), s.Gap(10), s.Radius(8), s.Background(bg)).Children(func() {
					agendaLine(event.start, 12, p["muted"], s.Medium)
					ui.Box().Style(s.Width(2), s.Height(17), s.Background(p[event.tone]))
					agendaLine(event.name, 14, p["ink"], s.Medium)
				})
			}
		}
		agendaLine(fmt.Sprintf("正文对比度  %.1f∶1", themeContrast(p["body"], p["paper"])), 11.5, p["muted"], s.Regular)
	})
}
func dayMark(date, today time.Time, p map[string]col) {
	fill, fg := p["paper"], p["ink"]
	if day(date) == day(today) {
		fill = p["today"]
		fg = contrastingText(fill)
	}
	ui.Box().Style(s.Width(27), s.Height(27), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Background(fill)).Children(func() {
		agendaLine(date.Format("2"), 13, fg, s.Medium).Style(s.Font("Georgia"))
	})
}
