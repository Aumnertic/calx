package main

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func selectedLines(src []rune, i, j int) (int, int) {
	i, j = min(i, j, len(src)), min(max(i, j), len(src))
	if j > i && src[j-1] == '\n' {
		j--
	} else {
		for j < len(src) && src[j] != '\n' {
			j++
		}
	}
	for i > 0 && src[i-1] != '\n' {
		i--
	}
	if j > i && src[j-1] == '\r' && j < len(src) && src[j] == '\n' {
		j--
	}
	return i, j
}

func localNewline(src []rune, start, end int) string {
	if (end+1 < len(src) && src[end] == '\r' && src[end+1] == '\n') || end == len(src) && start >= 2 && src[start-2] == '\r' {
		return "\r\n"
	}
	return "\n"
}

// The returned width counts ASCII prefix bytes, also its rune width.
func listMarker(t string) (next string, width int, kind string) {
	if len(t) >= 2 && t[1] == ' ' {
		switch t[0] {
		case '>':
			return "> ", 2, "> "
		case '-', '*', '+':
			if len(t) >= 6 && t[2] == '[' && strings.ContainsRune(" xX", rune(t[3])) && t[4:6] == "] " {
				return t[:2] + "[ ] ", 6, "- [ ] "
			}
			return t[:2], 2, "- "
		}
	}
	num := len(t) - len(strings.TrimLeft(t, "0123456789"))
	if num > 0 && num <= 9 && num+2 <= len(t) && (t[num] == '.' || t[num] == ')') && t[num+1] == ' ' {
		n, _ := strconv.Atoi(t[:num])
		return strconv.Itoa(n+1) + t[num:num+2], num + 2, "1. "
	}
	return "", 0, ""
}

func headingMark(t string) int {
	n := len(t) - len(strings.TrimLeft(t, "#"))
	if n > 0 && n <= 6 && len(t) > n && t[n] == ' ' {
		return n + 1
	}
	return 0
}

func matchesPrefix(t, mark string) bool {
	if strings.HasPrefix(mark, "#") {
		return strings.HasPrefix(t, mark)
	}
	_, _, kind := listMarker(t)
	return kind == mark
}

func surrounded(src []rune, i, j int, left, right string) bool {
	n, m := utf8.RuneCountInString(left), utf8.RuneCountInString(right)
	if i < n || j+m > len(src) || string(src[i-n:i]) != left || string(src[j:j+m]) != right {
		return false
	}
	if left == "*" {
		// An existing bold pair must accept emphasis, not lose one star.
		x, y := i, j
		for x > 0 && src[x-1] == '*' {
			x--
		}
		for y < len(src) && src[y] == '*' {
			y++
		}
		return min(i-x, y-j)%2 == 1
	}
	return true
}

func (d *sheetDraft) inCode(at int) bool {
	if d.editor != nil && d.editor.page != nil {
		w := &d.editor.style
		if w.source == d.text.Peek() && len(w.lines) > 0 {
			return w.lines[w.lineAt(at)].code
		}
	}
	src := d.text.Peek()
	rs := []rune(src)
	pos := len(string(rs[:min(len(rs), at)]))
	doc := parser.Parse(src)
	for i := 1; i < doc.Len(); i++ {
		b := doc.Block(i)
		if b.Kind == parser.CodeBlock && b.Start <= pos && pos <= b.End {
			return true
		}
	}
	return false
}

func (ed *sheetEditor) indent(out bool) bool {
	i, j := ed.TextSelection()
	src := []rune(ed.page.source)
	a, z := selectedLines(src, i, j)
	lines := strings.Split(string(src[a:z]), "\n")
	if len(lines) == 1 {
		line := strings.TrimLeft(lines[0], " \t")
		if _, n, _ := listMarker(line); n == 0 && !ed.sheet.inCode(i) {
			return false
		}
	}
	for k, line := range lines {
		if out {
			switch {
			case strings.HasPrefix(line, "  "):
				lines[k] = line[2:]
			case strings.HasPrefix(line, " "), strings.HasPrefix(line, "\t"):
				lines[k] = line[1:]
			}
		} else {
			lines[k] = "  " + line
		}
	}
	text := strings.Join(lines, "\n")
	size := utf8.RuneCountInString(text)
	b, c := a, a+size
	if i == j {
		b = max(a, min(c, i+size-(z-a)))
		c = b
	} else if i > j {
		b, c = c, b
	}
	if text != string(src[a:z]) {
		ed.replace(a, z, text, b, c)
	}
	return true
}

