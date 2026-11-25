//go:build linux

// Package autostart manages Beacon's per-user systemd service.
package autostart

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
)

const systemdUnitName = "beacon.service"

// Enable writes, enables, and starts the current user's Beacon service.
func Enable(executable string) error {
	path, err := systemdUnitPath()
	if err != nil {
		return err
	}
	if err := writeSystemdUnit(path, makeSystemdUnit(executable)); err != nil {
		return err
	}
	if output, err := runSystemctl("--user", "daemon-reload"); err != nil {
		return commandError(i18n.NewNotice("notice.autostartReloadTheSystemdUserManager"), output, err)
	}
	if output, err := runSystemctl("--user", "enable", "--now", systemdUnitName); err != nil {
		return commandError(i18n.NewNotice("notice.autostartEnableTheSystemdUserService"), output, err)
	}
	return verifyEnabled(i18n.NewNotice("notice.autostartSystemdUserService"), Enabled)
}

// Disable stops, disables, and removes the current user's Beacon service.
func Disable() error {
	path, err := systemdUnitPath()
	if err != nil {
		return err
	}
	output, disableErr := runSystemctl("--user", "disable", "--now", systemdUnitName)
	var exitErr *exec.ExitError
	if disableErr != nil && !errors.As(disableErr, &exitErr) {
		return commandError(i18n.NewNotice("notice.autostartDisableTheSystemdUserService"), output, disableErr)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("platform.errorRemoveSystemdUserUnit", err)
	}
	if output, err := runSystemctl("--user", "daemon-reload"); err != nil {
		return commandError(i18n.NewNotice("notice.autostartReloadTheSystemdUserManager"), output, err)
	}
	return nil
}

// Enabled asks systemd whether Beacon's current-user service is enabled.
func Enabled() (bool, error) {
	output, err := runSystemctl("--user", "is-enabled", "--quiet", systemdUnitName)
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return false, nil
	}
	return false, commandError(i18n.NewNotice("notice.autostartQueryTheSystemdUserService"), output, err)
}

func systemdUnitPath() (string, error) {
	configDirectory, err := os.UserConfigDir()
	if err != nil {
		return "", i18n.Errorf("platform.errorFindTheUserConfigurationFolder", err)
	}
	return filepath.Join(configDirectory, "systemd", "user", systemdUnitName), nil
}

func writeSystemdUnit(path string, data []byte) error {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return i18n.Errorf("platform.errorCreateSystemdUserDirectory", err)
	}
	temporary, err := os.CreateTemp(directory, ".beacon.service-*")
	if err != nil {
		return i18n.Errorf("platform.errorCreateTemporarySystemdUserUnit", err)
	}
	temporaryPath := temporary.Name()
	defer func() {
		_ = os.Remove(temporaryPath)
	}()
	if err := temporary.Chmod(0o644); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("platform.errorSetSystemdUserUnitPermissions", err)
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("platform.errorWriteSystemdUserUnit", err)
	}
	if err := temporary.Close(); err != nil {
		return i18n.Errorf("platform.errorCloseSystemdUserUnit", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return i18n.Errorf("platform.errorInstallSystemdUserUnit", err)
	}
	return nil
}

func runSystemctl(arguments ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "systemctl", arguments...) // #nosec G204 -- executable and arguments are fixed package-controlled systemd operations.
	output, err := command.CombinedOutput()
	if ctx.Err() != nil {
		return output, i18n.Errorf("platform.errorSystemctlTimedOut", ctx.Err())
	}
	return output, err
}

func commandError(action any, output []byte, err error) error {
	detail := strings.TrimSpace(string(output))
	if detail == "" {
		return i18n.Errorf("platform.errorContext", action, err)
	}
	return i18n.Errorf("platform.errorContextWithOutput", action, err, detail)
}
