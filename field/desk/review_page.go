package main

import (
	"fmt"
	"maps"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

type reviewSize struct{ single, tiny, compact bool }

func (r *reviewSession) size() reviewSize { return reviewMeasurement(r.a) }
func reviewMeasurement(a *state) reviewSize {
	v := ui.Current().Size().Get()
	return reviewSize{single: v.Width < 820, tiny: v.Width < 570, compact: v.Height < 640 || a.field.Settings.Compact}
}

func (r *reviewSession) page() {
	ui.Column().Role(ui.RoleDialog).Label("每周回顾").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0),
		s.Background(paper), s.Align(s.Center)).Children(func() {
		ui.Watch(r.changed, func(dirty, _ bool) { r.a.dirty = dirty })
		r.shortcuts()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center)).Children(func() {
			ui.DynamicOn(func() bool { return r.carry.editor.Get() != nil }, func(deciding bool) {
				if deciding {
					r.carryHeader()
				} else {
					ui.DynamicOn(r.size, r.header)
				}
			})
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1200), s.MinHeight(0), s.Height(0), s.Grow(1), s.Dynamic(func() s.Attr {
				l := r.size()
				if l.tiny {
					return s.Padding(0, 12)
				}
				if l.compact || l.single {
					return s.Padding(0, 20)
				}
				return s.Padding(22, 28, 10, 28)
			})).Children(func() {
				r.compose()
				ui.DynamicOn(func() bool { return r.stage.Get() == reviewRead && r.carry.editor.Get() == nil }, func(reading bool) {
					if reading {
						r.preview()
					}
				})
			})
			r.notices()
			ui.DynamicOn(r.carry.editor.Get, func(e *carryEditor) {
				if e != nil {
					r.carryFooter(e)
				} else {
					ui.DynamicOn(r.size, r.footer)
				}
			})
		})
	})
}

func (r *reviewSession) shortcuts() {
	for _, cmd := range []ui.Modifiers{ui.Ctrl, ui.Super} {
		ui.Shortcut(cmd, ui.KeyS, r.save)
		ui.Shortcut(cmd, ui.KeyF, func() {
			if r.carry.editor.Peek() != nil || r.stage.Peek() == reviewRead || r.composing() {
				return
			}
			r.writing.Set(false)
			ui.Current().Post(func() {
				if r.a.modal.Peek() == "review" && r.searchBox != nil {
					r.searchBox.Focus()
				}
			})
		})
		ui.Shortcut(cmd, ui.KeyEnter, func() {
			if e := r.carry.editor.Peek(); e != nil {
				r.applyDecision(e)
				return
			}
			r.move(r.stage.Peek() + 1)
		})
		ui.Shortcut(cmd|ui.Shift, ui.KeyEnter, func() { r.move(r.stage.Peek() - 1) })
	}
}

func reviewCaption(label string, sz float32, color col, weight s.Weight) ui.Element {
	return ui.Text(label).Style(s.FontSize(sz), s.TextColor(color), s.FontWeight(weight), s.MaxLines(1), s.MinWidth(0)).TooltipTruncated()
}
func reviewPill(label string, active func() bool, action func()) ui.Element {
	return ui.ButtonBase().Label(label).Role(ui.RoleTab).Selected(active).
		Style(s.Height(32), s.MinWidth(0), s.Padding(0, 10), s.Radius(9), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(insetColor)), s.Checked(s.Background(whiteTint(violet, .13)))).
		OnClick(action).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Medium), s.MaxLines(1), s.Dynamic(func() s.Attr {
			if active() {
				return s.TextColor(deep)
			}
			return s.TextColor(gray)
		}))
	})
}
func reviewSpace(fn func()) {
	ui.Row().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Children(fn)
}

func (r *reviewSession) header(l reviewSize) {
	steps := func() {
		ui.Row().Role(ui.RoleTabList).Label("回顾步骤").Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true), s.Justify(s.Center)).Children(func() {
			for i, label := range []string{"回顾本周", "展望下周", "校阅"} {
				if i > 0 {
					writingIcon("chevron-right", 13, dim)
				}
				reviewPill(label, func() bool { return i == r.stage.Get() }, func() { r.move(i) })
			}
		})
	}
	pad := s.Padding(16, 22)
	if l.single || l.compact {
		pad = s.Padding(9, 10)
	}
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), pad, s.Align(s.Center), s.Gap(6)).Children(func() {
		reviewSpace(func() {
			writingButton("退出回顾", "arrow-left", "", "Esc", r.a.cancelModal)
			if !l.tiny {
				writingRule(true)
			}
			reviewCaption("周回顾", 14, body, s.Medium)
		})
		if !l.single {
			steps()
		}
		reviewSpace(func() {
			spacer()
			ui.Text(func() string {
				if r.changed() {
					return "•"
				}
				return ""
			}).Style(s.TextColor(deep), s.FontSize(15))
			writingButton("保存并退出", "save", "保存", "⌘ S", r.save).Style(s.Padding(0, 11), s.Background(whiteTint(violet, .13)), s.Hover(s.Background(whiteTint(violet, .24))))
		})
	})
	if l.single {
		steps()
		ui.Box().Style(s.Height(10), s.NoShrink(true))
	}
}

