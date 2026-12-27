package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// The editable collection lives outside Field. Its preview always runs
// through the same query evaluator used by the saved collection. Toggling
// a sample result adds an exception, never a copy of the underlying entry.
type collectionVersion struct {
	row        Collection
	home, week bool
}

func (c collectionVersion) clone() collectionVersion {
	v := c
	v.row.Query.Include = slices.Clone(c.row.Query.Include)
	v.row.Query.Exclude = slices.Clone(c.row.Query.Exclude)
	v.row.Query.Order = slices.Clone(c.row.Query.Order)
	return v
}
func (c collectionVersion) equal(other collectionVersion) bool {
	a, b := c.row, other.row
	x, y := a.Query, b.Query
	return c.home == other.home && c.week == other.week && a.ID == b.ID && a.Title == b.Title && a.Star == b.Star && a.Icon == b.Icon && a.Tone == b.Tone && a.Sort == b.Sort && a.Projection == b.Projection &&
		x.Kind == y.Kind && x.Group == y.Group && x.Scope == y.Scope && x.Expression == y.Expression && x.Match == y.Match &&
		slices.Equal(x.Include, y.Include) && slices.Equal(x.Exclude, y.Exclude) && slices.Equal(x.Order, y.Order)
}

type collectionCanvas struct {
	collectionGestures
	a                                  *state
	title, criteria, search            *ui.TextInputElement
	section, expression, librarySearch *ui.Signal[string]
	sectionBefore                      string
	picker                             *ui.Signal[string]
	page                               *ui.Signal[int]
	preview, tools                     *ui.ScrollState
	history                            []collectionVersion
	index                              int
	sourceName                         string
	origin                             string
}

func (a *state) startCollectionCanvas() {
	c := &collectionCanvas{
		collectionGestures: newCollectionGestures(),
		a:                  a, section: ui.NewSignal("rules"), expression: ui.NewSignal(a.draft.Query.Expression),
		librarySearch: ui.NewSignal(""), picker: ui.NewSignal(""), page: ui.NewSignal(0),
		preview: ui.NewScrollState(), tools: ui.NewScrollState(),
	}
	c.history = []collectionVersion{c.snapshot()}
	if a.edited != "" {
		c.sourceName = a.draft.Title
	}
	if a.draft.Query.Expression != "" {
		c.origin = "当前搜索"
	}
	if a.draft.Query.Kind == "manual" {
		c.section = ui.NewSignal("members")
	}
	a.collectionEdit = c
}
func (c *collectionCanvas) snapshot() collectionVersion {
	a := c.a
	v := collectionVersion{row: a.draft, home: a.draftHome, week: a.draftWeek}.clone()
	v.row.Title = a.input.Peek()
	v.row.Query.Match = a.body.Peek()
	v.row.Query.Expression = c.expression.Peek()
	return v
}
func (c *collectionCanvas) dirty() {
	a := c.a
	a.dirty = !c.snapshot().equal(c.history[0]) || c.origin == "快速新建" && a.input.Peek() != ""
	a.formError.Set("")
}
func (c *collectionCanvas) checkpoint() {
	v := c.snapshot()
	if v.equal(c.history[c.index]) {
		return
	}
	c.history = append(c.history[:c.index+1], v)
	if len(c.history) > 60 {
		// Retain the original for discard checks after trimming older steps.
		c.history = append(c.history[:1], c.history[2:]...)
	}
	c.index = len(c.history) - 1
}
func (c *collectionCanvas) change(fn func()) {
	c.checkpoint()
	fn()
	c.checkpoint()
	c.recompute()
}
func (c *collectionCanvas) recompute() {
	c.dirty()
	c.page.Set(0)
	c.preview.ScrollTo(0, 0)
	c.a.update()
}
func (c *collectionCanvas) travel(step int) {
	if c.title != nil && c.title.Composing() {
		return
	}
	current := c.snapshot()
	if !current.equal(c.history[c.index]) {
		c.checkpoint()
	}
	index := c.index + step
	if index < 0 || index >= len(c.history) {
		return
	}
	c.index = index
	a := c.a
	v := c.history[index].clone()
	a.draft, a.draftHome, a.draftWeek = v.row, v.home, v.week
	a.input.Set(v.row.Title)
	a.body.Set(v.row.Query.Match)
	c.expression.Set(v.row.Query.Expression)
	c.recompute()
}
func (c *collectionCanvas) chooseKind(kind string) {
	if kind == c.a.draft.Query.Kind {
		return
	}
	c.change(func() {
		a := c.a
		q := &a.draft.Query
		q.Kind = kind
		if kind != "track" {
			q.Group = ""
		}
		if kind == "manual" {
			q.Scope = ""
			q.Expression = ""
			a.body.Set("")
			c.expression.Set("")
		}
		a.draft.Icon = kindIcons[kind]
		a.draft.Tone = kindTones[kind]
	})
	c.picker.Set("")
	if kind == "manual" {
		c.openSection("members")
	}
}
func (c *collectionCanvas) openSection(section string) {
	c.inspect.Set("")
	c.highlight.Set("")
	c.section.Set(section)
	c.tools.ScrollTo(0, 0)
	c.picker.Set("")
	c.librarySearch.Set("")
	c.page.Set(0)
	c.preview.ScrollTo(0, 0)
}
func (c *collectionCanvas) rules() Query {
	q := c.a.draft.Query
	q.Match = strings.TrimSpace(c.a.body.Peek())
	q.Expression = strings.TrimSpace(c.expression.Peek())
	return q
}
func (c *collectionCanvas) issue() string {
	a := c.a
	title := strings.TrimSpace(a.input.Peek())
	if title != "" {
		if issue := a.collectionIssue(title, a.edited); issue != "" {
			return issue
		}
	}
	if err := a.field.validateQueryDraft(c.rules().Expression, title, a.edited); err != nil {
		return err.Error()
	}
	return ""
}
func (c *collectionCanvas) save() {
	if c.title != nil && c.title.Composing() || c.criteria != nil && c.criteria.Composing() || c.search != nil && c.search.Composing() {
		return
	}
	if title := strings.TrimSpace(c.a.input.Peek()); title == "" {
		if c.title != nil {
			c.title.Focus()
		}
		c.a.formError.Set("给集合写个名字。")
		return
	}
	if issue := c.issue(); issue != "" {
		if c.origin == "当前搜索" {
			c.tools.ScrollTo(0, 0)
		}
		c.a.formError.Set(issue)
		return
	}
	c.a.draft.Query = c.rules()
	c.a.saveCollection()
}
func (c *collectionCanvas) chooseMember(id string) {
	a := c.a
	q := &a.draft.Query
	e := a.field.entry(id)
	if e == nil || a.field.Bin[id] != "" {
		return
	}
	c.change(func() {
		switch {
		case slices.Contains(q.Include, id):
			q.Include = toggle(q.Include, id)
		case slices.Contains(q.Exclude, id):
			q.Exclude = toggle(q.Exclude, id)
		case a.field.accepts(c.rules(), *e, a.v.Week, a.today):
			q.Exclude = append(q.Exclude, id)
		default:
			q.Include = append(q.Include, id)
		}
	})
}
func (c *collectionCanvas) shiftMember(id string, delta int) {
	a := c.a
	list := a.field.run(c.rules(), a.draft.Sort, a.v.Week, a.today)
	i := slices.Index(list, id)
	if i < 0 || i+delta < 0 || i+delta >= len(list) {
		return
	}
	list[i], list[i+delta] = list[i+delta], list[i]
	c.change(func() { a.draft.Query.Order = list; a.draft.Sort = "默认顺序" })
}

