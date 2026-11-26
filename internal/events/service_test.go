package events

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
	"fiatjaf.com/nostr/nip59"
	"github.com/tanzir71/beacon/internal/identity"
)

func newIdentity(t *testing.T) *identity.Identity {
	t.Helper()
	id, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func readStoreFile(path string) ([]byte, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.ReadFile(filepath.Base(path))
}

func eventually(t *testing.T, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if f() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition did not become true within five seconds")
}

func start(t *testing.T, s *Service) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("Run: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Error("Run did not join its operations")
			}
			if s.Ready() {
				t.Error("ready after Run stopped")
			}
		})
	}
	t.Cleanup(stop)
	eventually(t, s.Ready)
	return stop
}

func messages(t *testing.T, s *Service, peer *identity.Identity) []Message {
	t.Helper()
	m, err := s.Messages(context.Background(), peer.NostrPublicKey().Hex())
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func prepare(t *testing.T, sender, recipient *identity.Identity, body string) []byte {
	t.Helper()
	_, wrap, err := nip17.PrepareMessage(context.Background(), body, nil, sender.Signer(), recipient.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(wrap)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestOfflineGiftWrapACKAndDedup(t *testing.T) {
	ctx := context.Background()
	a, b := newIdentity(t), newIdentity(t)
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, receiver)
	ack := make(chan struct{})
	received := make(chan []byte, 1)
	sender := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db"), Deliver: func(ctx context.Context, recipient string, payload []byte) error {
		if recipient != b.NostrPublicKey().Hex() {
			return errors.New("incorrect transport recipient")
		}
		var outer nostr.Event
		if err := json.Unmarshal(payload, &outer); err != nil {
			return err
		}
		if outer.PubKey == a.NostrPublicKey() {
			return errors.New("gift wrap used sender key instead of ephemeral key")
		}
		if err := receiver.Receive(ctx, a.NostrPublicKey().Hex(), payload); err != nil {
			return err
		}
		received <- append([]byte(nil), payload...)
		select {
		case <-ack:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}})
	start(t, sender)
	m, err := sender.Send(ctx, b.NostrPublicKey().Hex(), "local signed message")
	if err != nil {
		t.Fatal(err)
	}
	if m.Status != "queued" || m.Path != "" {
		t.Fatalf("initial state: %+v", m)
	}
	var payload []byte
	select {
	case payload = <-received:
	case <-time.After(3 * time.Second):
		t.Fatal("not received")
	}
	if got := messages(t, sender, b); len(got) != 1 || got[0].Status != "queued" {
		t.Fatalf("delivered before persistence ACK: %+v", got)
	}
	if got := messages(t, receiver, a); len(got) != 1 || got[0].ID != m.ID || got[0].Status != "delivered" || got[0].Path != "beacon" {
		t.Fatalf("receiver: %+v", got)
	}
	close(ack)
	eventually(t, func() bool {
		got := messages(t, sender, b)
		return len(got) == 1 && got[0].Status == "delivered" && got[0].Path == "beacon"
	})
	for range 3 {
		if err := receiver.Receive(ctx, a.NostrPublicKey().Hex(), payload); err != nil {
			t.Fatal(err)
		}
	}
	var wrap nostr.Event
	if err := json.Unmarshal(payload, &wrap); err != nil {
		t.Fatal(err)
	}
	rumor, err := receiver.unwrap(ctx, wrap)
	if err != nil {
		t.Fatal(err)
	}
	// A second path may import a different valid gift wrap of the same rumor.
	rewrap, err := nip59.GiftWrap(rumor, b.NostrPublicKey(), func(plain string) (string, error) { return a.Signer().Encrypt(ctx, plain, b.NostrPublicKey()) }, func(e *nostr.Event) error { return a.Signer().SignEvent(ctx, e) }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rewrap.ID == wrap.ID {
		t.Fatal("expected new outer event")
	}
	data, _ := json.Marshal(rewrap)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := receiver.Receive(ctx, a.NostrPublicKey().Hex(), data); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := messages(t, receiver, a); len(got) != 1 {
		t.Fatalf("duplicate rumors shown: %+v", got)
	}
}

func TestOfflineRetryUsesStablePayloadAcrossRestart(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, receiver)
	path := filepath.Join(t.TempDir(), "a.db")
	var online atomic.Bool
	var calls atomic.Int32
	var mu sync.Mutex
	var first []byte
	options := Options{Identity: a, DatabasePath: path, Deliver: func(ctx context.Context, _ string, payload []byte) error {
		mu.Lock()
		if first == nil {
			first = append([]byte(nil), payload...)
		} else if !bytes.Equal(first, payload) {
			t.Error("retry changed persisted gift wrap")
		}
		mu.Unlock()
		calls.Add(1)
		if !online.Load() {
			return errors.New("offline")
		}
		return receiver.Receive(ctx, a.NostrPublicKey().Hex(), payload)
	}}
	sender := NewService(options)
	stop := start(t, sender)
	m, err := sender.Send(context.Background(), b.NostrPublicKey().Hex(), "delayed offline delivery")
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return calls.Load() >= 2 })
	if got := messages(t, sender, b); len(got) != 1 || got[0].Status != "queued" {
		t.Fatalf("offline state: %+v", got)
	}
	stop()
	sender = NewService(options)
	start(t, sender)
	if got := messages(t, sender, b); len(got) != 1 || got[0].ID != m.ID {
		t.Fatalf("lost outgoing on restart: %+v", got)
	}
	online.Store(true)
	eventually(t, func() bool { got := messages(t, sender, b); return len(got) == 1 && got[0].Status == "delivered" })
	if len(messages(t, receiver, a)) != 1 {
		t.Fatal("retry was not persisted exactly once")
	}
}

