package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

// A template can be edited while an unsaved Markdown document remains live.
type textSession struct {
	fileOrigin                      *sourceSession
	raw                             *ui.Signal[bool]
	library                         *templateLibrary
	prose                           *proseDraft
	base                            Entry
	definitions, creating, wasDirty bool
	kind                            *ui.Signal[string]
	drafts                          map[string]*textBuffer
	preview                         *ui.Signal[bool]
	message                         *ui.Signal[string]
	failed                          *ui.Signal[bool]
	copyStatus                      *ui.Signal[string]
	copyRequest                     uint64
	parent                          *textSession
}

type textBuffer struct {
	st               *editor.State
	mounted          ui.Element
	source, original string
	cursor           int
}

func newTextSession(kind string, definitions bool) *textSession {
	if !slices.Contains(kinds, kind) {
		kind = "track"
	}
	return &textSession{raw: ui.NewSignal(true), kind: ui.NewSignal(kind), definitions: definitions, drafts: map[string]*textBuffer{},
		preview: ui.NewSignal(false), message: ui.NewSignal(""), failed: ui.NewSignal(false), copyStatus: ui.NewSignal("")}
}

func (a *state) textBuffer(source, text string, titleAt int) *textBuffer {
	buf := editor.NewBuffer(text)
	buf.SetLanguage(editor.LanguageFor("cal.md"))
	theme := &editor.Theme{Background: page, Text: ink, LineNumber: dim, ActiveLineNumber: body,
		ActiveLine: whiteTint(violet, .07), Selection: violet.Alpha(.22), InactiveSelection: violet.Alpha(.12)}
	if isLightPalette() {
		theme.ActiveLine = page.Mix(violet, .055)
		theme.ActiveLineGutter = theme.ActiveLine
		theme.LineNumber = gray
		theme.Selection = violet.Alpha(.20)
		theme.InactiveSelection = violet.Alpha(.09)
		theme.MatchingBracket = deep
		theme.Occurrence = violet.Alpha(.10)
	}
	for i := range theme.Tokens {
		theme.Tokens[i].Color = body
	}
	selected := theme.Selection.Over(theme.ActiveLine)
	theme.Cursor = writingForeground(deep, theme.ActiveLine)
	theme.Tokens[editor.TokenKeyword].Color = writingForeground(deep, selected)
	theme.Tokens[editor.TokenString].Color = ink
	theme.Tokens[editor.TokenComment].Color = writingForeground(gray.Mix(body, .32), selected)
	theme.Tokens[editor.TokenMeta].Color = theme.Tokens[editor.TokenKeyword].Color
	st := &editor.State{Buffer: buf, Theme: theme, Label: "Markdown 正文", SoftWrap: true, NoIndentGuides: true, NoFolding: true,
		NoAutoClose: true, NoScrollPastEnd: true, LineHeight: 1.75, Font: editor.Font{Size: 15}, GutterDigits: 2, GutterPadding: 12}
	st.OnInput = func(ev editor.InputEvent) bool {
		if ev.Kind == editor.InputKeyDown && ev.Mods == ui.Ctrl && !st.Composing() {
			switch ev.Key {
			case ui.KeyEnd:
				pos := st.Buffer.Len()
				st.Select(pos, pos)
				return true
			case ui.KeyHome:
				st.Select(0, 0)
				return true
			}
		}
		if ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyTab && ev.Mods & ^ui.Shift == 0 && !st.Composing() && a.modal.Peek() == "textEntry" {
			return a.textEdit.advanceField(ev.Mods&ui.Shift != 0)
		}
		if ev.Kind != editor.InputKeyDown || ev.Mods&(ui.Super|ui.Ctrl) == 0 || ev.Key != ui.KeyS {
			return false
		}
		if !st.Composing() {
			a.applyText(false)
		}
		return true
	}
	return &textBuffer{st: st, source: source, original: buf.String(), cursor: titleAt}
}

func (a *state) openTemplates(kind string) {
	session := a.newTemplateEditor(kind)
	if a.modal.Peek() == "textEntry" {
		_ = a.flushLocalDrafts()
		session.parent = a.textEdit
	}
	a.textEdit = session
	if session.parent == nil {
		a.open("templates")
	} else {
		a.dirty = false
		a.modal.Set("templates")
	}
}

