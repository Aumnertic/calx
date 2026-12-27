package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Aumnertic/calx/field/desk/internal/calfeed"
)

func calID(source, kind, id string) string {
	// Keep the same IDs as Board's /v1/sync projection for the default profile.
	if source == "main" {
		return kind + "/" + id
	}
	return "cal/" + source + "/" + kind + "/" + id
}
func localStamp(ms int64) string { return time.UnixMilli(ms).In(time.Local).Format("2006-01-02T15:04") }

func deskStatus(kind, value string) (string, error) {
	switch kind + "/" + value {
	case "track/active", "goal/active", "todo/todo", "event/confirmed", "activity/":
		return "", nil
	case "track/completed", "goal/completed", "todo/done":
		return "done", nil
	case "track/paused", "goal/paused", "track/cancelled", "goal/archived",
		"event/cancelled", "event/dismissed", "event/tentative", "todo/cancelled", "todo/dismissed", "todo/tentative":
		// Keep historical and tentative objects addressable, without turning them
		// into things to do. SyncRecord.Status retains the original state verbatim.
		return "paused", nil
	default:
		return "", fmt.Errorf("不支持的状态 %s / %s", kind, value)
	}
}

// Each incoming calx row replaces its own outgoing foreign keys. References can
// resolve to an earlier page, another row of this page, or an earlier import.
func projectCal(source, kind string, r calfeed.Row, exceptions []calfeed.Exception) (SyncRecord, []Link, error) {
	state, err := deskStatus(kind, r.Status)
	if err != nil {
		return SyncRecord{}, nil, err
	}
	e := Entry{
		ID: calID(source, kind, r.ID), Kind: kind, Title: r.Title, Status: state, At: localStamp(r.Created),
		Source: cmp.Or(r.SourceKind, r.Source, "Cal"), Ref: r.Ref, Tone: kindTones[kind],
	}
	var links []Link
	var calendar *calProjection
	attach := func(id, kind, rel string) {
		if id == "" {
			return
		}
		links = append(links, Link{From: e.ID, To: calID(source, kind, id), Rel: rel, By: "calx · " + source})
	}
	switch kind {
	case "track":
		parts := []string{}
		for _, s := range []string{r.Background, r.State} {
			if s != "" {
				parts = append(parts, s)
			}
		}
		e.Note = strings.Join(parts, "\n")
		attach(r.Todo, "todo", "related")
		attach(r.Event, "event", "related")
		attach(r.Goal, "goal", "progress")
	case "activity":
		e.At = localStamp(*r.Effective)
		e.Note = cmp.Or(r.Description, r.State)
		attach(r.Item, "track", "progress")
	case "todo":
		e.Note = r.Notes
		calendar, err = projectCalTask(&e, r)
		attach(r.Track, "track", "part")
		attach(r.Goal, "goal", "progress")
		attach(r.Scheduled, "event", "related")
		attach(r.Parent, "todo", "part")
	case "goal":
		e.Note = r.Summary
		e.Due = r.Target
		if r.Stats != nil {
			e.Progress = fmt.Sprintf("%d%%", r.Stats.Computed)
		}
		for _, m := range r.Milestones {
			prefix := "- [ ] "
			if m.Done {
				prefix = "- [x] "
			}
			if e.Note != "" {
				e.Note += "\n"
			}
			e.Note += prefix + m.Title
			if m.Target != "" {
				e.Note += "   " + m.Target
			}
		}
	case "event":
		e.Note = r.Description
		calendar, err = projectCalEvent(&e, r, exceptions)
		// Detached occurrences are real rows in calx. Keep their identity so
		// edits, relationship changes and future cancellations address them.
		for _, x := range exceptions {
			attach(x.Event, "event", "related")
		}
	}
	if err != nil {
		return SyncRecord{}, nil, fmt.Errorf("「%s」%s，%w", r.Title, e.ID, err)
	}
	return SyncRecord{Calendar: calendar, Base: e, Updated: r.Updated, Status: r.Status, Overrides: exceptions}, links, nil
}

// Previous versions stored the time range and rule only in a note. A full
// snapshot can upgrade that row at the same cursor. A later one may supply
// newly retained fields which an old cal-pull file could not carry.
func (r SyncRecord) needsCalendar(row calfeed.Row) bool {
	if r.Updated != row.Updated {
		return false
	}
	switch r.Base.Kind {
	case "event":
		return r.Calendar == nil || (r.Calendar.Kind == "" && row.EventKind != "")
	case "todo":
		return r.Calendar == nil || (r.Calendar.Completed == nil && row.Completed != nil)
	}
	return false
}

