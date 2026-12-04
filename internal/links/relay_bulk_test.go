package links

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestLargeSiteFileAndWebSocketThroughGuardedWANCircuitSmoke(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	relay, a, b := loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil)
	permission := lighthouse.NewSession()
	t.Cleanup(permission.Close)
	if err := permission.Enable(ctx, lighthouse.Relay, true); err != nil {
		t.Fatal(err)
	}
	relay.opts.Lighthouse = permission
	payload := bytes.Repeat([]byte("native circuit download\n"), 240000)
	b.opts.ServePeerHTTP = func(ctx context.Context, _ string, w http.ResponseWriter, r *http.Request) {
		response := w.(*peerhttp.Response)
		if r.URL.Path == "/file/" {
			if err := response.EnableFile(ctx, 192<<10); err != nil {
				t.Error(err)
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(192<<10))
			_, _ = w.Write(payload[:192<<10])
			return
		}
		if err := response.EnableSite(ctx); err != nil {
			t.Error(err)
			return
		}
		if r.URL.Path != "/ws/" {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			_, _ = w.Write(payload)
			return
		}
		conn, buffered, err := response.Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		_, _ = fmt.Fprint(buffered, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Accept: s3pPLMBiTxaQ9kYGzzhZRbK+xOo=\r\n\r\n")
		if err := buffered.Flush(); err != nil {
			return
		}
		var header [6]byte
		if _, err := io.ReadFull(buffered, header[:]); err != nil {
			return
		}
		size := int(header[1] & 127)
		if size > 125 || header[1]&128 == 0 {
			t.Error("invalid test frame")
			return
		}
		message := make([]byte, size)
		if _, err := io.ReadFull(buffered, message); err != nil {
			return
		}
		for i := range message {
			message[i] ^= header[2+i%4]
		}
		_, _ = buffered.Write(append([]byte{0x81, byte(size)}, message...))
		_ = buffered.Flush()
		<-ctx.Done() // A withdrawn circuit must cancel this original operation.
	}
	books := map[*Service]*relaySmokeBook{}
	stops, done := []context.CancelFunc{}, []<-chan error{}
	for _, service := range []*Service{relay, a, b} {
		book, err := addressbook.Open(ctx, filepath.Join(t.TempDir(), "book.db"), service.opts.Identity)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = book.Close() })
		books[service] = &relaySmokeBook{Book: book}
		service.opts.Records = books[service]
		service.opts.Traffic = policy.NewTrafficBudget()
		service.opts.AllowWAN = func() bool { return true }
		stop, finished := startTestService(t, service)
		stops, done = append(stops, stop), append(done, finished)
	}
	ip, now := localOffLinkIPv4(t).String(), time.Now()
	relayAddress := listenWANTestAddress(t, relay, "tcp", ip)
	sign := func(service *Service, addresses, roles []string, issued time.Time) []byte {
		t.Helper()
		wire, err := addressbook.Sign(ctx, service.opts.Identity, addressbook.Record{PublicKey: service.opts.Identity.NostrPublicKey().Hex(), PeerID: service.opts.Identity.PeerID().String(), Addresses: addresses, Roles: roles, IssuedAt: issued.Unix(), ExpiresAt: issued.Add(time.Hour).Unix()}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return wire
	}
	// The actual publisher includes every current listener. A separately signed
	// one-address fixture would be replaced by that legitimate record exchange,
	// correctly revoking its carrier before a reservation could be made.
	var relayWire []byte
	for deadline := time.Now().Add(4 * time.Second); ; {
		wire, err := relay.LocalRecord(ctx)
		if err == nil {
			if record, err := addressbook.Verify(wire, time.Now()); err == nil {
				for _, address := range record.Addresses {
					if address == relayAddress {
						relayWire = wire
					}
				}
			}
		}
		if relayWire != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("actual relay listener not published")
		}
		time.Sleep(5 * time.Millisecond)
	}
	for _, service := range []*Service{a, b} {
		if _, err := books[service].Import(ctx, relayWire, now); err != nil {
			t.Fatal(err)
		}
		receipt, err := books[service].Book.ReserveDial(ctx, relayWire, now)
		if err != nil || !receipt.Granted() {
			t.Fatal("relay carrier not admitted", err)
		}
		info, _, _, err := recordIntroduction(relayWire, now)
		if err != nil {
			t.Fatal(err)
		}
		// The signed record also contains its loopback listener. Select the
		// signed NIC subset so this smoke cannot borrow unmetered LAN sockets.
		direct, err := peer.AddrInfoFromString(relayAddress)
		if err != nil {
			t.Fatal(err)
		}
		info.Addrs = direct.Addrs
		if err := service.introduceWithRecord(ctx, service.scope, info, false, relayWire, receipt); err != nil {
			t.Fatal("native relay carrier", err)
		}
	}
	wait := func(label string, ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(4 * time.Second)
		for !ready() {
			if time.Now().After(deadline) {
				for i, service := range []*Service{relay, a, b} {
					owner := service.scope.relayClient
					owner.mu.Lock()
					sources := len(owner.sources)
					owner.mu.Unlock()
					t.Log("actor", i, "relay", service.LighthouseSnapshot(), "sources", sources, "traffic", service.opts.Traffic.Snapshot())
					for _, conn := range service.scope.h.Network().Conns() {
						t.Log("connection", i, conn.RemoteMultiaddr(), conn.LocalMultiaddr(), service.scope.gater.connectionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()), service.scope.gater.permitsRoute(conn.RemoteMultiaddr(), conn.LocalMultiaddr()))
					}
					if wire, err := books[service].Record(t.Context(), relay.opts.Identity.NostrPublicKey().Hex(), time.Now()); err == nil {
						if record, err := addressbook.Verify(wire, time.Now()); err == nil {
							t.Log("stored relay", i, record.Addresses, record.Roles)
						}
					}
				}
				t.Fatal(label)
			}
			select {
			case <-ctx.Done():
				t.Fatal(label, ctx.Err())
			case <-time.After(5 * time.Millisecond):
			}
		}
	}
	wait("reservations not ready", func() bool {
		return a.scope.relayClient.publicationCandidate() != nil && b.scope.relayClient.publicationCandidate() != nil
	})
	for _, service := range []*Service{relay, a, b} {
		if state := service.opts.Traffic.Snapshot(); state.ActiveTransfers != 0 {
			t.Fatal("reservation control acquired bulk owner", state)
		}
	}
	aPath := a.scope.relayClient.publicationCandidate().String() + "/p2p/" + a.scope.localID.String()
	bPath := b.scope.relayClient.publicationCandidate().String() + "/p2p/" + b.scope.localID.String()
	// Explicit circuit-only records are newer than automatic self publications;
	// no learned direct listener may silently substitute a direct test path.
	now = time.Now().Add(time.Second)
	aWire, bWire := sign(a, []string{aPath}, nil, now), sign(b, []string{bPath}, nil, now)
	if _, err := books[b].Import(ctx, aWire, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := b.refreshIngress(ctx, b.scope, [][]byte{aWire}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := books[a].Import(ctx, bWire, time.Now()); err != nil {
		t.Fatal(err)
	}
	receipt, err := books[a].Book.ReserveDial(ctx, bWire, time.Now())
	if err != nil || !receipt.Granted() {
		t.Fatal("circuit not admitted", err)
	}
	info, _, _, err := recordIntroduction(bWire, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := a.introduceWithRecord(ctx, a.scope, info, false, bWire, receipt); err != nil {
		t.Fatal("secured circuit", err)
	}
	connections := a.scope.h.Network().ConnsToPeer(b.scope.localID)
	if len(connections) != 1 || !connections[0].Stat().Limited {
		t.Fatal("direct connection substituted for circuit", connections)
	}
	public := b.opts.Identity.NostrPublicKey().Hex()
	for _, file := range []bool{false, true} {
		operation, path := peerhttp.SiteContext(ctx), "/live/"
		want := payload
		if file {
			operation, path = peerhttp.FileContext(ctx, 192<<10), "/file/"
			want = payload[:192<<10]
		}
		request, _ := http.NewRequestWithContext(operation, http.MethodGet, "http://"+public+path, nil)
		response, err := a.RoundTripSiteHTTP(ctx, public, request)
		if err != nil {
			t.Fatal("relayed object headers", file, err)
		}
		got, err := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal("relayed object changed/truncated", file, len(got), len(want), err)
		}
	}
	request, _ := http.NewRequestWithContext(peerhttp.SiteContext(ctx), http.MethodGet, "http://"+public+"/ws/", nil)
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", "websocket")
	request.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	request.Header.Set("Sec-WebSocket-Version", "13")
	response, err := a.RoundTripSiteHTTP(ctx, public, request)
	if err != nil || response.StatusCode != http.StatusSwitchingProtocols {
		t.Fatal("relayed WebSocket", response, err)
	}
	defer response.Body.Close()
	duplex, ok := response.Body.(io.ReadWriteCloser)
	if !ok {
		t.Fatal("upgrade lost duplex body")
	}
	message := []byte("circuit WebSocket echo")
	frame := append([]byte{0x81, 0x80 | byte(len(message))}, []byte{1, 2, 3, 4}...)
	for i, value := range message {
		frame = append(frame, value^byte(i%4+1))
	}
	if _, err := duplex.Write(frame); err != nil {
		t.Fatal(err)
	}
	echo := make([]byte, 2+len(message))
	if _, err := io.ReadFull(duplex, echo); err != nil || !bytes.Equal(echo[2:], message) {
		t.Fatal("relayed WebSocket bytes", echo, err)
	}
	for _, service := range []*Service{relay, a, b} {
		state := service.opts.Traffic.Snapshot()
		if state.ActivePayloadBytes < int64(len(payload)) || state.PayloadBytes+state.PendingBytes > state.LimitBytes || state.RuntimeTransfers != 0 {
			t.Fatal("circuit escaped active/idle accounting", state)
		}
	}
	if relay.opts.Traffic.Snapshot().RelayTransfers != 2 {
		t.Fatal("forwarding endpoints not owned", relay.opts.Traffic.Snapshot())
	}
	if copied := relay.scope.relay.snapshot().Bytes; copied < uint64(len(payload)+(192<<10)) {
		t.Fatal("objects did not both cross relay", copied)
	}
	current := a.scope.h.Network().ConnsToPeer(b.scope.localID)
	if len(current) != 1 || current[0] != connections[0] || !current[0].Stat().Limited {
		t.Fatal("transport changed during circuit proof", current)
	}
	replacement := sign(b, []string{b.scope.h.Addrs()[0].String() + "/p2p/" + b.scope.localID.String()}, nil, now.Add(time.Second))
	if _, err := books[a].Import(ctx, replacement, time.Now()); err != nil {
		t.Fatal(err)
	}
	wait("circuit withdrawal did not close held response", connections[0].IsClosed)
	wait("operation slot survived circuit withdrawal", func() bool { return len(a.scope.requests) == 0 })
	carriers := a.scope.h.Network().ConnsToPeer(relay.scope.localID)
	if len(carriers) != 1 || carriers[0].IsClosed() {
		t.Fatal("destination withdrawal was masked by carrier loss", carriers)
	}
	permission.Close()
	for _, stop := range stops {
		stop()
	}
	for i, finished := range done {
		select {
		case err := <-finished:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal("circuit owner did not join", ctx.Err())
		}
		state := []*Service{relay, a, b}[i].opts.Traffic.Snapshot()
		if state.ActiveTransfers != 0 || state.ActivePendingBytes != 0 || state.PendingBytes != 0 {
			t.Fatal("circuit byte ownership leaked", state)
		}
	}
}