func (a *state) editText(id string) {
	if a.field.entry(id) == nil {
		return
	}
	a.prepareExisting(id)
	a.textFromForm()
}

func (a *state) newText(kind string) {
	a.newEntry()
	a.kind.Set(kind)
	a.textFromForm()
}

// Hidden fields, identifiers, remote provenance and links are not owned by
// the template. The form remains the only mutation path for an entry.
func (a *state) formEntry() Entry {
	base := Entry{Kind: a.kind.Peek()}
	if prev := a.field.entry(a.editID); prev != nil {
		base = *prev
	}
	base.Title, base.Note, base.Next = a.input.Peek(), a.body.Peek(), a.next.Peek()
	if base.Kind == "track" {
		base.Group, base.Progress = a.group.Peek(), a.progress.Peek()
	}
	if (base.Kind == "activity" || base.Kind == "event") && (a.editID == "" || a.when.Peek() != strings.Replace(base.At, "T", " ", 1)) {
		base.At = strings.Replace(strings.TrimSpace(a.when.Peek()), " ", "T", 1)
	}
	a.reminder.apply(&base)
	return base
}

func (a *state) textFromForm() { a.textFromTemplate(a.field.templateFor(a.kind.Peek())) }

func (a *state) textFromTemplate(src string) {
	if !a.validEntryDate() {
		a.formError.Set("请先修正日期时间，再转到文本编辑。")
		return
	}
	if !a.reminder.valid() {
		a.formError.Set("请先修正回看或截止设置，再转到文本编辑。")
		return
	}
	a.formError.Set("")
	base := a.formEntry()
	create := a.editID == ""
	text, err := renderTemplateAt(base.Kind, src, base, create, a.today)
	if err != nil {
		a.formError.Set(err.Error())
		return
	}
	sess := newTextSession(base.Kind, false)
	sess.base, sess.creating, sess.wasDirty = base, create, a.dirty
	// Existing records open ready to append, safely past fixed header text.
	doc := a.textBuffer(src, text, -1)
	doc.cursor = doc.st.Buffer.Len()
	if create && base.Title == "" {
		// Offsets in the editor API are UTF-8 bytes. Resolve the title
		// location through the actual template, including custom prefixes.
		tmp := base
		tmp.Title = "__cal_title_cursor__"
		if hint, e := renderTemplate(tmp.Kind, src, tmp, true); e == nil {
			doc.cursor = strings.Index(hint, tmp.Title)
		}
	}
	sess.drafts[base.Kind] = doc
	a.textEdit = sess
	a.modal.Set("textEntry")
}

func (ts *textSession) dirty() bool {
	if ts.library != nil {
		return ts.library.dirty()
	}
	if c := ts.composer(); c != nil && c.changed() {
		return true
	}
	if ts.writing() {
		return ts.wasDirty || ts.prose.changed()
	}
	for _, doc := range ts.drafts {
		if doc.st.Buffer.String() != doc.original {
			return true
		}
	}
	return ts.wasDirty
}
func (ts *textSession) read() (Entry, error) {
	if ts.writing() {
		return ts.prose.read()
	}
	d := ts.drafts[ts.base.Kind]
	base := ts.base
	if ts.prose != nil {
		base = ts.prose.projected
	}
	return readTemplate(ts.base.Kind, d.source, d.value(), base)
}

