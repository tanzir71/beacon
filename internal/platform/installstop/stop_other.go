//go:build !windows

package installstop

import (
	"context"

	"github.com/tanzir71/beacon/internal/i18n"
)

// Stop is reserved for the Windows installer maintenance entry point.
func Stop(context.Context) error { return i18n.Errorf("platform.errorStopInstallationWindowsOnly") }
