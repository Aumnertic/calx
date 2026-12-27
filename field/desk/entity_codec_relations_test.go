package main

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestEntityCodecLinks(t *testing.T) {
	f := personal()
	key := entityFileKey{"activity", "review-lines"}
	preserved := Link{From: key.ID, To: "mini", Rel: "progress", By: "Agent"}
	incoming := Link{From: "cal", To: key.ID, Rel: "related", By: "原作者"}
	suggestion := Link{From: key.ID, To: "catalog", Rel: "part", By: "归档", Proposed: true}
	hidden := Link{From: key.ID, To: "os", Rel: "related", By: "旧记录"}
	f.Board.Links = []Link{
		{From: key.ID, To: "direction", Rel: "progress", By: "旧数据"},
		incoming, suggestion, preserved,
		{From: "rust", To: key.ID, Rel: "part"},
		{From: "eng", To: "rust", Rel: "part"},
		hidden,
	}
	f.Bin = map[string]string{"os": "2026-12-26", "sketch": "2026-12-26"}
	src := roundTripEntityText(t, &f, key)
	for _, private := range []string{"Agent", "归档", "proposed", "by:", "from:", "to: catalog", "to: cal"} {
		if strings.Contains(src, private) {
			t.Fatalf("unexpected attribution in file %q\n%s", private, src)
		}
	}
	base := "---\nkind: activity\nid: review-lines\ntitle: 整理\nat: 2026-12-26\n"
	links := base + "links:\n"
	end := "---\n归档\n"
	for _, bad := range []string{
		"  - {to: catalog, rel: part}", "  - {to: cal, rel: related}", "  - {to: sketch, rel: related}",
		"  - {to: eng, rel: part}", "  - {to: rust, rel: part}", "  - {to: missing, rel: progress}",
		"  - {to: mini, rel: unknown}", "  - {to: mini}", "  - {rel: related}", "  - {to: mini, rel: progress, by: Agent}",
		"  - {to: mini, rel: progress, from: eng}", "  - {to: mini, rel: progress, proposed: true}",
	} {
		rejectEntityText(t, &f, key, links+bad+"\n"+end, 7)
	}
	rejectEntityText(t, &f, key, links+"  - {to: mini, rel: progress}\n  - {to: mini, rel: progress}\n"+end, 8)
	next, err := applyEntityDocument(&f, key, links+"  - {to: mini, rel: progress}\n  - {to: exchange, rel: progress}\n  - {to: os, rel: related}\n"+end)
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Clone(f.Board.Links)
	want[0], want[3] = preserved, Link{From: key.ID, To: "exchange", Rel: "progress", By: "我"}
	if !slices.Equal(want, next.Board.Links) {
		t.Fatalf("wrong link rewrite\n%+v\n%+v", want, next.Board.Links)
	}
	roundTripEntityText(t, &next, key)
	cleared, err := applyEntityDocument(&f, key, base+"links: []\n"+end)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cleared.Board.Links, []Link{incoming, suggestion, f.Board.Links[4], f.Board.Links[5]}) {
		t.Fatalf("removed private links: %+v", cleared.Board.Links)
	}
}
func TestEntityCodecCollection(t *testing.T) {
	f := personal()
	key := entityFileKey{"collection", "learn"}
	f.collection("learn").Query.Include = []string{}
	roundTripEntityText(t, &f, key)
	base := "---\nkind: collection\nid: learn\ntitle: 学习主线\n"
	end := "---\n"
	src := base + "icon: book\ntone: mint\nprojection: 动态\nsort: 默认顺序\nstar: false\nquery:\n  kind: track\n  group: study\n  scope: all\n  match: 课程\n  expression: '$type:track -$in:@ideas'\n  include: [exchange-list, exchange-room]\n  exclude: [sketch]\n  order: [exchange-room, exchange-list, course]\n" + end
	next, err := applyEntityDocument(&f, key, src)
	if err != nil {
		t.Fatal(err)
	}
	c := next.collection("learn")
	if c.Star || c.Projection != "动态" || c.Icon != "book" || c.Tone != "mint" || c.Query.Group != "study" || c.Query.Match != "课程" || !reflect.DeepEqual(next.Views, f.Views) {
		t.Fatalf("changed wrong fields: %+v", c)
	}
	visible := next.run(c.Query, c.Sort, parseDay("2026-12-21"), parseDay("2026-12-26"))
	if !slices.Equal(visible[:min(len(visible), 3)], []string{"exchange-room", "exchange-list", "course"}) || slices.Contains(visible, "sketch") {
		t.Fatalf("wrong visible ordering %v", visible)
	}
	roundTripEntityText(t, &next, key)
	manual, err := applyEntityDocument(&next, key, base+"query: {kind: manual, include: [mini, rust], order: [rust, mini]}\n"+end)
	if err != nil {
		t.Fatal(err)
	}
	if got := manual.collection("learn").Query; got.Scope != "" || got.Expression != "" || got.Kind != "manual" || got.Group != "" || got.Match != "" || len(got.Exclude) != 0 {
		t.Fatalf("query should be replaced as a unit, got %+v", got)
	}
	for _, bad := range []string{"projection: rainbow", "sort: none", "star: yes", "star: 1", "star: \"false\"", "query: {kind: way}", "query: {group: elsewhere}", "query: {scope: tomorrow}", "query: {sort: a}", "query: {expression: '$in:@learn'}", "query: {expression: '$in:不存在'}", "query: {expression: '>帮助'}", "query: {include: [missing]}", "query: {include: [mini, mini]}", "query: {include: [mini], exclude: [mini]}", "query: {order: [missing]}", "query: {exclude: [missing]}", "query: {kind: goal, kind: track}", "views: [field]"} {
		rejectEntityText(t, &f, key, base+bad+"\n"+end, 5)
	}
	rejectEntityText(t, &f, key, base+end+"不能丢失这段正文", 6)
	f.collection("ideas").Query.Expression = "$in:学习主线"
	rejectEntityText(t, &f, key, base+"query:\n  expression: '$in:@ideas'\n"+end, 6)
	rejectEntityText(t, &f, key, strings.Replace(base, "学习主线", "改名", 1)+end, 4)
	f.collection("ideas").Query.Expression = "$in:@learn"
	if _, err := applyEntityDocument(&f, key, strings.Replace(base, "学习主线", "改名", 1)+end); err != nil {
		t.Fatal(err)
	}
}
