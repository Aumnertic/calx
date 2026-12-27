package main

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Query text belongs to a location. The unfinished fragment, the completion
// cursor and the input's measured bounds live only while its editor is open.
type queryUI struct {
	consumed       string
	keyTime        time.Time
	bar            box
	marked         string
	input          *ui.TextInputElement
	rect           *ui.Signal[box]
	pending        func()
	waiting        string
	choices        []queryChoice
	rows           []queryResult
	rules          []queryRule
	rewriting      int
	fragment       queryFragment
	picked, chosen int
	panel          string
	message        string
	paging         []int
}

func (a *state) fieldTypeahead() ui.TextInputClient {
	a.query.rect = ui.NewSignal(box{})

	return &queryFirstKey{a: a}
}
func (a *state) search() {
	if a.origin != nil {
		a.exitFocus()
	}
	if a.v.Page != "search" {
		a.visit("search", "")
	} else {
		a.v.Selected = ""
	}
	a.menu = hit{}
	a.work.picked = nil
	a.work.chosen = ""
	a.work.flyout = ""
	a.query.discardTimer()
	q := &a.query
	rules, text := querySeparate(a.v.Query)
	q.rules = rules
	q.rewriting = -1
	q.message = ""
	q.panel = ""
	q.picked = -1
	q.chosen = -1

	a.find.Set(text)
	a.typing.Set(true)
	if q.input != nil {
		q.input.Focus()
	}
	a.updateQuery(text, queryEnd(text), true)
}
func (a *state) launchSearch(text string) {
	a.search()
	a.query.rules = nil
	a.replaceQueryText(text)
}
func (q *queryUI) discardTimer() {
	if q.pending != nil {
		q.pending()
		q.pending = nil
	}
}
func (a *state) finishQuery() {
	q := &a.query
	if q.pending == nil {
		return
	}
	q.discardTimer()
	a.applyQuery(q.waiting)
}
func (a *state) stopInput() {
	if a.typing.Peek() {
		a.finishQuery()
		a.query.panel = ""
		a.query.choices = nil
		a.query.chosen = -1
		a.query.picked = -1
		a.typing.Set(false)
		a.repaint()
	}
	a.area.Focus()
}
func (a *state) queryBlocks() []block {
	words := strings.TrimSpace(a.v.Query)
	q := &a.query
	q.rows = nil
	if words == "" {
		// Entering search doesn't discard the context at the first keystroke.
		pageID := "field"
		if len(a.history) > 0 {
			switch before := a.history[len(a.history)-1].Page; before {
			case "shelf", "stars":
				pageID = before
			}
		}
		var out []block
		push := func(c Card) {
			v := a.materialize(c)
			if v.ID == "" {
				return
			}
			out = append(out, v)
			q.rows = append(q.rows, queryResult{id: v.ID, collection: true})
		}
		if pageID == "field" {
			for _, c := range a.field.Views[pageID] {
				push(c)
			}
		} else {
			for _, c := range a.field.Collections {
				if pageID == "shelf" || c.Star {
					push(Card{ID: c.ID})
				}
			}
		}
		return out
	}
	run := newQueryRun(&a.field, a.v.Week, a.today)
	q.rows = run.search(words)
	if q.chosen >= len(q.rows) {
		q.chosen = -1
	}
	return run.grouped(words, q.rows)
}
func (a *state) queryChosen(id string) bool {
	q := &a.query
	return a.v.Page == "search" && a.typing.Peek() && q.chosen >= 0 && q.chosen < len(q.rows) && !q.rows[q.chosen].collection && q.rows[q.chosen].id == id
}
func (a *state) queryCollectionChosen(id string) bool {
	q := &a.query
	return a.v.Page == "search" && a.typing.Peek() && q.chosen >= 0 && q.chosen < len(q.rows) && q.rows[q.chosen].collection && q.rows[q.chosen].id == id
}
func (a *state) applyQuery(search string) {
	if a.v.Page != "search" || a.v.Query == search {
		return
	}
	a.v.Query = search
	a.v.Scroll = 0
	a.query.chosen = -1
	a.animate()
}
func (a *state) replaceQueryText(text string) {
	a.find.Set(text)
	a.updateQuery(text, queryEnd(text), true)
	if e := a.query.input; e != nil {
		e.Focus()
		// A completion is a single edit. The caret belongs at its end even if
		// the replacement was longer than the text the user typed.
		ui.Current().Post(func() {
			if e == a.query.input && a.typing.Peek() && a.find.Peek() == text {
				end := queryEnd(text)
				e.SetTextSelection(end, end)
			}
		})
	}
}
func (a *state) queryChanged() {
	text := a.find.Peek()
	at := queryEnd(text)
	if e := a.query.input; e != nil {
		if e.Composing() {
			return
		}
		_, at = e.TextSelection()
		// OnChange can run before the native widget advances the insertion point.
		if at == 0 && text != "" {
			at = queryEnd(text)
		}
	}
	a.updateQuery(text, at, false)
}
func (a *state) updateQuery(text string, caret int, immediate bool) {
	q := &a.query
	q.discardTimer()
	q.chosen = -1
	q.picked = -1

	q.message = ""
	q.panel = ""
	q.choices = nil
	q.fragment = queryFragment{}

	if after, ok := strings.CutPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), ">"); ok {
		q.panel = "commands"
		q.choices = a.commandChoices(after)
		if len(q.choices) > 0 {
			q.picked = 0
		}
		a.repaint()
		return
	}
	editing := queryAtCaret(text, caret)
	q.fragment = editing
	if !editing.editing || q.rewriting >= len(q.rules) || q.rewriting >= 0 && q.rules[q.rewriting].key != editing.key {
		q.rewriting = -1
	}
	complete := text
	if editing.editing {
		base := editing.splice("")
		if !editing.valid {
			complete = base
		}
		if editing.key == "" {
			q.panel = "keys"
			q.choices = queryKeys(editing.partial)
		} else {
			q.panel = "values"
			r := newQueryRun(&a.field, a.v.Week, a.today)
			rules := q.rules
			if q.rewriting >= 0 {
				rules = slices.Delete(slices.Clone(q.rules), q.rewriting, q.rewriting+1)
			}
			q.choices = r.values(editing.key, editing.partial, rules, base, editing.negative)
		}
		if len(q.choices) > 0 {
			q.picked = 0
		}
	}
	live := queryJoin(q.rules, complete)
	syntax := queryParse(live)
	q.message = syntax.problem
	if editing.editing && len(q.choices) == 0 {
		switch {
		case editing.key == "":
			q.message = "没有这个筛选字段"
		case editing.partial == "":
			q.message = "输入" + querySpecByAlias[editing.key].label
		default:
			q.message = cmp.Or(queryCheckValue(editing.key, queryCanonicalValue(editing.key, editing.partial)), "没有匹配值")
		}
	}
	if syntax.problem != "" && len(text) > 0 {
		// An incomplete quote does not erase the previous results.
		a.repaint()
		return
	}
	if immediate || editing.editing || text == "" {
		a.applyQuery(live)
	} else {
		q.waiting = live
		q.pending = ui.Current().After(155*time.Millisecond, func() {
			q.pending = nil
			if a.typing.Peek() {
				a.applyQuery(live)
			}
		})
	}
	a.repaint()
}
func (a *state) queryEscape() bool {
	q := &a.query
	if !a.typing.Peek() {
		return false
	}
	switch {
	case q.panel == "commands":
		rules, words := querySeparate(a.v.Query)
		q.rules = rules
		a.replaceQueryText(words)
	case q.fragment.editing:
		a.replaceQueryText(q.fragment.splice(""))
	case q.panel != "":
		q.panel = ""
		q.choices = nil
		q.picked = -1
	case q.chosen >= 0:
		q.chosen = -1
	default:
		a.stopInput()
		if a.v.Query == "" {
			a.back()
		}
	}
	a.repaint()
	return true
}
func (a *state) openQueryFacet(key string, neg bool) {
	if !a.typing.Peek() {
		a.search()
	}
	f := a.query.fragment
	if !f.editing {
		f = queryFragment{before: strings.TrimSpace(a.find.Peek())}
	}
	prefix := "$"
	if neg {
		prefix = "-$"
	}
	needle := prefix + key + ":"
	text := f.splice(needle)
	a.replaceQueryText(text)
	if f.after != "" {
		next := queryEnd(strings.TrimSuffix(text, " "+f.after))
		a.updateQuery(text, next, true)
		e := a.query.input
		if e != nil {
			ui.Current().Post(func() {
				if e == a.query.input && a.typing.Peek() {
					e.SetTextSelection(next, next)
				}
			})
		}
	}
}
func (a *state) queryRemove(i int) {
	q := &a.query
	if !a.typing.Peek() {
		a.search()
	}
	if i < 0 || i >= len(q.rules) {
		return
	}
	q.rewriting = -1
	q.rules = slices.Delete(q.rules, i, i+1)
	a.replaceQueryText(a.find.Peek())
}
func (a *state) queryEdit(i int, turn bool) {
	if !a.typing.Peek() {
		a.search()
	}
	q := &a.query
	if i < 0 || i >= len(q.rules) {
		return
	}
	c := q.rules[i]
	if turn && c.key != "sort" && c.key != "bands" {
		q.rules[i].negative = !q.rules[i].negative
		a.replaceQueryText(a.find.Peek())
		return
	}
	q.rewriting = i
	a.openQueryFacet(c.key, c.negative)
}
func (a *state) queryChoose(at int) {
	q := &a.query
	if at < 0 || at >= len(q.choices) {
		return
	}
	c := q.choices[at]
	switch q.panel {
	case "commands":
		a.executeQueryCommand(c.key)
	case "keys":
		a.openQueryFacet(c.key, q.fragment.negative)
	case "values":
		item := queryRule{c.key, c.value, q.fragment.negative}
		if q.fragment.inline() {
			a.replaceQueryText(q.fragment.splice(item.string()) + " ")
			return
		}
		if q.rewriting >= 0 && q.rewriting < len(q.rules) {
			q.rules = slices.Delete(q.rules, q.rewriting, q.rewriting+1)
		}
		q.rewriting = -1
		q.rules = queryMerge(q.rules, item)
		a.replaceQueryText(q.fragment.splice(""))
	}
}
func (a *state) queryStep(delta int) {
	q := &a.query
	if q.panel != "" {
		if len(q.choices) == 0 {
			return
		}
		q.picked = stepQuery(q.picked, delta, len(q.choices))
	} else {
		a.finishQuery()
		if a.blocksCache == nil {
			a.blocksCache = a.queryBlocks()
		}
		if n := len(q.rows); n > 0 {
			q.chosen = stepQuery(q.chosen, delta, n)
			a.reveal(q.rows[q.chosen].id)
		}
	}
	a.repaint()
}
func stepQuery(i, delta, total int) int {
	if total < 1 {
		return -1
	}
	if i < 0 && delta < 0 {
		return total - 1
	}
	return (max(-1, i) + delta + total) % total
}
func (a *state) querySubmit(mods ui.Modifiers) {
	q := &a.query
	if q.panel != "" {
		if q.picked < 0 && len(q.choices) > 0 {
			q.picked = 0
		}
		a.queryChoose(q.picked)
		return
	}
	if q.message != "" {
		return
	}
	a.finishQuery()
	if a.blocksCache == nil {
		a.blocksCache = a.queryBlocks()
	}
	if len(q.rows) == 0 || a.v.Query == "" && q.chosen < 0 {
		return
	}
	row := q.rows[max(0, min(q.chosen, len(q.rows)-1))]
	a.stopInput()
	switch {
	case row.collection:
		a.visit("collection", row.id)
	case mods&ui.Alt != 0:
		a.focus(row.id)
	case mods&(ui.Ctrl|ui.Super) != 0:
		a.openDesk([]string{row.id})
	case mods&ui.Shift != 0:
		a.preview(row.id)
	default:
		a.enter(row.id)
	}
}
func (a *state) queryKey(k ui.TextKey) bool {
	q := &a.query
	mod := k.Mods&(ui.Ctrl|ui.Super) != 0
	if mod {
		if k.Key == ui.KeyEnter && k.Mods&ui.Shift != 0 {
			a.saveQuery()
			return true
		}
		switch k.Key {
		case ui.KeyK:
			a.replaceQueryText(">")
			return true
		case ui.KeyS:
			a.saveQuery()
			return true
		}
	}
	switch k.Key {
	case ui.KeyEnter:
		a.querySubmit(k.Mods)
	case ui.KeyTab, ui.KeyDown, ui.KeyUp:
		by := 1
		if k.Key == ui.KeyUp || k.Key == ui.KeyTab && k.Mods&ui.Shift != 0 {
			by = -1
		}
		a.queryStep(by)
	case ui.KeyBackspace:
		if k.Text() != "" || len(q.rules) == 0 {
			return false
		}
		a.queryRemove(len(q.rules) - 1)
	case ui.KeyEscape:
		return a.queryEscape()
	case ui.KeyLeft, ui.KeyRight:
		if q.chosen < 0 {
			return false
		}
		by := 1
		if k.Key == ui.KeyLeft {
			by = -1
		}
		a.queryStep(by)
	default:
		return false
	}
	return true
}
func queryHighlights(s string) []ui.TextRange {
	if len(s) > 16384 {
		return nil
	}
	var out []ui.TextRange
	for _, t := range queryTokens(s) {
		if t.quoted || t.symbol != 0 {
			continue
		}
		key, _, has, prefix := queryIdentifier(t.value)
		if _, known := querySpecByAlias[key]; !known || !has && !prefix {
			continue
		}
		out = append(out, ui.TextRange{Start: utf8.RuneCountInString(s[:t.first]), End: utf8.RuneCountInString(s[:t.last]), Color: deep})
	}
	return out
}
func (a *state) searchInput() {
	q := &a.query
	editor := ui.TextInput(a.find).Placeholder("搜索条目和集合").OnTextKey(a.queryKey).OnChange(a.queryChanged).OnSubmit(func() { a.querySubmit(0) })
	q.input = editor
	editor.TextRanges(func() []ui.TextRange { return queryHighlights(a.find.Get()) })
	editor.Label("全局搜索").Style(s.Position(s.Absolute), s.Background(page), s.BorderWidth(0), s.Padding(0), s.FontSize(14), s.TextColor(ink), s.Focused(s.BorderWidth(0)), s.Dynamic(func() s.Attr {
		r := q.rect.Get()
		return s.Of(s.Left(s.Offset(r.X)), s.Top(s.Offset(r.Y)), s.Width(s.Px(max(1, r.W))), s.Height(s.Px(max(1, r.H))))
	})).Focus()
	ui.OnCleanup(func() {
		if q.input == editor {
			q.input = nil
		}
		q.discardTimer()
	})
}
func (a *state) queryPress(p Pt) bool {
	h := a.at(p)
	if !strings.HasPrefix(h.cmd, "query.") {
		return false
	}
	q := &a.query
	i, _ := strconv.Atoi(h.id)
	alt := ui.Current().Modifiers()&ui.Alt != 0
	a.holding = false
	switch h.cmd {
	case "query.field":
		if !a.typing.Peek() {
			a.search()
		} else if q.input != nil {
			q.input.Focus()
		}
	case "query.key":
		a.openQueryFacet(h.id, alt)
	case "query.more":
		if !a.typing.Peek() {
			a.search()
		}
		if q.panel == "keys" {
			a.replaceQueryText(q.fragment.splice(""))
		} else {
			words := strings.TrimSpace(a.find.Peek())
			a.replaceQueryText(strings.TrimSpace(words + " $"))
		}
	case "query.commands":
		if !a.typing.Peek() {
			a.search()
		}
		if q.panel == "commands" {
			a.queryEscape()
		} else {
			a.finishQuery()
			a.replaceQueryText(">")
		}
	case "query.remove":
		a.queryRemove(i)
	case "query.edit":
		a.queryEdit(i, alt)
	case "query.select":
		a.queryChoose(i)
	case "query.save":
		a.saveQuery()
	case "query.page":
		if i < 0 || i >= len(q.paging) {
			return true
		}
		q.picked = q.paging[i]
	case "query.close":
		if q.panel != "" {
			a.queryEscape()
		} else if a.v.Page == "search" {
			a.stopInput()
			a.back()
		}
	case "query.clear":
		a.launchSearch("")
	case "query.expose":
		text := a.v.Query
		if !a.typing.Peek() {
			a.search()
		}
		q.rules = nil
		a.replaceQueryText(text)
	}
	a.repaint()
	return true
}
func (a *state) checkQueryDraft() bool {
	return a.field.validateQueryDraft(a.draft.Query.Expression, a.input.Peek(), a.edited) == nil
}
func (a *state) saveQuery() {
	a.finishQuery()
	if a.v.Query == "" || a.query.message != "" || a.v.Page != "search" || a.query.panel != "" {
		return
	}
	s := a.v.Query
	a.stopInput()
	a.edited = ""
	a.draft = Collection{Query: Query{Scope: "all", Expression: s}, Projection: "简洁", Sort: "默认顺序", Star: true}
	switch queryParse(s).order {
	case "updated":
		a.draft.Sort = "最近优先"
	case "title":
		a.draft.Sort = "名称顺序"
	}
	a.draftHome = true
	a.draftWeek = false
	a.open("collection")
}
