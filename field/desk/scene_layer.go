package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Use the destination pixel density throughout the trip. The usual Cache
// rasterizes several times as the scale crosses each resolution bucket.
type movingPage struct{}

func (movingPage) EffectMargin() ui.Point { return ui.Point{} }
func (movingPage) PaintEffect(p *ui.Painter, box ui.Rect, image *ui.Bitmap, inset ui.Point) {
	w, h := image.Size()
	density := p.Scale()
	p.ImageRegion(image, ui.Rect{}, ui.Rect{
		X: box.X - inset.X/density, Y: box.Y - inset.Y/density,
		W: float32(w) / density, H: float32(h) / density,
	})
}

// Attach the layer to the element with the live pose itself. If only its
// child is cached, MyGo marks the entire subtree dirty on each parent move.
// Drop the layer at rest so typing, hover and scrolling use normal damage.
func movingContent(page ui.Element, moving func() bool) ui.Element {
	ui.Watch(moving, func(on, prior bool) {
		if on {
			page.Effect(movingPage{})
		} else if prior {
			page.Effect(nil)
		}
	})
	return page
}

// Keep the changing reveal outside the page bitmap. Convert its edges
// from page to window coordinates for the exact same paint and hit clip.
// All our page poses translate and scale about the viewport centre.
func pageClip(pose func() s.Transform, mask func() s.Inset) func() s.Inset {
	window := ui.Current().Size()
	return func() s.Inset {
		in := mask()
		if in == (s.Inset{}) {
			return in
		}
		v := window.Get()
		tr := pose()
		k := tr.Scale
		if k == 0 {
			k = 1
		}
		dx := tr.X + v.Width*tr.XPercent/100
		dy := tr.Y + v.Height*tr.YPercent/100
		x, y := v.Width*(1-k)/2, v.Height*(1-k)/2
		edge := in.Edges(v.Width, v.Height)
		return s.Inset{
			Top: y + dy + edge[0]*k, Right: x - dx + edge[1]*k,
			Bottom: y - dy + edge[2]*k, Left: x + dx + edge[3]*k,
			Radius: in.Radius * k,
		}
	}
}
