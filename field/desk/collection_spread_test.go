package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Exercise the same fixed coordinate paths used by the published Web test.
// Keep them independent of hit lookup by ID: a translated control must not
// steal the click which used to enter a row.
func TestCollectionSpreadWebTargets(t *testing.T) {
	h := canvasRig(t)
	point := func(x, y float32, cmd, id string) {
		t.Helper()
		if got := h.at(Pt{x, y}); got.cmd != cmd || got.id != id {
			t.Fatalf("at %v %v wanted %s %s, got %+v", x, y, cmd, id, got)
		}
	}
	for _, tc := range []struct {
		homeY, x, y     float32
		id, cmd, target string
	}{
		{565, 797, 480, "goals", "row", "restart"},
		{665, 1061, 328, "personal", "peek", "cal"},
		{417, 799, 154, "learn", "row", "mini"},
		{514, 796, 237, "community", "row", "indexer"},
	} {
		h.settle()
		h.tt.ClickAt(ui.Point{X: 933, Y: tc.homeY})
		h.tt.Advance(790 * time.Millisecond)
		if h.v.Page != "collection" || h.v.ID != tc.id {
			t.Fatalf("directory at %v opened %+v", tc.homeY, h.v)
		}
		point(tc.x, tc.y, tc.cmd, tc.target)
		h.shot("spread-" + tc.id)
		if tc.id == "learn" {
			point(806, 147, "row", "mini")
			point(788, 275, "row", "os")
		}
		h.key(ui.KeyBackspace)
	}
}

func TestCollectionSpreadTypesAndActions(t *testing.T) {
	h := canvasRig(t)
	h.settle()
	for _, id := range []string{"recent", "ideas", "todos", "events"} {
		h.visit("collection", id)
		h.settle()
		h.shot("spread-" + id)
		h.pos("star", id)
		h.pos("menu", id)
		h.pos("addIn", id)
		if id == "todos" {
			h.do("toggleDone", "exchange-list")
			if h.field.entry("exchange-list").Status != "done" || slices.Contains(h.visibleIDs(), "exchange-list") {
				t.Fatal("completed task did not leave the active query")
			}
			h.tt.Key(ui.Cmd, ui.KeyZ)
			h.settle()
			if h.field.entry("exchange-list").Status != "" {
				t.Fatal("completion did not undo")
			}
		}
		if id == "events" {
			h.do("addIn", "events")
			if h.modal.Peek() != "schedule" || h.agenda.createIn != "events" {
				t.Fatalf("new event lost its collection, %q", h.modal.Peek())
			}
			h.key(ui.KeyEscape)
			h.key(ui.KeyEscape)
		}
		h.key(ui.KeyBackspace)
	}
}
func TestCollectionSpreadNarrowAndLight(t *testing.T) {
	h := setup(t)
	h.do("open", "learn")
	h.shot("spread-progress")
	h.pos("day", "2026-12-22/os")
	h.do("peek", "mini")
	h.shot("spread-preview")
	h.key(ui.KeyEscape)
	h.tt.Resize(390, 844)
	h.settle()
	h.shot("spread-narrow")
	h.do("writePage", "mini")
	if h.modal.Peek() != "textEntry" {
		t.Fatal("writer inaccessible on phone")
	}
	h.key(ui.KeyEscape)
	h.tt.Resize(320, 590)
	h.settle()
	h.shot("spread-small")
	h.pos("peek", "mini")
	h.pos("day", "2026-12-22/os")
	h.key(ui.KeyBackspace)
	h.tt.Resize(1280, 808)
	h.settle()
	h.useTheme(true)
	h.settle()
	h.do("open", "learn")
	h.shot("spread-light")
	h.key(ui.KeyBackspace)
	h.do("open", "recent")
	h.shot("spread-dates-light")
}
func TestCollectionSpreadMeaning(t *testing.T) {
	a := fresh(now)
	c := &Collection{ID: "custom", Title: "自选", Query: Query{Kind: "manual"}}
	if got := a.collectionCaption(c); !strings.Contains(got, "手动") {
		t.Fatal(got)
	}
	c.Query = Query{Scope: "weekly", Expression: "$type:activity $related:@mini"}
	if label := a.collectionCaption(c); !strings.Contains(label, "活动") || !strings.Contains(label, "Mini-KV") || !strings.Contains(label, "12.21") {
		t.Fatal("lost query constraints", label)
	}
}
