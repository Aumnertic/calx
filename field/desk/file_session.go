package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The buffer is the only editable representation on this page. The outline,
// links, diagnostics and calendar preview are derived from it. A new document
// gets an identity before the first keystroke, but publication waits for Save.
type sourceSession struct {
	article                *textSession
	slot                   string
	layoutChanged          bool
	restoreEnd             int
	a                      *state
	key                    entityFileKey
	base                   Field
	original, modelVersion string
	doc                    *textBuffer
	parent                 *textSession
	createIn               string
	created                bool
	fromBrowser            bool
	panel                  *ui.Signal[string]
	message                *ui.Signal[string]
	external, externalBase string
	externalMode           *ui.Signal[string]
	missing                bool
	status                 *ui.Signal[*sourceCheck]
	busy                   *ui.Signal[bool]
	lookup                 *ui.Signal[string]
	filter                 *ui.TextInputElement

	cancel func()
}
type sourceCheck struct {
	value     string
	candidate *Field
	err       error
	line      int
}

func (d *sourceSession) text() string { return d.doc.value() }
func (d *sourceSession) dirty() bool  { return d.created || d.layoutChanged || d.text() != d.original }
func (d *sourceSession) composing() bool {
	return d.doc.st.Composing() || d.filter != nil && d.filter.Composing()
}

func (a *state) openRecordedFile(id string) {
	e := a.field.entry(id)
	if e == nil || a.field.Bin[id] != "" {
		return
	}
	a.openWorkspaceFile(entityFileKey{e.Kind, id})
}
func (a *state) openWorkspaceFile(k entityFileKey) {
	if fileIsEntry(k) && a.field.Bin[k.ID] != "" {
		a.flash("条目已移到回收站")
		return
	}
	src, err := workspaceFileText(&a.field, k)
	if err != nil {
		a.flash(err.Error())
		return
	}
	a.beginFileEditor(k, a.field, src, src, false, nil)
}
func (a *state) startFileSeed(kind string) (entityFileKey, Field, error) {
	f := a.field.clone()
	key := entityFileKey{Kind: kind}
	switch kind {
	case "collection":
		key.ID = fmt.Sprintf("c%d", time.Now().UnixNano())
		f.Collections = append(f.Collections, Collection{ID: key.ID, Icon: "folders", Tone: "iris", Projection: "简洁", Sort: "默认顺序", Query: Query{Kind: "manual"}})
		f.setCard("field", key.ID, true)
	case "journal":
		key.ID = a.period().key()
		if _, ok := f.Board.Periods[key.ID]; !ok {
			f.Board.Periods[key.ID] = Journal{}
		}
	default:
		if !fileIsEntry(key) {
			return key, Field{}, errNoWorkspaceFile
		}
		key.ID = fmt.Sprintf("e%d", time.Now().UnixNano())
		e := Entry{ID: key.ID, Kind: kind, At: a.today.Format("2006-01-02T15:04")}
		if kind == "track" {
			e.Group = "study"
		}
		if tpl, err := parseEntryTemplate(kind, f.templateFor(kind)); err == nil {
			e.Note = entityStarter(e, tpl.scaffold, a.today)
		}
		f.Board.Entries = append(f.Board.Entries, e)
	}
	return key, f, nil
}
func (a *state) createWorkspaceFile(kind string) {
	k, base, err := a.startFileSeed(kind)
	if err != nil {
		a.flash(err.Error())
		return
	}
	if kind == "journal" {
		if _, ok := a.field.Board.Periods[k.ID]; ok {
			a.openWorkspaceFile(k)
			return
		}
	}
	text, err := workspaceFileText(&base, k)
	if err != nil {
		a.flash(err.Error())
		return
	}
	a.beginFileEditor(k, base, text, text, true, nil)
}

