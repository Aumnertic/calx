package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func checkTrailLayout(t *testing.T, h harness) {
	t.Helper()
	seen := map[string]bool{}
	m := h.work.layout
	if m.trail == nil || !m.branches {
		t.Fatal("no trail")
	}
	for i, item := range m.rows {
		r := item.rect
		if r.X < m.bounds.X-1 || r.X+r.W > m.bounds.X+m.bounds.W+1 || r.W < 1 || r.H < 1 {
			t.Fatalf("out of range %+v / %+v", r, m.bounds)
		}
		if item.node != "" {
			if seen[item.node] {
				t.Fatal("duplicate entity", item.node)
			}
			seen[item.node] = true
		}
		for _, other := range m.rows[:i] {
			s := other.rect
			if max(r.X, s.X) < min(r.X+r.W, s.X+s.W)-.2 && max(r.Y, s.Y) < min(r.Y+r.H, s.Y+s.H)-.2 {
				t.Fatalf("overlap %s %+v with %s %+v", item.ID, r, other.ID, s)
			}
		}
	}
}
func TestTrailExample(t *testing.T) {
	h := canvasRig(t)
	h.tt.Resize(1250, 767)
	h.settle()
	h.do("theme", "")
	original := syncFingerprint(h.field)
	h.enter("review-lines")
	h.tt.Advance(time.Second)
	checkTrailLayout(t, h)
	if !slices.Equal(h.work.layout.trail.route.path, []string{"direction"}) {
		t.Fatal(h.v, h.work.layout.trail)
	}
	for _, id := range []string{"direction", "agent", "restart", "review-goals"} {
		h.pos("row", id)
	}
	h.shot("trail-activity")
	branch := h.pos("trailNext", "restart")
	h.tt.ClickAt(branch)
	h.tt.Advance(95 * time.Millisecond)
	h.shot("trail-more-motion")
	if !h.work.motion.active {
		t.Fatal("missing branch motion")
	}
	h.tt.Advance(time.Second)
	h.shot("trail-more")
	checkTrailLayout(t, h)
	if !slices.Equal(h.v.Trail.path, []string{"direction", "restart"}) {
		t.Fatal(h.v.Trail)
	}
	h.do("trailNext", "exchange")
	h.tt.Advance(time.Second)
	h.shot("trail-four")
	h.pos("row", "exchange-room")
	if !slices.Equal(h.v.Trail.path, []string{"direction", "restart", "exchange"}) {
		t.Fatal(h.v.Trail)
	}
	saved := h.v
	h.do("row", "exchange-list")
	h.key(ui.KeyBackspace)
	if h.v != saved {
		t.Fatal("traversal lost place", saved, h.v)
	}
	h.key(ui.KeyBracketLeft)
	if len(h.v.Trail.path) != 2 {
		t.Fatal("did not fold")
	}
	h.key(ui.KeyBracketRight)
	if h.typing.Peek() || len(h.v.Trail.path) != 3 {
		t.Fatal("did not expand")
	}
	h.do("trailLocate", "review-lines")
	h.tt.Advance(time.Second)
	h.do("trailNext", "direction")
	if len(h.work.layout.trail.levels) != 1 || syncFingerprint(h.field) != original {
		t.Fatal("collapse damaged data")
	}
	h.do("theme", "")
	h.do("trailNext", "direction")
	h.tt.Advance(time.Second)
	h.shot("trail-dark")
	h.do("peek", "agent")
	h.tt.Advance(time.Second)
	h.shot("trail-preview")
	h.key(ui.KeyEscape)
	h.do("row", "direction")
	h.tt.Advance(time.Second)
	h.shot("trail-goal")
	h.do("fold", "")
	if h.work.layout.trail.locations["review-lines"].section != "" {
		t.Fatal("folded activity visible")
	}
}

func TestTrailResponsive(t *testing.T) {
	h := canvasRig(t)
	for _, id := range []string{"cal", "mini", "exchange", "review-lines", "direction", "blog", "review-ui"} {
		h.enter(id)
		for _, size := range [][2]float32{{1280, 820}, {874, 740}, {390, 780}, {320, 555}} {
			h.tt.Resize(size[0], size[1])
			h.tt.Advance(time.Second)
			checkTrailLayout(t, h)
			h.shot(fmt.Sprintf("trail-%s-%d", id, int(size[0])))
		}
	}
}

