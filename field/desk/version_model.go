package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A stable subject key keeps homonymous entries distinct. No attachments,
// links, external provenance or unrelated workspace settings are copied.
type versionDocument struct {
	Key      string  `json:"key"`
	Entry    Entry   `json:"entry,omitzero"`
	Journal  Journal `json:"journal,omitzero"`
	Archived bool    `json:"archived,omitempty"`
}

func entryVersion(e Entry, archived bool) versionDocument {
	copy := draftEntry(e)
	copy.Status, copy.ReviewedAt = e.Status, e.ReviewedAt
	return versionDocument{Key: "entry/" + e.ID, Entry: copy, Archived: archived}
}
func (d versionDocument) entryID() string {
	if id, ok := strings.CutPrefix(d.Key, "entry/"); ok {
		return id
	}
	return ""
}

func historyPeriod(key string) (period, bool) {
	unit, date, ok := strings.Cut(key, "/")
	stamp := parseDay(date)
	if !ok || stamp.IsZero() || unit != "week" && unit != "month" && unit != "year" {
		return period{}, false
	}
	p := span(unit, stamp)
	return p, p.key() == key
}

func (d versionDocument) title() string {
	if p, ok := historyPeriod(d.Key); ok {
		title, _ := journalHeading(p)
		return title + " · " + p.name + "手记"
	}
	return cmp.Or(d.Entry.Title, d.entryID(), "未命名文稿")
}

func (d versionDocument) valid() bool {
	if id := d.entryID(); id != "" {
		return d.Entry.ID == id && slices.Contains(kinds, d.Entry.Kind) && d.Journal == (Journal{})
	}
	_, ok := historyPeriod(d.Key)
	return ok && d.Entry == (Entry{})
}

func versionAt(f *Field, key string) (versionDocument, bool) {
	if id, ok := strings.CutPrefix(key, "entry/"); ok {
		if e := f.entry(id); e != nil {
			return entryVersion(*e, f.Bin[id] != ""), true
		}
		return versionDocument{}, false
	}
	if _, ok := historyPeriod(key); !ok {
		return versionDocument{}, false
	}
	j, ok := f.Board.Periods[key]
	return versionDocument{Key: key, Journal: j}, ok
}

func versionSubjects(f *Field) []string {
	keys := make([]string, 0, len(f.Board.Entries)+len(f.Board.Periods))
	for _, e := range f.Board.Entries {
		keys = append(keys, "entry/"+e.ID)
	}
	for key := range f.Board.Periods {
		if _, ok := historyPeriod(key); ok {
			keys = append(keys, key)
		}
	}
	return keys
}

type versionPair struct {
	Before versionDocument `json:"before,omitzero"`
	After  versionDocument `json:"after,omitzero"`
}

func versionDelta(before, after Field) []versionPair {
	seen := map[string]bool{}
	for _, key := range versionSubjects(&before) {
		seen[key] = true
	}
	for _, key := range versionSubjects(&after) {
		seen[key] = true
	}
	var out []versionPair
	for _, key := range slices.Sorted(maps.Keys(seen)) {
		prev, exists := versionAt(&before, key)
		if !exists {
			prev = versionDocument{}
		}
		next, exists := versionAt(&after, key)
		if !exists {
			next = versionDocument{}
		}
		if prev != next {
			out = append(out, versionPair{prev, next})
		}
	}
	return out
}

type versionPoint struct {
	At     time.Time
	Origin string
	Doc    versionDocument
	Backup bool
}

type versionCatalog struct {
	points        map[string][]versionPoint
	size, skipped int
	warning       string
}

func (c *versionCatalog) add(d versionDocument, when time.Time, origin string, backup bool) {
	if d.Key == "" || !d.valid() {
		return
	}
	if c.points == nil {
		c.points = map[string][]versionPoint{}
	}
	c.points[d.Key] = append(c.points[d.Key], versionPoint{when, origin, d, backup})
}

