//go:build linux || darwin

package internet

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
)

type offlineQueryOutput struct {
	buffer bytes.Buffer
	limit  int
	failed bool
}

func (o *offlineQueryOutput) Write(data []byte) (int, error) {
	if len(data) > o.limit-o.buffer.Len() {
		o.failed = true
		return 0, ErrAdmission
	}
	return o.buffer.Write(data)
}

// Shipped callers use only fixed absolute local OS readers and argument vectors.
// There is no shell, inherited PATH/proxy/DYLD environment, input URL or mutable
// executable option. Cancellation kills and joins the owned process group before
// the caller can remove staging files or release its client operation.
func runOfflineQuery(ctx context.Context, limit int, executable string, args ...string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// #nosec G204 -- only private fixed-utility callers; tests use their own helper.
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
	output := offlineQueryOutput{limit: limit}
	command.Stdout, command.Stderr = &output, io.Discard
	err := command.Run()
	if err != nil || output.failed || ctx.Err() != nil {
		_ = stop() // Also retire descendants retaining a failed reader's pipe.
		var limitErr error
		if output.failed {
			limitErr = ErrAdmission
		}
		return nil, errors.Join(err, ctx.Err(), limitErr)
	}
	return output.buffer.Bytes(), nil
}
