package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type filePackSession struct {
	name, problem             string
	plan                      *filePackPlan
	search, display, feedback *ui.Signal[string]
	conflicts, detail         *ui.Signal[bool]
	selected, revision        *ui.Signal[int]
	visible                   *ui.Signal[[]int]
	list                      *ui.ListElement[int, int]
}

func (a *state) dropFilePack(paths []string) bool {
	for _, name := range paths {
		if !strings.EqualFold(filepath.Ext(name), ".zip") {
			continue
		}
		info, err := os.Stat(name)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		r, err := os.Open(name)
		if err != nil {
			continue
		}
		pack, ours, err := readFilePack(r, info.Size())
		r.Close()
		if !ours {
			continue
		}
		if a.dirty {
			a.flash("请先保存或关闭正在编辑的文稿")
			return true
		}
		p := &filePackSession{name: filepath.Base(name)}
		if len(paths) != 1 {
			err = errors.New("请一次只拖入一份工作区文稿包")
		}
		if err == nil {
			p.plan, err = planFilePack(&a.field, pack)
		}
		if err != nil {
			p.problem = err.Error()
		}
		a.filePack = p
		a.open("filePack")
		return true
	}
	return false
}

func (p *filePackSession) refresh() {
	var rows []int
	for i, c := range p.plan.changes {
		if p.conflicts.Peek() && !c.conflict {
			continue
		}
		if matches(p.search.Peek(), c.title, c.file, c.key.ID, fileKindName(c.key.Kind)) {
			rows = append(rows, i)
		}
	}
	p.visible.Set(rows)
	at := slices.Index(rows, p.selected.Peek())
	if at < 0 {
		if len(rows) > 0 {
			p.selected.Set(rows[0])
		} else {
			p.selected.Set(-1)
		}
	}
	if p.list != nil && len(rows) > 0 {
		p.list.ScrollTo(max(at, 0), s.Start)
	}
}

func (p *filePackSession) step(delta int) {
	items := p.visible.Peek()
	if len(items) == 0 {
		return
	}
	at := min(len(items)-1, max(0, slices.Index(items, p.selected.Peek())+delta))
	p.selected.Set(items[at])
	if p.list != nil {
		p.list.ScrollTo(at, 0)
	}
}
func (p *filePackSession) decide(i int, choice mergeDecision) {
	if i < 0 || i >= len(p.plan.changes) {
		return
	}
	p.plan.changes[i].choice = choice
	p.revision.Set(p.revision.Peek() + 1)
	p.feedback.Set("")
}
func (p *filePackSession) confirm(a *state) {
	if a.filePack != p || a.modal.Peek() != "filePack" || p.plan == nil {
		return
	}
	next, err := p.plan.result(&a.field)
	if err == nil {
		err = a.publishEditAs(next, "工作区文稿包")
	}
	if err != nil {
		p.feedback.Set(err.Error())
		return
	}
	n, _ := p.plan.counts()
	a.dismiss()
	a.flash(fmt.Sprintf("已应用 %d 份文稿，可以一次撤销", n))
}

