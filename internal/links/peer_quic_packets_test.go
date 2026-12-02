package links

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
	"golang.org/x/net/ipv4"
)

func wanPacketGuard(t *testing.T, ip net.IP) (*admittedQUICPackets, *lanGater, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	address, valid := netip.AddrFromSlice(ip)
	if !valid {
		t.Fatal("invalid fixture IP")
	}
	address = address.Unmap()
	g := &lanGater{allowWAN: func() bool { return true }, traffic: policy.NewTrafficBudget(),
		incomingByIP: map[netip.Addr][]*incomingAuthorization{address: {{ctx: ctx, ips: map[netip.Addr]bool{address: true}}}}}
	conn, err := g.listenQUICUDP("udp4", &net.UDPAddr{IP: net.IPv4zero})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn.(*admittedQUICPackets), g, cancel
}

func packetTestSocket(t *testing.T, ip net.IP) *net.UDPConn {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func readGuardedPacket(guard *admittedQUICPackets, method string) (string, error) {
	data := make([]byte, 128)
	var n int
	var err error
	switch method {
	case "oob":
		n, _, _, _, err = guard.ReadMsgUDP(data, make([]byte, 128))
	case "batch":
		messages := []ipv4.Message{{Buffers: [][]byte{data}, OOB: make([]byte, 128)}}
		_, err = guard.ReadBatch(messages, 0)
		n = messages[0].N
	default:
		n, _, err = guard.ReadFrom(data)
	}
	if err != nil {
		return "", err
	}
	return string(data[:n]), nil
}

func TestWANQUICReadEntryPointsKeepLANUsableDuringExhaustionAndSourceRevocation(t *testing.T) {
	ip := localOffLinkIPv4(t)
	for _, method := range []string{"read", "oob", "batch"} {
		t.Run(method, func(t *testing.T) {
			guard, g, revoke := wanPacketGuard(t, ip)
			wide, lan := packetTestSocket(t, ip), packetTestSocket(t, net.IPv4(127, 0, 0, 1))
			port := guard.LocalAddr().(*net.UDPAddr).Port
			send := func(conn *net.UDPConn, destination net.IP, text string) {
				t.Helper()
				if _, err := conn.WriteToUDP([]byte(text), &net.UDPAddr{IP: destination, Port: port}); err != nil {
					t.Fatal(err)
				}
			}
			refund, ok := g.traffic.Reserve(policy.Internet().SocketBytesMinute)
			if !ok {
				t.Fatal("could not occupy shared WAN allowance")
			}
			defer refund(policy.Internet().SocketBytesMinute)
			for range 4 {
				send(wide, ip, "unfunded WAN")
			}
			send(lan, net.IPv4(127, 0, 0, 1), "LAN still answers")
			if err := guard.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
				t.Fatal(err)
			}
			if text, err := readGuardedPacket(guard, method); err != nil || text != "LAN still answers" {
				t.Fatal("exhausted WAN allowance blocked or substituted LAN traffic", text, err)
			}
			if got := g.traffic.Snapshot(); got.PayloadBytes != 0 || got.PendingBytes != got.LimitBytes {
				t.Fatal("unfunded arrivals escaped shared accounting", got)
			}
			refund(policy.Internet().SocketBytesMinute)
			send(wide, ip, "funded WAN")
			if text, err := readGuardedPacket(guard, method); err != nil || text != "funded WAN" {
				t.Fatal("refunded allowance did not admit a live signed source", text, err)
			}
			if got := g.traffic.Snapshot(); got.PayloadBytes != len("funded WAN") {
				t.Fatal("admitted native datagram was not charged", got)
			}
			revoke()
			send(wide, ip, "revoked WAN")
			send(lan, net.IPv4(127, 0, 0, 1), "LAN after revocation")
			if text, err := readGuardedPacket(guard, method); err != nil || text != "LAN after revocation" {
				t.Fatal("revoked source reached the SDK or poisoned LAN reads", text, err)
			}
			if got := g.traffic.Snapshot(); got.PayloadBytes != len("funded WAN") {
				t.Fatal("revoked packet consumed a replacement source allowance", got)
			}
		})
	}
}

func TestWANQUICWriteEntryPointsShapeBeforeNativeIOAndKeepLANUsable(t *testing.T) {
	ip := localOffLinkIPv4(t)
	guard, g, revoke := wanPacketGuard(t, ip)
	wide, lan := packetTestSocket(t, ip), packetTestSocket(t, net.IPv4(127, 0, 0, 1))
	refund, ok := g.traffic.Reserve(policy.Internet().SocketBytesMinute)
	if !ok {
		t.Fatal("could not occupy shared allowance")
	}
	defer refund(policy.Internet().SocketBytesMinute)
	payload := []byte("datagram")
	if n, err := guard.WriteTo(payload, wide.LocalAddr()); n != len(payload) || err != nil {
		t.Fatal("shaping changed ordinary UDP loss semantics", n, err)
	}
	if n, nn, err := guard.WriteMsgUDP(payload, nil, wide.LocalAddr().(*net.UDPAddr)); n != len(payload) || nn != 0 || err != nil {
		t.Fatal("shaping changed OOB UDP loss semantics", n, nn, err)
	}
	if err := wide.SetReadDeadline(time.Now().Add(30 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := wide.ReadFromUDP(make([]byte, 128)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("unfunded writes reached native UDP", err)
	}
	if _, err := guard.WriteTo(payload, lan.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	if err := lan.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if n, _, err := lan.ReadFromUDP(make([]byte, 128)); err != nil || n != len(payload) {
		t.Fatal("WAN shaping blocked LAN writes on the shared socket", n, err)
	}
	refund(policy.Internet().SocketBytesMinute)
	revoke()
	if _, err := guard.WriteTo(payload, wide.LocalAddr()); err == nil {
		t.Fatal("revoked source could still write")
	}
	if _, _, err := guard.WriteMsgUDP(payload, nil, wide.LocalAddr().(*net.UDPAddr)); err == nil {
		t.Fatal("revoked source could still write ancillary packets")
	}
	if got := g.traffic.Snapshot(); got.PayloadBytes != 0 || got.PendingBytes != 0 {
		t.Fatal("loss or source refusal was charged as native I/O", got)
	}
}
