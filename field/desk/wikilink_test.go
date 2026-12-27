package main

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func wikiFixture() *Field {
	f := empty()
	for _, e := range []Entry{
		{ID: "source", Kind: "idea", Title: "阅读提纲", Note: "研究 [[LSM|存储]] 与 [[数据库#事务]] 之间的联系。\n[[重复]] [[失效]]"},
		{ID: "lsm", Kind: "track", Title: "LSM", Note: "---\naliases: [小存储引擎, Mini-KV]\n---\n## 缓存\n正文提及 MemTable。"},
		{ID: "db", Kind: "track", Title: "数据库", Note: "---\n别名:\n  - database\n  - 数据库系统\n---\n# 事务\n[[阅读提纲]]\n\n## 日志"},
		{ID: "other", Kind: "idea", Title: "重放", Note: "[[存储]] [[id:dup/2|第二篇]]"},
		{ID: "dup/1", Kind: "idea", Title: "重复"},
		{ID: "dup/2", Kind: "goal", Title: "重复"},
		{ID: "archived", Kind: "idea", Title: "失效", Note: "[[阅读提纲]]"},
	} {
		e.At = "2026-12-26"
		f.Board.Entries = append(f.Board.Entries, e)
	}
	f.Bin = map[string]string{"archived": "2026-12-25"}
	return &f
}

func TestWikiSyntaxMarkdownAndEscapes(t *testing.T) {
	src := "🐾[[LSM|存储]]旁边 [[数据库#事务|详情]]\n" +
		"\\[[转义]] \\\\[[可见]] ![[图片]] `[[行内代码]]`\n" +
		"\n```md\n[[围栏]]\n```\n\n" +
		"    [[缩进代码]]\n\n> ~~~\n> [[嵌套围栏]]\n> ~~~\n" +
		"\n[外部](https://example.invalid/[[路径]])\n" +
		"[[名称\\#甲\\|乙|别\\|名]] [[#小标题]] [[半截\n未完]] [[]] [[末条]]"
	refs := wikiScan(src)
	var titles []string
	for _, r := range refs {
		if got := string([]rune(src)[r.start:r.end]); got != src[r.from:r.to] {
			t.Fatalf("Unicode source range %v %q", r, got)
		}
		titles = append(titles, r.target)
	}
	if !slices.Equal(titles, []string{"LSM", "数据库", "可见", "名称#甲|乙", "", "末条"}) {
		t.Fatalf("unexpected syntax %q", titles)
	}
	if refs[0].start != 1 || refs[0].alias != "存储" || refs[1].section != "事务" || refs[3].alias != "别|名" {
		t.Fatal(refs)
	}
	got, ok := wikiAt(src, refs[1].start+1)
	if !ok || got != refs[1] {
		t.Fatal(got)
	}
	if _, ok = wikiAt(src, 0); ok {
		t.Fatal("outside matches")
	}
	display, rendered := wikiReading(src)
	if len(rendered) != len(refs) || !strings.Contains(display, "[存储](calref:0)") || !strings.Contains(display, "`[[行内代码]]`") || !strings.Contains(display, "[[围栏]]") {
		t.Fatal(display)
	}
}

func TestWikiPartialCompletion(t *testing.T) {
	for _, pair := range []struct {
		src   string
		found bool
	}{
		{"🐾 写作 [[", true}, {"[[数", true}, {"[[页#标", true}, {"[[页|别名", false}, {"[[页]]", false},
		{"\\[[转义", false}, {"![[图片", false}, {"```go\n[[非引用", false}, {"~~~\n[[略", false},
		{"`[[无效`", false}, {"[[标题\n换行", false}, {"普通正文", false},
	} {
		_, ok := wikiIncomplete(pair.src, utf8.RuneCountInString(pair.src))
		if ok != pair.found {
			t.Fatal(pair.src, ok)
		}
	}
	r, ok := wikiIncomplete("甲[[LSM]]乙", 6)
	if !ok || r.start != 1 || r.end != 8 {
		t.Fatal(r, ok)
	}
}

func TestWikiIndexAmbiguityAliasesAndHeadings(t *testing.T) {
	f := wikiFixture()
	b := newWikiBook(f)
	for q, want := range map[string][]string{"LSM": {"lsm"}, "mini-kv": {"lsm"}, "存储": {"lsm"}, "重放": {"other"}, "第二篇": {"dup/2"}, "重复": {"dup/1", "dup/2"}, "database": {"db"}, "数据库系统": {"db"}, "失效": nil, "id:archived": nil, "#事务": {"source"}} {
		if got := b.resolve("source", wikiParseName(q)); !slices.Equal(got, want) {
			t.Fatalf("%q: %v, want %v", q, got, want)
		}
	}
	if got := b.suggest("MemTable", "source"); len(got) != 1 || got[0].id != "lsm" {
		t.Fatal(got)
	}
	if got := b.suggest("数据库#日", "source"); len(got) != 1 || got[0].section != "日志" {
		t.Fatal(got)
	}
	if got := b.suggest("#事", "db"); len(got) != 1 || got[0].section != "事务" {
		t.Fatal(got)
	}
	if got := b.suggest("小存储", "source"); len(got) == 0 || b.spelling(got[0], wikiRef{}) != "[[LSM|小存储引擎]]" {
		t.Fatal(got)
	}
	if got := b.suggest("重复", "source"); len(got) < 2 || b.spelling(got[1], wikiRef{}) != "[[id:dup/2|重复]]" {
		t.Fatal(got)
	}
	if got := b.inbound("source"); len(got) != 1 || got[0].id != "db" {
		t.Fatal(got)
	}
	if got := b.inbound("dup/1"); len(got) != 0 {
		t.Fatal("picked ambiguous candidate", got)
	}
	if got := b.inbound("dup/2"); len(got) != 1 || got[0].id != "other" {
		t.Fatal(got)
	}
	rows := b.outbound("source", f.entry("source").Note+" [[数据库#遗失]]")
	if len(rows) != 5 || rows[0].problem || rows[1].problem || !rows[2].problem || rows[3].tag != "断链" || rows[4].tag != "标题缺失" {
		t.Fatal(rows)
	}
}

func TestWikiBatchAtomicity(t *testing.T) {
	h := setup(t)
	h.field = *wikiFixture()
	h.field.link("db", "source", "requires")
	before := syncFingerprint(h.field)
	_, err := h.publishWikiLinks("source", []string{"lsm", "db"}, "requires")
	if err == nil || len(h.undo) > 0 || syncFingerprint(h.field) != before {
		t.Fatal("cycle partially committed", err)
	}
	for _, id := range []string{"source", "archived", "missing"} {
		if _, err := h.publishWikiLinks("source", []string{"lsm", id}, "related"); err == nil || syncFingerprint(h.field) != before {
			t.Fatal("invalid target", id)
		}
	}
	n, err := h.publishWikiLinks("source", []string{"lsm", "lsm", "db"}, "related")
	if err != nil || n != 2 || len(h.undo) != 1 {
		t.Fatal(n, err, len(h.undo))
	}
	n, err = h.publishWikiLinks("lsm", []string{"source"}, "related")
	if err != nil || n != 0 || len(h.undo) != 1 {
		t.Fatal("duplicate", n, err)
	}
	h.field.Board.Links = append(h.field.Board.Links, Link{From: "source", To: "other", Rel: "related", Proposed: true})
	before = syncFingerprint(h.field)
	if _, err := h.publishWikiLinks("source", []string{"dup/1", "other"}, "related"); err == nil || syncFingerprint(h.field) != before {
		t.Fatal("promoted pending edge")
	}
}
