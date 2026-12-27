package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// Navigation is local. The page can walk from a goal to a supporting
// track and back without changing the field's focus or calendar anchor.
type directionSession struct {
	a                       *state
	history                 []directionVersion
	at                      int
	initial                 string
	index                   *directionIndex
	pivot                   time.Time
	unit, scope, kind, sort string
	revision                *ui.Signal[int]
	selected                *ui.Signal[string]
	rows                    *ui.Signal[[]string]
	filter                  *ui.Signal[string]
	message                 *ui.Signal[string]
	tab                     *ui.Signal[string]
	detail                  *ui.Signal[bool]
	day                     *ui.Signal[int]
	form                    *ui.Signal[*directionForm]
	query                   *ui.TextInputElement
	list                    *ui.ListElement[string, string]
	trail                   []string
	copyRequest             int
}

func (a *state) openDirections(id string) {
	anchor := a.v.Week
	if anchor.IsZero() || monday(a.today).Equal(monday(anchor)) {
		anchor = a.today
	}
	unit := "week"
	if a.v.Page == "week" && a.v.Period != "" && !a.v.Pivot.IsZero() {
		unit, anchor = a.v.Period, a.v.Pivot
	}
	item := directionRecord(&a.field, id)
	if item == nil {
		id = ""
	}
	scope := "working"
	if item != nil && item.Status != "" {
		scope = item.Status
	}
	digest := syncFingerprint(a.field)
	d := &directionSession{a: a, pivot: anchor, unit: unit, scope: scope, initial: digest,
		history:  []directionVersion{{model: a.field, digest: digest, subject: id}},
		revision: ui.NewSignal(0), selected: ui.NewSignal(id), day: ui.NewSignal(-1), tab: ui.NewSignal("progress"),
		filter: ui.NewSignal(""), message: ui.NewSignal(""), detail: ui.NewSignal(id != ""),
		rows: ui.NewSignalFunc([]string(nil), slices.Equal), form: ui.NewSignal[*directionForm](nil),
	}
	a.directions = d
	d.refresh(true)
	a.open("directions")
}

func (a *state) directionsPage() {
	if d := a.directions; d != nil {
		d.page()
	}
}
func (d *directionSession) field() *Field           { return &d.history[d.at].model }
func (d *directionSession) subject() *directionCard { return d.index.byID[d.selected.Peek()] }
func (d *directionSession) modified() bool          { return d.history[d.at].digest != d.initial }
func (d *directionSession) syncDirty() {
	f := d.form.Peek()
	d.a.dirty = d.modified() || f != nil && f.changed()
}
func (d *directionSession) narrow() bool { return ui.Current().Size().Peek().Width < 790 }
func (d *directionSession) refresh(reindex bool) {
	if reindex {
		d.index = buildDirections(d.field(), span(d.unit, d.pivot), d.a.today)
	}
	ids := d.index.filtered(d.scope, d.kind, d.filter.Peek(), d.sort)
	if !slices.Contains(ids, d.selected.Peek()) {
		id := ""
		if len(ids) > 0 {
			id = ids[0]
		} else {
			d.detail.Set(false)
		}
		d.selected.Set(id)
	}
	d.rows.Set(ids)
	d.revision.Set(d.revision.Peek() + 1)
	d.syncDirty()
}
func (d *directionSession) reveal() {
	if d.list == nil {
		return
	}
	if i := slices.Index(d.rows.Peek(), d.selected.Peek()); i >= 0 {
		d.list.ScrollTo(i, 0)
	}
}
func (d *directionSession) pick(id string, follow bool) {
	if d.index.byID[id] == nil {
		return
	}
	current := d.selected.Peek()
	if follow && current != "" && current != id {
		d.trail = append(d.trail, current)
	}
	if !slices.Contains(d.rows.Peek(), id) {
		d.scope, d.kind = "all", ""
		d.filter.Set("")
		d.selected.Set(id)
		d.refresh(false)
	}
	d.selected.Set(id)
	d.detail.Set(true)
	d.day.Set(-1)
	d.tab.Set("progress")
	d.message.Set("")
	d.reveal()
}
func (d *directionSession) back() {
	for len(d.trail) > 0 {
		id := d.trail[len(d.trail)-1]
		d.trail = d.trail[:len(d.trail)-1]
		if d.index.byID[id] != nil {
			d.pick(id, false)
			return
		}
	}
	if d.detail.Peek() && d.narrow() {
		d.detail.Set(false)
		d.reveal()
		return
	}
	d.a.cancelModal()
}
func (d *directionSession) move(delta int) {
	ids := d.rows.Peek()
	if len(ids) == 0 {
		return
	}
	idx := slices.Index(ids, d.selected.Peek())
	d.selected.Set(ids[min(len(ids)-1, max(0, idx+delta))])
	d.day.Set(-1)
	d.reveal()
}
func (d *directionSession) changePeriod(unit string, anchor time.Time) {
	d.unit = unit
	d.pivot = anchor
	d.day.Set(-1)
	d.message.Set("")
	d.refresh(true)
	d.reveal()
}
func (d *directionSession) turn(step int) {
	p := d.index.span
	t := d.a.today
	if step < 0 {
		t = p.start.AddDate(0, 0, -1)
	}
	if step > 0 {
		t = p.end
	}
	if t.Year() < 1 || t.Year() > 9999 {
		return
	}
	d.changePeriod(p.unit, t)
}
func (d *directionSession) drill(i int) {
	p := d.index.parts[i]
	switch d.unit {
	case "year":
		d.changePeriod("month", p.start)
	case "month":
		d.changePeriod("week", p.start)
	default:
		d.tab.Set("progress")
		if d.day.Peek() == i {
			d.day.Set(-1)
		} else {
			d.day.Set(i)
		}
	}
}

