package main

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func canvasRig(t *testing.T) harness {
	a := fresh(now)
	tt := ui.NewTester(a.mount, 1350, 860)
	tt.Frame()
	t.Cleanup(func() {
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("untracked: %v", u)
		}
		tt.Close()
	})
	return harness{a, tt, t}
}
func (h harness) noEntityHits() {
	h.t.Helper()
	for _, r := range h.hits {
		if r.cmd == "row" || r.cmd == "day" || r.cmd == "peek" {
			h.t.Fatalf("directory leaked entry %+v", r)
		}
	}
}
func (h harness) checkBranches() {
	h.t.Helper()
	if !h.work.layout.branches || len(h.work.layout.rows) < 2 {
		h.t.Fatalf("missing subject/branches %+v", h.v)
	}
	for _, r := range h.hits {
		if r.cmd == "search" || r.cmd == "query.field" || r.cmd == "query.key" {
			h.t.Fatalf("canvas contains search bar %+v", r)
		}
	}
}

func TestDirectoryAndEachBranch(t *testing.T) {
	h := canvasRig(t)
	for _, group := range h.field.Views["field"] {
		h.noEntityHits()
		h.do("open", group.ID)
		h.checkBranches()
		if h.v.ID != group.ID || h.v.Page != "collection" {
			t.Fatal(h.v)
		}
		m := h.work.layout
		if len(m.positions) != len(h.blocksCache[0].IDs) {
			t.Fatal("one card per member")
		}
		for _, node := range m.rows[1:] {
			if node.rect.X <= m.rows[0].rect.X+m.rows[0].rect.W {
				t.Fatal("members must be right of the parent", node)
			}
		}
		if len(m.positions) > 0 {
			id := m.positions[0].ID
			h.do("peek", id)
			if h.v.ID != group.ID || h.v.Selected != id {
				t.Fatal(h.v)
			}
			h.key(ui.KeyEscape)
			h.do("row", id)
			h.checkBranches()
			if h.v.ID != id || h.v.Page != "entity" || h.v.Selected != "" {
				t.Fatal(h.v)
			}
			h.key(ui.KeyBackspace)
			if h.v.ID != group.ID {
				t.Fatal("lost parent")
			}
		}
		h.key(ui.KeyBackspace)
	}
	h.tt.Key(ui.Cmd, ui.KeyL)
	h.settle()
	h.noEntityHits()
	h.key(ui.KeyDown)
	h.key(ui.KeyEnter)
	if h.v.ID != "learn" {
		t.Fatal("keyboard did not open first collection", h.v)
	}
}

func TestCanvasPanBackAndProjection(t *testing.T) {
	h := canvasRig(t)
	h.field.card("field", "learn").Sort = "名称顺序"
	h.field.card("field", "learn").Projection = "本周次数"
	h.do("open", "learn")
	first := h.work.layout.rows[1]
	if first.node != "course" || first.Projection != "本周次数" {
		t.Fatal(first)
	}
	h.tt.Drag(ui.Point{X: 210, Y: 210}, ui.Point{X: 261, Y: 235})
	h.settle()
	if h.v.Pan != (Pt{51, 25}) {
		t.Fatal(h.v)
	}
	h.do("row", "mini")
	h.do("row", "rust")
	h.do("row", "mini")
	if h.v.Page != "entity" || h.v.ID != "mini" || len(h.history) != 4 {
		t.Fatal("cycles should remain one hop", h.v, h.history)
	}
	h.key(ui.KeyBackspace)
	h.key(ui.KeyBackspace)
	h.key(ui.KeyBackspace)
	if h.v.ID != "learn" || h.v.Pan != (Pt{51, 25}) {
		t.Fatal("pan did not survive navigation", h.v)
	}
	h.do("recenter", "")
	if h.v.Pan != (Pt{}) {
		t.Fatal(h.v)
	}
}

