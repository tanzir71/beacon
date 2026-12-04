//go:build windows

package installstop

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

const fixtureVariable = "BEACON_INSTALLSTOP_FIXTURE"

func TestInstallationStopProcessFixture(t *testing.T) {
	switch os.Getenv(fixtureVariable) {
	case "hold":
		fmt.Println("ready")
		for {
			time.Sleep(time.Hour)
		}
	case "stop":
		if err := Stop(t.Context()); err != nil {
			t.Fatal(err)
		}
		fmt.Println("installation stopped")
	}
}

func fixtureCommand(ctx context.Context, path, mode string) *exec.Cmd {
	command := exec.CommandContext(ctx, path, "-test.run=^TestInstallationStopProcessFixture$", "-test.timeout=20s")
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	for _, value := range os.Environ() {
		if !strings.EqualFold(strings.SplitN(value, "=", 2)[0], fixtureVariable) {
			command.Env = append(command.Env, value)
		}
	}
	command.Env = append(command.Env, fixtureVariable+"="+mode)
	return command
}

func copyFixture(t *testing.T, destination string) {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	input, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = input.Close() }()
	output, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil || closeErr != nil {
		t.Fatal(copyErr, closeErr)
	}
}

func heldFixture(t *testing.T, path string) windows.Handle {
	t.Helper()
	command := fixtureCommand(t.Context(), path, "hold")
	pipe, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = command.Process.Kill(); _ = command.Wait() })
	ready := make(chan error, 1)
	go func() {
		text, err := bufio.NewReader(pipe).ReadString('\n')
		if err == nil && strings.TrimSpace(text) != "ready" {
			err = fmt.Errorf("unexpected readiness %q", text)
		}
		ready <- err
	}()
	select {
	case err := <-ready:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		_ = command.Process.Kill()
		<-ready
		t.Fatal("fixture did not become ready")
	}
	// #nosec G115 -- PID belongs to the child started above.
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(command.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(handle) })
	return handle
}

func TestInstallationStopPreservesAnotherInstallationAndItsCaller(t *testing.T) {
	owned, foreign := t.TempDir(), t.TempDir()
	ownedApp, foreignApp := filepath.Join(owned, "beacon.exe"), filepath.Join(foreign, "beacon.exe")
	helper := filepath.Join(owned, "beacon-cli.exe")
	for _, path := range []string{ownedApp, foreignApp, helper} {
		copyFixture(t, path)
	}
	ownedProcess, foreignProcess := heldFixture(t, ownedApp), heldFixture(t, foreignApp)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var output bytes.Buffer
	command := fixtureCommand(ctx, helper, "stop")
	command.Stdout, command.Stderr = &output, &output
	if err := command.Run(); err != nil {
		t.Fatal(err, output.String())
	}
	if !strings.Contains(output.String(), "installation stopped") {
		t.Fatal("helper did not survive its own stop", output.String())
	}
	if state, err := windows.WaitForSingleObject(ownedProcess, 0); err != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatal("owned process survived", state, err)
	}
	if state, err := windows.WaitForSingleObject(foreignProcess, 0); err != nil || state != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("another installation was stopped", state, err)
	}
}
