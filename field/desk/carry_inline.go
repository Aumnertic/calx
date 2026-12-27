package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A decision occupies the writing lane. Keep both journal editors and the
// material scroll state alive while an entry is being considered.
func (r *reviewSession) carryHeader() {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(8), s.Align(s.Center), s.Dynamic(func() s.Attr {
		if r.size().single || r.size().compact {
			return s.Padding(9, 10)
		}
		return s.Padding(16, 22)
	})).Children(func() {
		writingButton("返回素材", "arrow-left", "返回", "Esc", r.cancelInspector)
		writingRule(true)
		reviewCaption("跨周承接", 15, ink, s.Medium)
		reviewCaption(r.data.week.label(), 13, gray, s.Regular).Hidden(func() bool { return r.size().tiny })
		spacer()
		writingButton("保存并退出", "save", "保存", "⌘ S", r.save).Style(s.Background(whiteTint(violet, .14)))
	})
}
func (r *reviewSession) carryFooter(e *carryEditor) {
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1180), s.NoShrink(true), s.Padding(8, 15, 13, 15), s.Gap(8)).Children(func() {
		ui.DynamicOn(e.error.Get, func(msg string) {
			if msg != "" {
				ui.Text(msg).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(colors["orange"]), s.MaxLines(3)).TooltipTruncated()
			}
		})
		r.inspectorActions(e, relationEntry(&r.a.field, e.id) != nil)
	})
}
