package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// A direction remains an ordinary goal or track. The weekly selection,
// evidence and parent relationships answer three different questions.
func directionKind(k string) bool { return k == "goal" || k == "track" }
func directionRecord(f *Field, id string) *Entry {
	if f.Bin[id] != "" {
		return nil
	}
	e := f.entry(id)
	if e == nil || !directionKind(e.Kind) {
		return nil
	}
	return e
}

type directionPart struct {
	start, end time.Time
	label      string
}

func directionParts(p period) []directionPart {
	var parts []directionPart
	for date := p.start; date.Before(p.end); {
		next := date.AddDate(0, 0, 1)
		label := date.Format("2")
		switch p.unit {
		case "month":
			next = monday(date).AddDate(0, 0, 7)
			if next.After(p.end) {
				next = p.end
			}
			label = date.Format("2")
			if date.AddDate(0, 0, 1).Before(next) {
				label += "–" + next.AddDate(0, 0, -1).Format("2")
			}
		case "year":
			next = date.AddDate(0, 1, 0)
			label = date.Format("1")
		}
		parts = append(parts, directionPart{date, next, label})
		date = next
	}
	return parts
}
func (p directionPart) contains(date string) bool { return date >= day(p.start) && date < day(p.end) }

// One record can be both directly linked to a goal and visible through a
// supporting track. Preserve every path but count the record only once.
type directionTrace struct {
	entry  *Entry
	direct []string
	via    []string
}

func (t directionTrace) route(f *Field) string {
	names := slices.Clone(t.direct)
	for _, id := range t.via {
		if e := directionRecord(f, id); e != nil {
			names = append(names, "经 "+e.Title)
		}
	}
	return strings.Join(names, "  ·  ")
}

type directionPeer struct {
	entry *Entry
	link  Link
	label string
	// slot is the exact edge in the immutable source used by this view.
	slot int
}

type directionCard struct {
	entry             *Entry
	peers             []directionPeer
	supports          []string // confirmed incoming track → goal edges
	pending           int
	history           []directionTrace
	ideas             []directionTrace
	activity          []directionTrace
	direct, inherited int
	counts            []int
	weeks             []string
	rank              int
	reminder          string
	reviewAt          string
	search            string
}

func (c *directionCard) last() string {
	if len(c.history) == 0 {
		return ""
	}
	return c.history[0].entry.At
}
func (c *directionCard) description() string {
	e := c.entry
	status := map[string]string{"paused": "已暂停", "done": "已完成"}[e.Status]
	if status != "" {
		return status
	}
	if c.reminder != "" {
		return c.reminder
	}
	return cmp.Or(e.Next, e.Progress, firstThought(e.Note), names[e.Kind])
}
func (c *directionCard) selected() bool { return c.rank > 0 }
func (c *directionCard) active() bool   { return c.entry.Status == "" }
func (c *directionCard) match(scope, kind, query string) bool {
	if kind != "" && kind != c.entry.Kind {
		return false
	}
	switch scope {
	case "working":
		if !c.active() {
			return false
		}
	case "chosen":
		if !c.selected() {
			return false
		}
	case "review":
		if c.reminder == "" {
			return false
		}
	case "quiet":
		if !c.active() || len(c.activity) != 0 {
			return false
		}
	case "paused", "done":
		if c.entry.Status != scope {
			return false
		}
	}
	return matches(query, c.search)
}

type directionIndex struct {
	field         *Field
	span          period
	parts         []directionPart
	byID          map[string]*directionCard
	order         []string
	activityCount int
	selected      int
}

func buildDirections(f *Field, p period, today time.Time) *directionIndex {
	index := &directionIndex{field: f, span: p, parts: directionParts(p), byID: map[string]*directionCard{}}
	for i := range f.Board.Entries {
		e := &f.Board.Entries[i]
		if !directionKind(e.Kind) || f.Bin[e.ID] != "" {
			continue
		}
		index.byID[e.ID] = &directionCard{entry: e, counts: make([]int, len(index.parts))}
		index.order = append(index.order, e.ID)
	}
	// Calendar weeks crossing the month or year boundary are included once.
	for week := monday(p.start); week.Before(p.end); week = week.AddDate(0, 0, 7) {
		key := weekKey(week)
		for _, id := range f.Directions[key] {
			if c := index.byID[id]; c != nil {
				if !slices.Contains(c.weeks, key) {
					c.weeks = append(c.weeks, key)
				}
				if c.rank == 0 {
					index.selected++
					c.rank = index.selected
				}
			}
		}
	}
	progress := map[string]string{}
	for i, link := range f.Board.Links {
		if f.Bin[link.From] != "" || f.Bin[link.To] != "" {
			continue
		}
		a, b := f.entry(link.From), f.entry(link.To)
		if a == nil || b == nil {
			continue
		}
		add := func(id string, e *Entry, label string) {
			c := index.byID[id]
			if c == nil {
				return
			}
			if link.Proposed {
				c.pending++
				return
			}
			c.peers = append(c.peers, directionPeer{e, link, label, i})
		}
		add(link.From, b, verbs[link.Rel][0])
		add(link.To, a, verbs[link.Rel][1])
		if link.Proposed {
			continue
		}
		if link.Rel == "progress" && a.Kind == "activity" && a.Status != "paused" {
			progress[b.ID] = max(progress[b.ID], a.At)
		}
		if (link.Rel == "supports" || link.Rel == "progress") && a.Kind == "track" && b.Kind == "goal" {
			goal := index.byID[b.ID]
			if goal != nil && !slices.Contains(goal.supports, a.ID) {
				goal.supports = append(goal.supports, a.ID)
			}
		}
	}
	unique := map[string]bool{}
	carry := f.carryReminders()
	for _, id := range index.order {
		c := index.byID[id]
		c.reviewAt = f.nextReview(*c.entry, progress)
		if at := carry[id]; at != "" && (c.reviewAt == "" || at < c.reviewAt) {
			c.reviewAt = at
		}
		if c.active() {
			if due, _ := calendarStamp(c.entry.Due); due != "" && due <= day(today.AddDate(0, 0, 3)) {
				c.reminder = reviewDate(due) + " 截止"
			}
			if at, _ := calendarStamp(c.reviewAt); at != "" && at <= day(today) {
				if c.reminder != "" {
					c.reminder += "  ·  "
				}
				c.reminder += reviewDate(at) + " 回看"
			}
		}
		index.trace(c, unique)
	}
	index.activityCount = len(unique)
	return index
}

