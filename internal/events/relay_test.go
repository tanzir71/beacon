package events

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
	"fiatjaf.com/nostr/nip59"
)

type loopbackAudit struct {
	dials     atomic.Int32
	forbidden atomic.Int32
}

func relayClient(t *testing.T, address string, audit *loopbackAudit, options nostr.RelayOptions) *nostr.Relay {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	transport := &http.Transport{Proxy: nil, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(address)
		ip, ipErr := netip.ParseAddr(host)
		if err != nil || ipErr != nil || !ip.Unmap().IsLoopback() {
			audit.forbidden.Add(1)
			return nil, errors.New("test forbids DNS and non-loopback dials")
		}
		audit.dials.Add(1)
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}
	client := nostr.NewRelay(ctx, address, options)
	t.Cleanup(func() { cancel(); _ = client.Close(); transport.CloseIdleConnections() })
	if err := client.ConnectWithClient(ctx, &http.Client{Transport: transport}); err != nil {
		t.Fatal(err)
	}
	return client
}

func queryRelay(t *testing.T, client *nostr.Relay, filter nostr.Filter) ([]nostr.Event, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sub, err := client.Subscribe(ctx, filter, nostr.SubscriptionOptions{MaxWaitForEOSE: time.Duration(math.MaxInt64)})
	if err != nil {
		return nil, err
	}
	defer sub.Unsub()
	result := make([]nostr.Event, 0)
	for {
		select {
		case event, ok := <-sub.Events:
			if !ok {
				return nil, errors.New("relay subscription ended without EOSE")
			}
			result = append(result, event)
		case <-sub.EndOfStoredEvents:
			return result, nil
		case reason := <-sub.ClosedReason:
			return nil, errors.New(reason)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func decodeWrap(t *testing.T, payload []byte) nostr.Event {
	t.Helper()
	var event nostr.Event
	if err := json.Unmarshal(payload, &event); err != nil {
		t.Fatal(err)
	}
	return event
}

func TestS2RealRelayPublishQuerySubscribeAndRestart(t *testing.T) {
	ctx := context.Background()
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "relay.db")})
	handler := s.RelayHandler()
	mux := http.NewServeMux()
	mux.Handle("/relay", handler)
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	address := strings.Replace(server.URL, "http://", "ws://", 1) + "/relay"
	stop := start(t, s)
	audit := &loopbackAudit{}
	subscriber := relayClient(t, address, audit, nostr.RelayOptions{})
	subCtx, cancelSub := context.WithCancel(ctx)
	defer cancelSub()
	filter := nostr.Filter{Kinds: []nostr.Kind{nostr.KindGiftWrap}, Tags: nostr.TagMap{"p": []string{b.NostrPublicKey().Hex()}}, Limit: 10}
	sub, err := subscriber.Subscribe(subCtx, filter, nostr.SubscriptionOptions{MaxWaitForEOSE: time.Duration(math.MaxInt64)})
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Unsub()
	select {
	case <-sub.EndOfStoredEvents:
	case <-time.After(5 * time.Second):
		t.Fatal("real relay did not send EOSE")
	}
	publisher := relayClient(t, address, audit, nostr.RelayOptions{})
	phrase := "S2-known-private-relay-message-819417"
	wrap := decodeWrap(t, prepare(t, a, b, phrase))
	if err := publisher.Publish(ctx, wrap); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-sub.Events:
		if got.ID != wrap.ID {
			t.Fatal("subscription returned wrong event")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no live subscription event")
	}
	if got := messages(t, s, a); len(got) != 1 || got[0].Body != phrase || got[0].Status != "delivered" || got[0].Path != "" {
		t.Fatalf("relay did not persist message before positive OK: %+v", got)
	}
	if err := publisher.Publish(ctx, wrap); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sub.Events:
		t.Fatal("duplicate publish rebroadcast the same rumor")
	case <-time.After(100 * time.Millisecond):
	}
	got, err := queryRelay(t, publisher, filter)
	if err != nil || len(got) != 1 || got[0].ID != wrap.ID {
		t.Fatalf("real relay query: %+v %v", got, err)
	}
	got, err = queryRelay(t, publisher, nostr.Filter{IDs: []nostr.ID{wrap.ID}, Limit: 1})
	if err != nil || len(got) != 1 {
		t.Fatalf("ID filter: %+v %v", got, err)
	}
	if _, err = queryRelay(t, publisher, nostr.Filter{Kinds: []nostr.Kind{1}}); err == nil {
		t.Fatal("unsupported kind query accepted")
	}
	// Direct/forwarded imports also notify existing SDK subscribers after commit.
	forwarded := prepare(t, a, b, "live forwarded import")
	if err := s.ReceiveWrapped(ctx, forwarded); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-sub.Events:
		if got.ID != decodeWrap(t, forwarded).ID {
			t.Fatal("wrong forwarded subscription event")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("forwarded import did not notify relay subscriber")
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		data, err := readStoreFile(s.options.DatabasePath + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte(phrase)) {
			t.Fatalf("relay plaintext leaked into database %s", suffix)
		}
	}
	stop()
	eventually(t, func() bool { return !subscriber.IsConnected() && !publisher.IsConnected() })
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/relay", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("stopped handler status: %d", response.StatusCode)
	}
	start(t, s)
	restarted := relayClient(t, address, audit, nostr.RelayOptions{})
	got, err = queryRelay(t, restarted, filter)
	if err != nil || len(got) != 2 {
		t.Fatalf("stable mounted handler lost restart data: %d %v", len(got), err)
	}
	if len(messages(t, s, a)) != 2 {
		t.Fatal("relay imports duplicated UI messages")
	}
	if audit.forbidden.Load() != 0 || audit.dials.Load() != 3 {
		t.Fatalf("non-loopback or unexpected dials: %d/%d", audit.forbidden.Load(), audit.dials.Load())
	}
}

