//go:build linux || darwin

package activity

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

var errOutputLimit = errors.New("activity query output exceeded its bound")

type limitedOutput struct{ buffer bytes.Buffer }

func (o *limitedOutput) Write(data []byte) (int, error) {
	if len(data) > policy.Internet().ActivityOutputBytes-o.buffer.Len() {
		return 0, errOutputLimit
	}
	return o.buffer.Write(data)
}

// The only shipped callers name fixed absolute native executables, local Unix
// bus addresses and read-only arguments. No shell, PATH search or inherited bus
// configuration can choose a remote service. Each process owns its group.
func runNativeQuery(ctx context.Context, executable string, args ...string) ([]byte, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(policy.Internet().ActivityProbeMillis)*time.Millisecond)
	defer cancel()
	// #nosec G204 -- private callers use fixed absolute OS utilities/read-only arguments; tests use their owned helper.
	command := exec.CommandContext(ctx, executable, args...)
	command.Env = []string{"LC_ALL=C", "LANG=C"}
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stop := func() error {
		if command.Process == nil {
			return os.ErrProcessDone
		}
		err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	command.Cancel = stop
	command.WaitDelay = 100 * time.Millisecond
	var output limitedOutput
	command.Stdout, command.Stderr = &output, io.Discard
	err := command.Run()
	if err != nil {
		_ = stop() // Also retire descendants retaining a failed command's pipe.
		return nil, err
	}
	return output.buffer.Bytes(), nil
}
