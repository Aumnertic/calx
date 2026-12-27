package main

import (
	"fmt"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type filePackLine struct {
	local, incoming int
	text            string
	marker          string
}

// Keep the ending with the line. A change to an empty line or final LF
// then has a visible row, even if its text would otherwise be identical.
// Extremely dense files are grouped to bound the number of diff anchors.
func filePackLines(text string, step int) []versionParagraph {
	if text == "" {
		return nil
	}
	out := make([]versionParagraph, 0, min(64, strings.Count(text, "\n")+1))
	start, end, number, count := 0, 0, 1, 0
	for line := range strings.SplitAfterSeq(text, "\n") {
		if line == "" {
			break
		}
		end += len(line)
		count++
		if count == step || end == len(text) {
			out = append(out, versionParagraph{at: number, text: text[start:end]})
			number += count
			count = 0
			start = end
		}
	}
	return out
}

func filePackRows(local, incoming, mode string) []filePackLine {
	step := max(strings.Count(local, "\n"), strings.Count(incoming, "\n"))/24000 + 1
	before, after := filePackLines(local, step), filePackLines(incoming, step)
	var rows []filePackLine
	add := func(left, right int, marker, source string) {
		// A single minified line can be megabytes long. Give the virtual
		// list bounded shaping work while retaining every source character.
		for len(source) > 1536 {
			cut := 1536
			for cut > 0 && !utf8.RuneStart(source[cut]) {
				cut--
			}
			rows = append(rows, filePackLine{left, right, source[:cut], marker})
			left, right = 0, 0
			source = source[cut:]
		}
		text, lf := strings.CutSuffix(source, "\n")
		if !lf {
			text += "  ⟨无末尾换行⟩"
		} else if strings.HasSuffix(text, "\r") {
			text = strings.TrimSuffix(text, "\r") + "  ⟨CRLF⟩"
		}
		if marker != "" {
			plain := strings.TrimRight(text, " ")
			text = strings.ReplaceAll(plain, "\t", "⇥   ") + strings.Repeat("·", len(text)-len(plain))
			if text == "" {
				text = "⟨空行⟩"
			}
		}
		rows = append(rows, filePackLine{left, right, text, marker})
	}
	if mode == "local" || mode == "incoming" {
		if mode == "local" {
			for _, r := range before {
				add(r.at, 0, "", r.text)
			}
		} else {
			for _, r := range after {
				add(0, r.at, "", r.text)
			}
		}
		return rows
	}
	// versionAnchors also handles large inputs without an N × M table.
	anchors := versionAnchors(before, after)
	i, j := 0, 0
	for n := 0; n <= len(anchors); {
		a, b := len(before), len(after)
		if n < len(anchors) {
			a, b = anchors[n].current, anchors[n].past
		}
		for ; i < a; i++ {
			add(before[i].at, 0, "−", before[i].text)
		}
		for ; j < b; j++ {
			add(0, after[j].at, "+", after[j].text)
		}
		if n == len(anchors) {
			break
		}
		end := n + 1
		for end < len(anchors) && anchors[end].current == a+end-n && anchors[end].past == b+end-n {
			end++
		}
		count := end - n
		for x := 0; x < count; x++ {
			if x == 3 && count > 8 {
				omitted := before[a+count-3].at - before[a+x].at
				rows = append(rows, filePackLine{marker: "…", text: fmt.Sprintf("另有 %d 行相同", omitted)})
				x = count - 3
			}
			add(before[a+x].at, after[b+x].at, "", before[a+x].text)
		}
		i, j, n = a+count, b+count, end
	}
	return rows
}

func (c filePackChange) lines(mode string, narrow bool) {
	rows := filePackRows(c.local, c.incoming, mode)
	indices := make([]int, len(rows))
	for i := range indices {
		indices[i] = i
	}
	ui.List(indices, func(i int) int { return i }, func(i int, _ ui.ListRow) {
		item := rows[i]
		fg, bg := body, page
		switch item.marker {
		case "−":
			fg = ink
			bg = whiteTint(colors["rose"], .10)
		case "+":
			fg = ink
			bg = whiteTint(colors["mint"], .11)
		case "…":
			fg = gray
			bg = paper
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Padding(5, 8), s.Gap(7), s.Background(bg)).Children(func() {
			num := func(n int) {
				str := ""
				if n > 0 {
					str = fmt.Sprint(n)
				}
				ui.Text(str).Style(s.Font("monospace"), s.FontSize(11.5), s.TextColor(gray), s.Width(32), s.NoShrink(true), s.LineHeight(1.8), s.MaxLines(1))
			}
			if mode == "diff" && !narrow {
				num(item.local)
				num(item.incoming)
			} else {
				num(max(item.local, item.incoming))
			}
			if mode == "diff" {
				ui.Text(item.marker).Style(s.Width(13), s.TextColor(fg), s.FontSize(13), s.NoShrink(true), s.LineHeight(1.55))
			}
			ui.Text(item.text).Selectable().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Font("monospace"), s.FontSize(13), s.LineHeight(1.56), s.TextColor(fg))
		})
	}).EstimatedRowHeight(31).Overscan(3).Label("文稿内容对照").Style(s.Width(s.Fill), s.Grow(1), s.Height(0), s.MinHeight(0), s.Background(page), s.Radius(9))
}
