package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const collectionBatch = 42

type resultAnchor struct {
	id   string
	view ui.Element
}
type collectionDrag struct {
	from, to string
	x, y     float32
	after    bool
}
type collectionGestures struct {
	drag               *ui.Signal[collectionDrag]
	inspect, highlight *ui.Signal[string]
	anchors            []resultAnchor
	list               ui.Element
}

func newCollectionGestures() collectionGestures {
	return collectionGestures{drag: ui.NewSignal(collectionDrag{}), inspect: ui.NewSignal(""), highlight: ui.NewSignal("")}
}

func (a *state) collectionEscape() bool {
	if a.modal.Peek() != "collection" || a.collectionEdit == nil {
		return false
	}
	c := a.collectionEdit
	if c.picker.Peek() != "" {
		c.picker.Set("")
		return true
	}
	if c.inspect.Peek() != "" {
		c.inspect.Set("")
		return true
	}
	if c.section.Peek() == "members" {
		if c.librarySearch.Peek() != "" {
			c.librarySearch.Set("")
			c.highlight.Set("")
			c.page.Set(0)
			return true
		}
		if a.draft.Query.Kind != "manual" {
			c.openSection("rules")
			return true
		}
	}
	return false
}
func (c *collectionCanvas) memberKey(key ui.TextKey) bool {
	if c.search == nil || c.search.Composing() || key.Mods != 0 {
		return false
	}
	switch key.Key {
	case ui.KeyUp, ui.KeyDown, ui.KeyEnter, ui.KeyPageUp, ui.KeyPageDown:
	default:
		return false
	}
	candidates := c.results().visible
	if len(candidates) == 0 {
		return true
	}
	i := slices.Index(candidates, c.highlight.Peek())
	switch key.Key {
	case ui.KeyUp:
		i--
	case ui.KeyDown:
		i++
	case ui.KeyPageUp:
		i -= collectionBatch
	case ui.KeyPageDown:
		i += collectionBatch
	case ui.KeyEnter:
		c.chooseMember(candidates[max(0, i)])
		i = max(0, i)
	}
	i = min(max(i, 0), len(candidates)-1)
	c.focusMember(candidates[i], i)
	return true
}

func (c *collectionCanvas) focusMember(id string, i int) {
	c.highlight.Set(id)
	c.page.Set(i / collectionBatch)
	ui.Current().Post(func() {
		if c.a.modal.Peek() != "collection" || c.a.collectionEdit != c {
			return
		}
		for _, r := range c.anchors {
			if r.id == id && r.view.Valid() {
				r.view.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
				return
			}
		}
	})
}

func (c *collectionCanvas) move(id, reference string, after bool) bool {
	if id == reference {
		return false
	}
	list := c.results().matches
	at := slices.Index(list, id)
	to := slices.Index(list, reference)
	if at < 0 || to < 0 {
		return false
	}
	if after {
		to++
	}
	if at < to {
		to--
	}
	if at == to {
		return false
	}
	list = slices.Delete(list, at, at+1)
	list = slices.Insert(list, to, id)
	c.change(func() { c.a.draft.Query.Order = list; c.a.draft.Sort = "默认顺序" })
	c.focusMember(id, to)
	return true
}

func (c *collectionCanvas) dropLine(point ui.Point) (string, bool) {
	if !c.list.Valid() || !inside(c.list.Bounds(), Pt{point.X, point.Y}) {
		return "", false
	}
	threshold := float32(16)
	to := ""
	after := false
	for _, anchor := range c.anchors {
		if !anchor.view.Valid() {
			continue
		}
		r := anchor.view.Bounds()
		if point.Y >= r.Y && point.Y <= r.Y+r.H {
			return anchor.id, point.Y >= mid(r).Y
		}
		gap := min(abs(point.Y-r.Y), abs(point.Y-r.Y-r.H))
		if gap < threshold {
			threshold = gap
			to = anchor.id
			after = point.Y > r.Y+r.H
		}
	}
	return to, after
}

func (c *collectionCanvas) memberPointers(button ui.Element, id string, manual bool) {
	c.anchors = append(c.anchors, resultAnchor{id, button})
	if manual {
		button.OnClick(func() { c.chooseMember(id) })
		return
	}
	var start ui.Point
	dragging := false
	button.OnClick(func() {
		if dragging {
			dragging = false
			return
		}
		c.highlight.Set("")
		if c.inspect.Peek() == id {
			c.inspect.Set("")
		} else {
			c.inspect.Set(id)
		}
	})
	button.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			start = ev.Window
			dragging = false
		case ui.PointerCancel:
			dragging = false
			c.drag.Set(collectionDrag{})
		case ui.PointerMove, ui.PointerRelease:
			if !dragging && math.Hypot(float64(ev.Window.X-start.X), float64(ev.Window.Y-start.Y)) < 6 {
				return
			}
			dragging = true
			target, after := c.dropLine(ev.Window)
			if ev.Kind == ui.PointerRelease {
				c.drag.Set(collectionDrag{})
				if target != "" {
					c.move(id, target, after)
				}
				return
			}
			c.drag.Set(collectionDrag{id, target, ev.Window.X, ev.Window.Y, after})
		}
	})
}

