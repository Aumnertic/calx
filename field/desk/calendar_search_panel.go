package main

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type calendarSearcher struct {
	a                         *state
	m                         *agendaState
	lookup                    *calendarLookup
	text, from, through, name *ui.Signal[string]
	mode, problem, notice     *ui.Signal[string]
	expanded                  *ui.Signal[bool]
	revision, selected        *ui.Signal[int]
	window                    calendarWindow
	index                     []calendarRecord
	results                   *ui.Signal[[]calendarResult]
	query                     *ui.TextInputElement
	list                      *ui.ListElement[calendarResult, calendarResult]
}

func (a *state) calendarSearchPanel(panel ui.Element) {
	m := a.agenda
	if m.lookup == nil {
		target := m.view
		if target != "day" && target != "week" && target != "month" {
			target = "day"
		}
		m.lookup = &calendarLookup{spec: CalendarSearch{Window: "month"}, destination: target}
	}
	q := m.lookup.spec
	if q.ID != "" && calendarFindSaved(a.field.CalendarSearches, q.ID) < 0 {
		q.ID, q.Name = "", ""
		m.lookup.spec = q
	}
	sizer := ui.Current().Size()
	c := &calendarSearcher{
		a: a, m: m, lookup: m.lookup,
		text: ui.NewSignal(q.Text), from: ui.NewSignal(q.From), through: ui.NewSignal(q.Through), name: ui.NewSignal(q.Name),
		mode: ui.NewSignal("search"), problem: ui.NewSignal(""), notice: ui.NewSignal(""), revision: ui.NewSignal(0), selected: ui.NewSignal(0),
		expanded: ui.NewSignal(sizer.Peek().Height >= 550),
		results:  ui.NewSignalFunc([]calendarResult(nil), nil),
	}
	c.refresh()
	panel.Label("搜索日历").Style(s.Background(page), s.BorderColor(border), s.MinWidth(0), s.Gap(11), s.Dynamic(func() s.Attr {
		size := sizer.Get()
		gap, pad := float32(32), float32(20)
		if size.Width < 580 || size.Height < 550 {
			gap, pad = 16, 11
		}
		return s.Of(s.Width(s.Px(min(720, max(220, size.Width-gap)))), s.Height(s.Px(min(710, max(210, size.Height-52)))), s.Padding(pad))
	}))
	ui.DynamicOn(c.mode.Get, func(mode string) {
		c.header(mode)
		if mode == "saved" {
			c.savedList()
			return
		}
		if mode == "name" || mode == "delete" {
			c.editSaved(mode)
			return
		}
		c.controls()
		c.resultList()
	})
}

func (c *calendarSearcher) touch() { c.revision.Set(c.revision.Peek() + 1) }
func (c *calendarSearcher) refresh() {
	q := &c.lookup.spec
	q.Text = c.text.Peek()
	q.From, q.Through = c.from.Peek(), c.through.Peek()
	w, err := q.bounds(c.m.date, c.m.today, c.lookup.page)
	c.selected.Set(0)
	c.notice.Set("")
	if err != nil {
		c.problem.Set(err.Error())
		c.results.Set(nil)
		c.touch()
		return
	}
	c.problem.Set("")
	c.lookup.page = w.page
	if c.window != w {
		c.index = calendarSearchIndex(&c.a.field, w)
		c.window = w
	}
	c.results.Set(q.results(c.index))
	c.touch()
	if c.list != nil && len(c.results.Peek()) > 0 {
		c.list.ScrollTo(0, s.Start)
	}
}
func (c *calendarSearcher) setSpec(q CalendarSearch) {
	c.lookup.spec = q
	c.lookup.page = 0
	c.text.Set(q.Text)
	c.from.Set(q.From)
	c.through.Set(q.Through)
	c.name.Set(q.Name)
	c.refresh()
	c.mode.Set("search")
}
func (c *calendarSearcher) setWindow(key string) {
	if key == "custom" && (c.from.Peek() == "" || c.through.Peek() == "") {
		w := c.window
		c.from.Set(day(w.first))
		c.through.Set(day(w.end.AddDate(0, 0, -1)))
	}
	c.lookup.spec.Window = key
	c.lookup.page = 0
	c.refresh()
}
func (c *calendarSearcher) header(mode string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
		if mode != "search" {
			agendaAction("返回搜索", "arrow-left", "", func() { c.notice.Set(""); c.mode.Set("search") })
		}
		title := map[string]string{"search": "搜索日历", "saved": "已存查询", "name": "保存查询", "delete": "删除查询"}[mode]
		agendaLine(title, 16, ink, s.Semibold).Style(agendaGrow())
		if mode == "search" {
			agendaAction("已存查询", "bookmark", "已存", func() { c.notice.Set(""); c.mode.Set("saved") })
			agendaAction("保存查询", "save", "保存", func() { c.name.Set(c.lookup.spec.Name); c.notice.Set(""); c.mode.Set("name") }).Disabled(func() bool { return c.problem.Get() != "" })
		}
		agendaAction("关闭搜索", "x", "", func() { c.m.panel.Set("") })
	})
}

