package links

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"path/filepath"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type keepaliveBudgetSocket struct {
	net.Conn
	enabled []bool
	periods int
	err     error
}

func (c *keepaliveBudgetSocket) SetKeepAlive(enabled bool) error {
	c.enabled = append(c.enabled, enabled)
	return c.err
}
func (c *keepaliveBudgetSocket) SetKeepAlivePeriod(time.Duration) error {
	c.periods++
	return nil
}

// I7 is exercised at the real routing, exchange, SDK resource and raw-TCP
// boundaries. The handover's warm book stays capped at 500; a hostile source
// offering 5,000 records must fail before publication, reservation or dialing.
// These bounded owner smokes are not physical whole-wire/NAT qualification.
func TestTrafficBudgetHolds(t *testing.T) {
	const pressure = 5000
	t.Run("persisted-destinations-and-endpoint-retry", func(t *testing.T) {
		owner := testIdentity(t)
		database := filepath.Join(t.TempDir(), "book.db")
		book, err := addressbook.Open(t.Context(), database, owner)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = book.Close() }()
		now := time.Now().Truncate(time.Second)
		// Eight explicit signed fixture lists supply independent one-use sources;
		// no DNS, dial, socket or real external endpoint is involved.
		for list := range 8 {
			manifest := addressbook.SeedManifest{Version: 2, ID: fmt.Sprintf("budget-%d", list), Name: "Traffic invariant fixture", IssuedAt: now.Unix(), ExpiresAt: now.Add(7 * 24 * time.Hour).Unix()}
			for index := range 32 {
				manifest.InternetEndpoints = append(manifest.InternetEndpoints, fmt.Sprintf("wss://budget-%d-%d.example/", list, index))
			}
			wire, err := addressbook.CreateSeedBundle(t.Context(), owner, manifest, now)
			if err != nil {
				t.Fatal(err)
			}
			review, err := addressbook.ReviewSeedBundle(wire, now)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := book.ImportSeedBundle(t.Context(), wire, review.Digest, now); err != nil {
				t.Fatal(err)
			}
		}
		routes, err := book.InternetSeedRoutes(t.Context(), now)
		if err != nil || len(routes) != 256 {
			t.Fatal("signed fixture sources unavailable", len(routes), err)
		}
		cursor := 0
		attempt := func(at time.Time, allowed bool) {
			t.Helper()
			route := routes[cursor]
			cursor++
			reservation, err := book.ReserveInternetDial(t.Context(), route, at)
			if err != nil || !reservation.Granted() {
				t.Fatal("fresh source retry refused", cursor, err)
			}
			permit, err := book.GrantInternetDestination(t.Context(), reservation, netip.MustParseAddr(fmt.Sprintf("2001:db8:%x::1", cursor)), at)
			if allowed && (err != nil || permit == nil) || !allowed && (!errors.Is(err, addressbook.ErrInternetBudget) || permit != nil) {
				t.Fatal("persisted destination boundary disagrees with policy", cursor, allowed, err)
			}
		}
		for range 20 {
			attempt(now, true)
		}
		attempt(now, false)
		if err := book.NoteWANReachChange(t.Context(), now); err != nil {
			t.Fatal(err)
		}
		for range 40 {
			attempt(now, true)
		}
		attempt(now, false)
		if err := book.NoteWANReachChange(t.Context(), now); err != nil {
			t.Fatal(err)
		}
		attempt(now, false) // Repeated reach changes do not reset spent capacity.
		for hour, count := range []int{60, 60, 20} {
			at := now.Add(time.Duration(hour+1) * time.Hour)
			if err := book.NoteWANReachChange(t.Context(), at); err != nil {
				t.Fatal(err)
			}
			for range count {
				attempt(at, true)
			}
		}
		at := now.Add(3 * time.Hour)
		attempt(at, false)
		if got, err := book.WANBudget(t.Context(), at); err != nil || got.AdmittedDay != 200 || got.AdmittedHour != 20 {
			t.Fatal("rolling destination ledger escaped 20/60/200", got, err)
		}
		if err := book.Close(); err != nil {
			t.Fatal(err)
		}
		reopened, err := addressbook.Open(t.Context(), database, owner)
		if err != nil {
			t.Fatal(err)
		}
		book = reopened
		if got, err := book.WANBudget(t.Context(), at); err != nil || got.AdmittedDay != 200 {
			t.Fatal("restart reset shared destination history", got, err)
		}
		routes, err = book.InternetSeedRoutes(t.Context(), at)
		if err != nil {
			t.Fatal(err)
		}
		attempt(at, false)
		at = now.Add(24 * time.Hour)
		attempt(at, true)
		// A fresh endpoint advances the real persisted retry progression without
		// a socket or destination grant; duplicates cannot buy an immediate retry.
		route := routes[cursor]
		for _, seconds := range []int{30, 120, 600, 3600} {
			reservation, err := book.ReserveInternetDial(t.Context(), route, at)
			if err != nil || !reservation.Granted() {
				t.Fatal("due retry refused", err)
			}
			base, delay := time.Duration(seconds)*time.Second, reservation.NextAttempt().Sub(at)
			if delay < base*8/10 || delay > base*12/10 {
				t.Fatal("persisted retry escaped policy jitter", seconds, delay)
			}
			if duplicate, err := book.ReserveInternetDial(t.Context(), route, reservation.NextAttempt().Add(-time.Millisecond)); err != nil || duplicate.Granted() {
				t.Fatal("retry advanced before its durable due time", err)
			}
			at = reservation.NextAttempt()
		}
	})
	t.Run("record-and-hostile-exchange-pressure", func(t *testing.T) {
		owner := testIdentity(t)
		database := filepath.Join(t.TempDir(), "book.db")
		book, err := addressbook.Open(t.Context(), database, owner)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = book.Close() }()
		source := &recordSourceSpy{Book: book, more: make([][]byte, pressure)}
		var dials, refreshes int
		router := recordRouter{source: source, localID: owner.PeerID(),
			refresh: func(context.Context, [][]byte, time.Time) error { refreshes++; return nil },
			dial:    func(context.Context, []byte, *addressbook.DialReservation) error { dials++; return nil },
		}
		if err := router.tick(t.Context(), time.Now()); !errors.Is(err, addressbook.ErrRecord) || dials != 0 || refreshes != 0 || len(source.attempts) != 0 {
			t.Fatal("oversized record set reached routing work", err, dials, refreshes, len(source.attempts))
		}
		// A legitimate native peer still receives the exact per-peer retry
		// progression, including after reopening the encrypted book.
		remote := loopbackService(t, "tcp", nil)
		now := time.Now().Truncate(time.Second)
		record := routeRecord(t, remote, []string{"/ip4/192.0.2.2/tcp/443/p2p/" + remote.opts.Identity.PeerID().String()}, now)
		if _, err := book.Import(t.Context(), record, now); err != nil {
			t.Fatal(err)
		}
		at := now
		for index, seconds := range []int{30, 120, 600, 3600} {
			reservation, err := book.ReserveDial(t.Context(), record, at)
			if err != nil || !reservation.Granted() {
				t.Fatal("native peer retry refused", err)
			}
			base, delay := time.Duration(seconds)*time.Second, reservation.NextAttempt().Sub(at)
			if delay < base*8/10 || delay > base*12/10 {
				t.Fatal("native peer retry escaped policy", seconds, delay)
			}
			if index == 1 {
				if err := book.Close(); err != nil {
					t.Fatal(err)
				}
				reopened, err := addressbook.Open(t.Context(), database, owner)
				if err != nil {
					t.Fatal(err)
				}
				book = reopened
			}
			if duplicate, err := book.ReserveDial(t.Context(), record, reservation.NextAttempt().Add(-time.Millisecond)); err != nil || duplicate.Granted() {
				t.Fatal("native peer retry reset before its durable due time", err)
			}
			at = reservation.NextAttempt()
		}
		// Valid bounded JSON can still contain thousands of tiny records. Refuse
		// its record count before signature validation/import or another frame.
		wire, err := json.Marshal(exchangeResponse{Records: bytesToRawMessages(pressure)})
		if err != nil {
			t.Fatal(err)
		}
		if len(wire) >= policy.Exchange().FrameBytes {
			t.Fatal("hostile record fixture must stay inside the byte ceiling", len(wire))
		}
		if _, err := decodeExchangeResponse(wire); !errors.Is(err, ErrRecordExchange) {
			t.Fatal("hostile record count was not refused inside the byte ceiling", len(wire))
		}
		ids := []peer.ID{testIdentity(t).PeerID(), testIdentity(t).PeerID(), testIdentity(t).PeerID(), testIdentity(t).PeerID()}
		var quota exchangeBudget
		admitted := 0
		for index := range pressure {
			if quota.request(ids[index%len(ids)], now) {
				admitted++
			}
		}
		limits := policy.Exchange()
		if admitted != limits.RequestsGlobal || len(quota.peers) != len(ids) {
			t.Fatal("hostile reconnects widened request admission", admitted, len(quota.peers))
		}
		for _, id := range ids {
			for _, inbound := range []bool{true, false} {
				if !quota.spend(id, now, inbound, limits.BytesPerPeer, limits.RecordsPerPeer) {
					t.Fatal("bounded exchange refused")
				}
				if quota.spend(id, now, inbound, 1, 0) || quota.spend(id, now, inbound, 0, 1) || quota.spend(id, now, inbound, -1, 0) {
					t.Fatal("hostile exchange replenished its quota")
				}
			}
		}
		for direction := range 2 {
			if quota.global.bytes[direction] != limits.BytesGlobal || quota.global.records[direction] != limits.RecordsGlobal {
				t.Fatal("directions escaped their shared global ceiling", quota.global)
			}
		}
	})
	t.Run("shared-native-and-wss-capacity", func(t *testing.T) {
		for _, ceiling := range []int{32, 512} {
			budget := policy.NewConnectionBudget()
			if ceiling == 512 {
				retire, ok := budget.AcquireLighthouse(t.Context())
				if !ok {
					t.Fatal("explicit lighthouse owner refused")
				}
				defer retire()
			}
			base, err := newResourceManagerForConnections(ceiling)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = base.Close() }()
			rm := shareConnectionBudget(base, budget, func(ma.Multiaddr) bool { return true })
			var retire []func()
			defer func() {
				for _, done := range retire {
					done()
				}
			}()
			for range 4 {
				done, ok := budget.Acquire(policy.InternetConnection)
				if !ok {
					t.Fatal("shared WSS slot refused")
				}
				retire = append(retire, done)
			}
			if done, ok := budget.Acquire(policy.InternetConnection); ok {
				done()
				t.Fatal("fifth WSS owner escaped its shared sublimit")
			}
			for index := range pressure {
				address := ma.StringCast(fmt.Sprintf("/ip6/2001:db8:%x::1/tcp/443", index+1))
				scope, err := rm.OpenConnection(network.DirOutbound, false, address)
				if len(retire) < ceiling {
					if err != nil {
						t.Fatal("declared native capacity refused", ceiling, len(retire), err)
					}
					retire = append(retire, scope.Done)
				} else if err == nil {
					scope.Done()
					t.Fatal("native scope escaped shared ceiling", ceiling)
				}
			}
			if got := budget.Snapshot(); got.Total != ceiling || got.Internet != 4 || got.PeerInternet != ceiling-4 {
				t.Fatal("owners used separate capacity", got)
			}
			for _, done := range retire {
				done()
				done()
			}
			if budget.Snapshot().Total != 0 {
				t.Fatal("native retirement leaked capacity")
			}
		}
	})
	t.Run("raw-byte-boundary-and-no-kernel-keepalive", func(t *testing.T) {
		local, remote := net.Pipe()
		defer func() { _ = remote.Close() }()
		native := &keepaliveBudgetSocket{Conn: local}
		budget := policy.NewTrafficBudget()
		guard, err := newPeerTCPConn(t.Context(), native, budget, func() bool { return false }, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = guard.Close() }()
		if len(native.enabled) == 0 || native.enabled[0] {
			t.Fatal("native WAN socket retained kernel keepalive outside the byte guard")
		}
		if err := guard.SetKeepAlive(true); err != nil {
			t.Fatal(err)
		}
		if err := guard.SetKeepAlivePeriod(30 * time.Second); err != nil {
			t.Fatal(err)
		}
		for _, enabled := range native.enabled {
			if enabled {
				t.Fatal("SDK compatibility call enabled unmetered kernel traffic")
			}
		}
		if native.periods != 0 {
			t.Fatal("period setter can re-enable native keepalive on Windows")
		}
		limits := policy.Internet()
		done := make(chan error, 1)
		go func() { _, err := io.CopyN(io.Discard, remote, int64(limits.SocketBytesMinute)); done <- err }()
		if err := guard.SetDeadline(time.Now().Add(time.Second)); err != nil {
			t.Fatal(err)
		}
		if n, err := guard.Write(make([]byte, limits.SocketBytesMinute)); err != nil || n != limits.SocketBytesMinute {
			t.Fatal("funded native bytes failed", n, err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if n, err := guard.Write([]byte{1}); n != 0 || !errors.Is(err, ErrBusy) {
			t.Fatal("raw TCP exceeded shared byte budget", n, err)
		}
		if got := budget.Snapshot(); got.PayloadBytes != limits.SocketBytesMinute || got.PendingBytes != 0 || got.LimitBytes >= 60*1000 {
			t.Fatal("completed-byte accounting or fixed payload ceiling changed", got)
		}
		failed, other := net.Pipe()
		defer func() { _ = other.Close() }()
		retired := false
		if conn, err := newPeerTCPConn(t.Context(), &keepaliveBudgetSocket{Conn: failed, err: ErrRejected}, budget, nil, nil, func() { retired = true }); !errors.Is(err, ErrRejected) || conn != nil || !retired {
			t.Fatal("failed native option escaped joined cleanup", conn, err, retired)
		}
	})
	t.Run("broadcast-and-jitter-boundaries", func(t *testing.T) {
		now := time.Now()
		service := NewService(Options{})
		accepted := 0
		for index := range pressure {
			if service.claimBroadcast(now.Add(time.Duration(index) * time.Millisecond)) {
				accepted++
			}
		}
		if accepted != 1 || !service.claimBroadcast(now.Add(5*time.Second)) {
			t.Fatal("signed broadcast scheduler exceeded five-second rule", accepted)
		}
		id := testIdentity(t)
		addresses := []ma.Multiaddr{ma.StringCast("/ip4/192.168.4.2/tcp/4001")}
		packet, err := discoveryPacket(id, addresses, now)
		if err != nil {
			t.Fatal(err)
		}
		gater := &lanGater{prefixes: []netip.Prefix{netip.MustParsePrefix("192.168.4.0/24")}}
		if _, _, err := decodeDiscovery(packet, netip.MustParseAddr("192.168.4.2"), gater, now); err != nil {
			t.Fatal("budgeted announcement was not authentic", err)
		}
		packet[len(packet)-1] ^= 1
		if _, _, err := decodeDiscovery(packet, netip.MustParseAddr("192.168.4.2"), gater, now); err == nil {
			t.Fatal("unsigned announcement accepted")
		}
		for _, seconds := range []int64{30, 120, 600, 3600} {
			step := 0
			for policy.LAN().RetrySeconds[step] != seconds {
				step++
			}
			for range 16 {
				delay := policy.RetryDelay(step)
				if base := time.Duration(seconds) * time.Second; delay < base*8/10 || delay > base*12/10 {
					t.Fatal("retry escaped policy jitter", step, delay)
				}
			}
		}
		seen := map[time.Duration]bool{}
		for range 16 {
			delay := policy.InternetKeepaliveDelay()
			if delay < 25*time.Second || delay > 30*time.Second {
				t.Fatal("keepalive escaped policy jitter", delay)
			}
			seen[delay] = true
		}
		if len(seen) < 2 {
			t.Fatal("keepalive lost jitter")
		}
	})
}

func bytesToRawMessages(count int) []json.RawMessage {
	result := make([]json.RawMessage, count)
	for index := range result {
		result[index] = bytes.Clone([]byte("{}"))
	}
	return result
}
