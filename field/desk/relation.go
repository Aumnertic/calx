package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	relationAdd         = "add"
	relationLinked      = "linked"
	relationSuggestions = "suggested"
)

var relationVerbs = []string{"related", "inspired", "progress", "part", "requires", "supports"}

// Multiple edges between the same pair are legal. Keep a copy of the exact
// edge the person saw, so deleting one never drops a second edge by ID.
type relationCandidate struct {
	id       string
	slot     int
	original Link
	context  string
}

type relationPicker struct {
	a                          *state
	source, mode, verb         string
	reverse, armed             bool
	text                       *ui.Signal[string]
	rect                       *ui.Signal[box]
	editor                     *ui.TextInputElement
	rows                       []relationCandidate
	edges                      map[string][]relationCandidate
	linked, suggestions        int
	index, first, visible      int
	problem, syntax, saveError string
	origin                     box
	originSize                 Pt
	motion                     relationMotion
	opacity                    *ui.Signal[float32]
	pressed                    hit
	down                       ui.Point
	held, drag                 bool
	wheel                      float32
}

func relationEntry(f *Field, id string) *Entry {
	if id == "" || f.Bin[id] != "" {
		return nil
	}
	return f.entry(id)
}

func (p *relationPicker) indexEdges() {
	p.edges = map[string][]relationCandidate{}
	p.linked, p.suggestions = 0, 0
	f := &p.a.field
	for i, edge := range f.Board.Links {
		other := edge.To
		if edge.To == p.source {
			other = edge.From
		} else if edge.From != p.source {
			continue
		}
		if other == p.source || relationEntry(f, other) == nil {
			continue
		}
		if edge.Proposed {
			p.suggestions++
		} else {
			p.linked++
		}
		p.edges[other] = append(p.edges[other], relationCandidate{id: other, slot: i, original: edge})
	}
}

func (p *relationPicker) candidates() []string {
	a := p.a
	text := strings.TrimSpace(p.text.Peek())
	p.syntax = ""
	if text != "" {
		if problem := queryParse(text).problem; problem != "" {
			p.syntax = problem
			return nil
		}
		results := newQueryRun(&a.field, a.v.Week, a.today).search(text)
		ids := make([]string, 0, len(results))
		for _, result := range results {
			if !result.collection && result.id != p.source && relationEntry(&a.field, result.id) != nil {
				ids = append(ids, result.id)
			}
		}
		return ids
	}
	// Start from the current context, then recent visits and stable entry dates.
	seen := map[string]bool{p.source: true}
	var ids []string
	take := func(id string) {
		if seen[id] || relationEntry(&a.field, id) == nil {
			return
		}
		ids = append(ids, id)
		seen[id] = true
	}
	for _, id := range a.field.Tray {
		take(id)
	}
	for _, id := range a.field.Recent {
		take(id)
	}
	if p.mode != relationAdd {
		for _, l := range a.field.Board.Links {
			if l.From == p.source {
				take(l.To)
			}
			if l.To == p.source {
				take(l.From)
			}
		}
		return ids
	}
	recent := len(ids)
	for _, e := range a.field.Board.Entries {
		take(e.ID)
	}
	slices.SortStableFunc(ids[recent:], func(x, y string) int { return cmp.Compare(a.field.entry(y).At, a.field.entry(x).At) })
	return ids
}