func TestRelayRejectsInvalidEventsAndOversizedFrames(t *testing.T) {
	ctx := context.Background()
	a, b, c := newIdentity(t), newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "relay.db")})
	start(t, s)
	server := httptest.NewServer(s.RelayHandler())
	t.Cleanup(server.Close)
	notices := make(chan string, 4)
	audit := &loopbackAudit{}
	client := relayClient(t, strings.Replace(server.URL, "http://", "ws://", 1), audit, nostr.RelayOptions{NoticeHandler: func(_ *nostr.Relay, notice string) {
		select {
		case notices <- notice:
		default:
		}
	}})
	valid := decodeWrap(t, prepare(t, a, b, "only valid recipient imports"))
	wrongRecipient := decodeWrap(t, prepare(t, a, c, "not addressed here"))
	wrongKind := valid
	wrongKind.Kind = 1
	if err := wrongKind.Sign(nostr.Generate()); err != nil {
		t.Fatal(err)
	}
	badID := valid
	badID.ID = nostr.ID{}
	badSig := valid
	badSig.Sig = [64]byte{}
	corrupt := valid
	corrupt.Content = corrupt.Content[:len(corrupt.Content)-8] + "AAAAAAAA"
	if err := corrupt.Sign(nostr.Generate()); err != nil {
		t.Fatal(err)
	}
	oversized := valid
	oversized.Content = strings.Repeat("A", MaxPayloadBytes)
	if err := oversized.Sign(nostr.Generate()); err != nil {
		t.Fatal(err)
	}
	for name, event := range map[string]nostr.Event{"wrong recipient": wrongRecipient, "wrong kind": wrongKind, "wrong ID": badID, "wrong signature": badSig, "corrupt encrypted seal": corrupt} {
		if err := client.Publish(ctx, event); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	if err := client.WriteWithError([]byte("not a nostr envelope")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-notices:
	case <-time.After(3 * time.Second):
		t.Fatal("malformed message did not receive library NOTICE")
	}
	if got := messages(t, s, a); len(got) != 0 {
		t.Fatalf("invalid relay event persisted: %+v", got)
	}
	if err := client.Publish(ctx, valid); err != nil {
		t.Fatal(err)
	}
	if err := client.Publish(ctx, oversized); err == nil {
		t.Fatal("oversized relay event accepted")
	}
	// Above is an event-size rejection inside a valid, bounded envelope. A
	// larger-than-frame-limit message must instead close the actual socket.
	_ = client.WriteWithError(bytes.Repeat([]byte("x"), 2*MaxPayloadBytes))
	eventually(t, func() bool { return !client.IsConnected() })
	if got := messages(t, s, a); len(got) != 1 {
		t.Fatalf("invalid event changed visible message count: %d", len(got))
	}
	if audit.forbidden.Load() != 0 {
		t.Fatal("external dial attempted")
	}
}

