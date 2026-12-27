package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Period templates contain two independent, append-only fragments. Opening
// a journal never materializes its outline without a deliberate insertion.
type periodTemplates struct {
	journal                        *journalSession
	original                       Journal
	text                           [2]*ui.Signal[string]
	active                         *ui.Signal[int]
	open, preview, failed, confirm *ui.Signal[bool]
	applyOnce                      bool
	status                         *ui.Signal[string]
	editor                         *ui.TextAreaElement
}

func (j *journalSession) templateControls() *periodTemplates {
	t := &periodTemplates{journal: j, original: j.a.field.journalTemplate(j.span.unit),
		failed: ui.NewSignal(false), confirm: ui.NewSignal(false), active: ui.NewSignal(0), open: ui.NewSignal(false), preview: ui.NewSignal(true), status: ui.NewSignal("")}
	t.text = [2]*ui.Signal[string]{ui.NewSignal(t.original.Outlook), ui.NewSignal(t.original.Reflection)}
	ui.Dialog(t.open, t.view)
	ui.Watch(t.open.Get, func(open, prev bool) {
		if !open && prev {
			if !t.applyOnce && t.values() != t.original {
				t.open.Set(true)
				t.confirm.Set(true)
				return
			}
			t.applyOnce = false
			j.a.dirty = ui.Untrack(j.changed)
		}
	})
	return t
}

func (t *periodTemplates) show() {
	if t.journal.composing() {
		return
	}
	t.active.Set(t.journal.active.Peek())
	t.preview.Set(true)
	t.status.Set("")
	t.open.Set(true)
}

func (t *periodTemplates) values() Journal {
	return Journal{Outlook: t.text[0].Peek(), Reflection: t.text[1].Peek()}
}

func (t *periodTemplates) context() templateContext {
	period := t.journal.span
	label, _ := journalHeading(period)
	return templateContext{reference: period.start, today: t.journal.a.today, unit: period.unit, title: label}
}

func (t *periodTemplates) save() {
	if t.editor != nil && t.editor.Composing() {
		return
	}
	j := t.journal
	a := j.a
	unit := j.span.unit
	value := t.values()
	if a.field.journalTemplate(unit) != t.original {
		t.failed.Set(true)
		t.status.Set("手记模板已有变化，请先复制提纲")
		return
	}
	next := a.field.clone()
	if value == journalTemplateDefault(unit) {
		delete(next.JournalTemplates, unit)
	} else {
		if next.JournalTemplates == nil {
			next.JournalTemplates = map[string]Journal{}
		}
		next.JournalTemplates[unit] = value
	}
	if err := a.publishEdit(next); err != nil {
		t.failed.Set(true)
		t.status.Set(err.Error())
		return
	}
	t.original = value
	t.failed.Set(false)
	a.dirty = ui.Untrack(j.changed)
	t.status.Set("模板已保存，当前手记内容未改动。")
}

func (t *periodTemplates) reset() {
	if t.editor != nil && t.editor.Composing() {
		return
	}
	original := journalTemplateDefault(t.journal.span.unit)
	index := t.active.Peek()
	value := [2]string{original.Outlook, original.Reflection}[index]
	if t.editor != nil {
		t.editor.ReplaceText(0, utf8.RuneCountInString(t.text[index].Peek()), value)
	} else {
		t.text[index].Set(value)
	}
	t.journal.a.dirty = ui.Untrack(t.journal.changed) || t.values() != t.original
	t.status.Set("已恢复当前段的默认提纲，保存模板后生效。")
}

func starterAppend(before, addition string) string {
	if before == "" || addition == "" {
		return addition
	}
	newline := "\n"
	if strings.HasSuffix(before, "\r\n") {
		newline = "\r\n"
	}
	if strings.HasSuffix(before, newline+newline) {
		return addition
	}
	if strings.HasSuffix(before, newline) {
		return newline + addition
	}
	return newline + newline + addition
}

// Replace an empty range only. Existing text, even a current selection,
// stays intact and native undo can remove the entire insertion in one step.
func appendStarter(doc *sheetDraft, addition string) bool {
	if doc.editor == nil || doc.composing() || strings.TrimSpace(addition) == "" {
		return false
	}
	before := doc.text.Peek()
	end := utf8.RuneCountInString(before)
	suffix := starterAppend(before, addition)
	doc.editor.ReplaceText(end, end, suffix)
	// TextArea normalizes CRLF in pasted text. Preserve explicit line
	// endings in both the original note and the appended source while
	// retaining the single native insertion as the undo boundary.
	if value := before + suffix; doc.text.Peek() != value {
		doc.text.Set(value)
	}
	return true
}

func (t *periodTemplates) insert() {
	j := t.journal
	if j.composing() || t.editor != nil && t.editor.Composing() {
		return
	}
	i := t.active.Peek()
	text := t.context().expand(t.text[i].Peek())
	if !appendStarter(&j.fields[i], text) {
		t.status.Set("请先填写提纲")
		return
	}
	j.reading.Set(false)
	j.active.Set(i)
	j.edited()
	t.applyOnce = true
	t.open.Set(false)
	ui.Current().Post(func() {
		if j.a.modal.Peek() == "week" {
			j.focus(i)
		}
	})
}

