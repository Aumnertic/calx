package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Exercise the native text client as well as Tester's event path. macOS
// supplies a range in UTF-16 units, while the text area shapes runes.
func TestCaretPinyinNative(t *testing.T) {
	for _, label := range []string{"文稿正文", "文稿标题"} {
		t.Run(label, func(t *testing.T) {
			const prefix = "🦀 日程 "
			h, d := startWriting(t, prefix)
			tt := h.tt
			ed := d.editor
			c, bounds, text := &ed.caret, ed.Bounds, d.text
			if label == "文稿标题" {
				if err := tt.Focus(label); err != nil {
					t.Fatal(err)
				}
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Type(prefix)
				c, bounds, text = &ed.titleCaret, d.heading.Bounds, d.title
			}
			h.settle()
			client := tt.TextInputState().Client
			if client == nil {
				t.Fatal("no active input client")
			}
			mark := func(s string, at int) {
				t.Helper()
				pos := ui.TextInputRange{Start: at, End: at}
				client.SetMarkedText(nil, s, pos)
				tt.Frame()
				r, marked := client.MarkedRange()
				if marked != (s != "") || marked && (r.Start != ui.UTF16Len(prefix) || r.End != r.Start+ui.UTF16Len(s) || client.Selection().Range.End != r.Start+at) {
					t.Fatal("wrong native marked range", r, s, at, client.Selection())
				}
				if text.Peek() != prefix || d.composing() != marked || c.marked != marked {
					t.Fatal("preedit leaked into document or lost its mark", text.Peek(), d.composing(), c.marked)
				}
			}
			glide := func(why string, start ui.Rect) {
				t.Helper()
				actual, ok := tt.TextCaret()
				area := bounds()
				if !ok || !c.shown || abs(actual.X-area.X-c.target.X) > 1.1 || abs(actual.Y+actual.H/2-area.Y-c.target.Y-c.target.H/2) > 2 {
					t.Fatal("IME anchoring", why, actual, area, c.target, c.shown)
				}
				if c.rect != start || c.alpha != 1 || abs(c.target.X-start.X) < 3 {
					t.Fatal("jump or missed input", why, start, c.rect, c.target, c.alpha)
				}
				tt.Frame()
				if c.rect.X <= min(start.X, c.target.X) || c.rect.X >= max(start.X, c.target.X) {
					t.Fatal("no intermediate frame", why, start, c.rect, c.target)
				}
				if after, _ := tt.TextCaret(); after != actual {
					t.Fatal("animation moved the candidate anchor", actual, after)
				}
				tt.Advance(240 * time.Millisecond)
				if c.rect != c.target || c.alpha != 1 {
					t.Fatal("missed destination", why, c.rect, c.target, c.alpha)
				}
			}
			origin := c.rect
			mark("zhong", 5)
			glide("first mark", origin)
			end := c.rect
			mark("zhongwen", 8)
			glide("extend", end)
			before := tt.Stats()
			tt.Advance(790 * time.Millisecond)
			after := tt.Stats()
			if c.alpha != 1 || c.rect != c.target || after.Frames-before.Frames > 6 || after.Shaped != before.Shaped {
				t.Fatal("candidate wait should be solid and idle", c.alpha, after.Frames-before.Frames, after.Shaped-before.Shaped)
			}
			end = c.rect
			mark("zhongwen", 2)
			glide("move inside mark", end)
			end = c.rect
			mark("", 0)
			glide("cancel", end)
			if c.rect != origin {
				t.Fatal("cancellation lost original insertion point", origin, c.rect)
			}
			mark("中文pin", 5)
			glide("mixed candidate", origin)
			end = c.rect
			client.ReplaceText(nil, "中文")
			tt.Frame()
			glide("commit", end)
			if c.marked || d.composing() || text.Peek() != prefix+"中文" {
				t.Fatal("commit", text.Peek(), c.marked)
			}
			tt.Advance(800 * time.Millisecond)
			if c.alpha > .1 {
				t.Fatal("breathing did not resume", c.alpha)
			}
			tt.Key(ui.Cmd, ui.KeyZ)
			if text.Peek() != prefix {
				t.Fatal("composition should be one edit", text.Peek())
			}
		})
	}
}

func TestCaretPinyinReversal(t *testing.T) {
	h, d := startWriting(t, "周报 ")
	c := &d.editor.caret
	h.tt.Compose("zhongguo", 8)
	h.tt.Frame()
	h.tt.Type("中")
	if c.rect.X <= c.target.X || c.rect.X >= c.target.X+65 {
		t.Fatal("expected a shorter replacement in flight", c.rect, c.target)
	}
	for range 16 {
		x := c.rect.X
		h.tt.Frame()
		if c.rect.X > x || c.rect.X < c.target.X {
			t.Fatal("overshot after commit", x, c.rect, c.target)
		}
	}
	if c.rect != c.target || c.marked {
		t.Fatal("never settled")
	}
	h.tt.Compose("shi", 3)
	h.tt.Compose("shijian", 7)
	h.tt.Compose("shi", 3)
	h.tt.Compose("", 0)
	h.tt.Type("时")
	h.settle()
	if c.rect != c.target || c.marked || d.text.Peek() != "周报 中时" {
		t.Fatal("rapid preedit / clear / commit", c.rect, c.target, d.text.Peek())
	}
}