func (c *versionCatalog) includeBatch(batch versionBatch) {
	for _, pair := range batch.Changes {
		// The pre-edit state of the first edit is itself recoverable. A
		// timestamp describes the operation, not the unknown creation of
		// the initial text.
		c.add(pair.After, batch.At, batch.Origin, false)
		c.add(pair.Before, batch.At, batch.Origin+"前", false)
	}
}

func (c *versionCatalog) sort() {
	for key, points := range c.points {
		slices.SortStableFunc(points, func(a, b versionPoint) int { return b.At.Compare(a.At) })
		dedup := make([]versionPoint, 0, len(points))
		for i, p := range points {
			// An adjacent transition generally repeats the previous
			// commit as its before-state. Keep the original source.
			if i+1 < len(points) && p.Doc == points[i+1].Doc && strings.HasSuffix(p.Origin, "前") {
				continue
			}
			dedup = append(dedup, p)
		}
		c.points[key] = dedup
	}
}

func (c *versionCatalog) includeCheckpoints(subject string) {
	keys, err := listSyncBackups()
	if err != nil {
		c.warning = "无法读取本机恢复点"
		return
	}
	for _, k := range keys {
		raw, err := readSyncBackup(k)
		if err != nil {
			c.skipped++
			continue
		}
		f, info, err := syncVerifyBackup(raw)
		if err != nil {
			c.skipped++
			continue
		}
		subjects := []string{subject}
		if subject == "" {
			subjects = versionSubjects(&f)
		}
		for _, key := range subjects {
			if d, ok := versionAt(&f, key); ok {
				c.add(d, info.At, "恢复点 · "+info.Label, true)
			}
		}
	}
}

func (c *versionCatalog) matching(q string) []string {
	var keys []string
	for key, list := range c.points {
		for _, p := range list {
			if q == "" || matches(q, key, p.Doc.title(), p.Origin, p.Doc.Entry.Note, p.Doc.Journal.Outlook, p.Doc.Journal.Reflection) {
				keys = append(keys, key)
				break
			}
		}
	}
	slices.SortFunc(keys, func(x, y string) int {
		return cmp.Or(c.points[y][0].At.Compare(c.points[x][0].At), cmp.Compare(x, y))
	})
	return keys
}

type versionField struct {
	key, label, value string
	long              bool
}

func (d versionDocument) fields() []versionField {
	if p, ok := historyPeriod(d.Key); ok {
		return []versionField{{"outlook", "展望", d.Journal.Outlook, true}, {"reflection", p.name + "报", d.Journal.Reflection, true}}
	}
	e := d.Entry
	interval := ""
	if e.ReviewEvery != 0 {
		interval = strconv.Itoa(e.ReviewEvery)
	}
	archive := ""
	if d.Archived {
		archive = "回收站"
	}
	return []versionField{
		{"title", "标题", e.Title, false}, {"note", "正文", e.Note, true}, {"next", "下一步", e.Next, false},
		{"progress", "进度", e.Progress, false}, {"group", "分组", e.Group, false}, {"at", "日期时间", e.At, false},
		{"due", "截止日期", e.Due, false}, {"review", "回看日期", e.Review, false}, {"interval", "回看间隔", interval, false},
		{"reviewed", "上次回看", e.ReviewedAt, false}, {"status", "状态", e.Status, false}, {"archive", "归档位置", archive, false},
	}
}

func (d versionDocument) markdown() string {
	if p, ok := historyPeriod(d.Key); ok {
		return fmt.Sprintf("# %s\n\n## 展望\n\n%s\n\n## %s报\n\n%s", d.title(), d.Journal.Outlook, p.name, d.Journal.Reflection)
	}
	var text strings.Builder
	text.WriteString("# " + d.title() + "\n\n")
	for _, field := range d.fields()[2:] {
		if field.value != "" {
			text.WriteString(field.label + "：" + field.value + "\n")
		}
	}
	text.WriteString("\n" + d.Entry.Note)
	return text.String()
}
