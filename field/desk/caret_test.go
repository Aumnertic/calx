package main

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Sample the real painted frame, independently of the animation state.
// The test types spaces to leave both the old and new positions clear.
func caretInk(img *image.RGBA, editor ui.Rect, r ui.Rect) float32 {
	x := int(editor.X + r.X + .5)
	y := int(editor.Y + r.Y + r.H/2)
	strongest := float32(0)
	for i := x; i < x+2; i++ {
		c := img.RGBAAt(i, y)
		d := abs(float32(c.R)-float32(paper.R)) + abs(float32(c.G)-float32(paper.G)) + abs(float32(c.B)-float32(paper.B))
		strongest = max(d, strongest)
	}
	return strongest
}

func TestCaretTravelAndBreath(t *testing.T) {
	h, d := startWriting(t, "开头　")
	h.tt.Advance(2 * time.Second)
	ed := d.editor
	c := &ed.caret
	start := c.rect
	h.tt.Type("　　　")
	if c.rect != start || c.target.X <= start.X {
		t.Fatal("idle time counted toward the new key", start, c.rect, c.target)
	}
	h.tt.Frame()
	first := c.rect
	if !c.shown || start.X >= first.X || first.X >= c.target.X-5 || c.alpha != 1 {
		t.Fatal("expected an in-flight caret", start, first, *c)
	}
	actual, ok := h.tt.TextCaret()
	if !ok || abs(actual.X-ed.Bounds().X-c.target.X) > 1.1 {
		t.Fatal("the IME must see the insertion point immediately", actual, ed.Bounds(), c.target)
	}
	frame := h.tt.Image()
	if ink, other := caretInk(frame, ed.Bounds(), first), caretInk(frame, ed.Bounds(), c.target); ink < 110 || other > 12 {
		t.Fatal("missing or duplicate caret", ink, other, first, c.target)
	}
	h.shot("travel")
	h.tt.Frame()
	if c.rect.X <= first.X || c.rect.X >= c.target.X {
		t.Fatal("second frame was not intermediate", first, c.rect, c.target)
	}
	h.tt.Advance(250 * time.Millisecond)
	if c.rect != c.target || c.alpha != 1 {
		t.Fatal("did not settle solid", *c)
	}
	full := caretInk(h.tt.Image(), ed.Bounds(), c.rect)
	if full < 110 {
		t.Fatal("settled caret missing", full)
	}
	h.tt.Advance(420 * time.Millisecond)
	mid := caretInk(h.tt.Image(), ed.Bounds(), c.rect)
	if mid < full*.2 || mid > full*.85 {
		t.Fatal("breath should be gradual", full, mid, c.alpha)
	}
	h.tt.Advance(300 * time.Millisecond)
	low := caretInk(h.tt.Image(), ed.Bounds(), c.rect)
	if low > full*.10 {
		t.Fatal("caret still opaque at trough", low, c.alpha)
	}
	h.tt.Advance(600 * time.Millisecond)
	if high := caretInk(h.tt.Image(), ed.Bounds(), c.rect); high < full*.9 {
		t.Fatal("did not return", high, c.alpha)
	}
	h.tt.Type("新")
	h.tt.Type("字")
	if c.period != caretGlide || c.velocity.X <= 0 || c.rect.X >= c.target.X {
		t.Fatal("continuous input changed the selected pace", c.period, c.target, c.rect)
	}
	h.tt.Advance(200 * time.Millisecond)
	h.tt.SetWindowActive(false)
	if c.shown {
		t.Fatal("caret visible in background")
	}
	h.tt.SetWindowActive(true)
	if !c.shown || c.alpha != 1 || c.rect != c.target {
		t.Fatal("focus should restore at the target")
	}
}

