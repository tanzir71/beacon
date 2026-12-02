//go:build linux

package links

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
	"golang.org/x/net/ipv4"
	"golang.org/x/sys/unix"
)

func gsoTestControl(t *testing.T, segment uint16) []byte {
	t.Helper()
	data := make([]byte, 2)
	binary.NativeEndian.PutUint16(data, segment)
	return udpTestControl(t, unix.IPPROTO_UDP, unix.UDP_SEGMENT, data)
}

func udpTestControl(t *testing.T, level, kind int32, data []byte) []byte {
	t.Helper()
	control := make([]byte, unix.CmsgSpace(len(data)))
	header := unix.Cmsghdr{Level: level, Type: kind}
	header.SetLen(unix.CmsgLen(len(data)))
	if err := binary.Write(bytes.NewBuffer(control[:0]), binary.NativeEndian, header); err != nil {
		t.Fatal(err)
	}
	copy(control[unix.CmsgLen(0):], data)
	return control
}

func TestQUICUDPSegmentMetadataIsBoundedAndUnambiguous(t *testing.T) {
	valid := gsoTestControl(t, 1200)
	for _, test := range []struct {
		name    string
		control []byte
		size    int
		invalid bool
	}{
		{"ordinary", nil, 0, false},
		{"GSO", valid, 1200, false},
		{"IP metadata", udpTestControl(t, unix.IPPROTO_IP, unix.IP_TTL, []byte{42, 0, 0, 0}), 0, false},
		{"truncated header", valid[:unix.CmsgLen(0)-1], 0, true},
		{"duplicate segment", append(append([]byte(nil), valid...), valid...), 0, true},
		{"wrong segment size", udpTestControl(t, unix.IPPROTO_UDP, unix.UDP_SEGMENT, []byte{1}), 0, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			size, err := quicUDPSegmentSize(test.control)
			if test.invalid {
				if err == nil {
					t.Fatal("malformed ancillary segmentation was accepted", size)
				}
				return
			}
			if err != nil || size != test.size {
				t.Fatal("valid native metadata changed", size, err)
			}
		})
	}
}

func TestWANQUICGSOPartialAllowancePreservesNativeDatagramsAndAncillaryData(t *testing.T) {
	ip := localOffLinkIPv4(t)
	receiver, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = receiver.Close() })
	if err := ipv4.NewPacketConn(receiver).SetControlMessage(ipv4.FlagTTL, true); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	address := receiver.LocalAddr().(*net.UDPAddr)
	allowedIP := address.AddrPort().Addr()
	g := &lanGater{allowWAN: func() bool { return true }, traffic: policy.NewTrafficBudget(),
		incomingByIP: map[netip.Addr][]*incomingAuthorization{allowedIP: {{ctx: ctx, ips: map[netip.Addr]bool{allowedIP: true}}}}}
	conn, err := g.listenQUICUDP("udp4", &net.UDPAddr{IP: ip})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	guard := conn.(*admittedQUICPackets)
	const segment = 1000
	var payload []byte
	for index := range 4 {
		payload = append(payload, bytes.Repeat([]byte{byte(index + 1)}, segment)...)
	}
	refund, available := g.traffic.Reserve(policy.Internet().SocketBytesMinute - 2*segment)
	if !available {
		t.Fatal("could not occupy another owner's allowance")
	}
	defer refund(policy.Internet().SocketBytesMinute - 2*segment)
	// x/net's ControlMessage.Marshal emits packet-info metadata, not IP_TTL.
	// Supply the standard kernel control message explicitly for this proof.
	ttl := make([]byte, 4)
	binary.NativeEndian.PutUint32(ttl, 42)
	control := append(udpTestControl(t, unix.IPPROTO_IP, unix.IP_TTL, ttl), gsoTestControl(t, segment)...)
	if n, nn, err := guard.WriteMsgUDP(payload, control, address); err != nil || n != len(payload) || nn != len(control) {
		t.Fatal("GSO shaping lost SDK write semantics", n, nn, err)
	}
	for index := range 2 {
		if err := receiver.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			t.Fatal(err)
		}
		data, oob := make([]byte, 2*segment), make([]byte, 128)
		n, nn, _, _, err := receiver.ReadMsgUDP(data, oob)
		if err != nil || n != segment || !bytes.Equal(data[:n], bytes.Repeat([]byte{byte(index + 1)}, segment)) {
			t.Fatal("funded GSO segment did not arrive intact", index, n, err)
		}
		var metadata ipv4.ControlMessage
		if err := metadata.Parse(oob[:nn]); err != nil || metadata.TTL != 42 {
			t.Fatal("GSO shaping discarded native ancillary data", metadata, err)
		}
	}
	if err := receiver.SetReadDeadline(time.Now().Add(30 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := receiver.ReadFromUDP(make([]byte, 2*segment)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("unfunded GSO segments reached native I/O", err)
	}
	if got := g.traffic.Snapshot(); got.PayloadBytes != 2*segment || got.PayloadBytes+got.PendingBytes != got.LimitBytes {
		t.Fatal("partial GSO escaped shared byte accounting", got)
	}
	cancel()
	if _, _, err := guard.WriteMsgUDP(payload[:segment], control, address); err == nil {
		t.Fatal("revoked source could still send GSO packets")
	}
}
