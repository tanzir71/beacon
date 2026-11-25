//go:build !windows && !linux && !darwin

// Package autostart manages Beacon's per-user operating-system startup entry.
package autostart

import (
	"runtime"

	"github.com/tanzir71/beacon/internal/i18n"
)

func unsupportedError() error {
	return i18n.Errorf("platform.errorAutostartIsNotImplementedOn", runtime.GOOS)
}

// Enable creates or replaces the current user's Beacon startup entry.
func Enable(_ string) error {
	return unsupportedError()
}

// Disable removes the current user's Beacon startup entry.
func Disable() error {
	return nil
}

// Enabled reports the actual presence of Beacon's startup entry.
func Enabled() (bool, error) {
	return false, nil
}
