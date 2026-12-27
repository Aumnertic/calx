package main

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func queryFixture() *state { a := fresh(parseDay("2026-12-26")); a.field = demo(a.today); return a }
func queryFind(f *Field, when time.Time, s string) []string {
	run := newQueryRun(f, when, when)
	var ids []string
	for _, item := range run.search(s) {
		if item.collection {
			ids = append(ids, "c."+item.id)
		} else {
			ids = append(ids, item.id)
		}
	}
	slices.Sort(ids)
	return ids
}
func TestQueryLanguage(t *testing.T) {
	a := queryFixture()
	f := &a.field
	f.entry("mini").Note += " #存储/LSM #写入"
	f.entry("mini").Due = "2026-12-30"
	tests := []struct{ text, ids string }{
		{"$type:track $group:study", "course eng mini os rust"},
		{"$type:track $group:study -$updated:7d", "os"},
		{"（类型：主线 且 分组：学习） -$updated:本周", "os"},
		{"$type:track ($title:Mini | $title:Rust)", "mini rust"},
		{"$title:\"LAB 12-345\"", "course"},

		{"$in:学习主线 -$type:idea", "course eng mini os rust"},
		{"$in:@learn $updated:昨天", "eng"},
		{"$related:Mini-KV $type:activity", "guard post review"},
		{"$part:Mini-KV", "flush"},
		{"$contains:\"实现 MemTable::flush\"", "mini"},
		{"$requires:Rust", "mini"},
		{"$type:idea $inspired:Mini-KV", "sensitivity"},
		{"$has:proposal", "rust sensitivity"},
		{"$type:track $status:paused", "sketch"},
		{"$type:track $count:>=3", "mini"},
		{"$type:track $due:next-week", "mini"},
		{"$type:track $created:2026-12-02..2026-12-09", "cal course exchange guide mini"},
		{"#存储/LSM #写入", "mini"},
		{"$tag:写入 -$tag:不存在", "mini"},
		{"$status:review", "exchange guide os"},
		{"$type:track ~rsut", "rust"},
		{"$type:track =Rust", "rust"},
		{"学习主线", "c.learn"},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			got := strings.Join(queryFind(f, a.today, tt.text), " ")
			if got != tt.ids {
				t.Errorf("%q: got %q want %q: %s", tt.text, got, tt.ids, queryParse(tt.text).problem)
			}
		})
	}
}
func TestQuerySyntaxScope(t *testing.T) {
	for _, raw := range []string{"$invalid:field", "$type:", "$updated:2026-02-30", "$sort:unknown", "$count:2..1", "$count:4a", "-(anything", "\"unclosed", strings.Repeat("(", 40), "($type:idea | )", "$type:idea |", "| idea"} {
		if queryParse(raw).problem == "" {
			t.Errorf("expected diagnostic for %s", raw)
		}
	}
	a := queryFixture()
	for _, raw := range []string{"$type:track Rust", "$in:\"学习主线\" -$title:LAB", "$type:idea | $type:track", "$type:track ($title:Rust OR $title:Mini)", "$type:track -$type:goal"} {
		chips, rest := querySeparate(raw)
		round := queryJoin(chips, rest)
		if !slices.Equal(queryFind(&a.field, a.today, raw), queryFind(&a.field, a.today, round)) {
			t.Errorf("semantics changed on reopen: %s -> %s", raw, round)
		}
	}
	rules := queryMerge([]queryRule{{key: "type", value: "track"}}, queryRule{key: "kind", value: "idea"})
	if len(rules) != 1 || rules[0].key != "type" || rules[0].value != "idea" {
		t.Fatal("alias replacement", rules)
	}
	if got := queryQuote("A \"B\""); got != `"A \"B\""` {
		t.Errorf("quoted %q", got)
	}
	if !querySpellingMatch("rust", "rsut") || querySpellingMatch("rust", "reset") || querySpellingMatch("abc", "xyz") {
		t.Error("spelling edit distance")
	}
}
func TestQueryGraphSafety(t *testing.T) {
	a := queryFixture()
	f := &a.field
	c := f.collection("learn")
	c.Query.Expression = "$in:ideas"
	if err := f.validateQueryDraft("$in:learn", "想法", "ideas"); err == nil {
		t.Error("allowed collection loop")
	}
	c.Query.Expression = "-$in:@learn"
	if f.accepts(c.Query, *f.entry("mini"), a.v.Week, a.today) {
		t.Error("recursive negation escaped")
	}
	if err := f.validateQueryDraft("$in:不存在", "自定义", ""); err == nil {
		t.Error("unknown collection")
	}
	if err := f.validateQueryDraft("$related:Mini-KV", "自定义", ""); err != nil {
		t.Error(err)
	}
	f.collection("learn").Title = "学习路径"
	f.collection("learn").Query.Expression = ""
	if !f.matchesExpression("$in:@learn", *f.entry("mini"), a.v.Week, a.today) {
		t.Error("rename lost membership")
	}
	f.collection("learn").Query.Exclude = []string{"mini"}
	if f.matchesExpression("$in:@learn", *f.entry("mini"), a.v.Week, a.today) {
		t.Error("manual exclusion ignored")
	}
}
func TestQueryCalendar(t *testing.T) {
	for _, sample := range []struct{ now, filter, expect string }{
		{"2026-12-26", "7d", "2026-12-20/2026-12-27"}, {"2026-12-26", "this-week", "2026-12-21/2026-12-28"},
		{"2026-12-26", "last-week", "2026-12-14/2026-12-21"}, {"2026-12-26", "next-week", "2026-12-28/2027-01-04"},
		{"2026-12-26", "2026-12-01..today", "2026-12-01/2026-12-27"},
		{"2028-03-01", "last-month", "2028-02-01/2028-03-01"}, {"2028-02-29", "2028", "2028-01-01/2029-01-01"},
	} {
		current := parseDay(sample.now)
		interval, ok := queryIntervalFor(sample.filter, current, current)
		if !ok || day(interval.start)+"/"+day(interval.end) != sample.expect {
			t.Errorf("%v: %+v", sample, interval)
		}
	}
}