func (a *state) applyText(enterWriting bool) {
	sess := a.textEdit
	if sess == nil || sess.composing() {
		return
	}
	if sess.fileOrigin != nil {
		sess.fileOrigin.finishWriting(true)
		return
	}
	if sess.definitions {
		a.saveTemplates(false)
		return
	}
	if sess.creating && enterWriting {
		if sess.prose == nil {
			a.promoteCreation(sess)
		}
		a.returnToProse(sess)
		return
	}
	if c := sess.composer(); c != nil && sess.writing() && !c.check() {
		return
	}
	entry, err := sess.read()
	if err != nil {
		if sess.writing() {
			sess.message.Set(err.Error())
			if p := sess.prose; strings.TrimSpace(p.sheet.title.Peek()) == "" {
				p.titleFocus = true
				p.reading.Set(false)
				if p.heading != nil {
					p.heading.Focus()
				}
			}
		} else {
			sess.message.Set("")
		}
		return
	}
	if sess.prose != nil && !sess.creating {
		current := a.field.entry(entry.ID)
		if current == nil || *current != sess.base || a.field.Bin[entry.ID] != "" {
			sess.failed.Set(true)
			sess.message.Set("这条记录已经变化，请先复制草稿")
			return
		}
	}
	if !sess.creating && a.field.entry(entry.ID) == nil {
		sess.failed.Set(true)
		sess.message.Set("这条记录已不在当前工作区")
		return
	}
	a.input.Set(entry.Title)
	a.body.Set(entry.Note)
	a.next.Set(entry.Next)
	a.progress.Set(entry.Progress)
	a.group.Set(entry.Group)
	if entry.Kind == "event" || entry.Kind == "activity" {
		a.when.Set(strings.Replace(entry.At, "T", " ", 1))
	}
	a.resetReminder(&entry)
	a.dirty = sess.dirty() || sess.creating && entry.Note != ""
	a.saveEntry()
	if sess == a.textEdit && (a.readErr != "" || a.formError.Peek() != "") {
		sess.failed.Set(true)
	}
}

func (a *state) saveTemplates(create bool) {
	sess := a.textEdit
	if sess == nil || !sess.definitions {
		return
	}
	if sess.library == nil {
		return
	}
	if sess.library.dirty() {
		candidate := a.field.clone()
		if err := sess.library.apply(&candidate); err != nil {
			sess.message.Set(err.Error())
			return
		}
		if !a.publishForm(candidate) {
			sess.failed.Set(true)
			return
		}
	}
	kind := sess.kind.Peek()
	selected := sess.drafts[kind].value()
	a.dismiss()
	if create && sess.parent == nil {
		a.newEntry()
		a.kind.Set(kind)
		a.textFromTemplate(selected)
		return
	}
	if sess.parent == nil {
		a.flash("模板已保存")
	}
}

// A nested template change is deliberately not reinterpreted against an
// already edited document. It continues to use the template it opened with.
func (a *state) leaveText() bool {
	if a.textEdit == nil {
		return false
	}
	parent := a.textEdit.parent
	a.textEdit = parent
	if parent == nil {
		return false
	}
	a.dirty = parent.dirty()
	a.modal.Set("textEntry")
	if a.field.templateFor(parent.base.Kind) != parent.sourceTemplate() {
		parent.message.Set("新模板会在下次打开时生效，当前草稿已保留。")
	}
	return true
}

// Copy directly from each editor, including incomplete input. Running the
// template parser here would drop literal markup, scaffolding or CRLFs.
func (ts *textSession) copyDraft(all bool) {
	if ts.composing() {
		ts.copyStatus.Set("请先确认输入法中的文字")
		return
	}
	var text string
	if ts.writing() {
		text = ts.prose.recoveryText()
	} else {
		text = ts.drafts[ts.kind.Peek()].value()
	}
	confirmation := "已复制当前草稿"
	if all && ts.definitions {
		// Match the workspace's templates field. JSON keeps the exact
		// boundaries even for templates containing fences and separators.
		backup := ts.library.snapshot()
		count := len(backup.Base) + len(backup.Sets)
		if count == 0 {
			ts.copyStatus.Set("没有修改过的模板")
			return
		}
		payload, err := json.MarshalIndent(backup, "", "  ")
		if err != nil {
			ts.copyStatus.Set("复制失败，请逐篇复制")
			return
		}
		text = string(payload)
		confirmation = fmt.Sprintf("已复制 %d 组模板 · JSON", count)
	}
	ts.copyRequest++
	request := ts.copyRequest
	ts.copyStatus.Set("正在复制…")
	ui.Current().WriteClipboardThen(text, func(err error) {
		if ts.copyRequest != request {
			return
		}
		if err != nil {
			ts.copyStatus.Set("复制失败，请手动复制")
			return
		}
		ts.copyStatus.Set(confirmation)
	})
}