func TestTrailCardActions(t *testing.T) {
	h := canvasRig(t)
	h.enter("exchange")
	h.tt.Advance(time.Second)
	h.do("toggleDone", "exchange-room")
	if h.field.entry("exchange-room").Status != "done" {
		t.Fatal("missing toggle")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.field.entry("exchange-room").Status == "done" {
		t.Fatal("undo failed")
	}
	h.do("trailDate", "exchange")
	if h.modal.Peek() != "agenda" || day(h.agenda.date) != "2026-12-28" {
		t.Fatal("wrong calendar context", h.modal.Peek())
	}
	h.btn("返回社区换书市集")
	if h.v.ID != "exchange" {
		t.Fatal("return changed context")
	}
	h.do("link", "exchange")
	if h.relation == nil || h.relation.source != "exchange" {
		t.Fatal("wrong picker source")
	}
}

func TestTrailBulkNavigation(t *testing.T) {
	h := canvasRig(t)
	for i := 0; i < 257; i++ {
		id := fmt.Sprintf("insert-%d", i)
		h.field.Board.Entries = append(h.field.Board.Entries, Entry{ID: id, Title: id, Kind: "idea", At: "2026-12-21"})
		h.field.Board.Links = append(h.field.Board.Links, Link{From: id, To: "blog", Rel: "part"})
	}
	h.enter("blog")
	h.tt.Advance(time.Second)
	if n := len(h.work.layout.positions); n != initialNeighbors {
		t.Fatal(n)
	}
	h.do("trailMore", "blog\x00idea")
	if n := len(h.work.layout.positions); n != initialNeighbors+12 {
		t.Fatal(n)
	}
	h.tt.Resize(380, 622)
	h.settle()
	for range 15 {
		h.key(ui.KeyDown)
	}
	if h.v.Scroll <= 0 {
		t.Fatal("selection did not follow the keyboard")
	}
	h.key(ui.KeyEnter)
	if h.v.ID == "blog" {
		t.Fatal("cannot enter late neighbor")
	}
}

func TestTrailAndCalendarFrames(t *testing.T) {
	h := canvasRig(t)
	run := h.recordFrames("CAL_TRAIL_FRAMES")
	click := func(cmd, id string, n int) {
		p := h.pos(cmd, id)
		h.tt.MoveTo(p)
		run(7)
		h.tt.ClickAt(p)
		h.tt.MoveTo(ui.Point{})
		run(n)
	}
	key := func(k ui.Key, n int) { h.tt.Key(0, k); run(n) }
	run(26)
	click("directions", "direction", 64)
	key(ui.KeyEscape, 45)
	click("agenda", "", 68)
	key(ui.KeyM, 49)
	key(ui.KeyEscape, 45)
	click("theme", "", 45)
	click("spotlight", "review-lines", 92)
	click("trailNext", "restart", 72)
	click("trailNext", "exchange", 67)
	if len(h.v.Trail.path) != 3 {
		t.Fatal(h.v.Trail)
	}
	click("peek", "exchange-list", 61)
	key(ui.KeyEscape, 40)
	click("trailLocate", "review-lines", 49)
	click("trailNext", "direction", 49)
	key(ui.KeyBackspace, 45)
	click("agenda", "", 59)
	key(ui.KeyD, 45)
	key(ui.KeyEscape, 50)
	if h.modal.Peek() != "" || h.v.Day != "2026-12-26" {
		t.Fatal(h.v, h.modal.Peek())
	}
}
func TestEditorInteractionFrames(t *testing.T) {
	h := canvasRig(t)
	run := h.recordFrames("CAL_WRITING_FRAMES")
	run(21)
	h.tt.ClickAt(h.pos("spotlight", "review-lines"))
	run(51)
	h.tt.Key(ui.Shift, ui.KeyE)
	run(63)
	if h.modal.Peek() != "textEntry" {
		t.Fatal(h.modal.Peek())
	}
	h.tt.Key(ui.Ctrl, ui.KeyEnd)
	run(10)
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Key(0, ui.KeyEnter)
	run(16)
	h.tt.Type("/")
	run(42)
	h.tt.Type("待")
	run(34)
	if _, ok := h.tt.Find("插入待办"); !ok {
		t.Fatal("no slash command")
	}
	h.tt.Key(0, ui.KeyEnter)
	run(22)
	for _, part := range []string{"整理", "这一周", "的", "笔记"} {
		h.tt.Type(part)
		run(10)
	}
	h.tt.Key(0, ui.KeyEnter)
	run(10)
	for _, part := range []string{"选出", "下周", "的", "阅读", "主题"} {
		h.tt.Type(part)
		run(8)
	}
	run(20)
	for range 4 {
		h.tt.Key(ui.Shift, ui.KeyLeft)
		run(3)
	}
	run(44)
	if err := h.tt.Click("选区粗体"); err != nil {
		t.Fatal(err)
	}
	run(39)
	h.tt.Key(0, ui.KeyEscape)
	run(20)
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	run(62)
	if _, ok := h.tt.Find("实时预览栏"); !ok {
		t.Fatal("missing live preview")
	}
	h.tt.Key(0, ui.KeyEscape)
	run(43)
	h.tt.Key(ui.Cmd, ui.KeyS)
	run(55)
	if h.modal.Peek() != "" || h.v.ID != "review-lines" {
		t.Fatal(h.v, h.modal.Peek())
	}
}
