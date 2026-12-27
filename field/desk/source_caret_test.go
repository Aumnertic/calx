package main

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Compare the last frame's real OS insertion point with the byte-offset
// geometry before checking where the animated ink actually landed.
func sourceInsertion(t *testing.T, h harness, d *textBuffer) ui.Rect {
	t.Helper()
	native, active := h.tt.TextCaret()
	row, ok := d.st.Rect(d.st.Cursor())
	r := d.mounted.Bounds()
	if !ok || !active || abs(native.X-r.X-row.X) > 1.1 || abs(native.Y-r.Y-row.Y) > 1.1 {
		t.Fatal("source and IME geometry diverged", native, r, row)
	}
	return native
}

// The test types trailing spaces to isolate the caret from every glyph.
func sourceBar(t *testing.T, h harness, d *textBuffer, r ui.Rect) int {
	t.Helper()
	img := h.tt.Image()
	y := int(r.Y + r.H/2)
	color := d.st.Theme.Cursor
	x0, n := 0, 0
	for x := int(r.X) - 89; x <= int(r.X)+4; x++ {
		p := img.RGBAAt(x, y)
		if abs(float32(p.R)-float32(color.R))+abs(float32(p.G)-float32(color.G))+abs(float32(p.B)-float32(color.B)) < 12 {
			if n == 0 {
				x0 = x
			}
			if x != x0+n {
				t.Fatal("two visible bars", x0, x)
			}
			n++
		}
	}
	if n != 2 {
		t.Fatal("expected one two-DIP bar", n, r, x0)
	}
	return x0 + 1
}

func TestSourceCaretTravel(t *testing.T) {
	for _, kind := range []string{"file", "template"} {
		t.Run(kind, func(t *testing.T) {
			h := setup(t)
			var d *textBuffer
			if kind == "file" {
				h.openWorkspaceFile(entityFileKey{"track", "mini"})
				d = h.sourceFile.doc
			} else {
				h.openTemplates("track")
				d = h.textEdit.drafts["track"]
			}
			h.settle()
			d.st.Select(d.st.Buffer.Len(), d.st.Buffer.Len())
			h.tt.Type("\n中文和 WAL 🐾              ")
			h.settle()
			if d.st.CursorShape != editor.CursorNone {
				t.Fatal("native bar must be suppressed during custom paint")
			}
			start := sourceInsertion(t, h, d)
			h.tt.Type("      ")
			target := sourceInsertion(t, h, d)
			h.tt.Frame()
			h.shot("source-" + kind + "-travel")
			x := sourceBar(t, h, d, target)
			if float32(x) <= start.X || float32(x) >= target.X-2 {
				t.Fatal("missing glide", start, x, target)
			}
			h.tt.Frame()
			if y := sourceBar(t, h, d, target); y <= x || float32(y) >= target.X {
				t.Fatal("no intermediate frame", x, y, target)
			}
			// Use the explicit fast profile to test tightly spaced keystrokes.
			h.field.Settings.CaretMotion = "fast"
			for range 5 {
				h.tt.Type(" ")
			}
			target = sourceInsertion(t, h, d)
			if delta := target.X - float32(sourceBar(t, h, d, target)); delta < 0 || delta > 13 {
				t.Fatal("rapid typing lag", delta)
			}
			h.tt.Advance(210 * time.Millisecond)
			if x := sourceBar(t, h, d, target); math.Abs(float64(x)-float64(target.X)) > 1.1 {
				t.Fatal("missed destination", x, target)
			}
			h.shot("source-" + kind + "-rest")
			h.field.Settings.CaretMotion = ""
			h.tt.Compose("shu", 3)
			ime := sourceInsertion(t, h, d)
			if !d.st.Composing() || d.st.CursorShape != editor.CursorNone || ime.X <= target.X {
				t.Fatal("single marked insertion should keep the animated bar", target, ime)
			}
			h.tt.Frame()
			if x := sourceBar(t, h, d, ime); float32(x) <= target.X || float32(x) >= ime.X-1 {
				t.Fatal("no glide during composition", target, x, ime)
			}
			h.tt.Type("书")
			h.settle()
			if !strings.HasSuffix(d.st.Buffer.String(), "书") || d.st.CursorShape != editor.CursorNone {
				t.Fatal("composition did not finish")
			}
			h.tt.Advance(2 * time.Second)
			before := h.tt.Stats()
			h.tt.Advance(time.Second)
			after := h.tt.Stats()
			if after.Frames-before.Frames > 40 || after.Shaped != before.Shaped || after.Made != before.Made {
				t.Fatal("idle work", before, after)
			}
			t.Logf("%d frames in an idle second", after.Frames-before.Frames)
		})
	}
}