func TestRelayStableFilterOrderingAndLimits(t *testing.T) {
	ctx := context.Background()
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "relay.db")})
	start(t, s)
	server := httptest.NewServer(s.RelayHandler())
	t.Cleanup(server.Close)
	audit := &loopbackAudit{}
	client := relayClient(t, strings.Replace(server.URL, "http://", "ws://", 1), audit, nostr.RelayOptions{})
	wraps := make([]nostr.Event, 0, 3)
	for _, stamp := range []nostr.Timestamp{10, 30, 20} {
		_, wrap, err := nip17.PrepareMessage(ctx, fmt.Sprint("ordered message ", stamp), nil, a.Signer(), b.NostrPublicKey(), func(e *nostr.Event) { e.CreatedAt = stamp })
		if err != nil {
			t.Fatal(err)
		}
		if err := client.Publish(ctx, wrap); err != nil {
			t.Fatal(err)
		}
		wraps = append(wraps, wrap)
	}
	got, err := queryRelay(t, client, nostr.Filter{Limit: 2})
	if err != nil || len(got) != 2 || got[0].CreatedAt != 30 || got[1].CreatedAt != 20 {
		t.Fatalf("stable newest-first bounded query: %+v %v", got, err)
	}
	got, err = queryRelay(t, client, nostr.Filter{Since: 20, Until: 20})
	if err != nil || len(got) != 1 || got[0].CreatedAt != 20 {
		t.Fatalf("timestamp filter: %+v %v", got, err)
	}
	got, err = queryRelay(t, client, nostr.Filter{Authors: []nostr.PubKey{wraps[0].PubKey}})
	if err != nil || len(got) != 1 || got[0].ID != wraps[0].ID {
		t.Fatalf("ephemeral outer-author filter: %+v %v", got, err)
	}
	got, err = queryRelay(t, client, nostr.Filter{LimitZero: true})
	if err != nil || len(got) != 0 {
		t.Fatalf("explicit zero limit: %+v %v", got, err)
	}
	rumor, err := s.unwrap(ctx, wraps[0])
	if err != nil {
		t.Fatal(err)
	}
	rewrapped, err := nip59.GiftWrap(rumor, b.NostrPublicKey(), func(plain string) (string, error) { return a.Signer().Encrypt(ctx, plain, b.NostrPublicKey()) }, func(e *nostr.Event) error { return a.Signer().SignEvent(ctx, e) }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Publish(ctx, rewrapped); err != nil {
		t.Fatal(err)
	}
	got, err = queryRelay(t, client, nostr.Filter{IDs: []nostr.ID{rewrapped.ID}})
	if err != nil || len(got) != 1 || got[0].ID != rewrapped.ID {
		t.Fatalf("new outer ID of existing rumor was not stored: %+v %v", got, err)
	}
	if len(messages(t, s, a)) != 3 {
		t.Fatal("fresh outer gift wrap duplicated canonical UI message")
	}
	s.mu.Lock()
	active := s.active
	s.mu.Unlock()
	store := &relayStore{service: s, active: active}
	if err := store.Init(); err != nil {
		t.Fatal(err)
	}
	if count, err := store.CountEvents(nostr.Filter{}); err != nil || count != 4 {
		t.Fatalf("SDK store CountEvents: %d %v", count, err)
	}
	if err := store.DeleteEvent(wraps[0].ID); err == nil {
		t.Fatal("private relay enabled remote deletion")
	}
	if _, err := store.ReplaceEvent(wraps[0]); err == nil {
		t.Fatal("private relay accepted replaceable data")
	}
	if audit.forbidden.Load() != 0 {
		t.Fatal("external dial attempted")
	}
}