func TestCaretIMEPointerAndMotionPreferences(t *testing.T) {
	h, d := startWriting(t, "第一行\n\n第二行")
	ed := d.editor
	c := &ed.caret
	check := func(why string) {
		t.Helper()
		box, ok := ed.page.doc.CaretRect()
		if !ok || !c.shown || c.rect != caretShape(box, ed.style.size) || c.alpha != 1 {
			t.Fatal(why, c.shown, c.alpha, c.rect, box)
		}
	}
	h.tt.Type("abc")
	h.tt.Compose("zhong", 3)
	h.tt.Compose("zhongwen", 8)
	h.tt.Frame()
	if !c.marked || c.rect == c.target || c.alpha != 1 {
		t.Fatal("composition interrupted typing", c.rect, c.target)
	}
	h.tt.Type("中文")
	h.tt.Advance(240 * time.Millisecond)
	check("commit settled")
	area := ed.Bounds()
	h.tt.Press(ui.Point{X: area.X + 3, Y: area.Y + 16}, 0)
	if !c.shown || c.target == c.rect {
		t.Fatal("click should glide to the insertion point")
	}
	h.tt.MoveTo(ui.Point{X: area.X + 43, Y: area.Y + 16})
	check("pointer drag")
	h.tt.Release(ui.Point{X: area.X + 43, Y: area.Y + 16})
	check("selection settled")
	h.tt.Key(0, ui.KeyRight)
	h.tt.SetReduceMotion(true)
	h.tt.Type("跳转")
	check("system reduced motion")
	h.tt.SetReduceMotion(false)
	h.field.Settings.ReducedMotion = true
	h.tt.Type("继续")
	check("app reduced motion")
	h.tt.Advance(1100 * time.Millisecond)
	check("app motion preference disables breathing")
	h.tt.Resize(320, 440)
	check("compact")
}

func TestCaretScrollAndPopup(t *testing.T) {
	h, d := startWriting(t, strings.Repeat("写下现在的想法\n", 80))
	ed := d.editor
	d.editor.SetTextSelection(0, 0)
	h.settle()
	for range 9 {
		h.tt.Key(0, ui.KeyDown)
	}
	h.tt.Key(ui.Shift, ui.KeyRight)
	h.settle()
	before, ok := h.tt.Find("选区格式")
	if !ok {
		t.Fatal("missing formatting")
	}
	pos := ed.caret.rect
	h.tt.Scroll(ed.Bounds().Center(), 0, 65)
	h.tt.Frame()
	h.tt.Frame()
	after, ok := h.tt.Find("选区格式")
	native, visible := ed.page.doc.CaretRect()
	dy := ed.caret.rect.Y - pos.Y
	if !visible || !ok || abs(dy) < 10 || abs(after.Y-before.Y-dy) > 2 || abs(caretShape(native, ed.style.size).Y-ed.caret.rect.Y) > 1 {
		t.Fatal("scroll detached caret or toolbar", before, after, dy, native, ed.caret.rect, ed.page.scroll.Y())
	}
	h.shot("scroll")
	h.tt.Scroll(ed.Bounds().Center(), 0, 650)
	h.settle()
	if ed.caret.shown {
		t.Fatal("offscreen insertion point should stay offscreen")
	}
}

func TestCaretFrames(t *testing.T) {
	h, d := startWriting(t, "## 写入路径\n\n磁盘上的两次写入，有什么区别？\n\n")
	h.tt.Resize(936, 640)
	run := h.recordFrames("CAL_CARET_FRAMES")
	run(8)
	for _, word := range []string{"先", "把", "日志", "写", "到", "磁盘", "。"} {
		h.tt.Type(word)
		run(4)
	}
	run(76)
	for range 5 {
		h.tt.Key(0, ui.KeyLeft)
		run(3)
	}
	for range 4 {
		h.tt.Key(ui.Shift, ui.KeyLeft)
		run(3)
	}
	run(16)
	h.tt.Key(0, ui.KeyRight)
	run(7)
	h.tt.Compose("huifu", 5)
	run(8)
	h.tt.Type("恢复")
	run(13)
	if !d.editor.Focused() || !strings.Contains(d.text.Peek(), "恢复") {
		t.Fatal("input was lost")
	}
}