func (d *directionSession) edit(action, id string, fn func(*directionEdit) error) bool {
	candidate := directionEdit{*d.field()}
	if err := fn(&candidate); err != nil {
		if f := d.form.Peek(); f != nil {
			f.error.Set(err.Error())
		} else {
			d.message.Set(err.Error())
		}
		return false
	}
	digest := syncFingerprint(candidate.Field)
	if digest == d.history[d.at].digest {
		d.message.Set("没有新的改动")
		return true
	}
	d.history = append(d.history[:d.at+1], directionVersion{candidate.Field, action, id, digest})
	if len(d.history) > 60 {
		d.history = slices.Clone(d.history[len(d.history)-60:])
	}
	d.at = len(d.history) - 1
	d.copyRequest++
	d.message.Set(action)
	d.refresh(true)
	d.reveal()
	return true
}
func (d *directionSession) restore(delta int) {
	pos := d.at + delta
	if d.form.Peek() != nil || pos < 0 || pos >= len(d.history) {
		return
	}
	action, subject := d.history[max(d.at, pos)].action, d.history[max(d.at, pos)].subject
	d.at = pos
	d.copyRequest++
	if delta < 0 {
		d.message.Set("已撤销 · " + action)
	} else {
		d.message.Set("已重做 · " + action)
	}
	d.selected.Set(subject)
	d.refresh(true)
	d.reveal()
}
func (d *directionSession) toggleChoice(id string) {
	if d.unit != "week" {
		return
	}
	action := "已加入本周"
	if c := d.index.byID[id]; c != nil && c.selected() {
		action = "已从本周移除"
	}
	d.edit(action, id, func(next *directionEdit) error { return next.toggleChoice(d.index.span.start, id) })
}
func (d *directionSession) shift(id string, step int) {
	if d.unit != "week" {
		return
	}
	d.sort = ""
	d.edit("已调整本周顺序", id, func(next *directionEdit) error { return next.shiftChoice(d.index.span.start, id, step) })
}
func (d *directionSession) status(id, status string) {
	action := map[string]string{"paused": "已暂停", "done": "已完成", "": "已恢复"}[status]
	d.edit(action, id, func(next *directionEdit) error {
		return next.revise(id, func(e *Entry) { e.Status = status })
	})
}
func (d *directionSession) save() {
	if f := d.form.Peek(); f != nil && !d.applyForm(f) {
		return
	}
	if d.query != nil && d.query.Composing() {
		return
	}
	if !d.modified() {
		d.a.dismiss()
		return
	}
	if syncFingerprint(d.a.field) != d.initial {
		d.a.formError.Set("工作区已更改，已保留当前草稿。")
		return
	}
	if err := d.a.publishEdit(*d.field()); err != nil {
		d.a.formError.Set(err.Error())
		return
	}
	d.a.dismiss()
	d.a.flash("方向已保存")
}
func (d *directionSession) copy() {
	raw, err := json.MarshalIndent(d.field(), "", "  ")
	if err != nil {
		d.message.Set("无法导出工作区")
		return
	}
	d.copyRequest++
	request := d.copyRequest
	ui.Current().WriteClipboardThen(string(raw), func(err error) {
		if request != d.copyRequest {
			return
		}
		if err != nil {
			d.message.Set("无法写入剪贴板")
			return
		}
		d.message.Set("已复制包含修改的工作区 JSON")
	})
}
func (d *directionSession) openWeek(key string) {
	date := parseDay(strings.TrimPrefix(key, "week/"))
	if date.IsZero() {
		return
	}
	d.changePeriod("week", date)
	d.tab.Set("journal")
}
func (d *directionSession) weeklySummary(c *directionCard) string {
	if d.unit == "week" {
		if c.selected() {
			return fmt.Sprintf("本周关注 · %d", c.rank)
		}
		return "加入本周"
	}
	return fmt.Sprintf("关注 %d 周", len(c.weeks))
}