func templateAction(label string, run func(), primary, compact bool) ui.Element {
	el := button(label, run, primary)
	if compact {
		el.Style(s.Padding(7, 7), s.FontSize(13))
	}
	return el
}

func templateChoice(label string, selected func() bool, run func(), compact bool) {
	if !compact {
		choice(label, selected, run)
		return
	}
	ui.Button(label).Style(s.FontSize(13), s.Padding(7, 7), s.Radius(8), s.BorderWidth(0), s.Dynamic(func() s.Attr {
		if selected() {
			return s.Of(s.TextColor(deep), s.Background(whiteTint(violet, .14)))
		}
		return s.Of(s.TextColor(body), s.Background(paper))
	}), s.Hover(s.Background(white))).OnClick(run)
}

type templateSize struct{ compact, wide bool }

func (a *state) textPage() {
	ts := a.textEdit
	if ts == nil {
		return
	}
	if ts.library != nil {
		ui.DialogFor(ts.library.panel, ts.library.dialog)
	}
	if ts.prose == nil && !ts.creating {
		a.templateTextPage(ts)
		return
	}
	rawMode := ts.raw
	if ts.prose != nil {
		rawMode = ts.prose.template
	}
	ui.DynamicOn(rawMode.Get, func(raw bool) {
		if raw {
			a.templateTextPage(ts)
		} else {
			a.prosePage(ts)
		}
	})
}

func (a *state) templateTextPage(ts *textSession) {
	size := ui.Current().Size()
	ui.DynamicOn(func() templateSize {
		width := size.Get().Width
		return templateSize{compact: width < 500, wide: width >= 820}
	}, func(layout templateSize) {
		gap, pad := float32(15), float32(16)
		if layout.compact {
			gap, pad = 8, 10
		}
		ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Background(paper),
			s.Padding(pad), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1150), s.Grow(1), s.MinHeight(0), s.Gap(gap)).Children(func() {
				a.textToolbar(ts, layout)
				type selectedSource struct {
					kind string
					doc  *textBuffer
				}
				ui.DynamicOn(func() selectedSource {
					if ts.library != nil {
						ts.library.revision.Get()
					}
					kind := ts.kind.Get()
					return selectedSource{kind, ts.drafts[kind]}
				}, func(src selectedSource) {
					kind, doc := src.kind, src.doc
					ui.DynamicOn(func() bool { return !layout.wide && ts.preview.Get() }, func(preview bool) {
						ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Height(0), s.MinHeight(0), s.Gap(14)).Children(func() {
							if !preview {
								a.markdownColumn(ts, kind, doc, layout.compact)
							}
							if layout.wide || preview {
								a.templatePreview(ts, kind, doc, layout.wide)
							}
						})
					})
					a.textFooter(ts, kind, doc, layout.compact)
				})
			})
		})
	})
}

func (a *state) textToolbar(ts *textSession, layout templateSize) {
	title := "编辑" + names[ts.base.Kind]
	if ts.creating {
		title = "新建" + names[ts.base.Kind]
	}
	if ts.definitions {
		title = "实体模板"
	}
	compact := layout.compact
	gap, font := float32(7), float32(16)
	if compact {
		gap, font = 3, 14
	}
	bar := s.Of(s.Width(s.Fill), s.NoShrink(true), s.Gap(gap), s.Wrap(true))
	more := func() {
		templateAction("编辑模板", func() { a.openTemplates(ts.base.Kind) }, false, compact)
		if ts.creating && ts.prose == nil {
			templateAction("进入写作", func() { a.applyText(true) }, false, compact)
		} else if !ts.creating {
			templateAction("实体文件", func() { a.fileFromText(ts) }, false, compact)
		}
	}
	ui.Row().Style(bar).Children(func() {
		if ts.prose != nil {
			templateAction("返回写作", func() { a.returnToProse(ts) }, false, compact)
		} else {
			templateAction("返回", a.cancelModal, false, compact)
		}
		ui.Text(title).Style(s.FontSize(font), s.FontWeight(s.Semibold), s.TextColor(ink), s.NoShrink(true))
		spacer()
		if ts.definitions {
			if ts.parent == nil {
				templateAction("保存并新建", func() { a.saveTemplates(true) }, false, compact)
			}
			templateAction("保存模板", func() { a.saveTemplates(false) }, true, compact)
		} else {
			if !compact {
				more()
			}
			templateAction("保存条目", func() { a.applyText(false) }, true, compact)
		}
	})
	if ts.definitions {
		ui.Row().Style(bar).Children(func() {
			for _, k := range kinds {
				templateChoice(names[k], func() bool { return ts.kind.Get() == k }, func() {
					if ts.drafts[ts.kind.Peek()].st.Composing() {
						return
					}
					ts.message.Set("")
					ts.copyRequest++
					ts.copyStatus.Set("")
					ts.kind.Set(k)
					ts.preview.Set(false)
				}, compact)
			}
		})
	}
	if !layout.wide {
		ui.Row().Style(bar).Children(func() {
			templateChoice("编辑", func() bool { return !ts.preview.Get() }, func() { ts.preview.Set(false) }, compact)
			templateChoice("预览与字段", ts.preview.Get, func() {
				if !ts.drafts[ts.kind.Peek()].st.Composing() {
					ts.preview.Set(true)
				}
			}, compact)
			if compact && !ts.definitions {
				spacer()
				more()
			}
		})
	}
}