func (c *calendarSearcher) controls() {
	q := &c.lookup.spec
	ui.Row().Style(s.Width(s.Fill), s.Height(42), s.NoShrink(true), s.Padding(0, 8), s.Gap(7), s.Align(s.Center), s.Background(paper), s.Radius(9), s.BorderWidth(1), s.BorderColor(border)).Children(func() {
		settingsIcon("search", 15, gray)
		c.query = ui.TextInputBase(c.text).Placeholder("标题、说明、地点或 @关联").OnChange(c.refresh).
			OnTextKey(func(key ui.TextKey) bool {
				if key.Mods != 0 {
					return false
				}
				switch key.Key {
				case ui.KeyUp:
					c.step(-1)
				case ui.KeyDown:
					c.step(1)
				case ui.KeyPageUp:
					c.step(-6)
				case ui.KeyPageDown:
					c.step(6)
				default:
					return false
				}
				return true
			}).OnSubmit(func() { c.locate(c.selected.Peek()) })
		c.query.Label("日历检索词").FocusRing(false).Style(agendaGrow(), s.Height(36), s.FontSize(15), s.TextColor(ink)).Focus()
		if c.text.Peek() != "" {
			c.query.SetTextSelection(0, utf8.RuneCountInString(c.text.Peek()))
		}
		ui.DynamicOn(func() bool { return c.text.Get() != "" }, func(typed bool) {
			if typed {
				agendaAction("清空关键词", "x", "", func() { c.text.Set(""); c.query.Focus(); c.refresh() })
			}
		})
		agendaAction("切换搜索条件", "sliders-horizontal", "", func() { c.expanded.Set(!c.expanded.Peek()) })
	})
	ui.DynamicOn(c.expanded.Get, func(show bool) {
		if !show {
			return
		}
		ui.ScrollView().Style(s.Width(s.Fill), s.Gap(7), s.MinHeight(0), s.Shrink(1), s.Dynamic(func() s.Attr {
			return s.MaxHeight(s.Px(min(230, max(78, ui.Current().Size().Get().Height-300))))
		})).Children(func() {
			agendaRow(func() {
				for _, window := range calendarWindows {
					reviewPill(window[1], func() bool { c.revision.Get(); return q.Window == window[0] }, func() { c.setWindow(window[0]) }).KeepFocus().Style(s.Padding(0, 7), s.Height(29))
				}
			})
			ui.DynamicOn(func() bool { c.revision.Get(); return q.Window == "custom" }, func(custom bool) {
				if !custom {
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6), s.Align(s.Center)).Children(func() {
					for i, value := range []*ui.Signal[string]{c.from, c.through} {
						if i > 0 {
							reviewCaption("至", 13, gray, s.Regular)
						}
						field := ui.TextInputBase(value).Placeholder("YYYY-MM-DD").OnChange(func() { c.lookup.page = 0; c.refresh() })
						field.Label([]string{"搜索起日", "搜索止日"}[i]).Style(agendaGrow(), s.Padding(7, 6), s.Height(36), s.FontSize(13.5), s.Background(paper), s.TextColor(ink), s.Radius(8))
					}
				})
			})
			agendaRow(func() {
				reviewPill("全部", func() bool { c.revision.Get(); return q.Kinds == 0 && !q.Repeating }, func() { q.Kinds = 0; q.Repeating = false; c.refresh() }).KeepFocus().Style(s.Padding(0, 7), s.Height(28))
				for i, k := range agendaKinds {
					kind := agendaKind(i)
					reviewPill(k.label, func() bool { c.revision.Get(); return q.Kinds != 0 && q.enabled(kind) }, func() { q.flip(kind); c.refresh() }).KeepFocus().Style(s.Padding(0, 7), s.Height(28))
				}
				reviewPill("仅重复", func() bool { c.revision.Get(); return q.Repeating }, func() {
					q.Repeating = !q.Repeating
					if q.Repeating {
						q.Kinds = 1 << agendaEvent
					}
					c.refresh()
				}).KeepFocus().Style(s.Padding(0, 7), s.Height(28))
				reviewPill("含已完成", func() bool { c.revision.Get(); return q.IncludeDone }, func() { q.IncludeDone = !q.IncludeDone; c.refresh() }).KeepFocus().Style(s.Padding(0, 7), s.Height(28))
			})
		})
	})
	ui.DynamicOn(c.revision.Get, func(_ int) {
		if issue := c.problem.Peek(); issue != "" {
			ui.Text(issue).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(colors["orange"]), s.LineHeight(1.45), s.NoShrink(true))
			return
		}
		label := c.window.label()
		if c.window.pages > 1 {
			label += fmt.Sprintf("   %d / %d", c.window.page+1, c.window.pages)
			agendaRow(func() {
				agendaAction("前一段日期", "left", "", func() { c.lookup.page--; c.refresh() }).Disabled(c.window.page == 0)
				reviewCaption(label, 12.5, body, s.Medium)
				agendaAction("后一段日期", "right", "", func() { c.lookup.page++; c.refresh() }).Disabled(c.window.page+1 == c.window.pages)
			})
		} else {
			agendaSub(label + "  ·  仅展开此段重复项")
		}
	})
}