func (c *collectionCanvas) addCurrentSelection() {
	ids := slices.Clone(c.a.work.picked)
	if len(ids) == 0 {
		ids = c.a.field.Tray
	}
	c.change(func() {
		q := &c.a.draft.Query
		for _, id := range ids {
			if c.a.field.entry(id) == nil || c.a.field.Bin[id] != "" {
				continue
			}
			q.Exclude = slices.DeleteFunc(q.Exclude, func(x string) bool { return x == id })
			if !slices.Contains(q.Include, id) {
				q.Include = append(q.Include, id)
			}
		}
	})
}

type collectionPreview struct {
	matches []string
	visible []string
	present map[string]bool
	issue   string
}

func (c *collectionCanvas) results() collectionPreview {
	a := c.a
	var p collectionPreview
	q := c.rules()
	p.issue = c.issue()
	if p.issue != "" {
		return p
	}
	p.matches = a.field.run(q, a.draft.Sort, a.v.Week, a.today)
	p.visible = p.matches
	p.present = make(map[string]bool, len(p.matches))
	for _, id := range p.matches {
		p.present[id] = true
	}
	if c.section.Peek() == "members" {
		p.visible = a.field.find(c.librarySearch.Peek())
	}
	return p
}
func (c *collectionCanvas) description() string {
	q := c.rules()
	if q.Kind == "manual" {
		return "只保留亲手选择的成员"
	}
	var text []string
	if q.Group != "" {
		text = append(text, groupNames[q.Group])
	}
	if q.Scope != "all" {
		text = append(text, scopeNames[q.Scope])
	}
	text = append(text, cmp.Or(names[q.Kind], "全部类型"))
	if q.Match != "" {
		text = append(text, "含「"+shortAgendaText(q.Match, 16)+"」")
	}
	if q.Expression != "" {
		text = append(text, "使用检索表达式")
	}
	return strings.Join(text, "  ·  ")
}
func (c *collectionCanvas) previewSubtitle(e *Entry) string {
	f := &c.a.field
	switch c.a.draft.Projection {
	case "进度":
		return cmp.Or(e.Progress, e.Next, firstThought(e.Note))
	case "动态":
		return cmp.Or(f.context(e.ID), firstThought(e.Note))
	case "摘要":
		return cmp.Or(firstThought(e.Note), e.Next)
	case "本周次数":
		return fmt.Sprintf("这周 %d 次活动", f.activityCount(e.ID, c.a.v.Week))
	}
	return ""
}

func (a *state) composeSelection() {
	ids := make([]string, 0, len(a.work.picked))
	seen := map[string]bool{}
	for _, id := range a.work.picked {
		if !seen[id] && a.field.entry(id) != nil && a.field.Bin[id] == "" {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	if len(ids) == 0 {
		a.collectionForm("")
		return
	}
	a.edited = ""
	a.draft = Collection{Icon: kindIcons["manual"], Tone: kindTones["manual"], Query: Query{Kind: "manual", Include: ids, Order: slices.Clone(ids)}, Projection: "摘要", Sort: "默认顺序"}
	a.draftHome, a.draftWeek = true, a.v.Page == "week"
	a.open("collection")
	c := a.collectionEdit
	c.origin = fmt.Sprintf("选中的 %d 条内容", len(ids))
	c.section.Set("display")
}
