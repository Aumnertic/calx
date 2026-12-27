package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func (a *state) fileEditorPage() {
	d := a.sourceFile
	if d == nil {
		return
	}
	for _, mod := range []ui.Modifiers{ui.Super, ui.Ctrl} {
		ui.Shortcut(mod, ui.KeyS, d.save)
		ui.Shortcut(mod, ui.KeyJ, func() { d.togglePanel("fields") })
		ui.Shortcut(mod, ui.KeyEnter, func() { d.togglePanel("preview") })
	}
	size := ui.Current().Size()
	version := d.doc.st.Buffer.Version()
	ui.Watch(d.doc.st.Version, func(v, old uint64) {
		if v != version {
			version = v
			d.changed()
		}
	})
	ui.OnCleanup(d.stopCheck)
	// Report initial diagnostics after the editor has a layout. The view's
	// build function must not change the signals it is about to read.
	ui.Current().Post(func() {
		if a.modal.Peek() == "file" && a.sourceFile == d && d.doc.mounted.Valid() {
			d.validate()
		}
	})
	ui.Column().Style(agendaFill(), s.Background(paper), s.Align(s.Center)).Role(ui.RoleDialog).Label("编辑文件").OnFileDrop(d.drop).Children(func() {
		ui.DynamicOn(func() int {
			w := size.Get().Width
			if w < 480 {
				return 0
			}
			if w < 790 {
				return 1
			}
			return 2
		}, d.header)
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1376), agendaVertical(), s.Align(s.Center), s.Dynamic(func() s.Attr {
			if size.Get().Width < 580 {
				return s.Padding(5, 9, 7)
			}
			return s.Padding(8, 30, 20)
		})).Children(func() {
			d.externalNotice()
			ui.Row().Style(s.Width(s.Fill), agendaVertical(), s.Align(s.Center), s.Justify(s.Center), s.Gap(24)).Children(func() {
				ui.Column().Style(agendaGrow(), s.MaxWidth(932), s.Height(s.Fill), s.Gap(11), s.Padding(10, 0)).
					Hidden(func() bool { return size.Get().Width < 790 && d.panel.Get() != "" }).
					Children(func() {
						d.doc.mounted = a.sourceEditor(d.doc, s.Width(s.Fill), agendaVertical(), s.Radius(12), s.Overflow(s.Clip))
						d.doc.mounted.Focus()
						if d.doc.cursor < 0 {
							d.selectInitial()
						} else {
							d.selectBytes(d.doc.cursor, d.restoreEnd)
						}
						d.footer()
					})
				ui.DynamicOn(d.panel.Get, func(panel string) {
					if panel == "" {
						return
					}
					ui.Column().Style(s.Height(s.Fill), s.MinWidth(0), s.Gap(11), s.Padding(14, 3, 12, 3), s.Dynamic(func() s.Attr {
						if size.Get().Width < 790 {
							return agendaGrow()
						}
						return s.Width(s.Px(min(429, max(275, size.Get().Width*.335))))
					})).Children(func() {
						d.sideTitle(panel)
						switch panel {
						case "preview":
							d.preview()
						case "external":
							d.externalPreview()
						case "targets":
							d.targetPanel()
						case "fields":
							d.fieldPanel()
						case "changes":
							d.changes()
						}
					})
				})
			})
		})
	})
}
func (d *sourceSession) header(width int) {
	title := fileTitle(&d.base, d.key)
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Height(59), s.Gap(3), s.Align(s.Center), s.Dynamic(func() s.Attr {
		if width == 0 {
			return s.Padding(0, 6)
		}
		return s.Padding(0, 18)
	})).Children(func() {
		writingButton("关闭文件", "arrow-left", "", "Esc", d.back)
		if width > 0 {
			agendaLine(fileKindName(d.key.Kind), 13, gray, s.Medium)
			settingsIcon("chevron-right", 14, dim)
			agendaLine(title, 14, body, s.Medium).Style(s.Shrink(1), s.MaxWidth(350)).TooltipTruncated()
		}
		ui.Show(func() bool { d.doc.st.Version(); return d.dirty() }, func() { agendaDot(todayInk, 5) })
		settingsSpacer()
		toggle := func(tag, label, icon, shortcut string) {
			caption := ""
			if width == 2 && tag != "changes" {
				caption = label
			}
			writingButton(label, icon, caption, shortcut, func() { d.togglePanel(tag) }).Style(s.Dynamic(func() s.Attr {
				if d.panel.Get() == tag {
					return s.Background(whiteTint(violet, .15))
				}
				return s.Background(paper)
			}))
		}
		if fileIsEntry(d.key) {
			label := ""
			if width == 2 {
				label = "写作"
			}
			writingButton("编辑正文", "pen", label, "", d.writeBody)
		}
		toggle("fields", "字段", "list-tree", "⌘ J")
		if fileIsEntry(d.key) {
			toggle("targets", "关联", "link", "")
		}
		toggle("preview", "预览", "columns-2", "⌘ Enter")
		toggle("changes", "比较修改", "arrow-right-left", "")
		if width > 0 {
			writingRule(true)
		}
		if width > 0 {
			writingButton("复制文件", "copy", "", "", d.copy)
		}
		if width != 0 || !fileIsEntry(d.key) {
			writingButton("另存文件", "files", "", "", d.download)
		}
		if width > 0 {
			writingRule(true)
		}
		writingButton("保存文件", "", "保存", "⌘ S", d.save).Style(s.MinWidth(48), s.Background(whiteTint(violet, .17)), s.Padding(0, 10))
	})
}
func (d *sourceSession) sideTitle(panel string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true), s.Gap(8)).Children(func() {
		label := map[string]string{"fields": "定位或添加字段", "preview": "阅读预览", "targets": "插入条目关联", "external": "本机文件", "changes": "未保存的修改"}[panel]
		agendaLine(label, 14, ink, s.Medium)
		settingsSpacer()
		writingButton("关闭辅助栏", "x", "", "Esc", func() { d.togglePanel("") })
	})
	settingsRule()
}
func (d *sourceSession) footer() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true), s.Gap(10), s.Padding(0, 5)).Children(func() {
		ui.Dynamic(func() {
			msg := d.message.Get()
			status := d.status.Get()
			tone := gray
			problem := false
			if d.busy.Get() {
				msg = "正在检查…"
			} else if status != nil && status.err != nil {
				tone = colors["orange"]
				problem = true
				msg = status.err.Error()
			}
			if msg == "" {
				if d.created {
					msg = "新建" + fileKindName(d.key.Kind) + " · 只在保存后写入工作区"
				} else {
					msg = "Markdown  ·  YAML"
				}
			}
			ui.Text(msg).Style(agendaGrow(), s.FontSize(12.5), s.LineHeight(1.45), s.MaxLines(3), s.TextColor(tone)).TooltipTruncated()
			if problem && status.line > 0 {
				writingButton("定位错误", "arrow-up-right", "", "", func() { d.jumpLine(status.line) })
			}
			if d.a.readErr != "" || d.message.Get() != "" {
				writingButton("复制草稿", "copy", "复制草稿", "", d.copy)
			}
		})
		ui.Show(func() bool { return ui.Current().Size().Get().Width >= 615 }, func() {
			ui.Text(func() string {
				d.doc.st.Version()
				return fmt.Sprintf("%d 行", strings.Count(d.doc.st.Buffer.String(), "\n")+1)
			}).Style(s.TextColor(gray), s.FontSize(12))
		})
	})
}
func fileParagraph(value string, tone col) {
	ui.Text(value).Style(s.FontSize(13), s.LineHeight(1.6), s.TextColor(tone), s.Width(s.Fill), s.NoShrink(true))
}
func fileBlock(value string) {
	ui.Text(value).Selectable().Style(s.Font("Menlo"), s.FontSize(12.5), s.LineHeight(1.65), s.TextColor(body), s.Width(s.Fill), s.NoShrink(true))
}
func (d *sourceSession) scroller(fn func()) {
	view := ui.ScrollView().Style(agendaVertical(), s.Width(s.Fill), s.Padding(4, 7, 20, 0), s.Gap(12))
	view.Children(fn)
}
func (d *sourceSession) preview() {
	d.scroller(func() {
		ui.Dynamic(func() {
			status := d.status.Get()
			if status == nil {
				return
			}
			if status.err != nil {
				fileParagraph(status.err.Error(), colors["orange"])
				return
			}
			f := status.candidate
			title := fileTitle(f, d.key)
			ui.Text(title).Style(s.FontSize(22), s.FontWeight(s.Semibold), s.TextColor(ink), s.LineHeight(1.38), s.Width(s.Fill), s.NoShrink(true))
			bodyText := ""
			switch d.key.Kind {
			case "collection":
				c := f.collection(d.key.ID)
				ids := f.run(c.Query, c.Sort, d.a.v.Week, d.a.today)
				fileParagraph(fmt.Sprintf("当前条件 · %d 个成员", len(ids)), deep)
				for _, id := range ids[:min(40, len(ids))] {
					if e := f.entry(id); e != nil {
						fileParagraph(names[e.Kind]+"   "+e.Title, body)
					}
				}
				if len(ids) > 40 {
					fileParagraph("仅预览前 40 个成员", gray)
				}
			case "journal", "journal-template":
				j := f.Board.Periods[d.key.ID]
				if d.key.Kind == "journal-template" {
					j = f.journalTemplate(d.key.ID)
				}
				bodyText = "## 展望\n\n" + j.Outlook + "\n\n## 回顾\n\n" + j.Reflection
			case "theme":
				palette, err := (themeKey{d.key.ID == "light", strings.TrimPrefix(status.value, fileHeadOnly(status.value))}).palette()
				if err == nil {
					d.a.themeSample(palette, "week", true)
				}
			case "view":
				for i, card := range f.Views[d.key.ID] {
					if c := f.collection(card.ID); c != nil {
						fileParagraph(fmt.Sprintf("%02d   %s    %s", i+1, c.Title, cmp.Or(card.Projection, c.Projection)), body)
					}
				}
			default:
				if fileIsEntry(d.key) {
					e := f.entry(d.key.ID)
					info := []string{names[e.Kind], trailDate(e), groupNames[e.Group], e.Progress}
					if e.Group == "" {
						info[2] = ""
					}
					fileParagraph(strings.Join(slices.DeleteFunc(info, func(v string) bool { return v == "" }), "  ·  "), deep)
					if e.Next != "" {
						fileParagraph("下一步  "+e.Next, body)
					}
					if slot, ok := f.Schedules[e.ID]; ok {
						for _, v := range []string{slot.End, slot.Location, slot.Zone, slot.Rule.Frequency} {
							if v != "" {
								fileParagraph(v, gray)
							}
						}
					}
					for _, edge := range f.adjacent(e.ID) {
						other := f.entry(edge.ID)
						if other == nil || edge.Suggested {
							continue
						}
						fileParagraph(edge.Label+"   "+other.Title, body)
					}
					bodyText = e.Note
				} else {
					_, bodyText = fileHeader(status.value)
					if bodyText == "" {
						fileBlock(status.value)
					}
				}
			}
			if bodyText != "" {
				settingsRule()
				ui.Column().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() { markdown.View(func() string { return bodyText }, readingOptions(15, 1.67)) })
			}
		})
	})
}
func fileHeadOnly(s string) string { head, _ := fileHeader(s); return head }

