package main

import (
	"errors"
	"reflect"
	"time"

	"github.com/egoist/mygo/ui"
)

const draftQuietTime = 540 * time.Millisecond

type draftBoxState struct {
	enabled    *ui.Signal[bool]
	warning    *ui.Signal[string]
	epoch      string
	cancel     func()
	slots      map[string]storedDraft
	rows       []storedDraft
	unreadable int
	revision   *ui.Signal[int]
	selected   *ui.Signal[string]
	filter     *ui.Signal[string]
	discarded  *ui.Signal[bool]
	confirm    *ui.Signal[string]
	status     *ui.Signal[string]
	source     *ui.Signal[bool]
}

func (a *state) initDraftBox() {
	b := &a.draftBox
	var preference draftPreference
	var warning string
	if a.persist {
		var err error
		preference, err = localDraftPreference()
		if err != nil {
			warning = err.Error()
		}
	}
	b.epoch = preference.Epoch
	b.enabled = ui.NewSignal(preference.Enabled)
	b.warning = ui.NewSignal(warning)
	b.slots = map[string]storedDraft{}
	b.revision = ui.NewSignal(0)
	b.selected = ui.NewSignal("")
	b.filter = ui.NewSignal("")
	b.discarded = ui.NewSignal(false)
	b.confirm = ui.NewSignal("")
	b.status = ui.NewSignal("")
	b.source = ui.NewSignal(false)
	// Track edited values rather than OnChange so native undo, modal
	// handoffs, hidden desk columns and source edits all participate.
	ui.WatchFunc(func() string {
		if !b.enabled.Get() {
			return ""
		}
		mode := a.modal.Get()
		if mode == "discard" {
			mode = a.editing
		}
		switch mode {
		case "file":
			if d := a.sourceFile; d != nil {
				d.doc.st.Version()
			}
		case "outline":
			if o := a.outline; o != nil {
				o.text.Get()
				o.revision.Get()
				o.page.Get()
				if o.recovery != nil {
					o.recovery.accepted.Get()
				}
			}
		case "collection":
			if c := a.collectionEdit; c != nil {
				a.input.Get()
				a.body.Get()
				a.revision.Get()
				c.section.Get()
				c.expression.Get()
			}
		case "schedule":
			if m := a.agenda; m != nil && m.editor != nil {
				m.editor.read()
			}
		case "review":
			if a.review != nil {
				a.review.drafts[0].text.Get()
				a.review.drafts[1].text.Get()
				a.review.trayRevision.Get()
				a.review.stage.Get()
			}
		case "week", "periodReview":
			a.input.Get()
			a.body.Get()
		case "edit", "capture":
			if mode == "capture" && a.capture != nil {
				a.capture.key.Get()
			}
			a.input.Get()
			a.body.Get()
			a.when.Get()
			a.next.Get()
			a.progress.Get()
			a.group.Get()
			a.kind.Get()
			if r := &a.reminder; r.due != nil {
				r.due.Get()
				r.review.Get()
				r.interval.Get()
			}
		case "templates", "textEntry":
			for ts := a.textEdit; ts != nil; ts = ts.parent {
				ts.kind.Get()
				ts.raw.Get()
				if c := ts.composer(); c != nil {
					c.observe()
				}
				if l := ts.library; l != nil {
					l.revision.Get()
					for _, group := range l.groups {
						for _, v := range group {
							v.doc.st.Version()
						}
					}
				} else if p := ts.prose; p != nil && !p.template.Get() {
					p.sheet.title.Get()
					p.sheet.text.Get()
					p.reading.Get()
				} else {
					for _, doc := range ts.drafts {
						doc.st.Version()
					}
				}
			}
		case "desk":
			if w := a.writer; w != nil {
				w.tab.Get()
				w.current.Get()
				for _, d := range w.docs {
					d.title.Get()
					d.text.Get()
				}
			}
		default:
			return ""
		}
		return mode
	}, func(mode, previous string) {
		b.stop()
		if mode != "" {
			b.cancel = ui.Current().After(draftQuietTime, func() {
				b.cancel = nil
				if err := a.flushLocalDrafts(); err != nil {
					a.flash("草稿未保存，请复制文稿。" + err.Error())
				}
			})
		}
	}, nil)
	ui.OnCleanup(b.stop)
}

func (b *draftBoxState) stop() {
	if b.cancel != nil {
		b.cancel()
		b.cancel = nil
	}
}