type queryRig struct {
	a  *state
	tt *ui.Tester
	t  *testing.T
}

func openQueryRig(t *testing.T) queryRig {
	a := queryFixture()
	tt := ui.NewTester(a.mount, 1350, 860)
	t.Cleanup(func() {
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("untracked: %v", u)
		}
		tt.Close()
	})
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	return queryRig{a, tt, t}
}
func (h queryRig) wait() {
	h.tt.Advance(440 * time.Millisecond)
	h.tt.Frame()
}
func (h queryRig) shot(name string) {
	if root := os.Getenv("CAL_QUERY_SHOTS"); root != "" {
		f, err := os.Create(filepath.Join(root, name+".png"))
		if err != nil {
			h.t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, h.tt.Image()); err != nil {
			h.t.Fatal(err)
		}
	}
}
func (h queryRig) press(cmd, id string) {
	h.t.Helper()
	for _, hit := range h.a.hits {
		if hit.cmd != cmd || hit.id != id {
			continue
		}
		p := mid(hit.rect)
		if h.a.at(p) != hit {
			continue
		}
		h.tt.ClickAt(ui.Point{X: p.X, Y: p.Y})
		h.wait()
		return
	}
	h.t.Fatalf("no hit %q %q, page %+v, input %s", cmd, id, h.a.v, h.a.find.Peek())
}
func TestQuerySurface(t *testing.T) {
	h := openQueryRig(t)
	a := h.a
	h.shot("field")
	h.press("query.field", "")
	h.press("query.key", "type")
	h.shot("type")
	if len(a.query.choices) != 6 {
		t.Fatal("choices", a.query.choices, a.find.Peek())
	}
	h.press("query.select", "0")
	h.shot("selected")
	if a.v.Query != "$type:track" || len(a.query.rows) != 13 {
		t.Fatal("did not apply type", a.v, a.query.rows)
	}
	h.tt.Type("Rust")
	h.wait()
	h.shot("text")
	if a.v.Query != "$type:track Rust" {
		t.Fatal(a.v.Query, a.find.Peek())
	}
	h.tt.Key(0, ui.KeyEnter)
	h.wait()
	if a.v.ID != "rust" {
		t.Fatal("enter", a.v)
	}
	h.tt.Key(0, ui.KeyBackspace)
	h.wait()
	if a.v.Query != "$type:track Rust" {
		t.Fatal("back", a.v)
	}
	h.press("query.remove", "0")
	if a.v.Query != "Rust" {
		t.Fatal(a.v.Query)
	}
}
func TestQuerySave(t *testing.T) {
	h := openQueryRig(t)
	a := h.a
	h.press("query.field", "")
	h.press("query.key", "in")
	h.tt.Type("学习")
	h.wait()
	h.tt.Key(0, ui.KeyEnter)
	h.wait()
	h.press("query.save", "")
	if a.modal.Peek() != "collection" || a.draft.Query.Expression != "$in:@learn" {
		t.Fatal(a.modal.Peek(), a.draft)
	}
	h.tt.Type("学习归档")
	h.wait()
	h.shot("save")
	if err := h.tt.Click("保存集合"); err != nil {
		t.Fatal(err)
	}
	h.wait()
	if a.v.Page != "collection" {
		t.Fatal(a.v)
	}
	c := a.field.collection(a.v.ID)
	if got := a.field.run(c.Query, c.Sort, a.v.Week, a.today); len(got) != 5 {
		t.Fatal(got, c)
	}
	raw, err := json.Marshal(a.field)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if restored.collection(c.ID).Query.Expression != c.Query.Expression {
		t.Fatal("lost expression")
	}
}
func TestQueryCommandPalette(t *testing.T) {
	h := openQueryRig(t)
	a := h.a
	h.tt.Type(">")
	h.wait()
	h.shot("commands")
	if a.query.panel != "commands" {
		t.Fatal(a.query.panel, a.v)
	}
	h.tt.Type("写周报")
	h.wait()
	h.tt.Key(0, ui.KeyEnter)
	h.wait()
	if a.modal.Peek() != "week" {
		t.Fatal(a.modal.Peek(), a.v, a.find.Peek())
	}
}
func TestQueryComposer(t *testing.T) {
	h := openQueryRig(t)
	a := h.a
	h.tt.Compose("学", 1)
	if a.typing.Peek() {
		t.Fatal("IME interrupted")
	}
	h.tt.Type("学习主线")
	h.tt.Key(0, ui.KeyEnter)
	h.wait()
	if a.v.ID != "learn" {
		t.Fatal("IME Enter", a.v, a.find.Peek())
	}
}