func (a *state) textFooter(ts *textSession, kind string, doc *textBuffer, compact bool) {
	lastVersion := doc.st.Buffer.Version()
	ui.Watch(doc.st.Version, func(v, _ uint64) {
		if v != lastVersion {
			lastVersion = v
			ts.copyRequest++
			ts.copyStatus.Set("")
		}
	})
	ui.Dynamic(func() {
		if ts.library != nil {
			ts.library.revision.Get()
		}
		doc.st.Version()
		src := doc.st.Buffer.String()
		var err error
		if ts.definitions {
			err = checkTemplate(kind, src)
		} else {
			_, err = ts.read()
		}
		msg := ts.message.Get()
		failed := ts.failed.Get() || a.readErr != ""
		if failed && msg == "" {
			msg = a.readErr
			if msg == "" {
				msg = a.formError.Get()
			}
		}
		if err != nil && ts.creating && !ts.dirty() {
			if msg == "" {
				msg = "从标题开始填写"
			}
			err = nil
		}
		if err != nil {
			msg = err.Error()
		}
		if msg == "" && ts.dirty() {
			msg = "未保存"
		}
		if msg == "" {
			msg = names[kind] + " · Markdown"
		}
		color := gray
		if err != nil || failed {
			color = colors["orange"]
		}
		message := func() {
			ui.Text(msg).Style(s.FontSize(12.5), s.LineHeight(1.4), s.TextColor(color), s.MinWidth(0), s.MaxLines(3), s.Grow(1)).TooltipTruncated()
		}
		status := ts.copyStatus.Get()
		recovery := func() {
			fg := gray
			if strings.HasPrefix(status, "复制失败") {
				fg = colors["orange"]
			}
			ui.Text(status).Style(s.FontSize(12), s.TextColor(fg), s.MinWidth(0), s.Grow(1), s.MaxLines(2))
			templateAction("复制草稿", func() { ts.copyDraft(false) }, false, compact).KeepFocus().Tooltip("复制当前文档的完整 Markdown")
			if ts.definitions {
				templateAction("复制全部", func() { ts.copyDraft(true) }, false, compact).KeepFocus().Tooltip("将所有已修改的模板复制为 JSON")
			}
		}
		bar := s.Of(s.Width(s.Fill), s.NoShrink(true), s.Gap(6))
		if compact && failed {
			ui.Row().Style(bar).Children(message)
			ui.Row().Style(bar).Children(recovery)
			return
		}
		ui.Row().Style(bar).Children(func() {
			message()
			if failed {
				recovery()
				return
			}
			ui.Text(fmt.Sprintf("%d 字符   ·   ⌘ S", utf8.RuneCountInString(src))).Style(s.FontSize(12), s.TextColor(gray), s.NoShrink(true))
		})
	})
}

