package main

import (
	"cmp"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func (b *fileBrowser) preview(l fileBrowserLayout) {
	pad := float32(30)
	if l.compact {
		pad = 14
	}
	host := ui.Column().Label("工作区文件预览").Style(agendaGrow(), s.Height(s.Fill), s.MinHeight(0), s.Padding(13, pad, 10, pad), s.Gap(12))
	if l.narrow {
		host.Focusable().FocusRing(false).Focus()
	}
	host.Children(func() {
		ui.DynamicOn(b.selected, func(r *fileBrowserRow) {
			if r == nil {
				ui.Column().Style(s.Width(s.Fill), agendaVertical(), s.Align(s.Center), s.Justify(s.Center), s.Gap(15)).Children(func() {
					writingIcon("files", 28, gray)
					agendaLine("选择文件查看内容", 15, gray, s.Regular)
				})
				return
			}
			src, err := b.read(r)
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6)).Children(func() {
				ui.Row().Role(ui.RoleTabList).Style(s.Gap(2), s.Padding(3), s.Radius(10), s.Background(page)).Children(func() {
					reviewPill("预览", func() bool { return !b.source.Get() }, func() { b.source.Set(false) }).KeepFocus()
					reviewPill("原文", b.source.Get, func() { b.source.Set(true) }).KeepFocus()
				})
				spacer()
				writingButton("打开编辑器", "square-pen", "打开编辑", "Enter", b.openSelected).
					Style(s.Height(34), s.Padding(0, 11), s.Background(whiteTint(violet, .14)), s.Hover(s.Background(whiteTint(violet, .23))))
			})
			ui.Show(func() bool { return b.mirror.Get().conflicts[r.key] }, func() {
				ui.Text("镜像有外部修改，以下为工作区版本。").Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(writingForeground(colors["orange"], paper)), s.NoShrink(true))
			})
			if err != nil {
				ui.Text(err.Error()).Style(s.Width(s.Fill), agendaVertical(), s.FontSize(14), s.LineHeight(1.6), s.TextColor(colors["orange"]))
			} else {
				ui.DynamicOn(b.source.Get, func(raw bool) {
					if raw {
						fileBrowserRaw(src)
						return
					}
					b.reading(r, src, l)
				})
			}
			writingRule(false)
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(8)).Children(func() {
				writingIcon("file-text", 14, gray)
				agendaLine(r.name, 12.5, gray, s.Regular).Style(agendaGrow()).Tooltip(r.name)
				if !l.narrow && err == nil && !b.a.field.Settings.HideCounts {
					agendaLine(versionBytes(len(src)), 12, gray, s.Regular)
				}
				ui.DynamicOn(func() bool { return b.mirror.Get().dir != "" }, func(local bool) {
					caption := "复制文件名"
					if local {
						caption = "复制路径"
					}
					writingButton(caption, "copy", "", "", func() { b.copyPath(r.name) })
				})
			})
		})
	})
}

// The full source is selectable, including the original front matter.
// TextArea shapes the viewport and lets long documents scroll natively.
func fileBrowserRaw(src string) {
	header, _ := fileHeader(src)
	var spans []ui.TextRange
	at := 0
	for line := range strings.SplitSeq(header, "\n") {
		if at > 32768 {
			break
		}
		n := utf8.RuneCountInString(line)
		if prefix, _, ok := strings.Cut(line, ":"); ok {
			spans = append(spans, ui.TextRange{Start: at, End: at + utf8.RuneCountInString(prefix), Color: writingForeground(deep, paper), Weight: s.Medium})
		}
		at += n + 1
	}
	ui.TextAreaBase(ui.NewSignal(src)).ReadOnly(true).TextRanges(spans).Label("文件原文").
		Style(s.Width(s.Fill), agendaVertical(), s.MinWidth(0), s.Font("monospace"), s.FontSize(14), s.LineHeight(1.73), s.TextColor(body), s.Padding(9, 3))
}

func (b *fileBrowser) reading(r *fileBrowserRow, src string, l fileBrowserLayout) {
	f := &b.a.field
	k := r.key
	size, title, top := float32(17), float32(31), float32(32)
	if l.compact {
		size, title, top = 15.5, 24, 11
	}
	_, note := fileHeader(src)
	ui.ScrollView().Label("文件内容").Style(s.Width(s.Fill), agendaVertical(), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(768), s.Padding(top, 4, 26, 4), s.NoShrink(true), s.Gap(17)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(8)).Children(func() {
				writingIcon(fileBrowserIcon(k.Kind), 16, deep)
				agendaLine(fileKindName(k.Kind), 13, deep, s.Medium)
				agendaLine("·   "+k.ID, 13, gray, s.Regular).Style(agendaGrow()).TooltipTruncated()
			})
			ui.Text(r.title).Style(s.Width(s.Fill), s.NoShrink(true), s.FontWeight(s.Semibold), s.LineHeight(1.28), s.TextColor(ink), s.FontSize(title), s.MaxLines(4)).TooltipTruncated()
			metadata := func(name, value string) {
				if value == "" {
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(12), s.Align(s.Start)).Children(func() {
					ui.Text(name).Style(s.Width(58), s.FontSize(13), s.LineHeight(1.6), s.TextColor(gray))
					ui.Text(value).Style(agendaGrow(), s.FontSize(14), s.TextColor(body), s.LineHeight(1.55), s.MaxLines(4)).TooltipTruncated()
				})
			}
			switch {
			case fileIsEntry(k):
				e := f.entry(k.ID)
				if e == nil {
					return
				}
				ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6)).Children(func() {
					if !f.Settings.HideDate {
						metadata("时间", strings.Replace(e.At, "T", "  ", 1))
					}
					if e.Group != "" {
						metadata("分组", cmp.Or(groupNames[e.Group], e.Group))
					}
					metadata("进度", e.Progress)
					metadata("下一步", e.Next)
					if !f.Settings.HideDate {
						metadata("截止", e.Due)
					}
				})
				writingRule(false)
				if note == "" {
					agendaLine("尚无正文", 14, gray, s.Regular)
					return
				}
				fileBrowserMarkdown(note, size)
			case k.Kind == "journal":
				j := f.Board.Periods[k.ID]
				for _, part := range []struct{ label, text string }{{"展望", j.Outlook}, {"回顾", j.Reflection}} {
					writingRule(false)
					agendaLine(part.label, 15, gray, s.Medium)
					fileBrowserMarkdown(cmp.Or(part.text, "尚无内容"), size)
				}
			default:
				// Collection queries and configuration documents can live
				// entirely in the YAML header. Never label them empty notes.
				writingRule(false)
				text := src
				if utf8.RuneCountInString(text) > 12000 {
					text = string([]rune(text)[:12000]) + "\n…\n切换到原文查看全部内容"
				}
				ui.Text(text).Selectable().Style(s.Width(s.Fill), s.NoShrink(true), s.Font("monospace"), s.FontSize(14), s.LineHeight(1.65), s.TextColor(body))
			}
		})
	})
}

func fileBrowserMarkdown(note string, size float32) {
	// Bound the work on a quick arrow-key traversal of long documents.
	truncated := len(note) > 32768
	if truncated {
		end := 32768
		for !utf8.RuneStart(note[end]) {
			end--
		}
		note = note[:end]
	}
	opts := readingOptions(size, 1.72)
	opts.OnLink = func(string) {}
	markdown.View(note, opts)
	if truncated {
		agendaLine("切换到原文查看全部内容", 13, gray, s.Regular)
	}
}
