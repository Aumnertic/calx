package main

import (
	"errors"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Read and write through the same working copy. Opening the prose lens
// never mutates the workspace or rewrites a user's YAML formatting.
func (d *sourceSession) writeBody() {
	if d.composing() || !fileIsEntry(d.key) {
		return
	}
	d.stopCheck()
	check := d.validate()
	if check.err != nil {
		d.panel.Set("")
		if check.line > 0 {
			d.jumpLine(check.line)
		}
		return
	}
	e := check.candidate.entry(d.key.ID)
	if e == nil {
		return
	}
	sel := d.doc.st.Selection()
	d.doc.cursor, d.restoreEnd = sel.Anchor, sel.Head
	d.panel.Set("")
	d.filter = nil
	a := d.a
	ts := d.article
	if ts == nil || ts.prose.value().Title != e.Title || ts.prose.value().Note != e.Note {
		ts = newTextSession(e.Kind, false)
		ts.raw.Set(false)
		ts.base = *e
		ts.fileOrigin = d
		a.attachProse(ts, *e, a.field.templateFor(e.Kind))
		d.article = ts
	} else {
		ts.base = *e
		ts.prose.projected = *e
		ts.prose.initial = *e
	}
	ts.wasDirty = d.dirty()
	a.textEdit = ts
	a.dirty = ts.dirty()
	a.modal.Set("textEntry")
}

func (d *sourceSession) proseSource(e Entry) (string, error) {
	raw := d.text()
	head, _ := fileHeader(raw)
	if head == "" {
		return "", errors.New("请检查文件头")
	}
	if d.article != nil && d.article.base.Title == e.Title {
		return head + e.Note, nil
	}
	// A title may use quotes or contain '#', ':' or an emoji. Replace
	// just that scalar, including its quotes. Keep its inline comment.
	start, end := sourceFieldRange(raw, "title")
	if start >= 0 {
		if start > 0 && end < len(raw) && (raw[start-1] == '"' || raw[start-1] == '\'') && raw[end] == raw[start-1] {
			start--
			end++
		}
		if end <= len(head) && !strings.ContainsAny(raw[start:end], "\r\n") && !strings.HasPrefix(raw[start:end], ">") && !strings.HasPrefix(raw[start:end], "|") {
			return head[:start] + strconv.Quote(e.Title) + head[end:] + e.Note, nil
		}
	}
	// Flow maps and folded scalars have no contiguous single-line field.
	header, _, err := fileParts(raw)
	if err != nil {
		return "", err
	}
	var tree yaml.Node
	if err = yaml.Unmarshal([]byte(header), &tree); err != nil {
		return "", err
	}
	fields := tree.Content[0].Content
	for i := 0; i+1 < len(fields); i += 2 {
		if fields[i].Value == "title" {
			v := fields[i+1]
			v.SetString(e.Title)
			v.Style = yaml.DoubleQuotedStyle
			updated, err := yaml.Marshal(&tree)
			if err != nil {
				return "", err
			}
			return "---\n" + string(updated) + "---\n" + e.Note, nil
		}
	}
	return "", errors.New("找不到 title 字段")
}
func (d *sourceSession) finishWriting(save bool) {
	a := d.a
	ts := a.textEdit
	if ts == nil || ts != d.article || ts.composing() {
		return
	}
	ts.prose.rememberCursor()
	raw, err := d.proseSource(ts.prose.value())
	if err != nil {
		ts.message.Set(err.Error())
		return
	}
	if raw != d.text() {
		d.doc.st.Select(0, d.doc.st.Buffer.Len())
		d.doc.st.Insert(raw)
		d.doc.cursor = d.doc.st.Buffer.Len()
		d.restoreEnd = d.doc.cursor
	}
	a.textEdit = nil
	a.dirty = d.dirty()
	a.modal.Set("file")
	if save {
		d.save()
	}
}

func (j *journalSession) asFile() {
	if j.composing() {
		return
	}
	a := j.a
	key := entityFileKey{Kind: "journal", ID: j.span.key()}
	before, err := workspaceFileText(&a.field, key)
	creating := err != nil
	base := a.field.clone()
	base.Board.Periods[key.ID] = Journal{Outlook: a.input.Peek(), Reflection: a.body.Peek()}
	value, err := workspaceFileText(&base, key)
	if err != nil {
		j.status.Set(err.Error())
		return
	}
	d := a.beginFileEditor(key, base, value, before, creating, nil)
	d.slot = "week"
}
func (c *collectionCanvas) asFile() {
	a := c.a
	if c.title != nil && c.title.Composing() || c.criteria != nil && c.criteria.Composing() || c.search != nil && c.search.Composing() {
		return
	}
	v := c.snapshot()
	var k entityFileKey
	var base Field
	var before string
	var err error
	if a.edited == "" {
		k, base, err = a.startFileSeed("collection")
		v.row.ID = k.ID
	} else {
		k = entityFileKey{Kind: "collection", ID: a.edited}
		before, err = workspaceFileText(&a.field, k)
		base = a.field.clone()
	}
	if err != nil || base.collection(k.ID) == nil {
		a.formError.Set("集合已变化，无法打开文件")
		return
	}
	current := base.collection(k.ID)
	if v.row.Icon == "" || current.Query.Kind != v.row.Query.Kind {
		v.row.Icon = kindIcons[v.row.Query.Kind]
		v.row.Tone = kindTones[v.row.Query.Kind]
	}
	*current = v.row
	base.setCard("field", k.ID, v.home)
	base.setCard("week", k.ID, v.week)
	value, err := workspaceFileText(&base, k)
	if err != nil {
		a.formError.Set(err.Error())
		return
	}
	d := a.beginFileEditor(k, base, value, before, a.edited == "", nil)
	d.slot = "collection"
	d.layoutChanged = v.week != (a.field.card("week", k.ID) != nil) || v.home != (a.field.card("field", k.ID) != nil)
	a.dirty = d.dirty()
}