func (a *state) markdownColumn(ts *textSession, kind string, doc *textBuffer, compact bool) {
	gap, pad := float32(14), float32(16)
	if compact {
		gap, pad = 8, 10
	}
	ui.Column().Style(s.Height(s.Fill), s.Grow(1), s.Width(0), s.MinWidth(0), s.Background(page), s.Radius(13), s.BorderWidth(1), s.BorderColor(edge), s.Padding(pad), s.Gap(gap)).Children(func() {
		row(func() {
			if ts.library != nil {
				ts.library.trigger(kind)
			} else {
				ui.Text("Markdown").Style(s.FontSize(13), s.TextColor(gray))
			}
			if !ts.definitions && !compact {
				ui.Text("Tab 切换字段").Style(s.FontSize(12), s.TextColor(gray))
			}
			spacer()
			if ts.definitions {
				templateAction("恢复默认", func() {
					if !doc.st.Composing() {
						doc.st.Select(0, doc.st.Buffer.Len())
						doc.st.Insert(defaultTemplate(kind))
						doc.mounted.Focus()
						ts.message.Set("")
					}
				}, false, compact).KeepFocus()
			} else {
				if !ts.creating {
					a.versionButton(func() versionTarget { return versionTarget{key: "entry/" + ts.base.ID, session: ts} })
				}
				for _, f := range [][3]string{{"粗体", "**", "**"}, {"引用", "> ", ""}, {"待办", "- [ ] ", ""}} {
					templateAction(f[0], func() {
						if doc.st.Composing() {
							return
						}
						selected := ui.Untrack(doc.st.SelectedText)
						doc.st.Insert(f[1] + selected + f[2])
						if selected == "" && f[2] != "" {
							n := ui.Untrack(doc.st.Cursor) - len(f[2])
							doc.st.Select(n, n)
						}
						doc.mounted.Focus()
					}, false, compact).KeepFocus()
				}
			}
		})
		doc.mounted = a.sourceEditor(doc, s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
		doc.mounted.Focus()
		if doc.cursor >= 0 {
			doc.st.Select(doc.cursor, doc.cursor)
			doc.cursor = -1
		}
	})
}

func (a *state) templatePreview(ts *textSession, kind string, doc *textBuffer, wide bool) {
	width := s.Width(s.Fill)
	if wide {
		width = s.Width(326)
	}
	pad := float32(14)
	if wide {
		pad = 20
	}
	ui.ScrollView().Label("字段预览").Style(width, s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0), s.Background(page), s.Padding(pad), s.Radius(13), s.Gap(14)).Children(func() {
		if ts.definitions {
			sub("定位或插入字段")
			row(func() {
				for _, field := range templateFields(kind) {
					choice(field, func() bool { doc.st.Version(); return templateMarker(doc.st.Buffer.String(), field) >= 0 }, func() {
						if doc.st.Composing() {
							return
						}
						doc.placeMarker(field)
						if wide {
							doc.mounted.Focus()
						} else {
							ts.preview.Set(false)
						}
						ts.message.Set("")
					})
				}
			})
			sub("每行一个字段。正文单独占一行，之后写下新建条目时需要的提纲。")
			a.starterButtons(ts, doc, wide)
		}
		// Keep the Markdown view mounted while typing so it can update
		// changed blocks and keep the scroll position in long documents.
		opts := readingOptions(14, 1.65)
		bodyPreview := func(read func() string) {
			ui.Column().Label("正文排版").Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
				markdown.View(read, opts)
			})
		}
		if ts.definitions {
			base := Entry{Title: "新的" + names[kind], Kind: kind, Group: "study", At: time.Now().Format("2006-01-02T15:04")}
			if ts.parent != nil && ts.parent.base.Kind == kind {
				if filled, err := ts.parent.read(); err == nil {
					base = filled
				}
			}
			sub("套用效果")
			bodyPreview(func() string {
				doc.st.Version()
				result, err := renderTemplateAt(kind, doc.st.Buffer.String(), base, true, a.today)
				if err != nil {
					return "修正模板后即可预览。"
				}
				return result
			})
			return
		}
		content := ui.NewMemo(func() Entry {
			doc.st.Version()
			entry, err := ts.read()
			if err != nil {
				return Entry{}
			}
			return entry
		})
		ui.DynamicOn(func() Entry {
			header := content.Get()
			header.Note = ""
			return header
		}, func(entry Entry) {
			if entry.Kind == "" {
				sub("填写标题和必要字段后，预览会在这里更新。")
				return
			}
			ui.Text(names[entry.Kind]).Style(s.TextColor(violet), s.FontSize(13))
			ui.Text(entry.Title).Style(s.TextColor(ink), s.FontSize(20), s.FontWeight(s.Semibold), s.Width(s.Fill))
			fields := [][2]string{{"分组", templateValue(tplGroup, entry)}, {"进度", entry.Progress}, {"下一步", entry.Next}, {"截止", entry.Due}, {"回看", entry.Review}}
			if entry.Kind == "activity" || entry.Kind == "event" {
				fields = append(fields, [2]string{"时间", strings.Replace(entry.At, "T", " ", 1)})
			}
			if entry.ReviewEvery > 0 {
				fields = append(fields, [2]string{"回看间隔", fmt.Sprintf("%d 天", entry.ReviewEvery)})
			}
			for _, v := range fields {
				if v[1] != "" {
					sub(v[0] + "   " + v[1])
				}
			}
		})
		bodyPreview(func() string { return content.Get().Note })
	})
}

