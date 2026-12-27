package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Aumnertic/calx/field/desk/internal/calfeed"
)

func syncJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func syncTestPlan(t *testing.T, f Field, v any) *syncPlan {
	t.Helper()
	hash := syncFingerprint(f)
	p, err := syncPreview(f, syncJSON(t, v))
	if err != nil {
		t.Fatal(err)
	}
	if syncFingerprint(f) != hash {
		t.Fatal("preview wrote to source")
	}
	return p
}
func syncApply(t *testing.T, f Field, p *syncPlan) Field {
	t.Helper()
	out, err := p.result(f, true)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
func syncBatch(n int64) calfeed.Page {
	return calfeed.Page{Cursor: &n, Tracks: []calfeed.Row{}, Activities: []calfeed.Row{}, Events: []calfeed.Row{}, Todos: []calfeed.Row{}, Goals: []calfeed.Row{}}
}
func syncArchive(since int64, pages ...calfeed.Page) calfeed.Archive {
	return calfeed.Archive{Format: calfeed.Format, Source: "main", Since: since, Pages: pages}
}

func TestSyncCalRelationsAndStatus(t *testing.T) {
	f := empty()
	one, two := syncBatch(14), syncBatch(28)
	one.More = true
	first := int64(1761234000000)
	one.Tracks = []calfeed.Row{{ID: "a", Title: "Database", Goal: "g", State: "step 1", Created: 4, Updated: 5, Status: "active"}}
	one.Activities = []calfeed.Row{{ID: "m", Title: "Memtable", Updated: 7, Created: 6, Effective: &first, Item: "a", Description: "body"}}
	two.Goals = []calfeed.Row{{ID: "g", Title: "Goal", Created: 16, Updated: 17, Status: "active", Stats: &calfeed.Stats{Computed: 56}}}
	two.Events = []calfeed.Row{{ID: "e", Title: "Reading", Created: 15, Updated: 16, StartDay: "2026-12-26", EndDay: "2026-12-27", AllDay: true, Status: "confirmed"}}
	two.Todos = []calfeed.Row{{ID: "t", Title: "Read", Created: 17, Updated: 18, Track: "a", Goal: "g", Scheduled: "e", Status: "todo"}}
	p := syncTestPlan(t, f, syncArchive(0, one, two))
	if p.NewCount != 5 || p.UpdatedCount != 0 {
		t.Fatal(p)
	}
	f = syncApply(t, f, p)
	if len(f.Board.Links) != 5 || f.entry("event/e").At != "2026-12-26" || f.entry("goal/g").Progress != "56%" || len(f.activities("track/a")) != 1 {
		t.Fatal(f.Board)
	}
	if retry := syncTestPlan(t, f, syncArchive(0, one, two)); retry.HasCursor || len(retry.Change) > 0 {
		t.Fatal("replayed the same snapshot")
	}
	f.entry("track/a").Group = "study"
	f.entry("track/a").Note = "manually edited"
	if !f.link("track/a", "todo/t", "supports") {
		t.Fatal("can't seed custom link")
	}
	three := syncBatch(40)
	three.Tracks = []calfeed.Row{{ID: "a", Title: "Storage", State: "step 2", Created: 4, Updated: 32, Status: "active"}}
	three.Events = []calfeed.Row{two.Events[0]}
	three.Events[0].Status = "cancelled"
	three.Events[0].Updated = 34
	p = syncTestPlan(t, f, syncArchive(28, three))
	total, n := p.conflicts()
	if total != 1 || n != 1 {
		t.Fatal("wrong conflict count", total, n)
	}
	if _, err := p.result(f, true); err == nil {
		t.Fatal("unresolved conflict did not block publication")
	}
	for i, c := range p.Change {
		if c.Conflict {
			if c.Base != "step 1" || c.After != "step 2" {
				t.Fatal(c)
			}
			p.Change[i].Decision = takeLocal
		}
	}
	f = syncApply(t, f, p)
	got := f.entry("track/a")
	if got.Title != "Storage" || got.Group != "study" || got.Note != "manually edited" {
		t.Fatal(got)
	}
	if f.entry("event/e").Status != "paused" || f.Sync.Feeds["cal/main"].Cursor != 40 {
		t.Fatal("wrong status or cursor")
	}
	if len(f.Board.Links) != 5 || !slices.ContainsFunc(f.Board.Links, func(l Link) bool { return l.By == "我" }) || slices.ContainsFunc(f.Board.Links, func(l Link) bool { return l.From == "track/a" && l.To == "goal/g" }) {
		t.Fatal("did not reconcile remote-only links", f.Board.Links)
	}
	four := syncBatch(50)
	four.Tracks = []calfeed.Row{three.Tracks[0]}
	four.Tracks[0].Updated = 45
	p = syncTestPlan(t, f, syncArchive(40, four))
	if len(p.Change) > 0 {
		t.Fatal("unchanged remote value resurrected", p.Change)
	}
	f = syncApply(t, f, p)
	if f.entry("track/a").Note != "manually edited" || f.Sync.Feeds["cal/main"].Cursor != 50 {
		t.Fatal("watermark or local note lost")
	}
	if _, err := syncPreview(f, syncJSON(t, syncArchive(51, syncBatch(70)))); err == nil {
		t.Fatal("accepted a gap")
	}
	if _, err := syncPreview(f, syncJSON(t, syncArchive(0, one, two))); err == nil {
		t.Fatal("accepted older data")
	}
}
func TestSyncBareRequiresExplicitConfirmation(t *testing.T) {
	f := empty()
	p := syncTestPlan(t, f, syncBatch(1))
	if !p.NeedsAttestation {
		t.Fatal("no lower bound in raw snapshot")
	}
	if _, err := p.result(f, false); err == nil {
		t.Fatal("committed without confirmation")
	}
	f = syncApply(t, f, p)
	if f.Sync.Feeds["cal/main"].Cursor != 1 {
		t.Fatal(f)
	}
}
func TestSyncOverrideSnapshot(t *testing.T) {
	f := empty()
	p := syncBatch(13)
	p.Events = []calfeed.Row{
		{ID: "series", Title: "Series", StartDay: "2026-12-26", AllDay: true, Status: "cancelled", Rule: "FREQ=DAILY", Updated: 12},
		{ID: "child", Title: "Exception", StartDay: "2026-12-26", AllDay: true, Status: "confirmed", Updated: 10},
	}
	p.Exceptions = map[string][]calfeed.Exception{"series": {{Event: "child"}}}
	f = syncApply(t, f, syncTestPlan(t, f, syncArchive(0, p)))
	if f.entry("event/child").Status != "paused" {
		t.Fatal("exception active despite cancelled master")
	}
	q := syncBatch(20)
	q.Events = []calfeed.Row{p.Events[0]}
	q.Events[0].Updated = 19
	q.Exceptions = map[string][]calfeed.Exception{"series": {}}
	f = syncApply(t, f, syncTestPlan(t, f, syncArchive(13, q)))
	if f.entry("event/child").Status != "" || len(f.Sync.Feeds["cal/main"].Records["event/series"].Overrides) > 0 {
		t.Fatal("override replacement ignored")
	}
}
func syncAgent(seq int64) agentPatch {
	return agentPatch{Format: agentFormat, Source: "reading", Sequence: seq, Entries: []Entry{
		{ID: "history", Kind: "activity", Title: "读写测试", At: "2026-12-26T14:10"},
		{ID: "idea", Kind: "idea", Title: "写一篇短文", Note: "原始版本", At: "2026-12-26"},
	}, Links: []Link{
		{From: "history", To: "local:mini", Rel: "progress"},
		{From: "idea", To: "history", Rel: "inspired"},
	}}
}
func TestSyncAgentReviewAndStableIDs(t *testing.T) {
	f := demo(parseDay("2026-12-26"))
	before := len(f.activities("mini"))
	batch := syncAgent(1)
	p := syncTestPlan(t, f, batch)
	if len(p.Change) != 4 {
		t.Fatal(len(p.Change))
	}
	f = syncApply(t, f, p)
	if len(f.activities("mini")) != before {
		t.Fatal("proposal counted as progress")
	}
	if len(syncTestPlan(t, f, batch).Change) != 0 {
		t.Fatal("same sequence replayed")
	}
	batch.Entries[0].Note = "altered"
	if _, err := syncPreview(f, syncJSON(t, batch)); err == nil {
		t.Fatal("same sequence with new payload accepted")
	}
	f.Board.Links = slices.DeleteFunc(f.Board.Links, func(l Link) bool { return l.By == "Agent · reading" && l.Rel == "progress" })
	batch.Sequence = 2
	f = syncApply(t, f, syncTestPlan(t, f, batch))
	if len(f.activities("mini")) != before || slices.ContainsFunc(f.Board.Links, func(l Link) bool { return l.From == "agent/reading/history" && l.To == "mini" }) {
		t.Fatal("ignored proposal resurrected")
	}
	e := f.entry("agent/reading/idea")
	e.Note = "我的修改"
	batch.Sequence = 3
	batch.Entries[1].Note = "外部修改"
	p = syncTestPlan(t, f, batch)
	if n, left := p.conflicts(); n != 1 || left != 1 {
		t.Fatal(n, left)
	}
	for i, c := range p.Change {
		if c.Conflict {
			p.Change[i].Decision = takeRemote
		}
	}
	f = syncApply(t, f, p)
	if f.entry(e.ID).Note != "外部修改" {
		t.Fatal("manual choice ignored")
	}
	batch.Sequence = 4
	batch.Entries[0].ID = "local:mini"
	if _, err := syncPreview(f, syncJSON(t, batch)); err == nil {
		t.Fatal("agent can replace user-owned id")
	}
	batch = syncAgent(4)
	batch.Links[0].To = "local:not-found"
	if _, err := syncPreview(f, syncJSON(t, batch)); err == nil {
		t.Fatal("accepted dangling edge")
	}
}
func TestSyncStudioThreeWayAndJournal(t *testing.T) {
	initial := demo(parseDay("2026-12-26"))
	remote := initial.clone()
	local := initial.clone()
	remote.entry("mini").Note = "Studio 修改"
	remote.entry("mini").Title = "Studio 标题"
	remote.entry("mini").Group = "oss"
	remote.Board.Periods["week/2026-12-21"] = Journal{Outlook: "Studio", Reflection: "这周"}
	remote.Board.Periods["year/2027-01-01"] = Journal{Outlook: "新年"}
	local.entry("mini").Title = "本地标题"
	local.entry("mini").Group = "study"
	local.Board.Periods["week/2026-12-21"] = Journal{Outlook: "本地"}
	local.Collections[0].Title = "保留名字"
	raw := map[string]any{"format": studioFormat, "base": initial.Board, "Board": remote.Board, "Collections": []any{}}
	p := syncTestPlan(t, local, raw)
	if n, _ := p.conflicts(); n != 2 {
		t.Fatal(n)
	}
	for i, c := range p.Change {
		if c.Conflict {
			p.Change[i].Decision = takeLocal
		}
	}
	next := syncApply(t, local, p)
	if e := next.entry("mini"); e.Title != "本地标题" || e.Note != "Studio 修改" || e.Group != "study" || next.Collections[0].Title != "保留名字" {
		t.Fatal(e)
	}
	if j := next.Board.Periods["week/2026-12-21"]; j.Outlook != "本地" || j.Reflection != "这周" {
		t.Fatal(j)
	}
	if next.Board.Periods["year/2027-01-01"].Outlook != "新年" {
		t.Fatal("lost new period")
	}
	local.entry("mini").Title = "改动"
	if _, err := p.result(local, true); err == nil || !strings.Contains(err.Error(), "重新") {
		t.Fatal("stale diff did not abort", err)
	}
}

func TestSyncStudioNewManuscript(t *testing.T) {
	f := empty()
	remote := f.clone()
	remote.Board.Entries = []Entry{{Kind: "idea", ID: "studio/1", Title: "新文稿", Note: "记录 1", Status: "paused", At: "2026-12-26T08:42"}}
	patch := map[string]any{"format": studioFormat, "base": f.Board, "Board": remote.Board}
	f = syncApply(t, f, syncTestPlan(t, f, patch))
	if got := f.entry("studio/1"); got == nil || got.Status != "" || got.Source != "Studio" {
		t.Fatal(got)
	}
	if n := len(syncTestPlan(t, f, patch).Change); n != 0 {
		t.Fatalf("duplicate manuscript: %d changes", n)
	}
	f.entry("studio/1").Note = "另一份记录"
	if _, open := syncTestPlan(t, f, patch).conflicts(); open != 1 {
		t.Fatal("unbased change not flagged")
	}
	remote.Board.Entries[0].ID = "local"
	if _, err := syncPreview(f, syncJSON(t, patch)); err == nil {
		t.Fatal("accepted unsafe id")
	}
}
