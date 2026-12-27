package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func (a *state) periodReviewPage() {
	r := a.periodReview
	if r == nil {
		return
	}
	ui.Column().Role(ui.RoleDialog).Label(r.span.name+"度回顾").
		Style(agendaFill(), s.Background(paper), s.Align(s.Center)).
		Children(func() {
			ui.Watch(r.changed, func(dirty, _ bool) { a.dirty = dirty })
			for _, mod := range []ui.Modifiers{ui.Ctrl, ui.Super} {
				ui.Shortcut(mod, ui.KeyS, r.save)
				ui.Shortcut(mod, ui.KeyF, func() {
					if r.composing() {
						return
					}
					r.stage.Set("material")
					r.writing.Set(false)
					ui.Current().Post(func() {
						if a.modal.Peek() == "periodReview" && r.search != nil {
							r.search.Focus()
						}
					})
				})
				ui.Shortcut(mod|ui.Shift, ui.KeyR, func() {
					if r.stage.Peek() == "preview" {
						r.write(r.target.Peek())
					} else if !r.composing() {
						r.stage.Set("preview")
					}
				})
			}
			ui.DynamicOn(r.size, r.header)
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1150), agendaVertical(), s.Dynamic(func() s.Attr {
				l := r.size()
				if l.tiny {
					return s.Padding(3, 12)
				}
				if l.compact {
					return s.Padding(8, 20)
				}
				return s.Padding(18, 28)
			})).Children(func() {
				r.workspace()
				ui.DynamicOn(r.stage.Get, func(stage string) {
					switch stage {
					case "overview":
						ui.DynamicOn(r.active.Get, r.overview)
					case "preview":
						r.preview()
					}
				})
			})
			r.notice()
			ui.DynamicOn(r.size, r.footer)
		})
}
func (r *periodReviewSession) size() reviewSize {
	return reviewMeasurement(r.a)
}
func (r *periodReviewSession) header(l reviewSize) {
	tabs := func() {
		ui.Row().Role(ui.RoleTabList).Label("回顾步骤").Style(s.Align(s.Center), s.Gap(3), s.NoShrink(true), s.Justify(s.Center)).Children(func() {
			for _, step := range [][2]string{{"overview", "概览"}, {"material", "挑选记录"}, {"preview", "校阅"}} {
				reviewPill(step[1], func() bool { return r.stage.Get() == step[0] }, func() {
					if r.composing() {
						return
					}
					if step[0] == "material" {
						r.writing.Set(false)
					}
					r.stage.Set(step[0])
				})
			}
		})
	}
	pad := s.Padding(16, 22)
	if l.single || l.compact {
		pad = s.Padding(8, 10)
	}
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), pad, s.Align(s.Center), s.Gap(6)).Children(func() {
		reviewSpace(func() {
			writingButton("退出周期回顾", "arrow-left", "", "Esc", r.a.cancelModal)
			if !l.single {
				writingRule(true)
			}
			reviewCaption(r.span.name+"度回顾", 14, body, s.Medium)
		})
		if !l.single {
			tabs()
		}
		reviewSpace(func() {
			spacer()
			ui.Text(func() string {
				if r.changed() {
					return "未保存"
				}
				return ""
			}).Style(s.TextColor(gray), s.FontSize(12), s.MaxLines(1))
			writingButton("保存手记", "save", "保存", "⌘ S", r.save).Style(s.Background(whiteTint(violet, .14)))
		})
	})
	if l.single {
		tabs()
		ui.Box().Style(s.Height(8), s.NoShrink(true))
	}
}
func (r *periodReviewSession) notice() {
	ui.Dynamic(func() {
		err := r.a.formError.Get()
		if err == "" {
			err = r.a.readErr
		}
		if err == "" {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.MaxWidth(1100), s.Padding(4, 14), s.Gap(7), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Text(err).Style(agendaGrow(), s.TextColor(colors["orange"]), s.FontSize(13), s.LineHeight(1.4), s.MaxLines(3))
			writingButton("复制草稿", "copy", "复制草稿", "", r.copy)
		})
	})
}
func (r *periodReviewSession) footer(l reviewSize) {
	pad := s.Padding(13, 25, 19, 25)
	if l.single || l.compact {
		pad = s.Padding(8, 10)
	}
	ui.Row().Style(s.Width(s.Fill), s.MaxWidth(1120), pad, s.Gap(6), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		ui.DynamicOn(r.stage.Get, func(stage string) {
			switch stage {
			case "overview":
				writingButton("撰写"+r.span.name+"报", "square-pen", "写"+r.span.name+"报", "", func() { r.write(1) })
			case "material":
				if l.single {
					ui.DynamicOn(r.writing.Get, func(on bool) {
						if on {
							writingButton("返回记录", "layers", "记录", "", func() { r.writing.Set(false) })
						} else {
							writingButton("编辑手记", "square-pen", "写手记", "", func() { r.write(r.target.Peek()) })
						}
					})
				} else {
					writingButton("回到概览", "arrow-left", "概览", "", func() { r.stage.Set("overview") })
				}
			case "preview":
				writingButton("返回编辑", "square-pen", "继续编辑", "⇧ ⌘ R", func() { r.write(r.target.Peek()) })
			}
			ui.Text(r.message).Style(agendaGrow(), s.FontSize(12), s.TextColor(gray), s.MaxLines(1)).TooltipTruncated()
			switch stage {
			case "overview":
				writingButton("选择记录", "arrow-right", "选择记录", "", func() { r.showEvidence("all", "") }).Style(s.Background(white))
			case "material":
				writingButton("预览合并", "book-open", "预览合并", "⇧ ⌘ R", func() {
					if !r.composing() {
						r.stage.Set("preview")
					}
				}).Style(s.Background(white))
			case "preview":
				writingButton("确认保存手记", "check-check", "保存手记", "⌘ S", r.save).Style(s.Background(whiteTint(violet, .15)))
			}
		})
	})
}

