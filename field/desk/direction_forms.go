package main

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type directionValues struct {
	title, note, next, progress, date, clock, interval, due, kind, group, target string
}
type directionForm struct {
	details, choose                                                              *ui.Signal[bool]
	parent                                                                       *directionForm
	heading                                                                      *ui.TextAreaElement
	mode, subject                                                                string
	original                                                                     directionValues
	title, note, next, progress, date, clock, interval, due, kind, group, target *ui.Signal[string]
	query, error                                                                 *ui.Signal[string]
	discard                                                                      *ui.Signal[bool]
	edge                                                                         directionPeer
	fields                                                                       []func() bool
	inputs                                                                       map[*ui.Signal[string]]*ui.TextInputElement
}

func (f *directionForm) snapshot() directionValues {
	return directionValues{f.title.Peek(), f.note.Peek(), f.next.Peek(), f.progress.Peek(), f.date.Peek(), f.clock.Peek(), f.interval.Peek(), f.due.Peek(), f.kind.Peek(), f.group.Peek(), f.target.Peek()}
}
func (f *directionForm) changed() bool { return f.choose.Peek() || f.snapshot() != f.original }
func (f *directionForm) watch() bool {
	f.choose.Get()
	for _, field := range []*ui.Signal[string]{f.title, f.note, f.next, f.progress, f.date, f.clock, f.interval, f.due, f.kind, f.group, f.target} {
		field.Get()
	}
	return f.changed()
}
func (f *directionForm) composing() bool {
	for _, fn := range f.fields {
		if fn() {
			return true
		}
	}
	return false
}
func (f *directionForm) label() string {
	switch f.mode {
	case "new":
		return "新建方向"
	case "edit":
		return "编辑方向"
	case "log":
		return "记录进展"
	case "dates":
		return "回看与截止"
	case "link":
		return "建立关联"
	case "remove":
		return "解除关联"
	case "journal":
		return "编辑周手记"
	}
	return ""
}
func (d *directionSession) begin(mode string) *directionForm {
	return d.beginContext(mode, nil)
}
func (d *directionSession) beginContext(mode string, parent *directionForm) *directionForm {
	v := directionValues{}
	id := d.selected.Peek()
	e := directionRecord(d.field(), id)
	if e == nil && mode != "new" {
		return nil
	}
	switch mode {
	case "new":
		v.kind = "track"
		if d.kind != "" {
			v.kind = d.kind
		}
		if parent != nil && e != nil {
			v.title = strings.TrimSpace(parent.query.Peek())
			if e.Kind == "track" {
				v.kind = "goal"
			} else {
				v.kind = "track"
			}
		}
	case "edit":
		v.title, v.note, v.next, v.progress, v.group, v.kind = e.Title, e.Note, e.Next, e.Progress, e.Group, e.Kind
	case "log":
		v.date, v.kind = day(d.a.today), "activity"
	case "dates":
		v.date, v.due = e.Review, e.Due
		if e.ReviewEvery > 0 {
			v.interval = strconv.Itoa(e.ReviewEvery)
		}
	case "link":
		v.kind = "supports"
	case "journal":
		v.date = weekKey(d.pivot)
		entry := d.field().Board.Periods[v.date]
		v.title, v.note = entry.Outlook, entry.Reflection
	}
	f := &directionForm{mode: mode, subject: id, original: v,
		details: ui.NewSignal(false), choose: ui.NewSignal(false), parent: parent,
		title: ui.NewSignal(v.title), note: ui.NewSignal(v.note), next: ui.NewSignal(v.next), progress: ui.NewSignal(v.progress),
		date: ui.NewSignal(v.date), clock: ui.NewSignal(v.clock), interval: ui.NewSignal(v.interval), due: ui.NewSignal(v.due),
		kind: ui.NewSignal(v.kind), group: ui.NewSignal(v.group), target: ui.NewSignal(v.target),
		query: ui.NewSignal(""), error: ui.NewSignal(""), discard: ui.NewSignal(false),
	}
	d.message.Set("")
	d.form.Set(f)
	return f
}
func (d *directionSession) endForm() {
	d.form.Set(nil)
	d.syncDirty()
}
func (d *directionSession) abandonForm() {
	if f := d.form.Peek(); f != nil && f.parent != nil {
		d.form.Set(f.parent)
		d.syncDirty()
		return
	}
	d.endForm()
}
func (d *directionSession) cancelForm() {
	if f := d.form.Peek(); f != nil && f.changed() {
		f.discard.Set(!f.discard.Peek())
		return
	}
	d.abandonForm()
}

