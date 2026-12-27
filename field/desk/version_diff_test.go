package main

import (
	"strings"
	"testing"
)

func TestVersionParagraphDiffKeepsByteBoundaries(t *testing.T) {
	for _, pair := range [][2]string{
		{"甲\n\n乙\n\n尾部", "前言\n\n甲\n\n丙\n\n尾部"},
		{"\r\n🐾\r\n\r\n结束", "\r\n🐾改过\r\n\r\n结束"},
		{"正文\n\n", ""}, {"", "新增\n\n段二"},
		{"A\n\nB\n\nC", "A\n\nC"},
		{"相同\n\n相同\n\n剩余", "相同\n\n新段\n\n相同\n\n剩余"},
		{strings.Repeat("段落\n\n", 810), strings.Repeat("另一个段落\n\n", 881)},
	} {
		now := entryVersion(Entry{ID: "a", Kind: "idea", Note: pair[0]}, false)
		historical := now
		historical.Entry.Note = pair[1]
		patches := diffVersion(now, historical)
		selected := map[int]bool{}
		for i := range patches {
			selected[i] = true
		}
		restored, err := restoreVersionParts(now, patches, selected)
		if err != nil || restored != historical {
			t.Fatalf("cannot reconstruct %d -> %d bytes, %v", len(pair[0]), len(pair[1]), err)
		}
		unchanged, err := restoreVersionParts(now, patches, nil)
		if err != nil || unchanged != now {
			t.Fatal("empty selection changed record")
		}
	}
}

func TestVersionPartialRestoreAndStaleInput(t *testing.T) {
	current := entryVersion(Entry{ID: "x", Kind: "track", Title: "当前标题", Note: "一\n\n现在\n\n未保存", Progress: "W5"}, false)
	past := entryVersion(Entry{ID: "x", Kind: "track", Title: "原题", Note: "一\n\n以前\n\n正文", Progress: "W2"}, false)
	changes := diffVersion(current, past)
	if len(changes) != 4 || changes[1].label != "正文 · 第 2 段" {
		t.Fatal(changes)
	}
	selected := map[int]bool{1: true, 3: true}
	restored, err := restoreVersionParts(current, changes, selected)
	if err != nil || restored.Entry.Note != "一\n\n以前\n\n未保存" || restored.Entry.Progress != "W2" || restored.Entry.Title != "当前标题" {
		t.Fatal(restored, err)
	}
	current.Entry.Note = "外部修改"
	if _, err := restoreVersionParts(current, changes, selected); err == nil {
		t.Fatal("accepted stale offsets")
	}
}

func TestVersionDeltaIgnoresUnrelatedData(t *testing.T) {
	f := demo(now)
	after := f.clone()
	after.entry("mini").Source = "来源标签"
	after.entry("mini").Ref = "private"
	after.Tray = []string{"mini"}
	if got := versionDelta(f, after); len(got) != 0 {
		t.Fatal("provenance entered local versions", got)
	}
	after.entry("mini").Note = "新内容"
	got := versionDelta(f, after)
	if len(got) != 1 || got[0].After.Entry.Ref != "" || got[0].After.Entry.Source != "" {
		t.Fatal("leaked reference metadata", got)
	}
}