func (t *periodTemplates) view(panel ui.Element) {
	j := t.journal
	size := ui.Current().Size()
	panel.Label("周期提纲").Style(s.MinWidth(0), s.MinHeight(0), s.MaxWidth(760), s.Background(page), s.BorderColor(border), s.Padding(14), s.Gap(10), s.Dynamic(func() s.Attr {
		v := size.Get()
		return s.Of(s.Width(s.Px(max(238, v.Width-24))), s.Height(s.Px(min(580, max(235, v.Height-30)))))
	}))
	ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.NoShrink(true)).Children(func() {
		ui.Text(j.span.name+"手记模板").Style(s.TextColor(ink), s.FontSize(17), s.FontWeight(s.Semibold))
		spacer()
		ui.DynamicOn(t.failed.Get, func(failed bool) {
			if failed {
				writingButton("复制手记模板", "copy", "复制", "", func() {
					raw, _ := json.MarshalIndent(map[string]map[string]Journal{"journalTemplates": {j.span.unit: t.values()}}, "", "  ")
					ui.Current().WriteClipboardThen(string(raw), func(err error) {
						if err != nil {
							t.status.Set("复制失败，请手动选择提纲")
							return
						}
						t.status.Set("已复制两个提纲")
					})
				})
			}
		})
		writingButton("关闭手记模板", "x", "", "Esc", func() { t.open.Set(false) })
	})
	ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.NoShrink(true)).Children(func() {
		for i, label := range j.labels() {
			templateChoice(label+"提纲", func() bool { return t.active.Get() == i }, func() {
				if t.editor != nil && t.editor.Composing() {
					return
				}
				t.active.Set(i)
				t.status.Set("")
			}, true)
		}
		spacer()
		ui.DynamicOn(t.preview.Get, func(preview bool) {
			if preview {
				writingButton("编辑提纲", "square-pen", "编辑", "", func() { t.preview.Set(false) })
			} else {
				writingButton("预览提纲", "book-open", "预览", "", func() {
					if t.editor == nil || !t.editor.Composing() {
						t.preview.Set(true)
					}
				})
			}
		})
	})
	writingRule(false)
	ui.Dialog(t.confirm, func(panel ui.Element) {
		panel.Style(s.MinWidth(0), s.Width(s.Fill), s.MaxWidth(380), s.Padding(18), s.Background(writingRaised(white)), s.BorderColor(border), s.Radius(12), s.Gap(14))
		sub("手记模板尚未保存，放弃修改会恢复到上次保存的提纲。")
		row(func() {
			button("继续改提纲", func() { t.confirm.Set(false) }, true).Focus()
			button("放弃提纲修改", func() {
				t.text[0].Set(t.original.Outlook)
				t.text[1].Set(t.original.Reflection)
				t.confirm.Set(false)
				t.open.Set(false)
			}, false)
		})
	})
	ui.DynamicOn(t.active.Get, func(i int) {
		ui.DynamicOn(t.preview.Get, func(show bool) {
			if show {
				ui.ScrollView().Label("提纲预览").Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(0), s.Padding(12), s.Background(paper), s.Radius(10)).Children(func() {
					markdown.View(func() string {
						src := t.text[i].Get()
						if strings.TrimSpace(src) == "" {
							return "提纲为空，可先点编辑。"
						}
						return t.context().expand(src)
					}, readingOptions(16, 1.65))
				})
				return
			}
			var parser writingParser
			ed := ui.TextAreaBase(t.text[i]).OnChange(func() {
				t.status.Set("")
				j.a.dirty = ui.Untrack(j.changed) || t.values() != t.original
			}).Placeholder("写下希望每次保留的提纲…").TextRanges(func() []ui.TextRange {
				ranges, _ := parser.markup(t.text[i].Get())
				return ranges
			})
			t.editor = ed
			ui.OnCleanup(func() {
				if t.editor == ed {
					t.editor = nil
				}
			})
			ed.Label("手记提纲正文").Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(0), s.Background(paper), s.Padding(12), s.FontSize(16), s.TextColor(body), s.LineHeight(1.65), s.Radius(10)).Focus()
			starterTokens(func(token string) {
				if ed.Composing() {
					return
				}
				_, at := ed.TextSelection()
				ed.ReplaceText(at, at, token)
				ed.Focus()
			})
		})
	})
	ui.Text(func() string {
		if msg := t.status.Get(); msg != "" {
			return msg
		}
		return "追加只改当前手记草稿。要在下次沿用，请另存模板。"
	}).Style(s.Width(s.Fill), s.NoShrink(true), s.FontSize(12.5), s.TextColor(gray), s.LineHeight(1.5), s.MaxLines(3)).TooltipTruncated()
	row(func() {
		templateAction("恢复默认", t.reset, false, true)
		templateAction("保存模板", t.save, false, true)
		spacer()
		ui.DynamicOn(t.active.Get, func(i int) {
			templateAction("追加到"+j.labels()[i], t.insert, true, true)
		})
	})
}

func starterTokens(insert func(string)) {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4), s.Wrap(true)).Children(func() {
		for _, key := range starterFields {
			writingButton("插入"+key, "", strings.Trim(key, "{}"), "", func() { insert(key) }).Style(s.Background(insetColor))
		}
	})
}

func (doc *textBuffer) addVariable(key string) {
	if doc.st.Composing() {
		return
	}
	src := doc.st.Buffer.String()
	at := templateMarker(src, tplBody)
	if at < 0 {
		return
	}
	newline := strings.IndexByte(src[at:], '\n')
	pos := ui.Untrack(doc.st.Cursor)
	if newline < 0 {
		pos = len(src)
		key = "\n" + key
	} else if pos <= at+newline {
		pos = len(src)
	}
	doc.st.Select(pos, pos)
	doc.st.Insert(key)
}

func (a *state) starterButtons(ts *textSession, doc *textBuffer, wide bool) {
	sub(fmt.Sprintf("变量仅在 %s 后的提纲中展开，已有正文保持原样。", tplBody))
	starterTokens(func(key string) {
		if templateMarker(doc.st.Buffer.String(), tplBody) < 0 {
			ts.message.Set("请先插入正文占位符")
			return
		}
		doc.addVariable(key)
		if wide {
			doc.mounted.Focus()
		} else {
			ts.preview.Set(false)
		}
	})
}
