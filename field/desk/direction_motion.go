package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Direction edits retain the left column. The right column comes from the
// selected item when reading, and from the outer edge when adding context.
func (d *directionSession) reduceMotion() bool {
	return d.a.field.Settings.ReducedMotion || ui.Untrack(ui.Current().Preferences).ReduceMotion
}
func (d *directionSession) inlineMotion(offset float32) s.Attr {
	if d.reduceMotion() {
		return s.Of()
	}
	return s.Of(ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Spring: ui.SpringOptions{Duration: panelMotion, Precision: .008}},
		ExitDuration: quickMotion, ExitEase: ui.EaseOut,
	}), s.Enter(s.X(offset), s.Opacity(0)), s.Exit(s.X(offset*.42), s.Opacity(0)))
}
func (d *directionSession) choiceMotion() s.Attr {
	if d.reduceMotion() {
		return s.Of()
	}
	return ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: controlMotion, Ease: ui.EaseOut}, Colors: true})
}
func (d *directionSession) relationCaption(text string, reverse bool) {
	if text == "" {
		return
	}
	dx := float32(13)
	if reverse {
		dx = -dx
	}
	ui.Text(text).Style(s.Width(s.Fill), s.FontSize(14), s.TextColor(deep), s.LineHeight(1.5), s.MaxLines(2), s.NoShrink(true), d.inlineMotion(dx)).TooltipTruncated()
}
