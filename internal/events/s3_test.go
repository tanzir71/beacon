package events

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip77"
	"fiatjaf.com/nostr/nip77/negentropy"
	"fiatjaf.com/nostr/nip77/negentropy/storage/vector"
	libp2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/control"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/muxer/yamux"
	"github.com/libp2p/go-libp2p/p2p/security/noise"
	"github.com/libp2p/go-libp2p/p2p/transport/tcp"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/identity"
)

type s3Gater struct {
	dials     atomic.Int32
	forbidden atomic.Int32
}

func (g *s3Gater) InterceptPeerDial(peer.ID) bool { return true }
func (g *s3Gater) InterceptAddrDial(_ peer.ID, addr ma.Multiaddr) bool {
	ip, err := addr.ValueForProtocol(ma.P_IP4)
	if err != nil || !net.ParseIP(ip).IsLoopback() {
		g.forbidden.Add(1)
		return false
	}
	g.dials.Add(1)
	return true
}
func (*s3Gater) InterceptAccept(network.ConnMultiaddrs) bool { return true }
func (*s3Gater) InterceptSecured(network.Direction, peer.ID, network.ConnMultiaddrs) bool {
	return true
}
func (*s3Gater) InterceptUpgraded(network.Conn) (bool, control.DisconnectReason) { return true, 0 }

func s3Host(t *testing.T, id *identity.Identity, gater *s3Gater) host.Host {
	t.Helper()
	h, err := libp2p.New(libp2p.Identity(id.Libp2pPrivateKey()), libp2p.NoTransports,
		libp2p.Transport(tcp.NewTCPTransport), libp2p.Security(noise.ID, noise.New), libp2p.Muxer(yamux.ID, yamux.DefaultTransport),
		libp2p.ListenAddrStrings("/ip4/127.0.0.1/tcp/0"), libp2p.DisableRelay(), libp2p.DisableMetrics(),
		libp2p.DisableIdentifyAddressDiscovery(), libp2p.ConnectionGater(gater))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.Close(); err != nil {
			t.Error(err)
		}
	})
	return h
}

