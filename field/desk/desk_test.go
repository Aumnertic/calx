package main

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

var now = parseDay("2026-12-26")

func TestQueryAndPlacement(t *testing.T) {
	a := fresh(now)
	a.field = demo(now)
	f := &a.field
	q := f.collection("learn").Query
	q.Exclude = []string{"mini"}
	q.Include = []string{"rust", "wal"}
	if got := f.run(q, "默认顺序", now, now); !slices.Equal(got, []string{"os", "course", "rust", "eng", "wal"}) {
		t.Fatal(got)
	}
	f.entry("blog").Group = "study"
	if n := len(f.run(q, "", now, now)); n != 6 {
		t.Fatalf("dynamic rule lost new match: %d", n)
	}
	q = Query{Kind: "manual", Include: []string{"mini", "blog"}}
	if got := f.run(q, "名称顺序", now, now); !slices.Equal(got, []string{"blog", "mini"}) {
		t.Fatal(got)
	}
	if f.activityCount("mini", now) != 3 || f.activityCount("os", now) != 0 {
		t.Fatal("wrong week")
	}
	f.link("guard", "mini", "related")
	if f.activityCount("mini", now) != 3 {
		t.Fatal("multiple links double-counted")
	}
	if f.link("rust", "mini", "requires") {
		t.Fatal("circular dependency")
	}
	week := f.card("week", "learn")
	f.collection("learn").Projection = "摘要"
	if a.materialize(*week).Projection != "本周次数" || a.materialize(*f.card("field", "learn")).Projection != "摘要" {
		t.Fatal("card override leaked")
	}
	f.setCard("field", "learn", false)
	if f.card("field", "learn") != nil || f.card("week", "learn") == nil || f.collection("learn") == nil {
		t.Fatal("removing card deleted collection")
	}
	raw, _ := json.Marshal(f)
	restored, err := decode(raw)
	if err != nil || restored.entry("mini") == nil || restored.card("week", "learn").Projection != "本周次数" {
		t.Fatal("round-trip", err)
	}
	old, err := os.ReadFile("../sample.json")
	if err != nil {
		t.Fatal(err)
	}
	if imported, err := importBoard(old); err == nil {
		if imported.card("field", "active") == nil || len(imported.run(imported.collection("active").Query, "", now, now)) != 12 {
			t.Fatal("legacy tracks are missing")
		}
	} else {
		t.Fatal(err)
	}
	if _, err = decode([]byte("{}")); err == nil {
		t.Fatal("accepted corrupt backup")
	}
}

type harness struct {
	*state
	tt *ui.Tester
	t  *testing.T
}

