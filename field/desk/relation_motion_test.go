package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestRelationMotionReversible(t *testing.T) {
	h := setup(t)
	h.enter("rust")
	h.settle()
	h.shot("wire-origin")
	h.tt.Key(0, ui.KeyL)
	p := h.relation
	if p == nil || p.motion.reveal >= .38 {
		t.Fatal("no animated entrance")
	}
	h.tt.Advance(76 * time.Millisecond)
	mid := p.motion.reveal
	dest := measureRelation(h.size.X, h.size.Y, false).root
	if mid <= 0 || mid >= 1 || p.motion.shell == dest || p.motion.shell == p.origin {
		t.Fatal("missing moving source", p.motion.shell, dest, p.origin, mid)
	}
	h.shot("wire-mid")
	h.tt.Advance(52 * time.Millisecond)
	h.shot("wire-growing")
	h.settle()
	h.shot("wire-present")
	if p.motion.reveal != 1 || p.motion.shell != dest || !h.tt.Focused("查找关联条目") {
		t.Fatal("branch did not settle", p.motion.reveal)
	}
	h.tt.Key(0, ui.KeyTab)
	h.tt.Advance(32 * time.Millisecond)
	h.tt.Key(ui.Shift, ui.KeyEnter)
	h.tt.Advance(38 * time.Millisecond)
	if p.motion.flip <= 0 || p.motion.flip >= 1 {
		t.Fatal("relationship flipped instantly", p.motion.flip)
	}
	h.shot("wire-arrow")
	h.key(ui.KeyDown)
	if p.motion.flip != 1 {
		t.Fatal(p.motion.flip)
	}
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Advance(96 * time.Millisecond)
	h.shot("wire-return")
	if h.relation != nil || h.relationExit == nil || !h.tt.Focused("calx 原野") {
		t.Fatal("closing scene kept focus or dropped the closing frame")
	}
	for _, hit := range h.hits {
		if strings.HasPrefix(hit.cmd, "relation.") {
			t.Fatalf("retired target still active %+v", hit)
		}
	}
	returning := h.relationExit.motion.reveal
	if !(returning > 0 && returning < 1) {
		t.Fatal(returning)
	}
	h.tt.Key(0, ui.KeyL)
	if h.relationExit != nil || h.relation == nil || abs(h.relation.motion.reveal-returning) > .18 {
		t.Fatal("reversal jumped", returning)
	}
	h.settle()
	h.key(ui.KeyEscape)
	if h.relation != nil || h.relationExit != nil || h.v.ID != "rust" {
		t.Fatal("exit never settled", h.v)
	}
}
func TestRelationMotionChangesAndLight(t *testing.T) {
	a := fresh(now)
	a.field = demo(now)
	a.field.Settings.Theme = "light"
	tt := ui.NewTester(a.mount, 1120, 730)
	defer tt.Close()
	h := harness{a, tt, t}
	h.settle()
	h.enter("mini")
	h.settle()
	h.preview("mini")
	h.settle()
	h.tt.ClickAt(h.pos("link", "mini"))
	h.tt.Advance(103 * time.Millisecond)
	h.shot("wire-panel-light")
	h.settle()
	p := h.relation
	if p == nil || !isLightPalette() {
		t.Fatal("wrong theme or relation mode")
	}
	h.tt.Type("$type:track Rust")
	h.tt.Advance(47 * time.Millisecond)
	h.shot("wire-filter-light")
	h.settle()
	h.shot("wire-light")
	if len(p.motion.candidates) != len(p.rows) {
		t.Fatal("offscreen drawings were retained")
	}
	h.tt.Resize(390, 720)
	h.settle()
	h.shot("wire-phone-light")
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Advance(82 * time.Millisecond)
	h.shot("wire-phone-return")
	h.settle()
	if h.relationExit != nil || h.v.Selected != "mini" || h.pane.W <= 0 {
		t.Fatal("preview did not return after a narrow resize")
	}
}
func TestRelationMotionReduced(t *testing.T) {
	for _, system := range []bool{true, false} {
		h := setup(t)
		h.tt.SetReduceMotion(system)
		h.field.Settings.ReducedMotion = !system
		h.enter("mini")
		h.settle()
		h.tt.Key(0, ui.KeyL)
		if h.relation == nil || h.relation.motion.reveal != 1 {
			t.Fatal("reduced motion still animates the entrance")
		}
		h.tt.Key(0, ui.KeyTab)
		h.tt.Key(ui.Shift, ui.KeyEnter)
		if h.relation.motion.flip != 1 {
			t.Fatal("reduced motion still animates the arrow")
		}
		h.tt.Key(0, ui.KeyEscape)
		if h.relationExit != nil {
			t.Fatal("reduced motion still animates the exit")
		}
	}
	h := setup(t)
	h.enter("mini")
	h.settle()
	h.tt.Key(0, ui.KeyL)
	h.tt.Advance(43 * time.Millisecond)
	h.tt.SetReduceMotion(true)
	h.tt.Frame()
	if h.relation == nil || h.relation.motion.reveal != 1 {
		t.Fatal("system setting did not finish current animation")
	}
}
func TestDirectionMotionLink(t *testing.T) {
	h := setup(t)
	h.openDirections("storage")
	h.settle()
	if err := h.tt.Click("建立关联"); err != nil {
		t.Fatal(err)
	}
	h.tt.Advance(36 * time.Millisecond)
	moving, ok := h.tt.Find("查找要关联的方向")
	if !ok {
		t.Fatal(h.tt.Texts())
	}
	h.shot("direction-link-motion")
	h.settle()
	still, _ := h.tt.Find("查找要关联的方向")
	if moving.X <= still.X {
		t.Fatal("no inline movement", moving, still)
	}
	h.tt.Type("OS101")
	h.settle()
	if err := h.tt.Click("被依赖"); err != nil {
		t.Fatal(err)
	}
	h.tt.Advance(63 * time.Millisecond)
	h.shot("direction-reverse-motion")
	h.settle()
	h.key(ui.KeyEnter)
	if h.directions.form.Peek() != nil {
		t.Fatal(h.tt.Texts())
	}
	h.tt.SetReduceMotion(true)
	if err := h.tt.Click("建立关联"); err != nil {
		t.Fatal(err)
	}
	instant, ok := h.tt.Find("查找要关联的方向")
	if !ok || abs(instant.X-still.X) > .1 {
		t.Fatal("system reduced motion ignored", instant, still)
	}
}