func reviewUnitTitle(p period) string {
	if p.unit == "day" {
		return p.start.Format("1 月 2 日") + "  周" + agendaWeekday(p.start)
	}
	if p.unit == "week" {
		return directionWindow(p)
	}
	return p.label()
}
func (r *periodReviewSession) overview(p period) {
	snapshot := r.snapshot(p)
	ui.ScrollView().Label("周期概览").Style(s.Width(s.Fill), agendaVertical(), s.Gap(18), s.Padding(0, 6, 20, 0)).Children(func() {
		if p != r.span {
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(7)).Children(func() {
				writingButton("上一级", "arrow-left", "上一级", "", r.ascend)
				reviewCaption("手记 · "+r.span.label(), 13, gray, s.Regular)
			})
		}
		ui.Text(reviewUnitTitle(p)).Style(s.TextColor(ink), s.FontWeight(s.Semibold), s.LineHeight(1.3), s.NoShrink(true), s.Dynamic(func() s.Attr {
			if r.size().tiny {
				return s.FontSize(24)
			}
			return s.FontSize(32)
		}))
		if p.unit == "week" && (p.start.Before(r.span.start) || p.end.After(r.span.end)) {
			agendaSub("这里展示完整七天。汇总只统计所选月份或年份内的部分。")
		}
		ui.DynamicOn(r.size, func(l reviewSize) { r.metrics(snapshot, l) })
		if len(snapshot.samples) == 0 {
			directionEmpty("这一段没有可回顾的记录。可以直接书写。")
		}
		if p.unit == "month" && (monday(p.start) != p.start || monday(p.end) != p.end) {
			agendaSub("下表按完整自然周展示，月度统计只计月内的部分。")
		}
		r.breakdown(snapshot)
		r.subjectRows(snapshot)
		if snapshot.plans > 0 {
			details := "计划时长取有起止时刻的日程。跨期部分分开计算，重叠时段只计一次。"
			if snapshot.allDay+snapshot.points > 0 {
				details += fmt.Sprintf("另有 %d 项全天和 %d 项只记录开始时刻的日程。", snapshot.allDay, snapshot.points)
			}
			agendaSub(details)
		}
		if snapshot.done > 0 {
			agendaSub("完成项优先按完成时间归入。缺少完成时间的记录按截止日或创建日列出，状态为当前值。")
		}
	})
}

