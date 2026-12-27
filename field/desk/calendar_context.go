package main

import "slices"

// Keep the selected links, rather than their positions. A calendar
// bookmark may outlive edits, removals and a reorder in the graph.
type calendarHop struct {
	to, verb string
	reverse  bool
}

func (h calendarHop) label() string {
	if h.reverse {
		return verbs[h.verb][1]
	}
	return verbs[h.verb][0]
}

func (h calendarHop) follows() bool {
	return !h.reverse && (h.verb == "part" || h.verb == "progress" || h.verb == "supports")
}

type calendarContextMode int

const (
	contextPath calendarContextMode = iota
	contextDirect
	contextPending
	contextModes
	// Enough for activity → appointment → task → project → goal.
	// Deeper relationships are available from the last title's graph.
	contextDepth = 4
)

type calendarContextChoice struct {
	root            string
	mode            calendarContextMode
	path            [contextDepth]calendarHop
	direct, pending calendarHop
}

type calendarContextStep struct {
	options []calendarHop
	at      int
}

func (s calendarContextStep) current() calendarHop { return s.options[s.at] }

type calendarContext struct {
	choice calendarContextChoice
	counts [contextModes]int
	steps  []calendarContextStep
}

func (c calendarContext) advance(depth, direction int) calendarContextChoice {
	pick := c.choice
	step := c.steps[depth]
	next := step.options[(step.at+direction+len(step.options))%len(step.options)]
	switch pick.mode {
	case contextPath:
		pick.path[depth] = next
		clear(pick.path[depth+1:])
	case contextDirect:
		pick.direct = next
	case contextPending:
		pick.pending = next
	}
	return pick
}

// Inspect only the neighbors needed for the visible branch. No traversal
// through a proposed, reverse, associative, inspirational or dependency
// link. In particular a track depending on a goal does not "support" it.
func (f *Field) calendarBranches(id string, visited []string) [contextModes][]calendarHop {
	var groups [contextModes][]calendarHop
	seen := make(map[calendarHop]bool)
	for _, link := range f.Board.Links {
		var h calendarHop
		switch {
		case link.From == id:
			h = calendarHop{to: link.To, verb: link.Rel}
		case link.To == id:
			h = calendarHop{to: link.From, verb: link.Rel, reverse: link.Rel != "related"}
		default:
			continue
		}
		if h.label() == "" || slices.Contains(visited, h.to) || f.Bin[h.to] != "" || f.entry(h.to) == nil {
			continue
		}
		if link.Proposed {
			if len(visited) == 1 {
				groups[contextPending] = append(groups[contextPending], h)
			}
			continue
		}
		if seen[h] {
			continue
		}
		seen[h] = true
		if h.follows() {
			groups[contextPath] = append(groups[contextPath], h)
		} else if len(visited) == 1 {
			groups[contextDirect] = append(groups[contextDirect], h)
		}
	}
	// A repeated recommendation is redundant if the same edge was
	// already confirmed. Different verbs between two nodes remain distinct.
	groups[contextPending] = slices.DeleteFunc(groups[contextPending], func(h calendarHop) bool {
		duplicate := seen[h]
		seen[h] = true
		return duplicate
	})
	if len(groups[contextPath]) > 1 {
		f.orderCalendarBranches(groups[contextPath], visited)
	}
	return groups
}

// Prefer showing an explicit project → goal connection over a direct
// shortcut to the same goal. Preserve archive order among equal choices.
func (f *Field) orderCalendarBranches(choices []calendarHop, visited []string) {
	ranks := make(map[string]int, len(choices))
	for _, h := range choices {
		switch f.entry(h.to).Kind {
		case "track":
			ranks[h.to] = 1
		case "goal":
			ranks[h.to] = 2
		default:
			ranks[h.to] = 3
		}
	}
	for _, l := range f.Board.Links {
		rank, ok := ranks[l.From]
		if !ok || rank == 0 || rank == 2 || l.Proposed || f.Bin[l.To] != "" || slices.Contains(visited, l.To) {
			continue
		}
		if !(calendarHop{verb: l.Rel}).follows() {
			continue
		}
		if e := f.entry(l.To); e != nil && e.Kind == "goal" {
			ranks[l.From] = 0
		}
	}
	slices.SortStableFunc(choices, func(a, b calendarHop) int { return ranks[a.to] - ranks[b.to] })
}

func (f *Field) calendarContextFor(root string, pick calendarContextChoice) calendarContext {
	if pick.root != root {
		pick = calendarContextChoice{root: root}
	}
	result := calendarContext{choice: pick}
	if f.entry(root) == nil || f.Bin[root] != "" {
		return result
	}
	seen := []string{root}
	groups := f.calendarBranches(root, seen)
	for i, options := range groups {
		result.counts[i] = len(options)
	}
	if len(groups[pick.mode]) == 0 {
		for mode, options := range groups {
			if len(options) > 0 {
				result.choice.mode = calendarContextMode(mode)
				break
			}
		}
	}
	options := groups[result.choice.mode]
	for depth := 0; depth < contextDepth && len(options) != 0; depth++ {
		target := &result.choice.path[depth]
		switch result.choice.mode {
		case contextDirect:
			target = &result.choice.direct
		case contextPending:
			target = &result.choice.pending
		}
		idx := slices.Index(options, *target)
		if idx < 0 {
			idx = 0
			if result.choice.mode == contextPath {
				clear(result.choice.path[depth+1:])
			}
		}
		*target = options[idx]
		result.steps = append(result.steps, calendarContextStep{options, idx})
		if result.choice.mode != contextPath || depth+1 == contextDepth || f.entry(target.to).Kind == "goal" {
			break
		}
		seen = append(seen, target.to)
		options = f.calendarBranches(target.to, seen)[contextPath]
	}
	return result
}

// Two occurrences in a series can be moved to the same start minute.
// Match by the original date as well. Never replay item pointers saved
// before a visit to the graph; an item may have been archived meanwhile.
type calendarOccurrence struct {
	id, original string
	kind         agendaKind
	minute       int
}

func (it agendaItem) calendarOccurrence() calendarOccurrence {
	key := calendarOccurrence{id: it.id, kind: it.kind, minute: it.minute}
	if it.event != nil {
		key.original = it.event.original
	}
	return key
}

func (m *agendaState) restoreCalendarInspection(b *calendarBookmark) {
	items := m.visible.days[b.date]
	visible := make(map[calendarOccurrence]agendaItem, len(items))
	for _, it := range items {
		visible[it.calendarOccurrence()] = it
	}
	it, found := visible[b.selected.calendarOccurrence()]
	if !found {
		m.side.ScrollTo(0, 0)
		return
	}
	m.selected = it
	m.contextChoice = b.contextChoice
	if !b.entrySide {
		m.inspecting = true
		return
	}
	for _, key := range b.group {
		if item, ok := visible[key]; ok {
			m.group = append(m.group, item)
		}
	}
	m.pendingGrid = &calendarScrollPosition{hours: b.hours, month: b.month}
	m.panel.Set("entry")
}
