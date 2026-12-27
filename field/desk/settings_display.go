package main

import (
	"cmp"
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type preferenceControl struct {
	id, title, detail, keywords string
}

var displayControls = []preferenceControl{
	{"compact", "紧凑间距", "缩小集合、内容卡片和周视图的间隔。", "密度 布局 行距 compact spacing"},
	{"counts", "显示成员数", "在首页和集合目录中显示条目数。", "数量 计数 统计 数字 count"},
	{"date", "显示首页日期", "显示七天刻度，点击日期查看当天记录。", "时间 日历 星期 date"},
	{"motion", "减少动态效果", "切换视图时直接显示结果，跟随系统的减弱设置。", "动画 减弱 动效 过渡 无障碍 motion"},
}

func (c preferenceControl) value(d Preferences) bool {
	switch c.id {
	case "compact":
		return d.Compact
	case "counts":
		return !d.HideCounts
	case "date":
		return !d.HideDate
	case "motion":
		return d.ReducedMotion
	}
	return false
}
func (c preferenceControl) toggle(d *preferenceDraft) {
	switch c.id {
	case "compact":
		d.Compact = !d.Compact
	case "counts":
		d.HideCounts = !d.HideCounts
	case "date":
		d.HideDate = !d.HideDate
	case "motion":
		d.ReducedMotion = !d.ReducedMotion
	}
}

func (a *state) preferenceSwitch(c preferenceControl) {
	on := c.value(a.settings.current().Preferences)
	bg, pos, knob := border, s.Start, gray
	if on {
		bg, pos, knob = violet, s.End, paper
	}
	ui.ButtonBase().Role(ui.RoleSwitch).Label(c.title).Checked(on).Style(settingsLineStyle()).OnClick(func() { a.modifyPreferences(c.toggle) }).Children(func() {
		settingsLine(c.title, c.detail)
		ui.Row().Style(s.Width(37), s.Height(21), s.Radius(11), s.Background(bg), s.Padding(3), s.NoShrink(true), s.Justify(pos)).Children(func() {
			ui.Box().Style(s.Width(15), s.Height(15), s.Radius(8), s.Background(knob))
		})
	})
}

func (a *state) displayPreferences(d settingsSize) {
	settingsPair(d, func() {
		settingsGroup("原野与卡片", "layout-grid", func() {
			for _, c := range displayControls {
				a.preferenceSwitch(c)
			}
		})
		if d.column {
			a.caretPreferences()
		}
		settingsGroup("工作区", "folder", func() {
			settingsLink("管理首页集合", "选择要显示的集合，调整顺序和卡片字段。", "folders", func() { a.settings.period = false; a.openPreferenceTab("layout") })
			settingsLink("实体模板", "自定义新建和编辑各类条目的 Markdown。", "files", func() { a.preferenceAction("templates") })
		})
	}, func() {
		a.paletteControls()
		if !d.column {
			a.caretPreferences()
		}
		settingsGroup("首页预览", "monitor", func() {
			if a.settings.current().Theme != a.field.Settings.Theme {
				key := a.settings.current().Preferences.themeKey()
				v, err := key.palette()
				if err != nil {
					v = baseTheme(key.light)
				}
				a.themeSample(v, "field", err == nil)
			} else {
				a.preferencePreview()
			}
		})
	})
}

// Draw the same almanac and the first six collection names at reduced size.
// The preview owns its hit list, view map and cache. Changes stay local until
// the user saves. It never borrows the active pointer or dispatches events.
func (a *state) preferencePreview() {
	draft := a.settings.current()
	preview := &state{field: a.field, today: a.today, v: location{Page: "field", Week: a.v.Week}, shapeCache: map[fontKey]*ui.TextLayout{}}
	preview.field.Views = map[string][]Card{}
	draft.apply(&preview.field)
	preview.field.Views["field"] = preview.field.Views["field"][:min(len(preview.field.Views["field"]), 6)]
	preview.blocksCache = preview.blocks()
	preview.work.book.week = preview.field.weekPage(preview.v.Week, preview.today)
	preview.work.motion.still = true
	preview.typing = ui.NewSignal(false)
	preview.size = Pt{1000, 585}
	sheet := preview.homeLayout(b(0, 0, 1000, 585))
	ui.Box().Style(s.Width(s.Fill), s.Height(231), s.NoShrink(true), s.Background(paper), s.Radius(10)).Label("首页布局预览").Draw(func(p *ui.Painter, r box) {
		scale := min(r.W/preview.size.X, r.H/preview.size.Y)
		preview.hits = preview.hits[:0]
		p.Transform(ui.Matrix{A: scale, D: scale, X: mid(r).X - preview.size.X*scale/2, Y: mid(r).Y - preview.size.Y*scale/2}, func() {
			g := painter{p, preview}
			g.homePage(sheet.home)
			for _, row := range sheet.rows {
				g.groupTile(row, row.rect)
			}
		})
	})
}

func (a *state) layoutPreferences(d settingsSize) {
	p := &a.settings
	row(func() {
		for _, tab := range []struct {
			title  string
			period bool
		}{{"首页", false}, {"周期视图", true}} {
			settingsButton(tab.title, "", func() { p.period = tab.period; p.expanded = ""; p.scroll.ScrollTo(0, 0); a.update() }, tab.period == p.period)
		}
		settingsSpacer()
		if !d.narrow {
			settingsTextLine("在当前视图中单独调整显示字段和排序", 12, gray, s.Regular)
		}
	})
	layout := p.current().view(p.period)
	visible := len(layout.visible())
	settingsPair(d, func() {
		settingsGroup(fmt.Sprintf("已显示   %d", visible), "layout-grid", func() {
			if visible == 0 {
				settingsEmpty("点击可用集合旁的加号来添加。")
			}
			for i, item := range layout {
				if item.shown {
					a.layoutItem(layout, i)
				}
			}
		})
	}, func() {
		settingsGroup(fmt.Sprintf("可用集合   %d", len(layout)-visible), "folders", func() {
			if len(layout) == visible {
				settingsEmpty("所有集合都已显示。")
			}
			for i, item := range layout {
				if !item.shown {
					a.layoutItem(layout, i)
				}
			}
		})
		if d.narrow {
			settingsEmpty("点击已显示的集合，可调整这张卡片的字段和排序。")
		}
	})
}

func settingsEmpty(t string) {
	ui.Text(t).Style(s.TextColor(gray), s.FontSize(13), s.LineHeight(1.5), s.Padding(13), s.Width(s.Fill))
}
func (a *state) layoutItem(layout preferenceLayout, i int) {
	p := &a.settings
	item := layout[i]
	c := a.field.collection(item.ID)
	if c == nil {
		return
	}
	change := func(fn func(preferenceLayout)) {
		a.modifyPreferences(func(draft *preferenceDraft) { fn(draft.view(p.period)) })
	}
	toggle := func() {
		p.expanded = ""
		change(func(l preferenceLayout) { l.switchCard(c.ID) })
	}
	open := func() {
		if !item.shown {
			toggle()
			return
		}
		if p.expanded == c.ID {
			p.expanded = ""
		} else {
			p.expanded = c.ID
		}
		a.update()
	}
	expanded := item.shown && p.expanded == c.ID
	bg := page
	if expanded {
		bg = insetColor
	}
	ui.Column().Style(s.Width(s.Fill), s.Background(bg), s.Radius(10), s.Gap(6), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(47), s.Align(s.Center), s.Gap(2), s.Padding(4), s.NoShrink(true)).Children(func() {
			ui.ButtonBase().Label(c.Title).Style(s.Grow(1), s.Width(0), s.Height(s.Fill), s.Justify(s.Start), s.Gap(8), s.Padding(0, 6), s.Cursor(s.CursorPointer), s.Radius(8), s.Hover(s.Background(white))).
				OnClick(open).Children(func() {
				settingsIcon(c.Icon, 16, body)
				settingsTextLine(c.Title, 13.5, ink, s.Medium).Style(s.Width(0), s.Grow(1)).TooltipTruncated()
				if item.shown {
					icon := "chevron-down"
					if expanded {
						icon = "chevron-up"
					}
					settingsIcon(icon, 14, gray)
				} else {
					settingsTextLine(fmt.Sprint(p.sizes[c.ID]), 12, gray, s.Regular)
				}
			})
			if item.shown {
				for _, dir := range []struct {
					label, icon string
					by          int
				}{{"上移", "arrow-up", -1}, {"下移", "arrow-down", 1}} {
					settingsIconAction(dir.icon, dir.label+"「"+c.Title+"」", func() { change(func(l preferenceLayout) { l.shift(c.ID, dir.by) }) }).Disabled(layout.neighbor(i, dir.by) < 0)
				}
				settingsIconAction("minus", "隐藏「"+c.Title+"」", toggle)
			} else {
				settingsIconAction("plus", "显示「"+c.Title+"」", toggle)
			}
		})
		if !expanded {
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(9), s.Padding(0, 11, 13, 11)).Children(func() {
			choices := func(label string, possible []string, current, inherit string, set func(string)) {
				inherit = cmp.Or(inherit, "默认顺序")
				settingsTextLine(label+" · 集合使用「"+inherit+"」", 12, gray, s.Regular)
				row(func() {
					options := append([]string{""}, possible...)
					if current != "" && !slices.Contains(options, current) {
						options = append(options, current)
					}
					for _, k := range options {
						title := cmp.Or(k, "跟随集合")
						settingsButton(title, "", func() { set(k) }, k == current).Label(label + " · " + title)
					}
				})
			}
			choices("字段", projections, item.Projection, cmp.Or(c.Projection, "简洁"), func(value string) { change(func(l preferenceLayout) { l.setOverride(c.ID, value, item.Sort) }) })
			choices("排序", ordering, item.Sort, c.Sort, func(value string) { change(func(l preferenceLayout) { l.setOverride(c.ID, item.Projection, value) }) })
		})
	})
}
