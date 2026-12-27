package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Return only actual material. The user chooses what to carry; a lack of
// recorded activity cannot tell whether the work was finished or forgotten.
func (r *reviewSession) carryGroups(mode, filter string) []reviewGroup {
	f := &r.a.field
	week := r.data.week
	prior := weekKey(week.start.AddDate(0, 0, -7))
	latest := latestCarry(f.Carry, week.key())
	seen := map[string]bool{}
	var out []reviewGroup
	add := func(title, icon string, items []reviewFact) {
		var rows []reviewFact
		for _, entry := range items {
			if seen[entry.id] || !matches(filter, title, entry.title, entry.detail, entry.note, entry.next) {
				continue
			}
			seen[entry.id] = true
			rows = append(rows, entry)
		}
		if len(rows) > 0 {
			out = append(out, reviewGroup{title, icon, rows})
		}
	}
	// Pending decisions remain accessible until the whole review is saved.
	var pending []reviewFact
	for _, decision := range r.carry.pending {
		if e := f.entry(decision.EntryID); e != nil {
			pending = append(pending, reviewEntry(e, decision.At, decision.label()))
		}
	}
	if mode == "open" || mode == "history" {
		add("本次决定", "check-check", pending)
	}
	switch mode {
	case "open":
		var follow, untouched []reviewFact
		for i := range f.Board.Entries {
			e := &f.Board.Entries[i]
			if f.Bin[e.ID] != "" || e.Status != "" || e.At >= day(week.end) {
				continue
			}
			decision := latest[e.ID]
			if decision.Action == "follow" && decision.Week == prior {
				follow = append(follow, reviewEntry(e, decision.At, cmp.Or(decision.Reason, "上周选择继续跟进")))
			}
			if (e.Kind == "todo" || e.Kind == "goal") && e.Due < day(week.end) && decision.Week < prior && decision.Action != "release" && decision.Action != "todo" {
				untouched = append(untouched, reviewEntry(e, e.At, names[e.Kind]+" · "+reviewDate(e.At)+" 创建"))
			}
		}
		add("上周决定继续跟进", "arrow-right", follow)
		for _, target := range [][2]string{{prior, "上周关注，仍在进行"}, {week.key(), "本周关注"}} {
			var rows []reviewFact
			for _, id := range f.Directions[target[0]] {
				e := directionRecord(f, id)
				if e == nil || e.Status != "" {
					continue
				}
				action := latest[id]
				if action.Week >= target[0] && (action.Action == "release" || action.Action == "later" || action.Action == "todo") {
					continue
				}
				rows = append(rows, reviewEntry(e, e.At, cmp.Or(e.Next, e.Progress, names[e.Kind])))
			}
			add(target[1], "circle-check", rows)
		}
		slices.SortStableFunc(untouched, func(a, b reviewFact) int { return cmp.Compare(a.stamp, b.stamp) })
		add("未完成的目标与待办", "circle", untouched)
	case "due":
		var rows []reviewFact
		for _, g := range r.data.sources[reviewQuiet] {
			for _, row := range g.rows {
				if strings.Contains(row.detail, "回看") || strings.Contains(row.detail, "截止") {
					rows = append(rows, row)
				}
			}
		}
		add("到期的回看与截止", "clock", rows)
	case "next":
		for _, group := range r.data.sources[reviewUpcoming] {
			add(group.title, group.icon, group.rows)
		}
	case "loose":
		var loose []reviewFact
		for i := range f.Board.Entries {
			e := &f.Board.Entries[i]
			if e.At >= day(week.end) || f.Bin[e.ID] != "" || r.carry.related[e.ID] || e.Status == "paused" {
				continue
			}
			if e.Kind != "activity" && e.Kind != "idea" && e.Kind != "todo" {
				continue
			}
			loose = append(loose, reviewEntry(e, e.At, reviewDate(e.At)+"  ·  "+names[e.Kind]))
		}
		slices.SortStableFunc(loose, func(a, b reviewFact) int { return cmp.Compare(b.stamp, a.stamp) })
		add("没有已确认关联", "circle-dashed", loose)
	case "history":
		var history []reviewFact
		for i := len(f.Carry) - 1; i >= 0; i-- {
			item := f.Carry[i]
			title, kind := cmp.Or(item.Subject, item.EntryID), ""
			if e := f.entry(item.EntryID); e != nil {
				title, kind = e.Title, e.Kind
			}
			if !matches(filter, title, item.Title, item.Subject, item.Reason, item.label(), item.Week) {
				continue
			}
			detail := strings.TrimPrefix(item.Week, "week/") + " · " + item.label()
			if f.Bin[item.EntryID] != "" {
				detail += " · 回收站"
			}
			history = append(history, reviewFact{id: item.EntryID, title: title, kind: kind, note: strings.Join([]string{item.Title, item.Subject, item.Reason, item.Week}, " "), detail: detail})
		}
		add("全部周次 · 最近决定在前", "history", history)
	}
	return out
}

