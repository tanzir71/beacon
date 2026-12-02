package links

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	"github.com/libp2p/go-libp2p/p2p/protocol/autonatv2"
	"github.com/libp2p/go-libp2p/p2p/protocol/identify"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
)

type observationServingHost struct {
	host.Host
	dialer *observationDialer
}

func (h *observationServingHost) SetStreamHandler(id protocol.ID, handler network.StreamHandler) {
	if id == autonatv2.DialProtocol {
		handler = h.dialer.guard(handler)
	}
	h.Host.SetStreamHandler(id, handler)
}

type observationNoDialHost struct{ host.Host }

func (observationNoDialHost) Close() error                                 { return nil }
func (observationNoDialHost) Connect(context.Context, peer.AddrInfo) error { return ErrNoIntroduction }

func TestStandardAutoNATCallbackUsesOnlyCurrentSignedAddressAndSharedNativeGuards(t *testing.T) {
	ip := localOffLinkIPv4(t).String()
	for _, protocolName := range []string{"tcp", "quic-v1"} {
		for _, signedTarget := range []bool{false, true} {
			name := "unsigned-address"
			if signedTarget {
				name = "signed-address"
			}
			t.Run(protocolName+"/"+name, func(t *testing.T) {
				a, b := loopbackService(t, protocolName, nil), loopbackService(t, protocolName, nil)
				permission := lighthouse.NewSession()
				t.Cleanup(permission.Close)
				for _, role := range []string{lighthouse.Rendezvous, lighthouse.Observation} {
					if err := permission.Enable(t.Context(), role, true); err != nil {
						t.Fatal(err)
					}
				}
				b.opts.Lighthouse = permission
				books := make([]*incomingBookFixture, 2)
				for index, service := range []*Service{a, b} {
					book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), service.opts.Identity)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = book.Close() })
					books[index] = &incomingBookFixture{Book: book}
					service.opts.Records = books[index]
					service.opts.AllowWAN = func() bool { return true }
					service.opts.AllowOutbound = func() bool { return false }
					startTestService(t, service)
				}
				books[0].allowed = b.opts.Identity.NostrPublicKey().Hex()
				aAddress, bAddress := listenWANTestAddress(t, a, protocolName, ip), listenWANTestAddress(t, b, protocolName, ip)
				now := time.Now()
				aWire, bWire := routeRecord(t, a, []string{aAddress}, now), routeRecord(t, b, []string{bAddress}, now)
				if _, err := books[0].Import(t.Context(), bWire, now); err != nil {
					t.Fatal(err)
				}
				if _, err := books[1].Import(t.Context(), aWire, now); err != nil {
					t.Fatal(err)
				}
				if err := a.refreshIngress(t.Context(), a.scope, [][]byte{bWire}, now); err != nil {
					t.Fatal(err)
				}
				dialer, err := newObservationDialer(b, b.scope)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = dialer.Close() })
				if len(dialer.Host.Network().ListenAddresses()) != 0 {
					t.Fatal("callback-only host started a listener")
				}
				for _, advertised := range dialer.Host.Mux().Protocols() {
					if advertised == identify.ID || advertised == identify.IDPush {
						t.Fatal("callback-only host started redundant Identify work", advertised)
					}
				}
				if dialer.Network().CanDial(a.opts.Identity.PeerID(), ma.StringCast(aAddress)) || dialer.Connect(t.Context(), peer.AddrInfo{ID: a.opts.Identity.PeerID()}) == nil {
					t.Fatal("callback host dialled without an admitted signed request")
				}
				server, err := autonatv2.New(dialer, autonatv2.AllowPrivateAddrs, autonatv2.WithServerRateLimit(16, 4, 1, 1))
				if err != nil {
					t.Fatal(err)
				}
				if err := server.Start(&observationServingHost{Host: b.scope.h, dialer: dialer}); err != nil {
					server.Close()
					t.Fatal(err)
				}
				t.Cleanup(server.Close)
				client, err := autonatv2.New(observationNoDialHost{a.scope.h}, autonatv2.AllowPrivateAddrs)
				if err != nil {
					t.Fatal(err)
				}
				if err := client.Start(a.scope.h); err != nil {
					client.Close()
					t.Fatal(err)
				}
				t.Cleanup(client.Close)
				receipt, err := books[0].ReserveDial(t.Context(), bWire, now)
				if err != nil || !receipt.Granted() {
					t.Fatal("missing signed server introduction", err)
				}
				info, _, _, err := recordIntroduction(bWire, now)
				if err != nil {
					t.Fatal(err)
				}
				if err := a.introduceWithRecord(t.Context(), a.scope, info, false, bWire, receipt); err != nil {
					t.Fatal(err)
				}
				callback, _ := ma.SplitLast(ma.StringCast(aAddress))
				if !signedTarget {
					if protocolName == "tcp" {
						callback = ma.StringCast("/ip4/" + ip + "/tcp/1")
					} else {
						callback = ma.StringCast("/ip4/" + ip + "/udp/1/quic-v1")
					}
				}
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				var result autonatv2.Result
				for {
					result, err = client.GetReachability(ctx, []autonatv2.Request{{Addr: callback}})
					if !errors.Is(err, autonatv2.ErrNoPeers) || ctx.Err() != nil {
						break
					}
					time.Sleep(time.Millisecond)
				}
				if err != nil {
					t.Fatal("standard AutoNAT exchange failed", err)
				}
				if signedTarget {
					if result.AllAddrsRefused || result.Reachability != network.ReachabilityPublic || !result.Addr.Equal(callback) {
						t.Fatal("real signed callback was not verified", result)
					}
				} else if !result.AllAddrsRefused {
					t.Fatal("unsigned callback address gained dial authority", result)
				}
				budget, err := books[1].WANBudget(t.Context(), time.Now())
				if err != nil || signedTarget && budget.AdmittedHour != 1 || !signedTarget && budget.AdmittedHour != 0 {
					t.Fatal("callback bypassed signed destination accounting", budget, err)
				}
				dialer.g.mu.Lock()
				counts := dialer.g.sourceCounts
				dialer.g.mu.Unlock()
				if signedTarget && counts.SignedRecord != 1 || !signedTarget && counts.SignedRecord != 0 {
					t.Fatal("callback lost exact native provenance", counts)
				}
				for _, service := range []*Service{a, b} {
					if traffic := service.opts.Traffic.Snapshot(); traffic.PayloadBytes <= 0 || traffic.PayloadBytes+traffic.PendingBytes > traffic.LimitBytes {
						t.Fatal("callback escaped shared encrypted byte allowance", traffic)
					}
				}
				server.Close() // Its borrowed manager must leave the main host usable.
				if err := a.refreshPeerEvidence(t.Context(), a.scope, a.scope.h.Network().ConnsToPeer(b.opts.Identity.PeerID())[0]); err != nil {
					t.Fatal("child close broke the primary resource owner", err)
				}
			})
		}
	}
}

func TestObservationDialerCannotBorrowALaterPermissionForAnOldHost(t *testing.T) {
	permission := lighthouse.NewSession()
	t.Cleanup(permission.Close)
	if err := permission.Enable(t.Context(), lighthouse.Rendezvous, true); err != nil {
		t.Fatal(err)
	}
	service := loopbackService(t, "tcp", nil)
	book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), service.opts.Identity)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	service.opts.Records, service.opts.Lighthouse = book, permission
	service.opts.AllowWAN = func() bool { return true }
	startTestService(t, service)
	old := service.scope
	if err := permission.Enable(t.Context(), lighthouse.Observation, true); err != nil {
		t.Fatal(err)
	}
	dialer, err := newObservationDialer(service, old)
	if dialer != nil {
		_ = dialer.Close()
	}
	if err == nil {
		t.Fatal("old native host borrowed a later observation permission before joining")
	}
}
