# Portable ABI fetch fixture lock

Task `howlframe:portable_fetch_fixture_lock`, published revision
`333559834052f85c6cd9978940357f6b5a93aecf`, base `2068c653`.

## Finding and implementation

The VM HFIR equivalence test and difftest conformance test both use
`testutil.LockABIFetchFixture` to serialize access to the fixed loopback
listener on port 47653. Before the fix, building `internal/testutil` for
Windows amd64 failed because `syscall.Flock`, `LOCK_EX` and `LOCK_UN`
are undefined on Windows.

The helper retains its signature, temporary directory, filename, blocking
exclusive acquisition and release callback. On the Unix platforms with
`syscall.Flock`, the platform implementation keeps the existing advisory
whole-file lock. On Windows, synchronous `LockFileEx` and `UnlockFileEx`
use an exclusive one-byte range at offset zero, including on an empty file.
The common helper reports open or acquisition errors through the test's
fatal failure path, closes the file on acquisition failure, and attempts
unlock and close on release as before. No new dependency or application
runtime change is involved.

Platform helpers preserve existing callers and coverage at the cost of
maintaining two small OS-specific implementations. Excluding tests would
reduce coverage, and a dependency would add an offline availability
requirement.

## Verification and test impact

The regression test launches a separate test process with a shared,
isolated temporary directory. It verifies that a raw nonblocking
`flock` encounters contention, that the public helper cannot complete
while the parent holds the lock, and that it acquires after release.
Subprocess synchronization is bounded by a context deadline.

With dependency downloads disabled, run these commands in order from the
repository root:

```sh
go test ./internal/testutil -count=1
env GOOS=windows GOARCH=amd64 go build ./internal/testutil
```

Both passed on the implementation. Before the platform split, the native
test passed and the Windows build failed with undefined syscall symbols.
The Windows result establishes compilation only. Native Windows locking
behavior and failure paths remain untested.

The existing VM and difftest consumer tests remain relevant and unchanged.
The missing direct Unix contention and release coverage is now exercised at
the package tier. No existing test contracts were removed or weakened.
Consumer integration and full repository regression are deferred to the
orchestration workflow under the implementation session's verification scope.