func TestRejectCorruptionWrongRecipientAndAuthorship(t *testing.T) {
	ctx := context.Background()
	a, b, c := newIdentity(t), newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "messages.db")})
	start(t, s)
	valid := prepare(t, a, b, "valid encrypted input")
	var wrap nostr.Event
	if err := json.Unmarshal(valid, &wrap); err != nil {
		t.Fatal(err)
	}
	wrap.Content = wrap.Content[:len(wrap.Content)-4] + "AAAA"
	bad, _ := json.Marshal(wrap)
	if err := s.Receive(ctx, a.NostrPublicKey().Hex(), bad); err == nil {
		t.Fatal("accepted tampered outer event")
	}
	// Even a freshly signed outer event cannot hide a corrupt NIP-44 MAC.
	if err := wrap.Sign(nostr.Generate()); err != nil {
		t.Fatal(err)
	}
	bad, _ = json.Marshal(wrap)
	if err := s.Receive(ctx, a.NostrPublicKey().Hex(), bad); err == nil {
		t.Fatal("accepted corrupt ciphertext with valid outer signature")
	}
	if err := s.Receive(ctx, a.NostrPublicKey().Hex(), prepare(t, a, c, "wrong recipient")); err == nil {
		t.Fatal("accepted someone else's message")
	}
	if err := s.Receive(ctx, c.NostrPublicKey().Hex(), valid); err == nil {
		t.Fatal("accepted wrong authenticated sender")
	}
	// A signed seal cannot claim a different rumor author or a false canonical ID.
	for _, alteration := range []string{"author", "id", "recipient", "kind"} {
		rumor := nostr.Event{PubKey: a.NostrPublicKey(), Kind: nostr.KindDirectMessage, Content: "forged rumor", CreatedAt: nostr.Now(), Tags: nostr.Tags{{"p", b.NostrPublicKey().Hex()}}}
		if alteration == "author" {
			rumor.PubKey = c.NostrPublicKey()
		}
		if alteration == "recipient" {
			rumor.Tags = nostr.Tags{{"p", c.NostrPublicKey().Hex()}}
		}
		if alteration == "kind" {
			rumor.Kind = 1
		}
		rumor.ID = rumor.GetID()
		if alteration == "id" {
			rumor.ID = nostr.ID{}
		}
		forged, err := nip59.GiftWrap(rumor, b.NostrPublicKey(), func(p string) (string, error) { return a.Signer().Encrypt(ctx, p, b.NostrPublicKey()) }, func(e *nostr.Event) error { return a.Signer().SignEvent(ctx, e) }, nil)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(forged)
		if err := s.Receive(ctx, a.NostrPublicKey().Hex(), data); err == nil {
			t.Fatalf("accepted forged %s", alteration)
		}
	}
	if len(messages(t, s, a)) != 0 {
		t.Fatal("invalid input was stored")
	}
	if err := s.Receive(ctx, a.NostrPublicKey().Hex(), valid); err != nil {
		t.Fatal(err)
	}
}

