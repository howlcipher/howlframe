package testutil

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	fetchKernel32     = syscall.NewLazyDLL("kernel32.dll")
	fetchLockFileEx   = fetchKernel32.NewProc("LockFileEx")
	fetchUnlockFileEx = fetchKernel32.NewProc("UnlockFileEx")
)

// Lock one byte at offset zero, even when the lock file is empty.
// os.OpenFile opens a synchronous handle, so acquisition waits for release.
func lockFetchFixture(f *os.File) error {
	const lockfileExclusiveLock = 2
	var overlapped syscall.Overlapped
	result, _, err := fetchLockFileEx.Call(f.Fd(), lockfileExclusiveLock, 0, 1, 0, uintptr(unsafe.Pointer(&overlapped)))
	if result == 0 {
		return err
	}
	return nil
}

func unlockFetchFixture(f *os.File) error {
	var overlapped syscall.Overlapped
	result, _, err := fetchUnlockFileEx.Call(f.Fd(), 0, 1, 0, uintptr(unsafe.Pointer(&overlapped)))
	if result == 0 {
		return err
	}
	return nil
}
