package main

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// Query selects members. A forced exclusion wins if an imported set contains
// the same ID in both lists. Membership never copies the underlying entity.
type Query struct {
	Order                     []string `json:",omitempty"`
	Expression                string   `json:",omitempty"`
	Kind, Group, Scope, Match string
	Include, Exclude          []string
}

type Collection struct {
	ID, Title, Icon, Tone string
	Query                 Query
	Projection, Sort      string
	Star                  bool
}

// A view can override how it reads a collection, never the collection's query.
type Card struct {
	ID, Projection, Sort string
}

var projections = []string{"进度", "动态", "摘要", "本周次数", "简洁"}
var ordering = []string{"默认顺序", "最近优先", "名称顺序"}
var groups = []string{"study", "oss", "project"}
var groupNames = map[string]string{"study": "学习", "oss": "开源", "project": "个人项目", "": "全部"}
var kinds = []string{"track", "goal", "idea", "activity", "todo", "event"}
var types = []string{"", "track", "goal", "idea", "activity", "todo", "event", "manual"}
var scopeNames = map[string]string{"": "进行中", "all": "全部", "weekly": "所选周", "recent": "近七天", "review": "待回看"}
var kindIcons = map[string]string{"track": "route", "goal": "goal", "activity": "activity", "idea": "idea", "event": "calendar-days", "todo": "square-check", "manual": "folder", "": "folders"}
var kindTones = map[string]string{"track": "iris", "goal": "rose", "idea": "orange", "event": "sky", "todo": "blue", "activity": "mint", "manual": "iris", "": "iris"}

func (f *Field) defaults() {
	f.Collections = []Collection{
		{ID: "learn", Title: "学习主线", Icon: "graduation-cap", Tone: "iris", Query: Query{Kind: "track", Group: "study"}, Projection: "进度", Star: true},
		{ID: "recent", Title: "最近动态", Icon: "activity", Tone: "blue", Query: Query{Kind: "activity"}, Projection: "动态", Sort: "最近优先"},
		{ID: "community", Title: "开源与社区", Icon: "git-fork", Tone: "mint", Query: Query{Kind: "track", Group: "oss"}, Projection: "进度"},
		{ID: "goals", Title: "进行中的目标", Icon: "goal", Tone: "rose", Query: Query{Kind: "goal"}, Projection: "摘要"},
		{ID: "ideas", Title: "想法", Icon: "idea", Tone: "orange", Query: Query{Kind: "idea"}, Projection: "简洁", Sort: "最近优先", Star: true},
		{ID: "personal", Title: "项目与写作", Icon: "pen", Tone: "purple", Query: Query{Kind: "track", Group: "project"}, Projection: "摘要"},
		{ID: "check", Title: "待回看", Icon: "clock", Tone: "orange", Query: Query{Scope: "review"}, Projection: "摘要"},
		{ID: "todos", Title: "待办", Icon: "list-checks", Tone: "sky", Query: Query{Kind: "todo"}, Projection: "简洁"},
		{ID: "weeklog", Title: "本周动态", Icon: "activity", Tone: "blue", Query: Query{Kind: "activity", Scope: "weekly"}, Projection: "动态", Sort: "最近优先"},
		{ID: "events", Title: "本周日程", Icon: "calendar", Tone: "purple", Query: Query{Kind: "event", Scope: "weekly"}, Projection: "简洁"},
		{ID: "tracks", Title: "全部主线", Icon: "layers", Tone: "blue", Query: Query{Kind: "track", Scope: "all"}, Projection: "进度"},
	}
	f.Views = map[string][]Card{
		"field": {{ID: "learn"}, {ID: "recent"}, {ID: "community"}, {ID: "goals"}, {ID: "ideas"}, {ID: "personal"}},
		"week":  {{ID: "weeklog"}, {ID: "events"}, {ID: "learn", Projection: "本周次数"}, {ID: "community", Projection: "本周次数"}, {ID: "todos"}, {ID: "check"}},
	}
}

