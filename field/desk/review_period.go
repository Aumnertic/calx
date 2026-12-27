package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

type periodReviewSession struct {
	a              *state
	span           period
	original       Journal
	evidence       *evidenceCollection
	snapshots      map[period]periodSnapshot
	trail          []period
	active         *ui.Signal[period]
	stage          *ui.Signal[string]
	category       *ui.Signal[string]
	subject, query *ui.Signal[string]
	writing        *ui.Signal[bool]
	target         *ui.Signal[int]
	message        *ui.Signal[string]
	expanded       *ui.Signal[int]
	lines          [2]sheetDraft
	search         *ui.TextInputElement
	list           ui.Element
	copyRequest    int
	// Remember exactly which lines were inserted through this session.
	// Pre-existing journal text is never taken out by a selection toggle.
	added [2]map[string]bool
}

func (a *state) openCalendarReview(unit string, anchor time.Time) {
	if anchor.IsZero() {
		anchor = a.today
	}
	if m := a.agenda; m != nil && a.modal.Peek() == "agenda" {
		m.panel.Set("")
		m.returning = true
	}
	if unit != "year" && unit != "month" {
		a.openReviewAt(anchor)
		return
	}
	p := span(unit, anchor)
	j := a.field.Board.Periods[p.key()]
	r := &periodReviewSession{a: a, span: p, original: j, evidence: collectPeriodEvidence(&a.field, p, a.today), snapshots: map[period]periodSnapshot{},
		active: ui.NewSignal(p), stage: ui.NewSignal("overview"), category: ui.NewSignal("all"), subject: ui.NewSignal(""), query: ui.NewSignal(""),
		writing: ui.NewSignal(false), target: ui.NewSignal(1), message: ui.NewSignal(""), expanded: ui.NewSignal(-1),
		lines: [2]sheetDraft{{text: a.input}, {text: a.body}}, added: [2]map[string]bool{{}, {}},
	}
	a.periodReview = r
	a.open("periodReview")
	a.input.Set(j.Outlook)
	a.body.Set(j.Reflection)
}

func (r *periodReviewSession) snapshot(p period) periodSnapshot {
	if cached, ok := r.snapshots[p]; ok {
		return cached
	}
	result := r.evidence.summarize(p)
	r.snapshots[p] = result
	return result
}
func (r *periodReviewSession) changed() bool {
	return r.a.input.Get() != r.original.Outlook || r.a.body.Get() != r.original.Reflection
}
func (r *periodReviewSession) capture() Journal {
	return Journal{Outlook: r.a.input.Peek(), Reflection: r.a.body.Peek()}
}
func (r *periodReviewSession) composing() bool {
	return r.lines[0].composing() || r.lines[1].composing() || r.search != nil && r.search.Composing()
}
func (r *periodReviewSession) edited() {
	r.message.Set("")
	r.copyRequest++
	r.a.dirty = r.capture() != r.original
}
func (r *periodReviewSession) save() {
	if r.composing() {
		return
	}
	value := r.capture()
	if value == r.original {
		r.a.dismiss()
		return
	}
	key := r.span.key()
	if current := r.a.field.Board.Periods[key]; current != r.original && current != value {
		r.a.formError.Set("这篇手记有其他改动，请保留当前草稿。")
		return
	}
	next := r.a.field.clone()
	if next.Board.Periods == nil {
		next.Board.Periods = map[string]Journal{}
	}
	next.Board.Periods[key] = value
	if err := r.a.publishEdit(next); err != nil {
		r.a.formError.Set(err.Error())
		return
	}
	r.a.dismiss()
	r.a.flash(r.span.name + "手记已保存")
}
func (r *periodReviewSession) copy() {
	if r.composing() {
		return
	}
	text := fmt.Sprintf("# %s\n\n## 展望\n\n%s\n\n## %s报\n\n%s", r.span.label(), r.a.input.Peek(), r.span.name, r.a.body.Peek())
	r.copyRequest++
	seq := r.copyRequest
	ui.Current().WriteClipboardThen(text, func(err error) {
		if r.copyRequest != seq {
			return
		}
		if err != nil {
			r.message.Set("复制失败，请手动复制")
			return
		}
		r.message.Set("已复制整篇草稿")
	})
}
func (r *periodReviewSession) selectScope(p period) {
	r.active.Set(p)
	r.subject.Set("")
	r.query.Set("")
	r.category.Set("all")
	r.expanded.Set(-1)
	r.list.ScrollTo(0, 0)
}
func (r *periodReviewSession) drill(p period) {
	if r.composing() {
		return
	}
	r.trail = append(r.trail, r.active.Peek())
	r.selectScope(p)
	if p.unit == "day" {
		r.showEvidence("all", "")
	}
}
func (r *periodReviewSession) ascend() {
	if n := len(r.trail); n > 0 {
		p := r.trail[n-1]
		r.trail = r.trail[:n-1]
		r.selectScope(p)
	}
	r.stage.Set("overview")
}
func (r *periodReviewSession) showEvidence(category, subject string) {
	if r.composing() {
		return
	}
	r.subject.Set(subject)
	r.category.Set(category)
	r.query.Set("")
	r.expanded.Set(-1)
	r.writing.Set(false)
	r.stage.Set("material")
	r.list.ScrollTo(0, 0)
}
func (r *periodReviewSession) write(i int) {
	if r.composing() {
		return
	}
	r.target.Set(i)
	r.writing.Set(true)
	r.stage.Set("material")
	ui.Current().Post(func() {
		if r.a.modal.Peek() == "periodReview" && r.lines[i].editor != nil {
			r.lines[i].editor.Focus()
		}
	})
}
func (r *periodReviewSession) fieldLabel(i int) string {
	if i == 0 {
		return "展望"
	}
	return r.span.name + "报"
}