func TestRelayAccessAndBounds(t *testing.T) {
	b := newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "relay.db")})
	start(t, s)
	for _, test := range []struct {
		remote, host, origin, forwarded string
		want                            int
	}{
		{"192.168.1.2:1212", "127.0.0.1:8080", "", "127.0.0.1", 403},
		{"203.0.113.2:1212", "127.0.0.1:8080", "", "127.0.0.1", 403},
		{"127.0.0.1:1212", "attacker.invalid:8080", "", "", 403},
		{"127.0.0.1:1212", "localhost:8080", "https://attacker.invalid", "", 403},
		{"127.0.0.1:1212", "localhost:8080", "null", "", 403},
		{"127.0.0.1:1212", "localhost:8080", "http://localhost:8080", "", 200},
		{"[::1]:1212", "[::1]:8080", "", "", 200},
	} {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+test.host+"/relay", nil)
		r.RemoteAddr = test.remote
		r.Host = test.host
		r.Header.Set("Accept", "application/nostr+json")
		r.Header.Set("Origin", test.origin)
		r.Header.Set("X-Forwarded-For", test.forwarded)
		w := httptest.NewRecorder()
		s.RelayHandler().ServeHTTP(w, r)
		if w.Code != test.want {
			t.Errorf("access %s/%s/%s: %d want%d", test.remote, test.host, test.origin, w.Code, test.want)
		}
	}
	server := httptest.NewServer(s.RelayHandler())
	t.Cleanup(server.Close)
	address := strings.Replace(server.URL, "http://", "ws://", 1)
	audit := &loopbackAudit{}
	clients := make([]*nostr.Relay, 0, maxRelayConnections)
	for range maxRelayConnections {
		clients = append(clients, relayClient(t, address, audit, nostr.RelayOptions{}))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// A real extra SDK client is rejected at HTTP upgrade, not after allocation.
	extra := nostr.NewRelay(ctx, address, nostr.RelayOptions{})
	defer func() { _ = extra.Close() }()
	if err := extra.Connect(ctx); err == nil {
		t.Fatal("ninth WebSocket connection accepted")
	}
	for range maxRelayFilters {
		if _, err := queryRelay(t, clients[0], nostr.Filter{Kinds: []nostr.Kind{nostr.KindGiftWrap}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := queryRelay(t, clients[0], nostr.Filter{}); err == nil {
		t.Fatal("unbounded subscription/query filters accepted")
	}
	if _, err := queryRelay(t, clients[1], nostr.Filter{Limit: QueryLimit + 1}); err == nil {
		t.Fatal("unbounded query limit accepted")
	}
	if _, err := queryRelay(t, clients[1], nostr.Filter{Tags: nostr.TagMap{"p": []string{nostr.Generate().Public().Hex()}}}); err == nil {
		t.Fatal("other recipient filter accepted")
	}
	for _, client := range clients {
		_ = client.Close()
	}
	s.mu.Lock()
	active := s.active
	s.mu.Unlock()
	eventually(t, func() bool { return len(active.relay.slots) == 0 })
	relayClient(t, address, audit, nostr.RelayOptions{})
	if audit.forbidden.Load() != 0 {
		t.Fatal("external dial attempted")
	}
}

func TestForwardedImportsAndCiphertextOnlyExport(t *testing.T) {
	ctx := context.Background()
	a, b, lastHop := newIdentity(t), newIdentity(t), newIdentity(t)
	sender := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, sender)
	start(t, receiver)
	phrase := "ciphertext-only-forwarded-bundle-912418"
	m, err := sender.Send(ctx, b.NostrPublicKey().Hex(), phrase)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := sender.WrappedEvents(ctx)
	if err != nil || len(exported) != 1 {
		t.Fatalf("export: %d %v", len(exported), err)
	}
	if bytes.Contains(exported[0], []byte(phrase)) {
		t.Fatal("export leaked local plaintext")
	}
	wrap := decodeWrap(t, exported[0])
	if wrap.Kind != nostr.KindGiftWrap || !wrap.VerifySignature() {
		t.Fatal("export is not an SDK signed gift wrap")
	}
	if err := receiver.Receive(ctx, lastHop.NostrPublicKey().Hex(), exported[0]); err == nil {
		t.Fatal("strict direct import accepted forwarding identity")
	}
	for range 3 {
		if err := receiver.ReceiveWrapped(ctx, exported[0]); err != nil {
			t.Fatal(err)
		}
	}
	if got := messages(t, receiver, a); len(got) != 1 || got[0].ID != m.ID || got[0].From != a.NostrPublicKey().Hex() || got[0].Path != "" {
		t.Fatalf("forwarded import: %+v", got)
	}
	if got := messages(t, sender, b); got[0].Status != "queued" {
		t.Fatal("export was falsely treated as device ACK")
	}
	if _, err := lastHop.Signer().Decrypt(ctx, wrap.Content, wrap.PubKey); err == nil {
		t.Fatal("unrelated forwarding identity decrypted gift wrap")
	}
	copyOut, err := receiver.WrappedEvents(ctx)
	if err != nil || len(copyOut) != 1 || !bytes.Equal(copyOut[0], exported[0]) {
		t.Fatalf("forwarding changed ciphertext: %v", err)
	}
	for _, bad := range [][]byte{nil, []byte("{}"), []byte("not json"), bytes.Repeat([]byte("x"), MaxPayloadBytes+1), prepare(t, a, lastHop, "wrong recipient")} {
		if err := receiver.ReceiveWrapped(ctx, bad); err == nil {
			t.Fatal("invalid forwarded import accepted")
		}
	}
	corrupt := wrap
	corrupt.Content = "tampered"
	if err := corrupt.Sign(nostr.Generate()); err != nil {
		t.Fatal(err)
	}
	bad, _ := json.Marshal(corrupt)
	if err := receiver.ReceiveWrapped(ctx, bad); err == nil {
		t.Fatal("tampered forwarded ciphertext accepted")
	}
	// Export validates stored wire ciphertext too, not just locally encrypted rows.
	sender.mu.Lock()
	db := sender.active.db
	sender.mu.Unlock()
	if _, err := db.ExecContext(ctx, "UPDATE giftwraps SET payload=?", []byte("plaintext pretending to be a wrapper")); err != nil {
		t.Fatal(err)
	}
	if _, err := sender.WrappedEvents(ctx); !errors.Is(err, ErrStore) {
		t.Fatalf("invalid stored export not rejected: %v", err)
	}
}

func TestRelayBackfillsCiphertextIndexAfterUpgrade(t *testing.T) {
	ctx := context.Background()
	a, b := newIdentity(t), newIdentity(t)
	path := filepath.Join(t.TempDir(), "old-outbox.db")
	s := NewService(Options{Identity: a, DatabasePath: path})
	stop := start(t, s)
	m, err := s.Send(ctx, b.NostrPublicKey().Hex(), "encrypted outbox predating relay index")
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.WrappedEvents(ctx)
	if err != nil || len(before) != 1 {
		t.Fatal("missing initial ciphertext", err)
	}
	stop()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "DROP TABLE giftwraps"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	start(t, s)
	after, err := s.WrappedEvents(ctx)
	if err != nil || len(after) != 1 || !bytes.Equal(after[0], before[0]) {
		t.Fatalf("migration did not preserve exact ciphertext: %v", err)
	}
	if got := messages(t, s, b); len(got) != 1 || got[0].ID != m.ID || got[0].Status != "queued" {
		t.Fatalf("migration changed private outbox: %+v", got)
	}
}

func TestRelayConcurrentPublishAndUnsubscribe(t *testing.T) {
	ctx := context.Background()
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "relay.db")})
	start(t, s)
	server := httptest.NewServer(s.RelayHandler())
	t.Cleanup(server.Close)
	audit := &loopbackAudit{}
	address := strings.Replace(server.URL, "http://", "ws://", 1)
	publisher := relayClient(t, address, audit, nostr.RelayOptions{})
	reader := relayClient(t, address, audit, nostr.RelayOptions{})
	wraps := make([]nostr.Event, 0, 6)
	for i := range 6 {
		wraps = append(wraps, decodeWrap(t, prepare(t, a, b, fmt.Sprint("concurrent relay publication ", i))))
	}
	done := make(chan error, 1)
	go func() {
		for _, wrap := range wraps {
			if err := publisher.Publish(ctx, wrap); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	// Each real EOSE is followed by SDK Unsub/CLOSE while publication continues.
	// No application-level serialization masks dispatch/remove concurrency.
	for range 6 {
		if _, err := queryRelay(t, reader, nostr.Filter{Limit: QueryLimit}); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("concurrent publisher did not finish")
	}
	if got, err := queryRelay(t, reader, nostr.Filter{Limit: QueryLimit}); err != nil || len(got) != len(wraps) {
		t.Fatalf("concurrent publication/query lost events: %d %v", len(got), err)
	}
	if len(messages(t, s, a)) != len(wraps) {
		t.Fatal("concurrent relay activity duplicated/lost UI messages")
	}
	if audit.forbidden.Load() != 0 {
		t.Fatal("external dial attempted")
	}
}
