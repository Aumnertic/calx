package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Aumnertic/calx/field/desk/internal/calfeed"
)

func calMS(stamp string) *int64 {
	when, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		panic(err)
	}
	ms := when.UnixMilli()
	return &ms
}

func calTestSeries() calfeed.Row {
	return calfeed.Row{
		ID: "talk", Title: "组会", EventKind: "span", UID: "talk@testing", Location: "工位区", Description: "论文讨论",
		Status: "confirmed", Zone: "America/New_York", Updated: 5,
		Start: calMS("2026-03-04T15:00:00-05:00"), End: calMS("2026-03-04T16:30:00-05:00"),
		Rule: "FREQ=WEEKLY;BYDAY=WE;COUNT=5", Reminders: []int{5, 30, 5},
	}
}

func calTestFile(cursor int64, row calfeed.Row, edits ...calfeed.Exception) calfeed.Page {
	b := syncBatch(cursor)
	b.Events = []calfeed.Row{row}
	b.Exceptions = map[string][]calfeed.Exception{row.ID: edits}
	return b
}

func calStarts(t *testing.T, f *Field, id string) []string {
	t.Helper()
	var got []string
	s := f.Schedules[id]
	s.occurrences(f.entry(id).At, parseDay("2026-03-01"), parseDay("2026-04-04"), func(hit *scheduleHit) {
		if dt := hit.end.Sub(hit.start); dt != 90*time.Minute {
			t.Fatalf("duration %v", dt)
		}
		got = append(got, hit.start.UTC().Format("01-02 15:04"))
	})
	slices.Sort(got)
	return got
}
func TestSyncCalScheduleSeries(t *testing.T) {
	row := calTestSeries()
	row.Rule = "RRULE:" + row.Rule + "\r\nEXDATE;TZID=America/New_York:20260325T150000"
	b := calTestFile(10, row,
		calfeed.Exception{Original: *calMS("2026-03-11T19:00:00Z")},
		calfeed.Exception{Original: *calMS("2026-03-18T19:00:00Z"), Event: "moved"})
	b.Events = append(b.Events, calfeed.Row{
		ID: "moved", Title: "改期", Status: "confirmed", Updated: 6, Zone: "Asia/Tokyo", Start: calMS("2026-03-20T11:00:00+09:00"), End: calMS("2026-03-20T12:30:00+09:00"),
	})
	f := empty()
	p := syncTestPlan(t, f, syncArchive(0, b))
	if p.NewCount != 2 || !slices.ContainsFunc(p.Change, func(c syncChange) bool {
		return strings.Contains(c.After, "America/New_York") && strings.Contains(c.After, "03-25")
	}) {
		t.Fatal(p.Change)
	}
	f = syncApply(t, f, p)
	const id = "event/talk"
	s := f.Schedules[id]
	if s.UID != row.UID || s.Location != row.Location || s.End != "2026-03-04T16:30" ||
		f.entry(id).At != "2026-03-04T15:00" || f.entry(id).Note != row.Description || f.entry(id).Next != "" ||
		!slices.Equal(f.allReminderOffsets(id), []int{30, 5}) || len(s.Exceptions) != 3 {
		t.Fatal(s, f.entry(id))
	}
	if got := calStarts(t, &f, id); !slices.Equal(got, []string{"03-04 20:00", "04-01 19:00"}) {
		t.Fatal("DST or exception mismatch", got)
	}
	if got := calStarts(t, &f, "event/moved"); !slices.Equal(got, []string{"03-20 02:00"}) {
		t.Fatal(got)
	}
	if len(f.adjacent(id)) != 1 || f.adjacent(id)[0].ID != "event/moved" {
		t.Fatal(f.Board.Links)
	}
	alerts := f.alertsBetween(parseDay("2026-03-01"), parseDay("2026-04-04"))
	if len(alerts) != 4 {
		t.Fatal("expected two alerts on each of two dates", alerts)
	}
	// A moved row may change by itself, without an update to its series.
	child := b.Events[1]
	child.Updated = 12
	child.Start, child.End = calMS("2026-03-19T10:00:00Z"), calMS("2026-03-19T11:30:00Z")
	delta := syncBatch(15)
	delta.Events = []calfeed.Row{child}
	f = syncApply(t, f, syncTestPlan(t, f, syncArchive(10, delta)))
	if got := calStarts(t, &f, "event/moved"); !slices.Equal(got, []string{"03-19 10:00"}) {
		t.Fatal(got)
	}
	row.Status, row.Updated = "cancelled", 18
	cancel := calTestFile(20, row, b.Exceptions["talk"]...)
	f = syncApply(t, f, syncTestPlan(t, f, syncArchive(15, cancel)))
	if days := f.scheduleDays(parseDay("2026-03-01"), parseDay("2026-04-04")); len(days) != 0 {
		t.Fatal("cancelled series or detached event still visible", days)
	}
	row.Status, row.Updated = "confirmed", 21
	child.Status, child.Updated = "cancelled", 22
	restore := calTestFile(24, row)
	restore.Events = append(restore.Events, child)
	f = syncApply(t, f, syncTestPlan(t, f, syncArchive(20, restore)))
	if got := calStarts(t, &f, id); !slices.Equal(got, []string{"03-04 20:00", "03-11 19:00", "03-18 19:00", "04-01 19:00"}) {
		t.Fatal("replacement list lost", got)
	}
	if len(f.adjacent(id)) != 0 || f.entry("event/moved").Status != "paused" {
		t.Fatal(f.Board.Links)
	}
}
func TestSyncCalAllDayAndPoint(t *testing.T) {
	row := calfeed.Row{ID: "trip", Title: "出行", Status: "confirmed", AllDay: true, Updated: 1, StartDay: "2026-03-07", EndDay: "2026-03-10", Zone: "America/New_York",
		Rule: "RRULE:FREQ=WEEKLY;UNTIL=20260328\nEXDATE;VALUE=DATE:20260314"}
	b := calTestFile(10, row, calfeed.Exception{Original: *calMS("2026-03-21T04:00:00Z")})
	point := calfeed.Row{ID: "edge", Title: "通知", Status: "confirmed", Updated: 2, EventKind: "reminder", Start: calMS("2026-11-01T01:30:42.625-05:00"), Zone: "America/New_York"}
	point.End = point.Start
	b.Events = append(b.Events, point)
	f := empty()
	f = syncApply(t, f, syncTestPlan(t, f, syncArchive(0, b)))
	days := f.scheduleDays(parseDay("2026-03-01"), parseDay("2026-04-20"))
	if len(days) != 6 || day(days[0].date) != "2026-03-07" || day(days[5].date) != "2026-03-30" || days[0].minute != -1 {
		t.Fatal(days)
	}
	ps := f.Schedules["event/edge"]
	hit, err := parseSchedule(f.entry("event/edge").At, ps.End, ps.Zone)
	if err != nil || hit.start.UnixMilli() != *point.Start || ps.End != "" || ps.Reminder == nil || *ps.Reminder != 0 {
		t.Fatal(ps, hit, err)
	}
}
func TestSyncCalConflictPerDate(t *testing.T) {
	f := empty()
	row := calTestSeries()
	f = syncApply(t, f, syncTestPlan(t, f, syncArchive(0, calTestFile(10, row))))
	const id = "event/talk"
	edited := f.Schedules[id]
	edited.Exceptions = map[string]ScheduleException{
		"2026-03-11": {At: "2026-03-11T10:00", End: "2026-03-11T11:30"},
		"2026-03-25": {At: "2026-03-25T10:00", End: "2026-03-25T11:30"},
	}
	edited.Class = "PRIVATE"
	edited.ImportBase = map[string]string{"location": "本地导入"}
	edited.Calendar = "research"
	f.Calendars = []LocalCalendar{{ID: "research", Name: "研究组", Color: "sage"}}
	f.Schedules[id] = edited
	row.Updated, row.Location = 12, "讨论间"
	override := []calfeed.Exception{{Original: *calMS("2026-03-11T19:00:00Z")}, {Original: *calMS("2026-03-18T19:00:00Z")}}
	p := syncTestPlan(t, f, syncArchive(10, calTestFile(15, row, override...)))
	if n, _ := p.conflicts(); n != 1 || p.UpdatedCount != 1 {
		t.Fatal(p.Change)
	}
	for i, c := range p.Change {
		if c.Conflict {
			if !strings.Contains(c.Label, "03-11") || !strings.Contains(c.Before, "10:00") {
				t.Fatal(c)
			}
			p.Change[i].Decision = takeLocal
		}
	}
	f = syncApply(t, f, p)
	s := f.Schedules[id]
	if s.Exceptions["2026-03-11"].At == "" || !s.Exceptions["2026-03-18"].Canceled || s.Exceptions["2026-03-25"].At == "" ||
		s.Class != "PRIVATE" || s.Calendar != "research" || s.ImportBase["location"] != "本地导入" || s.Location != "讨论间" {
		t.Fatal(s)
	}
	row.Updated = 16
	p = syncTestPlan(t, f, syncArchive(15, calTestFile(18, row, override...)))
	if len(p.Change) != 0 {
		t.Fatal("unchanged remote cancellation copied over a local choice", p.Change)
	}
	f = syncApply(t, f, p)
	row.Updated = 20
	row.Start, row.End = calMS("2026-03-04T16:00:00-05:00"), calMS("2026-03-04T17:30:00-05:00")
	p = syncTestPlan(t, f, syncArchive(18, calTestFile(21, row, override...)))
	if len(p.Change) != 1 || !p.Change[0].Conflict {
		t.Fatal(p.Change)
	}
	p.Change[0].Decision = takeRemote
	f = syncApply(t, f, p)
	s = f.Schedules[id]
	if s.End != "2026-03-04T17:30" || len(s.Exceptions) != 0 || s.Calendar != "research" {
		t.Fatal("stale clock must not skip new slot", s)
	}
}
func TestSyncCalTaskAndDirection(t *testing.T) {
	b := syncBatch(10)
	todo := calfeed.Row{ID: "draft", Title: "交初稿", Updated: 2, Status: "todo", DueMs: calMS("2026-12-25T20:40:03.450Z"), Goal: "goal", Track: "paper", Scheduled: "lab"}
	b.Todos = []calfeed.Row{todo}
	b.Tracks = []calfeed.Row{{ID: "paper", Title: "写作", Updated: 3, Status: "active", Goal: "goal", Event: "lab"}}
	b.Goals = []calfeed.Row{{ID: "goal", Title: "投稿", Updated: 4, Status: "active", Stats: &calfeed.Stats{Computed: 20}}}
	b.Activities = []calfeed.Row{{ID: "work", Title: "完成摘要", Updated: 5, Effective: calMS("2026-12-25T12:30:00Z"), Item: "paper"}}
	b.Events = []calfeed.Row{{ID: "lab", Title: "报告", Updated: 6, AllDay: true, StartDay: "2026-12-26", Status: "confirmed"}}
	f := empty()
	f = syncApply(t, f, syncTestPlan(t, f, syncArchive(0, b)))
	const id = "todo/draft"
	due := time.UnixMilli(*todo.DueMs).In(time.Local)
	idx := agendaRecordsBetween(&f, parseDay("2026-12-20"), parseDay("2026-12-30"))
	if !slices.ContainsFunc(idx.days[parseDay(day(due))], func(item agendaItem) bool { return item.id == id && item.taskClock == due.Format("15:04") }) {
		t.Fatal(idx)
	}
	if task := f.Schedules[id].Task; task == nil || task.Due != "2026-12-25T20:40:03.45" {
		t.Fatal(task)
	}
	index := buildDirections(&f, span("month", now), now)
	if index.byID["track/paper"].direct != 1 || index.byID["goal/goal"].inherited != 1 || index.activityCount != 1 || len(f.adjacent("event/lab")) != 2 {
		t.Fatal(f.Board)
	}
	todo.Updated, todo.Status, todo.Completed = 11, "done", calMS("2026-12-26T01:22:03.987Z")
	todo.DueMs = nil
	todo.Due = "2026-12-27"
	delta := syncBatch(12)
	delta.Todos = []calfeed.Row{todo}
	f = syncApply(t, f, syncTestPlan(t, f, syncArchive(10, delta)))
	if got := f.Schedules[id].Task; got.Completed != "20261226T012203Z" || got.Due != todo.Due || f.entry(id).Status != "done" {
		t.Fatal(got)
	}
	if *f.Sync.Feeds["cal/main"].Records[id].Calendar.Completed != *todo.Completed {
		t.Fatal("lost millisecond completion metadata")
	}
	local := f.Schedules[id]
	n := 10
	local.Reminder = &n
	local.Task.DueAlarm = true
	f.Schedules[id] = local
	todo.Updated, todo.Status, todo.Completed, todo.Due = 13, "todo", nil, ""
	delta = syncBatch(14)
	delta.Todos = []calfeed.Row{todo}
	p := syncTestPlan(t, f, syncArchive(12, delta))
	if _, n := p.conflicts(); n != 1 {
		t.Fatal("must ask before deleting local alarm", p.Change)
	}
	for i, c := range p.Change {
		if c.Conflict {
			p.Change[i].Decision = takeLocal
		}
	}
	keep := syncApply(t, f, p)
	if keep.entry(id).Status != "" || keep.Schedules[id].Task.Completed != "" || keep.Schedules[id].Task.Due == "" || keep.Schedules[id].Reminder == nil {
		t.Fatal(keep.Schedules[id])
	}
	for i, c := range p.Change {
		if c.Conflict {
			p.Change[i].Decision = takeRemote
		}
	}
	accept := syncApply(t, f, p)
	if accept.entry(id).Due != "" || accept.Schedules[id].Reminder != nil || accept.Schedules[id].Task.Completed != "" {
		t.Fatal(accept.Schedules[id])
	}
}