// Locate placeholders only in the reversible header. Literal {{...}} in a
// Markdown example or starter note must never count as a bound field.
func templateMarker(src, field string) int {
	for offset := 0; ; {
		line, tail, more := strings.Cut(src[offset:], "\n")
		if i := strings.Index(line, field); i >= 0 {
			return offset + i
		}
		if strings.TrimSpace(line) == tplBody || !more {
			return -1
		}
		offset = len(src) - len(tail)
	}
}

func (doc *textBuffer) placeMarker(field string) {
	st := doc.st
	src := st.Buffer.String()
	if pos := templateMarker(src, field); pos >= 0 {
		st.Select(pos, pos+len(field))
		return
	}
	pos := templateMarker(src, tplBody)
	line := strings.Trim(field, "{}") + "：" + field
	if field == tplTitle {
		pos = 0
		line = "# " + field
	}
	if field == tplBody {
		pos = -1
		line = field
	}
	if pos < 0 {
		pos = len(src)
		if pos > 0 && !strings.HasSuffix(src, "\n") {
			line = "\n" + line
		}
	} else {
		pos = strings.LastIndex(src[:pos], "\n") + 1
		for pos >= 2 && src[pos-2:pos] == "\n\n" {
			pos--
		}
		line += "\n"
	}
	st.Select(pos, pos)
	st.Insert(line)
}

// Header fields tab like a form, including custom order and fixed labels.
// In the body Tab retains the editor's indentation behavior.
func (ts *textSession) advanceField(reverse bool) bool {
	doc := ts.drafts[ts.base.Kind]
	tpl, err := parseEntryTemplate(ts.base.Kind, doc.source)
	if err != nil {
		return false
	}
	st := doc.st
	cursor := ui.Untrack(st.Cursor)
	text := st.Buffer.String()
	type span struct{ lo, hi int }
	var slots []span
	at := 0
	for _, col := range tpl.header {
		line, _, more := strings.Cut(text[at:], "\n")
		if col.field != "" {
			if v, ok := col.extract(line); ok {
				offset := len(col.prefix)
				if !strings.HasPrefix(line, col.prefix) || !strings.HasSuffix(line[offset:], col.suffix) {
					offset = len(strings.TrimRightFunc(col.prefix, unicode.IsSpace))
				}
				slots = append(slots, span{at + offset, at + offset + len(v)})
			}
		}
		at += len(line)
		if !more {
			break
		}
		at++
	}
	if cursor > at || cursor == at && !reverse {
		return false
	}
	slots = append(slots, span{at, at})
	if reverse {
		for i := len(slots) - 1; i >= 0; i-- {
			if slots[i].hi < cursor {
				st.Select(slots[i].lo, slots[i].hi)
				return true
			}
		}
		return true
	}
	for _, s := range slots {
		if s.lo > cursor {
			st.Select(s.lo, s.hi)
			return true
		}
	}
	return false
}

func (d *textBuffer) value() string {
	var content strings.Builder
	_, _ = d.st.Buffer.WriteTo(&content)
	return content.String()
}