func (r *periodReviewSession) filtered() []int {
	p, kind, filter, subject := r.active.Get(), r.category.Get(), strings.TrimSpace(r.query.Get()), r.subject.Get()
	var rows []int
	for _, i := range r.snapshot(p).samples {
		item := r.evidence.items[i]
		match := kind == "all" || kind == item.kind || kind == "review" && (item.kind == "pending" || item.kind == "reviewed") ||
			kind == "journal" && (item.kind == "note" || item.kind == "focus" || item.kind == "carry")
		if match && item.matches(&r.a.field, filter, subject) {
			rows = append(rows, i)
		}
	}
	return rows
}

// Insert the selected evidence as one native edit. All source dates,
// labels and linked directions are visible before the selection is made.
func (r *periodReviewSession) merge(rows []int) {
	if r.composing() {
		return
	}
	field := r.target.Peek()
	draft := r.lines[field]
	if draft.editor == nil {
		return
	}
	text := draft.text.Peek()
	have := reviewLines(text)
	var additions []string
	for _, idx := range rows {
		if idx < 0 || idx >= len(r.evidence.items) {
			continue
		}
		item := r.evidence.items[idx]
		line := item.line(&r.a.field)
		if have[line] {
			continue
		}
		have[line] = true
		additions = append(additions, line)
	}
	if len(additions) == 0 {
		r.message.Set("这些记录已在" + r.fieldLabel(field) + "中")
		return
	}
	var block strings.Builder
	for i, line := range additions {
		needsBreak := i > 0 || len(text) > 0 && !strings.HasSuffix(text, "\n")
		if needsBreak {
			block.WriteByte('\n')
		}
		block.WriteString(line)
		r.added[field][line] = needsBreak
	}
	pos := utf8.RuneCountInString(text)
	draft.editor.ReplaceText(pos, pos, block.String())
	r.edited()
	r.message.Set(fmt.Sprintf("已加入%s · %d 条", r.fieldLabel(field), len(additions)))
}
func (r *periodReviewSession) toggle(i int) {
	if r.composing() {
		return
	}
	target := r.target.Peek()
	line := r.evidence.items[i].line(&r.a.field)
	d := r.lines[target]
	text := d.text.Peek()
	lines := strings.Split(text, "\n")
	pos := slices.Index(lines, line)
	if pos < 0 {
		r.merge([]int{i})
		return
	}
	start := 0
	for _, s := range lines[:pos] {
		start += utf8.RuneCountInString(s) + 1
	}
	end := start + utf8.RuneCountInString(line)
	newline, owned := r.added[target][line]
	if !owned || slices.Contains(lines[pos+1:], line) {
		r.write(target)
		d.editor.SetTextSelection(start, end)
		r.message.Set("已定位到原有手记")
		return
	}
	if pos+1 < len(lines) {
		end++
	} else if pos > 0 && newline {
		start--
	}
	d.editor.ReplaceText(start, end, "")
	r.edited()
}