func (f *Field) collection(id string) *Collection {
	for i := range f.Collections {
		if f.Collections[i].ID == id {
			return &f.Collections[i]
		}
	}
	return nil
}
func (f *Field) card(view, id string) *Card {
	for i := range f.Views[view] {
		if f.Views[view][i].ID == id {
			return &f.Views[view][i]
		}
	}
	return nil
}
func (f *Field) setCard(view, id string, show bool) {
	if f.setPreferenceCard(view, id, show) {
		return
	}
	rows := f.Views[view]
	if show {
		if f.card(view, id) == nil {
			f.Views[view] = append(rows, Card{ID: id})
		}
		return
	}
	f.Views[view] = slices.DeleteFunc(rows, func(c Card) bool { return c.ID == id })
}
func (f *Field) stamp(e Entry) string {
	if e.Kind == "activity" || e.Kind == "event" {
		return e.At
	}
	if last := f.last(e.ID); last != "" {
		return last
	}
	return e.At
}
func within(at string, week time.Time) bool {
	return at >= day(monday(week)) && at < day(monday(week).AddDate(0, 0, 7))
}
func matches(q string, strs ...string) bool {
	haystack := strings.ToLower(strings.Join(strs, " "))
	for _, part := range strings.Fields(strings.ToLower(q)) {
		if !strings.Contains(haystack, part) {
			return false
		}
	}
	return true
}
func (e Entry) matches(q string) bool {
	group := ""
	if e.Group != "" {
		group = groupNames[e.Group]
	}
	return matches(q, e.Title, e.Note, e.Next, e.Progress, names[e.Kind], group)
}
func (f *Field) accepts(q Query, e Entry, week, today time.Time) bool {
	if f.Bin[e.ID] != "" || slices.Contains(q.Exclude, e.ID) {
		return false
	}
	if slices.Contains(q.Include, e.ID) {
		return true
	}
	if q.Expression != "" && !f.matchesExpression(q.Expression, e, week, today) {
		return false
	}
	if q.Kind != "" && e.Kind != q.Kind || q.Group != "" && q.Group != e.Group || !e.matches(q.Match) {
		return false
	}
	switch q.Scope {
	case "all":
		return true
	case "weekly":
		return within(e.At, week) && e.Status != "paused"
	case "recent":
		at := f.stamp(e)
		return at >= day(today.AddDate(0, 0, -6)) && at < day(today.AddDate(0, 0, 1)) && e.Status != "paused"
	case "review":
		return f.reason(e, today) != ""
	default:
		return e.Status == ""
	}
}
func (f *Field) run(q Query, order string, week, today time.Time) []string {
	runner := newQueryRun(f, week, today)
	ids := []string{}
	scores := map[string]string{}
	for _, e := range f.Board.Entries {
		if !runner.accepts(q, e) {
			continue
		}
		ids = append(ids, e.ID)
		switch order {
		case "最近优先":
			scores[e.ID] = f.stamp(e)
		case "名称顺序":
			scores[e.ID] = strings.ToLower(e.Title)
		}
	}
	if len(q.Order) > 0 && len(scores) == 0 {
		ranks := map[string]int{}
		for i, id := range q.Order {
			ranks[id] = i + 1
		}
		rank := func(id string) int {
			if i := ranks[id]; i > 0 {
				return i
			}
			return len(q.Order) + 1
		}
		slices.SortStableFunc(ids, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })
	}
	if len(scores) > 0 {
		slices.SortStableFunc(ids, func(a, b string) int {
			if order == "最近优先" {
				return cmp.Compare(scores[b], scores[a])
			}
			return cmp.Compare(scores[a], scores[b])
		})
	}
	return ids
}
func (f *Field) find(q string) []string {
	var ids []string
	for _, e := range f.Board.Entries {
		if f.Bin[e.ID] == "" && e.matches(q) {
			ids = append(ids, e.ID)
		}
	}
	score := func(e *Entry) int {
		if strings.EqualFold(e.Title, strings.TrimSpace(q)) {
			return 2
		}
		if matches(q, e.Title) {
			return 1
		}
		return 0
	}
	sort.SliceStable(ids, func(i, j int) bool {
		x, y := f.entry(ids[i]), f.entry(ids[j])
		if score(x) != score(y) {
			return score(x) > score(y)
		}
		return x.At > y.At
	})
	return ids
}

// Only explicit confirmed edges are evidence of activity. A node can belong
// to many collections or have several edges to the same activity.
func (f *Field) activities(id string) []string {
	out := []string{}
	for _, a := range f.adjacent(id) {
		if !a.Suggested && f.entry(a.ID).Kind == "activity" && !slices.Contains(out, a.ID) {
			out = append(out, a.ID)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return f.entry(out[i]).At > f.entry(out[j]).At })
	return out
}
func (f *Field) activityCount(id string, t time.Time) int {
	n := 0
	for _, other := range f.activities(id) {
		if within(f.entry(other).At, t) {
			n++
		}
	}
	return n
}
func (f *Field) context(id string) string {
	// The feed labels the work with its tracks. The Inspector has all the links.
	var tracks, others []string
	for _, a := range f.adjacent(id) {
		if a.Suggested {
			continue
		}
		e := f.entry(a.ID)
		if e.Kind == "track" && !slices.Contains(tracks, e.Title) {
			tracks = append(tracks, e.Title)
		}
		if e.Kind != "activity" && !slices.Contains(others, e.Title) {
			others = append(others, e.Title)
		}
	}
	if len(tracks) == 0 {
		tracks = others
	}
	return strings.Join(tracks[:min(2, len(tracks))], "  ·  ")
}
func relative(date string, today time.Time) string {
	if date == "" {
		return "暂无记录"
	}
	t := parseDay(date)
	switch n := daysBetween(t, today); {
	case n == 0:
		return "今天"
	case n == 1:
		return "昨天"
	case n == -1:
		return "明天"
	case n > 1 && n < 31:
		return fmt.Sprintf("%d 天前", n)
	default:
		return t.Format("1/2")
	}
}