func TestQueryArchivedEntriesAndProposals(t *testing.T) {
	a := queryFixture()
	f := &a.field
	f.Bin = map[string]string{"mini": "2026-12-26", "rust": "2026-12-26"}
	for _, s := range []string{"$title:Mini-KV", "$related:Mini-KV", "$has:proposal", "$requires:Rust"} {
		if hits := queryFind(f, a.today, s); len(hits) != 0 {
			t.Errorf("%s found archived entries or links %v", s, hits)
		}
	}
	r := newQueryRun(f, a.v.Week, a.today)
	for _, choice := range r.values("related", "", nil, "", false) {
		if choice.value == "@mini" || choice.value == "@rust" {
			t.Fatal(choice)
		}
	}
	if _, ok := f.Bin["mini"]; !ok {
		t.Fatal("query touched archive")
	}
}
func TestQueryPredictiveCounts(t *testing.T) {
	a := queryFixture()
	r := newQueryRun(&a.field, a.v.Week, a.today)
	for _, key := range []string{"type", "in", "updated", "group", "related", "contains", "part", "requires", "source", "has", "count", "status"} {
		for _, neg := range []bool{false, true} {
			rules := []queryRule{{key: "group", value: "study"}}
			choices := r.values(key, "", rules, "", neg)
			for _, choice := range choices {
				trial := queryMerge(slices.Clone(rules), queryRule{key, choice.value, neg})
				rows := r.search(queryJoin(trial, ""))
				if choice.count != len(rows) {
					t.Errorf("%s count %d, actual %d", choice.hint, choice.count, len(rows))
				}
			}
		}
	}
}
func TestQueryCalendarEdges(t *testing.T) {
	at := parseDay("2028-03-31")
	cases := []struct {
		v, day   string
		expected bool
	}{
		{"=1m", "2028-02-29", true}, {"=1m", "2028-03-01", false},
		{">7d", "2028-03-24", false}, {">7d", "2028-03-23", true},
		{">=7d", "2028-03-24", true}, {"<7d", "2028-03-24", false},
		{"7d", "2028-03-25", true}, {"7d", "2028-04-01", false},
		{"..2028-03", "2028-03-31", true}, {"2028-03..", "2028-02-29", false},
	}
	for _, x := range cases {
		d, ok := queryIntervalFor(x.v, at, at)
		if !ok || d.accepts(parseDay(x.day)) != x.expected {
			t.Errorf("%+v failed: %+v", x, d)
		}
	}
}
func TestQueryBooleanAndCompletion(t *testing.T) {
	a := queryFixture()
	cases := []string{"($type:track | $type:goal) -$in:@learn", "$related:Mini-KV ($type:idea | $type:goal)", "$in:@learn -$type:idea"}
	for _, s := range cases {
		rules, rest := querySeparate(s)
		rebuilt := queryJoin(rules, rest)
		if !slices.Equal(queryFind(&a.field, a.today, s), queryFind(&a.field, a.today, rebuilt)) {
			t.Errorf("lost semantics: %s", rebuilt)
		}
	}
	f := queryAtCaret("存储 $ty Rust", 6)
	if !f.inline() || f.splice("$type:track") != "存储 $type:track Rust" {
		t.Fatal(f)
	}
}
func TestQueryUITurnReplaceAndEscape(t *testing.T) {
	h := openQueryRig(t)
	h.press("query.field", "")
	h.press("query.key", "in")
	h.tt.Type("学习主线")
	h.wait()
	h.tt.Key(0, ui.KeyEnter)
	h.wait()
	if h.a.v.Query != "$in:@learn" {
		t.Fatal(h.a.v)
	}
	h.press("query.edit", "0")
	h.tt.Type("开源与社区")
	h.wait()
	h.tt.Key(0, ui.KeyEnter)
	h.wait()
	if h.a.v.Query != "$in:@community" {
		t.Fatal(h.a.v)
	}
	h.press("query.more", "")
	h.tt.Key(0, ui.KeyEscape)
	h.wait()
	if h.a.v.Query != "$in:@community" || h.a.query.panel != "" {
		t.Fatal("escape lost filter", h.a.v)
	}
	h.tt.Key(0, ui.KeyBackspace)
	h.wait()
	if h.a.v.Query != "" || len(h.a.query.rules) != 0 {
		t.Fatal("filter not deleted", h.a.v)
	}
}
