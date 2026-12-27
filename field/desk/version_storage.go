package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

type versionPreference struct {
	Enabled  bool   `json:"enabled"`
	Capacity int    `json:"capacity"`
	Epoch    string `json:"epoch"`
}

type versionBatch struct {
	Format  string        `json:"format"`
	ID      string        `json:"id"`
	At      time.Time     `json:"at"`
	Origin  string        `json:"origin"`
	Changes []versionPair `json:"changes"`
	Digest  string        `json:"digest"`
}

const versionFormat = "aumn.versions.v1"
const defaultVersionCapacity = 1024 * 1024

type versionHistoryState struct {
	pref      versionPreference
	revision  *ui.Signal[int]
	warning   *ui.Signal[string]
	usage     int
	index     map[string]versionFile
	viewer    *versionBrowser
	recovered map[string]versionDocument
}

func readVersionPreference() (versionPreference, error) {
	p := versionPreference{Capacity: defaultVersionCapacity}
	data, err := versionFiles.read(draftPreferenceKey)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if json.Unmarshal(data, &p) != nil || !draftValidID(p.Epoch) || p.Capacity < 1 {
		return versionPreference{Capacity: defaultVersionCapacity}, errors.New("版本设置损坏，已暂停记录")
	}
	return p, nil
}

func (a *state) initVersionHistory() {
	v := &a.versions
	v.revision = ui.NewSignal(0)
	v.recovered = map[string]versionDocument{}
	v.pref = versionPreference{Capacity: defaultVersionCapacity}
	warning := ""
	if a.persist {
		var err error
		v.pref, err = readVersionPreference()
		if err != nil {
			warning = err.Error()
		}
	}
	v.warning = ui.NewSignal(warning)
}

func (a *state) saveVersionPreference(on bool, capacity int) error {
	if !a.persist {
		return errors.New("当前工作区未启用本地存储")
	}
	if capacity < 1 {
		return errors.New("请先选择版本容量")
	}
	next := versionPreference{Enabled: on, Capacity: capacity, Epoch: draftUniqueID()}
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	v := &a.versions
	err = withWorkspaceLock(func() error {
		if err := versionFiles.write(draftPreferenceKey, raw); err != nil {
			return err
		}
		check, err := readVersionPreference()
		if err != nil {
			return err
		}
		if check != next {
			return errors.New("设备设置已在其他窗口改变")
		}
		v.pref = next
		if on {
			return v.trim(false)
		}
		return nil
	})
	if err != nil {
		v.warning.Set(err.Error())
	} else {
		v.warning.Set("")
	}
	v.revision.Set(v.revision.Peek() + 1)
	return err
}

func parseVersionBatch(id string, data []byte) (versionBatch, error) {
	var b versionBatch
	invalid := errors.New("版本文件无效")
	if json.Unmarshal(data, &b) != nil || b.Format != versionFormat || b.ID != id || !draftValidID(id) || b.At.IsZero() || b.Origin == "" || len(b.Changes) == 0 {
		return b, invalid
	}
	expected := b.Digest
	b.Digest = ""
	if expected != syncFingerprint(b) {
		return b, invalid
	}
	b.Digest = expected
	for _, p := range b.Changes {
		if p.Before == p.After || p.Before.Key != "" && !p.Before.valid() || p.After.Key != "" && !p.After.valid() || p.Before.Key != "" && p.After.Key != "" && p.Before.Key != p.After.Key {
			return b, invalid
		}
	}
	return b, nil
}

type versionFile struct {
	id   string
	size int
	at   time.Time
}

// Index only verified records. Malformed objects stay available for
// manual recovery and never become automatic cleanup targets.
func (v *versionHistoryState) scanVersions(add func(versionBatch)) ([]versionFile, int, error) {
	ids, err := versionFiles.ids()
	if err != nil {
		return nil, 0, err
	}
	var files []versionFile
	index := make(map[string]versionFile, len(ids))
	skipped := 0
	for _, id := range ids {
		// Immutable records require no parsing on each keystroke's next
		// save. The browser still verifies every file when opened.
		if known, ok := v.index[id]; ok && add == nil {
			files = append(files, known)
			index[id] = known
			continue
		}
		data, err := versionFiles.read(id)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			skipped++
			continue
		}
		batch, err := parseVersionBatch(id, data)
		if err != nil {
			skipped++
			continue
		}
		index[id] = versionFile{id, len(data), batch.At}
		files = append(files, index[id])
		if add != nil {
			add(batch)
		}
	}
	v.index = index
	slices.SortFunc(files, func(a, b versionFile) int { return b.at.Compare(a.at) })
	return files, skipped, nil
}

