package main

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// A route belongs to a location, so history, focusing a different entry and
// returning from the calendar all preserve the exact point of exploration.
// A nil route asks for an initial second layer. An empty route is deliberate.
// Never mutate an existing route because back and forward share these values.
type trailRoute struct {
	path   []string
	limits map[string]int
}

type trailSpread struct {
	owner     *trailRoute
	folded    bool
	graph     *trailGraph
	root      string
	route     trailRoute
	levels    []trailLevel
	locations map[string]trailPlace
}
type trailLevel struct {
	parent string
	groups []*trailSection
	active string
	depth  int
	size   int
}
type trailPlace struct {
	depth, more int
	proposed    bool
	section     string
}
type trailSection struct {
	key, kind, label string
	items            []trailEdge
	all              int
	open, folded     bool
}

const initialNeighbors = 4

func newTrailSpread(f *Field, v location, graph *trailGraph) *trailSpread {
	spread := &trailSpread{owner: v.Trail, folded: v.Fold, graph: graph, root: v.ID, locations: make(map[string]trailPlace)}
	if v.Trail != nil {
		spread.route = *v.Trail
	} else if first := graph.suggested(v.ID); first != "" {
		spread.route.path = []string{first}
	}
	path := spread.route.path
	layers := graph.layers(v.ID, path)
	seen := map[string]bool{v.ID: true}
	parent := v.ID
	path = path[:0:0]
	for depth, edges := range layers {
		for _, edge := range edges {
			seen[edge.ID] = true
		}
		level := trailLevel{parent: parent, depth: depth, size: len(edges)}
		if depth+1 < len(layers) {
			level.active = spread.route.path[depth]
			if v.Fold && depth == 0 && f.entry(level.active).Kind == "activity" {
				level.active = ""
			}
		}
		by := map[string]*trailSection{}
		for _, edge := range edges {
			e := f.entry(edge.ID)
			kind := e.Kind
			if edge.Proposed {
				kind = "pending"
			}
			group := by[kind]
			if group == nil {
				group = &trailSection{key: parent + "\x00" + kind, kind: kind, label: edge.Label}
				by[kind] = group
				level.groups = append(level.groups, group)
			}
			if group.label != edge.Label {
				group.label = ""
			}
			group.items = append(group.items, edge)
		}
		// A chapter heading is always followed by the same visual language.
		// Primary work precedes the notes and time-stamped evidence for it.
		slices.SortStableFunc(level.groups, func(l, r *trailSection) int {
			return cmp.Compare(trailKindRank(l.kind), trailKindRank(r.kind))
		})
		for _, group := range level.groups {
			if group.kind == "activity" {
				slices.SortStableFunc(group.items, func(l, r trailEdge) int {
					return strings.Compare(trailStamp(f.entry(r.ID).At), trailStamp(f.entry(l.ID).At))
				})
			}
			group.all = len(group.items)
			cap := max(initialNeighbors, spread.route.limits[group.key])
			group.open = cap > initialNeighbors
			if depth == 0 && v.Fold && group.kind == "activity" {
				group.folded = true
				group.items = nil
				continue
			}
			if len(group.items) > cap {
				if at := slices.IndexFunc(group.items, func(e trailEdge) bool { return e.ID == level.active }); at >= cap {
					// The automatic choice must stay visible even in a long
					// section. Keep the remaining entries in their own order.
					group.items[cap-1], group.items[at] = group.items[at], group.items[cap-1]
				}
				group.items = group.items[:cap]
			}
			for _, edge := range group.items {
				more := 0
				if !edge.Proposed {
					more = graph.count(edge.ID, seen)
				}
				spread.locations[edge.ID] = trailPlace{depth: depth, more: more, section: group.key, proposed: edge.Proposed}
			}
		}
		spread.levels = append(spread.levels, level)
		if level.active == "" {
			break
		}
		path = append(path, level.active)
		parent = level.active
	}
	spread.route.path = path
	return spread
}
func trailKindRank(kind string) int {
	switch kind {
	case "goal":
		return 0
	case "track":
		return 1
	case "todo":
		return 2
	case "event":
		return 3
	case "idea":
		return 4
	case "activity":
		return 5
	default:
		return 6
	}
}

