package links

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"testing"
	"time"

	ma "github.com/multiformats/go-multiaddr"
)

func localOffLinkIPv4(t *testing.T) net.IP {
	t.Helper()
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			t.Fatal(err)
		}
		for _, address := range addresses {
			prefix, err := netip.ParsePrefix(address.String())
			if err == nil && prefix.Addr().Is4() && prefix.Addr().IsGlobalUnicast() {
				return net.IP(prefix.Addr().AsSlice())
			}
		}
	}
	t.Skip("no non-loopback local IPv4 interface for the isolated off-link source fixture")
	return nil
}

func TestQUICAdmissionPrecedesStatelessReplies(t *testing.T) {
	// The service fixture permits only loopback. Binding a second socket to
	// this machine's NIC gives an off-link source without using a public host.
	offLink := localOffLinkIPv4(t)
	s := loopbackService(t, "quic-v1", nil)
	s.listenForTest = append(s.listenForTest, ma.StringCast("/ip4/"+offLink.String()+"/udp/0/quic-v1"))
	startTestService(t, s)
	s.mu.Lock()
	addresses := s.scope.h.Network().ListenAddresses()
	s.mu.Unlock()
	target := func(ip net.IP) *net.UDPAddr {
		t.Helper()
		for _, address := range addresses {
			value, _ := address.ValueForProtocol(ma.P_IP4)
			if value != ip.String() {
				continue
			}
			portText, err := address.ValueForProtocol(ma.P_UDP)
			if err != nil {
				t.Fatal(err)
			}
			port, err := strconv.Atoi(portText)
			if err != nil {
				t.Fatal(err)
			}
			return &net.UDPAddr{IP: ip, Port: port}
		}
		t.Fatal("fixture did not bind its local address", ip)
		return nil
	}
	// A valid long header with an unsupported version solicits a standard
	// version-negotiation response before a peer/TLS identity is available.
	packet := make([]byte, 1200)
	packet[0] = 0xc0
	binary.BigEndian.PutUint32(packet[1:5], 0xfaceb00c)
	packet[5], packet[14] = 8, 8
	copy(packet[6:14], "destconn")
	copy(packet[15:23], "srceconn")
	probe := func(source net.IP) (int, error) {
		t.Helper()
		conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: source})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		if _, err := conn.WriteToUDP(packet, target(source)); err != nil {
			t.Fatal(err)
		}
		if err := conn.SetReadDeadline(time.Now().Add(250 * time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		response := make([]byte, 1500)
		n, _, err := conn.ReadFromUDP(response)
		if err == nil && (n < 5 || binary.BigEndian.Uint32(response[1:5]) != 0) {
			t.Fatal("fixture did not receive a QUIC version-negotiation response", n)
		}
		return n, err
	}
	if n, err := probe(net.IPv4(127, 0, 0, 1)); err != nil || n == 0 {
		t.Fatal("allowed local QUIC fixture did not answer", n, err)
	}
	if n, err := probe(offLink); err == nil || n != 0 {
		t.Fatal("QUIC replied outside LAN policy before peer admission", n, err)
	} else {
		var timeout net.Error
		if !errors.As(err, &timeout) || !timeout.Timeout() {
			t.Fatal("off-link probe failed without proving absence of a reply", err)
		}
	}
	s.mu.Lock()
	refused := s.scope.gater.packets.refusedRead.Load()
	s.mu.Unlock()
	if refused == 0 {
		t.Fatal("off-link packet never reached admission; a timeout alone is not proof")
	}
}

func TestQUICIPv6AdmissionRetainsAuthenticatedDelivery(t *testing.T) {
	probe, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback})
	if err != nil {
		t.Skip("IPv6 loopback is unavailable", err)
	}
	if err := probe.Close(); err != nil {
		t.Fatal(err)
	}
	received := make(chan []byte, 1)
	a := loopbackService(t, "quic-v1", nil)
	b := loopbackService(t, "quic-v1", func(_ context.Context, sender string, payload []byte) error {
		if sender != a.opts.Identity.NostrPublicKey().Hex() {
			return ErrRejected
		}
		received <- append([]byte(nil), payload...)
		return nil
	})
	for _, service := range []*Service{a, b} {
		service.listenForTest = []ma.Multiaddr{ma.StringCast("/ip6/::1/udp/0/quic-v1")}
	}
	startTestService(t, a)
	startTestService(t, b)
	introduceTestPeer(t, a, b)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	payload := signedTestPayload(t, a.opts.Identity)
	if err := a.Send(ctx, b.opts.Identity.NostrPublicKey().Hex(), payload); err != nil {
		t.Fatal(err)
	}
	select {
	case actual := <-received:
		if !bytes.Equal(actual, payload) {
			t.Fatal("IPv6 QUIC packet admission changed the signed payload")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
