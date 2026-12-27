package main

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func trailGraphTestIDs(edges []trailEdge) string {
	ids := make([]string, 0, len(edges))
	for _, e := range edges {
		ids = append(ids, e.ID)
	}
	return strings.Join(ids, " ")
}

func TestTrailGraphPersonal(t *testing.T) {
	f := personal()
	g := buildTrailGraph(&f)
	for _, tc := range []struct{ root, choice, direct, more string }{
		{"review-lines", "direction", "direction", "restart agent review-goals"},
		{"restart", "exchange", "exchange direction", "exchange-list exchange-room"},
		{"mini", "", "course rust", ""},
		{"sketch", "", "", ""},
	} {
		t.Run(tc.root, func(t *testing.T) {
			picked := g.suggested(tc.root)
			if picked != tc.choice {
				t.Fatalf("automatic branch %q, want %q", picked, tc.choice)
			}
			rows := g.children(tc.root, nil)
			if got := trailGraphTestIDs(rows); got != tc.direct {
				t.Fatalf("direct neighbors %q, want %q", got, tc.direct)
			}
			if picked == "" {
				return
			}
			layers := g.layers(tc.root, []string{picked})
			if len(layers) != 2 || trailGraphTestIDs(layers[1]) != tc.more {
				t.Fatalf("missing next layer %#v", layers)
			}
		})
	}
}

func TestTrailGraphReadOnlyAndVisibility(t *testing.T) {
	f := Field{Board: Board{Entries: []Entry{
		{ID: "a", Kind: "track"}, {ID: "b", Kind: "goal", Status: "paused"}, {ID: "c", Kind: "todo", Status: "done"},
		{ID: "z", Kind: "idea"}, {ID: "lone", Kind: "activity"},
	}, Links: []Link{
		{From: "a", To: "b", Rel: "supports"}, {From: "a", To: "c", Rel: "related"},
		{From: "a", To: "gone", Rel: "part"}, {From: "missing", To: "a", Rel: "progress"}, {From: "z", To: "a", Rel: "requires"},
		{From: "a", To: "a", Rel: "part"}, {From: "lone", To: "a", Rel: "unknown"},
	}}, Bin: map[string]string{"z": "2026-12-26"}}
	original := syncFingerprint(f)
	g := buildTrailGraph(&f)
	if f.byID != nil || syncFingerprint(f) != original {
		t.Fatal("building a graph altered the field or initialized its cache")
	}
	for _, id := range []string{"", "missing", "gone", "z", "lone"} {
		if g.suggested(id) != "" || len(g.layers(id, []string{"a"})) != 0 || len(g.children(id, nil)) != 0 || g.count(id, nil) != 0 || len(g.connections(id, "a")) != 0 {
			t.Fatalf("unexpected edge from %q", id)
		}
	}
	if buildTrailGraph(nil).count("a", nil) != 0 {
		t.Fatal("nil field has records")
	}
	if got := trailGraphTestIDs(g.children("a", nil)); got != "b c" {
		t.Fatal("archived, invalid, or self edge", got)
	}
	// Neither rearranging the user's results nor editing the board can mutate
	// the graph a previous frame is still using for a hover path.
	g.children("a", nil)[0].ID = "overwritten"
	g.connections("a", "b")[0].Label = "overwritten"
	g.layers("a", nil)[0][0].ID = "overwritten"
	f.Board.Entries[1].ID = "different"
	f.Board.Links[0].Rel = "related"
	f.Bin["c"] = "2026-12-26"
	if e := g.children("a", nil); len(e) != 2 || e[0].ID != "b" || e[0].Label != "支持" {
		t.Fatal("snapshot leaked mutable slices", e)
	}
	if len(buildTrailGraph(&f).children("a", nil)) != 0 {
		t.Fatal("a fresh graph must reflect deletions")
	}
}