func (p *syncPlan) fromCal(f Field, data []byte) error {
	archive, bare, err := calfeed.Parse(data)
	if err != nil {
		return err
	}
	p.Label = "calx · " + archive.Source
	p.Origin = "cal"
	p.useFeed(f, "cal/"+archive.Source)
	cursor := *archive.Pages[len(archive.Pages)-1].Cursor
	if archive.Since > p.Feed.Cursor {
		return fmt.Errorf("缺少中间快照，请从游标 %d 重新导出", p.Feed.Cursor)
	}
	if cursor < p.Feed.Cursor {
		return fmt.Errorf("较旧的快照不能回退本地游标 %d", p.Feed.Cursor)
	}
	replay := cursor == p.Feed.Cursor
	p.Feed.Cursor = cursor
	var ids []string
	replace := map[string]bool{}
	outgoing := map[string][]Link{}
	for _, page := range archive.Pages {
		if err := page.Walk(func(kind string, row calfeed.Row) error {
			id := calID(archive.Source, kind, row.ID)
			prior, known := p.Feed.Records[id]
			upgrade := known && prior.needsCalendar(row)
			if !upgrade && (replay || known && prior.Updated >= row.Updated) {
				return nil
			}
			if upgrade {
				p.calendarUpgrades++
			}
			var exceptions []calfeed.Exception
			if kind == "event" {
				exceptions = page.Exceptions[row.ID]
			}
			record, edges, err := projectCal(archive.Source, kind, row, exceptions)
			if err != nil {
				return err
			}
			p.Feed.Records[id] = record
			ids = append(ids, id)
			replace[id] = true
			outgoing[id] = edges
			return nil
		}); err != nil {
			return err
		}
	}
	if replay && len(ids) == 0 {
		return nil
	}
	p.NeedsAttestation = bare
	p.HasCursor = true
	// A series override is a replacement list, not append-only. Suppress a
	// detached occurrence while its master is disabled, even when that event
	// was last received in an older batch and did not change itself.
	blocked := map[string]bool{}
	for _, parent := range p.Feed.Records {
		if parent.Status == "confirmed" {
			continue
		}
		for _, ex := range parent.Overrides {
			if ex.Event != "" {
				blocked[calID(archive.Source, "event", ex.Event)] = true
			}
		}
	}
	for id, rec := range p.Feed.Records {
		if rec.Base.Kind != "event" || rec.Status != "confirmed" {
			continue
		}
		state := ""
		if blocked[id] {
			state = "paused"
		}
		if state != rec.Base.Status {
			rec.Base.Status = state
			p.Feed.Records[id] = rec
			ids = append(ids, id)
		}
	}
	if err := p.records(&f, ids); err != nil {
		return err
	}
	var links []Link
	for _, id := range slices.Sorted(maps.Keys(outgoing)) {
		links = append(links, outgoing[id]...)
	}
	return p.relations(&f, links, replace)
}

type studioPatch struct {
	Base  *Board `json:"base"`
	Board Board
}

// A Studio export is a patch to the original workspace, not permission to
// replace its collections, relations or ledger. Never touch fields outside
// the editable title, note, outlook and reflection.
func (p *syncPlan) fromStudio(f Field, data []byte) error {
	var doc studioPatch
	if err := json.Unmarshal(data, &doc); err != nil || doc.Base == nil {
		return errors.New("Studio 文件缺少原始基线，不能安全合并")
	}
	p.Origin = "studio"
	p.Label = "Studio（旧版）"
	byID := map[string]Entry{}
	for _, e := range doc.Board.Entries {
		if _, exists := byID[e.ID]; exists {
			return errors.New("Studio 文件条目重复")
		}
		byID[e.ID] = e
	}
	seen := map[string]bool{}
	for _, base := range doc.Base.Entries {
		e, found := byID[base.ID]
		if !found || seen[base.ID] {
			return errors.New("Studio 的原始条目有重复或缺失")
		}
		seen[base.ID] = true
		if base.Title == e.Title && base.Note == e.Note {
			continue
		}
		if strings.TrimSpace(e.Title) == "" {
			return errors.New("Studio 条目标题不能为空")
		}
		if err := p.upsert(&f, e, &base, true); err != nil {
			return err
		}
	}
	// A manuscript can become a new idea only via Studio's explicit export.
	// Unknown workspace records must never sneak into the graph as a side effect.
	for _, e := range doc.Board.Entries {
		if seen[e.ID] {
			continue
		}
		if !strings.HasPrefix(e.ID, "studio/") || len(e.ID) == len("studio/") || e.Kind != "idea" {
			return errors.New("Studio 新增条目需要稳定的手稿 ID 和想法类型")
		}
		if err := syncValidate(e); err != nil {
			return err
		}
		// The editor only owns note and title. For an independent manuscript
		// ignore all collection assignments, hidden state and proposed metadata.
		idea := Entry{ID: e.ID, Kind: "idea", At: e.At, Title: e.Title, Note: e.Note, Source: "Studio"}
		if err := p.upsert(&f, idea, nil, f.entry(e.ID) != nil); err != nil {
			return err
		}
	}
	for _, key := range slices.Sorted(maps.Keys(doc.Board.Periods)) {
		previous := doc.Base.Periods[key]
		incoming := doc.Board.Periods[key]
		if incoming == previous {
			continue
		}
		parts := strings.Split(key, "/")
		if len(parts) != 2 || !slices.Contains([]string{"week", "month", "year"}, parts[0]) || len(parts[1]) != 10 || parseDay(parts[1]).IsZero() {
			return errors.New("Studio 周期手记日期无效")
		}
		local := f.Board.Periods[key]
		count := len(p.Change)
		for _, column := range []struct{ name, before, after, base string }{
			{"展望", local.Outlook, incoming.Outlook, previous.Outlook},
			{"周报", local.Reflection, incoming.Reflection, previous.Reflection},
		} {
			if column.before == column.after || column.after == column.base {
				continue
			}
			p.Change = append(p.Change, syncChange{
				Kind: map[string]string{"week": "周记", "month": "月记", "year": "年记"}[parts[0]], Target: parts[1], Label: column.name, Base: column.base, Before: column.before, After: column.after,
				Conflict: column.before != column.base,
				Apply: func(next *Field) error {
					journal := next.Board.Periods[key]
					if column.name == "展望" {
						journal.Outlook = column.after
					} else {
						journal.Reflection = column.after
					}
					next.Board.Periods[key] = journal
					return nil
				},
			})
		}
		if count < len(p.Change) {
			p.UpdatedCount++
		}
	}
	return nil
}
