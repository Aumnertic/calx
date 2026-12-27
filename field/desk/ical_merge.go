package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Timing is one unit. Applying a remote end without its matching anchor,
// or a changed rule without its exceptions, could change the wrong dates.
type icalTiming struct {
	At, End, Zone string
	Rule          ScheduleRule
	Exceptions    map[string]ScheduleException
}

func (r icalRecord) timing() icalTiming {
	s := r.spec
	if s.Task != nil {
		return icalTiming{At: s.Task.Start, End: s.Task.Due, Zone: s.Zone}
	}
	return icalTiming{r.event.At, s.End, s.Zone, s.Rule, s.Exceptions}
}

func (r icalRecord) fingerprints() map[string]string {
	fields := map[string]string{
		"title":    syncFingerprint(r.event.Title),
		"note":     syncFingerprint(r.event.Note),
		"location": syncFingerprint(r.spec.Location),
		"class":    syncFingerprint(r.spec.Class),
		"timing":   syncFingerprint(r.timing()),
		"alert":    syncFingerprint(r.spec.Reminder),
		"status":   syncFingerprint(r.detail("status")),
	}
	if r.spec.Task != nil || len(r.spec.ExtraReminders) > 0 {
		fields["alert"] = syncFingerprint(r.detail("alert"))
	}
	return fields
}

var icalColumns = []struct{ key, title string }{
	{"title", "标题"}, {"note", "备注"}, {"location", "地点"}, {"timing", "起止、时区与重复"}, {"alert", "提前提醒"},
	{"status", "待办状态和优先级"}, {"class", "公开范围标注"},
}

