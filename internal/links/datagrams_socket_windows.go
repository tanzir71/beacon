//go:build windows

package links

import (
	"errors"
	"syscall"

	"golang.org/x/sys/windows"
)

// Broadcast discovery is intentionally shared between installations on a host.
// This option is never applied to the app's HTTP or peer transport listeners.
func reuseDiscoverySocket(_, _ string, connection syscall.RawConn) error {
	var optionError error
	err := connection.Control(func(fd uintptr) {
		optionError = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
	})
	return errors.Join(err, optionError)
}

func isDatagramTruncated(err error) bool { return errors.Is(err, windows.WSAEMSGSIZE) }
