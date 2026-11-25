//go:build darwin

// Package autostart manages Beacon's per-user launch agent.
package autostart

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
)

const launchAgentFileName = launchAgentLabel + ".plist"

// Enable writes, loads, and starts the current user's Beacon LaunchAgent.
func Enable(executable string) error {
	path, err := launchAgentPath()
	if err != nil {
		return err
	}
	domain := launchAgentDomain()
	target := domain + "/" + launchAgentLabel
	if output, err := runLaunchctl("bootout", target); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			return launchctlError(i18n.NewNotice("notice.autostartReplaceTheExistingLaunchAgent"), output, err)
		}
	}
	if err := writeLaunchAgent(path, makeLaunchAgent(executable)); err != nil {
		return err
	}
	if output, err := runLaunchctl("bootstrap", domain, path); err != nil {
		return launchctlError(i18n.NewNotice("notice.autostartLoadTheLaunchAgent"), output, err)
	}
	if output, err := runLaunchctl("kickstart", "-k", target); err != nil {
		return launchctlError(i18n.NewNotice("notice.autostartStartTheLaunchAgent"), output, err)
	}
	return verifyEnabled(i18n.NewNotice("notice.autostartLaunchAgent"), Enabled)
}

// Disable unloads and removes the current user's Beacon LaunchAgent.
func Disable() error {
	path, err := launchAgentPath()
	if err != nil {
		return err
	}
	target := launchAgentDomain() + "/" + launchAgentLabel
	if output, err := runLaunchctl("bootout", target); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			return launchctlError(i18n.NewNotice("notice.autostartUnloadTheLaunchAgent"), output, err)
		}
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("platform.errorRemoveLaunchAgent", err)
	}
	return nil
}

// Enabled asks launchd whether the current user's Beacon agent is loaded.
func Enabled() (bool, error) {
	target := launchAgentDomain() + "/" + launchAgentLabel
	output, err := runLaunchctl("print", target)
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return false, nil
	}
	return false, launchctlError(i18n.NewNotice("notice.autostartQueryTheLaunchAgent"), output, err)
}

func launchAgentPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", i18n.Errorf("platform.errorFindTheHomeFolder", err)
	}
	return filepath.Join(home, "Library", "LaunchAgents", launchAgentFileName), nil
}

func launchAgentDomain() string {
	return fmt.Sprintf("gui/%d", syscall.Getuid())
}

func writeLaunchAgent(path string, data []byte) error {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return i18n.Errorf("platform.errorCreateLaunchAgentsDirectory", err)
	}
	temporary, err := os.CreateTemp(directory, ".beacon-agent-*.plist")
	if err != nil {
		return i18n.Errorf("platform.errorCreateTemporaryLaunchAgent", err)
	}
	temporaryPath := temporary.Name()
	defer func() {
		_ = os.Remove(temporaryPath)
	}()
	if err := temporary.Chmod(0o644); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("platform.errorSetLaunchAgentPermissions", err)
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("platform.errorWriteLaunchAgent", err)
	}
	if err := temporary.Close(); err != nil {
		return i18n.Errorf("platform.errorCloseLaunchAgent", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return i18n.Errorf("platform.errorInstallLaunchAgent", err)
	}
	return nil
}

func runLaunchctl(arguments ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// #nosec G204 -- executable and arguments are fixed package-controlled launchd operations.
	command := exec.CommandContext(ctx, "launchctl", arguments...)
	output, err := command.CombinedOutput()
	if ctx.Err() != nil {
		return output, i18n.Errorf("platform.errorLaunchctlTimedOut", ctx.Err())
	}
	return output, err
}

func launchctlError(action any, output []byte, err error) error {
	detail := strings.TrimSpace(string(output))
	if detail == "" {
		return i18n.Errorf("platform.errorContext", action, err)
	}
	return i18n.Errorf("platform.errorContextWithOutput", action, err, detail)
}