func TestSourceCaretWrapScrollAndFallback(t *testing.T) {
	h := setup(t)
	h.field.Settings.Theme = "light"
	h.syncTheme()
	h.field.entry("mini").Note = strings.Repeat("一段很长的文字，用来核对折行位置。", 24) + "\n" + strings.Repeat("检查滚动。\n", 30)
	h.openWorkspaceFile(entityFileKey{"track", "mini"})
	h.settle()
	h.tt.Resize(390, 680)
	h.settle()
	d := h.sourceFile.doc
	st := d.st
	off := strings.Index(st.Buffer.String(), "一段很长") + 3*len("一段很长的文字，用来核对折行位置。")
	st.Select(off, off)
	h.settle()
	at := sourceInsertion(t, h, d)
	if st.CursorShape != editor.CursorNone {
		t.Fatal("ordinary wrapped insertion left the native caret enabled", st.CursorShape)
	}
	column := h.tt.Image()
	painted := 0
	for y := int(at.Y); y < int(at.Y+at.H); y++ {
		pix := column.RGBAAt(int(at.X), y)
		c := st.Theme.Cursor
		if abs(float32(pix.R)-float32(c.R))+abs(float32(pix.G)-float32(c.G))+abs(float32(pix.B)-float32(c.B)) < 15 {
			painted++
		}
	}
	if painted < 15 || float32(painted) >= at.H-1 {
		t.Fatal("wrapped bar doubled or misplaced", at, painted, st.Font.Size, caretShape(at, st.Font.Size), st.CursorShape)
	}
	h.shot("source-wrapped")
	st.GoTo(editor.Pos{Line: st.Buffer.LineCount() - 10})
	h.tt.Type("                 ")
	h.settle()
	before := sourceInsertion(t, h, d)
	if st.ScrollY() <= 0 {
		t.Fatal("no scroll to caret")
	}
	h.tt.Scroll(d.mounted.Bounds().Center(), 0, -80)
	after := sourceInsertion(t, h, d)
	if before.Y == after.Y {
		t.Fatal("wheel did not move", before, after)
	}
	if x := sourceBar(t, h, d, after); abs(float32(x)-after.X) > 1.1 {
		t.Fatal("caret did not follow scroll", x, after)
	}
	h.tt.Press(ui.Point{X: after.X - 36, Y: after.Y + 4}, 0)
	if st.CursorShape != editor.CursorNone {
		t.Fatal("single click lost the moving caret")
	}
	h.tt.MoveTo(ui.Point{X: after.X - 9, Y: after.Y + 4})
	if st.CursorShape != editor.CursorBar {
		t.Fatal("drag must own selection")
	}
	h.tt.Release(ui.Point{X: after.X - 9, Y: after.Y + 4})
	if st.Selection().Empty() || st.CursorShape != editor.CursorBar {
		t.Fatal("drag affinity")
	}
	st.SetSelections(editor.Selection{}, editor.Selection{Head: off, Anchor: off})
	h.settle()
	if st.CursorShape != editor.CursorBar {
		t.Fatal("other carets hidden")
	}
	st.Select(off, off)
	h.tt.SetReduceMotion(true)
	h.settle()
	if st.CursorShape != editor.CursorBar {
		t.Fatal("reduced motion should use native bar")
	}
}
