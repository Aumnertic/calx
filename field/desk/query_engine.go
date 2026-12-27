package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// A run shares indexes, date boundaries and collection membership across
// requests for result rows and predictive counts. No index outlives a search.
type queryRun struct {
	f           *Field
	today, week time.Time
	calendar    map[string]queryInterval
	edges       map[string][]queryEdge
	membership  map[queryObject]bool
	evaluating  map[queryObject]bool
	invalid     bool
}
type queryObject struct{ collection, entry string }
type queryEdge struct {
	other, relation  string
	source, proposed bool
}
type queryResult struct {
	id         string
	collection bool
	score      int
}

func newQueryRun(f *Field, week, today time.Time) *queryRun {
	return &queryRun{f: f, today: today, week: week}
}
func (r *queryRun) links(id string) []queryEdge {
	if r.edges == nil {
		r.edges = map[string][]queryEdge{}
		for _, edge := range r.f.Board.Links {
			if r.f.Bin[edge.From] != "" || r.f.Bin[edge.To] != "" {
				continue
			}
			r.edges[edge.From] = append(r.edges[edge.From], queryEdge{edge.To, edge.Rel, true, edge.Proposed})
			r.edges[edge.To] = append(r.edges[edge.To], queryEdge{edge.From, edge.Rel, false, edge.Proposed})
		}
	}
	return r.edges[id]
}
func (r *queryRun) activityDate(e Entry) string {
	if e.Kind == "activity" || e.Kind == "event" {
		return e.At
	}
	latest := ""
	for _, edge := range r.links(e.ID) {
		if edge.proposed || edge.source || edge.relation != "progress" {
			continue
		}
		if item := r.f.entry(edge.other); item != nil && item.Kind == "activity" {
			latest = max(latest, item.At)
		}
	}
	return cmp.Or(latest, e.At)
}
func (r *queryRun) activityCount(id string) int {
	var seen []string
	for _, edge := range r.links(id) {
		if edge.proposed {
			continue
		}
		if item := r.f.entry(edge.other); item != nil && item.Kind == "activity" && !slices.Contains(seen, item.ID) {
			seen = append(seen, item.ID)
		}
	}
	return len(seen)
}
func (r *queryRun) dateOK(value, input string) bool {
	if input == "" {
		return false
	}
	if r.calendar == nil {
		r.calendar = make(map[string]queryInterval)
	}
	d, ok := r.calendar[value]
	if !ok {
		d, ok = queryIntervalFor(value, r.today, r.week)
		if !ok {
			return false
		}
		r.calendar[value] = d
	}
	return d.accepts(parseDay(input))
}
func queryTags(e Entry) []string {
	// Match actual hashtags, not "# Heading", code fragments in URLs or C#.
	var tags []string
	for _, s := range []string{e.Title, e.Note, e.Next} {
		active := false
		var name strings.Builder
		finish := func() {
			if name.Len() > 0 {
				k := queryNorm(name.String())
				if !slices.Contains(tags, k) {
					tags = append(tags, k)
				}
			}
			active = false
			name.Reset()
		}
		before := rune(' ')
		for _, ch := range s {
			if active {
				if unicode.IsLetter(ch) || unicode.IsNumber(ch) || unicode.IsMark(ch) || ch == '_' || name.Len() > 0 && (ch == '-' || ch == '/') {
					name.WriteRune(ch)
				} else {
					finish()
				}
			} else if (ch == '#' || ch == '＃') && (unicode.IsSpace(before) || strings.ContainsRune("（([【/、,，;；", before)) {
				active = true
			}
			before = ch
		}
		finish()
	}
	return tags
}
func querySearchTerms(word string) []string {
	return strings.FieldsFunc(word, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) && r != '_'
	})
}
func querySpellingMatch(a, b string) bool {
	if a == b {
		return true
	}
	// A spelling correction is cheap for short names. Long free text is never
	// expanded, and a single-character typo cannot select an arbitrary name.
	if utf8.RuneCountInString(a) < 3 || utf8.RuneCountInString(a) > 64 || utf8.RuneCountInString(b) > 65 {
		return false
	}
	x, y := []rune(a), []rune(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	if len(y)-len(x) > 1 {
		return false
	}
	i := 0
	for i < len(x) && x[i] == y[i] {
		i++
	}
	if len(x) < len(y) {
		return slices.Equal(x[i:], y[i+1:])
	}
	if i == len(x) {
		return true
	}
	if slices.Equal(x[i+1:], y[i+1:]) {
		return true
	}
	return i+1 < len(y) && x[i] == y[i+1] && x[i+1] == y[i] && slices.Equal(x[i+2:], y[i+2:])
}
func queryWordScore(n *queryNode, text string) int {
	v := queryNorm(text)
	if v == n.term {
		return 16
	}
	if !n.exact && strings.Contains(v, n.term) {
		if strings.HasPrefix(v, n.term) {
			return 9
		}
		return 6
	}
	if n.exact || n.approx {
		for _, word := range querySearchTerms(v) {
			if word == n.term {
				return 6
			}
			if n.approx && querySpellingMatch(n.term, word) {
				return 3
			}
		}
	}
	return 0
}
func queryNameMatches(v, id, title string) bool {
	if strings.HasPrefix(v, "@") {
		return strings.TrimPrefix(v, "@") == queryNorm(id)
	}
	return v == queryNorm(title) || v == queryNorm(id)
}
func queryTarget(f *Field, v string) *Collection {
	for i := range f.Collections {
		c := &f.Collections[i]
		if queryNameMatches(v, c.ID, c.Title) {
			return c
		}
	}
	return nil
}

// A saved query may reference another collection. Authoring catches cycles,
// but an imported snapshot may contain them too. Reject the whole branch even
// through negation. A false intermediate result alone would invert to true.
func (r *queryRun) member(v string, e Entry) bool {
	c := queryTarget(r.f, v)
	if c == nil {
		return false
	}
	obj := queryObject{c.ID, e.ID}
	if match, ok := r.membership[obj]; ok {
		return match
	}
	if r.evaluating[obj] || len(r.evaluating) > 48 {
		r.invalid = true
		return false
	}
	if r.membership == nil {
		r.membership = map[queryObject]bool{}
		r.evaluating = map[queryObject]bool{}
	}
	r.evaluating[obj] = true
	defer delete(r.evaluating, obj)
	q := c.Query
	expr := q.Expression
	q.Expression = ""
	ok := r.f.accepts(q, e, r.week, r.today)
	if ok && expr != "" && !slices.Contains(q.Include, e.ID) {
		syntax := queryParse(expr)
		if syntax.problem != "" {
			r.invalid = true
			return false
		}
		ok, _ = r.test(syntax.root, e)
	}
	if !r.invalid {
		r.membership[obj] = ok
	}
	return ok && !r.invalid
}

func (r *queryRun) check(rule queryRule, e Entry) bool {
	v := rule.value
	switch rule.key {
	case "type":
		return v == e.Kind
	case "group":
		return v == queryNorm(e.Group)
	case "title":
		return strings.Contains(queryNorm(e.Title), v)
	case "note":
		return strings.Contains(queryNorm(e.Note), v)
	case "tag":
		return slices.Contains(queryTags(e), v)
	case "source":
		return v == queryNorm(cmp.Or(e.Source, "我"))
	case "updated":
		return r.dateOK(v, r.activityDate(e))
	case "created":
		return r.dateOK(v, e.At)
	case "due":
		return r.dateOK(v, e.Due)
	case "review":
		return r.dateOK(v, e.Review)
	case "count":
		ok, _ := queryNumberMatch(v, r.activityCount(e.ID))
		return ok
	case "status":
		switch v {
		case "active":
			return e.Status == ""
		case "overdue":
			return e.Status == "" && e.Due != "" && e.Due < day(r.today)
		case "review":
			return r.f.reason(e, r.today) != ""
		default:
			return e.Status == v
		}
	case "in":
		return r.member(v, e)
	case "has":
		switch v {
		case "note":
			return strings.TrimSpace(e.Note) != ""
		case "next":
			return strings.TrimSpace(e.Next) != ""
		case "tag":
			return len(queryTags(e)) > 0
		case "due":
			return e.Due != ""
		case "review":
			return e.Review != "" || e.ReviewEvery > 0
		case "tray":
			return slices.Contains(r.f.Tray, e.ID)
		case "pin":
			return slices.Contains(r.f.Board.Pins, e.ID)
		case "proposal":
			return slices.ContainsFunc(r.links(e.ID), func(edge queryEdge) bool { return edge.proposed })
		case "link":
			return slices.ContainsFunc(r.links(e.ID), func(edge queryEdge) bool { return !edge.proposed })
		case "activity":
			return r.activityCount(e.ID) > 0
		case "url":
			return strings.Contains(strings.ToLower(e.Title+" "+e.Note+" "+e.Ref), "://")
		}
	default:
		if !queryReference(rule.key) {
			return false
		}
		for _, edge := range r.links(e.ID) {
			if !edge.queryVisible(rule.key) {
				continue
			}
			other := r.f.entry(edge.other)
			if other != nil && queryNameMatches(v, other.ID, other.Title) {
				return true
			}
		}
	}
	return false
}
func (r *queryRun) test(n *queryNode, e Entry) (bool, int) {
	if n == nil {
		return false, 0
	}
	switch n.op {
	case '*':
		return true, 0
	case '-':
		ok, _ := r.test(n.nodes[0], e)
		return !ok, 0
	case '&', '|':
		best := 0
		found := false
		for _, child := range n.nodes {
			ok, rank := r.test(child, e)
			if n.op == '&' {
				if !ok {
					return false, 0
				}
				best += rank
			} else if ok {
				found = true
				best = max(best, rank)
			}
		}
		return n.op == '&' || found, best
	case 't':
		if score := queryWordScore(n, e.Title); score > 0 {
			return true, score * 8
		}
		if score := queryWordScore(n, e.Next+" "+e.Progress); score > 0 {
			return true, score * 2
		}
		if score := queryWordScore(n, e.Note); score > 0 {
			return true, score
		}
		return queryWordScore(n, names[e.Kind]+" "+e.Kind+" "+e.Source+" "+e.Ref) > 0, 1
	case 'f':
		return r.check(n.rule, e), 2
	}
	return false, 0
}
func (r *queryRun) eval(s searchSyntax, e Entry) (bool, int) {
	if s.problem != "" || r.f.Bin[e.ID] != "" {
		return false, 0
	}
	r.invalid = false
	ok, score := r.test(s.root, e)
	return ok && !r.invalid, score
}
func (f *Field) matchesExpression(text string, e Entry, week, today time.Time) bool {
	r := newQueryRun(f, week, today)
	ok, _ := r.eval(queryParse(text), e)
	return ok
}

type queryHit struct {
	queryResult
	label, updated, created, due string
	count                        int
}

func (r *queryRun) search(text string) []queryResult {
	s := queryParse(text)
	if s.problem != "" || strings.TrimSpace(text) == "" {
		return nil
	}
	var scored []queryHit
	for _, e := range r.f.Board.Entries {
		ok, rank := r.eval(s, e)
		if !ok {
			continue
		}
		h := queryHit{queryResult: queryResult{id: e.ID, score: rank}, label: queryNorm(e.Title), updated: r.activityDate(e), created: e.At, due: cmp.Or(e.Due, "9999-12-31")}
		if s.order == "count" {
			h.count = r.activityCount(e.ID)
		}
		scored = append(scored, h)
	}
	// Plain-word searches may open a collection by name. A filtered entry search
	// cannot accidentally offer collection titles as matching entities.
	if queryOnlyText(s.root) {
		for _, c := range r.f.Collections {
			if ok, rank := r.eval(s, Entry{Title: c.Title, Kind: "collection"}); ok {
				if strings.EqualFold(strings.Trim(strings.TrimSpace(text), `"`), c.Title) {
					rank += 128
				}
				scored = append(scored, queryHit{queryResult: queryResult{id: c.ID, score: rank, collection: true}, label: queryNorm(c.Title)})
			}
		}
	}
	slices.SortStableFunc(scored, func(left, right queryHit) int {
		switch s.order {
		case "title":
			return cmp.Compare(left.label, right.label)
		case "due":
			return cmp.Compare(left.due, right.due)
		case "updated":
			return cmp.Compare(right.updated, left.updated)
		case "created":
			return cmp.Compare(right.created, left.created)
		case "count":
			return cmp.Compare(right.count, left.count)
		case "oldest":
			return cmp.Compare(left.updated, right.updated)
		}
		if left.score != right.score {
			return cmp.Compare(right.score, left.score)
		}
		return cmp.Compare(right.updated, left.updated)
	})
	out := make([]queryResult, len(scored))
	for i, h := range scored {
		out[i] = h.queryResult
	}
	return out
}
func queryOnlyText(n *queryNode) bool {
	if n == nil || n.op == 'f' || n.op == '*' {
		return false
	}
	for _, child := range n.nodes {
		if !queryOnlyText(child) {
			return false
		}
	}
	return true
}
func (r *queryRun) group(s searchSyntax, item queryResult) (key, title, icon string) {
	if item.collection {
		return "matches", "集合", "folders"
	}
	e := r.f.entry(item.id)
	switch s.band {
	case "none":
		return "all", "搜索结果", "search"
	case "status":
		label := queryDisplayValue("status", cmp.Or(e.Status, "active"))
		return "status." + label, label, "circle"
	case "source":
		name := cmp.Or(e.Source, "我")
		return "source." + name, name, "user-round"
	case "group":
		name := groupNames[e.Group]
		if e.Group == "" || name == "" {
			name = "未分组"
		}
		return "group." + name, name, "folders"
	case "date":
		at := r.activityDate(*e)
		t := parseDay(at)
		label := relative(at, r.today)
		if label != "今天" && label != "昨天" && label != "明天" {
			label = t.Format("2006 年 1 月 2 日")
		}
		return "date." + day(t), label, "calendar-days"
	}
	return "type." + e.Kind, names[e.Kind], kindIcons[e.Kind]
}
func (r *queryRun) grouped(text string, items []queryResult) []block {
	s := queryParse(text)
	var blocks []block
	slots := map[string]int{}
	for _, item := range items {
		key, title, icon := r.group(s, item)
		ix, exists := slots[key]
		if !exists {
			ix = len(blocks)
			slots[key] = ix
			block := block{ID: "@" + key, Title: title, Icon: icon, Tone: "iris", Full: true, Special: "results", Projection: "简洁"}
			if item.collection {
				block.Special = "matches"
			}
			if !item.collection && (s.band == "" || s.band == "type") {
				switch r.f.entry(item.id).Kind {
				case "track":
					block.Projection = "进度"
				case "activity":
					block.Projection = "动态"
				default:
					block.Projection = "摘要"
				}
			}
			blocks = append(blocks, block)
		}
		blocks[ix].IDs = append(blocks[ix].IDs, item.id)
	}
	return blocks
}

// Detect invalid saved dependencies before a change can affect other views.
// The active path detects recursion; siblings are allowed to reuse subqueries.
func (f *Field) validateQueryDraft(expr, title, edited string) error {
	if expr == "" {
		return nil
	}
	path := map[string]bool{}
	done := map[string]bool{}
	var walk func(string) error
	walk = func(text string) error {
		parsed := queryParse(text)
		if parsed.problem != "" {
			return fmt.Errorf("%s", parsed.problem)
		}
		if strings.HasPrefix(strings.TrimSpace(text), ">") {
			return fmt.Errorf("命令不能用作集合条件")
		}
		for _, name := range parsed.refs {
			if queryNameMatches(name, edited, title) {
				return fmt.Errorf("集合不能引用自己")
			}
			c := queryTarget(f, name)
			if c == nil {
				return fmt.Errorf("找不到集合 %s", name)
			}
			if path[c.ID] || c.ID == edited {
				return fmt.Errorf("引用「%s」会形成循环", c.Title)
			}
			if len(path) >= 48 {
				return fmt.Errorf("集合引用层数过多")
			}
			if done[c.ID] {
				continue
			}
			path[c.ID] = true
			if err := walk(c.Query.Expression); err != nil {
				return err
			}
			delete(path, c.ID)
			done[c.ID] = true
		}
		return nil
	}
	return walk(expr)
}

// accepts evaluates the built-in collection predicates first, then the saved
// expression. One pass over many entries can share the same graph index.
func (r *queryRun) accepts(q Query, e Entry) bool {
	expr := q.Expression
	q.Expression = ""
	if !r.f.accepts(q, e, r.week, r.today) {
		return false
	}
	if expr == "" || slices.Contains(q.Include, e.ID) {
		return true
	}
	ok, _ := r.eval(queryParse(expr), e)
	return ok
}
