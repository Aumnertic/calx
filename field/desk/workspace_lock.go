//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"syscall"
)

// The data file is replaced atomically. Lock a stable sibling, not the
// replaced inode, across the version check, write, and verification.
func withWorkspaceLock(apply func() error) error {
	name, err := deskFile()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(name+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if err == syscall.EWOULDBLOCK {
			return errSyncChanged
		}
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return apply()
}