func (a *state) filePackPage() {
	p := a.filePack
	if p == nil {
		return
	}
	ui.OnCleanup(func() {
		if a.filePack == p {
			a.filePack = nil
		}
	})
	p.search, p.display, p.feedback = ui.NewSignal(""), ui.NewSignal("diff"), ui.NewSignal("")
	p.conflicts, p.detail = ui.NewSignal(false), ui.NewSignal(false)
	p.selected, p.revision = ui.NewSignal(0), ui.NewSignal(0)
	p.visible = ui.NewSignalFunc([]int(nil), nil)
	if p.plan != nil {
		p.refresh()
	}
	ready := p.plan != nil && len(p.plan.changes) > 0
	window := ui.Current().Size()
	if ready {
		for _, mod := range []ui.Modifiers{ui.Ctrl, ui.Super} {
			ui.Shortcut(mod, ui.KeyEnter, func() { p.confirm(a) })
			ui.Shortcut(mod, ui.KeyBracketLeft, func() { p.step(-1) })
			ui.Shortcut(mod, ui.KeyBracketRight, func() { p.step(1) })
		}
	}
	ui.Column().Role(ui.RoleDialog).Label("对照工作区文稿").Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Background(paper), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MaxWidth(1210), s.Gap(12), s.Dynamic(func() s.Attr {
			if window.Get().Width < 700 || window.Get().Height < 500 {
				return s.Padding(11, 13)
			}
			return s.Padding(26, 32)
		})).Children(func() {
			ui.DynamicOn(func() bool { return window.Get().Width < 700 }, func(narrow bool) {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
					writingButton("退出文件对照", "arrow-left", "", "Esc", a.dismiss)
					ui.Text("工作区文稿").Style(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(ink), s.NoShrink(true))
					if !narrow {
						writingRule(true)
						ui.Text(p.name).Style(s.TextColor(gray), s.FontSize(13), s.MinWidth(0), s.MaxLines(1)).TooltipTruncated()
					}
					spacer()
					if ready && narrow {
						ui.Show(p.detail.Get, func() { writingButton("返回文件清单", "list", "清单", "", func() { p.detail.Set(false) }) })
					}
				})
				writingRule(false)
				if !ready {
					p.notice(a)
					return
				}
				if narrow {
					ui.DynamicOn(p.detail.Get, func(detail bool) {
						if detail {
							p.compare(true)
						} else {
							p.files(true)
						}
					})
				} else {
					ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Height(0), s.MinHeight(0), s.Gap(19)).Children(func() {
						p.files(false)
						ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(edge))
						p.compare(false)
					})
				}
				writingRule(false)
				p.actions(a, narrow)
			})
		})
	})
}
func (p *filePackSession) notice(a *state) {
	title, text := "没有需要应用的变化", ""
	if p.problem != "" {
		title, text = "无法导入这份文稿包", p.problem
	} else if p.plan != nil {
		text = fmt.Sprintf("内容未变 %d 份，包中缺少 %d 份。工作区保持原样。", p.plan.unchanged, p.plan.omitted)
	}
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(14)).Children(func() {
		ui.Text(title).Style(s.FontSize(21), s.TextColor(ink), s.FontWeight(s.Medium))
		ui.Text(text).Selectable().Style(s.MaxWidth(540), s.FontSize(14), s.LineHeight(1.65), s.TextColor(body), s.MaxLines(7)).TooltipTruncated()
		writingButton("关闭文件对照", "", "返回", "Esc", a.dismiss).Style(s.Background(white))
	})
}
func (p *filePackSession) actions(a *state, narrow bool) {
	ui.DynamicOn(p.feedback.Get, func(issue string) {
		if issue != "" {
			ui.Text(issue).Selectable().Style(s.Width(s.Fill), s.TextColor(colors["orange"]), s.FontSize(13), s.MaxLines(3), s.NoShrink(true)).TooltipTruncated()
		}
	})
	ui.DynamicOn(p.revision.Get, func(_ int) {
		count, open := p.plan.counts()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7), s.NoShrink(true)).Children(func() {
			label := fmt.Sprintf("%d 份改动", len(p.plan.changes))
			color := gray
			if open > 0 {
				label = fmt.Sprintf("%d 份待决定", open)
				color = colors["orange"]
			}
			if !narrow {
				label += fmt.Sprintf("   ·   %d 份无需更新", p.plan.unchanged)
				if p.plan.omitted > 0 {
					label += fmt.Sprintf("   ·   包中缺少 %d 份，保留本地", p.plan.omitted)
				}
			}
			ui.Text(label).Style(s.FontSize(13), s.TextColor(color), s.MinWidth(0), s.Grow(1), s.MaxLines(1)).TooltipTruncated()
			writingButton("取消文件导入", "", "取消", "Esc", a.dismiss)
			writingButton("确认应用文稿", "", fmt.Sprintf("应用 %d 份", count), "⌘ ↵", func() { p.confirm(a) }).Disabled(open > 0 || count == 0).Style(s.Background(whiteTint(violet, .16)), s.Padding(0, 14), s.NoShrink(true), s.Disabled(s.Opacity(.48)))
		})
	})
}

func filePackDecision(c filePackChange) (string, col) {
	switch c.choice {
	case takeLocal:
		return "保留本地", gray
	case takeRemote:
		return "采用文件", deep
	default:
		return "待决定", colors["orange"]
	}
}

