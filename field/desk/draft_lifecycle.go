package main

import "bytes"

// A successful write alone is not a promise that every open page is
// covered. The close dialog can offer recovery only for supported modes
// whose files still match the last successful checkpoint.
func (a *state) checkpointForClose() bool {
	if err := a.flushLocalDrafts(); err != nil {
		return false
	}
	b := &a.draftBox
	if !a.persist || b.enabled == nil || !b.enabled.Peek() {
		return false
	}
	mode := a.localDraftMode()
	if draftSlotName(mode) == "" {
		return false
	}
	found := false
	for _, slot := range []string{draftSlotName(mode), "entity"} {
		if slot != draftSlotName(mode) && (mode != "templates" || a.textEdit == nil || a.textEdit.parent == nil) {
			continue
		}
		record, ok := b.slots[slot]
		if !ok {
			continue
		}
		data, err := draftStorageRead(record.ID)
		if err != nil || !bytes.Equal(data, record.raw) {
			return false
		}
		found = true
	}
	return found
}