func TestSceneInterruptRestoreAndSettle(t *testing.T) {
	h := canvasRig(t)
	m := &h.work.motion
	key := cardKey{id: "goals", scope: "group"}
	start := m.cards[key]
	baseline := start.rect
	h.tt.ClickAt(h.pos("open", "goals"))
	if start != m.cards[key] || start.rect == start.goal || start.rect == baseline {
		t.Fatal("first frame jumped or did not move", start.rect, start.goal, baseline)
	}
	h.tt.Advance(62 * time.Millisecond)
	before := start.flight
	if !m.active || start.alpha != 1 {
		t.Fatal("lost shared group")
	}
	h.tt.Key(0, ui.KeyBackspace)
	// The group now crosses the window from the right-hand index. Check
	// the analytical continuation at its real velocity, rather than a
	// fixed pixel distance that depends on the previous column width.
	expected := before
	expected.move(spring(m.dt, sceneMotion), baseline)
	if start.flight != expected {
		t.Fatal("discontinuity", before, expected, start.flight)
	}
	for range 4 {
		h.tt.ClickAt(h.pos("open", "goals"))
		h.tt.Advance(47 * time.Millisecond)
		h.tt.Key(0, ui.KeyBackspace)
	}
	h.tt.Advance(time.Second)
	if m.active || len(m.cards) != 6 || start.rect != baseline {
		t.Fatal("animation failed to sleep", m.active, len(m.cards), start.rect, baseline)
	}
	h.noEntityHits()
	h.tt.ClickAt(h.pos("open", "goals"))
	h.tt.Advance(142 * time.Millisecond)
	p := h.pos("row", "restart")
	h.tt.ClickAt(p)
	h.tt.Advance(time.Second)
	if h.v.ID != "restart" || m.active {
		t.Fatal("animated geometry and input diverged", h.v)
	}
}

func TestMotionAtRefreshRates(t *testing.T) {
	sample := func(hz int) (float32, float32) {
		var x, v float32
		step := spring(time.Second/time.Duration(hz), sceneMotion)
		for range hz / 4 {
			x, v = step.advance(x, v, 310)
		}
		turn := x
		for range hz / 4 {
			x, v = step.advance(x, v, -145)
		}
		return turn, x
	}
	a, b := sample(60)
	c, d := sample(120)
	if abs(a-c) > .01 || abs(b-d) > .01 {
		t.Fatal("frame rate changed the trajectory", a, b, c, d)
	}
}
func TestReducedMotionAndInstantHits(t *testing.T) {
	for _, system := range []bool{true, false} {
		h := canvasRig(t)
		h.tt.SetReduceMotion(system)
		h.field.Settings.ReducedMotion = !system
		h.tt.ClickAt(h.pos("open", "learn"))
		h.checkBranches()
		h.tt.ClickAt(h.pos("peek", "mini"))
		m := &h.work.motion
		if m.active || m.panelVisible != 1 || h.v.Selected != "mini" {
			t.Fatal("motion still enabled", system, m.active, m.panelVisible)
		}
		h.tt.ClickAt(h.pos("paneClose", ""))
		if m.panelVisible != 0 || m.active || slices.ContainsFunc(m.order, func(c *liveCard) bool { return c.alpha != 1 || c.rect != c.goal || c.exit }) {
			t.Fatal("expected direct placement")
		}
	}
}
func TestWheelAndDirectScroll(t *testing.T) {
	h := canvasRig(t)
	h.tt.Resize(490, 420)
	h.settle()
	h.do("open", "learn")
	h.tt.Advance(time.Second)
	m := &h.work.motion
	y := m.order[1].rect.Y
	h.tt.SendScroll(ui.Point{X: 230, Y: 270}, ui.ScrollEvent{DY: 140})
	if m.wheelOffset <= 0 || h.v.Scroll <= 0 || m.order[1].rect.Y >= y || m.order[1].rect.Y <= y-h.v.Scroll {
		t.Fatal("wheel jumped", y, m.order[1].rect.Y, m.wheelOffset, h.v)
	}
	h.tt.Advance(time.Second)
	if m.active || m.wheelOffset != 0 || math.Abs(float64(m.order[1].rect.Y-y+h.v.Scroll)) > 1 {
		t.Fatal("wheel still moving", m.wheelOffset)
	}
	h.tt.Scroll(ui.Point{X: 230, Y: 270}, 0, -60)
	if m.wheelOffset != 0 || h.v.Scroll != 80 || abs(m.order[1].rect.Y-y+80) > 1 {
		t.Fatal("precise scroll should follow the fingers", m.wheelOffset, h.v.Scroll)
	}
	h.tt.Key(ui.Cmd, ui.Key0)
	h.settle()
	h.tt.Key(ui.Cmd, ui.KeyL)
	h.settle()
	h.tt.Resize(390, 320)
	h.settle()
	h.tt.SendScroll(ui.Point{X: 160, Y: 230}, ui.ScrollEvent{DY: 112})
	if m.bar.rect.Y > h.work.layout.bounds.Y+15 {
		t.Fatal("pinned query bar moved during wheel travel", m.bar.rect)
	}
}

