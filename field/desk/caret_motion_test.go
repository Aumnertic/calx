package main

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCaretMotionProfiles(t *testing.T) {
	// The closed form below describes a step from rest. Sample the bar
	// after one 16ms tick, then compare with two 8ms ticks.
	start := time.Unix(840, 0)
	from := ui.Rect{X: 9, Y: 12, W: 2, H: 23}
	to := from
	to.X += 120
	to.Y += 30
	for _, tc := range []struct {
		mode   string
		period time.Duration
	}{
		{"gentle", 160 * time.Millisecond}, {"", 105 * time.Millisecond}, {"smooth", 105 * time.Millisecond},
		{"fast", 45 * time.Millisecond}, {"instant", 0}, {"unknown", 105 * time.Millisecond},
	} {
		period := caretPeriod(tc.mode)
		if period != tc.period {
			t.Fatal(tc.mode, period)
		}
		for _, tick := range []time.Duration{8 * time.Millisecond, 16 * time.Millisecond} {
			var c writingCaret
			if c.step(start, from, 0, 0, 1, false, period) {
				t.Fatal("first position glided")
			}
			// A long pause before typing must not move the new bar.
			key := start.Add(4 * time.Second)
			gliding := c.step(key, to, 1, 1, 2, false, period)
			if period == 0 {
				if gliding || c.rect != to {
					t.Fatal("instant left pending motion")
				}
				continue
			}
			if !gliding || c.rect != from {
				t.Fatal("travel started before typing", tc.mode, c.rect)
			}
			for dt := tick; dt <= 16*time.Millisecond; dt += tick {
				c.step(key.Add(dt), to, 1, 1, 2, false, period)
			}
			x := 2 * math.Pi * .016 / period.Seconds()
			want := float32(1 - (1+x)*math.Exp(-x))
			if abs(c.rect.X-from.X-want*120) > .001 || abs(c.rect.Y-from.Y-want*30) > .001 {
				t.Fatal("glide changed with frame rate", tc.mode, tick, c.rect, want)
			}
			// A reversal must preserve position and velocity at the turn.
			atTurn := c.flight
			c.step(key.Add(16*time.Millisecond), from, 0, 0, 3, false, period)
			if c.flight != atTurn {
				t.Fatal("reset on reversal", tc.mode)
			}
			if c.step(key.Add(time.Second), from, 0, 0, 3, false, period) || c.rect != from || c.velocity != (ui.Rect{}) {
				t.Fatal("did not settle", tc.mode)
			}
		}
	}
}

func TestWritingCaretModesAndClick(t *testing.T) {
	h, d := startWriting(t, "原野里有一周的安排。")
	ed := d.editor
	c := &ed.caret
	h.settle()
	start := c.rect
	h.field.Settings.CaretMotion = "gentle"
	h.tt.ClickAt(ui.Point{X: ed.Bounds().X + 4, Y: ed.Bounds().Y + 18})
	h.tt.Frame()
	if c.target.X >= start.X || c.rect.X >= start.X || c.rect.X <= c.target.X || c.period != caretGentle {
		t.Fatal("single click didn't glide", c.target, c.rect, start, c.period)
	}
	h.field.Settings.CaretMotion = "instant"
	h.tt.Key(0, ui.KeyRight)
	if c.rect != c.target || c.velocity != (ui.Rect{}) {
		t.Fatal("instant retained a previous spring")
	}
	h.tt.Advance(1030 * time.Millisecond)
	if c.alpha > .1 {
		t.Fatal("instant should retain the idle breath", c.alpha)
	}
	h.field.Settings.CaretMotion = "fast"
	h.tt.Type("　　　")
	h.tt.Frame()
	if c.period != caretRapid || c.rect == c.target {
		t.Fatal("fast motion ignored")
	}
	h.tt.SetReduceMotion(true)
	h.tt.Type("　")
	if c.rect != c.target || c.alpha != 1 {
		t.Fatal("motion preference lost to profile")
	}
}
