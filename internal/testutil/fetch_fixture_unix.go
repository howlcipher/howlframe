//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package testutil

import (
	"os"
	"syscall"
)

func lockFetchFixture(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
}

func unlockFetchFixture(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}