// Save optional deterministic frames of the real view for visual review.
// The normal test path never writes to disk or touches the local profile.
func (h harness) recordFrames(key string) func(int) {
	t := h.t
	dir := os.Getenv(key)
	i := 0
	return func(n int) {
		for range n {
			h.tt.Frame()
			if dir == "" {
				continue
			}
			path := filepath.Join(dir, fmt.Sprintf("%04d.png", i))
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			enc := png.Encoder{CompressionLevel: png.BestSpeed}
			err = enc.Encode(f, h.tt.Image())
			if err != nil {
				t.Fatal(err)
			}
			if err = f.Close(); err != nil {
				t.Fatal(err)
			}
			i++
		}
	}
}

func TestFieldNavigationFrames(t *testing.T) {
	h := canvasRig(t)
	run := h.recordFrames("CAL_FRAMES")
	selectCard := func(cmd, id string) {
		p := h.pos(cmd, id)
		h.tt.MoveTo(p)
		run(6)
		h.tt.ClickAt(p)
		h.tt.MoveTo(ui.Point{})
		run(54)
	}
	run(24)
	selectCard("open", "goals")
	selectCard("row", "restart")
	selectCard("row", "exchange")
	h.tt.Key(ui.Shift, ui.KeyE)
	run(62)
	if h.modal.Peek() != "textEntry" {
		t.Fatalf("editor did not open: %s", h.modal.Peek())
	}
	h.tt.Key(0, ui.KeyEscape)
	run(46)
	selectCard("peek", "exchange-list")
	h.tt.Key(0, ui.KeyEscape)
	run(30)
	h.tt.Key(0, ui.KeyBackspace)
	run(39)
	h.tt.Key(0, ui.KeyBackspace)
	run(39)
	h.tt.Key(0, ui.KeyBackspace)
	run(52)
	h.noEntityHits()
	if h.v.Page != "field" {
		t.Fatal(h.v)
	}
	selectCard("agenda", "")
	h.tt.Key(0, ui.KeyM)
	run(47)
	h.tt.Key(0, ui.KeyW)
	run(32)
	if err := h.tt.Click("下一周"); err != nil {
		t.Fatal(err)
	}
	run(40)
	from := calendarPoint(h, "新建 2026-12-30 13:30 日程")
	to := calendarPoint(h, "新建 2026-12-30 16:30 日程")
	h.tt.PressButton(from, 0, 1)
	for i := 1; i <= 25; i++ {
		h.tt.MoveTo(ui.Point{X: from.X + (to.X-from.X)*float32(i)/25, Y: from.Y})
		run(1)
	}
	run(15)
	h.tt.ReleaseButton(to, 0)
	run(46)
	for _, word := range []string{"社区", "换书", "市", "集"} {
		h.tt.Type(word)
		run(10)
	}
	run(21)
	h.tt.Key(ui.Cmd, ui.KeyS)
	run(60)
	if h.modal.Peek() != "agenda" || len(h.agenda.visible.days[parseDay("2026-12-30")]) != 1 {
		t.Fatal("missing time block")
	}
	h.tt.Key(0, ui.KeyD)
	run(45)
}

