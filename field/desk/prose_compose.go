package main

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// Pending edges live with a new document until the entire edit is
// committed. Incoming is relative to the entry being written.
type proseLink struct {
	Other    string `json:"other"`
	Rel      string `json:"rel"`
	Incoming bool   `json:"incoming,omitempty"`
}

func (l proseLink) endpoints(id string) (string, string) {
	if l.Incoming {
		return l.Other, id
	}
	return id, l.Other
}

func (l proseLink) verb() string {
	if l.Incoming {
		return verbs[l.Rel][1]
	}
	return verbs[l.Rel][0]
}

type proseAction struct {
	view   ui.Element
	invoke func()
}
type proseComposer struct {
	actions       []proseAction
	cursor        *ui.Signal[int]
	a             *state
	ts            *textSession
	revision      *ui.Signal[int]
	links         []proseLink
	panel         *ui.Signal[string]
	fields        map[string]*ui.Signal[string]
	active        *ui.TextInputElement
	initial       proseContext
	formatIDs     map[string]string
	initialFormat string
	starter       string
	managed       bool
	search        *ui.Signal[string]
	relation      *ui.Signal[string]
	incoming      *ui.Signal[bool]
}

func (a *state) newComposer(ts *textSession) *proseComposer {
	p := ts.prose
	kind := ts.base.Kind
	defaults := a.field.TemplateSets[kind]
	c := &proseComposer{
		a: a, ts: ts, cursor: ui.NewSignal(-1), revision: ui.NewSignal(0), panel: ui.NewSignal(""), search: ui.NewSignal(""),
		relation: ui.NewSignal("related"), incoming: ui.NewSignal(false),
		fields: map[string]*ui.Signal[string]{}, formatIDs: map[string]string{kind: defaults.Default},
		initialFormat: p.source, starter: p.initial.Note, managed: ts.base.Note == "",
	}
	if kind == "activity" {
		c.relation = ui.NewSignal("progress")
	}
	for _, key := range []string{tplWhen, tplProgress, tplGroup, tplReview, tplInterval, tplDue, tplNext} {
		c.fields[key] = ui.NewSignal("")
	}
	c.fields[tplWhen] = ui.NewSignal(a.when.Peek())
	c.fields[tplGroup] = ui.NewSignal(a.group.Peek())
	c.accept(p.projected)
	c.initial = c.context()
	return c
}

func (ts *textSession) composer() *proseComposer {
	if ts == nil || !ts.creating || ts.prose == nil {
		return nil
	}
	return ts.prose.create
}

func (a *state) queueProseLink(otherID, rel string, incoming bool) {
	c := a.textEdit.composer()
	if c == nil || a.field.entry(otherID) == nil || a.field.Bin[otherID] != "" || verbs[rel][0] == "" {
		return
	}
	if rel == "related" {
		incoming = false
	}
	item := proseLink{otherID, rel, incoming}
	if slices.Contains(c.links, item) || rel == "progress" && !incoming && a.linkedActivity == otherID && a.kind.Peek() == "activity" {
		return
	}
	c.links = append(c.links, item)
	c.revision.Set(c.revision.Peek() + 1)
}

func (a *state) attachProseLinks(next *Field, id string) bool {
	c := a.textEdit.composer()
	if c == nil {
		return true
	}
	if a.work.createIn != "" && next.collection(a.work.createIn) == nil {
		c.ts.message.Set("所选集合已移除，请重新选择收录位置。")
		return false
	}
	available := func(other string) bool { return next.entry(other) != nil && next.Bin[other] == "" }
	if a.kind.Peek() == "activity" && a.linkedActivity != "" && !available(a.linkedActivity) {
		c.ts.message.Set("活动来源已移除，请重新选择关联。")
		return false
	}
	for _, link := range c.links {
		from, to := link.endpoints(id)
		if !available(link.Other) {
			c.ts.message.Set("关联的条目已移除，请先检查关联。")
			return false
		}
		if link.Rel == "progress" && from == id && to == a.linkedActivity && a.kind.Peek() == "activity" {
			continue
		}
		if !next.link(from, to, link.Rel) {
			c.ts.message.Set("这组关联会重复或形成循环，请检查后再保存。")
			return false
		}
	}
	return true
}

// The common title and body have one editor and undo stack. The rest of
// the line is held as raw text so switching types never drops an incomplete
// date, a dormant track's progress, or a chosen destination.
type proseContext struct {
	When       string `json:"when,omitempty"`
	Due        string `json:"due,omitempty"`
	Review     string `json:"review,omitempty"`
	Interval   string `json:"interval,omitempty"`
	Next       string `json:"next,omitempty"`
	Progress   string `json:"progress,omitempty"`
	Group      string `json:"group,omitempty"`
	Collection string `json:"collection,omitempty"`
	Activity   string `json:"activity,omitempty"`
}

