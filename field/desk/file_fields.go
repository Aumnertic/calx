package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"go.yaml.in/yaml/v3"
)

type sourceField struct{ key, name, example string }

func sourceFields(k entityFileKey) []sourceField {
	title := sourceField{"title", "标题", `""`}
	switch k.Kind {
	case "journal":
		return []sourceField{{"outlook", "展望", "|\n  "}}
	case "collection":
		return []sourceField{title, {"query", "集合查询", "{}"}, {"icon", "图标", "folders"}, {"tone", "颜色", "iris"}, {"projection", "显示字段", "简洁"}, {"sort", "排序", "默认顺序"}, {"star", "收藏", "false"}}
	}
	if !fileIsEntry(k) {
		return []sourceField{{"data", "配置", "{}"}}
	}
	fields := []sourceField{title, {"at", "记录时间", `""`}, {"next", "下一步", `""`}}
	if k.Kind == "track" {
		fields = append(fields, sourceField{"group", "分组", "study"}, sourceField{"progress", "进度", `""`})
	}
	if k.Kind != "activity" && k.Kind != "event" {
		fields = append(fields, sourceField{"status", "状态", `""`}, sourceField{"due", "截止日期", `""`}, sourceField{"review", "回看日期", `""`}, sourceField{"reviewEvery", "回看间隔（天）", "7"})
	}
	if k.Kind == "event" || k.Kind == "todo" {
		fields = append(fields, sourceField{"schedule", "日历与提醒", "{}"})
	}
	return append(fields, sourceField{"links", "出向关联", "[]"}, sourceField{"icon", "图标", `""`}, sourceField{"tone", "颜色", `""`})
}

func (d *sourceSession) fieldPanel() {
	d.scroller(func() {
		for _, item := range sourceFields(d.key) {
			ui.ButtonBase().Label("定位 "+item.key).KeepFocus().Style(s.Height(35), s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Justify(s.Start), s.NoShrink(true), s.Padding(0, 8), s.Radius(7), s.Hover(s.Background(white)), s.Cursor(s.CursorPointer)).
				OnClick(func() { d.selectField(item) }).Children(func() {
				agendaLine(item.key, 13, deep, s.Regular).Style(s.Font("Menlo"))
				settingsSpacer()
				agendaLine(item.name, 12, gray, s.Regular)
				settingsIcon("corner-down-left", 14, gray)
			})
		}
		settingsRule()
		fileParagraph("点击已有字段选中它的值，缺少的字段会插在文件头末尾。kind 和 id 用来定位文件。", gray)
		if d.key.Kind == "event" {
			fileParagraph("schedule 中可填写 end、zone、location、reminder，以及 rule 和 exceptions。", body)
		}
		if d.key.Kind == "collection" {
			fileParagraph("query.expression 接受搜索框中的检索语法。手动成员请用 query.include 列出 ID。", body)
		}
		if d.key.Kind == "theme" {
			fileParagraph("把 :root 颜色变量写到第二条分隔线下。清空正文恢复默认配色。", body)
		}
		if fileIsEntry(d.key) {
			fileParagraph("日期形如 2027-01-10。清除值用空字符串，删除出向关联用 links: []。", body)
		}
	})
}
func (d *sourceSession) selectInitial() {
	src := d.doc.st.Buffer.String()
	if fileIsEntry(d.key) || d.key.Kind == "collection" {
		if i, j := sourceFieldRange(src, "title"); i >= 0 {
			d.selectBytes(i, j)
			return
		}
	}
	d.selectBytes(0, 0)
}
func (d *sourceSession) selectField(item sourceField) {
	if d.composing() {
		return
	}
	src := d.doc.st.Buffer.String()
	start, end := sourceFieldRange(src, item.key)
	if start < 0 {
		_, _, err := fileParts(src)
		if err != nil {
			d.message.Set(err.Error())
			return
		}
		head := fileHeadOnly(src)
		pos := strings.LastIndex(head, "\n---")
		if pos < 0 {
			return
		}
		d.selectBytes(pos+1, pos+1)
		d.doc.st.Insert(item.key + ": " + item.example + "\n")
		start, end = sourceFieldRange(d.doc.st.Buffer.String(), item.key)
	}
	if ui.Current().Size().Peek().Width < 790 {
		d.panel.Set("")
	}
	if start >= 0 {
		d.selectBytes(start, end)
	}
}

// Byte offsets are required by MyGo's code editor. Resolve only a YAML
// root key and keep the user's quotes, indentation and trailing comment.
func sourceFieldRange(src, key string) (int, int) {
	head := fileHeadOnly(src)
	prefix := key + ":"
	for at := 0; at < len(head); {
		line, rest, more := strings.Cut(head[at:], "\n")
		if strings.HasPrefix(line, prefix) {
			raw := line[len(prefix):]
			trimmed := strings.TrimLeft(raw, " \t")
			start := at + len(line) - len(trimmed)
			end := start + len(strings.TrimRight(trimmed, " \t\r"))
			if len(trimmed) > 0 && (trimmed[0] == '"' || trimmed[0] == '\'') {
				quote := trimmed[0]
				for i := 1; i < len(trimmed); i++ {
					if quote == '"' && trimmed[i] == '\\' {
						i++
						continue
					}
					if trimmed[i] != quote {
						continue
					}
					if quote == '\'' && i+1 < len(trimmed) && trimmed[i+1] == quote {
						i++
						continue
					}
					return start + 1, start + i
				}
			} else if i := strings.Index(trimmed, " #"); i >= 0 {
				end = start + i
			}
			return start, max(start, end)
		}
		if !more {
			break
		}
		at = len(head) - len(rest)
	}
	return -1, -1
}

