package main

import (
	"fmt"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Both sections belong to the same period. Keep the two native editors
// mounted through reflow and preview to retain undo history and selection.
type journalSession struct {
	templates   *periodTemplates
	a           *state
	span        period
	original    Journal
	fields      [2]sheetDraft
	active      *ui.Signal[int]
	reading     *ui.Signal[bool]
	status      *ui.Signal[string]
	scroll      ui.Element
	anchors     [2]ui.Element
	copyRequest int
	quiet       *ui.Signal[bool]
	typing      func()
}

func (a *state) journalPage() {
	p := a.period()
	j := &journalSession{
		a: a, span: p, original: a.field.Board.Periods[p.key()],
		fields: [2]sheetDraft{{text: a.input}, {text: a.body}},
		active: ui.NewSignal(0), reading: ui.NewSignal(false), status: ui.NewSignal(""),
	}
	j.quiet, j.typing = a.proseQuiet()
	j.templates = j.templateControls()
	ui.Column().Role(ui.RoleDialog).Label(p.name+"手记").
		Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Background(paper), s.Align(s.Center)).
		Children(func() {
			// The form's existing save/close shortcuts own Cmd+S and Esc.
			// A native undo may update the text without firing OnChange.
			ui.Watch(j.changed, func(dirty, _ bool) { a.dirty = dirty })
			for _, cmd := range []ui.Modifiers{ui.Ctrl, ui.Super} {
				ui.Shortcut(cmd|ui.Shift, ui.KeyR, j.togglePreview)
			}
			ui.DynamicOn(j.measure, j.header)
			j.document()
			j.notice()
			ui.DynamicOn(j.measure, j.footer)
		})
}

func (j *journalSession) changed() bool {
	return j.a.input.Get() != j.original.Outlook || j.a.body.Get() != j.original.Reflection
}
func (j *journalSession) edited() {
	j.typing()
	j.a.dirty = j.a.input.Peek() != j.original.Outlook || j.a.body.Peek() != j.original.Reflection
	j.copyRequest++
	j.status.Set("")
}
func (j *journalSession) composing() bool {
	return j.fields[0].composing() || j.fields[1].composing()
}
func (j *journalSession) labels() [2]string {
	return [2]string{"展望", j.span.name + "报"}
}

// The year containing Thursday owns a week. Its actual date range can
// include days on either side of New Year, so spell out both years then.
func journalHeading(p period) (string, string) {
	last := p.end.AddDate(0, 0, -1)
	if p.unit == "week" {
		year, n := p.start.ISOWeek()
		title := fmt.Sprintf("%d 年第 %d 周", year, n)
		layout := "1 月 2 日"
		if p.start.Year() != last.Year() {
			layout = "2006 年 1 月 2 日"
		}
		return title, p.start.Format(layout) + "  –  " + last.Format(layout)
	}
	return p.label(), p.start.Format("1 月 2 日") + "  –  " + last.Format("1 月 2 日")
}
func (j *journalSession) focus(i int) {
	if j.composing() {
		return
	}
	j.active.Set(i)
	if j.reading.Peek() {
		j.scroll.Focus(ui.FocusOptions{PreventScroll: true})
		j.anchors[i].ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
		return
	}
	if e := j.fields[i].editor; e != nil {
		e.Focus()
	}
}

func (j *journalSession) togglePreview() {
	if j.composing() {
		return
	}
	next := !j.reading.Peek()
	j.status.Set("")
	j.reading.Set(next)
	ui.Current().Post(func() {
		if j.a.modal.Peek() != "week" || j.reading.Peek() != next {
			return
		}
		if next {
			j.scroll.Focus(ui.FocusOptions{PreventScroll: true})
		} else {
			j.focus(j.active.Peek())
		}
	})
}

func (j *journalSession) bringTray() {
	if j.composing() || j.reading.Peek() {
		return
	}
	before := j.a.body.Peek()
	after := j.a.reviewText()
	j.focus(1)
	if before == after {
		j.status.Set("暂存内容已在" + j.span.name + "报中")
		return
	}
	// reviewText only appends. A native edit creates one undo step and
	// leaves the user's selection in the outlook completely untouched.
	end := utf8.RuneCountInString(before)
	j.fields[1].editor.ReplaceText(end, end, strings.TrimPrefix(after, before))
	j.edited()
}
func (j *journalSession) copyDraft() {
	if j.composing() {
		return
	}
	title, dates := journalHeading(j.span)
	doc := "# " + title + "\n" + dates + "\n\n## 展望\n\n" + j.a.input.Peek() + "\n\n## " + j.span.name + "报\n\n" + j.a.body.Peek()
	j.copyRequest++
	request := j.copyRequest
	j.status.Set("正在复制…")
	ui.Current().WriteClipboardThen(doc, func(err error) {
		if request != j.copyRequest {
			return
		}
		if err != nil {
			j.status.Set("复制失败，请手动选择正文")
			return
		}
		j.status.Set("已复制手记草稿")
	})
}