func (p *relationPicker) loadRows(preferred string) {
	p.rows = nil
	p.wheel = 0
	for _, id := range p.candidates() {
		edges := p.edges[id]
		if p.mode == relationAdd {
			label := ""
			if len(edges) > 0 {
				label = fmt.Sprintf("已有关联 %d", len(edges))
				if slices.ContainsFunc(edges, func(c relationCandidate) bool { return c.original.Proposed }) {
					label = "有建议"
				}
			}
			p.rows = append(p.rows, relationCandidate{id: id, slot: -1, context: label})
			continue
		}
		for _, edge := range edges {
			if edge.original.Proposed != (p.mode == relationSuggestions) {
				continue
			}
			v := edge.original
			ix := 0
			if v.To == p.source {
				ix = 1
			}
			edge.context = verbs[v.Rel][ix] + " · " + cmp.Or(v.By, "来源未标注")
			p.rows = append(p.rows, edge)
		}
	}
	p.first = 0
	i := slices.IndexFunc(p.rows, func(c relationCandidate) bool { return c.id == preferred })
	if i >= 0 && p.mode != relationAdd {
		for j := i; j < len(p.rows) && p.rows[j].id == preferred; j++ {
			if syncEdgeKey(p.edge(p.rows[j])) == syncEdgeKey(p.rows[j].original) {
				i = j
				break
			}
		}
	}
	p.selectIndex(max(0, i))
}
func (p *relationPicker) current() (relationCandidate, bool) {
	if p.index < 0 || p.index >= len(p.rows) {
		return relationCandidate{}, false
	}
	return p.rows[p.index], true
}
func (p *relationPicker) selectIndex(i int) {
	p.index = min(max(0, i), len(p.rows)-1)
	if c, ok := p.current(); ok && c.slot >= 0 {
		p.verb = c.original.Rel
		p.reverse = c.original.To == p.source && p.verb != "related"
	}
	p.keepVisible()
	p.changed()
}
func (p *relationPicker) keepVisible() {
	limit := max(1, p.visible)
	p.first = max(0, min(max(0, len(p.rows)-limit), max(p.index-limit+1, min(p.index, p.first))))
}
func (p *relationPicker) changed() {
	p.a.hover = hit{}
	p.armed = false
	p.saveError = ""
	p.problem = p.issue(&p.a.field)
	p.a.repaint()
}
func (p *relationPicker) chooseVerb(verb string) {
	if !slices.Contains(relationVerbs, verb) {
		return
	}
	p.verb = verb
	if verb == "related" {
		p.reverse = false
	}
	p.changed()
}
func (p *relationPicker) flip() {
	if p.verb == "related" {
		return
	}
	p.reverse = !p.reverse
	p.changed()
}
func (p *relationPicker) setMode(mode, preferred string) {
	if mode != relationAdd && mode != relationLinked && mode != relationSuggestions {
		return
	}
	if preferred == "" {
		if c, ok := p.current(); ok {
			preferred = c.id
		}
	}
	p.mode = mode
	p.loadRows(preferred)
}

func (p *relationPicker) edge(c relationCandidate) Link {
	v := Link{From: p.source, To: c.id, Rel: p.verb, By: "我"}
	if p.reverse && p.verb != "related" {
		v.From, v.To = v.To, v.From
	}
	if c.slot >= 0 && syncEdgeKey(v) == syncEdgeKey(c.original) {
		v = c.original
		v.Proposed = false
	}
	return v
}

