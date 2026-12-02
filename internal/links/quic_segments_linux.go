//go:build linux

package links

import (
	"encoding/binary"

	"golang.org/x/sys/unix"
)

// UDP_SEGMENT is kernel metadata from the maintained QUIC stack. Preserve all
// ancillary bytes on native writes; inspect only the standard segment boundary.
func quicUDPSegmentSize(control []byte) (int, error) {
	if len(control) > 0 && len(control) < unix.CmsgLen(0) {
		return 0, unix.EINVAL
	}
	messages, err := unix.ParseSocketControlMessage(control)
	if err != nil {
		return 0, err
	}
	size, seen := 0, false
	for _, message := range messages {
		if message.Header.Level != unix.IPPROTO_UDP || message.Header.Type != unix.UDP_SEGMENT {
			continue
		}
		if seen || len(message.Data) != 2 {
			return 0, unix.EINVAL
		}
		size, seen = int(binary.NativeEndian.Uint16(message.Data)), true
	}
	return size, nil
}
