//go:build darwin || linux

package main

import (
	"crypto/rand"
	"crypto/sha256"
	encodinghex "encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"unicode/utf8"
)

const entityMirrorFolder = "Entities"
const mirrorMaxBytes = 32 << 20

// A file replaced with another of the same length and mtime is still a
// change. The inode and change time are checked together with both.
type mirrorRevision struct {
	Device   uint64
	Inode    uint64
	Size     int64
	Modified int64
	Changed  int64
}

type mirrorSnapshot struct {
	rev  mirrorRevision
	text string
	sum  string
}

func mirrorDigest(text string) string {
	v := sha256.Sum256([]byte(text))
	return encodinghex.EncodeToString(v[:])
}

// Resolving the directory for a label must not create a workspace.
func mirrorDirectory() (string, error) {
	name, err := deskFile()
	if err != nil {
		return "", err
	}
	app := filepath.Dir(name)
	path := filepath.Join(app, entityMirrorFolder)
	for _, dir := range []string{app, path} {
		info, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", fmt.Errorf("%s 不是普通目录，请移除符号链接后再试", dir)
		}
	}
	return path, nil
}

func openMirrorRoot(path string) (*os.Root, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s 不是普通目录", path)
	}
	dir, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	actual, err := dir.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		dir.Close()
		return nil, fmt.Errorf("打开目录时位置发生了变化，%s", path)
	}
	return dir, nil
}

func openEntityDirectory(app *os.Root, create bool) (*os.Root, error) {
	if create {
		if err := app.Mkdir(entityMirrorFolder, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	info, err := app.Lstat(entityMirrorFolder)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("Entities 不是普通目录，已停止同步")
	}
	dir, err := app.OpenRoot(entityMirrorFolder)
	if err != nil {
		return nil, err
	}
	actual, err := dir.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		dir.Close()
		return nil, errors.New("打开 Entities 时目录发生了变化")
	}
	return dir, nil
}

func mirrorFileRevision(info os.FileInfo) (mirrorRevision, error) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() || stat.Nlink != 1 {
		return mirrorRevision{}, fmt.Errorf("%s 不是独立的普通文件，不会跟随或替换链接，%w", info.Name(), errEntityMirrorConflict)
	}
	if info.Size() > mirrorMaxBytes {
		return mirrorRevision{}, fmt.Errorf("%s 超过 32 MiB，不会覆盖，%w", info.Name(), errEntityMirrorConflict)
	}
	return mirrorRevision{Device: uint64(stat.Dev), Inode: stat.Ino, Size: info.Size(), Modified: info.ModTime().UnixNano(), Changed: mirrorCTime(stat)}, nil
}

func mirrorStatAt(dir *os.Root, name string) (mirrorRevision, error) {
	info, err := dir.Lstat(name)
	if err != nil {
		return mirrorRevision{}, err
	}
	return mirrorFileRevision(info)
}

func mirrorRead(dir *os.Root, name string) (mirrorSnapshot, error) {
	// Do not open a FIFO, device, directory, or a link inside the root.
	// Recheck the opened descriptor and directory entry after reading.
	rev, err := mirrorStatAt(dir, name)
	if err != nil {
		return mirrorSnapshot{}, err
	}
	fd, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return mirrorSnapshot{}, err
	}
	defer fd.Close()
	info, err := fd.Stat()
	if err != nil {
		return mirrorSnapshot{}, err
	}
	if actual, err := mirrorFileRevision(info); err != nil || actual != rev {
		return mirrorSnapshot{}, errEntityMirrorConflict
	}
	buf, err := io.ReadAll(io.LimitReader(fd, mirrorMaxBytes+1))
	if err != nil {
		return mirrorSnapshot{}, err
	}
	current, err := mirrorStatAt(dir, name)
	if err != nil || current != rev || int64(len(buf)) != rev.Size {
		return mirrorSnapshot{}, errEntityMirrorConflict
	}
	if !utf8.Valid(buf) {
		return mirrorSnapshot{}, fmt.Errorf("%s 不是 UTF-8 文件，%w", name, errEntityMirrorConflict)
	}
	text := string(buf)
	return mirrorSnapshot{rev: rev, text: text, sum: mirrorDigest(text)}, nil
}

func readEntityMirror(k entityFileKey) (string, error) {
	dir, err := mirrorDirectory()
	if err != nil {
		return "", err
	}
	app, err := openMirrorRoot(filepath.Dir(dir))
	if err != nil {
		return "", err
	}
	defer app.Close()
	files, err := openEntityDirectory(app, false)
	if err != nil {
		return "", err
	}
	defer files.Close()
	doc, err := mirrorRead(files, entityFileName(k))
	return doc.text, err
}