// Keep both editors alive behind the steps and on a narrow screen. Changes
// of week material, including tray toggles, must never reset the text undo.
func (r *reviewSession) compose() {
	size := ui.Current().Size()
	single := func() bool { return size.Get().Width < 820 }
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(0), s.Grow(1), s.Height(0)).Hidden(func() bool { return r.stage.Get() == reviewRead && r.carry.editor.Get() == nil }).Children(func() {
		ui.Column().Style(s.Height(s.Fill), s.MinWidth(0), s.Gap(10), s.Dynamic(func() s.Attr {
			if single() {
				return s.Of(s.Width(s.Fill), s.Padding(0, 2))
			}
			return s.Of(s.Width(s.Percent(44)), s.Padding(0, 26, 0, 0))
		})).Hidden(func() bool {
			return r.stage.Get() == reviewRead || single() && (r.writing.Get() || r.carry.editor.Get() != nil)
		}).Disabled(func() bool { return r.carry.editor.Get() != nil }).Children(func() {
			r.sources()
		})
		ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(edge), s.NoShrink(true)).Hidden(func() bool { return single() || r.stage.Get() == reviewRead })
		ui.Column().Style(s.Width(0), s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.Dynamic(func() s.Attr {
			if single() {
				return s.Padding(0, 7)
			}
			return s.Padding(0, 12, 0, 38)
		})).Hidden(func() bool { return single() && !r.writing.Get() && r.carry.editor.Get() == nil }).Children(func() {
			for i := range r.drafts {
				r.editor(i)
			}
			ui.DynamicOn(r.carry.editor.Get, r.inspector)
		})
	})
	if r.carry.editor.Peek() == nil && r.stage.Peek() != reviewRead && (size.Peek().Width >= 820 || r.writing.Peek()) {
		r.drafts[r.stage.Peek()].editor.Focus(ui.FocusOptions{PreventScroll: true})
	}
}