func (c *calendarSearcher) step(delta int) {
	n := len(c.results.Peek())
	if n == 0 {
		return
	}
	i := max(0, min(n-1, c.selected.Peek()+delta))
	c.selected.Set(i)
	c.list.ScrollTo(i, 0)
}
func (c *calendarSearcher) resultList() {
	settingsRule()
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(4)).Children(func() {
		ui.Text(func() string { return fmt.Sprintf("%d 项", len(c.results.Get())) }).Style(s.TextColor(body), s.FontSize(13), s.FontWeight(s.Medium), s.MaxLines(1))
		spacer()
		reviewCaption("定位到", 12, gray, s.Regular)
		for _, pair := range [][2]string{{"day", "日"}, {"week", "周"}, {"month", "月"}} {
			reviewPill(pair[1], func() bool { c.revision.Get(); return c.lookup.destination == pair[0] }, func() {
				c.lookup.destination = pair[0]
				c.touch()
			}).KeepFocus().Label("定位到"+pair[1]+"视图").Style(s.Height(28), s.Padding(0, 8))
		}
	})
	c.list = ui.List(c.results, func(v calendarResult) calendarResult { return v }, func(v calendarResult, row ui.ListRow) {
		r := v.record
		it := r.item
		title := r.title
		if it.done {
			title = "✓ " + title
		}
		date := it.date.Format("2006.01.02") + " 周" + agendaWeekday(it.date)
		if it.kind == agendaEvent || it.kind == agendaActivity {
			date += "  " + it.clockRange()
		}
		why := strings.TrimSpace(v.why)
		if why != "" {
			date += "   ·   " + why
		}
		label := it.label(&c.a.field)
		ui.ButtonBase().Label("定位 "+label).Tooltip(label).KeepFocus().OnClick(func() { c.locate(row.Index()) }).
			Style(s.Width(s.Fill), s.Height(59), s.Padding(6, 9), s.Gap(10), s.Align(s.Center), s.Justify(s.Start), s.Radius(9), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer),
				s.Dynamic(func() s.Attr {
					if row.Index() == c.selected.Get() {
						return s.Background(whiteTint(violet, .14))
					}
					return s.Background(page)
				})).
			Children(func() {
				settingsIcon(agendaKinds[it.kind].glyph, 16, it.calendarColor(&c.a.field))
				ui.Column().Style(agendaGrow(), s.Gap(5)).Children(func() {
					reviewCaption(title, 14.5, ink, s.Medium).Style(s.Width(s.Fill))
					reviewCaption(date, 12.5, gray, s.Regular).Style(s.Width(s.Fill))
				})
				reviewCaption(agendaKinds[it.kind].label, 12, body, s.Regular)
				settingsIcon("arrow-right", 14, gray)
			})
	}).RowHeight(62).Overscan(3).RowLabel(func(v calendarResult) string { return v.record.title })
	c.list.Label("日历搜索结果").Style(s.Width(s.Fill), agendaVertical())
	c.list.Hidden(func() bool { return len(c.results.Get()) == 0 })
	ui.DynamicOn(func() bool { return len(c.results.Get()) == 0 }, func(empty bool) {
		if empty {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
				reviewCaption("这个范围内没有匹配的记录", 13.5, gray, s.Medium)
				agendaAction("重置搜索", "rotate-ccw", "清除条件", func() { c.setSpec(CalendarSearch{Window: "month"}) })
			})
		}
	})
	if ui.Current().Size().Peek().Height > 550 {
		sub := "↑ ↓ 选择    Enter 定位    @ 搜索关联条目"
		if c.m.filter != (agendaFilter{}) {
			sub = "定位时会清除遮住所选记录的临时筛选"
		}
		ui.Text(sub).Style(s.Width(s.Fill), s.TextColor(gray), s.FontSize(12), s.LineHeight(1.4), s.NoShrink(true))
	}
}