func TestEncryptedAtRestRestartAndWrongIdentity(t *testing.T) {
	ctx := context.Background()
	a, b := newIdentity(t), newIdentity(t)
	path := filepath.Join(t.TempDir(), "messages.db")
	s := NewService(Options{Identity: b, DatabasePath: path})
	stop := start(t, s)
	phrase := "known-message-phrase-that-must-not-appear-in-sqlite-728191"
	payload := prepare(t, a, b, phrase)
	if err := s.Receive(ctx, a.NostrPublicKey().Hex(), payload); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Send(ctx, a.NostrPublicKey().Hex(), phrase+" outgoing"); err != nil {
		t.Fatal(err)
	}
	checkFiles := func() {
		t.Helper()
		for _, suffix := range []string{"", "-wal", "-shm"} {
			data, err := readStoreFile(path + suffix)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(data, []byte(phrase)) {
				t.Fatalf("plaintext leaked into %s", suffix)
			}
		}
	}
	checkFiles()
	stop()
	checkFiles()
	s = NewService(Options{Identity: b, DatabasePath: path})
	stop = start(t, s)
	got := messages(t, s, a)
	if len(got) != 2 {
		t.Fatalf("restart messages: %+v", got)
	}
	checkFiles()
	stop()
	wrong := NewService(Options{Identity: newIdentity(t), DatabasePath: path})
	if err := wrong.Run(ctx); !errors.Is(err, ErrStore) {
		t.Fatalf("wrong identity must fail closed: %v", err)
	}
	if wrong.Ready() {
		t.Fatal("wrong identity became ready")
	}
	// Corruption must fail closed on a read and on the next startup.
	s = NewService(Options{Identity: b, DatabasePath: path})
	stop = start(t, s)
	s.mu.Lock()
	db := s.active.db
	s.mu.Unlock()
	if _, err := db.ExecContext(ctx, "UPDATE messages SET record='corrupt'"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Messages(ctx, a.NostrPublicKey().Hex()); !errors.Is(err, ErrStore) {
		t.Fatalf("corrupt record read: %v", err)
	}
	if err := s.Receive(ctx, a.NostrPublicKey().Hex(), payload); !errors.Is(err, ErrStore) {
		t.Fatalf("corrupt duplicate must not receive a success ACK: %v", err)
	}
	stop()
	if err := s.Run(ctx); !errors.Is(err, ErrStore) {
		t.Fatalf("corrupt record startup: %v", err)
	}
}

func TestLifecycleNoIOCancellationAndJoinedDelivery(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "not-created", "messages.db")
	a, b := newIdentity(t), newIdentity(t)
	entered, canceled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	s := NewService(Options{Identity: a, DatabasePath: path, Deliver: func(ctx context.Context, _ string, _ []byte) error {
		close(entered)
		<-ctx.Done()
		close(canceled)
		<-release
		return ctx.Err()
	}})
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("constructor performed I/O: %v", err)
	}
	if s.Ready() {
		t.Fatal("ready before Run")
	}
	if _, err := s.Messages(ctx, b.NostrPublicKey().Hex()); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- s.Run(runCtx) }()
	eventually(t, s.Ready)
	if err := s.Run(ctx); err == nil {
		t.Fatal("accepted overlapping Run")
	}
	if _, err := s.Send(ctx, b.NostrPublicKey().Hex(), "cancel delivery"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("no delivery attempt")
	}
	cancel()
	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("callback context not canceled")
	}
	if s.Ready() {
		t.Fatal("ready after cancellation")
	}
	if err := s.Run(ctx); err == nil {
		t.Fatal("accepted overlap before callback joined")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
		t.Fatal("Run returned before callback joined")
	default:
	}
	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not stop")
	}
	// No transport on restart: the unacknowledged message must still be queued.
	s.options.Deliver = nil
	start(t, s)
	if got := messages(t, s, b); len(got) != 1 || got[0].Status != "queued" {
		t.Fatalf("canceled send marked delivered: %+v", got)
	}
}