func (r *reviewSession) editor(i int) {
	d := &r.drafts[i]
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(14)).Hidden(func() bool { return r.stage.Get() != i || r.carry.editor.Get() != nil }).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center)).Children(func() {
			writingIcon("calendar-range", 15, gray)
			year, _ := r.period(i).start.ISOWeek()
			reviewCaption(fmt.Sprintf("%d  ·  %s", year, r.period(i).label()), 13, gray, s.Regular)
		})
		ui.Text(r.name(i)).Style(s.FontWeight(s.Semibold), s.TextColor(ink), s.Dynamic(func() s.Attr {
			if r.size().tiny {
				return s.FontSize(26)
			}
			return s.FontSize(31)
		}))
		hint := "这周发生了什么？"
		if i == reviewPlan {
			hint = "下周想把时间留给什么？"
		}
		var parser writingParser
		editor := ui.TextAreaBase(d.text).Placeholder(hint).OnChange(r.edited).
			TextRanges(func() []ui.TextRange { ranges, _ := parser.markup(d.text.Get()); return ranges }).
			OnTextKey(func(k ui.TextKey) bool { return r.a.writingKey(d, k) })
		d.editor = sheetArea(editor)
		d.editor.Label(r.name(i)).OnFocus(func(on bool) {
			if on {
				r.writing.Set(true)
			}
		}).FocusRing(false).
			Style(s.Width(s.Fill), s.Grow(1), s.Height(0), s.MinHeight(0), s.MinWidth(0), s.Padding(2), s.TextColor(body), s.Dynamic(func() s.Attr {
				v := ui.Current().Size().Get()
				layout := r.a.proseMeasure(v.Width, v.Height)
				return s.Of(s.FontSize(layout.size), s.LineHeight(layout.leading))
			}))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.NoShrink(true), s.Padding(0, 0, 8, 0)).Children(func() {
			r.a.proseTools(true, func() *sheetDraft {
				if r.composing() {
					return nil
				}
				return d
			})
		})
	})
}
func (r *reviewSession) preview() {
	ui.ScrollView().Focusable().FocusRing(false).Label("校阅手记").
		Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(0), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(760), s.Gap(19), s.NoShrink(true), s.Padding(8, 13, 60, 13)).Children(func() {
			for i := range r.drafts {
				if i > 0 {
					writingRule(false)
				}
				ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center)).Children(func() {
					reviewCaption(r.name(i), 21, ink, s.Semibold)
					spacer()
					writingButton("修改"+r.name(i), "square-pen", "修改", "", func() {
						r.move(i)
						r.showWriting(true)
					})
				})
				title, dates := journalHeading(r.period(i))
				ui.Text(title+"    "+dates).Style(s.FontSize(13), s.TextColor(gray), s.LineHeight(1.45))
				if strings.TrimSpace(r.drafts[i].text.Peek()) == "" {
					ui.Text("尚未记录").Style(s.FontSize(16), s.TextColor(dim))
				} else {
					markdown.View(r.drafts[i].text, readingOptions(17, 1.74))
				}
			}
			ui.Dynamic(r.carrySummary)
		})
	}).Focus()
}
func (r *reviewSession) showWriting(on bool) {
	if r.composing() {
		return
	}
	r.writing.Set(on)
	if on {
		ui.Current().Post(func() {
			if r.a.modal.Peek() == "review" && r.stage.Peek() < reviewRead {
				r.drafts[r.stage.Peek()].editor.Focus()
			}
		})
	}
}
func (r *reviewSession) notices() {
	ui.Dynamic(func() {
		msg := r.a.formError.Get()
		if msg == "" {
			msg = r.a.readErr
		}
		note := r.message.Get()
		if msg == "" && note == "" {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.MaxWidth(1152), s.Padding(6, 16), s.Align(s.Center), s.Gap(8), s.NoShrink(true), s.Wrap(true)).Children(func() {
			if msg != "" {
				ui.Text(msg).Style(s.FontSize(13), s.TextColor(colors["orange"]), s.MinWidth(150), s.Width(0), s.Grow(1), s.LineHeight(1.4), s.MaxLines(3)).TooltipTruncated()
				writingButton("复制草稿", "copy", "复制草稿", "", r.copy)
			}
			if note != "" {
				reviewCaption(note, 12.5, gray, s.Regular)
			}
		})
	})
}
func (r *reviewSession) footer(l reviewSize) {
	pad := s.Padding(14, 24, 22, 24)
	if l.single || l.compact {
		pad = s.Padding(9, 10)
	}
	ui.Row().Style(s.Width(s.Fill), s.MaxWidth(1200), pad, s.Gap(5), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.DynamicOn(r.stage.Get, func(i int) {
			if i > 0 {
				caption := "上一步"
				if l.tiny {
					caption = ""
				}
				writingButton("上一步", "arrow-left", caption, "⇧ ⌘ ↵", func() { r.move(i - 1) })
			}
			if l.single && i != reviewRead {
				ui.DynamicOn(r.writing.Get, func(on bool) {
					if on {
						writingButton("查看素材", "layers", "素材", "⌘ F", func() { r.showWriting(false) })
					} else {
						writingButton("编辑"+r.name(i), "square-pen", "写"+[]string{"周报", "展望"}[i], "", func() { r.showWriting(true) })
					}
				})
			} else if !l.single && i != reviewRead && !r.a.field.Settings.HideCounts {
				ui.Text(func() string { return fmt.Sprintf("%d 字符", utf8.RuneCountInString(r.drafts[i].text.Get())) }).Style(s.FontSize(12), s.TextColor(gray))
			}
			spacer()
			if i == reviewRead {
				writingButton("完成回顾", "check-check", "完成回顾", "⌘ S", r.save).Style(s.Background(whiteTint(violet, .2)))
			} else {
				title := []string{"展望下周", "校阅手记"}[i]
				writingButton("下一步", "arrow-right", title, "⌘ ↵", func() { r.move(i + 1) }).Style(s.Background(insetColor))
			}
		})
	})
}

// Share a single line index across all visible material rows as the user
// edits. A checkmark reflects the actual draft, including native undo.
func (r *reviewSession) lineIndex() *ui.Memo[map[string]bool] {
	return ui.NewMemoFunc(func() map[string]bool {
		i := r.stage.Get()
		if i >= reviewRead {
			return nil
		}
		return reviewLines(r.drafts[i].text.Get())
	}, maps.Equal)
}