func s3Snapshot(t *testing.T, s *Service) (map[nostr.ID]nostr.Event, *vector.Vector) {
	t.Helper()
	payloads, err := s.WrappedEvents(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	events := make(map[nostr.ID]nostr.Event, len(payloads))
	vec := vector.New()
	for _, payload := range payloads {
		event := decodeWrap(t, payload)
		events[event.ID] = event
		vec.Insert(event.CreatedAt, event.ID)
	}
	vec.Seal()
	return events, vec
}

// S3 is a bounded real-stream spike, not a production sync scheduler. Each side
// writes while partitioned, NIP-77 discovers missing IDs over TCP/Noise, and SDK
// NIP-01 envelopes transfer only those gift wraps. Recipient imports commit
// before ACK. No common installation key or private-message plaintext is shared.
func TestS3SDKNegentropyReconcilesPartitionedStoresOverLibp2p(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	a, b := newIdentity(t), newIdentity(t)
	sa := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	sb := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, sa)
	start(t, sb)
	for i := range 2 {
		if _, err := sa.Send(ctx, b.NostrPublicKey().Hex(), fmt.Sprint("partition A ", i)); err != nil {
			t.Fatal(err)
		}
		if _, err := sb.Send(ctx, a.NostrPublicKey().Hex(), fmt.Sprint("partition B ", i)); err != nil {
			t.Fatal(err)
		}
	}
	eventsA, vecA := s3Snapshot(t, sa)
	eventsB, vecB := s3Snapshot(t, sb)
	gater := &s3Gater{}
	ha, hb := s3Host(t, a, gater), s3Host(t, b, gater)
	const protocolID = "/beacon/s3-spike/nip77/1"
	const subscriptionID = "s3-proof"
	result := make(chan error, 1)
	hb.SetStreamHandler(protocolID, func(stream network.Stream) {
		defer func() { _ = stream.Close() }()
		if err := stream.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
			result <- err
			return
		}
		result <- func() error {
			if stream.Conn().RemotePeer() != a.PeerID() {
				return errors.New("S3 authenticated wrong remote peer")
			}
			reader := bufio.NewScanner(stream)
			reader.Buffer(make([]byte, 4096), MaxPayloadBytes+1024)
			read := func() (string, error) {
				if !reader.Scan() {
					if err := reader.Err(); err != nil {
						return "", err
					}
					return "", errors.New("S3 stream ended")
				}
				return reader.Text(), nil
			}
			write := func(v interface{ MarshalJSON() ([]byte, error) }) error {
				data, err := v.MarshalJSON()
				if err != nil {
					return err
				}
				_, err = stream.Write(append(data, '\n'))
				return err
			}
			line, err := read()
			if err != nil {
				return err
			}
			open, ok := nip77.ParseNegMessage(line).(*nip77.OpenEnvelope)
			if !ok || open.SubscriptionID != subscriptionID {
				return errors.New("missing real NIP-77 OPEN")
			}
			neg := negentropy.New(vecB, 4096, false, false)
			defer neg.Abort()
			message, err := neg.Reconcile(open.Message)
			if err != nil {
				return err
			}
			if err := write(nip77.MessageEnvelope{SubscriptionID: subscriptionID, Message: message}); err != nil {
				return err
			}
			for {
				line, err = read()
				if err != nil {
					return err
				}
				envelope := nip77.ParseNegMessage(line)
				if _, ok := envelope.(*nip77.CloseEnvelope); ok {
					break
				}
				messageEnvelope, ok := envelope.(*nip77.MessageEnvelope)
				if !ok {
					return errors.New("invalid NIP-77 negotiation envelope")
				}
				message, err = neg.Reconcile(messageEnvelope.Message)
				if err != nil {
					return err
				}
				if err := write(nip77.MessageEnvelope{SubscriptionID: subscriptionID, Message: message}); err != nil {
					return err
				}
			}
			line, err = read()
			if err != nil {
				return err
			}
			envelope, err := nostr.ParseMessage(line)
			if err != nil {
				return err
			}
			req, ok := envelope.(*nostr.ReqEnvelope)
			if !ok || len(req.Filters) != 1 || len(req.Filters[0].IDs) > QueryLimit {
				return errors.New("invalid bounded missing-ID REQ")
			}
			for _, id := range req.Filters[0].IDs {
				event, ok := eventsB[id]
				if !ok {
					return errors.New("unknown missing event ID")
				}
				if err := write(nostr.EventEnvelope{SubscriptionID: &req.SubscriptionID, Event: event}); err != nil {
					return err
				}
			}
			if err := write(nostr.EOSEEnvelope{SubscriptionID: req.SubscriptionID}); err != nil {
				return err
			}
			for range len(eventsA) {
				line, err = read()
				if err != nil {
					return err
				}
				envelope, err = nostr.ParseMessage(line)
				if err != nil {
					return err
				}
				event, ok := envelope.(*nostr.EventEnvelope)
				if !ok {
					return errors.New("missing SDK EVENT")
				}
				payload, err := json.Marshal(event.Event)
				if err != nil {
					return err
				}
				if err := sb.ReceiveWrapped(ctx, payload); err != nil {
					return err
				}
				if err := write(nostr.OKEnvelope{EventID: event.ID, OK: true}); err != nil {
					return err
				}
			}
			return nil
		}()
	})
	if err := ha.Connect(ctx, peer.AddrInfo{ID: hb.ID(), Addrs: hb.Addrs()}); err != nil {
		t.Fatal(err)
	}
	stream, err := ha.NewStream(ctx, hb.ID(), protocolID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stream.Close() }()
	if err := stream.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewScanner(stream)
	reader.Buffer(make([]byte, 4096), MaxPayloadBytes+1024)
	read := func() string {
		t.Helper()
		if !reader.Scan() {
			t.Fatal("S3 read failed", reader.Err())
		}
		return reader.Text()
	}
	write := func(v interface{ MarshalJSON() ([]byte, error) }) {
		t.Helper()
		data, err := v.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := stream.Write(append(data, '\n')); err != nil {
			t.Fatal(err)
		}
	}
	neg := negentropy.New(vecA, 4096, true, true)
	defer neg.Abort()
	write(nip77.OpenEnvelope{SubscriptionID: subscriptionID, Filter: nostr.Filter{Kinds: []nostr.Kind{nostr.KindGiftWrap}}, Message: neg.Start()})
	for {
		envelope, ok := nip77.ParseNegMessage(read()).(*nip77.MessageEnvelope)
		if !ok {
			t.Fatal("not an SDK NIP-77 MESSAGE")
		}
		next, err := neg.Reconcile(envelope.Message)
		if err != nil {
			t.Fatal(err)
		}
		if next == "" {
			break
		}
		write(nip77.MessageEnvelope{SubscriptionID: subscriptionID, Message: next})
	}
	write(nip77.CloseEnvelope{SubscriptionID: subscriptionID})
	haveNots := make([]nostr.ID, 0)
	for id := range neg.HaveNots {
		haveNots = append(haveNots, id)
	}
	haves := make([]nostr.ID, 0)
	for id := range neg.Haves {
		haves = append(haves, id)
	}
	if len(haveNots) != 2 || len(haves) != 2 {
		t.Fatalf("NIP-77 did not discover both partition writes: %d/%d", len(haves), len(haveNots))
	}
	write(nostr.ReqEnvelope{SubscriptionID: subscriptionID, Filters: []nostr.Filter{{IDs: haveNots}}})
	for range len(haveNots) {
		envelope, err := nostr.ParseMessage(read())
		if err != nil {
			t.Fatal(err)
		}
		event, ok := envelope.(*nostr.EventEnvelope)
		if !ok {
			t.Fatal("missing requested EVENT")
		}
		payload, err := json.Marshal(event.Event)
		if err != nil {
			t.Fatal(err)
		}
		if err := sa.ReceiveWrapped(ctx, payload); err != nil {
			t.Fatal(err)
		}
	}
	if envelope, err := nostr.ParseMessage(read()); err != nil {
		t.Fatal(err)
	} else if _, ok := envelope.(*nostr.EOSEEnvelope); !ok {
		t.Fatal("missing EOSE")
	}
	for _, id := range haves {
		write(nostr.EventEnvelope{Event: eventsA[id]})
		envelope, err := nostr.ParseMessage(read())
		if err != nil {
			t.Fatal(err)
		}
		ack, ok := envelope.(*nostr.OKEnvelope)
		if !ok || !ack.OK || ack.EventID != id {
			t.Fatal("missing persistence ACK")
		}
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	finalA, _ := s3Snapshot(t, sa)
	finalB, _ := s3Snapshot(t, sb)
	ids := func(events map[nostr.ID]nostr.Event) []string {
		result := make([]string, 0, len(events))
		for id := range events {
			result = append(result, id.Hex())
		}
		slices.Sort(result)
		return result
	}
	if len(finalA) != 4 || !slices.Equal(ids(finalA), ids(finalB)) {
		t.Fatal("real stores did not converge to the event-ID union")
	}
	if len(messages(t, sa, b)) != 4 || len(messages(t, sb, a)) != 4 {
		t.Fatal("reconciliation duplicated or lost UI messages")
	}
	if err := ha.Close(); err != nil {
		t.Fatal(err)
	}
	if err := hb.Close(); err != nil {
		t.Fatal(err)
	}
	if gater.forbidden.Load() != 0 || gater.dials.Load() != 1 {
		t.Fatalf("S3 dial audit: %d external, %d loopback", gater.forbidden.Load(), gater.dials.Load())
	}
}
