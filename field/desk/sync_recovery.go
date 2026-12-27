package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Aumnertic/calx/field/desk/internal/calfeed"
)

type syncCheckpoint struct {
	Format  string          `json:"format"`
	SavedAt time.Time       `json:"saved_at"`
	Action  string          `json:"action"`
	Hash    string          `json:"checksum"`
	Data    json.RawMessage `json:"workspace"`
}

type syncBackup struct {
	Key, Label     string
	At             time.Time
	Entries, Notes int
	Fingerprint    string
}

const syncRecoveryFormat = "aumn.recovery.v1"
const syncRecoveryPrefix = "merge-"

func syncVerifyBackup(raw []byte) (Field, syncBackup, error) {
	var file syncCheckpoint
	var info syncBackup
	if json.Unmarshal(raw, &file) != nil || file.Format != syncRecoveryFormat || file.SavedAt.IsZero() {
		return Field{}, info, errors.New("不是有效的恢复点")
	}
	f, err := decode(file.Data)
	if err != nil {
		return Field{}, info, fmt.Errorf("恢复点内容无法读取，%w", err)
	}
	if syncFingerprint(f) != file.Hash {
		return Field{}, info, errors.New("恢复点校验失败")
	}
	info = syncBackup{At: file.SavedAt, Label: file.Action, Entries: len(f.Board.Entries), Notes: len(f.Board.Periods), Fingerprint: file.Hash}
	return f, info, nil
}
func syncHistory() (valid []syncBackup, skipped int, err error) {
	keys, err := listSyncBackups()
	if err != nil {
		return nil, 0, err
	}
	for _, key := range keys {
		raw, e := readSyncBackup(key)
		if e != nil {
			skipped++
			continue
		}
		_, info, e := syncVerifyBackup(raw)
		if e != nil {
			skipped++
			continue
		}
		info.Key = key
		valid = append(valid, info)
	}
	sort.Slice(valid, func(i, j int) bool { return valid[i].At.After(valid[j].At) })
	return valid, skipped, nil
}
func syncRecover(info syncBackup) (Field, error) {
	raw, err := readSyncBackup(info.Key)
	if err != nil {
		return Field{}, errors.New("恢复点已移动或无法读取")
	}
	f, actual, err := syncVerifyBackup(raw)
	if err != nil {
		return Field{}, err
	}
	if actual.Fingerprint != info.Fingerprint {
		return Field{}, errors.New("恢复点已改变，请再次选择")
	}
	return f, nil
}

// Write and round-trip a validated snapshot before any workspace mutation.
// A full or disabled store leaves the live workspace alone.
func syncBackupField(f Field, action string) error {
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if len(raw) > calfeed.Limit {
		return errors.New("当前工作区过大，请先导出工作区副本")
	}
	point := syncCheckpoint{Format: syncRecoveryFormat, SavedAt: time.Now().UTC(), Action: action, Hash: syncFingerprint(f), Data: raw}
	blob, err := json.Marshal(point)
	if err != nil {
		return err
	}
	if _, _, err = syncVerifyBackup(blob); err != nil {
		return err
	}
	key := fmt.Sprintf("%s%d-%s.json", syncRecoveryPrefix, point.SavedAt.UnixNano(), point.Hash[:12])
	if err = writeSyncBackup(key, blob); err != nil {
		return fmt.Errorf("无法创建恢复点：%w", err)
	}
	saved, err := readSyncBackup(key)
	if err != nil || !bytes.Equal(blob, saved) {
		return errors.New("恢复点回读不一致，已停止写入")
	}
	return nil
}
func syncTrimBackups() {
	history, _, err := syncHistory()
	if err == nil && len(history) > syncRetention {
		for _, old := range history[syncRetention:] {
			_ = removeSyncBackup(old.Key)
		}
	}
}
func syncValidKey(key string) bool {
	return strings.HasPrefix(key, syncRecoveryPrefix) && strings.HasSuffix(key, ".json") && !strings.ContainsAny(key, "/\\:\x00") && !strings.Contains(key, "..")
}

var errSyncChanged = errors.New("存档已被其他窗口修改，请先备份并重新打开工作区")
var errSyncReadback = errors.New("存档回读失败，保留了恢复点。请勿继续编辑，请重新打开工作区")

func syncPersist(before, after Field, action string, diskHash ...string) error {
	return withWorkspaceLock(func() error { return syncPersistLocked(before, after, action, diskHash...) })
}
func syncPersistLocked(before, after Field, action string, diskHash ...string) error {
	raw, err := json.Marshal(after)
	if err != nil {
		return err
	}
	if _, err = decode(raw); err != nil {
		return errors.New("合并结果验证失败")
	}
	previous, err := loadFile()
	if err == nil {
		old, err := decode(previous)
		if err != nil || syncFingerprint(old) != syncFingerprint(before) {
			return errSyncChanged
		}
	} else if !errors.Is(err, os.ErrNotExist) || len(diskHash) > 0 && diskHash[0] != "" {
		return errSyncChanged
	}
	if err = syncBackupField(before, action); err != nil {
		return err
	}
	if err = writeFile(raw); err != nil {
		return fmt.Errorf("保存失败，未应用改动：%w", err)
	}
	readback, err := loadFile()
	if err != nil || !bytes.Equal(raw, readback) {
		// A concurrent writer may have committed a newer document. Never undo
		// their changes blindly. The user can inspect the verified recovery point.
		return errSyncReadback
	}
	syncTrimBackups()
	return nil
}
