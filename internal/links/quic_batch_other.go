//go:build !windows

package links

import (
	"net"

	"golang.org/x/net/ipv4"
)

func newQUICBatchReader(conn *net.UDPConn) quicBatchReader { return ipv4.NewPacketConn(conn) }
