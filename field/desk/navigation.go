package main

import (
	"cmp"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// Keep keyboard travel separate from opening a preview. The screen order
// changes with the viewport; the selected IDs don't.
func (a *state) subject() string { return cmp.Or(a.work.chosen, a.v.Selected, a.v.ID) }
func (a *state) selection(id string) []string {
	if len(a.work.picked) > 0 && (id == "" || slices.Contains(a.work.picked, id)) {
		return slices.Clone(a.work.picked)
	}
	if a.field.entry(id) != nil {
		return []string{id}
	}
	return nil
}
func (a *state) visibleIDs() []string {
	if a.directory() {
		return nil
	}
	var ids []string
	seen := map[string]bool{}
	for _, t := range a.spatialOrder() {
		if !seen[t.ID] {
			ids = append(ids, t.ID)
			seen[t.ID] = true
		}
	}
	return ids
}
func (a *state) pick(id string, extend bool) {
	w := &a.work
	if extend && w.anchor != "" {
		ids := a.visibleIDs()
		i, j := slices.Index(ids, w.anchor), slices.Index(ids, id)
		if i >= 0 && j >= 0 {
			w.picked = slices.Clone(ids[min(i, j) : max(i, j)+1])
			w.chosen = id
			a.repaint()
			return
		}
	}
	w.picked = toggle(w.picked, id)
	w.anchor = id
	w.chosen = id
	a.repaint()
}
func (a *state) clearPicked() {
	a.work.chosen = ""
	a.work.picked = nil
	a.work.anchor = ""
	a.repaint()
}
func (a *state) moveCursor(key ui.Key, mods ui.Modifiers) {
	pos := a.spatialOrder()
	if len(pos) == 0 {
		return
	}
	i := slices.IndexFunc(pos, func(t target) bool { return t.ID == a.subject() })
	best := 0
	if i < 0 && (a.directory() || a.inCanvas()) {
		best = 0
	} else if i < 0 {
		delta := float32(math.MaxFloat32)
		for j, t := range pos {
			c := mid(t.R)
			bar := mid(a.work.layout.bar)
			d := float32(math.Hypot(float64(c.X-bar.X), float64(c.Y-bar.Y)))
			if d < delta {
				delta = d
				best = j
			}
		}
	} else if key == ui.KeyTab {
		step := 1
		if mods&ui.Shift != 0 {
			step = -1
		}
		best = (i + step + len(pos)) % len(pos)
	} else {
		best = i
		cost := float32(math.MaxFloat32)
		at := mid(pos[i].R)
		for j, r := range pos {
			if j == i || r.ID == pos[i].ID {
				continue
			}
			to := mid(r.R)
			along, across := to.X-at.X, to.Y-at.Y
			if key == ui.KeyUp || key == ui.KeyDown {
				along, across = across, along
			}
			if key == ui.KeyUp || key == ui.KeyLeft {
				along = -along
			}
			if along < 1 {
				continue
			}
			n := along + float32(math.Abs(float64(across)))*2.1
			if n < cost {
				best = j
				cost = n
			}
		}
	}
	id := pos[best].ID
	if mods&ui.Shift != 0 && key != ui.KeyTab && !a.directory() {
		if a.work.anchor == "" && i >= 0 {
			a.work.anchor = pos[i].ID
		}
		a.pick(id, true)
	} else {
		a.work.chosen = id
	}
	a.reveal(id)
}
func (a *state) reveal(id string) {
	for _, t := range a.work.layout.positions {
		if t.ID != id {
			continue
		}
		box := a.work.layout.bounds
		r := t.R
		bar := a.work.layout.bar
		top := box.Y + 3
		low := box.Y + box.H - 3
		if !a.inCanvas() && !a.atHome() && bar.Y <= top+a.work.layout.above {
			top = bar.Y + bar.H + a.work.layout.below + 5
		}
		if bar.Y+bar.H+a.work.layout.below >= low {
			low = bar.Y - a.work.layout.above - 5
		}
		if r.Y < top {
			a.v.Scroll += r.Y - top
		} else if r.Y+r.H > low {
			a.v.Scroll += r.Y + r.H - low
		}
		a.repaint()
		return
	}
	a.work.revealID = id
	a.repaint()
}
func (a *state) browserForward() {
	w := &a.work
	for len(w.forward) > 0 {
		next := w.forward[len(w.forward)-1]
		w.forward = w.forward[:len(w.forward)-1]
		if !a.valid(next) {
			continue
		}
		a.history = append(a.history, a.v)
		a.v = next
		a.animate()
		a.resumeCalendar()
		return
	}
}
func (a *state) batchStage(ids []string) {
	if len(ids) == 0 {
		return
	}
	before := len(a.field.Tray)
	next := a.field.clone()
	for _, id := range ids {
		if a.field.entry(id) != nil && !slices.Contains(next.Tray, id) {
			next.Tray = append(next.Tray, id)
		}
	}
	n := len(next.Tray) - before
	if !a.publishForm(next) {
		return
	}
	a.clearPicked()
	if n > 0 {
		a.flash(fmt.Sprintf("已暂存 %d 条", n))
	} else {
		a.flash("已在暂存中")
	}
}
func (a *state) putInCollection(id string, ids []string) {
	next := a.field.clone()
	c := next.collection(id)
	if c == nil || len(ids) == 0 {
		return
	}
	for _, i := range ids {
		c.Query.Exclude = slices.DeleteFunc(c.Query.Exclude, func(k string) bool { return k == i })
		if !slices.Contains(c.Query.Include, i) {
			c.Query.Include = append(c.Query.Include, i)
		}
	}
	if !a.publishForm(next) {
		return
	}
	a.clearPicked()
	a.flash(fmt.Sprintf("%d 条已加入「%s」", len(ids), c.Title))
}
func (a *state) archive(ids []string, recover bool) {
	if len(ids) == 0 {
		return
	}
	next := a.field.clone()
	if next.Bin == nil {
		next.Bin = map[string]string{}
	}
	for _, id := range ids {
		if a.field.entry(id) == nil {
			continue
		}
		if recover {
			delete(next.Bin, id)
		} else {
			next.Bin[id] = time.Now().Format(time.RFC3339)
			next.Tray = slices.DeleteFunc(next.Tray, func(i string) bool { return id == i })
		}
	}
	if !a.publishForm(next) {
		return
	}
	a.clearPicked()
	if !recover && next.Bin[a.v.ID] != "" {
		a.reset()
	} else {
		a.v.Selected = ""
	}
	a.repaint()
	if recover {
		a.flash("已还原，原有关联已保留")
	} else {
		a.flash("已移到回收站，⌘ Z 撤销")
	}
}
func (a *state) toggleShelf(mode string, peek bool) {
	a.work.flyout = mode
	a.work.peek = peek
	a.work.flyOffset = 0
	a.repaint()
}
func (a *state) movePointer(p Pt, h hit) {
	a.work.pointer = p
	if h.cmd == "shelf" && a.menu.cmd == "" && a.work.flyout == "" && !a.typing.Peek() {
		a.toggleShelf(h.id, true)
	}
	if a.work.peek && h.cmd != "shelf" && !inside(inset(a.work.flyBox, -15), p) {
		a.toggleShelf("", false)
	}
}
func (a *state) handleRowRelease(p Pt) {
	ids := a.selection(a.press.id)
	dest := a.at(p)
	switch {
	case dest.cmd == "shelf" && dest.id == "tray" || a.work.flyout == "tray" && inside(a.work.flyBox, p) || dest.cmd == "week":
		a.batchStage(ids)
	case dest.cmd == "dropInto":
		a.putInCollection(dest.id, ids)
	case dest.cmd == "deskOpen":
		a.openDesk(ids)
	case dest.cmd == "view" && dest.id == "trash":
		a.archive(ids, false)
	default:
		if a.v.Page == "collection" && a.listed() && dest.cmd == "row" {
			a.reorder(a.v.ID, a.press.id, dest.id)
			return
		}
		for id, r := range a.cardFrames {
			if !inside(r, p) {
				continue
			}
			if id == a.work.draggingFrom && dest.cmd == "row" {
				if a.listed() {
					a.reorder(id, a.press.id, dest.id)
				}
				return
			}
			a.putInCollection(id, ids)
			return
		}
	}
}
func (a *state) reorder(id, from, to string) {
	c := a.field.collection(id)
	if c == nil || from == to {
		return
	}
	if c.Sort != "" && c.Sort != "默认顺序" {
		a.flash("请先将集合切换到默认顺序")
		return
	}
	ids := a.field.run(c.Query, "", a.v.Week, a.today)
	i, j := slices.Index(ids, from), slices.Index(ids, to)
	if i < 0 || j < 0 {
		return
	}
	next := a.field.clone()
	ids = slices.Delete(ids, i, i+1)
	ids = slices.Insert(ids, j, from)
	next.collection(id).Query.Order = ids
	if !a.publishForm(next) {
		return
	}
	a.work.chosen = from
	a.flash("已调整集合中的顺序")
}
func (a *state) nudge(delta int) {
	id := a.subject()
	if a.v.Page == "collection" && len(a.blocksCache) > 0 {
		c := a.blocksCache[0]
		i := slices.Index(c.IDs, id)
		if i >= 0 && i+delta >= 0 && i+delta < len(c.IDs) {
			a.reorder(c.ID, id, c.IDs[i+delta])
		}
		return
	}
	for _, item := range a.work.layout.rows {
		i := slices.Index(item.IDs, id)
		j := i + delta
		if i >= 0 && j >= 0 && j < len(item.IDs) {
			a.reorder(item.ID, id, item.IDs[j])
			return
		}
	}
}

func (a *state) action(h hit) bool {
	id := h.id
	w := &a.work
	switch h.cmd {
	case "recenter":
		a.v.Pan = Pt{}
		a.v.Scroll = 0
		a.repaint()
	case "unit":
		a.changePeriod(id)
	case "pivot":
		t := parseDay(id)
		a.v.Pivot = t
		a.v.Week = monday(t)
		if a.v.Period == "year" {
			a.v.Period = "month"
		} else {
			a.v.Period = "week"
		}
		a.v.Scroll = 0
		a.animate()
	case "day":
		when, target, _ := strings.Cut(id, "/")
		a.selectDay(target, when)
	case "log":
		a.logActivity(id, day(a.today))
	case "deleteCollection":
		a.edited = id
		a.open("deleteCollection")
	case "jump":
		a.jump(id)
	case "shelf":
		a.toggleShelf(id, false)
	case "map":
		if a.listed() {
			a.toggleList()
		}
	case "list":
		a.toggleList()
	case "deskOpen":
		a.openDesk(a.selection(id))
	case "sync":
		a.openSync()
	case "undo", "redo":
		a.restore(h.cmd == "undo")
	case "forward":
		a.browserForward()
	case "archive":
		a.archive(a.selection(id), false)
	case "restoreEntry":
		a.archive([]string{id}, true)
	case "restoreAll":
		var ids []string
		for k := range a.field.Bin {
			ids = append(ids, k)
		}
		a.archive(ids, true)
	case "unpick":
		a.clearPicked()
	case "batchDesk":
		a.openDesk(a.selection(""))
	case "batchStage":
		a.batchStage(a.selection(""))
	case "addIn":
		if c := a.field.collection(id); c != nil {
			a.newEntry()
			w.createIn = id
			if slices.Contains(kinds, c.Query.Kind) {
				a.kind.Set(c.Query.Kind)
			}
			if c.Query.Group != "" {
				a.group.Set(c.Query.Group)
			}
			if c.Query.Kind == "event" {
				a.openAgenda()
				a.agenda.createIn = id
				a.newAgendaEvent(a.agenda.date, a.agenda.minute)
			} else {
				a.beginProse()
			}
		}
	case "rowMenu":
		a.menu = h
	case "removeMember":
		next := a.field.clone()
		if c := next.collection(w.contextCard); c != nil {

			c.Query.Include = slices.DeleteFunc(c.Query.Include, func(k string) bool { return k == id })
			if !slices.Contains(c.Query.Exclude, id) {
				c.Query.Exclude = append(c.Query.Exclude, id)
			}
			if !a.publishForm(next) {
				return true
			}
			a.flash("仅从当前集合移除")
		}
	case "cloneEntry":
		next := a.field.clone()
		if e := next.entry(id); e != nil {

			dup := *e
			dup.ID = fmt.Sprintf("copy-%d", time.Now().UnixNano())
			dup.Title += " · 副本"
			dup.Source = ""
			dup.Ref = ""
			dup.At = time.Now().Format("2006-01-02T15:04")
			next.Board.Entries = append(next.Board.Entries, dup)
			if !a.publishForm(next) {
				return true
			}
			a.preview(dup.ID)
		}
	case "pinRecord":
		next := a.field.clone()

		next.Board.Pins = toggle(next.Board.Pins, id)
		if !a.publishForm(next) {
			return true
		}
	case "pause":
		next := a.field.clone()
		if e := next.entry(id); e != nil && e.Kind == "track" {

			if e.Status == "paused" {
				e.Status = ""
			} else {
				e.Status = "paused"
			}
			if !a.publishForm(next) {
				return true
			}
		}
	case "toggleDone":
		next := a.field.clone()
		if e := next.entry(id); e != nil && (e.Kind == "todo" || e.Kind == "goal") {

			if e.Status == "done" {
				e.Status = ""
			} else {
				e.Status = "done"
			}
			if !a.publishForm(next) {
				return true
			}
		}
	default:
		return false
	}
	a.repaint()
	return true
}
func (a *state) cardUnder(p Pt) string {
	if a.v.Page == "collection" && inside(a.work.layout.bounds, p) && !inside(a.pane, p) {
		return a.v.ID
	}
	for id, r := range a.cardFrames {
		if inside(r, p) {
			return id
		}
	}
	return ""
}
func (a *state) shortcut(e ui.KeyEvent) bool {
	if a.trailShortcut(e.Key, e.Mods) {
		return true
	}
	mod := e.Mods&(ui.Ctrl|ui.Super) != 0
	if mod {
		switch e.Key {
		case ui.KeySlash:
			a.open("keys")
		case ui.KeyComma:
			a.openSettings()
		case ui.KeyD:
			if id := a.subject(); runtime.GOOS != "js" && a.field.entry(id) != nil && a.v.Page != "trash" {
				a.action(hit{cmd: "cloneEntry", id: id})
			} else {
				return false
			}
		case ui.KeyR:
			if runtime.GOOS == "js" || a.v.Page != "collection" {
				return false
			}
			a.collectionForm(a.v.ID)
		case ui.KeyBackspace:
			if e.Mods&ui.Shift != 0 {
				return false
			}
			a.archive(a.selection(a.subject()), a.v.Page == "trash")
		case ui.KeyZ:
			a.restore(e.Mods&ui.Shift == 0)
		case ui.KeyK:
			a.search()
		case ui.KeyBracketLeft, ui.KeyLeft:
			a.back()
		case ui.KeyBracketRight, ui.KeyRight:
			a.browserForward()
		case ui.KeyEnter:
			a.openDesk(a.selection(a.subject()))
		case ui.KeyO:
			if e.Mods&ui.Shift == 0 {
				return false
			}
			a.openFileBrowser()
		case ui.KeyN:
			if e.Mods&ui.Shift != 0 {
				if len(a.work.picked) > 0 {
					a.composeSelection()
				} else {
					a.collectionForm("")
				}
			} else {
				a.startCapture("")
			}
		case ui.KeyA:
			a.work.picked = a.visibleIDs()
			a.repaint()
		case ui.KeyL:
			a.toggleList()
		case ui.KeyP:
			if a.v.Page == "week" {
				a.open("week")
			} else {
				a.openDesk(a.selection(a.subject()))
			}
		case ui.Key0:
			a.reset()
		case ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5:
			a.openCalendarMode(calendarNumberKey(e.Key))
		default:
			return false
		}
		return true
	}
	id := a.subject()
	switch e.Key {
	case ui.KeySlash:
		return true
	case ui.KeySpace:
		if a.field.entry(id) != nil {
			a.pick(id, false)
		} else {
			return false
		}
	case ui.KeyTab, ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown:
		if e.Mods&ui.Alt != 0 {
			delta := 1
			if e.Key == ui.KeyLeft || e.Key == ui.KeyUp {
				delta = -1
			}
			a.nudge(delta)
		} else {
			a.moveCursor(e.Key, e.Mods)
		}
	case ui.KeyPageUp:
		a.shift(Pt{}, -a.size.Y*.67)
	case ui.KeyPageDown:
		a.shift(Pt{}, a.size.Y*.67)
	case ui.KeyEnter:
		if a.directory() && a.field.collection(id) != nil {
			a.visit("collection", id)
			return true
		}
		if a.field.entry(id) != nil {
			if e.Mods&ui.Alt != 0 {
				a.focus(id)
			} else if e.Mods&ui.Shift != 0 {
				a.preview(id)
			} else {
				a.enter(id)
			}
		}
	case ui.KeyF:
		if a.field.entry(id) == nil {
			return false
		}
		a.focus(id)
	case ui.KeyE:
		if (a.v.Page == "collection" || a.directory()) && a.field.collection(id) != nil && a.field.entry(id) == nil {
			a.onRelease = hit{cmd: "collectionFile", id: id}
			return true
		}
		if a.field.entry(id) == nil {
			return false
		}
		cmd := "edit"
		if e.Mods&ui.Shift != 0 {
			cmd = "textEdit"
		}
		a.onRelease = hit{cmd: cmd, id: id}
	case ui.KeyP:
		if a.origin == nil {
			return false
		}
		a.togglePin(id)
	case ui.KeyL:
		if a.field.entry(id) == nil {
			return false
		}
		a.onRelease = hit{cmd: "link", id: id}
	case ui.KeyBackspace:
		a.back()
	case ui.KeyHome, ui.Key0:
		a.reset()
	case ui.KeyT:
		if a.field.entry(id) == nil {
			return false
		}
		a.stage(id)
	case ui.KeyDelete:
		a.archive(a.selection(id), a.v.Page == "trash")
	default:
		return false
	}
	return true
}
