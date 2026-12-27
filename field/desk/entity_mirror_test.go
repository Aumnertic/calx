package main

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestEntityMirrorPortableNames(t *testing.T) {
	safe := regexp.MustCompile("^[a-z0-9-]+[.]md$")
	seen := make(map[string]bool)
	for _, key := range []entityFileKey{
		{"idea", "one"}, {"idea", "One"}, {"idea", "ONE"}, {"goal", "one"},
		{"idea", "é"}, {"idea", "e\u0301"}, {"idea", "📝"}, {"idea", "笔记"},
		{"idea", "/usr/local/bin"}, {"idea", "../..//Alice:foo\\bar"},
		{"ID/E", "abc"}, {"ID", "E/abc"}, {"id", "e/abc"}, {"", ""},
		{"CON", ".."}, {"NUL", "\x00\n?"}, {"../x", string([]byte{0xff})},
		{"idea", strings.Repeat("abc", 500) + "left"},
		{"idea", strings.Repeat("abc", 500) + "right"},
	} {
		name := entityFileName(key)
		if len(name) > 102 || !safe.MatchString(name) || filepath.Base(name) != name || !filepath.IsLocal(name) ||
			entityFileName(key) != name || seen[name] {
			t.Fatalf("unsafe or duplicate filename %q", name)
		}
		seen[name] = true
	}
}
