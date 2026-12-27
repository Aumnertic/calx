package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// A pasted outline stays editable until its owner approves the preview.
// Indentation determines edges. No meaning is guessed from the content of
// a plain sentence. Changing a type rewrites that line, so undo, pasting
// into another editor and rebuilding the preview all agree.
type outlineLine struct {
	number, indent, parent                                 int
	source, title, kind, status, reason, relation, summary string
	when                                                   *quickPlan
	interpretations                                        []quickPlan
	existing                                               string
}
type captureOutline struct {
	lines                                       []outlineLine
	total, collections, links, warnings, issues int
}
type outlineChoice struct {
	raw        string
	occurrence int
}
type outlineContext struct {
	kind, collection, activity, group, at string
	today, selected                       time.Time
}
type outlineSession struct {
	recovery *outlineRecovery
	outlineContext
	text, message  *ui.Signal[string]
	revision, page *ui.Signal[int]
	confirm        *ui.Signal[bool]
	choices        map[int]outlineChoice
	editor         *ui.TextAreaElement
	scroll         *ui.ScrollState
	original       string
	version        string
}

func indentation(line string) (int, string) {
	n := 0
	for i, r := range line {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 4
		case '\u3000':
			n += 2
		default:
			return n, line[i:]
		}
	}
	return 0, ""
}
func outlineTitle(raw, kind string) (string, string, string) {
	title := strings.TrimSpace(raw)
	for _, prefix := range []string{"- ", "* ", "+ ", "• ", "· "} {
		if next, ok := strings.CutPrefix(title, prefix); ok {
			title = strings.TrimSpace(next)
			break
		}
	}
	if before, after, found := strings.Cut(title, ". "); found && len(before) <= 4 {
		if n, err := strconv.Atoi(before); err == nil && n > 0 {
			title = after
		}
	}
	for _, tag := range []string{"[ ]", "[x]", "[X]"} {
		if rest, ok := strings.CutPrefix(title, tag); ok {
			status := ""
			if tag != "[ ]" {
				status = "done"
			}
			return strings.TrimSpace(rest), "todo", status
		}
	}
	if part, rest := captureShortcut(title); part != "" {
		return strings.TrimSpace(rest), part, ""
	}
	return title, kind, ""
}
func (o *outlineSession) parse(f *Field) captureOutline {
	raw := o.text.Peek()
	if utf8.RuneCountInString(raw) > 60000 {
		return captureOutline{issues: 1, lines: []outlineLine{{number: 1, reason: "这段文字超过 6 万字，请拆成两次整理。"}}}
	}
	words := strings.Split(normalizedMarkdown(raw), "\n")
	existing := make(map[string]string, len(f.Board.Entries))
	for _, e := range f.Board.Entries {
		if f.Bin[e.ID] == "" {
			existing[queryNorm(e.Title)] = e.ID
		}
	}
	var plan captureOutline
	var stack []int
	titles := map[string]bool{}
	groupNames := map[string]bool{}
	for _, c := range f.Collections {
		groupNames[queryNorm(c.Title)] = true
	}
	for i, line := range words {
		if strings.TrimSpace(line) == "" {
			continue
		}
		indent, body := indentation(line)
		title, kind, status := outlineTitle(body, o.kind)
		row := outlineLine{number: i + 1, indent: indent, parent: -1, source: line, title: title, kind: kind, status: status}
		for len(stack) > 0 && plan.lines[stack[len(stack)-1]].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 {
			row.parent = stack[len(stack)-1]
		}
		if len(plan.lines) >= 300 {
			row.reason = "单次最多 300 项，请分开处理。"
			plan.issues++
			plan.lines = append(plan.lines, row)
			break
		}
		if row.title == "" {
			row.reason = "缺少标题"
		}
		if row.kind == "collection" {
			plan.collections++
			if row.parent >= 0 {
				row.reason = "集合请写在顶层，成员写在它下面"
			}
			name := queryNorm(title)
			if groupNames[name] {
				row.reason = "这个集合名已被使用"
			}
			groupNames[name] = true
		} else {
			plan.total++
			if row.kind == "event" && row.title != "" {
				o.resolveOutlineTime(&row)
			}
			k := queryNorm(row.title)
			if id := existing[k]; id != "" {
				row.existing = id
				if choice, ok := o.choices[row.number]; ok && choice.raw == line && choice.occurrence == -1 {
					row.kind = "reference"
					row.title = f.entry(id).Title
					row.summary = "复用本地" + names[f.entry(id).Kind]
					row.reason = ""
					plan.total--
				} else {
					row.summary = appendDescription(row.summary, "本地已有同名条目")
					plan.warnings++
				}
			} else if titles[k] {
				row.summary = appendDescription(row.summary, "这批内容里有同名条目")
				plan.warnings++
			}
			titles[k] = true
		}
		if row.parent >= 0 && row.reason == "" {
			parent := plan.lines[row.parent]
			switch {
			case parent.kind == "collection":
				row.relation = "member"
			case row.kind == "activity":
				row.relation = "progress"
			case row.kind == "event":
				row.relation = "supports"
			default:
				row.relation = "part"
			}
			if row.relation != "member" {
				plan.links++
			}
		}
		if row.reason != "" {
			plan.issues++
		}
		stack = append(stack, len(plan.lines))
		plan.lines = append(plan.lines, row)
	}
	return plan
}
func appendDescription(before, after string) string {
	if before == "" {
		return after
	}
	return before + "  ·  " + after
}
func (o *outlineSession) resolveOutlineTime(row *outlineLine) {
	parsed := parseCalendarQuick(row.title, o.today, o.selected)
	if parsed.issue != "" || len(parsed.choices) == 0 {
		row.reason = parsed.issue
		if row.reason == "" {
			row.reason = "请写清日期和时间"
		}
		return
	}
	i := 0
	if parsed.requireChoice {
		row.interpretations = parsed.choices
		option, ok := o.choices[row.number]
		if !ok || option.raw != row.source || option.occurrence < 0 || option.occurrence >= len(parsed.choices) {
			row.reason = "请确认时间"
			return
		}
		i = option.occurrence
	}
	row.when = &parsed.choices[i]
	row.title = row.when.title
	row.summary = row.when.when()
	if row.title == "" {
		row.reason = "请写下日程标题"
	}
}