func (t *trailSpread) open(id string) bool {
	place, ok := t.locations[id]
	return ok && t.levels[place.depth].active == id
}
func (t *trailSpread) toggle(id string) *trailRoute {
	p, ok := t.locations[id]
	if !ok || p.proposed || p.more == 0 {
		return nil
	}
	route := t.route
	route.path = slices.Clone(route.path[:p.depth])
	if !t.open(id) {
		route.path = append(route.path, id)
	}
	return &route
}
func (t *trailSpread) resize(key string) *trailRoute {
	for _, level := range t.levels {
		for _, section := range level.groups {
			if section.key != key {
				continue
			}
			r := t.route
			r.limits = maps.Clone(r.limits)
			if r.limits == nil {
				r.limits = make(map[string]int)
			}
			if len(section.items) < section.all {
				r.limits[key] = min(section.all, len(section.items)+12)
			} else {
				delete(r.limits, key)
			}
			return &r
		}
	}
	return nil
}

func (a *state) trailAction(command, id string) bool {
	if command == "trailDate" {
		if e := a.field.entry(id); e != nil {
			if e.Kind == "event" || e.Kind == "activity" {
				a.planFromEntry(id)
			} else if d := parseDay(trailSubjectDate(e)); !d.IsZero() {
				a.openAgendaAt(d)
			}
		}
		return true
	}
	t := a.work.layout.trail
	if t == nil || a.v.Page != "entity" || a.v.ID != t.root {
		return false
	}
	var next *trailRoute
	switch command {
	case "trailMore":
		next = t.resize(id)
	case "trailNext":
		next = t.toggle(id)
		if next != nil && !t.open(id) {
			a.work.revealTrail = id
		}
	case "trailLocate":
		a.scrollToTrail(id)
		return true
	case "trailClose":
		next = &trailRoute{limits: t.route.limits}
		a.work.revealTrail = t.root
	default:
		return false
	}
	if next != nil {
		a.v.Trail = next
		a.work.chosen = ""
		a.work.revealID = ""
		a.hover = hit{}
		a.repaint()
	}
	return true
}

func trailSubjectDate(e *Entry) string {
	if e.Kind == "todo" || e.Kind == "goal" {
		return cmp.Or(e.Due, e.Review, e.At)
	}
	if e.Kind == "track" {
		return cmp.Or(e.Review, e.At)
	}
	return e.At
}
func (a *state) scrollToTrail(id string) {
	view := a.work.layout
	for _, tile := range view.rows {
		if tile.node != id {
			continue
		}
		original := a.v.Scroll
		a.v.Scroll = max(0, min(view.ceiling, original+tile.rect.Y-view.bounds.Y-24))
		a.work.motion.cancelWheel()
		if !a.work.motion.still {
			a.work.motion.wheel(a.clock(), a.v.Scroll-original)
		}
		a.hover = hit{}
		a.repaint()
		return
	}
}

func (a *state) trailShortcut(key ui.Key, mods ui.Modifiers) bool {
	t := a.work.layout.trail
	if t == nil || a.v.Page != "entity" || t.root != a.v.ID || mods != 0 {
		return false
	}
	switch key {
	case ui.KeyBracketRight:
		id := a.subject()
		if id == t.root {
			if len(t.route.path) == 0 {
				id = t.graph.suggested(t.root)
			} else {
				last := t.levels[len(t.levels)-1]
				for _, g := range last.groups {
					for _, e := range g.items {
						if t.locations[e.ID].more > 0 {
							id = e.ID
							break
						}
					}
					if id != t.root {
						break
					}
				}
			}
		}
		if id != "" && id != t.root && !t.open(id) {
			a.trailAction("trailNext", id)
		}
	case ui.KeyBracketLeft:
		if n := len(t.route.path); n > 0 {
			a.trailAction("trailNext", t.route.path[n-1])
		}
	default:
		return false
	}
	return true
}
