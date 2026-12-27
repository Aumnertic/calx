//go:build darwin || linux

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

const (
	mirrorIndexName   = ".entity-mirror.json"
	mirrorIndexFormat = "aumn.entity-mirror.v1"
)

var errMirrorNoWorkspace = errors.New("请先保存工作区再同步实体文件")

// Keep the last generated and accepted bytes distinct. An editor may
// change only spelling or comments. It is safe to recognize that version
// as equivalent, but not to overwrite its spelling on a later model edit.
type mirrorRecord struct {
	Input, Rendered, Disk string
	Revision              mirrorRevision
}

type mirrorIndex struct {
	Format   string
	Files    map[string]mirrorRecord
	Checksum string
}

// No user-provided index keys are ever passed to the filesystem.
type entityMirror struct {
	app, files *os.Root
	deskName   string
	deskRev    mirrorRevision
	index      mirrorIndex
	ledger     *mirrorSnapshot
	field      Field
	outgoing   map[string][]Link
	dirty      bool
}

func (m *entityMirror) loadIndex() error {
	snap, err := mirrorRead(m.app, mirrorIndexName)
	if errors.Is(err, os.ErrNotExist) {
		m.index = mirrorIndex{Format: mirrorIndexFormat, Files: make(map[string]mirrorRecord)}
		return nil
	}
	if err != nil {
		return err
	}
	if info, err := m.app.Lstat(mirrorIndexName); err != nil {
		return err
	} else if info.Mode().Perm()&0222 == 0 {
		return fmt.Errorf("实体清单已设为只读，%w", os.ErrPermission)
	}
	dec := json.NewDecoder(strings.NewReader(snap.text))
	dec.DisallowUnknownFields()
	if !json.Valid([]byte(snap.text)) || dec.Decode(&m.index) != nil ||
		m.index.Format != mirrorIndexFormat || m.index.Files == nil ||
		m.index.Checksum != syncFingerprint(m.index.Files) {
		return errors.New("实体文件清单损坏或版本不兼容，未改动文稿。请先备份并检查 " + mirrorIndexName)
	}
	m.ledger = &snap
	return nil
}

func (m *entityMirror) saveIndex() error {
	if !m.dirty {
		return nil
	}
	m.index.Checksum = syncFingerprint(m.index.Files)
	data, err := json.Marshal(m.index)
	if err != nil {
		return err
	}
	if _, err = mirrorPublishChecked(m.app, mirrorIndexName, string(data), m.ledger, m.checkDirectory); err != nil {
		return fmt.Errorf("实体清单保存失败，请保留目录并重试同步，%w", err)
	}
	return nil
}

func (m *entityMirror) remember(name, input, rendered string, doc mirrorSnapshot) {
	next := mirrorRecord{Input: input, Rendered: rendered, Disk: doc.sum, Revision: doc.rev}
	if m.index.Files[name] != next {
		m.index.Files[name] = next
		m.dirty = true
	}
}

// Serialize mirror writers on the already-open workspace directory inode.
// Never hold desk.json.lock: a slow first export must not prevent a normal
// save. The desk file is replaced atomically. Its revision is tested again
// immediately before every publication, after the potentially slow fsync.
func withMirrorLock(app *os.Root, apply func() error) error {
	lock, err := app.Open(".")
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return fmt.Errorf("另一个窗口正在同步实体文件，请稍后重试，%w", errSyncChanged)
		}
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	return apply()
}