func (d *directionIndex) trace(c *directionCard, unique map[string]bool) {
	var ordered []*directionTrace
	records := map[string]*directionTrace{}
	add := func(edge directionPeer, via string) {
		e := edge.entry
		if e.Kind != "activity" && e.Kind != "idea" || e.Kind == "activity" && e.Status == "paused" {
			return
		}
		// Inheriting a note from a track is useful context. An activity
		// only counts via a track if it explicitly progressed that track.
		if via != "" && e.Kind == "activity" && (edge.link.Rel != "progress" || edge.link.From != e.ID) {
			return
		}
		item := records[e.ID]
		if item == nil {
			item = &directionTrace{entry: e}
			records[e.ID] = item
			ordered = append(ordered, item)
		}
		if via == "" {
			label := edge.label
			if edge.link.Rel == "progress" && edge.link.From == e.ID {
				label = "直接推进"
			}
			if !slices.Contains(item.direct, label) {
				item.direct = append(item.direct, label)
			}
		} else if !slices.Contains(item.via, via) {
			item.via = append(item.via, via)
		}
	}
	e := c.entry
	words := []string{e.ID, e.Title, e.Note, e.Progress, e.Next, names[e.Kind], groupNames[e.Group]}
	for _, edge := range c.peers {
		add(edge, "")
		if directionKind(edge.entry.Kind) {
			words = append(words, edge.entry.Title)
		}
	}
	for _, id := range c.supports {
		if track := d.byID[id]; track != nil {
			for _, edge := range track.peers {
				add(edge, id)
			}
		}
	}
	c.search = strings.ToLower(strings.Join(words, " "))
	slices.SortStableFunc(ordered, func(a, b *directionTrace) int { return cmp.Compare(b.entry.At, a.entry.At) })
	for _, item := range ordered {
		if item.entry.Kind == "idea" {
			c.ideas = append(c.ideas, *item)
			continue
		}
		c.history = append(c.history, *item)
		if !d.span.contains(item.entry.At) {
			continue
		}
		c.activity = append(c.activity, *item)
		unique[item.entry.ID] = true
		if len(item.direct) > 0 {
			c.direct++
		} else {
			c.inherited++
		}
		for i, part := range d.parts {
			if part.contains(item.entry.At) {
				c.counts[i]++
				break
			}
		}
	}
}

func (d *directionIndex) filtered(scope, kind, filter, order string) []string {
	var ids []string
	for _, id := range d.order {
		if d.byID[id].match(scope, kind, filter) {
			ids = append(ids, id)
		}
	}
	slices.SortStableFunc(ids, func(a, b string) int {
		left, right := d.byID[a], d.byID[b]
		if order == "recent" {
			return cmp.Compare(right.last(), left.last())
		}
		if order == "title" {
			return cmp.Compare(left.entry.Title, right.entry.Title)
		}
		if order == "quiet" {
			return cmp.Compare(left.last(), right.last())
		}
		if left.selected() != right.selected() {
			if left.selected() {
				return -1
			}
			return 1
		}
		return cmp.Compare(left.rank, right.rank)
	})
	return ids
}

type directionJournal struct {
	week     time.Time
	journal  Journal
	selected bool
	activity int
}

func (d *directionIndex) journals(c *directionCard) []directionJournal {
	counts := map[string]int{}
	for _, a := range c.activity {
		counts[weekKey(parseDay(a.entry.At))]++
	}
	var list []directionJournal
	for date := monday(d.span.start); date.Before(d.span.end); date = date.AddDate(0, 0, 7) {
		key := weekKey(date)
		record := d.field.Board.Periods[key]
		chosen := slices.Contains(c.weeks, key)
		if chosen || counts[key] > 0 || d.span.unit == "week" {
			list = append(list, directionJournal{date, record, chosen, counts[key]})
		}
	}
	slices.Reverse(list)
	return list
}

func directionWindow(p period) string {
	if p.unit != "week" {
		return p.label()
	}
	year, n := p.start.ISOWeek()
	return fmt.Sprintf("%d · W%02d    %s", year, n, weekRange(p.start))
}
