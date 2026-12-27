package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A single trail lives underneath the selected record. Changing a fork
// redraws only this part of the inspector; neither the date selection nor
// the timeline's scroll position changes.
func (a *state) calendarContextTitle(it agendaItem) {
	m := a.agenda
	title := it.title(&a.field)
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(5)).Children(func() {
		ui.ButtonBase().Label("打开关系 "+title).Tooltip("查看关系 · "+title).KeepFocus().
			OnClick(func() { a.agendaRelations(it.id) }).
			Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Start), s.Gap(6), s.Radius(6), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).Children(func() {
			ui.Text(title).Style(agendaGrow(), s.TextColor(ink), s.FontWeight(s.Semibold), s.FontSize(21), s.LineHeight(1.45), s.MaxLines(3))
			settingsIcon("arrow-up-right", 15, calendarQuietText())
		})
		choice := ui.NewSignal(m.contextChoice)
		change := func(next calendarContextChoice) {
			m.contextChoice = next
			choice.Set(next)
		}
		ui.DynamicOn(choice.Get, func(pick calendarContextChoice) {
			path := a.field.calendarContextFor(it.id, pick)
			if len(path.steps) == 0 {
				return
			}
			path.sections(change)
			ui.Column().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
				for i, step := range path.steps {
					a.calendarContextNode(path, i, step, change)
				}
			})
		})
	})
}

// Only show the switch when there is more than one kind of information.
// Even a lone proposal must remain visibly provisional.
func (c calendarContext) sections(change func(calendarContextChoice)) {
	total := 0
	for _, n := range c.counts {
		if n > 0 {
			total++
		}
	}
	if total == 1 {
		if c.choice.mode == contextPending {
			agendaLine("待确认的关联", 12, calendarAccentText(), s.Medium)
		}
		return
	}
	agendaRow(func() {
		for i, count := range c.counts {
			if count == 0 {
				continue
			}
			mode := calendarContextMode(i)
			active := mode == c.choice.mode
			name := [...]string{"路径", "关联", "待确认"}[mode]
			label := name
			if mode == contextDirect && count > 1 || mode == contextPending {
				label += fmt.Sprintf(" %d", count)
			}
			color := calendarQuietText()
			if active {
				color = ink
			}
			if mode == contextPending {
				color = calendarAccentText()
			}
			ui.ButtonBase().Label("日历关系 · "+name).Role(ui.RoleTab).AccessSelected(active).KeepFocus().
				OnClick(func() { next := c.choice; next.mode = mode; change(next) }).
				Style(s.Padding(5, 6), s.Height(27), s.Radius(5), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).Children(func() {
				agendaLine(label, 12, color, s.Medium)
				if active {
					ui.Box().Style(s.Position(s.Absolute), s.Left(5), s.Right(5), s.Bottom(0), s.Height(1), s.Background(color))
				}
			})
		}
	})
}

func (a *state) calendarContextNode(c calendarContext, depth int, step calendarContextStep, change func(calendarContextChoice)) {
	hop := step.current()
	e := a.field.entry(hop.to)
	if e == nil {
		return
	}
	kind := names[e.Kind]
	if e.Kind == "track" && e.Group == "project" {
		kind = "项目"
	}
	tint := calendarCaption(tone(*e))
	relation := hop.label()
	tip := relation + " · " + kind + " · " + e.Title
	if c.choice.mode == contextPending {
		tip = "待确认 · " + tip
	}
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Padding(0, 0, 0, float32(depth*7))).Children(func() {
		// A short elbow joins each real edge to the preceding title. The
		// verb is always the one read from the item above it.
		ui.Box().Style(s.Width(17), s.Height(31), s.NoShrink(true)).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(5), s.Top(-2), s.Height(18), s.Width(10), s.BorderWidth(0, 0, 1, 1), s.BorderColor(border.Mix(tint, .45)), s.Radius(0, 0, 0, 4))
		})
		ui.ButtonBase().Label("打开关系 "+e.Title).Tooltip(tip).KeepFocus().
			OnClick(func() { a.agenda.contextChoice = c.choice; a.agendaRelations(hop.to) }).
			Style(agendaGrow(), s.Height(31), s.Padding(0, 4), s.Gap(7), s.Align(s.Center), s.Justify(s.Start), s.Radius(6), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).Children(func() {
			agendaLine(relation, 12, calendarQuietText(), s.Regular).Style(s.NoShrink(true))
			agendaLine(kind, 12, tint, s.Medium).Style(s.NoShrink(true))
			agendaLine(e.Title, 13.5, ink, s.Medium).Style(agendaGrow())
		})
		if len(step.options) < 2 {
			return
		}
		switcher := func(name, icon string, delta int) {
			pick := c.advance(depth, delta)
			other := step.options[(step.at+delta+len(step.options))%len(step.options)]
			detail := other.label() + " · " + a.field.entry(other.to).Title
			ui.ButtonBase().Label(fmt.Sprintf("第 %d 层%s", depth+1, name)).Tooltip(detail).KeepFocus().
				OnClick(func() { change(pick) }).
				Style(s.Width(26), s.Height(30), s.NoShrink(true), s.Radius(5), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).
				Children(func() { settingsIcon(icon, 13, body) })
		}
		switcher("上一项", "left", -1)
		agendaLine(fmt.Sprintf("%d/%d", step.at+1, len(step.options)), 11.5, calendarQuietText(), s.Medium).Style(s.NoShrink(true))
		switcher("下一项", "right", 1)
	})
}