func TestTrailGraphRelationDirection(t *testing.T) {
	for verb, labels := range verbs {
		t.Run(verb, func(t *testing.T) {
			f := Field{Board: Board{Entries: []Entry{{ID: "a", Kind: "track"}, {ID: "b", Kind: "idea"}}, Links: []Link{
				{From: "a", To: "b", Rel: verb}, {From: "a", To: "b", Rel: verb, By: "another source"},
			}}}
			g := buildTrailGraph(&f)
			forward := []trailEdge{{ID: "b", Label: labels[0]}}
			back := []trailEdge{{ID: "a", Label: labels[1]}}
			if !slices.Equal(g.connections("a", "b"), forward) || !slices.Equal(g.children("a", nil), forward) ||
				!slices.Equal(g.connections("b", "a"), back) || !slices.Equal(g.children("b", nil), back) {
				t.Fatal("wrong direction or duplicate", g.children("a", nil), g.children("b", nil))
			}
		})
	}
}

func TestTrailGraphMergeAndProposalIsolation(t *testing.T) {
	f := Field{Board: Board{Entries: []Entry{{ID: "a", Kind: "goal"}, {ID: "b", Kind: "track"}, {ID: "p", Kind: "goal"}, {ID: "other", Kind: "event"}}, Links: []Link{
		{From: "a", To: "p", Rel: "requires", Proposed: true}, {From: "a", To: "p", Rel: "requires", Proposed: true},
		{From: "b", To: "p", Rel: "related"}, {From: "p", To: "other", Rel: "part"},
		{From: "b", To: "a", Rel: "related"}, {From: "a", To: "b", Rel: "related"}, {From: "a", To: "b", Rel: "inspired", Proposed: true},
		{From: "b", To: "a", Rel: "supports"}, {From: "a", To: "b", Rel: "requires"},
	}}}
	g := buildTrailGraph(&f)
	expected := []trailEdge{{ID: "b", Label: "依据 · 依赖 · 关联"}, {ID: "p", Label: "依赖", Proposed: true}}
	if got := g.children("a", nil); !slices.Equal(got, expected) {
		t.Fatal(got)
	}
	if g.count("a", nil) != 1 || g.suggested("a") != "" || len(g.layers("a", []string{"p", "other"})) != 1 ||
		len(g.layers("a", []string{"b", "p"})) != 1 {
		t.Fatal("used a suggestion as evidence or displayed its node twice")
	}
	if got := g.connections("a", "b"); !slices.Equal(got, []trailEdge{{ID: "b", Label: "依据"}, {ID: "b", Label: "依赖"}, {ID: "b", Label: "关联"}}) {
		t.Fatal(got)
	}
	if got := g.connections("b", "a"); !slices.Equal(got, []trailEdge{{ID: "a", Label: "支持"}, {ID: "a", Label: "被依赖"}, {ID: "a", Label: "关联"}}) {
		t.Fatal(got)
	}
	if len(g.connections("a", "p")) != 0 || len(g.connections("p", "a")) != 0 {
		t.Fatal("a suggestion became a hover path")
	}
	slices.Reverse(f.Board.Links)
	if other := buildTrailGraph(&f).children("a", nil); !slices.Equal(other, expected) {
		t.Fatal("labels changed with import order", other)
	}
}

func TestTrailGraphOrderAndCount(t *testing.T) {
	f := Field{}
	for _, e := range []Entry{
		{ID: "root", Kind: "idea"},
		{ID: "pending", Kind: "goal", At: "2030-01-01"},
		{ID: "old", Kind: "track", At: "2026-01-11"}, {ID: "fresh", Kind: "goal", At: "2026-01-01"},
		{ID: "structural", Kind: "track", At: "2020-01-01"},
		{ID: "note", Kind: "idea", At: "2027-01-07"}, {ID: "work", Kind: "activity", At: "2027-01-10"},
		{ID: "call", Kind: "event", At: "2026-01-01T16:00:00+08:00"}, {ID: "task", Kind: "todo", At: "2026-01-01T10:00:00Z"},
	} {
		f.Board.Entries = append(f.Board.Entries, e)
		if e.ID == "root" {
			continue
		}
		v := "related"
		if e.ID == "structural" {
			v = "part"
		}
		f.Board.Links = append(f.Board.Links, Link{From: "root", To: e.ID, Rel: v, Proposed: e.ID == "pending"})
	}
	f.Board.Links = append(f.Board.Links,
		Link{From: "work", To: "fresh", Rel: "progress"},
		Link{From: "work", To: "old", Rel: "progress", Proposed: true},
	)
	g := buildTrailGraph(&f)
	if got := trailGraphTestIDs(g.children("root", nil)); got != "structural fresh old task call work note pending" {
		t.Fatal("wrong type, relevance, or chronological order", got)
	}
	for _, set := range []map[string]bool{
		nil, {"fresh": true}, {"fresh": false, "missing": true, "pending": true}, {"fresh": true, "structural": true, "task": true, "call": true, "work": true, "note": true, "pending": false, "old": false},
	} {
		clone := maps.Clone(set)
		visible := g.children("root", set)
		n := 0
		for _, edge := range visible {
			if set[edge.ID] {
				t.Fatal("excluded edge remained visible", edge)
			}
			if !edge.Proposed {
				n++
			}
		}
		if n != g.count("root", set) || !maps.Equal(set, clone) {
			t.Fatal("count differs from projection or exclusion map changed", visible, set)
		}
	}
}

