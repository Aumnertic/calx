package main

import (
	"cmp"
	"math/bits"
	"slices"
	"strings"
	"time"
)

// An edge is always read from the current parent towards ID. A group of
// confirmed verbs between the same two entries occupies a single card.
type trailEdge struct {
	ID, Label string
	Proposed  bool
}

// Each verb has an outgoing and an incoming bit, in display priority order.
// Related is symmetric and uses only the outgoing bit. A pair keeps proposals
// separate so they cannot upgrade, rename or reorder a confirmed connection.
var trailRelations = [...]string{"supports", "part", "requires", "progress", "inspired", "related"}

type trailVerbs uint16
type trailPair struct{ facts, proposals trailVerbs }

func (p trailPair) visible() trailVerbs {
	if p.facts != 0 {
		return p.facts
	}
	return p.proposals
}
func (v trailVerbs) rank() int { return bits.TrailingZeros16(uint16(v)) / 2 }
func (v trailVerbs) first() string {
	i := bits.TrailingZeros16(uint16(v))
	return verbs[trailRelations[i/2]][i%2]
}
func (v trailVerbs) label() string {
	if v&(v-1) == 0 {
		return v.first()
	}
	var b strings.Builder
	for ; v != 0; v &= v - 1 {
		if b.Len() > 0 {
			b.WriteString(" · ")
		}
		b.WriteString(v.first())
	}
	return b.String()
}

type trailNode struct {
	group, order    int
	stamp, progress string
	pairs           map[string]trailPair
	children        []trailEdge
	confirmed       int
}
type trailGraph struct {
	nodes map[string]*trailNode
}

func trailGroup(kind string) int {
	switch kind {
	case "track", "goal":
		return 0
	case "todo", "event":
		return 1
	case "idea", "activity":
		return 2
	default:
		return 3
	}
}

func trailStamp(raw string) string {
	// Most local entries already contain sortable local dates. Normalize
	// imports with an explicit UTC offset before comparing their timestamps.
	if len(raw) >= 20 {
		if at, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			return at.Local().Format("2006-01-02T15:04:05.999999999")
		}
	}
	return strings.Replace(raw, " ", "T", 1)
}

// The graph is a snapshot: in particular, indexing a field with a cold byID
// cache must not initialize or replace that cache. Both directions are
// indexed once, with no pointer into editable board slices retained.
func buildTrailGraph(f *Field) *trailGraph {
	g := &trailGraph{}
	if f == nil {
		return g
	}
	g.nodes = make(map[string]*trailNode, len(f.Board.Entries))
	for i, e := range f.Board.Entries {
		if e.ID == "" || f.Bin[e.ID] != "" || g.nodes[e.ID] != nil {
			continue
		}
		g.nodes[e.ID] = &trailNode{group: trailGroup(e.Kind), order: i, stamp: trailStamp(e.At)}
	}
	for _, link := range f.Board.Links {
		from, to := g.nodes[link.From], g.nodes[link.To]
		if from == nil || to == nil || from == to {
			continue
		}
		rank := slices.Index(trailRelations[:], link.Rel)
		if rank < 0 {
			continue
		}
		verb := trailVerbs(1) << (2 * rank)
		from.add(link.To, verb, link.Proposed)
		if labels := verbs[link.Rel]; labels[0] != labels[1] {
			verb <<= 1
		}
		to.add(link.From, verb, link.Proposed)
		if !link.Proposed && link.Rel == "progress" && f.Board.Entries[from.order].Kind == "activity" {
			to.progress = max(to.progress, from.stamp)
		}
	}
	for _, node := range g.nodes {
		kind := f.Board.Entries[node.order].Kind
		if kind != "event" && kind != "activity" && node.progress != "" {
			node.stamp = node.progress
		}
	}
	for _, node := range g.nodes {
		node.children = make([]trailEdge, 0, len(node.pairs))
		for other, pair := range node.pairs {
			if pair.facts != 0 {
				node.confirmed++
			}
			node.children = append(node.children, trailEdge{ID: other, Label: pair.visible().label(), Proposed: pair.facts == 0})
		}
		slices.SortFunc(node.children, func(a, b trailEdge) int {
			if a.Proposed != b.Proposed {
				if a.Proposed {
					return 1
				}
				return -1
			}
			x, y := g.nodes[a.ID], g.nodes[b.ID]
			left, right := node.pairs[a.ID].visible(), node.pairs[b.ID].visible()
			return cmp.Or(cmp.Compare(x.group, y.group), cmp.Compare(left.rank(), right.rank()),
				cmp.Compare(bits.OnesCount16(uint16(right)), bits.OnesCount16(uint16(left))),
				cmp.Compare(y.stamp, x.stamp), cmp.Compare(x.order, y.order))
		})
	}
	return g
}
func (n *trailNode) add(id string, verb trailVerbs, proposed bool) {
	if n.pairs == nil {
		n.pairs = make(map[string]trailPair)
	}
	p := n.pairs[id]
	if proposed {
		p.proposals |= verb
	} else {
		p.facts |= verb
	}
	n.pairs[id] = p
}