// Never initialize from the welcome workspace, a draft or a missing
// desk.json. Load the committed snapshot after acquiring the mirror lock.
func withEntityMirror(f *Field, update func(*entityMirror) error) error {
	if f == nil {
		return errors.New("实体同步缺少工作区")
	}
	desk, err := deskFile()
	if err != nil {
		return err
	}
	app, err := openMirrorRoot(filepath.Dir(desk))
	if errors.Is(err, os.ErrNotExist) {
		return errMirrorNoWorkspace
	}
	if err != nil {
		return err
	}
	defer app.Close()
	name := filepath.Base(desk)
	if _, err = mirrorStatAt(app, name); errors.Is(err, os.ErrNotExist) {
		return errMirrorNoWorkspace
	} else if err != nil {
		return err
	}
	if _, err = mirrorStatAt(app, name+".lock"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return withMirrorLock(app, func() error {
		saved, err := mirrorRead(app, name)
		if err != nil {
			return err
		}
		digest := syncFingerprint(f)
		if saved.sum != digest {
			prior, err := decode([]byte(saved.text))
			if err != nil || syncFingerprint(prior) != digest {
				return errSyncChanged
			}
		}
		m := &entityMirror{app: app, deskName: name, deskRev: saved.rev, field: *f, outgoing: make(map[string][]Link)}
		if err := m.loadIndex(); err != nil {
			return err
		}
		m.files, err = openEntityDirectory(app, false)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		defer func() {
			if m.files != nil {
				m.files.Close()
			}
		}()
		m.field.byID = nil
		m.field.entry("") // index on our private copy only
		for _, link := range f.Board.Links {
			if !link.Proposed {
				m.outgoing[link.From] = append(m.outgoing[link.From], link)
			}
		}
		err = update(m)
		if err == nil {
			err = m.checkLocation()
		}
		// A newer main save may interrupt an export. Remember the files
		// already published while this lock is still ours, so the next
		// pass can distinguish those bytes from a third-party edit.
		return errors.Join(err, m.saveIndex())
	})
}

func (m *entityMirror) checkLocation() error {
	if actual, err := mirrorStatAt(m.app, m.deskName); err != nil || m.deskRev != actual {
		return errSyncChanged
	}
	return m.checkDirectory()
}

func (m *entityMirror) checkDirectory() error {
	target, err := os.Lstat(m.app.Name())
	current, statErr := m.app.Stat(".")
	if err != nil || statErr != nil || !os.SameFile(target, current) {
		return errSyncChanged
	}
	if m.files != nil {
		folder, dirErr := m.app.Lstat(entityMirrorFolder)
		opened, openErr := m.files.Stat(".")
		if dirErr != nil || openErr != nil || !os.SameFile(folder, opened) {
			return errors.New("同步期间实体目录已移动，请重新打开并检查文件")
		}
	}
	return nil
}

// Use the codec's field projection to include exactly the dependencies of
// an entry. Bucket outgoing links once, not once per file. A settings file
// can depend on defaults outside the saved model, so refresh those texts.
func (m *entityMirror) source(k entityFileKey, prior mirrorRecord) (input, text string, err error) {
	view := m.field
	if coreFile(k) {
		if fileIsEntry(k) {
			view.Board.Links = m.outgoing[k.ID]
		}
		meta, body, err := entityMetaFor(&view, k)
		if err != nil {
			return "", "", err
		}
		input = syncFingerprint([]any{meta, body, view.FileHeaders[fileToken(k)]})
		if input == prior.Input {
			return input, "", nil
		}
	}
	text, err = workspaceFileText(&view, k)
	if err != nil {
		return "", "", err
	}
	if input == "" {
		input = mirrorDigest(text)
	}
	return input, text, nil
}

func (m *entityMirror) checkedText(k entityFileKey, text string) (string, error) {
	if text == "" {
		var err error
		text, err = workspaceFileText(&m.field, k)
		if err != nil {
			return "", err
		}
	}
	if id, err := workspaceFileIdentity(text); err != nil {
		return "", err
	} else if id != k {
		return "", errors.New("文件头与工作区标识不符")
	}
	return text, nil
}

func (m *entityMirror) put(name, input, text string, before *mirrorSnapshot) error {
	if err := m.checkLocation(); err != nil {
		return err
	}
	if m.files == nil {
		var err error
		m.files, err = openEntityDirectory(m.app, true)
		if err != nil {
			return err
		}
	}
	doc, err := mirrorPublishChecked(m.files, name, text, before, m.checkLocation)
	if err != nil {
		return err
	}
	m.remember(name, input, doc.sum, doc)
	return nil
}

// Return true only for a physical write, not a timestamp refresh.
func (m *entityMirror) syncOne(k entityFileKey) (bool, error) {
	name := entityFileName(k)
	previous, known := m.index.Files[name]
	var rev mirrorRevision
	err := os.ErrNotExist
	if m.files != nil {
		rev, err = mirrorStatAt(m.files, name)
	}
	missing := errors.Is(err, os.ErrNotExist)
	if missing && known {
		// A deletion or move in Finder needs a deliberate restore.
		return false, errEntityMirrorConflict
	}
	if err != nil && !missing {
		return false, err
	}
	input, text, err := m.source(k, previous)
	if err != nil {
		return false, err
	}
	if known && rev == previous.Revision && input == previous.Input {
		return false, nil
	}
	text, err = m.checkedText(k, text)
	if err != nil {
		return false, err
	}
	if missing {
		return true, m.put(name, input, text, nil)
	}
	current, err := mirrorRead(m.files, name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, errEntityMirrorConflict
		}
		return false, err
	}
	rendered := mirrorDigest(text)
	switch {
	case current.sum == rendered, known && current.sum == previous.Disk && rendered == previous.Rendered:
		m.remember(name, input, rendered, current)
	case known && current.sum == previous.Disk && previous.Disk == previous.Rendered:
		return true, m.put(name, input, text, &current)
	case workspaceFileMatches(&m.field, k, current.text):
		// Keep the original bytes on disk, including comments and CRLF.
		m.remember(name, input, rendered, current)
	default:
		return false, errEntityMirrorConflict
	}
	return false, nil
}

