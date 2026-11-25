//go:build !windows

package links

import (
	"errors"
	"syscall"
)

func reuseDiscoverySocket(_, _ string, connection syscall.RawConn) error {
	var optionError error
	err := connection.Control(func(fd uintptr) {
		optionError = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
	}) // #nosec G115 -- OS-provided descriptor, not an input integer.
	return errors.Join(err, optionError)
}

func isDatagramTruncated(err error) bool { return errors.Is(err, syscall.EMSGSIZE) }