func (r icalRecord) detail(key string) string {
	switch key {
	case "title":
		return r.event.Title
	case "note":
		return r.event.Note
	case "location":
		return r.spec.Location
	case "class":
		switch r.spec.Class {
		case "PRIVATE":
			return "私人"
		case "CONFIDENTIAL":
			return "机密"
		}
		return "无私人标注"
	case "status":
		if t := r.spec.Task; t != nil {
			name := "未完成"
			if t.InProgress {
				name = "进行中"
			}
			if r.event.Status == "done" {
				name = "已完成"
			}
			if t.Completed != "" {
				name += "  " + t.Completed
			}
			if t.Progress != nil {
				name += fmt.Sprintf("  %d%%", *t.Progress)
			}
			if t.Priority != 0 {
				name += fmt.Sprintf("  优先级 %d", t.Priority)
			}
			return name
		}
		return ""
	case "alert":
		if r.spec.Reminder == nil {
			return "关闭"
		}
		at := "开始"
		if t := r.spec.Task; t != nil && t.DueAlarm {
			at = "截止"
		}
		return at + "前 " + r.spec.reminderText() + " 分钟"
	case "timing":
		if t := r.spec.Task; t != nil {
			return "开始  " + cmp.Or(scheduleClockText(t.Start), "未指定") + "\n截止  " + cmp.Or(scheduleClockText(t.Due), "未指定") + "  " + r.spec.Zone
		}
		parts := []string{scheduleClockText(r.event.At)}
		if r.spec.End != "" {
			parts = append(parts, "至 "+scheduleClockText(r.spec.End))
		}
		if r.spec.Zone != "" {
			parts = append(parts, r.spec.Zone)
		}
		parts = append(parts, scheduleSummary(r.spec))
		for _, k := range slices.Sorted(maps.Keys(r.spec.Exceptions)) {
			x := r.spec.Exceptions[k]
			if x.Canceled {
				parts = append(parts, k+" 跳过")
				continue
			}
			desc := k + " 改到 " + scheduleClockText(x.At)
			if x.End != "" {
				desc += " 至 " + scheduleClockText(x.End)
			}
			if x.Title != "" {
				desc += " · " + x.Title
			}
			if x.Note != nil {
				desc += " · " + cmp.Or(*x.Note, "清空备注")
			}
			parts = append(parts, desc)
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

type icalDifference struct {
	key, title, left, right string
	conflict, take          bool
}

type icalUpdate struct {
	id, guard string
	fields    []icalDifference
}

func (r *icalRecord) compare(f *Field, id string) {
	old := f.entry(id)
	if old == nil || old.Status == "paused" || old.Kind == "event" && old.Status != "" || f.Bin[id] != "" {
		r.problem = "工作区已有暂停、完成或移入回收站的同 UID 日程，已保留"
		return
	}
	s := f.Schedules[id]
	if old.Kind != r.event.Kind {
		r.problem = "同一 UID 的条目类型不同，已保留本地版本"
		return
	}
	if s.UID == "" {
		r.problem = "这是本机日程的导出副本，已保留原件"
		return
	}
	local := icalRecord{event: *old, spec: s}
	before, after := local.fingerprints(), r.fingerprints()
	change := &icalUpdate{id: id, guard: syncFingerprint(before)}
	for _, c := range icalColumns {
		base := s.ImportBase[c.key]
		if before[c.key] == after[c.key] || base == after[c.key] {
			continue
		}
		changedHere := before[c.key] != base
		change.fields = append(change.fields, icalDifference{
			key: c.key, title: c.title, left: local.detail(c.key), right: r.detail(c.key),
			conflict: changedHere, take: !changedHere,
		})
	}
	if len(change.fields) == 0 {
		r.problem = "相同 UID 的文件内容未变，保留本地记录"
		return
	}
	r.update = change
}

func (r icalRecord) applyUpdate(f *Field) error {
	u := r.update
	if u == nil {
		return errors.New("没有复核过的更新")
	}
	e := f.entry(u.id)
	s := f.Schedules[u.id]
	if e == nil || e.Kind != r.event.Kind || e.Status == "paused" || f.Bin[u.id] != "" || s.UID != r.spec.UID {
		return errors.New("日程已变化，请重新预览")
	}
	local := icalRecord{event: *e, spec: s}
	if syncFingerprint(local.fingerprints()) != u.guard {
		return errors.New("预览后又发生本地编辑，请重新比较")
	}
	if s.ImportBase == nil {
		s.ImportBase = map[string]string{}
	}
	hashes := r.fingerprints()
	taken := 0
	for _, c := range u.fields {
		if !c.take {
			continue
		}
		taken++
		switch c.key {
		case "title":
			e.Title = r.event.Title
		case "note":
			e.Note = r.event.Note
		case "location":
			s.Location = r.spec.Location
		case "class":
			s.Class = r.spec.Class
		case "timing":
			if t := r.spec.Task; t != nil && s.Task != nil {
				s.Task.Start, s.Task.Due, s.Zone = t.Start, t.Due, r.spec.Zone
				e.Due = r.event.Due
				if t.Start != "" {
					e.At = r.event.At
				}
				break
			}
			e.At = r.event.At
			s.End, s.Zone, s.Rule, s.Exceptions = r.spec.End, r.spec.Zone, r.spec.Rule, r.spec.Exceptions
		case "alert":
			s.Reminder = r.spec.Reminder
			s.ExtraReminders = slices.Clone(r.spec.ExtraReminders)
			if s.Task != nil && r.spec.Task != nil {
				s.Task.DueAlarm = r.spec.Task.DueAlarm
			}
		case "status":
			if src := r.spec.Task; src != nil && s.Task != nil {
				e.Status = r.event.Status
				s.Task.Completed, s.Task.InProgress, s.Task.Progress, s.Task.Priority = src.Completed, src.InProgress, src.Progress, src.Priority
			}
		}
		s.ImportBase[c.key] = hashes[c.key]
	}
	if taken == 0 {
		return errors.New("没有选择更新字段")
	}
	f.storeSchedule(e.ID, s)
	return nil
}

func (x *icalExchange) reviewRow() {
	row := &x.rows[x.review-1]
	agendaLine(row.event.Title, 16, ink, s.Semibold).Style(s.Width(s.Fill))
	agendaSub("左侧是本地内容，右侧是日历文件。标记为本地已改的字段默认保留。勾选要采用的文件字段，返回预览后再统一导入。")
	fields := slices.Clone(row.update.fields)
	for i := range fields {
		diff := &fields[i]
		take := ui.NewSignal(diff.take)
		label := diff.title
		if diff.conflict {
			label += "  ·  本地已改"
		}
		scheduleToggle(label, take.Get, func() { diff.take = !diff.take; take.Set(diff.take) })
		ui.DynamicOn(func() bool { return ui.Current().Size().Get().Width < 520 }, func(narrow bool) {
			column := func(label, body string) {
				width := agendaGrow()
				if narrow {
					width = s.Width(s.Fill)
				}
				ui.Column().Style(width, s.Gap(6), s.Padding(9), s.Background(paper), s.Radius(8), s.MinWidth(0)).Children(func() {
					agendaLine(label, 12, gray, s.Medium)
					ui.Text(cmp.Or(body, "（空）")).Style(s.Width(s.Fill), s.TextColor(ink), s.FontSize(13), s.LineHeight(1.5), s.NoShrink(true))
				})
			}
			pair := func() { column("本地", diff.left); column("文件", diff.right) }
			if narrow {
				ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4)).Children(pair)
			} else {
				ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Start), s.Gap(7)).Children(pair)
			}
		})
	}
	agendaRow(func() {
		agendaAction("取消复核", "arrow-left", "取消", func() { x.review = 0; x.changed() })
		agendaAction("全部保留本地", "", "保留本地", func() { row.selected = false; x.review = 0; x.changed() })
		agendaPrimary("采用所选字段", "check", "采用所选字段", func() {
			row.update.fields = fields
			row.selected = slices.ContainsFunc(fields, func(field icalDifference) bool { return field.take })
			x.review = 0
			x.changed()
		})
	})
}

func (x *icalExchange) reviewButton(i int) {
	r := &x.rows[i]
	conflicts := 0
	for _, d := range r.update.fields {
		if d.conflict {
			conflicts++
		}
	}
	label := fmt.Sprintf("%d 个字段有变化", len(r.update.fields))
	if conflicts > 0 {
		label += fmt.Sprintf("  ·  %d 处本地已改", conflicts)
	}
	icon := "arrow-right-left"
	if r.selected {
		label = "已选更新  ·  " + label
		icon = "square-check"
	}
	ui.ButtonBase().Label("复核日程 "+r.event.Title).OnClick(func() { x.review = i + 1; x.changed() }).
		Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(9), s.Padding(10, 8), s.Radius(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(white))).Children(func() {
		settingsIcon(icon, 16, deep)
		ui.Column().Style(agendaGrow(), s.Gap(5)).Children(func() {
			agendaLine(r.event.Title, 14, ink, s.Medium).Style(s.Width(s.Fill))
			agendaSub(label)
		})
		agendaLine("复核", 13, deep, s.Medium)
	})
}