func TestSyncCalUpgradeOldCheckpoint(t *testing.T) {
	f := empty()
	row := calTestSeries()
	const id = "event/talk"
	base := Entry{ID: id, Kind: "event", Title: row.Title, At: localStamp(*row.Start), Note: "工位区\n论文讨论\n结束于 2026-03-05 05:30\n重复规则 " + row.Rule, Next: "系列模板 · 0 处例外，具体日期以 Cal 为准", Source: "Cal", Tone: kindTones["event"]}
	f.Board.Entries = append(f.Board.Entries, base)
	f.Sync.Feeds = map[string]SyncFeed{"cal/main": {Cursor: 10, Records: map[string]SyncRecord{id: {Base: base, Status: "confirmed", Updated: row.Updated}}}}
	old := syncJSON(t, f)
	if strings.Contains(string(old), "\"calendar\":") {
		t.Fatal("new optional field changed legacy wire format")
	}
	restored, err := decode(old)
	if err != nil || syncFingerprint(restored) != syncFingerprint(f) {
		t.Fatal("legacy checksum changed", err)
	}
	restored.entry(id).Note = "讨论要点"
	file := syncArchive(0, calTestFile(10, row))
	p := syncTestPlan(t, restored, file)
	if p.NewCount != 0 || p.calendarUpgrades != 1 || !p.HasCursor {
		t.Fatal(p)
	}
	if n, _ := p.conflicts(); n != 1 {
		t.Fatal(p.Change)
	}
	for i, c := range p.Change {
		if c.Conflict {
			if c.Label != "内容" {
				t.Fatal(c)
			}
			p.Change[i].Decision = takeLocal
		}
	}
	f = syncApply(t, restored, p)
	got := f.Schedules[id]
	if f.entry(id).Note != "讨论要点" || f.entry(id).Next != "" || got.Zone != row.Zone || got.UID != row.UID || got.Rule.Count != 5 || got.Location != row.Location {
		t.Fatal(f.entry(id), got)
	}
	if replay := syncTestPlan(t, f, file); replay.HasCursor || len(replay.Change) != 0 {
		t.Fatal("repeated upgrade")
	}
}
func TestSyncCalIdentityAndCancellation(t *testing.T) {
	f := empty()
	row := calTestSeries()
	first := syncArchive(0, calTestFile(10, row))
	f = syncApply(t, f, syncTestPlan(t, f, first))
	other := first
	other.Source = "other"
	f = syncApply(t, f, syncTestPlan(t, f, other))
	if f.Schedules["cal/other/event/talk"].UID != "" || f.Schedules["event/talk"].UID != row.UID || f.entry("cal/other/event/talk") == nil {
		t.Fatal(f.Schedules)
	}
	local := f.Schedules["event/talk"]
	local.End = "2026-03-04T17:30"
	f.Schedules["event/talk"] = local
	row.Status, row.Updated = "cancelled", 12
	p := syncTestPlan(t, f, syncArchive(10, calTestFile(13, row)))
	if n, _ := p.conflicts(); n != 1 || !strings.Contains(p.Change[0].After, "取消") {
		t.Fatal(p.Change)
	}
	p.Change[0].Decision = takeLocal
	f = syncApply(t, f, p)
	if f.entry("event/talk").Status != "" || f.Schedules["event/talk"].End != local.End {
		t.Fatal(f.Board)
	}
	row.Updated = 14
	p = syncTestPlan(t, f, syncArchive(13, calTestFile(16, row)))
	if len(p.Change) != 0 {
		t.Fatal("repeated conflict despite unchanged remote", p.Change)
	}
}
func TestSyncCalRejectIncompleteCalendar(t *testing.T) {
	cases := map[string]func(*calfeed.Page){
		"unknown zone":           func(b *calfeed.Page) { b.Events[0].Zone = "Invalid/Timezone" },
		"end before start":       func(b *calfeed.Page) { b.Events[0].End = calMS("2020-01-01T10:00:00Z") },
		"unsupported recurrence": func(b *calfeed.Page) { b.Events[0].Rule += "\nRDATE:20270101T120000Z" },
		"invalid exception":      func(b *calfeed.Page) { b.Exceptions["talk"] = []calfeed.Exception{{Original: 23}, {Original: 23}} },
		"missing child":          func(b *calfeed.Page) { b.Exceptions["talk"] = []calfeed.Exception{{Original: 23, Event: "gone"}} },
		"unknown series":         func(b *calfeed.Page) { b.Exceptions["gone"] = []calfeed.Exception{} },
		"bad alarm":              func(b *calfeed.Page) { b.Events[0].Reminders = []int{40321} },
		"double deadline": func(b *calfeed.Page) {
			b.Todos = []calfeed.Row{{ID: "x", Title: "x", Status: "todo", Updated: 1, Due: "2026-01-01", DueMs: calMS("2026-01-01T08:00:00Z")}}
		},
	}
	for label, alter := range cases {
		t.Run(label, func(t *testing.T) {
			b := calTestFile(10, calTestSeries())
			alter(&b)
			f := empty()
			before := syncFingerprint(f)
			if _, err := syncPreview(f, syncJSON(t, syncArchive(0, b))); err == nil || syncFingerprint(f) != before {
				t.Fatal("unrepresentable archive committed", err)
			}
		})
	}
}