var carryCategories = [][2]string{
	{"open", "未结"}, {"due", "到期"}, {"next", "安排"}, {"loose", "未关联"}, {"notes", "手记"}, {"history", "历史"},
}

func (r *reviewSession) carryTabs() {
	ui.Row().Role(ui.RoleTabList).Label("承接筛选").Style(s.Width(s.Fill), s.Gap(2), s.NoShrink(true)).Children(func() {
		for _, opt := range carryCategories {
			reviewPill(opt[1], func() bool { return opt[0] == r.carry.filter.Get() }, func() {
				r.carry.filter.Set(opt[0])
				r.search.Set("")
				r.expanded.Set("")
				r.materials.ScrollTo(0, 0)
			}).Style(s.Grow(1), s.Height(29), s.Padding(0, 3))
		}
	})
}
func (r *reviewSession) carryList(mode, filter string) {
	r.trayRevision.Get()
	groups := r.carryGroups(mode, filter)
	if len(groups) == 0 {
		message := map[string]string{
			"open":    "没有待跟进的上周关注或未结事项。",
			"due":     "没有到期的主线或待办。",
			"next":    "下周没有已记录的安排。",
			"loose":   "没有未关联的活动、想法或待办。",
			"history": "还没有保存过承接决定。",
		}[mode]
		if filter != "" {
			message = "没有匹配的记录。"
		}
		directionEmpty(message)
		return
	}
	for _, group := range groups {
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(4, 6), s.Gap(7), s.Align(s.Center)).Children(func() {
				writingIcon(group.icon, 15, gray)
				reviewCaption(group.title, 13, gray, s.Medium)
				if !r.a.field.Settings.HideCounts {
					reviewCaption(fmt.Sprint(len(group.rows)), 12, gray, s.Regular)
				}
			})
			count := ui.NewSignal(20)
			ui.DynamicOn(count.Get, func(n int) {
				for _, item := range group.rows[:min(n, len(group.rows))] {
					r.carryRow(item)
				}
				if n < len(group.rows) {
					writingButton("显示更多承接项", "chevron-down", "显示更多", "", func() { count.Set(n + 30) })
				}
			})
		})
	}
}

func (r *reviewSession) carryRow(item reviewFact) {
	pending, chosen := r.pendingCarry(item.id)
	ui.ButtonBase().Label("处理「"+item.title+"」").Style(settingsLineStyle(), s.Padding(10, 8), s.Gap(10)).
		OnClick(func() { r.inspectCarry(item.id) }).Children(func() {
		if chosen {
			writingIcon("check", 15, deep)
		} else {
			writingIcon(cmp.Or(kindIcons[item.kind], "history"), 15, gray)
		}
		detail := item.detail
		if chosen {
			detail = pending.label()
		}
		settingsLine(item.title, detail)
		writingIcon("chevron-right", 14, dim)
	})
}

func (r *reviewSession) carrySummary() {
	r.trayRevision.Get()
	if len(r.carry.pending) == 0 {
		return
	}
	writingRule(false)
	reviewCaption("本次承接决定", 18, ink, s.Semibold)
	for _, item := range r.carry.pending {
		if e := r.a.field.entry(item.EntryID); e != nil {
			r.carryRow(reviewEntry(e, item.At, item.label()))
		}
	}
}

func (r *reviewSession) carryHistory(id string) []CarryDecision {
	var out []CarryDecision
	for i := len(r.a.field.Carry) - 1; i >= 0; i-- {
		item := r.a.field.Carry[i]
		if item.EntryID == id || item.TaskID == id {
			out = append(out, item)
		}
	}
	return out
}

func carryWhen(raw string) string {
	at, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return strings.ReplaceAll(raw, "T", " ")
	}
	return at.Format("2006-01-02 15:04")
}