type reviewMetric struct{ name, value, caption, kind string }

func (r *periodReviewSession) metrics(snap periodSnapshot, l reviewSize) {
	hrs := "—"
	if snap.planned > 0 {
		hrs = periodDuration(snap.planned)
	}
	metrics := []reviewMetric{
		{"活动记录", fmt.Sprint(snap.activities), "按记录日期", "activity"},
		{"计划时长", hrs, fmt.Sprintf("%d 项日程", snap.plans), "plan"},
		{"已回看", fmt.Sprint(snap.reviewed), fmt.Sprintf("另有 %d 项回看提醒", snap.pending), "review"},
		{"现已完成", fmt.Sprint(snap.done), "目标与待办", "done"},
	}
	width := 4
	if l.single {
		width = 2
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.NoShrink(true)).Children(func() {
		for i := 0; i < len(metrics); i += width {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(5), s.NoShrink(true)).Children(func() {
				for _, m := range metrics[i : i+width] {
					ui.ButtonBase().Label("查看"+m.name).OnClick(func() { r.showEvidence(m.kind, "") }).
						Style(agendaGrow(), s.Padding(10, 12), s.Hover(s.Background(white)), s.Background(page), s.Radius(11), s.Cursor(s.CursorPointer)).
						Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
								reviewCaption(m.name, 12.5, gray, s.Medium)
								size := float32(22)
								if l.tiny {
									size = 17
								}
								reviewCaption(m.value, size, ink, s.Semibold)
								reviewCaption(m.caption, 12, gray, s.Regular)
							})
						})
				}
			})
		}
	})
}
func shortReviewClock(d time.Duration) string {
	if d <= 0 {
		return "—"
	}
	minutes := int(d / time.Minute)
	if minutes == 0 {
		return "<1 分"
	}
	if minutes < 60 {
		return fmt.Sprintf("%d 分", minutes)
	}
	return fmt.Sprintf("%d:%02d", minutes/60, minutes%60)
}

// Each child is a whole week (Monday–Sunday) or month. A parent period
// is calculated independently, never as the sum of overlapping weeks.
func (r *periodReviewSession) breakdown(parent periodSnapshot) {
	parts := parent.parts()
	if len(parts) == 0 {
		return
	}
	maxActivity := 1
	for _, p := range parts {
		maxActivity = max(maxActivity, r.snapshot(p).activities)
	}
	ui.DynamicOn(r.size, func(l reviewSize) {
		fixed := float32(86)
		nameWidth := float32(190)
		if l.single {
			fixed = 65
			nameWidth = 142
		}
		if l.tiny {
			fixed = 47
			nameWidth = 78
		}
		num := func(value string, fg col) {
			reviewCaption(value, 12.5, fg, s.Regular).Style(s.Width(s.Px(fixed)), s.TextAlign(s.End))
		}
		heading := map[string]string{"year": "月份", "month": "整周", "week": "日期"}[parent.p.unit]
		ui.Column().Style(s.Width(s.Fill), s.Gap(1), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(5, 5), s.Gap(2), s.NoShrink(true)).Children(func() {
				reviewCaption(heading, 13, gray, s.Medium).Style(agendaGrow())
				num("活动", gray)
				num("时长", gray)
				num("回看", gray)
				num("完成", gray)
				if !l.tiny {
					ui.Box().Style(s.Width(22))
				}
			})
			for _, part := range parts {
				piece := r.snapshot(part)
				label := periodChildLabel(part)
				if l.tiny && part.unit == "week" {
					label = part.start.Format("1/2") + "–" + part.end.AddDate(0, 0, -1).Format("1/2")
				}
				ui.ButtonBase().Label("展开 "+periodChildLabel(part)).OnClick(func() { r.drill(part) }).
					Style(s.Width(s.Fill), s.Padding(9, 5), s.Gap(2), s.Align(s.Center), s.Cursor(s.CursorPointer), s.NoShrink(true), s.Radius(8), s.Hover(s.Background(white))).
					Children(func() {
						fg := body
						if len(piece.samples) == 0 {
							fg = dim
						}
						reviewCaption(label, 13.5, fg, s.Medium).Style(s.Width(s.Px(nameWidth)))
						ui.Row().Style(agendaGrow(), s.Align(s.Center)).Children(func() {
							if piece.activities > 0 && !l.tiny {
								ui.Box().Style(s.Height(4), s.Radius(2), s.Width(s.Percent(96*float32(piece.activities)/float32(maxActivity))), s.Background(violet.Alpha(.7)))
							}
						})
						count := func(n int) {
							if n == 0 {
								num("·", dim)
							} else {
								num(fmt.Sprint(n), body)
							}
						}
						count(piece.activities)
						num(shortReviewClock(piece.planned), fg)
						count(piece.reviewed)
						count(piece.done)
						if !l.tiny {
							ui.Box().Style(s.Width(7))
							writingIcon("chevron-right", 13, dim)
						}
					})
			}
		})
	})
}