func setup(t *testing.T) harness {
	a := fresh(now)
	a.field = demo(now)
	tt := ui.NewTester(a.mount, 1410, 920)
	tt.Frame()
	t.Cleanup(func() {
		if v := tt.Untracked(); len(v) != 0 {
			t.Errorf("untracked: %v", v)
		}
		tt.Close()
	})
	return harness{a, tt, t}
}
func (h harness) pos(cmd, id string) ui.Point {
	h.t.Helper()
	for _, r := range h.hits {
		p := mid(r.rect)
		if r.cmd == cmd && r.id == id && h.at(p) == r {
			return ui.Point{X: p.X, Y: p.Y}
		}
	}
	h.t.Fatalf("missing action %s %s on %+v", cmd, id, h.v)
	return ui.Point{}
}
func (h harness) settle()           { h.tt.Advance(350 * time.Millisecond); h.tt.Frame() }
func (h harness) do(cmd, id string) { h.t.Helper(); h.tt.ClickAt(h.pos(cmd, id)); h.settle() }
func (h harness) btn(name string) {
	h.t.Helper()
	if err := h.tt.Click(name); err != nil {
		h.t.Fatal(err)
	}
	h.settle()
}
func (h harness) key(k ui.Key) { h.tt.Key(0, k); h.settle() }
func (h harness) shot(name string) {
	if d := os.Getenv("DESK_SHOTS"); d != "" {
		f, err := os.Create(filepath.Join(d, name+".png"))
		if err != nil {
			h.t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, h.tt.Image()); err != nil {
			h.t.Fatal(err)
		}
	}
}
func TestExplore(t *testing.T) {
	h := setup(t)
	h.shot("native")
	h.do("open", "learn")
	h.do("peek", "mini")
	if h.v.Selected != "mini" || h.v.Page != "collection" {
		t.Fatal("preview changed field")
	}
	h.key(ui.KeyEnter)
	if h.v.Page != "entity" || h.v.ID != "mini" {
		t.Fatal(h.v)
	}
	h.do("fold", "")
	h.do("peek", "wal")
	if h.v.ID != "mini" || h.v.Selected != "wal" || !h.v.Fold {
		t.Fatal("target changed on preview", h.v)
	}
	before := h.v
	p := h.pos("row", "wal")
	h.tt.Press(p, ui.Alt)
	h.tt.Release(p)
	h.settle()
	if h.v.Page != "focus" || h.v.ID != "wal" {
		t.Fatal(h.v)
	}
	h.key(ui.KeyP)
	h.do("row", "indexer")
	if !slices.Equal(h.pins, []string{"wal"}) || h.v.ID != "indexer" || !slices.ContainsFunc(h.blocksCache, func(b block) bool { return b.Special == "compare" }) {
		t.Fatal(h.pins, h.v)
	}
	h.key(ui.KeyBackspace)
	if h.v.ID != "wal" {
		t.Fatal(h.v)
	}
	h.key(ui.KeyEscape)
	if h.v != before || h.origin != nil || len(h.pins) > 0 {
		t.Fatal("focus leaked", h.v, before)
	}
	h.key(ui.Key0)
	h.do("open", "community")
	target := h.pos("row", "indexer")
	h.tt.ClickAt(target)
	h.tt.ClickCount(target, 2)
	h.settle()
	if h.v.Page != "entity" || h.v.ID != "indexer" {
		t.Fatal("lost click on reflow", h.v)
	}
}
func TestCollectionEditor(t *testing.T) {
	h := setup(t)
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyN)
	h.settle()
	h.tt.Compose("学", 1)
	h.tt.Type("学习札记")
	h.btn("学习")
	h.btn("手动成员")
	h.btn("梳理 Freeze 和 Flush 的锁周期")
	h.btn("显示与位置")
	h.btn("本周")
	h.btn("收藏")
	h.btn("摘要")
	h.btn("保存集合")
	if h.v.Page != "collection" {
		t.Fatal(h.v, h.modal.Peek())
	}
	id := h.v.ID
	c := h.field.collection(id)
	if !c.Star || c.Title != "学习札记" || c.Projection != "摘要" || c.Query.Group != "study" || !slices.Contains(c.Query.Include, "guard") || h.field.card("week", id) == nil {
		t.Fatalf("%+v", c)
	}
	h.key(ui.Key0)
	h.key(ui.KeySlash)
	h.tt.Type("学习札记")
	h.key(ui.KeyEnter)
	if h.v.Page != "collection" || h.v.ID != id {
		t.Fatal("search", h.v)
	}
	h.key(ui.Key0)
	h.do("menu", "learn")
	h.do("custom", "learn")
	h.btn("简洁")
	h.btn("名称顺序")
	h.btn("应用到这张卡")
	if h.field.card("field", "learn").Projection != "简洁" || h.field.card("week", "learn").Projection != "本周次数" || h.field.collection("learn").Projection != "进度" {
		t.Fatal("overrides")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	if h.field.card("field", "learn").Projection != "" {
		t.Fatal("undo")
	}
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if h.field.card("field", "learn").Projection != "简洁" {
		t.Fatal("redo")
	}
}
func TestNotesAndRelations(t *testing.T) {
	h := setup(t)
	h.tt.Key(ui.Cmd, ui.KeyN)
	h.settle()
	h.tt.Type("恢复记录")
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "discard" {
		t.Fatal(h.modal.Peek())
	}
	h.btn("继续编辑")
	h.btn("保存条目")
	id := h.v.Selected
	if h.field.entry(id).Title != "恢复记录" {
		t.Fatal("note lost")
	}
	h.key(ui.KeyL)
	h.tt.Type("Mini-KV")
	h.settle()
	h.do("relation.pick", "0")
	h.do("relation.verb", "inspired")
	h.do("relation.confirm", "")
	if len(h.field.adjacent(id)) != 1 {
		t.Fatal("missing link")
	}
	h.key(ui.KeyT)
	h.do("view", "week")
	h.do("week", "")
	h.btn("带入暂存的 1 条")
	h.btn("保存手记")
	if !strings.Contains(h.field.Board.Periods[weekKey(now)].Reflection, "恢复记录") {
		t.Fatal("weekly draft")
	}
	h.do("next", "")
	if weekKey(h.v.Week) != "week/2026-12-28" {
		t.Fatal(h.v)
	}
	h.key(ui.KeySlash)
	h.tt.Type("调试线索")
	h.key(ui.KeyEnter)
	if h.v.ID != "sensitivity" {
		t.Fatal("search")
	}
	h.do("proposal", "rust")
	h.do("relation.confirm", "")
	if slices.ContainsFunc(h.field.adjacent("sensitivity"), func(a Adj) bool { return a.Suggested }) {
		t.Fatal("not accepted")
	}
}
func TestResponsive(t *testing.T) {
	h := setup(t)
	for _, w := range []float32{320, 390, 745, 862, 1024, 1280, 1410} {
		h.tt.Resize(w, 790)
		h.settle()
		for _, id := range []string{"shelf", "stars", "week", "field"} {
			if id == "stars" && w >= 750 {
				h.do("shelf", "stars")
			}
			h.do("view", id)
			for _, hit := range h.hits {
				if hit.rect.X < -1 || hit.rect.X+hit.rect.W > w+1 {
					t.Errorf("overflow at %v: %+v", w, hit)
				}
			}
		}
		h.do("open", "learn")
		h.do("peek", "mini")
		h.do("focus", "mini")
		h.key(ui.KeyEscape)
		h.do("paneClose", "")
	}
	h.tt.Resize(520, 470)
	h.settle()
	h.do("view", "shelf")
	h.do("open", "learn")
	h.tt.Scroll(ui.Point{X: 325, Y: 295}, 0, 253)
	h.settle()
	if h.v.Scroll == 0 {
		t.Fatal("did not scroll")
	}
	old := h.v
	for _, x := range h.hits {
		if x.cmd == "row" && x.rect.H > 20 {
			p := h.pos("row", x.id)
			h.tt.Press(p, ui.Alt)
			h.tt.Release(p)
			break
		}
	}
	if h.origin == nil {
		t.Fatal("focus")
	}
	h.key(ui.KeyEscape)
	if h.v != old {
		t.Fatal("lost scroll", h.v, old)
	}
}