// Return the shortest already confirmed path that would close a directed
// cycle. Pending suggestions have no force until the user accepts each one.
func relationCycle(f *Field, next Link, skip int) []string {
	if next.Rel == "related" {
		return nil
	}
	graph := make(map[string][]string)
	for i, edge := range f.Board.Links {
		if i != skip && !edge.Proposed && edge.Rel == next.Rel {
			graph[edge.From] = append(graph[edge.From], edge.To)
		}
	}
	parent := map[string]string{next.To: ""}
	queue := []string{next.To}
	for pos := 0; pos < len(queue); pos++ {
		at := queue[pos]
		for _, id := range graph[at] {
			if _, seen := parent[id]; seen {
				continue
			}
			parent[id] = at
			if id == next.From {
				var path []string
				for n := id; n != ""; n = parent[n] {
					path = append(path, n)
				}
				slices.Reverse(path)
				return path
			}
			queue = append(queue, id)
		}
	}
	return nil
}
func (p *relationPicker) check(f *Field, c relationCandidate) error {
	if relationEntry(f, p.source) == nil || relationEntry(f, c.id) == nil || c.id == p.source {
		return errors.New("这条记录已不可用，请返回重新选择")
	}
	if c.slot >= 0 && (c.slot >= len(f.Board.Links) || c.original != f.Board.Links[c.slot]) {
		return errors.New("关联已更新，请返回后重新打开")
	}
	return nil
}
func (p *relationPicker) issue(f *Field) string {
	c, ok := p.current()
	if !ok {
		return ""
	}
	if err := p.check(f, c); err != nil {
		return err.Error()
	}
	next := p.edge(c)
	if c.slot >= 0 && next == c.original {
		return "关系未改变"
	}
	key := syncEdgeKey(next)
	for i, edge := range f.Board.Links {
		if i == c.slot || key != syncEdgeKey(edge) {
			continue
		}
		if edge.Proposed {
			return "已收到同一建议，可在「待确认」中处理"
		}
		return "已建立这条关联，可在「已关联」中调整"
	}
	if path := relationCycle(f, next, c.slot); len(path) > 0 {
		labels := make([]string, 0, len(path))
		for _, id := range path {
			if e := f.entry(id); e != nil {
				labels = append(labels, e.Title)
			}
		}
		return "会形成循环 · " + strings.Join(labels, " → ")
	}
	return ""
}
func (p *relationPicker) apply(remove bool) {
	a := p.a
	c, ok := p.current()
	if !ok || a.relation != p {
		return
	}
	if err := p.check(&a.field, c); err != nil {
		p.fail(err.Error())
		return
	}
	if remove && c.slot < 0 {
		return
	}
	if !remove {
		if msg := p.issue(&a.field); msg != "" {
			p.fail(msg)
			return
		}
	}
	next := a.field.clone()
	message := "已添加关联"
	if c.slot >= 0 {
		next.Board.Links = slices.Delete(next.Board.Links, c.slot, c.slot+1)
	}
	if remove {
		message = "已解除关联"
		if c.original.Proposed {
			message = "已忽略建议"
		}
	} else {
		edge := p.edge(c)
		if !next.link(edge.From, edge.To, edge.Rel) {
			p.fail("关联已重复或会形成循环")
			return
		}
		last := len(next.Board.Links) - 1
		if c.slot >= 0 {
			// Keep ordering stable. Accepting a suggestion retains the credited
			// source; rewriting it is a new decision made by the user.
			copy(next.Board.Links[c.slot+1:], next.Board.Links[c.slot:last])
			next.Board.Links[c.slot] = edge
			message = "已更新关联"
			if c.original.Proposed {
				message = "已确认关联"
			}
		}
	}
	if err := a.publishEditAs(next, message); err != nil {
		p.fail(err.Error())
		return
	}
	p.leave()
	a.flash(message + "，可撤销")
}
func (p *relationPicker) fail(text string) {
	p.saveError = text
	p.armed = false
	p.a.repaint()
}
func (p *relationPicker) remove() {
	if p.mode == relationAdd {
		return
	}
	if p.mode == relationSuggestions || p.armed {
		p.apply(true)
		return
	}
	p.armed = true
	p.a.repaint()
}
func (p *relationPicker) starter() (string, string) {
	rules, title := querySeparate(strings.TrimSpace(p.text.Peek()))
	kind := "idea"
	for _, r := range rules {
		if r.key == "type" && !r.negative && slices.Contains(kinds, r.value) {
			kind = r.value
			break
		}
	}
	title = strings.TrimSpace(title)
	if strings.ContainsAny(title, "\n\r") {
		title = ""
	}
	return kind, title
}
func (p *relationPicker) create() {
	a := p.a
	if a.relation != p || p.mode != relationAdd || p.syntax != "" || relationEntry(&a.field, p.source) == nil {
		return
	}
	kind, title := p.starter()
	p.leave()
	a.newEntry()
	a.kind.Set(kind)
	a.input.Set(title)
	a.beginProse()
	a.queueProseLink(p.source, p.verb, !p.reverse)
}
func (p *relationPicker) leave() {
	a := p.a
	if a.relation != p {
		return
	}
	a.relation = nil
	if !a.field.Settings.ReducedMotion && p.motion.reveal > 0 {
		p.motion.at = a.clock()
		a.relationExit = p
	} else {
		a.relationExit = nil
	}
	a.holding = false
	a.hover = hit{}
	a.area.Focus()
	a.update()
	a.repaint()
}
