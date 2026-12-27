package main

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func mustEntityText(t *testing.T, f *Field, key entityFileKey) string {
	t.Helper()
	src, err := entityDocument(f, key)
	if err != nil {
		t.Fatalf("write %+v: %v", key, err)
	}
	got, err := entityFileIdentity(src)
	if err != nil || got != key {
		t.Fatalf("identify %+v: got %+v, err=%v\n%q", key, got, err, src)
	}
	return src
}
func roundTripEntityText(t *testing.T, f *Field, key entityFileKey) string {
	t.Helper()
	before := syncFingerprint(f)
	src := mustEntityText(t, f, key)
	next, err := applyEntityDocument(f, key, src)
	if err != nil {
		t.Fatalf("apply %+v: %v\n%s", key, err, src)
	}
	if before != syncFingerprint(f) {
		t.Fatalf("source mutated on %+v", key)
	}
	if before != syncFingerprint(next) {
		t.Fatalf("loss saving %+v\n%s\nafter\n%s", key, src, mustEntityText(t, &next, key))
	}
	if again := mustEntityText(t, &next, key); again != src {
		t.Fatalf("unstable output\n%s\n%s", src, again)
	}
	return src
}
func rejectEntityText(t *testing.T, f *Field, key entityFileKey, src string, line int) {
	t.Helper()
	before := syncFingerprint(f)
	got, err := applyEntityDocument(f, key, src)
	if err == nil || entityErrorLine(err) < 1 || line > 0 && entityErrorLine(err) != line || !strings.Contains(err.Error(), "行") {
		t.Fatalf("wanted error on line %d, got %v\n%s", line, err, src)
	}
	if !reflect.DeepEqual(got, Field{}) || before != syncFingerprint(f) {
		t.Fatalf("partial write on %v", err)
	}
}
func TestEntityCodecSnapshots(t *testing.T) {
	for _, f := range []Field{personal(), demo(parseDay("2026-12-26"))} {
		f.byID = nil
		for _, e := range f.Board.Entries {
			src := roundTripEntityText(t, &f, entityFileKey{e.Kind, e.ID})
			if !strings.HasPrefix(src, "---\nkind: "+e.Kind+"\n") || !strings.HasSuffix(src, "\n---\n"+e.Note) {
				t.Fatalf("unexpected entry document\n%s", src)
			}
		}
		for _, c := range f.Collections {
			roundTripEntityText(t, &f, entityFileKey{"collection", c.ID})
		}
		for id := range f.Board.Periods {
			roundTripEntityText(t, &f, entityFileKey{"journal", id})
		}
		if f.byID != nil {
			t.Fatal("reader wrote to input index")
		}
	}
}
func TestEntityCodecSpecialText(t *testing.T) {
	for i, s := range []string{"---", "...", "null", "true", "a: b # c", "0012", "中文 ✒︎ 🐈", "'&*[ ]", "\n\n", "\n  两行\n\n", "\t\t#\n---\n...\t\n", "first\r\nsecond\r\n", "first\rother", "before\u0085after\u2028tail\u2029", "\u0085", "\uFEFF \t 球", "\x01\x02\x03", strings.Repeat("文", 256)} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			f := empty()
			key := entityFileKey{"idea", "0012"}
			f.Board.Entries = []Entry{{ID: key.ID, Kind: key.Kind, At: "2024-02-29T13:24:11.123+08:00", Title: "2024-05-31", Note: s, Next: s, Progress: s, Source: s, Ref: s}}
			roundTripEntityText(t, &f, key)
			key = entityFileKey{"journal", "month/2026-12-01"}
			f.Board.Periods[key.ID] = Journal{Outlook: s, Reflection: s}
			src := roundTripEntityText(t, &f, key)
			if !strings.HasSuffix(src, "\n---\n"+s) {
				t.Fatalf("body bytes changed: %q", src)
			}
		})
	}
}
func TestEntityCodecJournal(t *testing.T) {
	f := empty()
	for _, id := range []string{"week/2026-12-21", "month/2026-12-01", "year/2026-01-01"} {
		key := entityFileKey{"journal", id}
		f.Board.Periods[id] = Journal{Outlook: "先留时间\n\n---\n# 清单\n- 1\n- 2\n", Reflection: "记录\n"}
		roundTripEntityText(t, &f, key)
		raw := "\ufeff---\r\nkind: journal\r\nid: " + id + "\r\noutlook: |-\r\n  下一步\r\n  ---\r\n  再看\r\n---\r\n"
		body := "\n# 回顾\r\n---\nkind: idea\n---\n\t无末尾换行"
		next, err := applyEntityDocument(&f, key, raw+body)
		if err != nil || next.Board.Periods[id] != (Journal{Outlook: "下一步\n---\n再看", Reflection: body}) {
			t.Fatalf("edited %+v err %v", next.Board.Periods[id], err)
		}
		clear := "---\nkind: journal\nid: " + id + "\noutlook: \"\"\n---"
		next, err = applyEntityDocument(&f, key, clear)
		if j, ok := next.Board.Periods[id]; err != nil || !ok || j != (Journal{}) {
			t.Fatalf("clear %+v err=%v", j, err)
		}
	}
	for _, id := range []string{"week/2026-12-22", "month/2026-12-02", "year/2026-02-01", "day/2026-12-25", "week/2032-01-05"} {
		rejectEntityText(t, &f, entityFileKey{"journal", id}, "---\nkind: journal\nid: "+id+"\n---\n", 3)
	}
}
func TestEntityCodecEntryEdit(t *testing.T) {
	f := personal()
	key := entityFileKey{"track", "mini"}
	before := syncFingerprint(f)
	src := "---\nkind: track\nid: mini\ntitle: 'Mini: LSM'\nat: 2026-12-26\nreviewEvery: 14\nreview: 2027-01-01\nreviewedAt: 2026-12-24\ndue: 2027-03-01\nstatus: done\nnext: 第二阶段\nprogress: 周记\ntone: mint\nicon: book\n---\n# 原文\r\n"
	next, err := applyEntityDocument(&f, key, src)
	if err != nil {
		t.Fatal(err)
	}
	want := Entry{ID: key.ID, Kind: key.Kind, Title: "Mini: LSM", At: "2026-12-26", Note: "# 原文\r\n", ReviewEvery: 14, Review: "2027-01-01", ReviewedAt: "2026-12-24", Due: "2027-03-01", Status: "done", Next: "第二阶段", Progress: "周记", Tone: "mint", Icon: "book", Source: f.entry(key.ID).Source, Group: "study"}
	if *next.entry(key.ID) != want || !slices.Equal(next.Board.Links, f.Board.Links) {
		t.Fatalf("wanted %+v got %+v", want, next.entry(key.ID))
	}
	roundTripEntityText(t, &next, key)
	cleared, err := applyEntityDocument(&next, key, "---\nkind: track\nid: mini\ntitle: 整理\nat: 2027-01-01\nstatus: \"\"\nreviewEvery: 0\ndue: \"\"\n---\n")
	if err != nil {
		t.Fatal(err)
	}
	e := cleared.entry(key.ID)
	if e.Status != "" || e.Due != "" || e.ReviewEvery != 0 || e.Next != want.Next || e.Note != "" {
		t.Fatalf("clear lost optional data: %+v", e)
	}
	next.Board.Links[0].By = "改动"
	next.Views["field"][0].ID = "改动"
	next.Board.Periods["year/2027-01-01"] = Journal{}
	if syncFingerprint(f) != before {
		t.Fatal("result shares storage with input")
	}
}
func TestEntityCodecErrors(t *testing.T) {
	f := personal()
	key := entityFileKey{"track", "mini"}
	base := "---\nkind: track\nid: mini\ntitle: abc\nat: 2026-12-26\n"
	end := "---\n"
	for _, extra := range []string{"id: mini", "status: active", "status: null", "source: 假来源", "ref: remote", "proposed: true", "from: other", "note: 不接收", "schedule: {}", "review_every: 12", "reviewEvery: 3.2", "reviewEvery: 0x10", "reviewEvery: -1", "reviewEvery: 3661", "reviewEvery: 01", "reviewEvery: \"14\"", "due: 2026-02-29", "reviewedAt: tomorrow", "review: 2027-01-00", "icon: [wrong]", "title: 二次", "group: other", "progress: &a abc", "progress: !!str ok", "<<: {tone: rose}", "next: \"\\0\"", "links: [null]", "links: null", "links: {to: mini, rel: related}", "links: [{to: mini, rel: related}]"} {
		rejectEntityText(t, &f, key, base+extra+"\n"+end, 6)
	}
	for _, tc := range []struct {
		text string
		line int
	}{
		{"kind: track\nid: mini", 1}, {base, 6}, {base + "next: [abc\n" + end, 0},
		{base + "--- # duplicate document\nkind: track\n" + end, 0},
		{strings.Replace(base, "mini", "os", 1) + end, 3},
		{strings.Replace(base, "track", "goal", 1) + end, 2},
		{strings.Replace(base, "track", "week", 1) + end, 2},
		{strings.Replace(base, "abc", "\"\"", 1) + end, 4},
		{strings.Replace(base, "2026-12-26", "2026-12-26extra", 1) + end, 5},
		{strings.Replace(base, "2026-12-26", "2026-02-30", 1) + end, 5},
		{strings.Replace(base, "2026-12-26", "2026-12-26T24:00", 1) + end, 5},
		{base + "status: done\nstatus: paused\n" + end, 7},
		{base + "links:\n  - to: rust\n    rel: related\n    by: 伪造\n" + end, 9},
		{base + "links:\n  - to: rust\n    rel: related\n    rel: requires\n" + end, 9},
		{base + "links:\n  - to: rust\n    rel: related\n    proposed: true\n" + end, 9},
		{base + end + "a\n\xff", 8}, {base + end + "a\n\x00", 8},
	} {
		rejectEntityText(t, &f, key, tc.text, tc.line)
	}
	if entityErrorLine(nil) != 0 || entityErrorLine(errors.New("without line")) != 0 || entityErrorLine(fmt.Errorf("wrapped: %w", entityProblem(5, "无效"))) != 5 {
		t.Fatal("error positions")
	}
	for _, k := range []entityFileKey{{"goal", "mini"}, {"track", "lost"}, {"collection", "lost"}, {"journal", "year/1990-01-01"}} {
		if _, err := entityDocument(&f, k); err == nil {
			t.Fatalf("wrote missing file %+v", k)
		}
	}
}