func (v mirrorSnapshot) sameContent(other mirrorSnapshot) bool {
	return v.rev.Device == other.rev.Device && v.rev.Inode == other.rev.Inode && v.sum == other.sum
}

// A replacement is an atomic exchange, never a blind overwriting rename.
// The displaced inode remains available for verification and rollback.
// New files are published exclusively, even if another editor saves
// between the initial existence check and publication.
func mirrorPublishChecked(dir *os.Root, name, text string, expected *mirrorSnapshot, check func() error) (mirrorSnapshot, error) {
	if len(text) > mirrorMaxBytes || !utf8.ValidString(text) {
		return mirrorSnapshot{}, errors.New("实体文稿应为不超过 32 MiB 的 UTF-8 文本")
	}
	tmp := ".aumn-writing-" + rand.Text()
	fd, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return mirrorSnapshot{}, err
	}
	initial, statErr := fd.Stat()
	if statErr != nil {
		fd.Close()
		return mirrorSnapshot{}, statErr
	}
	// Clean up only our own private staging inode. After exchange, the
	// same name refers to someone else's original until verified below.
	defer func() {
		if info, err := dir.Lstat(tmp); err == nil && os.SameFile(initial, info) {
			_ = dir.Remove(tmp)
		}
	}()
	if _, err = fd.WriteString(text); err == nil {
		err = fd.Sync()
	}
	if closeErr := fd.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return mirrorSnapshot{}, err
	}
	staged, err := mirrorRead(dir, tmp)
	if err != nil || staged.text != text {
		return mirrorSnapshot{}, errors.New("临时文件写入校验失败")
	}
	parent, err := dir.Open(".")
	if err != nil {
		return mirrorSnapshot{}, err
	}
	defer parent.Close()
	if err := check(); err != nil {
		return mirrorSnapshot{}, err
	}
	if expected != nil {
		info, err := dir.Lstat(name)
		if err != nil {
			return mirrorSnapshot{}, errEntityMirrorConflict
		}
		rev, err := mirrorFileRevision(info)
		if err != nil || rev != expected.rev {
			return mirrorSnapshot{}, errEntityMirrorConflict
		}
		if info.Mode().Perm()&0222 == 0 {
			return mirrorSnapshot{}, fmt.Errorf("%s 已设为只读，%w", name, os.ErrPermission)
		}
	}
	if err = mirrorMove(int(parent.Fd()), tmp, name, expected != nil); err != nil {
		if errors.Is(err, os.ErrExist) || errors.Is(err, os.ErrNotExist) {
			return mirrorSnapshot{}, errEntityMirrorConflict
		}
		return mirrorSnapshot{}, fmt.Errorf("不能安全写入 %s，%w", name, err)
	}
	published, readErr := mirrorRead(dir, name)
	if expected == nil {
		if readErr != nil {
			return mirrorSnapshot{}, readErr
		}
		if !published.sameContent(staged) {
			return mirrorSnapshot{}, errEntityMirrorConflict
		}
		return published, nil
	}
	previous, oldErr := mirrorRead(dir, tmp)
	if oldErr != nil || !previous.sameContent(*expected) {
		if readErr == nil && published.sameContent(staged) && mirrorMove(int(parent.Fd()), tmp, name, true) == nil {
			return mirrorSnapshot{}, errEntityMirrorConflict
		}
		return mirrorSnapshot{}, fmt.Errorf("写入 %s 时再次遇到外部修改，请检查保留的原件 %s", name, filepath.Join(dir.Name(), tmp))
	}
	if readErr != nil || !published.sameContent(staged) {
		// A third writer changed the freshly published version. Do not
		// undo it by replacing the result with our older version.
		return mirrorSnapshot{}, fmt.Errorf("%s 写入后发生变化，保留的原件在 %s", name, filepath.Join(dir.Name(), tmp))
	}
	if actual, err := mirrorStatAt(dir, tmp); err != nil || actual != previous.rev {
		return mirrorSnapshot{}, fmt.Errorf("原件在替换时又被编辑，已保留在 %s", filepath.Join(dir.Name(), tmp))
	}
	if err := dir.Remove(tmp); err != nil {
		return mirrorSnapshot{}, fmt.Errorf("未能清理已校验的旧副本 %s，%w", tmp, err)
	}
	return published, nil
}
