package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

type reviewSource int

const (
	reviewActivity reviewSource = iota
	reviewQuiet
	reviewCarry
	reviewUpcoming
	reviewTray
)

type reviewFact struct {
	id, kind, title, note, next string
	stamp, detail               string
}

type reviewGroup struct {
	title, icon string
	rows        []reviewFact
}

type reviewMaterial struct {
	week, next period
	sources    [reviewTray][]reviewGroup
	days       [7]int
	activities int
}

func reviewEntry(e *Entry, stamp, detail string) reviewFact {
	return reviewFact{e.ID, e.Kind, e.Title, e.Note, e.Next, stamp, detail}
}
func (m *reviewMaterial) add(kind reviewSource, title, icon string, rows []reviewFact) {
	if len(rows) > 0 {
		m.sources[kind] = append(m.sources[kind], reviewGroup{title, icon, rows})
	}
}

func (m *reviewMaterial) addJournal(title, text string) {
	var rows []reviewFact
	for _, line := range strings.Split(text, "\n") {
		if content := strings.TrimSpace(line); content != "" {
			rows = append(rows, reviewFact{kind: "week", title: content})
		}
	}
	m.add(reviewCarry, title, "book-open", rows)
}

func reviewDate(date string) string {
	if date == "" {
		return ""
	}
	return parseDay(date).Format("01.02")
}

func (m *reviewMaterial) upcoming(e *Entry, reminder, carry string) (reviewFact, bool) {
	var when string
	var details []string
	put := func(at, why string) {
		civil, clock := calendarStamp(at)
		if civil == "" || !m.next.contains(civil) {
			return
		}
		if when == "" || at < when {
			when = at
		}
		date := reviewDate(at)
		if e.Kind == "event" && clock != "" && at == e.At {
			date += " " + clock
		}
		details = append(details, date+" "+why)
	}
	if e.Kind == "event" {
		put(e.At, "日程")
	}
	put(e.Due, "截止")
	put(reminder, "回看")
	if carry != reminder {
		put(carry, "承接回看")
	}
	return reviewEntry(e, when, strings.Join(details, "  ·  ")), when != ""
}

