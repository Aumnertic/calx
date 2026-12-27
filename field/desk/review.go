package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

const (
	reviewReport = iota
	reviewPlan
	reviewRead
)

// A review owns two fragments of two journals. The other two fragments,
// schedules, activities and completion states never belong to this edit.
type reviewSession struct {
	carry        carrySession
	a            *state
	data         reviewMaterial
	drafts       [2]sheetDraft
	originals    [2]string
	tray         []string
	trayRevision *ui.Signal[int]
	stage        *ui.Signal[int]
	source       *ui.Signal[reviewSource]
	day          *ui.Signal[int]
	search       *ui.Signal[string]
	expanded     *ui.Signal[string]
	message      *ui.Signal[string]
	writing      *ui.Signal[bool]
	searchBox    *ui.TextInputElement
	materials    ui.Element
	copyRequest  int
}

func (a *state) openReview() {
	anchor := a.v.Week
	if anchor.IsZero() {
		anchor = a.today
	}
	a.openReviewAt(anchor)
}
func (a *state) openReviewAt(anchor time.Time) {
	m := collectReview(&a.field, anchor, a.today)
	r := &reviewSession{
		carry: newCarrySession(&a.field),
		a:     a, data: m, tray: slices.Clone(a.field.Tray), trayRevision: ui.NewSignal(0),
		stage: ui.NewSignal(reviewReport), source: ui.NewSignal(reviewActivity), day: ui.NewSignal(-1),
		search: ui.NewSignal(""), expanded: ui.NewSignal(""), message: ui.NewSignal(""), writing: ui.NewSignal(false),
	}
	r.originals = [2]string{a.field.Board.Periods[m.week.key()].Reflection, a.field.Board.Periods[m.next.key()].Outlook}
	for i, v := range r.originals {
		r.drafts[i].text = ui.NewSignal(v)
	}
	a.review = r
	a.open("review")
}

func (r *reviewSession) changed() bool {
	if e := r.carry.editor.Get(); e != nil && (e.action.Get() != "" || e.reason.Get() != "") {
		return true
	}
	r.trayRevision.Get()
	return r.drafts[0].text.Get() != r.originals[0] || r.drafts[1].text.Get() != r.originals[1] || !slices.Equal(r.tray, r.a.field.Tray) || len(r.carry.pending) > 0
}
func (r *reviewSession) dirty() bool {
	return r.drafts[0].text.Peek() != r.originals[0] || r.drafts[1].text.Peek() != r.originals[1] || !slices.Equal(r.tray, r.a.field.Tray) || len(r.carry.pending) > 0
}
func (r *reviewSession) edited() {
	r.a.dirty = r.dirty()
	r.copyRequest++
	r.message.Set("")
}
func (r *reviewSession) composing() bool {
	return r.drafts[0].composing() || r.drafts[1].composing() || r.searchBox != nil && r.searchBox.Composing()
}
func (r *reviewSession) toggleTray(id string) {
	if r.a.field.entry(id) == nil || r.a.field.Bin[id] != "" {
		return
	}
	r.tray = toggle(r.tray, id)
	r.trayRevision.Set(r.trayRevision.Peek() + 1)
	r.edited()
	if slices.Contains(r.tray, id) {
		r.message.Set("已加入暂存")
	} else {
		r.message.Set("已从暂存取出")
	}
}

func (r *reviewSession) candidate() Field {
	next := r.a.field.clone()
	if next.Board.Periods == nil {
		next.Board.Periods = map[string]Journal{}
	}
	if text := r.drafts[0].text.Peek(); text != r.originals[0] {
		j := next.Board.Periods[r.data.week.key()]
		j.Reflection = text
		next.Board.Periods[r.data.week.key()] = j
	}
	if text := r.drafts[1].text.Peek(); text != r.originals[1] {
		j := next.Board.Periods[r.data.next.key()]
		j.Outlook = text
		next.Board.Periods[r.data.next.key()] = j
	}
	if !slices.Equal(r.tray, next.Tray) {
		next.Tray = slices.Clone(r.tray)
	}
	return next
}
func (r *reviewSession) save() {
	if r.composing() {
		return
	}
	if e := r.carry.editor.Peek(); e != nil {
		if e.modified() && !r.applyDecision(e) {
			return
		}
		r.closeInspector()
	}
	if !r.dirty() {
		r.a.dismiss()
		return
	}
	next := r.candidate()
	if err := r.applyCarry(&next); err != nil {
		r.a.formError.Set(err.Error())
		return
	}
	if err := r.a.publishEdit(next); err != nil {
		r.a.formError.Set(err.Error())
		r.message.Set("")
		return
	}
	r.a.dismiss()
	r.a.flash("周回顾已保存")
}