type proseCreation struct {
	Values  proseContext      `json:"values"`
	Formats map[string]string `json:"formats,omitempty"`
	Links   []proseLink       `json:"links,omitempty"`
	Managed bool              `json:"managed,omitempty"`
}

func (c *proseComposer) context() proseContext {
	return proseContext{
		When: c.fields[tplWhen].Peek(), Due: c.fields[tplDue].Peek(), Review: c.fields[tplReview].Peek(),
		Interval: c.fields[tplInterval].Peek(), Next: c.fields[tplNext].Peek(),
		Progress: c.fields[tplProgress].Peek(), Group: c.fields[tplGroup].Peek(),
		Collection: c.a.work.createIn, Activity: c.a.linkedActivity,
	}
}

func (c *proseComposer) observe() {
	c.revision.Get()
	for _, v := range c.fields {
		v.Get()
	}
}

func (c *proseComposer) changed() bool {
	return c.ts.kind.Peek() != c.ts.prose.initial.Kind || c.initial != c.context() || len(c.links) != 0 || c.initialFormat != c.ts.prose.source
}

func (c *proseComposer) capture() *proseCreation {
	return &proseCreation{Values: c.context(), Formats: maps.Clone(c.formatIDs), Links: slices.Clone(c.links), Managed: c.managed && c.starter == c.ts.prose.sheet.text.Peek()}
}

func (v *proseCreation) valid() bool {
	if v == nil {
		return true
	}
	seen := map[proseLink]bool{}
	for _, l := range v.Links {
		if seen[l] || l.Other == "" || l.verb() == "" {
			return false
		}
		seen[l] = true
	}
	for kind := range v.Formats {
		if !slices.Contains(kinds, kind) {
			return false
		}
	}
	return true
}

func (c *proseComposer) restore(p *proseCreation) {
	if p == nil {
		return
	}
	v := p.Values
	for key, value := range map[string]string{tplWhen: v.When, tplDue: v.Due, tplReview: v.Review, tplInterval: v.Interval, tplNext: v.Next, tplProgress: v.Progress, tplGroup: v.Group} {
		c.fields[key].Set(value)
	}
	c.a.work.createIn, c.a.linkedActivity = v.Collection, v.Activity
	c.links = slices.Clone(p.Links)
	if p.Formats != nil {
		c.formatIDs = maps.Clone(p.Formats)
	}
	c.managed = p.Managed
	c.starter = c.ts.prose.sheet.text.Peek()
	c.ts.wasDirty = true
	c.bump()
}

func (c *proseComposer) bump() {
	c.revision.Set(c.revision.Peek() + 1)
	c.ts.copyRequest++
	c.ts.copyStatus.Set("")
	if !c.ts.failed.Peek() {
		c.ts.message.Set("")
	}
}

func datedProse(kind string) bool { return kind == "event" || kind == "activity" }

func (c *proseComposer) accept(e Entry) {
	c.fields[tplNext].Set(e.Next)
	if e.Kind == "track" {
		c.fields[tplGroup].Set(e.Group)
		c.fields[tplProgress].Set(e.Progress)
	}
	if datedProse(e.Kind) {
		c.fields[tplWhen].Set(templateValue(tplWhen, e))
		return
	}
	for _, key := range []string{tplInterval, tplDue, tplReview} {
		c.fields[key].Set(templateValue(key, e))
	}
}

func (c *proseComposer) project(e Entry) Entry {
	v := c.context()
	e.Kind = c.ts.kind.Peek()
	e.Next = v.Next
	e.Group, e.Progress = "", ""
	e.At, e.Due, e.Review, e.ReviewEvery = "", "", "", 0
	if e.Kind == "track" {
		e.Group, e.Progress = v.Group, v.Progress
	}
	if datedProse(e.Kind) {
		e.At = strings.Replace(strings.TrimSpace(v.When), " ", "T", 1)
	} else {
		e.Due, e.Review = strings.TrimSpace(v.Due), strings.TrimSpace(v.Review)
		e.ReviewEvery, _ = strconv.Atoi(strings.TrimSpace(v.Interval))
	}
	return e
}

