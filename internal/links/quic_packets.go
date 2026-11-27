package links

import (
	"io"
	"net"
	"sync/atomic"
	"syscall"

	"golang.org/x/net/ipv4"
)

// QUIC can send version negotiation, Retry and reset packets before the peer
// connection gater runs. Every UDP read/write entry point therefore applies the
// same current LAN boundary before the maintained QUIC stack can see a packet.
// The wrapper deliberately embeds only PacketConn, not UDPConn: no promoted
// native I/O method may bypass this boundary.
type quicPacketCounts struct{ refusedRead, refusedWrite atomic.Uint64 }

type quicBatchReader interface {
	ReadBatch([]ipv4.Message, int) (int, error)
}

type admittedQUICPackets struct {
	net.PacketConn
	udp   *net.UDPConn
	batch quicBatchReader
	gater *lanGater
}

func (g *lanGater) listenQUICUDP(network string, address *net.UDPAddr) (net.PacketConn, error) {
	conn, err := net.ListenUDP(network, address)
	if err != nil {
		return nil, err
	}
	return &admittedQUICPackets{PacketConn: conn, udp: conn, batch: newQUICBatchReader(conn), gater: g}, nil
}

func (c *admittedQUICPackets) permits(address *net.UDPAddr) bool {
	return address != nil && address.Port > 0 && address.Port <= 65535 && address.Zone == "" && c.gater.onLinkIP(address.AddrPort().Addr().Unmap())
}

func (c *admittedQUICPackets) ReadFrom(buffer []byte) (int, net.Addr, error) {
	n, _, _, address, err := c.ReadMsgUDP(buffer, nil)
	return n, address, err
}

func (c *admittedQUICPackets) ReadMsgUDP(buffer, oob []byte) (int, int, int, *net.UDPAddr, error) {
	for {
		n, nn, flags, address, err := c.udp.ReadMsgUDP(buffer, oob)
		if err != nil || c.permits(address) {
			return n, nn, flags, address, err
		}
		c.gater.packets.refusedRead.Add(1)
	}
}

func (c *admittedQUICPackets) WriteTo(buffer []byte, address net.Addr) (int, error) {
	remote, ok := address.(*net.UDPAddr)
	if !ok || !c.permits(remote) {
		c.gater.packets.refusedWrite.Add(1)
		return 0, errLANOnly
	}
	return c.udp.WriteTo(buffer, remote)
}

func (c *admittedQUICPackets) WriteMsgUDP(buffer, oob []byte, address *net.UDPAddr) (int, int, error) {
	if !c.permits(address) {
		c.gater.packets.refusedWrite.Add(1)
		return 0, 0, errLANOnly
	}
	return c.udp.WriteMsgUDP(buffer, oob, address)
}

// ReadBatch must be implemented explicitly. Otherwise quic-go's OOB adapter
// unwraps SyscallConn and reads directly through x/net, bypassing ReadMsgUDP.
// Retain each caller buffer in its original slot when compacting admitted data;
// quic-go separately owns the packet-buffer pool corresponding to those slots.
func (c *admittedQUICPackets) ReadBatch(messages []ipv4.Message, flags int) (int, error) {
	if len(messages) == 0 {
		return 0, nil
	}
	for {
		n, err := c.batch.ReadBatch(messages, flags)
		if err != nil && n <= 0 {
			return 0, err
		}
		if n < 0 || n > len(messages) {
			return 0, io.ErrShortBuffer
		}
		kept := 0
		for index := range messages {
			if index == n {
				break
			}
			message := &messages[index]
			address, ok := message.Addr.(*net.UDPAddr)
			if !ok || !c.permits(address) {
				c.gater.packets.refusedRead.Add(1)
				continue
			}
			if index != kept {
				destination := &messages[kept]
				if copyPacketBuffers(destination.Buffers, message.Buffers, message.N) != message.N || len(destination.OOB) < message.NN {
					return kept, io.ErrShortBuffer
				}
				copy(destination.OOB, message.OOB[:message.NN])
				destination.N, destination.NN, destination.Flags, destination.Addr = message.N, message.NN, message.Flags, message.Addr
			}
			kept++
		}
		if kept > 0 || err != nil || n == 0 {
			return kept, err
		}
	}
}

func copyPacketBuffers(destination, source [][]byte, size int) int {
	original := size
	var sourceOffset, destinationOffset int
	for size > 0 && len(source) > 0 && len(destination) > 0 {
		n := copy(destination[0][destinationOffset:], source[0][sourceOffset:sourceOffset+min(size, len(source[0])-sourceOffset)])
		size, sourceOffset, destinationOffset = size-n, sourceOffset+n, destinationOffset+n
		if sourceOffset == len(source[0]) {
			source, sourceOffset = source[1:], 0
		}
		if destinationOffset == len(destination[0]) {
			destination, destinationOffset = destination[1:], 0
		}
	}
	return original - size
}

// These methods preserve the SDK's socket options, ECN/GSO and buffer handling.
// The SDK's actual I/O still enters the explicit guarded methods above.
func (c *admittedQUICPackets) SyscallConn() (syscall.RawConn, error) { return c.udp.SyscallConn() }
func (c *admittedQUICPackets) SetReadBuffer(size int) error          { return c.udp.SetReadBuffer(size) }
func (c *admittedQUICPackets) SetWriteBuffer(size int) error         { return c.udp.SetWriteBuffer(size) }