func (o *outlineSession) rowEntry(f *Field, line outlineLine, stamp time.Time) (Entry, Schedule, error) {
	e := Entry{Kind: line.kind, Title: line.title, Status: line.status, At: stamp.Format("2006-01-02T15:04")}
	var spec Schedule
	switch line.kind {
	case "track":
		e.Group = o.group
	case "activity":
		if o.at != "" {
			e.At = strings.Replace(o.at, " ", "T", 1)
		}
	case "event":
		if line.when == nil {
			return e, spec, errors.New("日程缺少时间")
		}
		p := line.when
		input := scheduleInput{title: p.title, start: scheduleStamp(p.start, p.allDay), end: scheduleStamp(p.end, p.allDay),
			allDay: p.allDay, frequency: p.frequency, weekdays: p.weekdays, interval: "1", remind: p.reminder}
		if f.localCalendar("").Hidden {
			for _, cal := range f.localCalendars() {
				if !cal.Hidden {
					input.owner = cal.ID
					break
				}
			}
		}
		var err error
		if e, spec, err = scheduleValues(input, nil); err != nil {
			return e, spec, err
		}
	case "todo", "idea", "goal":
	default:
		return e, spec, errors.New("条目类型无效")
	}
	if tpl, err := parseEntryTemplate(e.Kind, f.templateFor(e.Kind)); err != nil {
		return e, spec, err
	} else {
		e.Note = entityStarter(e, tpl.scaffold, o.today)
	}
	return e, spec, nil
}

type preparedOutline struct {
	next            Field
	entries, groups []string
	conflicts       []string
}