func (p *filePackSession) files(narrow bool) {
	width := s.Of(s.Width(274), s.Height(s.Fill), s.NoShrink(true))
	if narrow {
		width = s.Of(s.Width(s.Fill), s.Height(0), s.Grow(1))
	}
	ui.Column().Style(width, s.MinHeight(0), s.Gap(10)).Children(func() {
		search := ui.TextInputBase(p.search).Placeholder("查找标题、类型或编号").OnChange(p.refresh)
		search.OnKey(func(e ui.KeyEvent) bool {
			if search.Composing() {
				return false
			}
			switch e.Key {
			case ui.KeyUp:
				p.step(-1)
			case ui.KeyDown:
				p.step(1)
			default:
				return false
			}
			return true
		})
		search.OnSubmit(func() {
			if narrow && p.selected.Peek() >= 0 {
				p.detail.Set(true)
			}
		})
		search.Label("查找文稿改动").Style(s.Width(s.Fill), s.Height(36), s.Padding(0, 12), s.Background(white), s.Radius(8), s.TextColor(ink), s.FontSize(14), s.NoShrink(true))
		if p.plan.changes[0].conflict {
			ui.Row().Style(s.Gap(3), s.NoShrink(true)).Children(func() {
				reviewPill("所有改动", func() bool { return !p.conflicts.Get() }, func() { p.conflicts.Set(false); p.refresh() })
				reviewPill("只看冲突", p.conflicts.Get, func() { p.conflicts.Set(true); p.refresh() })
			})
		}
		p.list = ui.List(p.visible, func(i int) int { return i }, func(i int, _ ui.ListRow) {
			c := &p.plan.changes[i]
			ui.ButtonBase().Label("对照 "+fileToken(c.key)).Tooltip(c.title).KeepFocus().OnClick(func() {
				p.selected.Set(i)
				if narrow {
					p.detail.Set(true)
				}
			}).
				Style(s.Width(s.Fill), s.Height(62), s.Padding(8, 11), s.Gap(8), s.Radius(8), s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorPointer), s.Hover(s.Background(white)),
					s.Dynamic(func() s.Attr {
						if p.selected.Get() == i {
							return s.Background(whiteTint(violet, .13))
						}
						return s.Background(paper)
					})).Children(func() {
				ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
					ui.Text(c.title).Style(s.Width(s.Fill), s.FontSize(14), s.TextColor(ink), s.MaxLines(1))
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(fileKindName(c.key.Kind)).Style(s.FontSize(12), s.TextColor(gray))
						if c.conflict {
							ui.Text("冲突").Style(s.FontSize(12), s.TextColor(colors["orange"]))
						}
						spacer()
						ui.DynamicOn(p.revision.Get, func(_ int) {
							label, color := filePackDecision(*c)
							ui.Text(label).Style(s.FontSize(12), s.TextColor(color))
						})
					})
				})
				if narrow {
					writingIcon("right", 14, gray)
				}
			})
		}).RowHeight(65).Overscan(2)
		old := p.list
		ui.OnCleanup(func() {
			if p.list == old {
				p.list = nil
			}
		})
		p.list.Label("有改动的文稿").Style(s.Width(s.Fill), s.Height(0), s.MinHeight(0), s.Grow(1))
		ui.DynamicOn(func() bool { return len(p.visible.Get()) == 0 }, func(empty bool) {
			if empty {
				ui.Text("没有匹配的文稿").Style(s.FontSize(13), s.TextColor(gray), s.Padding(10))
			}
		})
	})
}

func (p *filePackSession) compare(narrow bool) {
	width := s.Of(s.Width(0), s.Grow(1), s.Height(s.Fill))
	if narrow {
		width = s.Of(s.Width(s.Fill), s.Grow(1), s.Height(0))
	}
	ui.Column().Style(width, s.MinWidth(0), s.MinHeight(0), s.Gap(10)).Children(func() {
		ui.DynamicOn(p.selected.Get, func(i int) {
			if i < 0 {
				return
			}
			c := p.plan.changes[i]
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(c.title).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.FontSize(19), s.FontWeight(s.Medium), s.TextColor(ink)).TooltipTruncated()
				writingButton("上一份文稿", "left", "", "⌘ [", func() { p.step(-1) }).Disabled(func() bool { return slices.Index(p.visible.Get(), i) <= 0 })
				writingButton("下一份文稿", "right", "", "⌘ ]", func() { p.step(1) }).Disabled(func() bool { return slices.Index(p.visible.Get(), i) >= len(p.visible.Get())-1 })
			})
			ui.Text(c.file).Selectable().Style(s.TextColor(gray), s.FontSize(12), s.Width(s.Fill), s.MaxLines(1), s.NoShrink(true)).TooltipTruncated()
			if c.conflict {
				ui.Text("本地和文件都改过。请选择要保留的版本。").Style(s.FontSize(13), s.Width(s.Fill), s.TextColor(colors["orange"]), s.NoShrink(true))
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.NoShrink(true), s.Align(s.Center)).Children(func() {
				for _, item := range []struct{ label, key string }{{"差异", "diff"}, {"本地", "local"}, {"文件", "incoming"}} {
					reviewPill(item.label, func() bool { return p.display.Get() == item.key }, func() { p.display.Set(item.key) })
				}
				spacer()
				if !narrow {
					ui.Show(func() bool { return p.display.Get() == "diff" }, func() {
						ui.Text("−  本地      +  文件").Style(s.FontSize(12), s.TextColor(gray), s.MaxLines(1))
					})
				}
				ui.DynamicOn(func() bool { return p.display.Get() == "local" }, func(local bool) {
					caption, source := "包内", c.incoming
					if local {
						caption, source = "本地", c.local
					}
					writingButton("复制"+caption+"全文", "copy", "", "", func() { ui.Current().WriteClipboard(source); p.feedback.Set("已请求复制" + caption + "文稿") })
				})
			})
			ui.DynamicOn(p.display.Get, func(mode string) { c.lines(mode, narrow) })
			ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				if !narrow {
					ui.Text("选择后，在下方一次应用").Style(s.FontSize(12), s.TextColor(gray), s.MinWidth(0), s.MaxLines(1))
				}
				spacer()
				for _, pick := range []mergeDecision{takeLocal, takeRemote} {
					label, _ := filePackDecision(filePackChange{choice: pick})
					reviewPill(label, func() bool { p.revision.Get(); return p.plan.changes[i].choice == pick }, func() { p.decide(i, pick) })
				}
			})
		})
	})
}
