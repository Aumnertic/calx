package main

import (
	"fmt"
	"strconv"
	"strings"
)

type versionParagraph struct {
	at   int
	text string
}

// Attach separators to the preceding paragraph. The original byte slices
// including blank lines, indentation and Windows line endings remain exact.
func versionParagraphs(src string) []versionParagraph {
	var parts []versionParagraph
	start, at := 0, 0
	blank := false
	for line := range strings.SplitAfterSeq(src, "\n") {
		empty := strings.TrimSpace(line) == ""
		if !empty && blank {
			parts = append(parts, versionParagraph{start, src[start:at]})
			start = at
		}
		blank = empty
		at += len(line)
	}
	if start < len(src) {
		parts = append(parts, versionParagraph{start, src[start:]})
	}
	return parts
}

type versionAnchor struct{ current, past int }

// A longest common subsequence keeps unchanged paragraphs pinned even
// after insertions. The large-note path uses ordered unique anchors to
// bound memory; unanchored paragraphs remain available as individual edits.
func versionAnchors(a, b []versionParagraph) []versionAnchor {
	var anchors []versionAnchor
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return nil
	}
	if n > 350000/m {
		index := map[string]int{}
		for i, v := range b {
			if _, exists := index[v.text]; exists {
				index[v.text] = -1
			} else {
				index[v.text] = i
			}
		}
		last := -1
		for i, v := range a {
			if j, ok := index[v.text]; ok && j > last {
				anchors = append(anchors, versionAnchor{i, j})
				last = j
			}
		}
		return anchors
	}
	stride := m + 1
	lengths := make([]uint32, (n+1)*stride)
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			at := i*stride + j
			if a[i].text == b[j].text {
				lengths[at] = lengths[at+stride+1] + 1
			} else {
				lengths[at] = max(lengths[at+stride], lengths[at+1])
			}
		}
	}
	for i, j := 0, 0; i < n && j < m; {
		if a[i].text == b[j].text {
			anchors = append(anchors, versionAnchor{i, j})
			i++
			j++
		} else if lengths[(i+1)*stride+j] >= lengths[i*stride+j+1] {
			i++
		} else {
			j++
		}
	}
	return anchors
}

type versionPatch struct {
	key, label    string
	from, to      int
	current, past string
}

func versionParagraphDiff(key, label, current, past string) []versionPatch {
	a, b := versionParagraphs(current), versionParagraphs(past)
	var result []versionPatch
	i, j := 0, 0
	for _, z := range append(versionAnchors(a, b), versionAnchor{len(a), len(b)}) {
		for i < z.current || j < z.past {
			at := len(current)
			if i < len(a) {
				at = a[i].at
			}
			patch := versionPatch{key: key, label: fmt.Sprintf("%s · 第 %d 段", label, i+1), from: at, to: at}
			if i < z.current {
				patch.current = a[i].text
				patch.to += len(patch.current)
				i++
			}
			if j < z.past {
				patch.past = b[j].text
				j++
			}
			if patch.current != patch.past {
				result = append(result, patch)
			}
		}
		i, j = z.current+1, z.past+1
	}
	return result
}

func diffVersion(current, past versionDocument) []versionPatch {
	var changes []versionPatch
	if current.Key != past.Key {
		return nil
	}
	fields := past.fields()
	for i, n := range current.fields() {
		prior := fields[i]
		if prior.value == n.value {
			continue
		}
		if n.long {
			changes = append(changes, versionParagraphDiff(n.key, n.label, n.value, prior.value)...)
		} else {
			changes = append(changes, versionPatch{n.key, n.label, 0, len(n.value), n.value, prior.value})
		}
	}
	return changes
}

func (d *versionDocument) set(key, raw string) {
	switch key {
	case "outlook":
		d.Journal.Outlook = raw
	case "reflection":
		d.Journal.Reflection = raw
	case "title":
		d.Entry.Title = raw
	case "note":
		d.Entry.Note = raw
	case "next":
		d.Entry.Next = raw
	case "group":
		d.Entry.Group = raw
	case "progress":
		d.Entry.Progress = raw
	case "at":
		d.Entry.At = raw
	case "due":
		d.Entry.Due = raw
	case "review":
		d.Entry.Review = raw
	case "interval":
		d.Entry.ReviewEvery, _ = strconv.Atoi(raw)
	}
}

func restoreVersionParts(current versionDocument, parts []versionPatch, selected map[int]bool) (versionDocument, error) {
	result := current
	fields := map[string][]versionPatch{}
	for i, patch := range parts {
		if selected[i] {
			fields[patch.key] = append(fields[patch.key], patch)
		}
	}
	for _, field := range current.fields() {
		changes := fields[field.key]
		if len(changes) == 0 {
			continue
		}
		var text strings.Builder
		from := 0
		for _, part := range changes {
			if part.from < from || part.to < part.from || part.to > len(field.value) || field.value[part.from:part.to] != part.current {
				return current, fmt.Errorf("「%s」已变动，请重新对照", field.label)
			}
			text.WriteString(field.value[from:part.from])
			text.WriteString(part.past)
			from = part.to
		}
		text.WriteString(field.value[from:])
		result.set(field.key, text.String())
	}
	return result, nil
}

func copyVersionParts(parts []versionPatch, selected map[int]bool) string {
	var text strings.Builder
	current := ""
	for i, part := range parts {
		if !selected[i] || part.past == "" {
			continue
		}
		if current != "" && current != part.key {
			text.WriteString("\n\n")
		}
		text.WriteString(part.past)
		current = part.key
	}
	return text.String()
}