func TestBoundsUniqueSendsAndFailedRetry(t *testing.T) {
	ctx := context.Background()
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "messages.db")})
	stop := start(t, s)
	for _, body := range []string{"", "   ", strings.Repeat("x", MaxBodyBytes+1), string([]byte{0xff})} {
		if _, err := s.Send(ctx, b.NostrPublicKey().Hex(), body); err == nil {
			t.Fatal("invalid body accepted")
		}
	}
	if _, err := s.Send(ctx, "bad-key", "hello"); err == nil {
		t.Fatal("invalid recipient accepted")
	}
	if err := s.Receive(ctx, b.NostrPublicKey().Hex(), make([]byte, MaxPayloadBytes+1)); err == nil {
		t.Fatal("oversized payload accepted")
	}
	one, err := s.Send(ctx, b.NostrPublicKey().Hex(), "same body")
	if err != nil {
		t.Fatal(err)
	}
	two, err := s.Send(ctx, b.NostrPublicKey().Hex(), "same body")
	if err != nil {
		t.Fatal(err)
	}
	if one.ID == two.ID {
		t.Fatal("separate sends collapsed to the same rumor")
	}
	escaped := one
	escaped.Body = strings.Repeat("<", MaxBodyBytes)
	record, err := s.encrypt(ctx, escaped)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.decrypt(ctx, escaped.ID, record); err != nil || got.Body != escaped.Body {
		t.Fatalf("bounded JSON-escaped body did not roundtrip: %v", err)
	}
	for range MaxQueued - 2 {
		if _, err := s.Send(ctx, b.NostrPublicKey().Hex(), "queue limit"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Send(ctx, b.NostrPublicKey().Hex(), "queue overflow"); err == nil {
		t.Fatal("queue was not bounded")
	}
	if got := messages(t, s, b); len(got) != QueryLimit {
		t.Fatalf("query limit: %d", len(got))
	}
	if wraps, err := s.WrappedEvents(ctx); err != nil || len(wraps) != QueryLimit {
		t.Fatalf("ciphertext export limit: %d %v", len(wraps), err)
	}
	stop()
	// Restore a single queued item at its last permitted attempt.
	db, err := sql.Open("sqlite", s.options.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM messages WHERE id<>?", one.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE messages SET attempts=15"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s.options.Deliver = func(context.Context, string, []byte) error { return errors.New("offline") }
	start(t, s)
	eventually(t, func() bool {
		got := messages(t, s, b)
		return len(got) == 1 && got[0].Status == "failed" && got[0].Path == ""
	})
}

func TestInvalidOptionsAndStoreFailure(t *testing.T) {
	ctx := context.Background()
	if err := NewService(Options{}).Run(ctx); err == nil {
		t.Fatal("missing options accepted")
	}
	if err := NewService(Options{Identity: &identity.Identity{}, DatabasePath: filepath.Join(t.TempDir(), "invalid.db")}).Run(ctx); err == nil {
		t.Fatal("uninitialized identity accepted")
	}
	s := NewService(Options{Identity: newIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "messages.db"), Deliver: func(context.Context, string, []byte) error { return nil }})
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Run(runCtx) }()
	eventually(t, s.Ready)
	s.mu.Lock()
	db := s.active.db
	s.mu.Unlock()
	if _, err := db.ExecContext(ctx, "DROP TABLE messages"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("store failure was not returned by Run")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not return store failure")
	}
	if s.Ready() {
		t.Fatal("failed service remained ready")
	}
}

