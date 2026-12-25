//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package testutil

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestABIFetchFixtureLock(t *testing.T) {
	if os.Getenv("HOWLFRAME_TEST_FETCH_LOCK_CHILD") == "1" {
		// Verify interoperability with existing flock users before exercising
		// blocking acquisition through the public helper.
		f, err := os.OpenFile(filepath.Join(os.TempDir(), "howlframe-abi-v1-phase2d.lock"), os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		f.Close()
		if err != syscall.EWOULDBLOCK {
			t.Fatalf("nonblocking flock = %v, want EWOULDBLOCK", err)
		}
		fmt.Println("ready")
		unlock := LockABIFetchFixture(t)
		unlock()
		fmt.Println("acquired")
		return
	}

	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("HOWLFRAME_TEST_FETCH_LOCK_CHILD", "1")
	unlock := LockABIFetchFixture(t)
	defer func() {
		if unlock != nil {
			unlock()
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestABIFetchFixtureLock$")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	lines := make(chan string, 4)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			select {
			case lines <- scanner.Text():
			case <-ctx.Done():
				return
			}
		}
	}()
	defer func() {
		cancel()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	}()

	expect := func(want string) {
		t.Helper()
		select {
		case got := <-lines:
			if got != want {
				t.Fatalf("child output = %q, want %q", got, want)
			}
		case <-ctx.Done():
			t.Fatalf("waiting for child output %q: %v", want, ctx.Err())
		}
	}

	expect("ready")
	select {
	case got := <-lines:
		t.Fatalf("child proceeded while parent held lock: %q", got)
	case <-time.After(250 * time.Millisecond):
	}

	unlock()
	unlock = nil
	expect("acquired")
	expect("PASS")
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}
