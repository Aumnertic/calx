package main

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// A draft lives for the duration of the writing session. A column is only a
// view of it. In particular, collapsing two columns or following a link must
// never copy a stale entry back into the draft.
type sheetDraft struct {
	id                          string
	title, text                 *ui.Signal[string]
	originalTitle, originalText string
	start, end                  int // rune offsets, also while this sheet isn't mounted
	editor                      *sheetEditor
	heading                     *ui.TextAreaElement
	page                        *writingPage
	titleStart, titleEnd        int
	inTitle                     bool
	reading                     bool
	scroll                      *ui.ScrollState
	preview                     *ui.Element
}

func (d *sheetDraft) dirty() bool {
	return d.title.Peek() != d.originalTitle || d.text.Peek() != d.originalText
}

func (d *sheetDraft) composing() bool {
	return d.editor != nil && d.editor.Composing() || d.heading != nil && d.heading.Composing()
}

func (d *sheetDraft) rememberCursor() {
	if d.heading != nil {
		d.titleStart, d.titleEnd = d.heading.TextSelection()
	}
	if d.editor != nil {
		d.start, d.end = d.editor.TextSelection()
	}
}

// active is the left column, peer the right, focused the command target.
// Neither the entry order nor the next search result depends on column order.
type writingRoom struct {
	finder            *writingFinder
	docs              []*sheetDraft
	active            int
	peer, focused     *sheetDraft
	split, quiet      bool
	tab               *ui.Signal[int]
	current           *ui.Signal[*sheetDraft]
	find, message     *ui.Signal[string]
	search            *ui.TextInputElement
	searching, failed *ui.Signal[bool]
	match             *ui.Signal[int]
	panel             *ui.Signal[string]
	closing           *sheetDraft
}

func (a *state) openDesk(ids []string) {
	if a.modal.Peek() == "desk" && a.writer != nil {
		for _, id := range ids {
			if i := a.attachDraft(id); i >= 0 {
				a.writer.switchTo(i)
			}
		}
		return
	}
	a.stopInput()
	if len(ids) == 0 && a.field.entry(a.subject()) != nil {
		ids = []string{a.subject()}
	}
	if len(ids) == 0 && a.v.Page == "collection" && len(a.blocksCache) > 0 {
		ids = a.blocksCache[0].IDs
	}
	if len(ids) == 0 {
		ids = a.field.Tray
	}
	if len(ids) == 0 && a.v.Selected != "" {
		ids = []string{a.v.Selected}
	}
	if len(ids) == 0 {
		ids = a.field.Recent
	}
	w := &writingRoom{
		tab: ui.NewSignal(0), current: ui.NewSignal[*sheetDraft](nil),
		find: ui.NewSignal(""), message: ui.NewSignal(""),
		searching: ui.NewSignal(false), failed: ui.NewSignal(false), match: ui.NewSignal(0), panel: ui.NewSignal(""),
	}
	a.writer = w
	for _, id := range ids {
		a.attachDraft(id)
	}
	if len(w.docs) == 0 {
		for _, item := range a.blocksCache {
			if item.Special != "matches" && len(item.IDs) > 0 && a.attachDraft(item.IDs[0]) >= 0 {
				break
			}
		}
	}
	if len(w.docs) == 0 {
		a.writeNew("idea")
		return
	}
	if len(w.docs) > 1 {
		w.split, w.peer = true, w.docs[1]
	}
	w.selectDraft(w.docs[0])
	a.open("desk")
}

func (a *state) attachDraft(id string) int {
	w := a.writer
	e := a.field.entry(id)
	if e == nil || a.field.Bin[id] != "" {
		return -1
	}
	for i, d := range w.docs {
		if d.id == id {
			return i
		}
	}
	w.docs = append(w.docs, &sheetDraft{
		id: id, title: ui.NewSignal(e.Title), text: ui.NewSignal(e.Note),
		originalTitle: e.Title, originalText: e.Note, scroll: ui.NewScrollState(),
	})
	return len(w.docs) - 1
}

func (w *writingRoom) selectDraft(d *sheetDraft) {
	w.focused = d
	w.current.Set(d)
}

func (w *writingRoom) refresh() { w.tab.Set(w.tab.Peek() + 1) }

func (w *writingRoom) focusBody() {
	if d := w.focused; d != nil {
		if d.reading && d.preview != nil {
			d.preview.Focus()
		} else if d.editor != nil {
			d.editor.Focus()
		}
	}
}

func (w *writingRoom) switchTo(i int) {
	if i < 0 || i >= len(w.docs) {
		return
	}
	d := w.docs[i]
	if !w.split || w.peer == nil {
		w.active = i
	} else if d != w.docs[w.active] && d != w.peer {
		// A new document replaces the focused side only. The other side
		// stays put, with its native undo stack and scroll position intact.
		if w.focused == w.peer {
			w.peer = d
		} else {
			w.active = i
		}
	}
	w.selectDraft(d)
	w.refresh()
	w.focusBody()
}

func (w *writingRoom) cycle(step int) {
	i := slices.Index(w.docs, w.focused)
	w.switchTo((i + step + len(w.docs)) % len(w.docs))
}

func (a *state) openBeside(id string) {
	w := a.writer
	i := a.attachDraft(id)
	if i < 0 || w.focused == w.docs[i] {
		return
	}
	// A lookup from the right column replaces the left one. The source
	// column stays mounted, so it retains its native undo history.
	if w.split && w.peer == w.focused {
		w.active = i
	} else {
		w.active = slices.Index(w.docs, w.focused)
		w.peer = w.docs[i]
	}
	w.split, w.quiet = true, false
	w.selectDraft(w.docs[i])
	w.refresh()
	w.focusBody()
}