type block struct {
	ID, Title, Icon, Tone, Projection string
	IDs                               []string
	// Virtual collections are built from the current selection or search.
	Special string
	Full    bool
}

func (a *state) materialize(ref Card) block {
	c := a.field.collection(ref.ID)
	if c == nil {
		return block{}
	}
	return block{ID: c.ID, Title: c.Title, Icon: c.Icon, Tone: c.Tone, Projection: cmp.Or(ref.Projection, c.Projection, "简洁"), IDs: a.field.run(c.Query, cmp.Or(ref.Sort, c.Sort), a.v.Week, a.today)}
}

func (a *state) relations(id string, focus bool) []block {
	f := &a.field
	by := map[string][]string{}
	var labels []string
	add := func(k, id string) {
		if by[k] == nil {
			labels = append(labels, k)
		}
		if !slices.Contains(by[k], id) {
			by[k] = append(by[k], id)
		}
	}
	for _, adj := range f.adjacent(id) {
		e := f.entry(adj.ID)
		if adj.Suggested {
			add("待确认", e.ID)
			continue
		}
		if e.Kind == "activity" {
			continue
		}
		k := adj.Label
		if k == "关联" {
			k = "相关" + names[e.Kind]
		}
		if k == "推进" && e.Kind == "goal" {
			k = "目标"
		}
		add(k, e.ID)
	}
	if ids := f.activities(id); len(ids) > 0 {
		labels = append(labels, "活动流")
		by["活动流"] = ids
	}
	if len(labels) == 0 {
		return nil
	}
	pref := func(label string) int {
		if label == "待确认" {
			return 6
		}
		if label == "活动流" {
			if focus {
				return 4
			}
			return 0
		}
		if label == "包含" || label == "目标" {
			return 1
		}
		return 2
	}
	slices.SortStableFunc(labels, func(x, y string) int { return cmp.Compare(pref(x), pref(y)) })
	var bs []block
	for _, label := range labels {
		ids := by[label]
		kind := f.entry(ids[0]).Kind
		p := "简洁"
		if label == "活动流" {
			p = "动态"
		}
		bs = append(bs, block{ID: "rel-" + label, Title: label, IDs: ids, Icon: kindIcons[kind], Tone: kindTones[kind], Projection: p, Special: "relation", Full: true})
	}
	return bs
}

func (a *state) blocks() []block {
	f, v := &a.field, a.v
	var out []block
	push := func(ref Card) {
		if c := a.materialize(ref); c.ID != "" {
			out = append(out, c)
		}
	}
	switch v.Page {
	case "day":
		return []block{{ID: "@day", Title: v.Day, Icon: "calendar", Tone: "iris", IDs: a.activityOn(v.ID, v.Day), Special: "results", Projection: "动态", Full: true}}
	case "field", "week":
		if v.Page == "week" && a.period().unit != "week" {
			return a.longPeriod(a.period())
		}
		if v.Page == "week" {
			out = append(out, block{ID: "@journal", Special: "journal"})
		}
		for _, ref := range f.Views[v.Page] {
			push(ref)
		}
	case "shelf", "stars":
		for _, c := range f.Collections {
			if v.Page == "shelf" || c.Star {
				push(Card{ID: c.ID})
			}
		}
	case "collection":
		ref := Card{ID: v.ID}
		if placed := f.card(v.FromView, v.ID); placed != nil {
			ref = *placed
		}
		b := a.materialize(ref)
		if b.ID != "" {
			b.Full = true
			out = append(out, b)
		}
	case "search":
		return a.queryBlocks()
	case "entity":
		if !a.listed() {
			a.work.graph = buildTrailGraph(f)
			return nil
		}
		return a.relations(v.ID, false)
	case "focus":
		relations := a.relations(v.ID, true)
		center := block{ID: "@center", Special: "center"}
		res := append([]block{center}, relations...)
		var pinned []string
		for _, id := range a.pins {
			if id != v.ID {
				pinned = append(pinned, id)
			}
		}
		if len(pinned) > 0 {
			res = append(res, block{ID: "@pins", Title: "固定对照", Tone: "iris", Icon: "pin", Projection: "摘要", IDs: pinned, Full: true, Special: "compare"})
		}
		return res
	case "trash":
		ids := []string{}
		for _, e := range f.Board.Entries {
			if f.Bin[e.ID] != "" {
				ids = append(ids, e.ID)
			}
		}
		out = append(out, block{ID: "@trash", Title: "可恢复的条目", Icon: "archive", Tone: "gray", IDs: ids, Projection: "简洁", Special: "trash", Full: true})
	case "tray":
		out = append(out, block{ID: "@tray", Title: "暂存", Icon: "tray", Tone: "iris", IDs: slices.Clone(f.Tray), Projection: "摘要", Special: "tray", Full: true})
	}
	return out
}