func (j *journalSession) measure() proseLayout {
	size := ui.Current().Size().Get()
	return j.a.proseMeasure(size.Width, size.Height)
}

func (j *journalSession) header(l proseLayout) {
	pad, back := s.Padding(16, 22), "返回"
	if l.narrow || l.short {
		pad, back = s.Padding(10, 9), ""
	}
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4), s.Align(s.Center), pad, j.a.proseChrome(j.quiet, .86, .40)).Children(func() {
		writingButton("关闭", "arrow-left", back, "Esc", j.a.cancelModal)
		if !l.narrow {
			writingRule(true)
		}
		ui.ButtonBase().Label("手记模板").Tooltip("预览、编辑或追加手记模板").KeepFocus().OnClick(j.templates.show).Style(s.Gap(5), s.Padding(5), s.MinWidth(0), s.Radius(7), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).Children(func() {
			if !l.narrow {
				writingIcon("calendar-range", 15, gray)
			}
			ui.Text(j.span.name+"手记").Style(s.FontSize(13), s.TextColor(gray), s.MaxLines(1))
			writingIcon("chevron-down", 12, gray)
			if l.narrow {
				ui.Text(func() string {
					if j.changed() {
						return "•"
					}
					return ""
				}).Style(s.TextColor(deep), s.FontSize(13))
			}
		})
		spacer()
		if l.narrow {
			ui.DynamicOn(j.active.Get, func(i int) {
				icon := "arrow-down"
				if i == 1 {
					icon = "arrow-up"
				}
				writingButton("跳到"+j.labels()[1-i], icon, "", "", func() { j.focus(1 - i) })
			})
		}
		ui.DynamicOn(j.reading.Get, func(reading bool) {
			if reading {
				writingButton("编辑正文", "square-pen", "", "⇧ ⌘ R", j.togglePreview)
			} else {
				writingButton("阅读预览", "book-open", "", "⇧ ⌘ R", j.togglePreview)
			}
		})
		if n := len(j.a.field.Tray); n > 0 {
			label := fmt.Sprintf("带入暂存的 %d 条", n)
			caption := label
			if l.narrow {
				caption = ""
			}
			writingButton(label, "tray", caption, "", j.bringTray).Hidden(j.reading)
		}
		if !l.tiny {
			writingButton("手记文件", "file-text", "", "", j.asFile)
		}
		writingButton("保存手记", "save", "保存", "⌘ S", j.a.saveWeek).
			Style(s.Padding(0, 11), s.Background(whiteTint(violet, .13)), s.Hover(s.Background(whiteTint(violet, .24))))
	})
}

func (j *journalSession) document() {
	j.scroll = ui.ScrollView().Focusable().FocusRing(false).Label("手记正文").Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(0), s.Align(s.Center))
	j.scroll.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(780), s.NoShrink(true), s.Dynamic(func() s.Attr {
			size := ui.Current().Size().Get()
			l := j.a.proseMeasure(size.Width, size.Height)
			top := min(float32(84), max(24, (size.Height-570)*.20))
			pad, gap := float32(34), float32(30)
			if l.narrow {
				top, pad, gap = min(top, 38), 20, 22
			}
			if l.short || j.a.field.Settings.Compact {
				top, gap = 15, 18
			}
			return s.Of(s.Padding(top, pad, 90, pad), s.Gap(gap))
		})).Children(func() {
			title, dates := journalHeading(j.span)
			ui.Column().Style(s.NoShrink(true), s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Text(title).Style(s.TextColor(ink), s.FontWeight(s.Semibold), s.LineHeight(1.3), s.Dynamic(func() s.Attr {
					return s.FontSize(j.measure().title)
				}))
				ui.Text(dates).Style(s.FontSize(14), s.LineHeight(1.45), s.TextColor(gray))
			})
			for i, label := range j.labels() {
				if i == 1 {
					writingRule(false)
				}
				j.section(i, label)
			}
		})
	})
}

