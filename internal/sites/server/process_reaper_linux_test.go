//go:build linux

package server_test

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// This checks the fixture's init, independently of Beacon's process control.
// The shell exits without waiting for its short-lived background child. An init
// must reap that adopted child; merely stopping it does not remove its PID.
func TestCommandFixtureReapsOrphans(t *testing.T) {
	t.Parallel()

	// #nosec G204 -- fixed fixture command; no application or user input.
	output, err := exec.CommandContext(t.Context(), "sh", "-c", "sleep 0.1 >/dev/null 2>&1 & echo $!").Output()
	if err != nil {
		t.Fatalf("create orphan-reaping fixture: %v", err)
	}
	pid, err := strconv.ParseUint(strings.TrimSpace(string(output)), 10, 32)
	if err != nil || pid == 0 {
		t.Fatalf("invalid orphan fixture PID %q: %v", output, err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		alive, err := processAlive(uint32(pid))
		if err != nil {
			t.Fatalf("inspect orphan fixture PID %d: %v", pid, err)
		}
		if !alive {
			return
		}
		if time.Now().After(deadline) {
			// #nosec G304 -- PID is parsed from this test's fixed child command.
			status, readErr := os.ReadFile("/proc/" + strconv.FormatUint(pid, 10) + "/status")
			t.Fatalf("fixture init did not reap orphan PID %d; Linux test containers require a reaping init (Docker --init); status read: %v\n%s", pid, readErr, status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
