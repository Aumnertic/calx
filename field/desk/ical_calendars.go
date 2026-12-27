package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The implicit first calendar keeps an old workspace byte-compatible.
// Its first explicit rename, color or visibility change creates its row.
type LocalCalendar struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Color  string `json:"color"`
	Hidden bool   `json:"hidden,omitempty"`
}

const homeCalendarID = "local"
const newCalendarChoice = "+new"

type calendarSwatch = struct {
	key, name string
	tone      col
}

var calendarColors = calendarSwatches(false)

func calendarSwatches(light bool) []calendarSwatch {
	pick := func(night, day string) col {
		if light {
			return hex(day)
		}
		return hex(night)
	}
	return []calendarSwatch{
		{"lilac", "丁香", colors["purple"]},
		{"blue", "雾蓝", pick("#91b3cb", "#346285")},
		{"sage", "松石", pick("#7fb8aa", "#21695a")},
		{"amber", "琥珀", pick("#d2ae80", "#87581c")},
		{"rose", "蔷薇", pick("#cf979f", "#914457")},
		{"green", "橄榄", pick("#b0bb8e", "#58672b")},
		{"slate", "石灰", pick("#a3a2a1", "#535d64")},
		{"peach", "杏红", pick("#da9e86", "#944a32")},
	}
}

// Calendar references persist color keys only. Re-resolve their swatches
// whenever the workspace switches palettes, including on initial mount.
func refreshCalendarColors() {
	calendarColors = calendarSwatches(isLightPalette())
	calendarText = makeCalendarText()
}

func localCalendarID(id string) string {
	if id == "" {
		return homeCalendarID
	}
	return id
}

func (c LocalCalendar) tint() col {
	for _, p := range calendarColors {
		if p.key == c.Color {
			return p.tone
		}
	}
	return colors["purple"]
}

func (f *Field) localCalendar(id string) LocalCalendar {
	id = localCalendarID(id)
	for _, c := range f.Calendars {
		if c.ID == id {
			return c
		}
	}
	return LocalCalendar{ID: homeCalendarID, Name: "本地日历", Color: "lilac"}
}

func (f *Field) localCalendars() []LocalCalendar {
	rows := []LocalCalendar{f.localCalendar("")}
	for _, c := range f.Calendars {
		if c.ID != homeCalendarID {
			rows = append(rows, c)
		}
	}
	return rows
}

func (f *Field) calendarVisible(id string) bool {
	return !f.localCalendar(f.Schedules[id].Calendar).Hidden
}

func (it agendaItem) calendarColor(f *Field) col {
	if f != nil && (it.kind == agendaEvent || it.task) {
		return f.localCalendar(f.Schedules[it.id].Calendar).tint()
	}
	return colors[agendaKinds[it.kind].tone]
}

func (it agendaItem) calendarName(f *Field) string {
	if f != nil && (it.kind == agendaEvent || it.task) {
		return f.localCalendar(f.Schedules[it.id].Calendar).Name
	}
	return agendaKinds[it.kind].label
}

func (f *Field) checkCalendars() error {
	ids := make(map[string]bool)
	for _, c := range f.Calendars {
		if strings.TrimSpace(c.ID) == "" || c.ID == newCalendarChoice || strings.ContainsAny(c.ID, "\r\n\x00") || ids[c.ID] {
			return errors.New("日历 ID 为空、重复或不可用")
		}
		ids[c.ID] = true
	}
	ids[homeCalendarID] = true
	names := map[string]bool{}
	for _, c := range f.localCalendars() {
		name := strings.ToLower(strings.TrimSpace(c.Name))
		if name == "" || strings.ContainsAny(c.Name, "\r\n\x00") || utf8.RuneCountInString(name) > 80 {
			return errors.New("请填写 1 到 80 个字符的单行日历名称")
		}
		if names[name] {
			return fmt.Errorf("已有名为「%s」的日历", c.Name)
		}
		names[name] = true
		if !slices.ContainsFunc(calendarColors, func(i calendarSwatch) bool {
			return i.key == c.Color
		}) {
			return fmt.Errorf("「%s」的日历颜色无效", c.Name)
		}
	}
	for _, s := range f.Schedules {
		if !ids[localCalendarID(s.Calendar)] {
			return fmt.Errorf("日程引用的日历 %q 不存在", s.Calendar)
		}
	}
	return nil
}