// Move from the rich body or a user-defined template without an intermediate
// commit. The editor can still return to the original unsaved writing session.
func (a *state) fileFromText(ts *textSession) {
	if ts == nil || ts.definitions || ts.composing() {
		return
	}
	if ts.fileOrigin != nil {
		ts.fileOrigin.finishWriting(false)
		return
	}
	if c := ts.composer(); c != nil && !c.check() {
		return
	}
	var e Entry
	if ts.writing() {
		ts.prose.rememberCursor()
		e = ts.prose.value()
	} else {
		var err error
		e, err = ts.read()
		if err != nil {
			ts.message.Set(err.Error())
			return
		}
	}
	base := a.field.clone()
	original := ""
	if ts.creating {
		e.ID = fmt.Sprintf("e%d", time.Now().UnixNano())
		if e.At == "" {
			e.At = a.today.Format("2006-01-02T15:04")
		}
		base.Board.Entries = append(base.Board.Entries, e)
		if a.linkedActivity != "" && e.Kind == "activity" {
			base.link(e.ID, a.linkedActivity, "progress")
		}
		if !a.attachProseLinks(&base, e.ID) {
			return
		}
	} else {
		current := base.entry(e.ID)
		if current == nil || *current != ts.base || base.Bin[e.ID] != "" {
			ts.message.Set("原文已变化，请先复制草稿")
			return
		}
		original, _ = workspaceFileText(&base, entityFileKey{e.Kind, e.ID})
		*current = e
	}
	k := entityFileKey{e.Kind, e.ID}
	text, err := workspaceFileText(&base, k)
	if err != nil {
		ts.message.Set(err.Error())
		return
	}
	d := a.beginFileEditor(k, base, text, original, ts.creating, ts)
	d.createIn = a.work.createIn
}
func (a *state) beginFileEditor(k entityFileKey, base Field, src, original string, created bool, parent *textSession) *sourceSession {
	d := &sourceSession{a: a, key: k, base: base, original: original, modelVersion: syncFingerprint(a.field), created: created,
		parent: parent, fromBrowser: a.modal.Peek() == "files", message: ui.NewSignal(""), panel: ui.NewSignal(""),
		lookup:       ui.NewSignal(""),
		externalMode: ui.NewSignal(""), status: ui.NewSignal[*sourceCheck](nil), busy: ui.NewSignal(false)}
	a.sourceFile = d
	d.doc = a.textBuffer("", src, -1)
	d.doc.st.Label = "文件源码"
	d.configureSyntax()
	inherited := d.doc.st.OnInput
	d.doc.st.OnInput = func(ev editor.InputEvent) bool {
		if ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyEscape && ev.Mods == 0 && !d.composing() {
			d.back()
			return true
		}
		if ev.Kind == editor.InputKeyDown && ev.Mods&(ui.Super|ui.Ctrl) != 0 {
			switch ev.Key {
			case ui.KeyS:
				d.save()
				return true
			case ui.KeyEnter:
				if !d.composing() {
					d.togglePanel("preview")
				}
				return true
			case ui.KeyJ:
				if !d.composing() {
					d.togglePanel("fields")
				}
				return true
			}
		}
		return inherited(ev)
	}
	if parent != nil {
		a.textEdit = nil
		a.modal.Set("file")
	} else {
		a.open("file")
	}
	a.dirty = d.dirty()
	if a.persist && !created {
		if raw, err := readEntityMirror(k); err == nil {
			d.externalBase = raw
			if raw != original {
				d.external = raw
				d.externalMode.Set("available")
			}
		} else if errors.Is(err, os.ErrNotExist) && slices.Contains(a.mirrorReport.Conflicts, k) {
			d.missing = true
			d.externalMode.Set("missing")
		}
	}
	return d
}
func (d *sourceSession) togglePanel(tag string) {
	if d.composing() {
		return
	}
	if d.panel.Peek() == tag {
		tag = ""
	}
	d.panel.Set(tag)
	d.lookup.Set("")
	d.filter = nil
	if tag == "" {
		d.focusSource()
	}
}
func (d *sourceSession) validate() *sourceCheck {
	text := d.text()
	if prior := d.status.Peek(); prior != nil && prior.value == text {
		return prior
	}
	result := &sourceCheck{value: text}
	out, err := stageWorkspaceFile(&d.base, d.key, text)
	if err == nil && d.created && d.createIn != "" {
		c := out.collection(d.createIn)
		e := out.entry(d.key.ID)
		if c == nil || e == nil {
			err = errors.New("来源集合或条目已经移除")
		} else if !out.accepts(c.Query, *e, d.a.v.Week, d.a.today) {
			c.Query.Exclude = slices.DeleteFunc(c.Query.Exclude, func(id string) bool { return id == e.ID })
			if !slices.Contains(c.Query.Include, e.ID) {
				c.Query.Include = append(c.Query.Include, e.ID)
			}
		}
	}
	if err != nil {
		result.err = err
		result.line = fileLine(err)
	} else {
		result.candidate = &out
	}
	if d.doc.mounted.Valid() {
		d.markProblem(result)
	}
	d.status.Set(result)
	return result
}
func (d *sourceSession) stopCheck() {
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	d.busy.Set(false)
}
func (d *sourceSession) changed() {
	d.stopCheck()
	d.busy.Set(true)
	d.a.dirty = d.dirty()
	d.message.Set("")
	d.cancel = ui.Current().After(135*time.Millisecond, func() {
		d.cancel = nil
		if d.a.sourceFile != d {
			return
		}
		d.validate()
		d.busy.Set(false)
	})
}
func (d *sourceSession) save() {
	a := d.a
	if d.composing() || a.modal.Peek() != "file" || a.sourceFile != d {
		return
	}
	d.stopCheck()
	d.message.Set("")
	result := d.validate()
	if result.err != nil {
		if result.line > 0 {
			d.jumpLine(result.line)
		}
		return
	}
	if syncFingerprint(a.field) != d.modelVersion {
		d.message.Set("工作区已经变化，请复制草稿后重新打开文件")
		return
	}
	if d.externalMode.Peek() == "dropped" {
		d.message.Set("请先决定是否读入拖来的文件")
		return
	}
	if d.externalMode.Peek() == "available" || d.externalMode.Peek() == "missing" {
		d.message.Set("本机文件也有变化。请先对照两个版本。")
		return
	}
	if a.persist && d.externalBase != "" {
		live, err := readEntityMirror(d.key)
		if err != nil || live != d.externalBase {
			d.message.Set("打开后本机文件又有变化。请复制草稿，重新打开并核对。")
			return
		}
	}
	before := syncFingerprint(a.field)
	accept := d.externalMode.Peek() == "accepted" && a.persist
	a.mirrorRun.hold = accept
	err := a.publishEditAs(*result.candidate, "编辑文件")
	a.mirrorRun.hold = false
	if err != nil {
		d.message.Set(err.Error())
		return
	}
	if accept {
		rendered, _ := workspaceFileText(&a.field, d.key)
		a.queueFileMirror(&a.field, []mirrorChoice{{key: d.key, missing: d.missing, original: d.externalBase, rendered: rendered}})
	}
	a.work.createIn = ""
	a.linkedActivity = ""
	returnToFiles := d.fromBrowser
	a.dismiss()
	if a.modal.Peek() == "" {
		if returnToFiles {
			a.openFileBrowser()
		} else if d.created && d.key.Kind == "collection" {
			a.visit("collection", d.key.ID)
		} else if fileIsEntry(d.key) && (d.created || d.parent != nil && !d.parent.writing()) {
			a.preview(d.key.ID)
		}
	}
	if !a.mirrorRun.pending && (a.mirrorError != "" || slices.Contains(a.mirrorReport.Conflicts, d.key)) {
		a.flash("工作区已保存，本机文件需核对 · 工作区文件")
	} else if before != syncFingerprint(a.field) {
		a.flash("文件已保存")
	}
}