func syncEntityMirror(f *Field) (entityMirrorReport, error) {
	var report entityMirrorReport
	err := withEntityMirror(f, func(m *entityMirror) error {
		keys := entityFileKeys(&m.field)
		active := make(map[string]bool, len(keys))
		for _, k := range keys {
			name := entityFileName(k)
			if active[name] {
				return fmt.Errorf("实体文件标识重复，%s", name)
			}
			active[name] = true
		}
		for _, k := range keys {
			written, err := m.syncOne(k)
			switch {
			case errors.Is(err, errEntityMirrorConflict):
				report.Conflicts = append(report.Conflicts, k)
				// Its existence is known even if we cannot establish
				// ownership. A later move must not cause recreation.
				name := entityFileName(k)
				if _, known := m.index.Files[name]; !known {
					m.index.Files[name] = mirrorRecord{}
					m.dirty = true
				}
			case err != nil:
				return fmt.Errorf("同步 %s 时遇到问题，%w", entityFileName(k), err)
			case written:
				report.Written++
			default:
				report.Unchanged++
			}
		}
		// Forget ownership, never remove a Markdown file. If an ID is
		// restored/reused, the old file is now an external candidate.
		for _, e := range m.field.Board.Entries {
			if m.field.Bin[e.ID] == "" {
				continue
			}
			name := entityFileName(entityFileKey{e.Kind, e.ID})
			active[name] = true
			if prior, ok := m.index.Files[name]; ok && prior != (mirrorRecord{}) {
				m.index.Files[name] = mirrorRecord{}
				m.dirty = true
			}
		}
		for name := range m.index.Files {
			if !active[name] {
				delete(m.index.Files, name)
				m.dirty = true
			}
		}
		return nil
	})
	if errors.Is(err, errMirrorNoWorkspace) {
		return report, nil
	}
	return report, err
}

// Explicit single-document actions are kept separate from the background
// pass. An empty external file is not the same thing as an absent one.
func acceptEntityMirror(k entityFileKey, original string, f *Field) error {
	return writeConfirmedMirror(k, &original, f)
}

func restoreMissingEntityMirror(k entityFileKey, f *Field) error {
	return writeConfirmedMirror(k, nil, f)
}

func writeConfirmedMirror(k entityFileKey, original *string, f *Field) error {
	return withEntityMirror(f, func(m *entityMirror) error {
		if !slices.Contains(entityFileKeys(&m.field), k) {
			return errNoWorkspaceFile
		}
		input, text, err := m.source(k, mirrorRecord{})
		if err != nil {
			return err
		}
		text, err = m.checkedText(k, text)
		if err != nil {
			return err
		}
		name := entityFileName(k)
		if original == nil {
			return m.put(name, input, text, nil)
		}
		if m.files == nil {
			return os.ErrNotExist
		}
		current, err := mirrorRead(m.files, name)
		if err != nil {
			return err
		}
		if current.text != *original {
			return errEntityMirrorConflict
		}
		id, err := workspaceFileIdentity(current.text)
		if err != nil || id != k {
			return fmt.Errorf("磁盘文件的标识不匹配，请保留原件，%w", errEntityMirrorConflict)
		}
		if current.text == text {
			m.remember(name, input, mirrorDigest(text), current)
			return nil
		}
		return m.put(name, input, text, &current)
	})
}