func (f *Field) putCalendar(c LocalCalendar) (string, error) {
	c.Name = strings.TrimSpace(c.Name)
	if c.ID == "" {
		c.ID = fmt.Sprintf("c-%d", time.Now().UnixNano())
		for f.localCalendar(c.ID).ID == c.ID {
			c.ID += "+"
		}
	}
	for i, current := range f.Calendars {
		if current.ID == c.ID {
			f.Calendars[i] = c
			return c.ID, f.checkCalendars()
		}
	}
	f.Calendars = append(f.Calendars, c)
	return c.ID, f.checkCalendars()
}

func (a *state) openCalendars() {
	if a.modal.Peek() == "" {
		a.openAgenda()
	}
	if a.agenda != nil && a.modal.Peek() == "agenda" {
		a.agenda.panel.Set("calendars")
	}
}

func calendarColorChoices(color *ui.Signal[string]) {
	agendaRow(func() {
		for _, swatch := range calendarColors {
			on := func() bool { return color.Get() == swatch.key }
			ui.ButtonBase().Role(ui.RoleRadio).Label("颜色 "+swatch.name).Checked(on).Tooltip(swatch.name).KeepFocus().
				OnClick(func() { color.Set(swatch.key) }).
				Style(s.Width(29), s.Height(29), s.Radius(15), s.Cursor(s.CursorPointer), s.BorderWidth(1), s.BorderColor(page), s.Checked(s.BorderColor(ink)), s.Hover(s.BorderColor(body))).
				Children(func() { agendaDot(swatch.tone, 19) })
		}
	})
}

func calendarOwnerButton(c LocalCalendar, selection *ui.Signal[string], set func(string)) {
	name := c.Name
	if c.Hidden {
		name += " · 已隐藏"
	}
	ui.ButtonBase().Label("归入 "+c.Name).Tooltip(name).KeepFocus().
		OnClick(func() { set(c.ID) }).
		Style(s.Padding(7, 9), s.Gap(7), s.Radius(7), s.MaxWidth(s.Fill), s.Cursor(s.CursorPointer), s.Hover(s.Background(border)),
			s.Dynamic(func() s.Attr {
				if localCalendarID(selection.Get()) == c.ID {
					return s.Background(calendarCard(c.tint(), c.tint(), false).bg)
				}
				return s.Background(page)
			})).
		Children(func() { agendaDot(c.tint(), 8); agendaLine(shortAgendaText(name, 16), 13, body, s.Medium) })
}

func (f *Field) calendarChoices(selection *ui.Signal[string]) {
	agendaRow(func() {
		for _, c := range f.localCalendars() {
			calendarOwnerButton(c, selection, selection.Set)
		}
	})
}

type calendarNameDraft struct {
	base        LocalCalendar
	name, color *ui.Signal[string]
}

func (d *calendarNameDraft) read() LocalCalendar {
	c := d.base
	c.Name = strings.TrimSpace(d.name.Get())
	c.Color = d.color.Get()
	return c
}