func (d *sourceSession) changes() {
	d.scroller(func() {
		ui.Dynamic(func() {
			d.doc.st.Version()
			old, now := strings.Split(d.original, "\n"), strings.Split(d.doc.st.Buffer.String(), "\n")
			start := 0
			for start < len(old) && start < len(now) && old[start] == now[start] {
				start++
			}
			if start == len(old) && start == len(now) {
				fileParagraph("文件内容没有变化", gray)
				return
			}
			end1, end2 := len(old), len(now)
			for end1 > start && end2 > start && old[end1-1] == now[end2-1] {
				end1--
				end2--
			}
			if start < end1 {
				fileParagraph(fmt.Sprintf("原文 · 从第 %d 行起", start+1), colors["rose"])
				fileBlock(strings.Join(old[start:end1], "\n"))
			}
			if start < end2 {
				fileParagraph(fmt.Sprintf("草稿 · 从第 %d 行起", start+1), colors["mint"])
				fileBlock(strings.Join(now[start:end2], "\n"))
			}
			writingButton("定位修改", "arrow-up-right", "定位修改", "", func() { d.togglePanel(""); d.jumpLine(start + 1) })
		})
	})
}
func (d *sourceSession) externalNotice() {
	ui.DynamicOn(d.externalMode.Get, func(mode string) {
		if mode != "available" && mode != "missing" && mode != "dropped" {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.NoShrink(true), s.Gap(8), s.Background(paper.Mix(todayInk, .07)), s.Padding(6), s.Align(s.Center)).Children(func() {
			if mode == "dropped" {
				agendaLine("拖入文件尚未应用", 13, todayInk, s.Medium)
				writingButton("替换草稿", "", "读入草稿", "", func() { d.replace(d.external); d.externalMode.Set(""); d.panel.Set("") })
				writingButton("取消读入", "x", "", "", func() { d.externalMode.Set(""); d.panel.Set("") })
				return
			}
			if mode == "missing" {
				agendaLine("本机文件已移走", 13, todayInk, s.Medium)
				writingButton("重新生成文件", "files", "重新生成", "", func() { d.chooseVersion(false) })
				return
			}
			agendaLine("本机文件有新内容", 13, todayInk, s.Medium)
			writingButton("对照本机文件", "columns-2", "对照", "", func() { d.togglePanel("external") })
			writingButton("使用本机文件", "", "读入文件", "", func() { d.chooseVersion(true) })
			writingButton("保留工作区内容", "", "用当前稿更新文件", "", func() { d.chooseVersion(false) })
		})
	})
}
func (d *sourceSession) externalPreview() { d.scroller(func() { fileBlock(d.external) }) }
