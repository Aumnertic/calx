package main

import (
	"encoding/json"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestViewTransforms(t *testing.T) {
	mid, at := Pt{620, 390}, Pt{821, 624}
	c := Camera{Pt{-300, 105}, .9}
	want := c.world(at, mid)
	for _, k := range []float32{1.2, 1.4, .67, .1, 13} {
		c.zoomAt(k, at, mid)
		if d := c.screen(want, mid).sub(at).length(); d > .001 {
			t.Errorf("cursor drift: %v", d)
		}
	}
}
func TestGraphAndDates(t *testing.T) {
	d := parseDay("2026-12-26")
	f := demo(d)
	if weekKey(d.AddDate(0, 0, 6)) != "week/2026-12-28" {
		t.Fatal("ISO week")
	}
	if len(f.waiting(d)) != 3 {
		t.Fatal(f.waiting(d))
	}
	if f.reason(*f.entry("os"), d) == "" {
		t.Fatal("missing inactivity")
	}
	f.entry("os").Review = day(d.AddDate(0, 0, 5))
	if len(f.waiting(d)) != 2 {
		t.Fatal("snooze had no effect")
	}
	if !f.link("a", "b", "requires") || f.link("b", "a", "requires") {
		t.Fatal("cyclic dependency")
	}
	if !f.link("a", "b", "related") || f.link("b", "a", "related") {
		t.Fatal("repeated undirected edge")
	}
	raw, _ := json.Marshal(f.Board)
	round, err := importBoard(raw)
	if err != nil || len(f.Board.Links) != len(round.Board.Links) {
		t.Fatal(err)
	}
}
func writeShot(t *testing.T, tt *ui.Tester, tag string) {
	if os.Getenv("FIELD_SHOTS") == "" {
		return
	}
	f, err := os.Create(os.Getenv("FIELD_SHOTS") + "/" + tag + ".png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
}
func point(p Pt) ui.Point { return ui.Point{X: p.X, Y: p.Y} }
func TestFieldNative(t *testing.T) {
	a := fresh(parseDay("2026-12-26"))
	tt := ui.NewTester(a.mount, 1380, 880)
	defer tt.Close()
	tt.Frame()
	writeShot(t, tt, "native")
	card := func(id string) ui.Point { return point(a.pos(a.scene.find(id).P)) }
	tt.Drag(card("mini"), ui.Point{X: 205, Y: 345})
	pos, ok := a.field.Placed["mini"]
	if !ok {
		t.Fatal("move was not saved")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if _, ok = a.field.Placed["mini"]; ok {
		t.Fatal("undo")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if pos != a.field.Placed["mini"] {
		t.Fatal("redo")
	}
	tt.Drag(ui.Point{X: 43, Y: 359}, ui.Point{X: 120, Y: 390})
	before := a.view
	tt.ClickAt(card("mini"))
	tt.ClickCount(card("mini"), 2)
	tt.Advance(time.Millisecond * 350)
	if a.view.Lens.ID != "mini" {
		t.Fatal("focus", a.view)
	}
	tt.Key(0, ui.KeyEscape)
	if a.view.Cam != before.Cam || a.field.Placed["mini"] != pos {
		t.Fatal("lost position", a.view)
	}
	tt.Advance(time.Millisecond * 350)
	tt.ClickAt(card("guide"))
	tt.Key(0, ui.KeyT)
	if len(a.field.Tray) != 1 {
		t.Fatal("stage")
	}
	tt.Key(0, ui.KeyN)
	tt.Compose("灵", 1)
	tt.Type("灵感记录")
	if a.input.Peek() != "灵感记录" {
		t.Fatal("composition", a.input.Peek())
	}
	click(t, tt, "保存")
	id := a.view.Selected
	if e := a.field.entry(id); e == nil || e.Title != "灵感记录" {
		t.Fatal("create", id)
	}
	tt.Key(0, ui.KeyL)
	tt.ClickAt(card("guide"))
	click(t, tt, "灵感来自")
	if len(a.field.adjacent(id)) != 1 {
		t.Fatal("edge")
	}
	tt.Key(0, ui.KeySlash)
	tt.Type("调试线索")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(400 * time.Millisecond)
	if a.view.Lens.ID != "sensitivity" {
		t.Fatal("search and focus", a.view, a.input.Peek())
	}
	tt.Key(0, ui.Key0)
	tt.Advance(time.Second)
	tt.ClickAt(card(hub))
	tt.ClickCount(card(hub), 2)
	if a.modal.Peek() != "week" {
		t.Fatalf("expected week editor; point=%v hit=%+v", card(hub), a.at(a.pos(a.scene.find(hub).P)))
	}
	click(t, tt, "带入暂存的 1 条")
	click(t, tt, "保存手记")
	if !strings.Contains(a.field.Board.Periods[weekKey(a.week)].Reflection, "文档共写营") {
		t.Fatal("tray to journal")
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Fatal("untracked", u)
	}
}

func TestTrayAndSuggestions(t *testing.T) {
	a := fresh(parseDay("2026-12-26"))
	tt := ui.NewTester(a.mount, 1280, 800)
	defer tt.Close()
	tt.Frame()
	pos := func(id string) ui.Point { return point(a.pos(a.scene.find(id).P)) }
	start := pos("mini")
	tt.Drag(start, pos(hub))
	tt.Advance(300 * time.Millisecond)
	if len(a.field.Tray) != 1 || pos("mini") != start {
		t.Fatal("staging moved original", a.field.Tray)
	}
	tt.Drag(start, pos(hub))
	if len(a.field.Tray) != 1 || pos("mini") != start {
		t.Fatal("staging twice is not idempotent")
	}
	tt.ClickAt(pos("sensitivity"))
	tt.Key(0, ui.KeyEnter)
	tt.Advance(400 * time.Millisecond)
	suggest := func() hit {
		for _, h := range a.hits {
			if h.cmd == "proposal" {
				return h
			}
		}
		return hit{}
	}
	button := suggest()
	if button.cmd == "" {
		t.Fatal("missing relation proposal")
	}
	tt.ClickAt(point(mid(button.rect)))
	click(t, tt, "确认关联")
	if suggest().cmd != "" {
		t.Fatal("proposal remained")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if suggest().cmd == "" {
		t.Fatal("proposal not restored on undo")
	}
}

func TestDraftAndLocate(t *testing.T) {
	a := fresh(parseDay("2026-12-26"))
	tt := ui.NewTester(a.mount, 1280, 820)
	defer tt.Close()
	tt.Key(0, ui.KeyN)
	tt.Type("先留着这个想法")
	tt.Key(0, ui.KeyEscape)
	if a.modal.Peek() != "discard" {
		t.Fatal("lost unsaved draft")
	}
	click(t, tt, "继续编辑")
	if a.input.Peek() != "先留着这个想法" {
		t.Fatal("did not recover draft")
	}
	click(t, tt, "保存")
	tt.Key(0, ui.KeySlash)
	tt.Type("英语")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(400 * time.Millisecond)
	tt.ClickAt(ui.Point{X: 640, Y: 44})
	if a.view.Selected != "eng" || a.view.Cam.Center != a.scene.find("eng").P {
		t.Fatal("did not locate original", a.view)
	}
}
