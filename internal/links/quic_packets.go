package links

import (
	"io"
	"net"
	"net/netip"
	"sync/atomic"
	"syscall"

	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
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
	return address != nil && address.Port > 0 && address.Port <= 65535 && address.Zone == "" && c.gater.onLinkIP(address.AddrPort().Addr().Unmap()) && (c.gater.ordinaryLANAllowed() || c.gater.mailboxLANPacket(netip.AddrPortFrom(address.AddrPort().Addr().Unmap(), uint16(address.Port))))
}

// The maintained SDK prefers the owned unicast listener for its chosen source
// IP. A Beacon-only dial may not borrow a wildcard or another interface's socket.
// This check runs before source/destination admission and before every raw write.
func (c *admittedQUICPackets) nativeLocalRoute(address *net.UDPAddr) bool {
	if address == nil {
		return false
	}
	endpoint := address.AddrPort()
	if endpoint.Addr().Is4In6() {
		endpoint = netip.AddrPortFrom(endpoint.Addr().Unmap(), endpoint.Port())
	}
	c.gater.mu.Lock()
	session := c.gater.outgoing[peerSocketKey{endpoint, ma.P_QUIC_V1}]
	c.gater.mu.Unlock()
	if session == nil {
		return true
	}
	if session.pending != nil {
		return c.localIP() == session.pending.localIP
	}
	if session.bootstrap != nil {
		if source := session.source.Load(); source != nil {
			if native := source.native.Load(); native != nil {
				local, _, valid := policy.DirectEndpoint(native.conn.LocalMultiaddr())
				return valid && c.localIP() == local.Addr()
			}
		}
	}
	return true
}

func (c *admittedQUICPackets) localIP() netip.Addr {
	if local, ok := c.udp.LocalAddr().(*net.UDPAddr); ok {
		if ip, valid := netip.AddrFromSlice(local.IP); valid {
			return ip.Unmap()
		}
	}
	return netip.Addr{}
}

func (c *admittedQUICPackets) ReadFrom(buffer []byte) (int, net.Addr, error) {
	n, _, _, address, err := c.ReadMsgUDP(buffer, nil)
	return n, address, err
}

func (c *admittedQUICPackets) ReadMsgUDP(buffer, oob []byte) (int, int, int, *net.UDPAddr, error) {
	for {
		n, nn, flags, address, err := c.udp.ReadMsgUDP(buffer, oob)
		if err != nil || c.admitRead(address, n) {
			return n, nn, flags, address, err
		}
		c.gater.packets.refusedRead.Add(1)
	}
}

func (c *admittedQUICPackets) WriteTo(buffer []byte, address net.Addr) (int, error) {
	remote, ok := address.(*net.UDPAddr)
	if !ok || remote == nil {
		c.gater.packets.refusedWrite.Add(1)
		return 0, errLANOnly
	}
	if c.permits(remote) {
		return c.udp.WriteTo(buffer, remote)
	}
	if !c.nativeLocalRoute(remote) {
		return 0, ErrDialPolicy
	}
	source, admitted := c.gater.quicPacketSource(remote, true, c.localIP())
	if !admitted || source.ctx.Err() != nil {
		c.gater.packets.refusedWrite.Add(1)
		if !c.gater.anyWANAllowed() {
			return 0, errLANOnly
		}
		return 0, ErrNoIntroduction
	}
	finish, available := source.reserveTraffic(c.gater.traffic, len(buffer))
	if !available {
		if source.attempt != nil {
			source.attempt.localShaping.Store(true)
		}
		// UDP shaping is loss, never a blocked shared socket. QUIC owns
		// retransmission; accepting a packet here is not device delivery.
		return len(buffer), nil
	}
	if !c.gater.packetSourceAllowed(source) {
		finish(len(buffer))
		return 0, ErrDialPolicy
	}
	n, err := c.udp.WriteTo(buffer, remote)
	if n > 0 && source.attempt != nil {
		source.attempt.networkIO.Store(true)
	}
	finish(len(buffer) - n)
	return n, err
}

func (c *admittedQUICPackets) WriteMsgUDP(buffer, oob []byte, address *net.UDPAddr) (int, int, error) {
	if c.permits(address) {
		return c.udp.WriteMsgUDP(buffer, oob, address)
	}
	if !c.nativeLocalRoute(address) {
		return 0, 0, ErrDialPolicy
	}
	segment, err := quicUDPSegmentSize(oob)
	if err != nil {
		return 0, 0, err
	}
	source, admitted := c.gater.quicPacketSource(address, true, c.localIP())
	if !admitted || source.ctx.Err() != nil {
		c.gater.packets.refusedWrite.Add(1)
		if !c.gater.anyWANAllowed() {
			return 0, 0, errLANOnly
		}
		return 0, 0, ErrNoIntroduction
	}
	finish, available := source.reserveTraffic(c.gater.traffic, len(buffer))
	if !available {
		if segment > 0 && len(buffer) > segment {
			return c.writeWANQUICSegments(buffer, oob, address, source, segment)
		}
		if source.attempt != nil {
			source.attempt.localShaping.Store(true)
		}
		return len(buffer), len(oob), nil
	}
	if !c.gater.packetSourceAllowed(source) {
		finish(len(buffer))
		return 0, 0, ErrDialPolicy
	}
	n, nn, err := c.udp.WriteMsgUDP(buffer, oob, address)
	if n > 0 && source.attempt != nil {
		source.attempt.networkIO.Store(true)
	}
	finish(len(buffer) - n)
	return n, nn, err
}

func (c *admittedQUICPackets) writeWANQUICSegments(buffer, oob []byte, address *net.UDPAddr, source *peerSocketSource, segment int) (int, int, error) {
	consumed := 0
	for len(buffer) > 0 {
		if !c.gater.packetSourceAllowed(source) {
			return consumed, 0, ErrDialPolicy
		}
		size := min(segment, len(buffer))
		finish, available := source.reserveTraffic(c.gater.traffic, size)
		if available {
			if !c.gater.packetSourceAllowed(source) {
				finish(size)
				return consumed, 0, ErrDialPolicy
			}
			n, nn, err := c.udp.WriteMsgUDP(buffer[:size], oob, address)
			if n > 0 && source.attempt != nil {
				source.attempt.networkIO.Store(true)
			}
			finish(size - max(0, n))
			if err != nil {
				return consumed + max(0, n), nn, err
			}
			if n != size {
				return consumed + max(0, n), nn, io.ErrShortWrite
			}
		} else if source.attempt != nil {
			source.attempt.localShaping.Store(true)
		}
		// Unfunded datagrams are loss, as for an ordinary UDP write. Native I/O
		// receives only complete funded segments with unchanged ECN/IP metadata.
		consumed += size
		buffer = buffer[size:]
	}
	return consumed, len(oob), nil
}

func (c *admittedQUICPackets) admitRead(address *net.UDPAddr, size int) bool {
	if c.permits(address) {
		return true
	}
	if !c.nativeLocalRoute(address) {
		return false
	}
	source, admitted := c.gater.quicPacketSource(address, false, c.localIP())
	if !admitted || source.ctx.Err() != nil {
		return false
	}
	finish, available := source.reserveTraffic(c.gater.traffic, size)
	if !available {
		if source.attempt != nil {
			source.attempt.localShaping.Store(true)
		}
		return false
	}
	// The datagram has completed native receive, but cannot reach the SDK
	// unless its exact live source and shared ingress allowance admit it.
	finish(0)
	return c.gater.packetSourceAllowed(source)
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
			if !ok || !c.admitRead(address, message.N) {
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
