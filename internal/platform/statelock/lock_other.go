//go:build !windows && !linux && !darwin

package statelock

import "os"

// Managed state fails closed on platforms without an ownership implementation.
func lockFile(*os.File) error { return ErrBusy }