// Index the selected week's direct activity links once. A record can appear
// under several lines of work, but its day and the week each count it once.
func collectReview(f *Field, anchor, today time.Time) reviewMaterial {
	week := span("week", anchor)
	out := reviewMaterial{week: week, next: span("week", week.end)}
	lastDay := day(week.end.AddDate(0, 0, -1))
	cutoff := min(day(today), lastDay)
	index := newQueryRun(f, week.start, today)
	bySubject := map[string][]reviewFact{}
	progress := map[string]string{}
	var unlinked []reviewFact
	for i := range f.Board.Entries {
		e := &f.Board.Entries[i]
		if e.Kind != "activity" || f.Bin[e.ID] != "" || e.Status == "paused" || parseDay(e.At).IsZero() {
			continue
		}
		inWeek := week.contains(e.At)
		confirmed := map[string]bool{}
		for _, link := range index.links(e.ID) {
			if link.proposed {
				continue
			}
			if link.source && link.relation == "progress" && e.At < day(week.end) {
				progress[link.other] = max(progress[link.other], e.At)
			}
			if !inWeek || confirmed[link.other] {
				continue
			}
			subject := f.entry(link.other)
			if subject == nil || subject.Kind != "track" && subject.Kind != "goal" {
				continue
			}
			confirmed[subject.ID] = true
			bySubject[subject.ID] = append(bySubject[subject.ID], reviewEntry(e, e.At, reviewDate(e.At)))
		}
		if inWeek {
			out.activities++
			out.days[daysBetween(week.start, parseDay(e.At))]++
			if len(confirmed) == 0 {
				unlinked = append(unlinked, reviewEntry(e, e.At, reviewDate(e.At)))
			}
		}
	}
	var reminders, quiet, open, earlier, nextSteps, agenda []reviewFact
	carry := f.carryReminders()
	newest := func(a, b reviewFact) int { return cmp.Compare(b.stamp, a.stamp) }
	for i := range f.Board.Entries {
		e := &f.Board.Entries[i]
		if f.Bin[e.ID] != "" {
			continue
		}
		rows := bySubject[e.ID]
		if len(rows) > 0 {
			slices.SortStableFunc(rows, newest)
			out.add(reviewActivity, e.Title, kindIcons[e.Kind], rows)
		}
		if (e.Status != "" || e.Kind == "activity") && carry[e.ID] == "" {
			continue
		}
		reminder := f.nextReview(*e, progress)
		if item, ok := out.upcoming(e, reminder, carry[e.ID]); ok {
			agenda = append(agenda, item)
		}
		if e.At >= day(week.end) {
			continue
		}
		subject := e.Kind == "track" || e.Kind == "goal"
		var dates []string
		if target := carry[e.ID]; target != "" && target != reminder && target <= cutoff {
			dates = append(dates, reviewDate(target)+" 承接回看")
		}
		if reminder != "" && reminder <= cutoff {
			dates = append(dates, reviewDate(reminder)+" 回看")
		}
		if e.Due != "" && e.Due <= cutoff {
			dates = append(dates, reviewDate(e.Due)+" 截止")
		}
		if len(dates) > 0 {
			reminders = append(reminders, reviewEntry(e, cmp.Or(reminder, e.Due, carry[e.ID]), strings.Join(dates, "  ·  ")))
		} else if subject && len(rows) == 0 {
			quiet = append(quiet, reviewEntry(e, e.At, names[e.Kind]))
		}
		if (e.Kind == "todo" || e.Kind == "goal") && e.Due <= lastDay {
			row := reviewEntry(e, e.At, names[e.Kind]+"  ·  "+reviewDate(e.At)+" 创建")
			if e.At < day(week.start) {
				earlier = append(earlier, row)
			} else {
				open = append(open, row)
			}
		}
		if subject && e.Next != "" {
			nextSteps = append(nextSteps, reviewEntry(e, e.At, e.Next))
		}
	}
	slices.SortStableFunc(out.sources[reviewActivity], func(a, b reviewGroup) int { return newest(a.rows[0], b.rows[0]) })
	slices.SortStableFunc(unlinked, newest)
	out.add(reviewActivity, "其他活动", "activity", unlinked)
	ascending := func(a, b reviewFact) int { return cmp.Compare(a.stamp, b.stamp) }
	slices.SortStableFunc(reminders, ascending)
	out.add(reviewQuiet, "回看或截止日期已到", "clock", reminders)
	out.add(reviewQuiet, "本周没有关联活动", "circle-dashed", quiet)
	previous := f.Board.Periods[weekKey(week.start.AddDate(0, 0, -7))]
	out.addJournal("本周原定展望", f.Board.Periods[week.key()].Outlook)
	out.add(reviewCarry, "上周及更早仍未完成", "history", earlier)
	out.addJournal("上周周报", previous.Reflection)
	out.addJournal("上周展望", previous.Outlook)
	out.add(reviewCarry, "本周新增，仍在进行", "circle", open)
	out.add(reviewCarry, "已写下的下一步", "arrow-right", nextSteps)
	slices.SortStableFunc(agenda, ascending)
	out.add(reviewUpcoming, "下周的日程、截止与回看", "calendar-days", agenda)
	return out
}

func (m *reviewMaterial) groups(source reviewSource, f *Field, tray []string) []reviewGroup {
	if source != reviewTray {
		return m.sources[source]
	}
	var rows []reviewFact
	for _, id := range tray {
		if e := f.entry(id); e != nil && f.Bin[id] == "" {
			rows = append(rows, reviewEntry(e, e.At, names[e.Kind]))
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return []reviewGroup{{"暂存的条目", "tray", rows}}
}

func (m *reviewMaterial) visible(source reviewSource, f *Field, tray []string, filter string, dayIndex int) []reviewGroup {
	groups := m.groups(source, f, tray)
	if filter == "" && dayIndex < 0 {
		return groups
	}
	var result []reviewGroup
	for _, group := range groups {
		var rows []reviewFact
		for _, row := range group.rows {
			if source == reviewActivity && dayIndex >= 0 && !strings.HasPrefix(row.stamp, day(m.week.start.AddDate(0, 0, dayIndex))) {
				continue
			}
			if matches(filter, group.title, row.title, row.note, row.detail, row.next) {
				rows = append(rows, row)
			}
		}
		if len(rows) > 0 {
			result = append(result, reviewGroup{group.title, group.icon, rows})
		}
	}
	return result
}

func (m *reviewMaterial) dayLabel(i int) string {
	return fmt.Sprintf("周%c · %s", []rune("一二三四五六日")[i], m.week.start.AddDate(0, 0, i).Format("1 月 2 日"))
}