func (c *calendarSearcher) locate(index int) {
	rows := c.results.Peek()
	if c.query == nil || c.query.Composing() || index < 0 || index >= len(rows) {
		return
	}
	it := rows[index].record.item
	m := c.m
	where := c.lookup.destination
	// Only change constraints that would hide the selected occurrence.
	next := m.filter
	next.hidden &^= 1 << it.kind
	if it.done {
		next.done = true
	}
	if next.query != "" {
		test := agendaIndex{dates: []time.Time{it.date}, days: map[time.Time][]agendaItem{it.date: {it}}}
		if len(next.filter(test, &c.a.field).dates) == 0 {
			next.query = ""
		}
	}
	if next != m.filter {
		c.a.filterAgenda(next)
	}
	m.panel.Set("")
	m.group = nil
	m.choose(it.date)
	m.switchView(where)
	m.selected = it
	m.inspecting = m.sideShown
	m.side.ScrollTo(0, 0)
	if it.minute >= 0 {
		m.minute = it.minute
	}
	m.showCursor = false
	m.refresh()
	ui.Current().Post(func() {
		if c.a.agenda != m || m.view != where || m.date != it.date {
			return
		}
		switch where {
		case "day":
			m.hours.ScrollTo(0, max(0, float32(it.minute-60)/60*m.hourHeight()))
		case "week":
			m.hours.ScrollTo(0, max(0, float32(isoDay(it.date.Weekday())-1)*64))
		case "month":
			first, _ := agendaMonth(it.date)
			h := float32(98)
			if agendaMeasure(ui.Current().Size().Peek()).narrow {
				h = 53
			}
			m.month.ScrollTo(0, max(0, float32(daysBetween(first, it.date)/7-1)*h))
		}
	})
}
