package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// The sample lives only for one settings session, outside the history of
// preference changes. Switching speed keeps its contents and selection.
type caretPreview struct {
	doc   *richtext.Document
	focus bool
}

func (a *state) caretPreferences() {
	d := a.settings.current().Preferences
	sample := &a.settings.preview
	settingsGroup("编辑器光标", "type", func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(4, 6), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.Row().Role(ui.RoleRadioGroup).Label("光标移动速度").FocusGroup(ui.Horizontal).Style(s.Width(s.Fill), s.Gap(3), s.Padding(3), s.Background(insetColor), s.Radius(9)).Children(func() {
				for _, opt := range []struct{ mode, label string }{
					{"gentle", "舒缓"}, {"", "平滑"}, {"fast", "快速"}, {"instant", "即时"},
				} {
					on := d.CaretMotion == opt.mode
					fg, bg := body, s.Transparent
					if on {
						fg, bg = deep, whiteTint(violet, .19)
					}
					ui.ButtonBase().Role(ui.RoleRadio).Label("光标 · "+opt.label).Checked(on).
						Style(agendaGrow(), s.Height(29), s.Radius(7), s.Background(bg), s.Hover(s.Background(whiteTint(violet, .15))), s.Cursor(s.CursorPointer)).
						OnClick(func() {
							sample.focus = true
							a.modifyPreferences(func(p *preferenceDraft) { p.CaretMotion = opt.mode })
						}).Children(func() {
						settingsTextLine(opt.label, 13, fg, s.Medium)
					})
				}
			})
			sample.editor(d)
			ui.Show(func() bool { return ui.Current().Preferences().ReduceMotion || d.ReducedMotion }, func() {
				settingsTextLine("已减少动态效果，光标即时定位。", 12, gray, s.Regular)
			})
		})
	})
}

func (sample *caretPreview) editor(d Preferences) {
	if sample.doc == nil {
		sample.doc = richtext.NewDocument(richtext.NewText(""))
	}
	doc := sample.doc
	const size = 14
	opts := richtext.EditorOptions{Label: "光标试写", Placeholder: "在这里试写，文字不会保存", NoMarkdown: true, FontSize: size, LineHeight: 1.45,
		Theme: &richtext.Theme{Text: ink, Muted: gray, Caret: s.Transparent, Selection: violet.Alpha(.25)}}
	view := richtext.EditorBase(doc, opts).FocusRing(false).
		Style(s.Width(s.Fill), s.Height(43), s.MinWidth(0), s.MinHeight(0), s.Padding(10, 11), s.Background(paper), s.BorderWidth(1), s.BorderColor(border), s.Focused(s.BorderColor(violet)), s.Radius(9))
	if sample.focus {
		sample.focus = false
		view.Focus()
	}
	ctx := ui.Current()
	active, hidden := ctx.WindowActive(), ctx.WindowHidden()
	c := writingCaret{color: writingForeground(deep, paper)}
	var dragging bool
	var down ui.Point
	view.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				c.mark(false)
			}
			dragging, down = true, ev.Window
			c.direct = ev.Button != 0 || ev.Clicks > 1
		case ui.PointerRelease, ui.PointerCancel:
			dragging = false
			dx, dy := ev.Window.X-down.X, ev.Window.Y-down.Y
			if ev.Kind == ui.PointerCancel || dx*dx+dy*dy > 4 {
				c.direct = true
			}
		}
	})
	view.ObserveInput(func(ev ui.InputEvent) {
		if c.observeIME(ev) {
			view.Repaint()
		}
	})
	ui.Effect(func() {
		active.Get()
		hidden.Get()
		view.Focused()
		doc.Selection()
		ctx.Preferences()
		view.Repaint()
	})
	view.DrawOver(func(p *ui.Painter, area ui.Rect) {
		if !view.Focused() || !active.Peek() || hidden.Peek() {
			c.shown, dragging = false, false
			if !view.Focused() {
				c.mark(false)
			}
			return
		}
		row, ok := doc.CaretRect()
		if !ok || row.H <= 0 {
			c.shown = false
			return
		}
		anchor, head := doc.Selection()
		still := (dragging && anchor != head) || d.ReducedMotion || p.ReduceMotion()
		c.paintWithMotion(p, area, caretShape(row, size), anchor, head, doc.Version(), still, d.CaretMotion)
	})
}
