//go:build linux || darwin

package activity

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestActivityQueryHelper(_ *testing.T) {
	separator := -1
	for i, arg := range os.Args {
		if arg == "--" {
			separator = i
			break
		}
	}
	if separator < 0 {
		return
	}
	args := os.Args[separator+1:]
	if len(args) == 0 {
		os.Exit(2)
	}
	switch args[0] {
	case "environment":
		fmt.Printf("%s\n%s\n", os.Getenv("DBUS_SYSTEM_BUS_ADDRESS"), os.Getenv("LC_ALL"))
	case "flood":
		_, _ = os.Stdout.Write(make([]byte, 65537))
	case "stall", "grandchild":
		time.Sleep(30 * time.Second)
	case "descendant":
		executable, err := os.Executable()
		if err != nil {
			os.Exit(2)
		}
		// #nosec G204 -- the test's own executable and exact helper selector.
		child := exec.CommandContext(context.Background(), executable, "-test.run=^TestActivityQueryHelper$", "--", "grandchild")
		child.Stdout = os.Stdout
		if child.Start() != nil {
			os.Exit(2)
		}
		// #nosec G703 -- this test-only helper writes its parent's exact private PID fixture path.
		if os.WriteFile(args[1], []byte(strconv.Itoa(child.Process.Pid)), 0600) != nil {
			os.Exit(2)
		}
		_ = child.Process.Release()
	default:
		os.Exit(2)
	}
	syscall.Exit(0) // Exit this owned helper without the race runtime's exit sleep.
}

func TestNativeQueryBoundsOutputDeadlineEnvironmentAndDescendantCleanup(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// A poisoned inherited bus address must never redirect a native query.
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", "tcp:host=redirect.example,port=1234")
	query := func(mode string, extra ...string) ([]byte, error) {
		args := append([]string{"-test.run=^TestActivityQueryHelper$", "--", mode}, extra...)
		return runNativeQuery(t.Context(), executable, args...)
	}
	wire, err := query("environment")
	if err != nil || string(wire) != "\nC\n" {
		t.Fatal("query inherited environment redirection", string(wire), err)
	}
	for _, mode := range []string{"flood", "stall"} {
		started := time.Now()
		wire, err := query(mode)
		if err == nil || len(wire) != 0 || time.Since(started) > 3*time.Second {
			t.Fatal("query escaped output/time bounds", mode, len(wire), err)
		}
	}
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	if _, err := query("descendant", pidFile); err == nil {
		t.Fatal("unjoined inherited output pipe was accepted")
	}
	// #nosec G304 -- this exact PID file belongs to the helper above.
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		t.Fatal("invalid helper PID", string(raw), err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatal("query left its descendant alive", pid)
		}
		time.Sleep(time.Millisecond)
	}
	closed, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := runNativeQuery(closed, executable, "-test.run=^TestActivityQueryHelper$", "--", "stall"); err == nil {
		t.Fatal("canceled query started a helper")
	}
}