func (a *state) manageCalendars() {
	m := a.agenda
	current := ui.NewSignal(m.nameDraft)
	notice := ui.NewSignal("")
	start := func(c LocalCalendar) {
		m.nameDraft = &calendarNameDraft{base: c, name: ui.NewSignal(c.Name), color: ui.NewSignal(c.Color)}
		current.Set(m.nameDraft)
		notice.Set("")
	}
	cancel := func() {
		m.nameDraft = nil
		current.Set(nil)
		notice.Set("")
	}
	save := func(c LocalCalendar, finish bool) {
		next := a.field.clone()
		if _, err := next.putCalendar(c); err != nil {
			notice.Set(err.Error())
			return
		}
		if err := a.publishEdit(next); err != nil {
			notice.Set(err.Error())
			return
		}
		if finish {
			cancel()
		}
		m.visible = m.filter.filter(m.all, &a.field)
		m.inspecting = false
		m.refresh()
	}
	ui.Show(func() bool { return notice.Get() != "" }, func() {
		ui.Text(notice).Style(s.FontSize(13), s.TextColor(colors["orange"]), s.Width(s.Fill), s.LineHeight(1.5))
	})
	count := map[string]int{}
	for _, e := range a.field.Board.Entries {
		if (e.Kind == "event" || e.Kind == "todo") && a.field.Bin[e.ID] == "" && e.Status == "" {
			count[localCalendarID(a.field.Schedules[e.ID].Calendar)]++
		}
	}
	inline := func(d *calendarNameDraft) {
		commit := func() { save(ui.Untrack(d.read), true) }
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(8), s.Padding(8), s.Radius(8), s.Background(paper)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.DynamicOn(d.color.Get, func(color string) { agendaDot((LocalCalendar{Color: color}).tint(), 11) })
				input := ui.TextInputBase(d.name).Placeholder("写下日历名称").OnSubmit(commit)
				input.Label("日历名称").Style(agendaGrow(), s.Height(34), s.FontSize(16), s.TextColor(ink), s.Background(paper), s.Padding(5, 2)).Focus()
				input.SetTextSelection(0, utf8.RuneCountInString(d.name.Peek()))
				agendaAction("取消编辑日历", "x", "", cancel)
				agendaPrimary("保存日历", "check", "", commit).Disabled(func() bool { return strings.TrimSpace(d.name.Get()) == "" })
			})
			calendarColorChoices(d.color)
			ui.Dynamic(func() {
				c := d.read()
				if c.Name == "" {
					agendaSub("按回车加入，Esc 取消。")
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(8)).Children(func() {
					agendaLine(c.Name, 13, calendarCaption(c.tint()), s.Medium).Style(agendaGrow())
					if c.ID != "" {
						agendaLine(fmt.Sprintf("%d 项记录", count[c.ID]), 12, gray, s.Regular)
					}
					agendaLine("↵ 确认", 12, gray, s.Medium)
				})
			})
		})
	}
	ui.DynamicOn(current.Get, func(d *calendarNameDraft) {
		for _, c := range a.field.localCalendars() {
			if d != nil && c.ID == d.base.ID {
				inline(d)
				continue
			}
			verb, icon := "隐藏日历 ", "square-check"
			if c.Hidden {
				verb, icon = "显示日历 ", "square"
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.ButtonBase().Role(ui.RoleCheckBox).Label(verb+c.Name).Checked(!c.Hidden).
					Style(agendaGrow(), s.Padding(8, 5), s.Gap(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(white)), s.Radius(7)).
					OnClick(func() { updated := c; updated.Hidden = !c.Hidden; save(updated, false) }).
					Children(func() {
						settingsIcon(icon, 16, c.tint())
						agendaLine(c.Name, 14, ink, s.Medium).Style(agendaGrow())
						agendaLine(fmt.Sprint(count[c.ID]), 12, gray, s.Regular)
					})
				agendaAction("编辑日历 "+c.Name, "edit", "", func() { start(c) }).Disabled(d != nil)
				agendaAction("导出日历 "+c.Name, "arrow-up-right", "", func() { a.openICalendar(); a.agenda.exchange.exportCalendar(&a.field, c.ID) })
			})
		}
		if d != nil && d.base.ID == "" {
			inline(d)
		} else {
			agendaRow(func() {
				agendaAction("添加日历", "plus", "添加日历", func() { start(LocalCalendar{Color: "blue"}) }).Disabled(d != nil)
			})
		}
	})
	settingsRule()
	agendaRow(func() {
		agendaAction("管理日历待办", "square-check", "待办", func() { m.panel.Set("calendarTasks") })
		agendaAction("从日历文件导入", "files", "日历文件", a.openICalendar)
	})
	agendaSub("隐藏只影响显示。日程仍占用时间，提醒也会保留。")
}