func (a *state) writerSplit() {
	w := a.writer
	if w.split {
		w.split = false
		if w.focused == w.peer {
			w.peer = w.docs[w.active]
		}
		w.active = slices.Index(w.docs, w.focused)
		w.refresh()
		return
	}
	if len(w.docs) == 1 {
		w.panel.Set("side")
		return
	}
	if w.peer == nil || w.peer == w.focused {
		w.peer = w.docs[(w.active+1)%len(w.docs)]
	}
	w.split, w.quiet = true, false
	w.refresh()
}

func (w *writingRoom) toggleQuiet() {
	w.quiet = !w.quiet
	w.refresh()
	w.focusBody()
}

func (w *writingRoom) toggleReading(d *sheetDraft) {
	if d.composing() || w.focused.composing() {
		return
	}
	d.rememberCursor()
	d.reading = !d.reading
	w.selectDraft(d)
	w.refresh()
}

func (a *state) writerEscape() bool {
	w := a.writer
	if a.modal.Peek() != "desk" || w == nil {
		return false
	}
	switch {
	case w.panel.Peek() != "":
		w.closePanel()
	case w.searching.Peek():
		w.endFind()
	case w.quiet:
		w.toggleQuiet()
	default:
		return false
	}
	return true
}

func (w *writingRoom) closePanel() {
	w.closing = nil
	w.panel.Set("")
	w.focusBody()
}

func (a *state) deskChanged() {
	w := a.writer
	a.dirty = slices.ContainsFunc(w.docs, (*sheetDraft).dirty)
	w.message.Set("")
	w.match.Set(0)
}

func (a *state) closeDraft(d *sheetDraft) {
	if d.composing() {
		return
	}
	if d.dirty() {
		a.writer.closing = d
		a.writer.panel.Set("close")
		return
	}
	a.removeDraft(d)
}

// Called only for a clean draft or after the user explicitly opted out of
// saving this one. Keep every other edit, even when it is currently hidden.
func (a *state) removeDraft(d *sheetDraft) {
	w := a.writer
	i := slices.Index(w.docs, d)
	if i < 0 {
		return
	}
	left := w.docs[w.active]
	w.docs = slices.Delete(w.docs, i, i+1)
	a.deskChanged()
	if len(w.docs) == 0 {
		a.dismiss()
		return
	}
	if w.peer == d {
		w.peer = nil
	}
	if left == d {
		left = w.docs[min(i, len(w.docs)-1)]
		if w.peer == left {
			w.peer = nil
		}
	}
	w.active = slices.Index(w.docs, left)
	if w.split && w.peer == nil && len(w.docs) > 1 {
		w.peer = w.docs[(w.active+1)%len(w.docs)]
	}
	w.split = w.split && w.peer != nil
	if w.focused == d {
		w.selectDraft(left)
	}
	w.closePanel()
	w.refresh()
}

// Publish the whole room once. The live model, undo history and draft
// baselines are left untouched if a concurrent writer changed the archive.
func (a *state) saveDesk(close bool) bool {
	w := a.writer
	if w == nil || len(w.docs) == 0 {
		return false
	}
	next := a.field.clone()
	next.Recent = make([]string, 0, len(w.docs))
	for i, d := range w.docs {
		if d.composing() {
			w.message.Set("请先确认输入法中的文字")
			return false
		}
		if strings.TrimSpace(d.title.Peek()) == "" {
			d.reading = false
			w.switchTo(i)
			if d.heading != nil {
				d.heading.Focus()
			}
			w.message.Set("标题不能为空")
			return false
		}
		e := next.entry(d.id)
		if e == nil || next.Bin[d.id] != "" || e.Title != d.originalTitle || e.Note != d.originalText {
			w.failed.Set(true)
			w.message.Set("记录已经变化，请先复制草稿")
			return false
		}
		// Avoid normalizing unedited fields, including the original mix of
		// CRLF, LF, indentation and trailing lines in an imported note.
		if d.title.Peek() != d.originalTitle {
			e.Title = strings.TrimSpace(d.title.Peek())
		}
		if d.text.Peek() != d.originalText {
			e.Note = d.text.Peek()
		}
		next.Recent = append(next.Recent, d.id)
	}
	if err := a.publishEdit(next); err != nil {
		w.failed.Set(true)
		w.message.Set(err.Error())
		return false
	}
	for _, d := range w.docs {
		d.originalTitle, d.originalText = a.field.entry(d.id).Title, d.text.Peek()
		d.title.Set(d.originalTitle)
	}
	a.dirty = false
	a.finishLocalDraft()
	w.refresh()
	w.failed.Set(false)
	w.message.Set("已保存  " + time.Now().Format("15:04"))
	if close {
		a.dismiss()
	}
	return true
}

func (w *writingRoom) dirtyCount() int {
	w.tab.Get()
	n := 0
	for _, d := range w.docs {
		if d.title.Get() != d.originalTitle || d.text.Get() != d.originalText {
			n++
		}
	}
	return n
}

// Only on an explicit copy request. Keep the clipboard payload local and
// limited to the drafts being recovered, without unrelated workspace data.
func (w *writingRoom) copyDirtyDrafts() {
	var text strings.Builder
	for _, d := range w.docs {
		if !d.dirty() {
			continue
		}
		if text.Len() > 0 {
			text.WriteString("\n\n---\n\n")
		}
		text.WriteString("# " + d.title.Peek() + "\n\n")
		text.WriteString(d.text.Peek())
	}
	if text.Len() == 0 {
		w.message.Set("没有未保存的改动")
		return
	}
	ui.Current().WriteClipboardThen(text.String(), func(err error) {
		if err != nil {
			w.message.Set("未能复制，请手动选中正文复制")
			return
		}
		w.message.Set("已复制未保存的文稿")
	})
}
