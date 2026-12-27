package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Assert the actual parent and background transforms, not just the spring.
// The editor's layout must remain at reading size while its paint scales.
func checkWritingPose(t *testing.T, h harness) {
	t.Helper()
	page := h.scene.sheet.Bounds()
	layout := h.scene.sheet.LayoutBounds()
	field := h.area.Bounds()
	progress := ui.Untrack(h.scene.position)
	away := 1 - progress
	left := (layout.W - h.scene.lip) * away * (.58 + .42*away)
	if layout.W != h.size.X || layout.H != h.size.Y ||
		abs(page.X-left) > .1 ||
		abs(page.H-layout.H*(1-.16*away)) > .1 ||
		abs(page.Y+page.H/2-layout.H/2) > .1 ||
		abs(field.W-layout.W*(1-.04*progress)) > .1 || abs(field.X+.004*progress*layout.W) > .1 {
		t.Fatalf("unexpected scene at %.3f: page=%+v layout=%+v field=%+v size=%+v", progress, page, layout, field, h.size)
	}
}

func TestWritingScenePages(t *testing.T) {
	for _, mode := range []string{"templates", "textEntry", "week", "desk"} {
		t.Run(mode, func(t *testing.T) {
			h := setup(t)
			h.do("open", "learn")
			h.do("peek", "mini")
			h.settle()
			origin := h.v
			switch mode {
			case "templates":
				h.openTemplates("track")
			case "textEntry":
				h.editText("mini")
			case "week":
				h.open("week")
			case "desk":
				h.openDesk([]string{"mini"})
			}
			h.tt.Frame()
			checkWritingPose(t, h)
			if !h.scene.moving() || h.scene.travel.Peek() >= .3 || h.tt.Focused("calx 原野") {
				t.Fatal("missing entrance", h.scene.travel.Peek())
			}
			h.tt.Advance(68 * time.Millisecond)
			checkWritingPose(t, h)
			if at := h.scene.travel.Peek(); at <= 0 || at >= 1 {
				t.Fatal("missing mid-frame", at)
			}
			h.tt.Resize(590, 760)
			checkWritingPose(t, h)
			h.tt.Resize(1410, 920)
			h.settle()
			if h.scene.travel.Peek() != 1 || h.scene.sheet.Bounds() != h.area.LayoutBounds() {
				t.Fatal("page did not fill viewport")
			}
			h.tt.Key(0, ui.KeyEscape)
			h.tt.Advance(64 * time.Millisecond)
			checkWritingPose(t, h)
			if at := h.scene.travel.Peek(); at <= 0 || at >= 1 || !h.tt.Focused("calx 原野") {
				t.Fatal("missing return", at, h.modal.Peek())
			}
			h.settle()
			if h.scene.moving() || h.scene.sheet.Valid() || h.area.Bounds().X != 0 || h.v != origin {
				t.Fatalf("did not return to the same field: %+v vs %+v", h.v, origin)
			}
		})
	}
}

func TestWritingSceneReverseAndFocus(t *testing.T) {
	h := setup(t)
	h.openDesk([]string{"mini"})
	h.tt.Advance(76 * time.Millisecond)
	frame := h.scene.sheet
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Advance(35 * time.Millisecond)
	at := h.scene.travel.Peek()
	h.openDesk([]string{"os"})
	h.tt.Frame()
	if h.scene.sheet != frame || at <= 0 || at >= 1 || abs(at-h.scene.travel.Peek()) > .2 {
		t.Fatal("restarted a closing frame", at, h.scene.travel.Peek())
	}
	h.tt.Type("新草稿")
	h.settle()
	if !strings.Contains(h.writer.focused.text.Peek(), "新草稿") {
		t.Fatal("typing during entrance lost")
	}
	if err := h.tt.Click("标题 · os"); err != nil {
		t.Fatal(err)
	}
	h.tt.Type("题目")
	h.settle()
	if !strings.Contains(h.writer.focused.title.Peek(), "题目") {
		t.Fatal("sheet intercepted title focus")
	}
	h.key(ui.KeyEscape)
	if h.modal.Peek() != "discard" || h.scene.travel.Peek() != 1 || h.scene.sheet != frame {
		t.Fatal("confirmation discarded editor")
	}
	h.tt.Key(ui.Cmd, ui.KeyS)
	if len(h.undo) != 0 {
		t.Fatal("editor shortcut bypassed confirmation")
	}
	h.key(ui.KeyEscape)
	if !h.tt.Focused("标题 · os") || h.scene.sheet != frame {
		t.Fatal("lost editing focus")
	}
	h.key(ui.KeyEscape)
	h.btn("放弃")
	if !h.tt.Focused("calx 原野") || h.scene.moving() {
		t.Fatal("lost field focus")
	}
}

func TestWritingSceneReducedMotion(t *testing.T) {
	for _, system := range []bool{true, false} {
		h := setup(t)
		h.tt.SetReduceMotion(system)
		h.field.Settings.ReducedMotion = !system
		h.openTemplates("idea")
		h.tt.Frame()
		if h.scene.travel.Peek() != 1 {
			t.Fatal("reduced entrance", system)
		}
		h.tt.Key(0, ui.KeyEscape)
		if h.scene.moving() || h.scene.sheet.Valid() {
			t.Fatal("reduced exit", system)
		}
	}
	h := setup(t)
	h.openTemplates("track")
	h.tt.Advance(52 * time.Millisecond)
	h.tt.SetReduceMotion(true)
	if h.scene.travel.Peek() != 1 {
		t.Fatal("system motion preference ignored mid-flight")
	}
}

// An expanded tab is wider than the resting one. Neither the opening
// nor an interrupted close should jump back to a hard-coded endpoint.
func TestWritingSceneTracksTab(t *testing.T) {
	h := setup(t)
	h.enter("mini")
	h.settle()
	tab := h.pos("paper", "")
	h.tt.MoveTo(tab)
	h.settle()
	want := h.at(Pt{tab.X, tab.Y}).rect.W - paperTabSlop
	if want <= 42 {
		t.Fatal("tab did not expand", want)
	}
	h.tt.ClickAt(tab)
	w := h.scene
	if abs(w.lip-want) > .1 {
		t.Fatal("didn't open at the visible tab", want, w.lip)
	}
	prev := h.size.X
	for range 10 {
		h.tt.Frame()
		page := w.sheet.Bounds()
		if page.X > prev || page.W < .84*h.size.X || page.X+page.W < h.size.X-.1 {
			t.Fatalf("unstable page movement %v", page)
		}
		prev = page.X
	}
	h.shot("paper-opening")
	h.settle()
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Advance(72 * time.Millisecond)
	h.shot("paper-return")
	h.tt.Advance(time.Second)
	if w.sheet.Valid() || !h.tt.Focused("calx 原野") {
		t.Fatal("didn't restore focus")
	}
}