func (j *journalSession) section(i int, label string) {
	d := &j.fields[i]
	placeholder := "想把时间留给什么？"
	if i == 1 {
		placeholder = "实际发生了什么？"
	}
	j.anchors[i] = ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(13))
	j.anchors[i].Children(func() {
		ui.Text(label).Style(s.TextColor(ink), s.FontSize(20), s.LineHeight(1.45), s.FontWeight(s.Semibold), s.Cursor(s.CursorText)).OnClick(func() { j.focus(i) })
		var parser writingParser
		editor := ui.TextAreaBase(d.text).Lines(3, 1<<20).Placeholder(placeholder).
			TextRanges(func() []ui.TextRange { highlights, _ := parser.markup(d.text.Get()); return highlights }).
			OnChange(j.edited).OnTextKey(func(key ui.TextKey) bool {
			if key.Key == ui.KeyTab && (i == 0 && key.Mods == 0 || i == 1 && key.Mods == ui.Shift) {
				j.focus(1 - i)
				return true
			}
			return j.a.writingKey(d, key)
		})
		d.editor = sheetArea(editor)
		d.editor.Label(label).OnFocus(func(focus bool) {
			if focus {
				j.active.Set(i)
			}
		}).FocusRing(false).Hidden(j.reading).
			Style(s.Width(s.Fill), s.MinHeight(0), s.MinWidth(0), s.NoShrink(true), s.Padding(0), s.TextColor(body),
				s.Dynamic(func() s.Attr { l := j.measure(); return s.Of(s.FontSize(l.size), s.LineHeight(l.leading)) }))
		if i == 0 {
			d.editor.Focus(ui.FocusOptions{PreventScroll: true})
		}
		ui.Dynamic(func() {
			if !j.reading.Get() {
				return
			}
			if strings.TrimSpace(d.text.Get()) == "" {
				ui.Text("尚未记录").Style(s.FontSize(16), s.TextColor(dim))
				return
			}
			l := j.measure()
			markdown.View(d.text, readingOptions(l.size, l.leading))
		})
	})
}

func (j *journalSession) notice() {
	ui.Dynamic(func() {
		msg := j.a.formError.Get()
		if msg == "" {
			msg = j.a.readErr
		}
		status := j.status.Get()
		if msg == "" && status == "" {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.MaxWidth(780), s.NoShrink(true), s.Padding(8, 20, 0, 20), s.Wrap(true), s.Gap(8)).Children(func() {
			if msg != "" {
				ui.Text(msg).Style(s.Grow(1), s.MinWidth(0), s.TextColor(colors["orange"]), s.FontSize(12.5), s.LineHeight(1.45), s.MaxLines(4)).TooltipTruncated()
				writingButton("复制草稿", "copy", "复制草稿", "", j.copyDraft).Style(s.Background(white))
			}
			if status != "" {
				ui.Text(status).Style(s.FontSize(12), s.TextColor(gray))
			}
		})
	})
}

func (j *journalSession) navigation() {
	for i, label := range j.labels() {
		writingButton("跳到"+label, "", label, "Tab", func() { j.focus(i) }).Style(s.Dynamic(func() s.Attr {
			if j.active.Get() == i {
				return s.Background(insetColor)
			}
			return s.Of()
		}))
	}
}

func (j *journalSession) footer(l proseLayout) {
	pad := s.Padding(12, 24, 23, 24)
	if l.narrow || l.short {
		pad = s.Padding(8, 8, 11, 8)
	}
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Justify(s.Center), pad, j.a.proseChrome(j.quiet, .93, .52)).Children(func() {
		if !l.narrow {
			ui.Row().Style(s.Width(0), s.Grow(1), s.Gap(3)).Children(j.navigation)
		}
		ui.DynamicOn(j.reading.Get, func(reading bool) {
			if reading {
				if l.narrow {
					j.navigation()
					spacer()
				}
				writingButton("返回编辑", "square-pen", "返回编辑", "⇧ ⌘ R", j.togglePreview).Style(s.Background(white))
				return
			}
			j.a.versionButton(func() versionTarget { return versionTarget{key: j.span.key(), journal: j} })
			j.a.proseTools(l.narrow, func() *sheetDraft {
				if j.composing() {
					return nil
				}
				return &j.fields[j.active.Peek()]
			})
		})
		if !l.narrow {
			ui.Row().Style(s.Width(0), s.Grow(1), s.Justify(s.End), s.Gap(12)).Children(func() {
				if !j.a.field.Settings.HideCounts {
					ui.Text(func() string {
						total := utf8.RuneCountInString(j.a.input.Get()) + utf8.RuneCountInString(j.a.body.Get())
						return fmt.Sprintf("%d 字符", total)
					}).Style(s.FontSize(12), s.TextColor(gray), s.MaxLines(1))
				}
				ui.Text(func() string {
					if j.changed() {
						return "未保存"
					}
					return ""
				}).Style(s.FontSize(12), s.TextColor(gray), s.MaxLines(1))
			})
		}
	})
}
