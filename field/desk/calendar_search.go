package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Save the constraints, never a table of occurrences that goes stale.
type CalendarSearch struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Text        string `json:"text,omitempty"`
	Window      string `json:"window,omitempty"`
	From        string `json:"from,omitempty"`
	Through     string `json:"through,omitempty"`
	Kinds       uint8  `json:"kinds,omitempty"`
	Repeating   bool   `json:"repeating,omitempty"`
	IncludeDone bool   `json:"includeDone,omitempty"`
}

// Last-used state belongs to this trip through the calendar. It contains
// no UI pointers and is not a saved query unless the user explicitly names it.
type calendarLookup struct {
	spec        CalendarSearch
	destination string
	page        int
}

var calendarWindows = [][2]string{
	{"month", "所选月"}, {"week", "所选周"}, {"future", "未来30天"}, {"recent", "近90天"}, {"year", "所选年"}, {"custom", "自定"},
}

const calendarKindsMask uint8 = (1 << agendaKindCount) - 1

type calendarWindow struct {
	first, end  time.Time
	page, pages int
}

// Inclusive dates in the UI become half-open civil-time intervals. Very
// long searches page through the span so even a daily series with no end
// cannot allocate an unbounded occurrence list.
func (q CalendarSearch) bounds(selected, today time.Time, page int) (calendarWindow, error) {
	var first, end time.Time
	switch q.Window {
	case "week", "month", "year":
		p := span(q.Window, selected)
		first, end = p.start, p.end
	case "future":
		first = quickMidnight(today)
		end = first.AddDate(0, 0, 30)
	case "recent":
		end = quickMidnight(today).AddDate(0, 0, 1)
		first = end.AddDate(0, 0, -90)
	case "custom":
		from, err := directionDate(q.From)
		if err != nil || from == "" {
			return calendarWindow{}, errors.New("请填写开始日期 YYYY-MM-DD")
		}
		until, err := directionDate(q.Through)
		if err != nil || until == "" {
			return calendarWindow{}, errors.New("请填写结束日期 YYYY-MM-DD")
		}
		first = parseDay(from)
		end = parseDay(until).AddDate(0, 0, 1)
		if !end.After(first) {
			return calendarWindow{}, errors.New("结束日期不能早于开始日期")
		}
	default:
		return calendarWindow{}, errors.New("请选择搜索的日期范围")
	}
	const daysPerPage = 366
	pages := (civilDays(first, end) + daysPerPage - 1) / daysPerPage
	page = min(max(page, 0), pages-1)
	start := first.AddDate(0, 0, page*daysPerPage)
	if clip := start.AddDate(0, 0, daysPerPage); clip.Before(end) {
		end = clip
	}
	return calendarWindow{start, end, page, pages}, nil
}
func (w calendarWindow) label() string {
	return w.first.Format("2006.01.02") + " – " + w.end.AddDate(0, 0, -1).Format("2006.01.02")
}
func (q CalendarSearch) enabled(kind agendaKind) bool { return q.Kinds == 0 || q.Kinds&(1<<kind) != 0 }
func (q *CalendarSearch) flip(kind agendaKind) {
	q.Kinds ^= 1 << kind
	if q.Kinds == calendarKindsMask {
		q.Kinds = 0
	}
	if q.Repeating && !q.enabled(agendaEvent) {
		q.Repeating = false
	}
}
func (q CalendarSearch) description() string {
	bits := []string{}
	for _, w := range calendarWindows {
		if w[0] == q.Window {
			if w[0] == "custom" {
				bits = append(bits, q.From+" – "+q.Through)
			} else {
				bits = append(bits, w[1])
			}
		}
	}
	if q.Kinds != 0 {
		for k := agendaKind(0); k < agendaKindCount; k++ {
			if q.enabled(k) {
				bits = append(bits, agendaKinds[k].label)
			}
		}
	}
	if q.Repeating {
		bits = append(bits, "仅重复")
	}
	if q.IncludeDone {
		bits = append(bits, "含已完成")
	}
	if q.Text != "" {
		bits = append(bits, "“"+q.Text+"”")
	}
	return strings.Join(bits, "  ·  ")
}

type calendarTerm struct {
	text            string
	exclude, linked bool
}

func calendarTerms(raw string) []calendarTerm {
	var terms []calendarTerm
	for _, piece := range strings.Fields(queryNorm(raw)) {
		term := calendarTerm{}
		if strings.HasPrefix(piece, "-") && len(piece) > 1 {
			term.exclude = true
			piece = piece[1:]
		}
		if strings.HasPrefix(piece, "@") {
			term.linked = true
			piece = piece[1:]
		}
		term.text = piece
		terms = append(terms, term)
	}
	return terms
}

type calendarRecord struct {
	item                       agendaItem
	title, context             string
	foldedTitle, foldedContext string
	detail, linked             string
	repeating                  bool
}
type calendarResult struct {
	record *calendarRecord
	why    string
}