func (o *outlineSession) prepare(base Field, now time.Time) (preparedOutline, error) {
	var out preparedOutline
	if o.needsDraftReview() {
		return out, errors.New("请先核对草稿中的关联变化，再创建这批内容")
	}
	if o.version != syncFingerprint(base) {
		return out, errors.New("工作区已变化，保留了文字，请重新核对这批内容")
	}
	batch := o.parse(&base)
	if batch.issues != 0 || len(batch.lines) == 0 {
		return out, errors.New("请先补齐右侧标出的问题")
	}
	next := base.clone()
	ids := make([]string, len(batch.lines))
	parents := make([]string, len(batch.lines))
	appointments := map[string]time.Time{}
	origin := next.collection(o.collection)
	if o.collection != "" && origin == nil {
		return out, errors.New("原集合已被移除，请换一个收录位置")
	}
	key := now.UnixNano()
	unique := func(prefix string) string {
		for {
			id := prefix + strconv.FormatInt(key, 10)
			key++
			if next.entry(id) == nil && next.collection(id) == nil {
				return id
			}
		}
	}
	for i, row := range batch.lines {
		if row.kind == "collection" {
			id := unique("c")
			ids[i], parents[i] = id, id
			next.Collections = append(next.Collections, Collection{ID: id, Title: row.title, Query: Query{Kind: "manual"}, Projection: "摘要", Sort: "默认顺序", Icon: "folder", Tone: "iris"})
			out.groups = append(out.groups, id)
			continue
		}
		id := row.existing
		if row.kind != "reference" {
			e, spec, err := o.rowEntry(&next, row, now)
			if err != nil {
				return out, fmt.Errorf("第 %d 行，%w", row.number, err)
			}
			id = unique("e")
			e.ID = id
			next.Board.Entries = append(next.Board.Entries, e)
			if row.kind == "event" {
				next.storeSchedule(id, spec)
				appointments[id] = parseDay(day(row.when.start))
			}
			out.entries = append(out.entries, id)
		}
		ids[i] = id
		if row.parent >= 0 {
			parents[i] = parents[row.parent]
			parent := ids[row.parent]
			if row.relation != "member" {
				if row.kind == "reference" && batch.lines[row.parent].kind == "reference" {
					return out, fmt.Errorf("第 %d 行涉及两条已有内容，请到关系画布确认", row.number)
				}
				if !next.link(id, parent, row.relation) {
					return out, fmt.Errorf("第 %d 行的关联重复或形成循环，请检查缩进", row.number)
				}
			}
		}
		if row.kind == "activity" && o.activity != "" && row.parent < 0 {
			if !next.link(id, o.activity, "progress") {
				return out, errors.New("原关联对象已变化")
			}
		}
		for _, cID := range []string{parents[i], o.collection} {
			if cID == "" {
				continue
			}
			c := next.collection(cID)
			if c == nil {
				continue
			}
			if !slices.Contains(c.Query.Include, id) && !next.accepts(c.Query, *next.entry(id), o.selected, o.today) {
				c.Query.Include = append(c.Query.Include, id)
				c.Query.Exclude = slices.DeleteFunc(c.Query.Exclude, func(v string) bool { return v == id })
			}
			if cID == parents[i] && !slices.Contains(c.Query.Order, id) {
				c.Query.Order = append(c.Query.Order, id)
			}
		}
	}
	for _, id := range out.groups {
		next.setCard("field", id, true)
	}
	if syncFingerprint(next) == o.version {
		return out, errors.New("所选内容已经存在，没有新的条目或关联")
	}
	// A warning is shown before committing overlapping plans. Explicit
	// confirmation applies the whole set as a single undoable operation.
	checked := map[time.Time]bool{}
	for _, d := range appointments {
		if checked[d] {
			continue
		}
		checked[d] = true
		for _, it := range next.scheduleDays(d, d.AddDate(0, 0, 1)) {
			if _, ok := appointments[it.id]; ok && it.conflict {
				out.conflicts = append(out.conflicts, it.title(&next))
			}
		}
	}
	out.next = next
	return out, nil
}
