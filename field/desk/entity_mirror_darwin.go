package main

import (
	"syscall"

	"golang.org/x/sys/unix"
)

func mirrorCTime(s *syscall.Stat_t) int64 { return s.Ctimespec.Nano() }

// Both names are resolved relative to the already-open directory.
// Never substitute a plain overwriting rename on an unsupported volume.
func mirrorMove(fd int, staged, target string, swap bool) error {
	flag := uint32(unix.RENAME_EXCL)
	if swap {
		flag = unix.RENAME_SWAP
	}
	return unix.RenameatxNp(fd, staged, fd, target, flag)
}