func (ed *sheetEditor) leavePrefix() bool {
	i, j := ed.TextSelection()
	if i != j || i == 0 {
		return false
	}
	src := []rune(ed.page.source)
	a, _ := selectedLines(src, i, i)
	t := string(src[a:i])
	line := strings.TrimLeft(t, " \t")
	_, n, _ := listMarker(line)
	if n == 0 {
		n = headingMark(line)
	}
	if n == 0 || len(line) != n || ed.sheet.inCode(i) {
		return false
	}
	ed.ReplaceText(i-n, i, "")
	return true
}

func (ed *sheetEditor) toggleTask(click bool) bool {
	i, j := ed.TextSelection()
	if i != j || ed.sheet.inCode(i) {
		return false
	}
	src := []rune(ed.page.source)
	a, z := selectedLines(src, i, i)
	line := string(src[a:z])
	body := strings.TrimLeft(line, " \t")
	if _, _, kind := listMarker(body); kind != "- [ ] " {
		return false
	}
	at := a + len(line) - len(body) + 3
	if click {
		i, j = at+3, at+3
	}
	next := "x"
	if src[at] != ' ' {
		next = " "
	}
	ed.replace(at, at+1, next, i, j)
	return true
}

func (ed *sheetEditor) returnKey() bool {
	i, j := ed.TextSelection()
	if i != j {
		return false
	}
	src := []rune(ed.page.source)
	a, z := selectedLines(src, i, i)
	nl := localNewline(src, a, z)
	line := string(src[a:z])
	if i == z && (strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~")) && !strings.Contains(line[3:], line[:1]) {
		// Complete only a new opening fence. Never pair a closing fence
		// or insert a duplicate before an existing closer.
		if (a == 0 || !ed.sheet.inCode(a-1)) && !strings.Contains(string(src[z:]), "\n"+line[:3]) {
			c := i + len(nl)
			ed.replace(i, i, nl+nl+line[:3], c, c)
			return true
		}
	}
	if ed.links.a.continueList(ed.sheet) {
		return true
	}
	if nl == "\r\n" {
		ed.ReplaceText(i, i, nl)
		return true
	}
	return false
}

func (ed *sheetEditor) onKey(k ui.TextKey) bool {
	if ed.popupKey(k) {
		return true
	}
	if ed.links.inline.Peek() != nil {
		return ed.links.onKey(k)
	}
	key, mods := k.Key, k.Mods
	if key == ui.KeyTab && mods&^ui.Shift == 0 {
		if ed.indent(mods == ui.Shift) {
			return true
		}
		i, j := ed.TextSelection()
		if mods == 0 && i == j {
			rs := []rune(ed.page.source)
			for _, mark := range []string{"**", "~~", "`", "*"} {
				n := len(mark)
				if i+n <= len(rs) && string(rs[i:i+n]) == mark {
					ed.SetTextSelection(i+n, i+n)
					return true
				}
			}
		}
		if mods == ui.Shift {
			ed.sheet.heading.Focus()
			return true
		}
	}
	if mods == 0 {
		switch key {
		case ui.KeyEnter:
			return ed.returnKey()
		case ui.KeyUp, ui.KeyLeft, ui.KeyBackspace:
			i, j := ed.TextSelection()
			if i == 0 && j == 0 {
				n := utf8.RuneCountInString(ed.sheet.title.Peek())
				ed.sheet.heading.SetTextSelection(n, n)
				ed.sheet.heading.Focus()
				return true
			}
			if key == ui.KeyBackspace {
				return ed.leavePrefix()
			}
		}
	}
	if mods == ui.Cmd || mods == ui.Cmd|ui.Shift || mods == ui.Cmd|ui.Alt|ui.Shift {
		switch key {
		case ui.KeyV:
			return ed.command("paste")
		case ui.KeyBracketLeft, ui.KeyBracketRight:
			if mods == ui.Cmd {
				ed.indent(key == ui.KeyBracketLeft)
				return true
			}
			if ed.links.session == nil {
				step := 1
				if key == ui.KeyBracketLeft {
					step = -1
				}
				ed.links.a.writer.cycle(step)
			}
			return true
		}
	}
	if mods == ui.Cmd || mods == ui.Ctrl || mods == ui.Super {
		switch key {
		case ui.KeyE:
			return ed.command("code")
		case ui.KeyU:
			return ed.command("underline")
		}
	}
	if mods == ui.Cmd|ui.Shift || mods == ui.Ctrl|ui.Shift {
		switch key {
		case ui.KeyX:
			return ed.command("strikethrough")
		case ui.Key7:
			return ed.command("numbers")
		case ui.Key8:
			return ed.command("bullets")
		case ui.Key9:
			return ed.command("tasks")
		case ui.KeyEnter:
			return ed.toggleTask(false)
		case ui.KeyT:
			ed.toggleCenter()
			return true
		case ui.KeyBackslash:
			return true
		}
	}
	if (mods == ui.Cmd|ui.Alt || mods == ui.Ctrl|ui.Alt) && key >= ui.Key0 && key <= ui.Key6 {
		return ed.command("heading" + strconv.Itoa(int(key-ui.Key0)))
	}
	return ed.links.onKey(k)
}

