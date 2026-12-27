package main

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCalendarThemeLegibility(t *testing.T) {
	old := selectedPalette
	defer func() { p, _ := old.palette(); installPalette(old, p) }()
	normal := slices.Clone(calendarColors)
	check := func(kind string, fg, bg col) {
		t.Helper()
		if contrast := themeContrast(fg, bg); contrast < 4.5 {
			t.Errorf("light %v, %s contrast %.2f", isLightPalette(), kind, contrast)
		}
	}
	for _, light := range []bool{false, true, false} {
		installPalette(themeKey{light: light}, baseTheme(light))
		for _, c := range calendarColors {
			source := LocalCalendar{Color: c.key}
			if source.tint() != c.tone {
				t.Fatal("stale local calendar color", c.key)
			}
			check("source "+c.name, calendarCaption(c.tone), white)
			for _, compact := range []bool{true, false} {
				for _, stroke := range []col{c.tone, colors["orange"], dim} {
					card := calendarCard(c.tone, stroke, compact)
					check(c.name+" time", card.caption, card.bg)
					check(c.name+" hover", card.caption, card.hover)
					check(c.name+" name", ink, card.hover)
				}
			}
		}
		check("source note", calendarQuietText(), insetColor)
		check("active time", calendarAccentText(), paper.Mix(todayInk, .17))
		var previous col
		for _, n := range []int{0, 1, 2, 4, 8, 40} {
			bg, fg := calendarYearColors(n, false)
			if bg != yearHeat(n) {
				t.Fatal("legend and grid disagree", n)
			}
			check(fmt.Sprintf("density %d", n), fg, bg)
			if n > 0 && n <= 8 && themeContrast(bg, paper) <= themeContrast(previous, paper) {
				t.Fatal("density contrast reversed", light, n)
			}
			previous = bg
		}
		bg, fg := calendarYearColors(0, true)
		check("today", fg, bg)
		if light && slices.Equal(calendarColors, normal) {
			t.Fatal("swatches not refreshed")
		}
	}
	if !old.light && old.css == "" && !slices.Equal(calendarColors, normal) {
		t.Fatal("dark palette drift")
	}
	// A user stylesheet can set accents with opposite luminance. Today
	// still needs its own readable label, independent of button text.
	custom := baseTheme(true)
	custom["purple"] = hex("#584422")
	custom["today"] = hex("#d8c6ad")
	installPalette(themeKey{light: true, css: "custom"}, custom)
	if calendarColors[0].tone != custom["purple"] {
		t.Fatal("custom color not picked up")
	}
	bg, fg := calendarYearColors(4, true)
	check("custom today", fg, bg)
}

func TestCalendarLightViews(t *testing.T) {
	a := fresh(now)
	a.field = demo(now)
	a.field.Settings.Theme = "light"
	for i, color := range calendarColors {
		id := fmt.Sprintf("sample-%d", i)
		at := fmt.Sprintf("%sT%02d:00", day(now.AddDate(0, 0, -int(i%4))), 8+i)
		a.field.Calendars = append(a.field.Calendars, LocalCalendar{ID: id, Name: color.name, Color: color.key})
		a.field.Board.Entries = append(a.field.Board.Entries, Entry{ID: id, Kind: "event", At: at, Title: "小组讨论"})
		a.field.storeSchedule(id, Schedule{Calendar: id, End: at[:14] + "45"})
	}
	var ctx *ui.Context
	h := harness{state: a, tt: ui.NewTester(func() { ctx = ui.Current(); a.mount() }, 1410, 920), t: t}
	t.Cleanup(h.tt.Close)
	h.settle()
	h.openAgenda()
	h.settle()
	if !isLightPalette() || h.agenda == nil {
		t.Fatal("light calendar not mounted")
	}
	for _, view := range []struct {
		key  ui.Key
		view string
	}{
		{ui.KeyW, "week"}, {ui.KeyD, "day"}, {ui.KeyM, "month"}, {ui.KeyY, "year"}, {ui.KeyL, "list"},
	} {
		h.key(view.key)
		if h.agenda.view != view.view {
			t.Fatal("view", view.view)
		}
		h.shot("light-agenda-" + view.view)
	}
	h.key(ui.KeyC)
	h.shot("light-agenda-colors")
	h.btn("添加日历")
	h.tt.Type("临时日历")
	h.btn("颜色 杏红")
	h.shot("light-agenda-color-editor")
	h.key(ui.KeyEscape)
	h.key(ui.KeyEscape)
	h.key(ui.KeyW)
	h.key(ui.KeyI)
	h.agenda.exchange.preview(&h.field, calendarTestText(icalTestEvent("test", ":20261226T081500", "DURATION:PT1H")))
	h.settle()
	h.shot("light-agenda-ics")
	h.key(ui.KeyEscape)
	h.key(ui.KeyZ)
	h.shot("light-agenda-zones")
	h.key(ui.KeyEscape)
	h.btn("新建 2026-12-22 10:00 日程")
	h.tt.Type("研究会")
	h.btn("重复 · 每周")
	h.btn("周四")
	h.btn("8 次")
	h.shot("light-agenda-editor")
	h.key(ui.KeyEscape)
	if h.modal.Peek() == "discard" {
		h.btn("放弃")
	}
	if h.modal.Peek() != "agenda" || len(h.undo) != 0 {
		t.Fatal("theme preview changed workspace")
	}
	h.tt.Resize(390, 710)
	h.settle()
	h.shot("light-agenda-narrow")
	h.key(ui.KeyEscape)
	ctx.Post(func() { h.useTheme(false) })
	h.settle()
	if isLightPalette() {
		t.Fatal("night palette not restored")
	}
	h.openAgenda()
	h.settle()
	h.shot("dark-agenda-restored")
	h.key(ui.KeyEscape)
	ctx.Post(func() { h.useTheme(true) })
	h.settle()
	if !isLightPalette() {
		t.Fatal("day palette not restored")
	}
	if writes := h.tt.OwnedWrites(); len(writes) > 0 {
		t.Fatal(writes)
	}
}