func (v *versionHistoryState) trim(all bool) error {
	files, _, err := v.scanVersions(nil)
	if err != nil {
		return err
	}
	used := 0
	for _, file := range files {
		used += file.size
	}
	for i := len(files) - 1; i >= 0 && (all || used > v.pref.Capacity); i-- {
		id := files[i].id
		data, err := versionFiles.read(id)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if _, err = parseVersionBatch(id, data); err != nil {
			continue
		}
		if err := versionFiles.write(id, nil); err != nil {
			return err
		}
		delete(v.index, id)
		used -= files[i].size
	}
	v.usage = used
	return nil
}

func (v *versionHistoryState) write(batch versionBatch) error {
	batch.Digest = syncFingerprint(batch)
	blob, err := json.Marshal(batch)
	if err != nil {
		return err
	}
	if len(blob) > v.pref.Capacity {
		return errors.New("单次改动超出历史容量，保留了已有版本")
	}
	return withWorkspaceLock(func() error {
		current, err := readVersionPreference()
		if err != nil {
			return err
		}
		if current != v.pref || !current.Enabled {
			v.pref = current
			return errors.New("版本设置已在其他窗口改变，本次未记录")
		}
		if _, err = versionFiles.read(batch.ID); !errors.Is(err, os.ErrNotExist) {
			return errors.New("无法分配独立的版本文件")
		}
		if err = versionFiles.write(batch.ID, blob); err != nil {
			return err
		}
		checked, err := versionFiles.read(batch.ID)
		if err != nil || !bytes.Equal(blob, checked) {
			return errors.New("版本文件回读失败")
		}
		return v.trim(false)
	})
}

func (a *state) versionTransition(next Field, source string) {
	v := &a.versions
	if !a.persist || !v.pref.Enabled || v.revision == nil {
		return
	}
	changes := versionDelta(a.field, next)
	if len(changes) == 0 {
		return
	}
	for _, pair := range changes {
		if intended, ok := v.recovered[pair.After.Key]; ok {
			if source == "手动编辑" && pair.After == intended {
				source = "恢复历史片段"
			}
			delete(v.recovered, pair.After.Key)
		}
	}
	batch := versionBatch{Format: versionFormat, ID: draftUniqueID(), At: time.Now().UTC(), Origin: source, Changes: changes}
	// This hook runs only after a verified workspace commit. A history
	// failure must never roll back, pause or duplicate the actual save.
	if err := v.write(batch); err != nil {
		v.warning.Set("工作区已保存，历史记录未完成。" + err.Error())
	} else {
		v.warning.Set("")
	}
	v.revision.Set(v.revision.Peek() + 1)
}

func (a *state) loadVersionCatalog(subject string, withBackups bool) *versionCatalog {
	result := &versionCatalog{points: map[string][]versionPoint{}}
	if !a.persist {
		return result
	}
	files, skipped, err := a.versions.scanVersions(func(b versionBatch) {
		if subject != "" {
			b.Changes = slices.DeleteFunc(b.Changes, func(p versionPair) bool { return p.After.Key != subject && p.Before.Key != subject })
		}
		result.includeBatch(b)
	})
	result.skipped = skipped
	if err != nil {
		result.warning = err.Error()
	}
	for _, file := range files {
		result.size += file.size
	}
	a.versions.usage = result.size
	if withBackups {
		result.includeCheckpoints(subject)
	}
	result.sort()
	return result
}

func versionBytes(n int) string {
	if n >= 1024*1024 {
		return fmt.Sprintf("%.1f MiB", float64(n)/(1024*1024))
	}
	if n >= 1024 {
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	}
	return fmt.Sprintf("%d B", n)
}