func (g *trailGraph) children(id string, exclude map[string]bool) []trailEdge {
	return g.visible(id, exclude, true)
}
func (g *trailGraph) visible(id string, exclude map[string]bool, proposals bool) []trailEdge {
	n := g.nodes[id]
	if n == nil {
		return nil
	}
	edges := n.children
	if !proposals {
		edges = edges[:n.confirmed]
	}
	if len(edges) == 0 {
		return nil
	}
	if len(exclude) == 0 {
		return slices.Clone(edges)
	}
	var out []trailEdge
	for _, edge := range edges {
		if !exclude[edge.ID] {
			out = append(out, edge)
		}
	}
	return out
}

// count is used on every expandable card. It never allocates and only
// visits the smaller of the exclusion set and the confirmed adjacency.
func (g *trailGraph) count(id string, exclude map[string]bool) int {
	n := g.nodes[id]
	if n == nil {
		return 0
	}
	total := n.confirmed
	if len(exclude) < total {
		for key, excluded := range exclude {
			if excluded && n.pairs[key].facts != 0 {
				total--
			}
		}
	} else {
		for _, edge := range n.children[:n.confirmed] {
			if exclude[edge.ID] {
				total--
			}
		}
	}
	return total
}

// layers follows one explicit branch, never a recursive graph walk. A stale
// path keeps its valid prefix. Every sibling is reserved before descent,
// including pending suggestions that are visible only on the first layer.
func (g *trailGraph) layers(root string, path []string) [][]trailEdge {
	seen := map[string]bool{root: true}
	var out [][]trailEdge
	parent := root
	for depth := 0; ; depth++ {
		current := g.visible(parent, seen, depth == 0)
		if len(current) == 0 {
			break
		}
		out = append(out, current)
		if depth >= len(path) {
			break
		}
		next := path[depth]
		allowed := false
		for _, edge := range current {
			seen[edge.ID] = true
			if edge.ID == next && !edge.Proposed {
				allowed = true
			}
		}
		if !allowed {
			break
		}
		parent = next
	}
	return out
}

// A bridge is useful only when it reveals something the root did not
// already show. Structural verbs win over generic associations across groups.
func (g *trailGraph) suggested(root string) string {
	n := g.nodes[root]
	if n == nil {
		return ""
	}
	best := ""
	for _, edge := range n.children[:n.confirmed] {
		child := g.nodes[edge.ID]
		for _, next := range child.children[:child.confirmed] {
			if next.ID == root || n.pairs[next.ID].visible() != 0 {
				continue
			}
			if n.pairs[edge.ID].facts.rank() <= 3 {
				return edge.ID
			}
			if best == "" {
				best = edge.ID
			}
			break
		}
	}
	return best
}

// Hover paths need individual confirmed verbs, not the coalesced display
// string. Read the pair directly instead of scanning either adjacency list.
func (g *trailGraph) connections(from, to string) []trailEdge {
	n := g.nodes[from]
	if n == nil {
		return nil
	}
	v := n.pairs[to].facts
	if v == 0 {
		return nil
	}
	edges := make([]trailEdge, 0, bits.OnesCount16(uint16(v)))
	for ; v != 0; v &= v - 1 {
		edges = append(edges, trailEdge{ID: to, Label: v.first()})
	}
	return edges
}