func (r *periodReviewSession) subjectRows(snapshot periodSnapshot) {
	if len(snapshot.subjects) == 0 {
		return
	}
	ids := slices.Sorted(maps.Keys(snapshot.subjects))
	slices.SortStableFunc(ids, func(a, b string) int { return snapshot.subjects[b].activities - snapshot.subjects[a].activities })
	directionSubhead("关联的主线与目标", len(ids), r.a.field.Settings.HideCounts)
	limit := ui.NewSignal(8)
	ui.DynamicOn(limit.Get, func(n int) {
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(2)).Children(func() {
			for _, id := range ids[:min(n, len(ids))] {
				e := r.a.field.entry(id)
				totals := snapshot.subjects[id]
				ui.ButtonBase().Label("只看「"+e.Title+"」").OnClick(func() { r.showEvidence("all", id) }).
					Style(s.Width(s.Fill), s.Padding(8, 6), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(white)), s.Radius(9)).Children(func() {
					writingIcon(kindIcons[e.Kind], 15, gray)
					reviewCaption(e.Title, 14, ink, s.Medium).Style(agendaGrow())
					reviewCaption(fmt.Sprintf("%d 条活动", totals.activities), 12.5, gray, s.Regular)
					if totals.planned > 0 {
						reviewCaption(shortReviewClock(totals.planned), 12.5, body, s.Regular)
					}
					writingIcon("chevron-right", 14, gray)
				})
			}
			if len(ids) > n {
				writingButton("更多关联方向", "chevron-down", "显示更多", "", func() { limit.Set(n + 20) })
			}
		})
	})
}

func (r *periodReviewSession) preview() {
	ui.ScrollView().Label("周期手记预览").Style(s.Width(s.Fill), agendaVertical(), s.Align(s.Center)).
		Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(760), s.NoShrink(true), s.Padding(12, 16, 55, 16), s.Gap(18)).Children(func() {
				reviewCaption(r.span.label()+" · 手记", 23, ink, s.Semibold)
				for i, part := range r.lines {
					if i == 1 {
						writingRule(false)
					}
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						reviewCaption(r.fieldLabel(i), 18, body, s.Semibold)
						spacer()
						writingButton("修改"+r.fieldLabel(i), "square-pen", "修改", "", func() { r.write(i) })
					})
					before := []string{r.original.Outlook, r.original.Reflection}[i]
					if before != part.text.Peek() && before != "" {
						on := ui.NewSignal(false)
						writingButton("对照原"+r.fieldLabel(i), "history", "对照原文", "", func() { on.Set(!on.Peek()) })
						ui.DynamicOn(on.Get, func(visible bool) {
							if visible {
								directionText(before, 14, gray)
								writingRule(false)
							}
						})
					}
					if strings.TrimSpace(part.text.Peek()) == "" {
						directionEmpty("尚未填写")
					} else {
						markdown.View(part.text, readingOptions(17, 1.72))
					}
				}
			})
		})
}