func (d *sourceSession) targetPanel() {
	relation := "related"
	if d.key.Kind == "activity" {
		relation = "progress"
	}
	verb := ui.NewSignal(relation)
	ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Wrap(true), s.NoShrink(true)).Children(func() {
		for _, op := range []string{"related", "progress", "part", "supports", "requires", "inspired"} {
			planChoice("插入关系 "+op, verbs[op][0], func() bool { return verb.Get() == op }, func() { verb.Set(op) })
		}
	})
	filter := ui.TextInput(d.lookup)
	filter.Placeholder("标题、类型或 ID").Label("查找关联目标").Style(textField())
	d.filter = filter
	filter.Focus()
	filter.OnSubmit(func() {
		ids := d.matchTargets(d.lookup.Peek())
		if len(ids) > 0 {
			d.insertLink(ids[0], verb.Peek())
		}
	})
	d.scroller(func() {
		ui.Dynamic(func() {
			ids := d.matchTargets(d.lookup.Get())
			if len(ids) == 0 {
				fileParagraph("没有匹配的条目", gray)
			}
			for _, id := range ids {
				e := d.base.entry(id)
				ui.ButtonBase().Label("插入关联 " + id).Style(settingsLineStyle()).OnClick(func() { d.insertLink(id, verb.Peek()) }).Children(func() {
					settingsIcon(entryIcon(*e), 16, tone(*e))
					settingsLine(e.Title, names[e.Kind]+"  ·  "+id)
				})
			}
		})
	})
}
func (d *sourceSession) matchTargets(query string) []string {
	var ids []string
	for _, e := range d.base.Board.Entries {
		if e.ID != d.key.ID && d.base.Bin[e.ID] == "" && matches(query, e.Title, names[e.Kind], e.ID) {
			ids = append(ids, e.ID)
			if len(ids) == 40 {
				break
			}
		}
	}
	return ids
}

func (d *sourceSession) insertLink(id, rel string) {
	if d.composing() {
		return
	}
	src := d.doc.st.Buffer.String()
	start, end, text, err := insertLinkText(src, id, rel)
	d.panel.Set("")
	if err != nil {
		d.message.Set(err.Error())
		return
	}
	d.selectBytes(start, end)
	d.doc.st.Insert(text)
}

// Insert at the sequence boundary, preserving comments and existing text.
// A flow sequence remains flow-style. A block sequence keeps its indentation.
func insertLinkText(src, id, rel string) (int, int, string, error) {
	fail := func(err error) (int, int, string, error) { return 0, 0, "", err }
	if _, ok := verbs[rel]; !ok {
		return fail(fmt.Errorf("未知关联 %s", rel))
	}
	d, err := parseEntityFile(src, nil)
	if err != nil {
		return fail(err)
	}
	m, ok := d.meta.(*entityEntryMeta)
	if !ok {
		return fail(fmt.Errorf("此类文件不能插入关联"))
	}
	if slices.ContainsFunc(m.Links, func(l entityFileLink) bool { return l.To == id && l.Rel == rel }) {
		return fail(fmt.Errorf("已经存在这条关联"))
	}
	if m.ID == id {
		return fail(fmt.Errorf("不能关联自己"))
	}
	head, _, _ := fileParts(src)
	boundary := strings.LastIndex(fileHeadOnly(src), "\n---") + 1
	quoted := strconv.Quote(id)
	block := "- to: " + quoted + "\n  rel: " + rel + "\n"
	if !d.has("links") {
		return boundary, boundary, "links:\n  " + strings.ReplaceAll(strings.TrimSuffix(block, "\n"), "\n", "\n  ") + "\n", nil
	}
	var node yaml.Node
	if err = yaml.Unmarshal([]byte(head), &node); err != nil {
		return fail(err)
	}
	pairs := node.Content[0].Content
	pos := func(line int) int {
		start := strings.IndexByte(src, '\n') + 1
		for i := 1; i < line; i++ {
			_, rest, _ := strings.Cut(src[start:], "\n")
			start = len(src) - len(rest)
		}
		return start
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i].Value != "links" {
			continue
		}
		value := pairs[i+1]
		if value.Kind == yaml.SequenceNode && value.Style&yaml.FlowStyle == 0 {
			offset := pos(value.Line)
			indent := strings.Repeat(" ", max(0, value.Column-1))
			return offset, offset, indent + strings.ReplaceAll(strings.TrimSuffix(block, "\n"), "\n", "\n"+indent) + "\n", nil
		}
		if value.Kind == yaml.SequenceNode {
			p := pos(value.Line)
			line, _, _ := strings.Cut(src[p:], "\n")
			at := strings.IndexByte(line, '[')
			if at < 0 {
				break
			}
			sep := ""
			if len(value.Content) > 0 {
				sep = ", "
			}
			return p + at + 1, p + at + 1, "{to: " + quoted + ", rel: " + rel + "}" + sep, nil
		}
	}
	return fail(fmt.Errorf("请先将 links 设为列表，例如 links: []"))
}