func (r *reviewSession) copy() {
	if r.composing() {
		return
	}
	var text strings.Builder
	for i := range r.drafts {
		heading, dates := journalHeading(r.period(i))
		fmt.Fprintf(&text, "## %s · %s\n%s\n\n%s\n\n", heading, r.name(i), dates, r.drafts[i].text.Peek())
	}
	if len(r.tray) > 0 {
		text.WriteString("## 暂存\n\n")
		for _, id := range r.tray {
			if e := r.a.field.entry(id); e != nil && r.a.field.Bin[id] == "" {
				fmt.Fprintf(&text, "- %s\n", e.Title)
			}
		}
	}
	if len(r.carry.pending) > 0 {
		text.WriteString("\n## 承接决定\n")
		for _, item := range r.carry.pending {
			fmt.Fprintf(&text, "\n- %s · %s · %s", item.Subject, item.label(), item.Reason)
		}
	}
	r.copyRequest++
	request := r.copyRequest
	ui.Current().WriteClipboardThen(text.String(), func(err error) {
		if request != r.copyRequest {
			return
		}
		if err != nil {
			r.message.Set("复制失败，请手动复制")
			return
		}
		r.message.Set("已复制周报与下周展望")
	})
}
func (r *reviewSession) name(index int) string {
	if index == reviewPlan {
		return "下周展望"
	}
	return "本周周报"
}
func (r *reviewSession) period(index int) period {
	if index == reviewPlan {
		return r.data.next
	}
	return r.data.week
}

// Match only complete lines. “Rust” and “Rust 宏” may both be deliberate
// selections, and an already edited sentence must never be replaced.
func reviewLines(text string) map[string]bool {
	have := map[string]bool{}
	for line := range strings.SplitSeq(text, "\n") {
		have[strings.TrimSpace(line)] = true
	}
	return have
}
func (item reviewFact) line() string {
	if item.kind == "week" {
		return strings.TrimSpace(item.title)
	}
	title := strings.Join(strings.Fields(item.title), " ")
	if title == "" {
		return ""
	}
	return "- " + title
}

// Insertion goes through the native editor. One click (including a whole
// tray) is one undo step. Merely opening or browsing never appends text.
func (r *reviewSession) insert(target int, lines ...string) {
	if target < 0 || target >= len(r.drafts) || r.composing() {
		return
	}
	d := &r.drafts[target]
	if d.editor == nil {
		return
	}
	before := d.text.Peek()
	have := reviewLines(before)
	var pending []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" && !have[line] {
			have[line] = true
			pending = append(pending, line)
		}
	}
	if len(pending) == 0 {
		r.message.Set("已在" + r.name(target) + "中")
		return
	}
	insertion := strings.Join(pending, "\n")
	if before != "" && !strings.HasSuffix(before, "\n") {
		insertion = "\n" + insertion
	}
	at := utf8.RuneCountInString(before)
	d.editor.ReplaceText(at, at, insertion)
	r.edited()
	r.message.Set(fmt.Sprintf("已写入%s · %d 条", r.name(target), len(pending)))
}
func (r *reviewSession) insertTray() {
	var lines []string
	for _, g := range r.data.groups(reviewTray, &r.a.field, r.tray) {
		for _, item := range g.rows {
			lines = append(lines, item.line())
		}
	}
	r.insert(r.stage.Peek(), lines...)
}
func (r *reviewSession) selectSource(s reviewSource) {
	r.source.Set(s)
	r.day.Set(-1)
	r.search.Set("")
	r.expanded.Set("")
	r.message.Set("")
	r.materials.ScrollTo(0, 0)
}
func (r *reviewSession) move(step int) {
	if r.carry.editor.Peek() != nil || step < 0 || step > reviewRead || r.composing() {
		return
	}
	from := r.stage.Peek()
	if from == step {
		return
	}
	r.stage.Set(step)
	r.message.Set("")
	r.writing.Set(false)
	switch step {
	case reviewReport:
		r.selectSource(reviewActivity)
	case reviewPlan:
		source := reviewUpcoming
		if len(r.data.sources[source]) == 0 {
			source = reviewCarry
		}
		r.selectSource(source)
	}
	if step != reviewRead && ui.Current().Size().Peek().Width >= 820 {
		r.showWriting(true)
	}
}

func (a *state) reviewPage() {
	if a.review != nil {
		a.review.page()
	}
}