// Shortcuts, menu-bar commands and context-menu actions all operate on
// Markdown. Formatting the rich buffer itself would be invisible on save.
func (ed *sheetEditor) command(cmd string) bool {
	if ed.Composing() {
		return true
	}
	ed.typed = false
	a, d := ed.links.a, ed.sheet
	switch cmd {
	case "paste", "pasteAndMatchStyle":
		if src := ed.ctx.Clipboard().Text(); src != "" {
			i, j := ed.TextSelection()
			ed.ReplaceText(min(i, j), max(i, j), src)
		}
	case "bold":
		a.formatText(d, "**", "**")
	case "italic":
		a.formatText(d, "*", "*")
	case "underline":
		a.formatText(d, "<u>", "</u>")
	case "code":
		a.formatText(d, "`", "`")
	case "codeBlock":
		a.formatText(d, "```\n", "\n```")
	case "strikethrough":
		a.formatText(d, "~~", "~~")
	case "bullets":
		a.formatText(d, "- ", "")
	case "numbers":
		a.formatText(d, "1. ", "")
	case "tasks":
		a.formatText(d, "- [ ] ", "")
	case "quote":
		a.formatText(d, "> ", "")
	case "link":
		ed.links.insert()
	case "indent", "outdent":
		ed.indent(cmd == "outdent")
	case "alignLeft", "alignCenter", "alignRight": // No equivalent in plain Markdown.
	default:
		if len(cmd) != 8 || !strings.HasPrefix(cmd, "heading") || cmd[7] < '0' || cmd[7] > '6' {
			return false
		}
		marker := ""
		if cmd[7] > '0' {
			marker = strings.Repeat("#", int(cmd[7]-'0')) + " "
		}
		a.formatText(d, marker, "")
	}
	return true
}

func (ed *sheetEditor) menu(m *ui.Menu) {
	i, j := ed.TextSelection()
	a, b := min(i, j), max(i, j)
	copySelection := func() { ed.ctx.WriteClipboard(string([]rune(ed.page.source)[a:b])) }
	m.Item("剪切").Shortcut(ui.Cmd, ui.KeyX).Disabled(a == b).OnClick(func() { copySelection(); ed.ReplaceText(a, b, "") })
	m.Item("复制").Shortcut(ui.Cmd, ui.KeyC).Disabled(a == b).OnClick(copySelection)
	m.Item("粘贴").Shortcut(ui.Cmd, ui.KeyV).OnClick(func() { ed.command("paste") })
	m.Item("全选").Shortcut(ui.Cmd, ui.KeyA).OnClick(func() { ed.SetTextSelection(0, ed.page.doc.Text().Len()) })
	m.Separator()
	for _, item := range []struct{ name, cmd string }{{"粗体", "bold"}, {"斜体", "italic"}, {"删除线", "strikethrough"}, {"行内代码", "code"}, {"插入内链", "link"}} {
		m.Item(item.name).OnClick(func() { ed.command(item.cmd) })
	}
}