func (c *proseComposer) issue() (string, string) {
	v := c.context()
	if datedProse(c.ts.kind.Peek()) {
		if _, err := templateTime(strings.TrimSpace(v.When)); err != nil {
			return tplWhen, err.Error()
		}
	} else {
		for _, key := range []string{tplDue, tplReview} {
			value := strings.TrimSpace(c.fields[key].Peek())
			if value != "" {
				if _, err := time.Parse(dateFormat, value); err != nil {
					return key, strings.Trim(key, "{}") + "请填写有效的 YYYY-MM-DD 日期"
				}
			}
		}
		if value := strings.TrimSpace(v.Interval); value != "" {
			if n, err := strconv.Atoi(value); err != nil || n < 1 || n > 3660 {
				return tplInterval, "回看间隔请填写 1 到 3660 天，留空即可取消"
			}
		}
	}
	return "", ""
}

func (c *proseComposer) check() bool {
	if key, msg := c.issue(); key != "" {
		c.ts.message.Set(msg)
		c.ts.prose.reading.Set(false)
		c.panel.Set(key)
		return false
	}
	return true
}

func (c *proseComposer) currentTemplate() NamedTemplate {
	kind := c.ts.kind.Peek()
	src := c.ts.prose.source
	selected := NamedTemplate{Name: "当前模板", Source: src}
	for _, v := range c.a.field.templateVariants(kind) {
		if v.Source == src {
			selected = v
			if v.ID == c.formatIDs[kind] {
				break
			}
		}
	}
	return selected
}

func (c *proseComposer) changeType(kind string) {
	if !slices.Contains(kinds, kind) || c.ts.composing() {
		return
	}
	if kind == c.ts.kind.Peek() {
		c.closePanel()
		return
	}
	id, ok := c.formatIDs[kind]
	if !ok {
		id = c.a.field.TemplateSets[kind].Default
	}
	choices := c.a.field.templateVariants(kind)
	selected := choices[0]
	for _, v := range choices {
		if v.ID == id {
			selected = v
			break
		}
	}
	c.selectFormat(kind, selected)
}

// Replace only an untouched starter. An outline erased by the writer
// remains erased even if several template or type changes follow.
func (c *proseComposer) selectFormat(kind string, v NamedTemplate) {
	ts := c.ts
	if ts.composing() || !ts.writing() {
		return
	}
	tpl, err := parseEntryTemplate(kind, v.Source)
	if err != nil {
		ts.message.Set(err.Error())
		return
	}
	p := ts.prose
	priorKind := ts.kind.Peek()
	c.managed = c.managed && p.sheet.text.Peek() == c.starter
	ts.kind.Set(kind)
	ts.base.Kind = kind
	c.a.kind.Set(kind)
	c.formatIDs[kind] = v.ID
	p.source = v.Source
	if priorKind != kind {
		rel := "related"
		if kind == "activity" {
			rel = "progress"
		}
		c.relation.Set(rel)
		c.incoming.Set(false)
	}
	if c.managed {
		c.starter = entityStarter(p.value(), tpl.scaffold, c.a.today)
		historyReplaceBody(p.sheet, c.starter)
	}
	p.projected = p.value()
	clear(ts.drafts)
	c.bump()
	c.closePanel()
}

func (c *proseComposer) closePanel() {
	if c.ts.composing() {
		return
	}
	c.panel.Set("")
	c.active = nil
	c.focusDocument()
}

func (c *proseComposer) focusDocument() {
	p := c.ts.prose
	if p.titleFocus && p.heading != nil {
		p.heading.Focus()
	} else if p.sheet.editor != nil {
		p.sheet.editor.Focus()
	}
}

func (c *proseComposer) openPanel(section string) {
	if c.ts.composing() {
		return
	}
	if section == c.panel.Peek() {
		c.closePanel()
		return
	}
	c.search.Set("")
	index := -1
	switch section {
	case "kind":
		index = slices.Index(kinds, c.ts.kind.Peek())
	case "templates":
		current := c.currentTemplate()
		index = slices.IndexFunc(c.a.field.templateVariants(c.ts.kind.Peek()), func(v NamedTemplate) bool { return v.ID == current.ID && v.Source == current.Source })
	}
	c.cursor.Set(index)
	c.panel.Set(section)
	if section == "kind" || section == "templates" || section == "details" || section == tplGroup {
		c.focusDocument()
	}
}

func (a *state) proseEscape() bool {
	if a.modal.Peek() != "textEntry" {
		return false
	}
	ts := a.textEdit
	if ts == nil || !ts.writing() {
		return false
	}
	if ts.composing() {
		return true
	}
	p := ts.prose
	if c := ts.composer(); c != nil && !p.reading.Peek() && c.panel.Peek() != "" {
		c.closePanel()
		return true
	}
	switch {
	case p.reading.Peek():
		p.toggleReading()
	case p.zen.Peek():
		p.zen.Set(false)
	case p.compare.Peek():
		p.compare.Set(false)
	default:
		return false
	}
	return true
}