func calendarSearchIndex(f *Field, w calendarWindow) []calendarRecord {
	agenda := agendaRecordsBetween(f, w.first, w.end)
	graph := newQueryRun(f, w.first, w.first)
	links := map[string]string{}
	descriptions := map[string]string{}
	// All segments of a multi-day occurrence share the same original
	// calendar key. Moved exceptions retain that key and use the new date.
	type instance struct{ id, key string }
	included := map[instance]bool{}
	var rows []calendarRecord
	for _, date := range agenda.dates {
		for _, it := range agenda.days[date] {
			e := f.entry(it.id)
			if e == nil || f.Bin[it.id] != "" || e.Kind == "event" && !f.calendarVisible(it.id) {
				continue
			}
			if it.event != nil {
				id := instance{it.id, it.event.original}
				if included[id] {
					continue
				}
				included[id] = true
			}
			if _, ok := links[it.id]; !ok {
				var values []string
				seen := map[string]bool{}
				for _, l := range graph.links(it.id) {
					other := f.entry(l.other)
					if other == nil || l.proposed || seen[l.other] {
						continue
					}
					if other.Kind == "event" && !f.calendarVisible(other.ID) {
						continue
					}
					seen[l.other] = true
					values = append(values, other.Title)
				}
				links[it.id] = strings.Join(values, " · ")
				descriptions[it.id] = strings.Join([]string{e.Next, e.Progress, e.Source, names[e.Kind], groupNames[e.Group]}, " ")
			}
			spec := f.Schedules[e.ID]
			repeat := ""
			if it.kind == agendaEvent {
				repeat = map[string]string{"daily": "每天", "weekly": "每周", "monthly": "每月", "yearly": "每年"}[spec.Rule.Frequency]
			}
			row := calendarRecord{item: it, title: it.title(f), repeating: repeat != ""}
			row.foldedTitle = queryNorm(row.title)
			row.context = links[e.ID]
			row.foldedContext = queryNorm(row.context)
			detail := strings.Join([]string{it.note(f), descriptions[e.ID], spec.Location, it.calendarName(f), agendaKinds[it.kind].label, repeat}, " ")
			if repeat != "" {
				detail += " 重复"
			}
			row.detail = queryNorm(detail)
			row.linked = repeat
			rows = append(rows, row)
		}
	}
	return rows
}
func (q CalendarSearch) results(index []calendarRecord) []calendarResult {
	terms := calendarTerms(q.Text)
	rows := make([]calendarResult, 0, min(64, len(index)))
	for i := range index {
		row := &index[i]
		if row.item.done && !q.IncludeDone || q.Repeating && !row.repeating || !q.enabled(row.item.kind) {
			continue
		}
		accepted, related, detail := true, false, false
		for _, term := range terms {
			inTitle := !term.linked && strings.Contains(row.foldedTitle, term.text)
			inContext := row.foldedContext != "" && strings.Contains(row.foldedContext, term.text)
			inDetail := !term.linked && strings.Contains(row.detail, term.text)
			if (inTitle || inContext || inDetail) == term.exclude {
				accepted = false
				break
			}
			if !term.exclude && !inTitle {
				related = related || inContext
				detail = detail || inDetail
			}
		}
		if !accepted {
			continue
		}
		why := row.linked
		if related {
			why = "关联 · " + row.context
		} else if detail && why == "" {
			why = "说明或来源匹配"
		}
		rows = append(rows, calendarResult{row, why})
	}
	return rows
}

func calendarFindSaved(list []CalendarSearch, id string) int {
	return slices.IndexFunc(list, func(q CalendarSearch) bool { return q.ID == id })
}
func (q CalendarSearch) named(f *Field, name string, selected, today time.Time) (CalendarSearch, error) {
	q.Name = strings.TrimSpace(name)
	q.Text = strings.TrimSpace(q.Text)
	if q.Name == "" || strings.ContainsAny(q.Name, "\n\r") || utf8.RuneCountInString(q.Name) > 80 {
		return q, errors.New("请使用 1 到 80 个字符的单行名称")
	}
	if _, err := q.bounds(selected, today, 0); err != nil {
		return q, err
	}
	if q.Window != "custom" {
		q.From, q.Through = "", ""
	}
	for _, other := range f.CalendarSearches {
		if other.ID != q.ID && strings.EqualFold(q.Name, other.Name) {
			return q, fmt.Errorf("已有名为「%s」的查询", q.Name)
		}
	}
	if q.ID == "" {
		for n := time.Now().UnixNano(); ; n++ {
			q.ID = fmt.Sprintf("calendar-%d", n)
			if calendarFindSaved(f.CalendarSearches, q.ID) < 0 {
				break
			}
		}
	}
	return q, nil
}

func (a *state) storeCalendarSearch(q CalendarSearch, name string) (CalendarSearch, error) {
	m := a.agenda
	saved, err := q.named(&a.field, name, m.date, m.today)
	if err != nil {
		return q, err
	}
	next := a.field.clone()
	if q.ID == "" {
		next.CalendarSearches = append(next.CalendarSearches, saved)
	} else {
		index := calendarFindSaved(next.CalendarSearches, q.ID)
		if index < 0 {
			return q, errors.New("这条保存的查询已移除")
		}
		next.CalendarSearches[index] = saved
	}
	if err := a.publishEdit(next); err != nil {
		return q, err
	}
	return saved, nil
}
func (a *state) removeCalendarSearch(id string) error {
	next := a.field.clone()
	index := calendarFindSaved(next.CalendarSearches, id)
	if index < 0 {
		return errors.New("找不到这条查询")
	}
	next.CalendarSearches = slices.Delete(next.CalendarSearches, index, index+1)
	return a.publishEdit(next)
}

func (a *state) openCalendarSearch() {
	if a.modal.Peek() != "agenda" {
		a.openAgenda()
	}
	a.agenda.panel.Set("calendarSearch")
}
func (m *agendaState) searchFrom(filter agendaFilter, text string) {
	target := cmp.Or(m.view, "day")
	if target != "week" && target != "month" {
		target = "day"
	}
	kinds := ^filter.hidden & calendarKindsMask
	if kinds == calendarKindsMask {
		kinds = 0
	}
	m.lookup = &calendarLookup{spec: CalendarSearch{Text: text, Window: "month", Kinds: kinds, IncludeDone: filter.done}, destination: target}
	m.panel.Set("calendarSearch")
}