func TestBoundedOperationsCancelAndJoin(t *testing.T) {
	ctx := context.Background()
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "messages.db")})
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Run(runCtx) }()
	eventually(t, s.Ready)
	s.mu.Lock()
	active := s.active
	s.mu.Unlock()
	// Hold the only connection so all accepted queries wait in database/sql.
	conn, err := active.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	results := make(chan error, cap(active.slots))
	for range cap(active.slots) {
		go func() { _, err := s.Messages(ctx, b.NostrPublicKey().Hex()); results <- err }()
	}
	eventually(t, func() bool { return len(active.slots) == cap(active.slots) })
	if _, err := s.Messages(ctx, b.NostrPublicKey().Hex()); !errors.Is(err, ErrBusy) {
		t.Fatalf("unbounded operation queue: %v", err)
	}
	cancel()
	for range cap(active.slots) {
		select {
		case err := <-results:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("query not canceled: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("public operation not joined")
		}
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not join canceled operations")
	}
	if _, err := s.Messages(ctx, b.NostrPublicKey().Hex()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("accepted request after cleanup: %v", err)
	}
}

func TestNoPathRemainsQueuedBeyondFailureBudget(t *testing.T) {
	ctx := context.Background()
	a, b := newIdentity(t), newIdentity(t)
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, receiver)
	path := filepath.Join(t.TempDir(), "a.db")
	sender := NewService(Options{Identity: a, DatabasePath: path})
	stop := start(t, sender)
	m, err := sender.Send(ctx, b.NostrPublicKey().Hex(), "offline longer than the failure budget")
	if err != nil {
		t.Fatal(err)
	}
	stop()
	var online bool
	var first []byte
	sender.options.Deliver = func(ctx context.Context, _ string, payload []byte) error {
		if first == nil {
			first = append([]byte(nil), payload...)
		}
		if !bytes.Equal(first, payload) {
			t.Error("route absence changed persisted gift wrap")
		}
		if !online {
			return fmt.Errorf("recipient offline: %w", ErrNoPath)
		}
		return receiver.Receive(ctx, a.NostrPublicKey().Hex(), payload)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	active := &invocation{ctx: ctx, db: db}
	// Drive the real retry step with a due timestamp, without a minute-long wait.
	// There is no running sender worker while this deterministic driver owns it.
	for range 20 {
		before := time.Now().UnixMilli()
		if err := sender.retry(ctx, active); err != nil {
			t.Fatal(err)
		}
		var status, record string
		var attempts int
		var next int64
		if err := db.QueryRowContext(ctx, "SELECT status,record,attempts,next FROM messages WHERE id=?", m.ID).Scan(&status, &record, &attempts, &next); err != nil {
			t.Fatal(err)
		}
		stored, err := sender.decrypt(ctx, m.ID, record)
		if err != nil {
			t.Fatal(err)
		}
		if status != "queued" || stored.Status != "queued" || stored.Path != "" || attempts != 0 || next < before+4000 || next > time.Now().Add(4*time.Second).UnixMilli() {
			t.Fatalf("route absence exhausted budget or unbounded retry: status=%s attempts=%d next=%d", status, attempts, next)
		}
		if _, err := db.ExecContext(ctx, "UPDATE messages SET next=0 WHERE id=?", m.ID); err != nil {
			t.Fatal(err)
		}
	}
	online = true
	if err := sender.retry(ctx, active); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	sender.options.Deliver = nil
	start(t, sender)
	if got := messages(t, sender, b); len(got) != 1 || got[0].Status != "delivered" || got[0].ID != m.ID {
		t.Fatalf("no-path recovery: %+v", got)
	}
	if got := messages(t, receiver, a); len(got) != 1 || got[0].ID != m.ID {
		t.Fatalf("no-path receiver persistence: %+v", got)
	}
}
