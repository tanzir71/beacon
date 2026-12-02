//go:build !linux

package links

// The pinned QUIC SDK supplies UDP_SEGMENT metadata only on Linux.
func quicUDPSegmentSize([]byte) (int, error) { return 0, nil }
