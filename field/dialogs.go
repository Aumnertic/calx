package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *state) cancelModal() {
	var title, note string
	mode := a.modal.Peek()
	switch mode {
	case "discard":
		a.modal.Set(a.editing)
		return
	case "edit":
		if e := a.field.entry(a.editID); e != nil {
			title = e.Title
			note = e.Note
		}
	case "week":
		j := a.field.Board.Periods[weekKey(a.week)]
		title = j.Outlook
		note = j.Reflection
	default:
		a.dismiss()
		return
	}
	if title != a.input.Peek() || note != a.body.Peek() {
		a.editing = mode
		a.modal.Set("discard")
		return
	}
	a.dismiss()
}
func (a *state) dismiss() {
	a.modal.Set("")
	a.space = false
	a.drag = gesture{}
	a.area.Focus()
	a.wireFrom = ""
	a.connecting = false
	a.hover = hit{}
	a.repaint()
}
func (a *state) open(which string) {
	a.input.Set("")
	a.body.Set("")
	if which == "week" {
		j := a.field.Board.Periods[weekKey(a.week)]
		a.input.Set(j.Outlook)
		a.body.Set(j.Reflection)
	}
	if which == "edit" && a.editID != "" {
		e := a.field.entry(a.editID)
		if e == nil {
			return
		}
		a.input.Set(e.Title)
		a.body.Set(e.Note)
		a.kind.Set(e.Kind)
	}
	a.modal.Set(which)
}
func (a *state) newAt(pos Pt) { a.editID = ""; a.kind.Set("idea"); a.spawn = pos; a.open("edit") }
func (a *state) edit(id string) {
	if id == hub {
		a.open("week")
		return
	}
	if e := a.field.entry(id); e != nil {
		a.editID = id
		a.open("edit")
	}
}
func (a *state) saveSheet() {
	text := strings.TrimSpace(a.input.Peek())
	if text == "" {
		return
	}
	a.remember()
	if e := a.field.entry(a.editID); e != nil {
		e.Title = text
		e.Note = a.body.Peek()
	} else {
		now := time.Now()
		e := Entry{ID: fmt.Sprintf("field-%d", now.UnixNano()), At: now.Format("2006-01-02T15:04"), Title: text, Note: a.body.Peek(), Kind: a.kind.Peek()}
		a.field.Board.Entries = append(a.field.Board.Entries, e)
		at := a.spawn
		if a.view.Lens.Mode != "" {
			a.home()
			at = a.world(a.mid())
		}
		at = a.scene.vacant(at, e.ID)
		// Pan just enough to see the new sheet, without disturbing existing sheets.
		d := at.sub(a.view.Cam.Center)
		z := a.view.Cam.Zoom
		bx := max(0, a.size.X/(2*z)-167)
		by := max(0, (a.size.Y-210)/(2*z)-104)
		a.view.Cam.Center = at.sub(Pt{max(-bx, min(d.X, bx)), max(-by, min(d.Y, by))})
		a.field.Placed[e.ID] = at
		a.view.Selected = e.ID
	}
	a.dismiss()
	a.commit()
	a.flash("已保存在本地画布")
}
func (a *state) saveWeek() {
	a.remember()
	a.field.Board.Periods[weekKey(a.week)] = Journal{Outlook: a.input.Peek(), Reflection: a.body.Peek()}
	a.dismiss()
	a.commit()
	a.flash("已保存这一周的手记")
}
func (a *state) reviewDraft() {
	text := a.body.Peek()
	for _, id := range a.field.Tray {
		if e := a.field.entry(id); e != nil && !strings.Contains(text, e.Title) {
			if text != "" {
				text += "\n"
			}
			text += "· " + e.Title
		}
	}
	a.body.Set(text)
}
func (a *state) openResult(e Entry) { a.dismiss(); a.enter(Lens{Mode: "focus", ID: e.ID}) }
func (a *state) replace(f Field) {
	a.remember()
	a.field = f
	a.week = monday(a.today)
	a.dismiss()
	a.home()
	a.commit()
}
func (a *state) dialog() {
	mode := a.modal.Peek()
	width := s.Dynamic(func() s.Attr { return s.Width(s.Length(min(510, max(290, ui.Current().Size().Get().Width-32)))) })
	button := func(name string, action func(), active bool) ui.Element {
		fg, bg := body, hex("#F0F2F8")
		if active {
			fg, bg = white, violet
		}
		return ui.Button(name).Style(s.Background(bg), s.TextColor(fg), s.BorderWidth(0), s.Radius(9), s.Padding(8, 13), s.FontSize(13), s.Hover(s.Background(bg.Mix(ink, .08)))).OnClick(action)
	}
	sub := func(t string) { ui.Text(t).Style(s.FontSize(13), s.TextColor(gray), s.LineHeight(1.55), s.MaxLines(4)) }
	row := func(fn func()) { ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(fn) }
	title := func(t string) {
		row(func() {
			ui.Text(t).Style(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(ink), s.Grow(1))
			button("关闭", a.cancelModal, false)
		})
	}
	field := s.Of(s.Width(s.Fill), s.FontSize(15), s.Padding(11), s.Background(paper), s.TextColor(ink), s.BorderColor(border), s.Focused(s.BorderColor(violet)), s.Radius(10))
	ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Background(ink.Alpha(.21)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(width, s.Padding(22), s.Radius(21), s.Gap(14), s.Background(white), s.Shadow(s.BoxShadow{Y: 14, Blur: 52, Color: ink.Alpha(.13)})).Children(func() {
			switch mode {
			case "discard":
				title("放弃未保存的文字？")
				row(func() { button("放弃", a.dismiss, false); button("继续编辑", a.cancelModal, true) })
			case "search":
				title("在画布中定位")
				ui.TextInput(a.input).Placeholder("名称、想法、内容或主线…").OnSubmit(func() {
					if list := a.field.search(a.input.Peek()); len(list) > 0 {
						a.openResult(list[0])
					}
				}).Label("搜索").Style(field).Focus()
				ui.Dynamic(func() {
					list := a.field.search(a.input.Get())
					if len(list) == 0 {
						sub("没有匹配的记录。")
						return
					}
					for _, e := range list[:min(len(list), 7)] {
						ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Padding(8), s.Radius(8), s.Align(s.Center), s.Hover(s.Background(paper)), s.Cursor(s.CursorPointer)).OnClick(func() { a.openResult(e) }).Children(func() {
							ui.Text(names[e.Kind]).Style(s.FontSize(12), s.TextColor(tone(e)))
							ui.Text(e.Title).Style(s.FontSize(14), s.TextColor(ink), s.MaxLines(1), s.Grow(1))
							ui.Text("↗").Style(s.TextColor(gray))
						})
					}
					if len(list) > 7 {
						sub(fmt.Sprintf("共 %d 条，继续输入可缩小范围。", len(list)))
					}
				})
			case "week":
				title(weekRange(a.week) + "    周手记")
				sub("这一周，想把时间留给什么？")
				ui.TextArea(a.input).Label("展望").Style(field, s.Height(107)).Focus()
				sub("回顾 · 哪些事值得记住？")
				ui.TextArea(a.body).Placeholder("实际发生了什么…").Label("周报").Style(field, s.Height(156))
				row(func() {
					button(fmt.Sprintf("带入暂存的 %d 条", len(a.field.Tray)), a.reviewDraft, false).Disabled(len(a.field.Tray) == 0)
					ui.Box().Style(s.Grow(1))
					button("保存手记", a.saveWeek, true)
				})
			case "edit":
				if a.editID == "" {
					title("在这里记下")
					row(func() {
						for _, k := range []string{"idea", "activity", "track", "todo"} {
							ui.Button(names[k]).Style(s.FontSize(13), s.Grow(1), s.Radius(8), s.BorderWidth(0), s.Dynamic(func() s.Attr {
								if a.kind.Get() == k {
									return s.Of(s.TextColor(deep), s.Background(whiteTint(violet, .12)))
								}
								return s.Of(s.TextColor(gray), s.Background(paper))
							})).OnClick(func() { a.kind.Set(k) })
						}
					})
				} else {
					title("编辑" + names[a.kind.Peek()])
				}
				ui.TextInput(a.input).Placeholder("标题").OnSubmit(a.saveSheet).Label("标题").Style(field).Focus()
				ui.TextArea(a.body).Placeholder("这件事的来龙去脉…").Label("内容").Style(field, s.Height(170))
				if e := a.field.entry(a.editID); e != nil && e.Next != "" {
					sub("下一步 · " + e.Next)
				}
				row(func() {
					if e := a.field.entry(a.editID); e != nil {
						label := "下周一提醒我"
						button(label, func() { a.dismiss(); a.act(hit{cmd: "later", id: e.ID}) }, false)
						if e.Kind == "todo" {
							toggle := "完成"
							if e.Status == "done" {
								toggle = "重新打开"
							}
							button(toggle, func() {
								a.remember()
								if e.Status == "done" {
									e.Status = ""
								} else {
									e.Status = "done"
								}
								a.dismiss()
								a.commit()
							}, false)
						}
					}
					ui.Box().Style(s.Grow(1))
					button("保存", a.saveSheet, true).Disabled(func() bool { return strings.TrimSpace(a.input.Get()) == "" })
				})
			case "proposal":
				l := a.field.Board.Links[a.proposal]
				title("确认关联")
				sub("来自 " + l.By + " 的建议。确认前不会计入进展。")
				sub(a.field.entry(l.From).Title + "  ·  " + verbs[l.Rel][0] + "  ·  " + a.field.entry(l.To).Title)
				row(func() {
					button("忽略", func() {
						a.remember()
						a.field.Board.Links = append(a.field.Board.Links[:a.proposal], a.field.Board.Links[a.proposal+1:]...)
						a.dismiss()
						a.commit()
						a.flash("已忽略建议")
					}, false)
					button("确认关联", func() {
						a.remember()
						a.field.Board.Links[a.proposal].Proposed = false
						a.dismiss()
						a.commit()
						a.flash("已确认关联")
					}, true)
				})
			case "link":
				title("它们有什么联系？")
				first, other := a.field.entry(a.wireFrom), a.field.entry(a.destination)
				if first == nil || other == nil {
					return
				}
				sub(first.Title + "    →    " + other.Title)
				for _, rel := range []string{"related", "inspired", "progress", "part", "requires", "supports"} {
					button(verbs[rel][0], func() {
						next := a.field.clone()
						if next.link(first.ID, other.ID, rel) {
							a.remember()
							a.field = next
							a.commit()
							a.flash("已建立关联 · " + verbs[rel][0])
						} else {
							a.flash("已有相同关联，或会造成循环依赖")
						}
						a.dismiss()
					}, false).Style(s.Width(s.Fill))
				}
			case "import", "clear":
				if mode == "clear" {
					title("开始一张空白画布")
					sub("替换当前画布。可以先在操作指南中复制备份，替换后也能在本次会话内撤销。")
				} else {
					title("导入看板副本")
					sub(fmt.Sprintf("读取到 %d 条记录与 %d 个关联。确认将替换当前画布，不会写回原看板。", len(a.pending.Board.Entries), len(a.pending.Board.Links)))
				}
				row(func() {
					button("取消", a.dismiss, false)
					button("确认替换", func() {
						if mode == "clear" {
							a.replace(empty())
						} else {
							a.replace(*a.pending)
						}
					}, true)
				})
			case "help":
				title("calx Field")
				sub(a.field.Source + "  ·  本机保存，桌面与浏览器各自独立。示例中的日期和进展仅供体验。")
				sub("拖动空白处平移，滚轮缩放，触控板双指滑动或捏合。按住空格可以从卡片上平移。")
				sub("单击卡片选择，双击聚焦关联，点顶部标题定位原卡片。Esc 返回，F 查看全部，0 回到本周中心。")
				sub("N 新建　 / 搜索　 L 连线　 T 暂存　 E 编辑\n双击空白处记录，拖到周卡暂存。拖入上一版看板导出的 JSON 可以换用自己的数据。")
				row(func() {
					button("复制看板 JSON", func() {
						raw, _ := json.Marshal(a.field.Board)
						ui.Current().WriteClipboard(string(raw))
						a.dismiss()
						a.flash("已请求复制看板内容，不含画布位置")
					}, true)
					button("新画布", func() { a.open("clear") }, false)
				})
			}
		})
	})
}

func (s Scene) vacant(start Pt, except string) Pt {
	clear := func(p Pt) bool {
		for _, n := range s.Nodes {
			if n.ID != except && math.Abs(float64(n.P.X-p.X)) < float64(n.W/2+151) && math.Abs(float64(n.P.Y-p.Y)) < float64(n.H/2+109) {
				return false
			}
		}
		return true
	}
	if clear(start) {
		return start
	}
	for r := 1; r <= 20; r++ {
		for i := 0; i < 24; i++ {
			angle := float64(i) * math.Pi / 12
			candidate := start.add(Pt{float32(math.Cos(angle)) * float32(76*r), float32(math.Sin(angle)) * float32(60*r)})
			if clear(candidate) {
				return candidate
			}
		}
	}
	return start.add(Pt{0, -1300})
}
