package links

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	libp2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	"github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/client"
	"github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/proto"
	"github.com/libp2p/go-libp2p/p2p/security/noise"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestSessionRelayForwardingSmoke(t *testing.T) {
	permission := lighthouse.NewSession()
	t.Cleanup(permission.Close)
	server := loopbackService(t, "tcp", func(context.Context, string, []byte) error {
		t.Error("forwarding entered private-message reception")
		return nil
	})
	server.opts.Lighthouse = permission
	book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), server.opts.Identity)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	server.opts.Records = book
	stopOrdinary, ordinaryDone := startTestService(t, server)
	if server.scope.relay != nil || slices.Contains(server.scope.h.Mux().Protocols(), proto.ProtoIDv2Hop) {
		t.Fatal("ordinary Run exposed relay service")
	}
	stopOrdinary()
	if err := <-ordinaryDone; err != nil {
		t.Fatal(err)
	}
	if err := permission.Enable(t.Context(), lighthouse.Relay, false); err == nil || permission.Capture().Enabled() {
		t.Fatal("relay service accepted missing specific consent")
	}
	if err := permission.Enable(t.Context(), lighthouse.Relay, true); err != nil {
		t.Fatal(err)
	}
	startTestService(t, server)
	deadline := time.Now().Add(3 * time.Second)
	for !server.LighthouseSnapshot().Active {
		if time.Now().After(deadline) {
			t.Fatal("relay service did not publish readiness", server.LighthouseSnapshot())
		}
		time.Sleep(time.Millisecond)
	}
	wire, err := server.LocalRecord(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	record, err := addressbook.Verify(wire, time.Now())
	if err != nil || !slices.Equal(record.Roles, []string{lighthouse.Relay}) {
		t.Fatal("actual relay service was not signed", record, err)
	}
	newClient := func() host.Host {
		t.Helper()
		h, err := libp2p.New(libp2p.Identity(testIdentity(t).Libp2pPrivateKey()), libp2p.ListenAddrStrings("/ip4/127.0.0.1/tcp/0"),
			libp2p.Security(noise.ID, noise.New), libp2p.ForceReachabilityPrivate(), libp2p.DisableIdentifyAddressDiscovery(), libp2p.Ping(false), libp2p.DisableMetrics())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = h.Close() })
		return h
	}
	a, c := newClient(), newClient()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	info := peer.AddrInfo{ID: server.scope.h.ID(), Addrs: server.scope.h.Addrs()}
	reservation, err := client.Reserve(ctx, c, info)
	if err != nil || reservation.Voucher == nil || reservation.LimitDuration != time.Duration(policy.RelayTransfers().LifetimeMillis)*time.Millisecond || reservation.LimitData != uint64(policy.RelayTransfers().BytesPerDirection) {
		t.Fatal("standard reservation/voucher/limits missing", reservation, err)
	}
	const echo protocol.ID = "/beacon/relay-smoke/1.0.0"
	payload := []byte("standard encrypted relay smoke")
	c.SetStreamHandler(echo, func(stream network.Stream) {
		defer func() { _ = stream.Close() }()
		data := make([]byte, len(payload))
		if _, err := io.ReadFull(stream, data); err == nil {
			_, _ = stream.Write(data)
			_, _ = io.Copy(io.Discard, stream)
		}
	})
	base, err := peer.AddrInfoToP2pAddrs(&info)
	if err != nil || len(base) == 0 {
		t.Fatal("relay address unavailable", err)
	}
	through := ma.StringCast(base[0].String() + "/p2p-circuit/p2p/" + c.ID().String())
	if err := a.Connect(ctx, peer.AddrInfo{ID: c.ID(), Addrs: []ma.Multiaddr{through}}); err != nil {
		t.Fatal("standard circuit did not connect", err)
	}
	stream, err := a.NewStream(network.WithNoDial(network.WithAllowLimitedConn(ctx, "relay smoke"), "existing relayed connection"), c.ID(), echo)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stream.Reset() }()
	_ = stream.SetDeadline(time.Now().Add(3 * time.Second))
	if !stream.Conn().Stat().Limited || !strings.Contains(stream.Conn().RemoteMultiaddr().String(), "/p2p-circuit") {
		t.Fatal("smoke silently used a direct connection")
	}
	if _, err := stream.Write(payload); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(stream, got); err != nil || !bytes.Equal(got, payload) {
		t.Fatal("relayed payload did not round trip", got, err)
	}
	facts := server.LighthouseSnapshot()
	if !facts.Valid() || !facts.Relay.Available || facts.Relay.Reservations != 1 || facts.Relay.Circuits != 1 || facts.Relay.Bytes == 0 {
		t.Fatal("actual relay ownership was not reported", facts)
	}
	if contacts, err := book.Contacts(t.Context()); err != nil || len(contacts) != 0 {
		t.Fatal("forwarding created human contacts", contacts, err)
	}
	if err := permission.DisableRole(t.Context(), lighthouse.Relay); err != nil {
		t.Fatal(err)
	}
	_ = stream.SetReadDeadline(time.Now().Add(time.Second))
	n, readErr := stream.Read(make([]byte, 1))
	var timeout net.Error
	if n != 0 || readErr == nil || errors.As(readErr, &timeout) && timeout.Timeout() || server.LighthouseSnapshot().Relay.Available {
		t.Fatal("withdrawn relay retained a live circuit", n, readErr)
	}
	if err := permission.Enable(t.Context(), lighthouse.Relay, true); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil {
		t.Fatal("smoke context expired before old-epoch check", ctx.Err())
	}
	if _, err := client.Reserve(ctx, a, info); err == nil {
		t.Fatal("old relay host borrowed a later session grant")
	}
}