func (d *sourceSession) back() {
	if d.composing() {
		return
	}
	a := d.a
	if d.panel.Peek() != "" {
		d.togglePanel("")
		return
	}
	a.dirty = d.dirty()
	if d.parent != nil && d.text() == d.doc.original {
		a.textEdit = d.parent
		a.dirty = d.parent.dirty()
		a.sourceFile = nil
		a.modal.Set("textEntry")
		return
	}
	if !a.dirty && d.fromBrowser {
		a.dismiss()
		a.openFileBrowser()
		return
	}
	a.cancelModal()
}
func (d *sourceSession) focusSource() {
	if !d.doc.mounted.Valid() {
		return
	}
	d.doc.mounted.Focus()
	if d.panel.Peek() == "" {
		d.a.appearance.ctx.Post(func() {
			if d.doc.mounted.Valid() && d.a.modal.Peek() == "file" && d.a.sourceFile == d && d.panel.Peek() == "" {
				d.doc.mounted.Focus()
			}
		})
	}
}
func (d *sourceSession) selectBytes(lo, hi int) {
	n := d.doc.st.Buffer.Len()
	d.doc.st.Select(max(0, min(n, lo)), max(0, min(n, hi)))
	d.focusSource()
}
func (d *sourceSession) jumpLine(line int) {
	d.selectBytes(sourceLineBounds(d.doc.st.Buffer.String(), line))
}
func (d *sourceSession) copy() {
	if d.composing() {
		return
	}
	text := d.text()
	ui.Current().WriteClipboardThen(text, func(err error) {
		if err != nil {
			d.message.Set("写入剪贴板失败，请选中源码手动复制")
			return
		}
		d.message.Set("已复制完整文件")
	})
}
func (d *sourceSession) download() {
	if d.composing() {
		return
	}
	msg, err := saveDocument(entityFileName(d.key), "text/markdown;charset=utf-8", []byte(d.text()))
	if err != nil {
		msg = err.Error()
	}
	d.message.Set(msg)
}
func (d *sourceSession) replace(src string) {
	if d.composing() {
		return
	}
	d.selectBytes(0, d.doc.st.Buffer.Len())
	d.doc.st.Insert(src)
}
func (d *sourceSession) chooseVersion(external bool) {
	if d.composing() {
		return
	}
	if external && d.external != "" {
		d.replace(d.external)
	}
	d.externalMode.Set("accepted")
	d.message.Set(cmp.Or(map[bool]string{true: "已读入文件，保存后更新工作区"}[external], "已选择当前草稿，保存时更新本机文件"))
}
