package main

import (
	"syscall"

	"golang.org/x/sys/unix"
)

func mirrorCTime(s *syscall.Stat_t) int64 { return s.Ctim.Nano() }

func mirrorMove(fd int, staged, target string, swap bool) error {
	flag := uint(unix.RENAME_NOREPLACE)
	if swap {
		flag = unix.RENAME_EXCHANGE
	}
	return unix.Renameat2(fd, staged, fd, target, flag)
}
