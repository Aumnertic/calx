package main

import (
	"bytes"
	"cmp"
	"crypto/rand"
	hexencoding "encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"time"
)

const localDraftVersion = 1
const draftPreferenceKey = "preference"

var (
	errDraftKey      = errors.New("无效的本地草稿")
	errDraftChanged  = errors.New("草稿已在其他窗口变化，请刷新后重试")
	errDraftDisabled = errors.New("本机草稿箱已关闭")
)

// A new random record is allocated for each editing session, even when
// two windows reopen the same archived source. There is no mutable global
// list of drafts that one window could replace under another.
func draftUniqueID() string {
	var id [16]byte
	rand.Read(id[:])
	return hexencoding.EncodeToString(id[:])
}
func draftValidID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func draftStorageKey(key string) bool { return key == draftPreferenceKey || draftValidID(key) }

// Draft and version files share local atomic I/O, not record keys,
// settings, retention policy or data.
type localRecordStore struct{ folder, prefix string }

var draftFiles = localRecordStore{"drafts", "aumn.cal.drafts.v1."}
var versionFiles = localRecordStore{"versions", "aumn.cal.versions.v1."}

func draftStorageRead(key string) ([]byte, error)     { return draftFiles.read(key) }
func draftStorageWrite(key string, data []byte) error { return draftFiles.write(key, data) }
func draftStorageIDs() ([]string, error)              { return draftFiles.ids() }

type draftPreference struct {
	Enabled bool   `json:"enabled"`
	Epoch   string `json:"epoch"`
}

func localDraftPreference() (draftPreference, error) {
	var p draftPreference
	raw, err := draftStorageRead(draftPreferenceKey)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(raw, &p); err != nil || !draftValidID(p.Epoch) {
		return draftPreference{}, errors.New("设备草稿设置损坏，自动保存已暂停")
	}
	return p, nil
}

func setLocalDraftPreference(enabled bool) (draftPreference, error) {
	next := draftPreference{Enabled: enabled, Epoch: draftUniqueID()}
	err := withWorkspaceLock(func() error {
		data, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if err = draftStorageWrite(draftPreferenceKey, data); err != nil {
			return err
		}
		check, err := localDraftPreference()
		if err != nil {
			return err
		}
		if check != next {
			return errDraftChanged
		}
		return nil
	})
	return next, err
}

// A draft contains only what is needed for the editor to reopen. It does
// not contain the workspace, its links, collections or synchronization log.
type localDraft struct {
	Version int          `json:"version"`
	ID      string       `json:"id"`
	Updated time.Time    `json:"updated"`
	Trashed bool         `json:"trashed,omitempty"`
	Draft   draftContent `json:"draft"`
}
type draftContent struct {
	File         *sourceDraftSeed            `json:"file,omitempty"`
	Outline      *draftOutlinePayload        `json:"outline,omitempty"`
	Canvas       *draftCollectionPayload     `json:"canvas,omitempty"`
	Composition  *proseCreation              `json:"composition,omitempty"`
	Schedule     *draftSchedulePayload       `json:"schedule,omitempty"`
	TemplateSets map[string]draftTemplateSet `json:"templateSets,omitempty"`
	Review       *draftReviewPayload         `json:"review,omitempty"`
	FromProse    bool                        `json:"fromProse,omitempty"`
	When         string                      `json:"when,omitempty"`
	Interval     string                      `json:"interval,omitempty"`
	Mode         string                      `json:"mode"`
	Name         string                      `json:"name"`
	Period       string                      `json:"period,omitempty"`
	Subject      string                      `json:"subject,omitempty"`
	Focus        string                      `json:"focus,omitempty"`
	Peer         string                      `json:"peer,omitempty"`
	Split        bool                        `json:"split,omitempty"`
	Template     string                      `json:"template,omitempty"`
	Base         *Entry                      `json:"base,omitempty"`
	Document     *Entry                      `json:"document,omitempty"`
	Collection   string                      `json:"collection,omitempty"`
	Activity     string                      `json:"activity,omitempty"`
	Sheets       []draftSheet                `json:"sheets"`
}

type draftSheet struct {
	ID       string `json:"id"`
	Title    string `json:"title,omitempty"`
	Text     string `json:"text,omitempty"`
	OldTitle string `json:"oldTitle,omitempty"`
	OldText  string `json:"oldText,omitempty"`
	Changed  bool   `json:"changed,omitempty"`
	Start    int    `json:"start,omitempty"`
	End      int    `json:"end,omitempty"`
	Reading  bool   `json:"reading,omitempty"`
}

type storedDraft struct {
	localDraft
	raw []byte
}

func decodeLocalDraft(id string, raw []byte) (storedDraft, error) {
	var record localDraft
	if !draftValidID(id) || json.Unmarshal(raw, &record) != nil || record.ID != id || record.Version != localDraftVersion || record.Updated.IsZero() || !record.Draft.valid() {
		return storedDraft{}, errDraftKey
	}
	return storedDraft{record, raw}, nil
}

func listLocalDrafts() ([]storedDraft, int, error) {
	keys, err := draftStorageIDs()
	if err != nil {
		return nil, 0, err
	}
	var rows []storedDraft
	rejected := 0
	for _, id := range keys {
		raw, err := draftStorageRead(id)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			rejected++
			continue
		}
		record, err := decodeLocalDraft(id, raw)
		if err != nil {
			rejected++
			continue
		}
		rows = append(rows, record)
	}
	slices.SortFunc(rows, func(a, b storedDraft) int {
		if c := b.Updated.Compare(a.Updated); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return rows, rejected, nil
}

// Compare the exact bytes last seen, including the trash state. A stale
// editor must never erase another window's restored or discarded version.
// A nonempty epoch is required for automatic writes, but managing older
// drafts remains possible after the device setting has been turned off.
func changeLocalDraft(id string, prior, next []byte, epoch string) error {
	if !draftValidID(id) {
		return errDraftKey
	}
	return withWorkspaceLock(func() error {
		if epoch != "" {
			p, err := localDraftPreference()
			if err != nil {
				return err
			}
			if !p.Enabled || p.Epoch != epoch {
				return errDraftDisabled
			}
		}
		current, err := draftStorageRead(id)
		if errors.Is(err, os.ErrNotExist) {
			if prior != nil {
				return errDraftChanged
			}
		} else if err != nil {
			return err
		} else if prior == nil || !bytes.Equal(current, prior) {
			return errDraftChanged
		}
		if err = draftStorageWrite(id, next); err != nil {
			return err
		}
		saved, err := draftStorageRead(id)
		if next == nil && errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if next == nil || !bytes.Equal(saved, next) {
			return errDraftChanged
		}
		return nil
	})
}

func storeLocalDraft(record localDraft, prior []byte, epoch string) (storedDraft, error) {
	if !record.Draft.valid() {
		return storedDraft{}, errDraftKey
	}
	if !draftValidID(record.ID) {
		return storedDraft{}, errDraftKey
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return storedDraft{}, err
	}
	if err = changeLocalDraft(record.ID, prior, raw, epoch); err != nil {
		return storedDraft{}, err
	}
	return storedDraft{record, raw}, nil
}
