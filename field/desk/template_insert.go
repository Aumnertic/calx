package main

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// An insertion is scoped to the page that opened the picker, even if the
// other column was focused previously. Template selection never publishes.
type templateInsertion struct {
	a        *state
	doc      *sheetDraft
	entry    Entry
	session  *textSession
	choices  []NamedTemplate
	selected *ui.Signal[int]
	status   *ui.Signal[string]
	open     *ui.Signal[bool]
}

func (a *state) templateTool(current func() *sheetDraft, narrow bool) {
	mode := a.modal.Peek()
	if mode != "desk" && (mode != "textEntry" || a.textEdit == nil || !a.textEdit.writing()) {
		return
	}
	t := &templateInsertion{a: a, open: ui.NewSignal(false), selected: ui.NewSignal(0), status: ui.NewSignal("")}
	ui.Dialog(t.open, t.panel)
	trigger := func() {
		d := current()
		if d == nil || d.composing() {
			return
		}
		t.doc = d
		t.session = nil
		if mode == "desk" {
			e := a.field.entry(d.id)
			if e == nil {
				return
			}
			t.entry = *e
			t.entry.Title, t.entry.Note = d.title.Peek(), d.text.Peek()
		} else {
			t.session = a.textEdit
			t.entry = t.session.prose.value()
		}
		t.choices = a.field.templateVariants(t.entry.Kind)
		preferred := a.field.TemplateSets[t.entry.Kind].Default
		i := slices.IndexFunc(t.choices, func(v NamedTemplate) bool { return v.ID == preferred })
		if t.session != nil && (i < 0 || t.choices[i].Source != t.session.prose.source) {
			if j := slices.IndexFunc(t.choices, func(v NamedTemplate) bool { return v.Source == t.session.prose.source }); j >= 0 {
				i = j
			}
		}
		t.selected.Set(max(0, i))
		t.status.Set("")
		t.open.Set(true)
	}
	for _, cmd := range []ui.Modifiers{ui.Ctrl, ui.Super} {
		ui.Shortcut(cmd|ui.Alt, ui.KeyT, trigger)
	}
	b := writingButton("模板与手记", "notebook-pen", "", "⌥ ⌘ T", trigger)
	if narrow {
		b.Style(s.Padding(0, 6), s.MinWidth(29))
	}
}

func (t *templateInsertion) outline(i int) string {
	tpl, err := parseEntryTemplate(t.entry.Kind, t.choices[i].Source)
	if err != nil {
		return ""
	}
	return entityStarter(t.entry, tpl.scaffold, t.a.today)
}

func (t *templateInsertion) panel(panel ui.Element) {
	size := ui.Current().Size()
	panel.Label("选择提纲").Style(s.MinWidth(0), s.MinHeight(0), s.MaxWidth(584), s.Gap(12), s.Padding(14), s.Background(page), s.BorderColor(border), s.Dynamic(func() s.Attr {
		v := size.Get()
		return s.Of(s.Width(s.Px(max(238, v.Width-24))), s.Height(s.Px(min(524, max(245, v.Height-28)))))
	}))
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(7)).Children(func() {
		ui.Text(names[t.entry.Kind]+"提纲").Style(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(ink))
		spacer()
		writingButton("关闭提纲", "x", "", "Esc", func() { t.open.Set(false) })
	})
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4), s.Overflow(s.ScrollX)).Children(func() {
		for i, v := range t.choices {
			name := v.Name
			if v.ID == t.a.field.TemplateSets[t.entry.Kind].Default {
				name += " · 默认"
			}
			templateChoice(name, func() bool { return t.selected.Get() == i }, func() { t.selected.Set(i); t.status.Set("") }, true)
		}
	})
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(0), s.Background(paper), s.Padding(12), s.Radius(10)).Children(func() {
		markdown.View(func() string {
			text := t.outline(t.selected.Get())
			if strings.TrimSpace(text) == "" {
				return "这份模板没有提纲。可在实体模板的 {{正文}} 下一行添加文字。"
			}
			return text
		}, readingOptions(16, 1.65))
	})
	ui.Text(func() string {
		if msg := t.status.Get(); msg != "" {
			return msg
		}
		if t.session != nil {
			return "切换格式保留当前正文。追加提纲只会插入到文末。"
		}
		return "追加提纲只会插入当前文稿末尾。"
	}).Style(s.Width(s.Fill), s.NoShrink(true), s.FontSize(12.5), s.LineHeight(1.45), s.TextColor(gray))
	row(func() {
		if t.session != nil {
			templateAction("使用此格式", func() {
				t.session.prose.source = t.choices[t.selected.Peek()].Source
				t.open.Set(false)
				t.a.showTemplateText(t.session)
			}, false, true)
		}
		spacer()
		templateAction("追加提纲", func() {
			text := t.outline(t.selected.Peek())
			if !appendStarter(t.doc, text) {
				t.status.Set("这份模板没有可追加的提纲。")
				return
			}
			t.open.Set(false)
			t.a.writingEditChanged()
		}, true, true).Disabled(func() bool { return strings.TrimSpace(t.outline(t.selected.Get())) == "" })
	})
	if t.entry.Kind == "activity" || t.entry.Kind == "track" {
		writingRule(false)
		at := t.a.today
		if t.entry.Kind == "activity" && !parseDay(t.entry.At).IsZero() {
			at = parseDay(t.entry.At)
		}
		row(func() {
			ui.Text(span("week", at).label()).Style(s.FontSize(12), s.TextColor(gray), s.MinWidth(0), s.Grow(1), s.MaxLines(1))
			label := "加入周报"
			if t.needsSave() {
				label = "保存并加入周报"
			}
			templateAction(label, func() { t.toJournal(at) }, false, true).Tooltip("在该周的回顾末尾加入文稿内链，手记仍需单独保存。")
		})
	}
}

func (t *templateInsertion) needsSave() bool {
	if t.session != nil {
		return t.session.creating || t.session.dirty()
	}
	return ui.Untrack(t.a.writer.dirtyCount) > 0
}

func (t *templateInsertion) toJournal(at time.Time) {
	a := t.a
	id := t.doc.id
	returning := a.agenda != nil && a.agenda.returning
	t.open.Set(false)
	if t.needsSave() {
		if t.session != nil {
			a.applyText(false)
			if a.textEdit != nil || a.modal.Peek() == "textEntry" {
				return
			}
			id = a.work.lastWritten
		} else if !a.saveDesk(true) {
			return
		}
	} else {
		a.dismiss()
	}
	e := a.field.entry(id)
	if e == nil || a.field.Bin[id] != "" {
		return
	}
	if returning {
		a.agenda.returning = true
	}
	a.v.Period, a.v.Pivot, a.v.Week = "week", at, monday(at)
	a.open("week")
	text := a.body.Peek()
	book := newWikiBook(&a.field)
	for _, ref := range wikiScan(text) {
		ids := book.resolve("", ref)
		if len(ids) == 1 && ids[0] == id {
			return
		}
	}
	link := "- " + rewriteWikiSpelling(wikiRef{target: "id:" + id, alias: e.Title})
	a.body.Set(text + starterAppend(text, link))
	a.dirty = true
}