func TestBranchEntranceKeepsChildrenSeparate(t *testing.T) {
	for _, id := range []string{"goals", "personal", "learn"} {
		h := canvasRig(t)
		if h.field.collection(id) == nil {
			t.Fatal(id)
		}
		h.tt.ClickAt(h.pos("open", id))
		root := h.work.motion.order[0]
		if root.previous == nil {
			t.Fatal("the group must keep its drawing during the transition", id)
		}
		for range 18 {
			m := &h.work.motion
			last := float32(-1e6)
			for _, child := range m.order[1:len(h.work.layout.rows)] {
				if child.rect.W != child.goal.W || child.rect.H != child.goal.H || child.rect.Y < last {
					t.Fatal("clipped or overlapping text", child.rect, child.goal, last)
				}
				last = child.rect.Y + child.rect.H
				if child.alpha > .15 && child.rect.X < root.rect.X+root.rect.W {
					t.Fatal("a member is already visible under its parent", id, root.rect, child.rect)
				}
			}
			h.tt.Frame()
		}
		h.tt.Advance(time.Second)
		if root.previous != nil || h.work.motion.active {
			t.Fatal("outgoing drawing still held after arrival")
		}
	}
}

func TestInterruptedHoverDoesNotFlash(t *testing.T) {
	var m motion
	now := time.Unix(1000, 0)
	m.begin(now, false, hit{})
	target := hit{cmd: "open", id: "learn"}
	m.begin(now.Add(14*time.Millisecond), false, target)
	peak := m.hoverIn(m.now)
	if peak <= 0 || peak > .3 {
		t.Fatal(peak)
	}
	m.begin(now.Add(30*time.Millisecond), false, hit{})
	faded := m.hoverOut(m.now)
	if faded <= 0 || faded >= peak {
		t.Fatal(peak, faded)
	}
	m.begin(now.Add(32*time.Millisecond), false, target)
	if m.hoverIn(m.entered) != faded || m.hoverIn(m.now) < faded || m.hoverIn(m.now)-faded > .005 {
		t.Fatal("re-entry changed intensity abruptly", peak, faded, m.hoverIn(m.now))
	}
}

func TestBranchProjectionAndLayoutReuse(t *testing.T) {
	h := canvasRig(t)
	h.do("open", "recent")
	layout := &h.work.layout
	child := &layout.rows[1]
	entry := *h.field.entry(child.node)
	detail, stamp := h.memberText(*child, entry)
	if detail != h.field.context(entry.ID) || stamp == "" {
		t.Fatal(detail, stamp)
	}
	h.tt.MoveTo(h.pos("row", entry.ID))
	h.tt.Frame()
	if child != &layout.rows[1] {
		t.Fatal("hover caused another graph layout")
	}
	h.key(ui.KeyBackspace)
	h.field.card("field", "learn").Projection = "简洁"
	h.do("open", "learn")
	child = &layout.rows[1]
	entry = *h.field.entry(child.node)
	if detail, stamp = h.memberText(*child, entry); detail != "" || stamp == "" || child.rect.H >= 65 {
		t.Fatal("simple projection did not suppress body", detail, stamp)
	}
	h.do("row", "mini")
	linked := layout.rows[1]
	other := *h.field.entry(linked.node)
	if detail, _ = h.memberText(linked, other); detail != other.Note {
		t.Fatal("a projection leaked into another relation", detail)
	}
}

func TestDuplicateCardInOneViewIsInvalid(t *testing.T) {
	f := personal()
	f.Views["field"] = append(f.Views["field"], f.Views["field"][0])
	if _, err := decode(syncJSON(t, f)); err == nil {
		t.Fatal("duplicate cards would share their motion and pointer targets")
	}
}