func TestCaretTitleTransition(t *testing.T) {
	h, d := startWriting(t, "正文")
	if err := h.tt.Focus("文稿标题"); err != nil {
		t.Fatal(err)
	}
	ed := d.editor
	c := &ed.titleCaret
	check := func(why string) {
		t.Helper()
		native, ok := h.tt.TextCaret()
		r := d.heading.Bounds()
		if !ok || !c.shown || ed.caret.shown || abs(native.X-r.X-c.target.X) > 1.1 || abs(native.Y+native.H/2-r.Y-c.target.Y-c.target.H/2) > 2 {
			t.Fatal(why, native, r, c.target, c.shown, ed.caret.shown)
		}
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("标题 与 WAL🦀 ")
	h.settle()
	check("title")
	prev := c.rect
	h.tt.Type("　　")
	check("typed")
	h.tt.Frame()
	if c.rect.X <= prev.X || c.rect.X >= c.target.X {
		t.Fatal("no title glide", prev, c.rect, c.target)
	}
	if other := caretInk(h.tt.Image(), d.heading.Bounds(), c.target); other > 15 {
		t.Fatal("double caret", other)
	}
	h.shot("title")
	h.settle()
	prev = c.rect
	h.tt.Compose("shuru", 2)
	check("inside the title composition")
	h.tt.Frame()
	if !d.heading.Composing() || !c.marked || c.rect.X <= prev.X || c.rect.X >= c.target.X {
		t.Fatal("title composition did not glide", prev, c.rect, c.target)
	}
	h.tt.Compose("shuru", 5)
	check("end of title composition")
	h.tt.Type("输入")
	h.settle()
	check("commit")
	h.tt.Resize(320, 440)
	h.tt.Type(strings.Repeat("换行", 12))
	h.settle()
	if c.shown {
		t.Fatal("wrapped title must defer to native caret")
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.key(ui.KeyBackspace)
	check("empty")
	h.tt.Type("中文")
	h.key(ui.KeyEnter)
	if !ed.caret.shown || c.shown || !ed.Focused() {
		t.Fatal("body did not take the caret")
	}
}

func TestCaretDeskFocusAndIdleCost(t *testing.T) {
	h := setup(t)
	h.field.Settings.Theme = "light"
	h.syncTheme()
	h.field.entry("mini").Note = "写一行，然后换栏。"
	h.field.entry("os").Note = "第二份文稿。"
	h.openDesk([]string{"mini", "os"})
	h.settle()
	left, right := h.writer.docs[0].editor, h.writer.docs[1].editor
	if !left.caret.shown || right.caret.shown {
		t.Fatal("both columns have a caret")
	}
	if err := h.tt.Focus("正文 · os"); err != nil {
		t.Fatal(err)
	}
	h.tt.Type("另一栏")
	h.tt.Advance(250 * time.Millisecond)
	if left.caret.shown || !right.caret.shown || themeContrast(right.caret.color, paper) < 4.5 {
		t.Fatal("light mode caret did not transfer")
	}
	h.shot("desk-light")
	h.tt.Advance(2 * time.Second)
	before := h.tt.Stats()
	h.tt.Advance(time.Second)
	after := h.tt.Stats()
	if after.Made != before.Made || after.Measured != before.Measured || after.Shaped != before.Shaped || after.Frames-before.Frames > 38 {
		t.Fatalf("idle caret relaid out text or ran at full rate: %#v -> %#v", before, after)
	}
	t.Logf("one idle second: %d frames, %d nodes measured, %d texts shaped", after.Frames-before.Frames, after.Measured-before.Measured, after.Shaped-before.Shaped)
	h.tt.SetWindowHidden(true)
	h.tt.Advance(time.Second)
	if right.caret.shown {
		t.Fatal("occluded caret kept animating")
	}
	h.tt.SetWindowHidden(false)
	h.settle()
	if !right.caret.shown {
		t.Fatal("caret never woke up")
	}
}