func TestCaretPinyinWrapAndPreferences(t *testing.T) {
	h, d := startWriting(t, "这周想做的事情 ")
	c := &d.editor.caret
	h.tt.Resize(390, 540)
	h.settle()
	start := c.target
	for n := 1; n <= 64; n++ {
		h.tt.Compose(strings.Repeat("m", n), n)
		if c.target.Y > start.Y+start.H/2 {
			break
		}
	}
	if c.target.Y <= start.Y || c.rect != c.target {
		t.Fatal("swept across wrapped line", start, c.rect, c.target)
	}
	h.tt.Compose("", 0)
	if c.target != start || c.rect != start {
		t.Fatal("cancel should return to the original row", start, c.rect, c.target)
	}
	h.field.Settings.CaretMotion = "instant"
	h.tt.Compose("yue", 3)
	if c.rect != c.target || !c.marked {
		t.Fatal("instant did not apply to composition")
	}
	h.field.Settings.CaretMotion = "gentle"
	h.tt.SetReduceMotion(true)
	h.tt.Compose("yueliang", 8)
	if c.rect != c.target || c.alpha != 1 {
		t.Fatal("system motion preference lost")
	}
	h.tt.SetReduceMotion(false)
	h.field.Settings.ReducedMotion = true
	h.tt.Type("月亮")
	if c.rect != c.target || c.alpha != 1 || c.marked {
		t.Fatal("app motion preference lost")
	}
}

func TestCaretPinyinReplaceAndClick(t *testing.T) {
	for _, title := range []bool{false, true} {
		h, d := startWriting(t, "🦀 第一天")
		ed := d.editor
		c, bounds, text := &ed.caret, ed.Bounds, d.text
		if title {
			if err := h.tt.Focus("文稿标题"); err != nil {
				t.Fatal(err)
			}
			h.tt.Key(ui.Cmd, ui.KeyA)
			h.tt.Type("🦀 第一天")
			c, bounds, text = &ed.titleCaret, d.heading.Bounds, d.title
			d.heading.SetTextSelection(2, 4)
		} else {
			ed.SetTextSelection(2, 4)
		}
		h.settle()
		client := h.tt.TextInputState().Client
		client.SetMarkedText(nil, "ming", ui.TextInputRange{Start: 4, End: 4})
		h.tt.Frame()
		if r, ok := h.tt.TextCaret(); !ok || !c.shown || abs(r.X-bounds().X-c.target.X) > 1.1 {
			t.Fatal("mark replacing selection", title, r, c.target, bounds(), c.shown)
		}
		client.ReplaceText(nil, "明")
		h.settle()
		if text.Peek() != "🦀 明天" {
			t.Fatal("selection replacement", text.Peek())
		}
		h.tt.Key(ui.Cmd, ui.KeyZ)
		if text.Peek() != "🦀 第一天" {
			t.Fatal("composition split undo", title, text.Peek())
		}
		h.tt.Key(0, ui.KeyRight)
		client.SetMarkedText(nil, "xingqi", ui.TextInputRange{Start: 6, End: 6})
		h.settle()
		h.tt.ClickAt(ui.Point{X: bounds().X + 4, Y: bounds().Y + 14})
		h.settle()
		_, marked := client.MarkedRange()
		if c.marked != marked || d.composing() != marked {
			t.Errorf("stale IME after click: title=%t, native=%t, animated=%t draft=%t", title, marked, c.marked, d.composing())
		}
	}
}

func TestCaretPinyinTitleWrap(t *testing.T) {
	h, d := startWriting(t, "")
	h.tt.Resize(360, 540)
	if err := h.tt.Focus("文稿标题"); err != nil {
		t.Fatal(err)
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("周记 ")
	h.settle()
	c := &d.editor.titleCaret
	origin := c.target
	h.tt.Compose(strings.Repeat("pinyin", 8), 48)
	h.settle()
	if c.shown || !d.heading.Composing() {
		t.Fatal("a wrapped preedit needs native affinity")
	}
	h.tt.Compose("pin", 3)
	h.settle()
	if at, ok := h.tt.TextCaret(); !ok || !c.shown || !c.marked || c.target.X <= origin.X || abs(at.X-d.heading.Bounds().X-c.target.X) > 1.1 {
		t.Fatal("single-row preedit did not reclaim the bar", c.shown, origin, at, c.target)
	}
	h.tt.Compose("", 0)
	h.settle()
	if c.rect != origin || c.marked || d.title.Peek() != "周记 " {
		t.Fatal("wrapped title cancellation", c.rect, origin, c.marked, d.title.Peek())
	}
}
