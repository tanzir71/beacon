package identity

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	libp2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/control"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/muxer/yamux"
	"github.com/libp2p/go-libp2p/p2p/security/noise"
	quic "github.com/libp2p/go-libp2p/p2p/transport/quic"
	"github.com/libp2p/go-libp2p/p2p/transport/tcp"
	ma "github.com/multiformats/go-multiaddr"
)

// This guard turns any accidental non-loopback dial into a test failure, even
// if a future library default starts trying optional network services.
type loopbackOnlyGater struct {
	mu       sync.Mutex
	dials    int
	external []string
}

func (g *loopbackOnlyGater) InterceptPeerDial(peer.ID) bool { return true }
func (g *loopbackOnlyGater) InterceptAddrDial(_ peer.ID, addr ma.Multiaddr) bool {
	ip, err := addr.ValueForProtocol(ma.P_IP4)
	allowed := err == nil && net.ParseIP(ip).IsLoopback()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.dials++
	if !allowed {
		g.external = append(g.external, addr.String())
	}
	return allowed
}
func (g *loopbackOnlyGater) InterceptAccept(network.ConnMultiaddrs) bool { return true }
func (g *loopbackOnlyGater) InterceptSecured(network.Direction, peer.ID, network.ConnMultiaddrs) bool {
	return true
}
func (g *loopbackOnlyGater) InterceptUpgraded(network.Conn) (bool, control.DisconnectReason) {
	return true, 0
}

func newS1Host(t *testing.T, id *Identity, transport string, gater *loopbackOnlyGater) host.Host {
	t.Helper()
	opts := []libp2p.Option{
		libp2p.Identity(id.Libp2pPrivateKey()), libp2p.NoTransports,
		libp2p.Security(noise.ID, noise.New), libp2p.Muxer(yamux.ID, yamux.DefaultTransport),
		libp2p.DisableRelay(), libp2p.DisableMetrics(), libp2p.DisableIdentifyAddressDiscovery(),
		libp2p.ConnectionGater(gater),
	}
	if transport == "quic-v1" {
		opts = append(opts, libp2p.Transport(quic.NewTransport), libp2p.ListenAddrStrings("/ip4/127.0.0.1/udp/0/quic-v1"))
	} else {
		opts = append(opts, libp2p.Transport(tcp.NewTCPTransport), libp2p.ListenAddrStrings("/ip4/127.0.0.1/tcp/0"))
	}
	h, err := libp2p.New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.Close(); err != nil {
			t.Error(err)
		}
	})
	if h.ID() != id.PeerID() {
		t.Fatal("host did not use persisted identity")
	}
	for _, addr := range h.Addrs() {
		ip, err := addr.ValueForProtocol(ma.P_IP4)
		if err != nil || !net.ParseIP(ip).IsLoopback() {
			t.Fatal("non-loopback listener", addr)
		}
	}
	return h
}

func TestS1PersistedIdentityAuthenticatedTransports(t *testing.T) {
	for _, transport := range []string{"quic-v1", "tcp"} {
		t.Run(transport, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			path := filepath.Join(t.TempDir(), "identity.key")
			before, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			// A host restart must authenticate as the same peer with a reloaded key.
			gater := &loopbackOnlyGater{}
			firstHost := newS1Host(t, before, transport, gater)
			if err := firstHost.Close(); err != nil {
				t.Fatal(err)
			}
			a, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			b := openTestIdentity(t)
			ha, hb := newS1Host(t, a, transport, gater), newS1Host(t, b, transport, gater)
			if ha.ID() != before.PeerID() {
				t.Fatal("peer ID changed across host restart")
			}
			const protocolID = "/beacon/s1-proof/1.0.0"
			result := make(chan error, 1)
			hb.SetStreamHandler(protocolID, func(s network.Stream) {
				defer func() { _ = s.Close() }()
				_ = s.SetDeadline(time.Now().Add(10 * time.Second))
				if s.Conn().RemotePeer() != a.PeerID() || s.Conn().LocalPeer() != b.PeerID() {
					result <- fmt.Errorf("receiver authenticated wrong peer IDs")
					return
				}
				var event nostr.Event
				if err := json.NewDecoder(io.LimitReader(s, 64<<10)).Decode(&event); err != nil {
					result <- err
					return
				}
				pub, err := s.Conn().RemotePublicKey().Raw()
				if err != nil {
					result <- fmt.Errorf("read authenticated transport public key: %w", err)
					return
				}
				if len(pub) != 33 || !bytes.Equal(pub[1:], event.PubKey[:]) || !event.VerifySignature() {
					result <- fmt.Errorf("event key/signature not bound to authenticated transport peer")
					return
				}
				_, err = s.Write([]byte{1})
				result <- err
			})
			if err := ha.Connect(ctx, peer.AddrInfo{ID: hb.ID(), Addrs: hb.Addrs()}); err != nil {
				t.Fatal(err)
			}
			s, err := ha.NewStream(ctx, hb.ID(), protocolID)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = s.Close() }()
			_ = s.SetDeadline(time.Now().Add(10 * time.Second))
			if s.Conn().RemotePeer() != b.PeerID() || s.Conn().LocalPeer() != a.PeerID() {
				t.Fatal("sender authenticated wrong peer IDs")
			}
			state := s.Conn().ConnState()
			if state.Transport != transport || (transport == "tcp" && state.Security != noise.ID) {
				t.Fatalf("unexpected negotiated transport/security: %+v", state)
			}
			event := nostr.Event{Kind: 1, CreatedAt: nostr.Now(), Content: "S1 over authenticated " + transport}
			if err := a.Signer().SignEvent(ctx, &event); err != nil {
				t.Fatal(err)
			}
			if err := json.NewEncoder(s).Encode(event); err != nil {
				t.Fatal(err)
			}
			ack := make([]byte, 1)
			if _, err := io.ReadFull(s, ack); err != nil || ack[0] != 1 {
				t.Fatal("signed stream proof was not acknowledged", err)
			}
			select {
			case err := <-result:
				if err != nil {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			wrong := openTestIdentity(t)
			wrongCtx, wrongCancel := context.WithTimeout(ctx, 3*time.Second)
			defer wrongCancel()
			if err := ha.Connect(wrongCtx, peer.AddrInfo{ID: wrong.PeerID(), Addrs: hb.Addrs()}); err == nil {
				t.Fatal("authenticated an address under the wrong expected peer ID")
			}
			// Stop all hosts before inspecting the complete dial audit.
			_ = ha.Close()
			_ = hb.Close()
			gater.mu.Lock()
			defer gater.mu.Unlock()
			if gater.dials == 0 || len(gater.external) != 0 {
				t.Fatalf("dial audit: %d dials, non-loopback attempts %v", gater.dials, gater.external)
			}
			t.Logf("persisted secp256k1: transport=%s security=%s authenticated IDs, signed event, wrong-ID rejection; %d loopback-only dial attempts", state.Transport, state.Security, gater.dials)
		})
	}
}