func (a *state) setDraftBoxEnabled(on bool) error {
	b := &a.draftBox
	if !a.persist {
		return errors.New("当前工作区未启用本地存储")
	}
	p, err := setLocalDraftPreference(on)
	if err != nil {
		b.warning.Set(err.Error())
		return err
	}
	b.stop()
	clear(b.slots)
	b.epoch = p.Epoch
	b.enabled.Set(on)
	b.warning.Set("")
	return nil
}

func (b *draftBoxState) report(err error) error {
	if err != nil {
		b.warning.Set(err.Error())
		if errors.Is(err, errDraftDisabled) {
			b.enabled.Set(false)
			b.stop()
			clear(b.slots)
		}
	}
	return err
}

func (b *draftBoxState) checkpoint(slot string, d draftContent, dirty bool) error {
	old, exists := b.slots[slot]
	if !dirty {
		return b.retire(slot, false)
	}
	if exists && reflect.DeepEqual(old.Draft, d) {
		return nil
	}
	record := localDraft{ID: old.ID, Version: localDraftVersion, Updated: time.Now().UTC(), Draft: d}
	if !exists {
		record.ID = draftUniqueID()
	}
	saved, err := storeLocalDraft(record, old.raw, b.epoch)
	if errors.Is(err, errDraftChanged) {
		// This key was moved to trash, restored or removed by another
		// window. Continue in a new file and never undo its decision.
		record.ID = draftUniqueID()
		saved, err = storeLocalDraft(record, nil, b.epoch)
	}
	if err != nil {
		return b.report(err)
	}
	b.slots[slot] = saved
	b.warning.Set("")
	return nil
}

func (b *draftBoxState) retire(slot string, discard bool) error {
	old, ok := b.slots[slot]
	if !ok {
		return nil
	}
	var err error
	if discard {
		record := old.localDraft
		record.Trashed = true
		record.Updated = time.Now().UTC()
		_, err = storeLocalDraft(record, old.raw, b.epoch)
	} else {
		err = changeLocalDraft(old.ID, old.raw, nil, b.epoch)
	}
	// A different version belongs to someone else; leave it alone.
	if err != nil && !errors.Is(err, errDraftChanged) {
		return b.report(err)
	}
	delete(b.slots, slot)
	return nil
}

func (a *state) flushLocalDrafts() error {
	b := &a.draftBox
	if !a.persist || b.enabled == nil || !b.enabled.Peek() {
		return nil
	}
	mode := a.localDraftMode()
	slot := a.activeDraftSlot(mode)
	if slot == "" {
		return nil
	}
	if mode == "templates" && a.textEdit != nil && a.textEdit.parent != nil {
		data, dirty := a.captureText(a.textEdit.parent)
		if err := b.checkpoint("entity", data, dirty); err != nil {
			return err
		}
	}
	data, dirty := a.localDraftContent(mode)
	return b.checkpoint(slot, data, dirty)
}

// Called before dismiss changes the modal. A nested template close owns
// only the template record. The hidden parent remains recoverable.
func (a *state) finishLocalDraft() {
	b := &a.draftBox
	if b.enabled == nil || !b.enabled.Peek() {
		return
	}
	slot := a.activeDraftSlot(a.localDraftMode())
	if slot == "" {
		return
	}
	b.stop()
	discard := a.modal.Peek() == "discard"
	if discard {
		_ = a.flushLocalDrafts()
	}
	if err := b.retire(slot, discard); err != nil {
		// A failed cleanup must not let a later session reuse this key.
		delete(b.slots, slot)
	}
}

func (a *state) refreshDraftBox() {
	b := &a.draftBox
	if !a.persist {
		b.warning.Set("这个工作区未使用设备存储。")
		return
	}
	rows, rejected, err := listLocalDrafts()
	if err != nil {
		b.warning.Set(err.Error())
		return
	}
	b.rows, b.unreadable = rows, rejected
	b.revision.Set(b.revision.Peek() + 1)
}

func (a *state) openDraftBox() {
	if a.hasDraft() {
		a.flash("请先保存或关闭当前编辑。")
		return
	}
	b := &a.draftBox
	b.filter.Set("")
	b.selected.Set("")
	b.discarded.Set(false)
	b.confirm.Set("")
	b.status.Set("")
	b.source.Set(false)
	a.refreshDraftBox()
	a.open("draftBox")
}