func TestTrailGraphLayersAndSharedDestinations(t *testing.T) {
	var f Field
	for _, id := range strings.Fields("root a b c leaf d e pending orphan") {
		f.Board.Entries = append(f.Board.Entries, Entry{ID: id, Kind: "track"})
	}
	pair := func(x, y string) { f.Board.Links = append(f.Board.Links, Link{From: x, To: y, Rel: "related"}) }
	pair("root", "a")
	pair("root", "b")
	pair("a", "b")
	pair("a", "c")
	pair("b", "c")
	pair("a", "leaf")
	pair("leaf", "c")
	pair("c", "d")
	pair("d", "e")
	pair("e", "a")
	f.Board.Links = append(f.Board.Links, Link{From: "a", To: "pending", Rel: "part", Proposed: true}, Link{From: "pending", To: "orphan", Rel: "related"})
	g := buildTrailGraph(&f)
	cases := []struct {
		path   string
		layers []string
	}{
		{"", []string{"a b"}}, {"c", []string{"a b"}}, {"a b c", []string{"a b", "c leaf e"}},
		{"a pending", []string{"a b", "c leaf e"}}, {"a c d", []string{"a b", "c leaf e", "d"}},
		{"a c root", []string{"a b", "c leaf e", "d"}}, {"b c d e a", []string{"a b", "c", "leaf d", "e"}},
	}
	for _, tc := range cases {
		path := strings.Fields(tc.path)
		got := g.layers("root", path)
		if len(got) != len(tc.layers) {
			t.Fatalf("path %s produced %#v", tc.path, got)
		}
		for i, want := range tc.layers {
			if trailGraphTestIDs(got[i]) != want {
				t.Fatalf("path %s at layer %d got %q want %q", tc.path, i, trailGraphTestIDs(got[i]), want)
			}
		}
		if tc.path != strings.Join(path, " ") {
			t.Fatal("projection edited its path")
		}
	}
}

func TestTrailGraphDeepPathAndHotCounts(t *testing.T) {
	const depth = 2048
	var f Field
	path := make([]string, depth)
	for i := 0; i <= depth; i++ {
		id := strconv.Itoa(i)
		f.Board.Entries = append(f.Board.Entries, Entry{ID: id, Kind: "todo"})
		if i > 0 {
			path[i-1] = id
			f.Board.Links = append(f.Board.Links, Link{From: strconv.Itoa(i - 1), To: id, Rel: "part"})
		}
	}
	g := buildTrailGraph(&f)
	layers := g.layers("0", path)
	if len(layers) != depth || trailGraphTestIDs(layers[depth-1]) != path[depth-1] {
		t.Fatal("truncated deep path", len(layers))
	}
	excluded := map[string]bool{"0": true}
	if n := testing.AllocsPerRun(100, func() {
		if g.count("1", excluded) != 1 || g.suggested("0") != "1" {
			panic("invalid expansion")
		}
	}); n != 0 {
		t.Fatalf("unexpected allocations while probing branches: %v", n)
	}
}