func (f *directionForm) invalid(sig *ui.Signal[string], msg string) error {
	if sig == f.title && f.heading != nil {
		f.heading.Focus()
	}
	if el := f.inputs[sig]; el != nil {
		if !f.details.Peek() && (f.mode == "new" || f.mode == "log") {
			f.details.Set(true)
			ui.Current().Post(func() { el.Focus() })
		} else {
			el.Focus()
		}
	}
	return errors.New(msg)
}
func (d *directionSession) applyForm(f *directionForm) bool {
	if d.form.Peek() != f || f.composing() || f.discard.Peek() {
		return false
	}
	v := f.snapshot()
	id := f.subject
	if f.mode == "new" {
		id = nextDirectionID(d.field(), v.kind)
	}
	if !d.edit(f.label(), id, func(next *directionEdit) error {
		switch f.mode {
		case "new", "edit":
			title := strings.TrimSpace(v.title)
			if title == "" {
				return f.invalid(f.title, "请填写方向名称")
			}
			if f.mode == "new" {
				due, err := directionDate(v.due)
				if err != nil {
					return f.invalid(f.due, err.Error())
				}
				e := Entry{ID: id, Kind: v.kind, Title: title, At: day(d.a.today), Next: v.next, Note: v.note, Due: due}
				if e.Kind == "track" {
					e.Group = v.group
					e.Progress = v.progress
				}
				if err := next.add(e); err != nil {
					return err
				}
				if f.parent != nil {
					if err := next.connectOriented(f.subject, id, f.parent.kind.Peek()); err != nil {
						return err
					}
				}
				if f.choose.Peek() && d.unit == "week" {
					return next.toggleChoice(d.index.span.start, id)
				}
				return nil
			}
			return next.revise(id, func(e *Entry) {
				if e.Title != v.title {
					e.Title = title
				}
				e.Note, e.Next, e.Progress = v.note, v.next, v.progress
				if e.Kind == "track" {
					e.Group = v.group
				}
			})
		case "dates":
			review, err := directionDate(v.date)
			if err != nil {
				return f.invalid(f.date, err.Error())
			}
			due, err := directionDate(v.due)
			if err != nil {
				return f.invalid(f.due, err.Error())
			}
			interval := 0
			if input := strings.TrimSpace(v.interval); input != "" {
				interval, err = strconv.Atoi(input)
				if err != nil || interval < 1 || interval > 3660 {
					return f.invalid(f.interval, "回看间隔应为 1 至 3660 天，或留空")
				}
			}
			return next.revise(id, func(e *Entry) { e.Review, e.Due, e.ReviewEvery = review, due, interval })
		case "log":
			if strings.TrimSpace(v.title) == "" {
				return f.invalid(f.title, "请填写记录标题")
			}
			date, err := directionDate(v.date)
			if err != nil || date == "" {
				return f.invalid(f.date, "请填写有效日期，格式为 YYYY-MM-DD")
			}
			if at := strings.TrimSpace(v.clock); at != "" {
				t, err := time.Parse("15:04", at)
				if err != nil {
					return f.invalid(f.clock, "时间请使用 HH:MM")
				}
				date += "T" + t.Format("15:04")
			}
			return next.record(id, Entry{ID: nextDirectionID(&next.Field, v.kind), Kind: v.kind, Title: strings.TrimSpace(v.title), Note: v.note, At: date})
		case "link":
			if v.target == "" {
				return errors.New("请选择要关联的方向")
			}
			return next.connectOriented(id, v.target, v.kind)
		case "remove":
			return next.detach(f.edge)
		case "journal":
			next.setDirectionJournal(v.date, Journal{Outlook: v.title, Reflection: v.note})
			return nil
		}
		return errors.New("暂时无法应用这项修改")
	}) {
		return false
	}
	d.endForm()
	switch f.mode {
	case "new":
		d.scope, d.kind = "working", ""
		d.filter.Set("")
		d.refresh(false)
		d.pick(id, false)
		if f.parent != nil {
			d.tab.Set("links")
		}
	case "link", "remove":
		d.tab.Set("links")
	case "log":
		if v.kind == "activity" {
			logged := parseDay(strings.TrimSpace(v.date))
			if !d.index.span.contains(day(logged)) {
				d.changePeriod(d.unit, logged)
			}
			d.day.Set(-1)
			d.tab.Set("progress")
		} else {
			d.tab.Set("links")
		}
	}
	return true
}
