//go:build windows

package links

import (
	"errors"

	"golang.org/x/sys/windows"
)

func reachNetworkErrno(err error) bool {
	// Go's portable syscall.ECONNREFUSED is an application errno on Windows,
	// not the Winsock error returned by a real native connect.
	return errors.Is(err, windows.WSAECONNREFUSED) || errors.Is(err, windows.WSAECONNRESET) || errors.Is(err, windows.WSAENETUNREACH) || errors.Is(err, windows.WSAEHOSTUNREACH)
}
