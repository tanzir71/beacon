//go:build !windows && !linux && !darwin

package systemmemory

import "errors"

func totalBytes() (uint64, error) {
	return 0, i18n.Errorf("platform.errorPhysicalMemoryProbeIsUnavailable")
}