func (c *collectionCanvas) dropCue(id string) {
	ui.DynamicOn(func() int {
		g := c.drag.Get()
		if g.to == id && g.from != id {
			if g.after {
				return 1
			}
			return -1
		}
		return 0
	}, func(pos int) {
		if pos == 0 {
			return
		}
		cue := ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(3), s.Right(3), s.Height(2), s.Radius(1), s.Background(todayInk))
		if pos == 1 {
			cue.Style(s.Bottom(0))
		} else {
			cue.Style(s.Top(0))
		}
	})
}
func (c *collectionCanvas) dragLayer() {
	size := ui.Current().Size()
	ui.Dynamic(func() {
		g := c.drag.Get()
		if g.from == "" {
			return
		}
		e := c.a.field.entry(g.from)
		if e == nil {
			return
		}
		view := size.Get()
		x := max(8, min(g.x+15, view.Width-235))
		y := max(8, min(g.y+12, view.Height-50))
		fg := body
		if g.to != "" {
			fg = todayInk
		}
		ui.Row().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(s.Px(x)), s.Top(s.Px(y)), s.Padding(10, 13), s.MaxWidth(224),
			s.Gap(9), s.Radius(9), s.BorderWidth(1), s.BorderColor(border), s.Background(page), s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 18, Color: black.Alpha(.32)})).
			Children(func() {
				settingsIcon(entryIcon(*e), 15, fg)
				agendaLine(e.Title, 14, fg, s.Medium)
			})
	})
}
func (c *collectionCanvas) inlineDetail(e Entry) {
	a := c.a
	ui.DynamicOn(func() bool { return c.inspect.Get() == e.ID }, func(open bool) {
		if !open {
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(4, 18, 14, 36), s.NoShrink(true), a.writingMotion()).Children(func() {
			reason := "按集合条件收录"
			forced := slices.Contains(a.draft.Query.Include, e.ID)
			if forced {
				reason = "手动加入"
			} else if c.rules().Expression != "" {
				reason = "符合检索表达式"
			}
			meta := names[e.Kind] + "   ·   " + reason
			if e.Status == "done" {
				meta += "   ·   已完成"
			}
			if e.Status == "paused" {
				meta += "   ·   已暂停"
			}
			agendaLine(meta, 12, todayInk, s.Medium)
			if title := cmp.Or(e.Next, e.Progress); title != "" {
				agendaLine(title, 13, body, s.Medium)
			}
			if e.Note != "" {
				ui.Text(e.Note).Style(s.Width(s.Fill), s.LineHeight(1.6), s.MaxLines(6), s.TextColor(body), s.FontSize(14))
			}
			links := a.field.adjacent(e.ID)
			shown := 0
			for _, link := range links {
				other := a.field.entry(link.ID)
				if link.Suggested || other == nil {
					continue
				}
				if shown == 3 {
					break
				}
				shown++
				agendaLine(fmt.Sprintf("%s   ·   %s", link.Label, other.Title), 12, gray, s.Regular).Style(s.Width(s.Fill))
			}
			agendaRow(func() {
				if forced {
					agendaAction("恢复自动收录 "+e.Title, "undo", "恢复自动收录", func() { c.chooseMember(e.ID) })
				} else {
					agendaAction("始终保留 "+e.Title, "pin", "始终保留", func() { c.change(func() { a.draft.Query.Include = append(a.draft.Query.Include, e.ID) }) })
				}
				agendaAction("排除此项 "+e.Title, "minus", "排除此项", func() { c.exclude(e.ID) })
				settingsSpacer()
				agendaAction("收起成员详情", "x", "", func() { c.inspect.Set("") })
			})
		})
	})
}
func (c *collectionCanvas) exclude(id string) {
	c.change(func() {
		q := &c.a.draft.Query
		q.Include = slices.DeleteFunc(q.Include, func(x string) bool { return x == id })
		if q.Kind != "manual" && !slices.Contains(q.Exclude, id) {
			q.Exclude = append(q.Exclude, id)
		}
	})
	c.inspect.Set("")
}
