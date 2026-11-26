package events

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip59"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestStartupAuthenticatesMaximumMessageStoreBeforeReadiness(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "maximum.db")})
	stop := start(t, s)
	stop()
	db, err := sql.Open("sqlite", s.options.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(t.Context(), "PRAGMA max_page_count=32768"); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	sources := make([]string, policy.Internet().RetryTargets)
	for index := range sources {
		sources[index] = rand.Text()
		record, err := s.inventoryEncrypt(t.Context(), internetSourceRecord{Marker: internetSourceMarker, ID: sources[index], Endpoint: fmt.Sprintf("wss://capacity.example/source/%d", index)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(t.Context(), "INSERT INTO internet_sources(id,record) VALUES(?,?)", sources[index], record); err != nil {
			t.Fatal(err)
		}
	}
	messageInsert, err := tx.PrepareContext(t.Context(), "INSERT INTO messages(id,peer,created,status,record,wrapped,outgoing) VALUES(?,?,?,?,?,?,0)")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = messageInsert.Close() }()
	wrapInsert, err := tx.PrepareContext(t.Context(), "INSERT INTO giftwraps(id,rumor,recipient,created,author,payload) VALUES(?,?,?,?,?,?)")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = wrapInsert.Close() }()
	seenInsert, err := tx.PrepareContext(t.Context(), "INSERT INTO internet_seen(id,source,record) VALUES(?,?,?)")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = seenInsert.Close() }()
	// Bulk storage setup uses genuine distinct SDK rumors, seals, ephemeral
	// envelopes and identity encryption. It does not claim network deliveries.
	type prepared struct {
		message Message
		wrap    nostr.Event
		packet  []byte
		record  string
		seen    string
		source  string
		err     error
	}
	created := nostr.Now()
	build := func(index int) (value prepared) {
		rumor := nostr.Event{Kind: nostr.KindDirectMessage, PubKey: a.NostrPublicKey(), CreatedAt: created, Tags: nostr.Tags{{"p", b.NostrPublicKey().Hex()}}, Content: fmt.Sprintf("genuine capacity message %d", index)}
		rumor.ID = rumor.GetID()
		value.wrap, value.err = nip59.GiftWrap(rumor, b.NostrPublicKey(), func(plain string) (string, error) {
			return a.Signer().Encrypt(t.Context(), plain, b.NostrPublicKey())
		}, func(event *nostr.Event) error { return a.Signer().SignEvent(t.Context(), event) }, nil)
		if value.err != nil {
			return value
		}
		value.packet, value.err = value.wrap.MarshalJSON()
		if value.err != nil {
			return value
		}
		value.message = Message{ID: rumor.ID.Hex(), From: a.NostrPublicKey().Hex(), To: b.NostrPublicKey().Hex(), Body: rumor.Content, CreatedAt: int64(created), Status: "delivered"}
		value.record, value.err = s.encrypt(t.Context(), value.message)
		if value.err != nil {
			return value
		}
		value.source = sources[index%len(sources)]
		value.seen, value.err = s.inventoryEncrypt(t.Context(), internetSeenRecord{Marker: internetSeenMarker, Source: value.source, ID: value.wrap.ID.Hex(), MessageID: rumor.ID.Hex(), CreatedAt: value.wrap.CreatedAt, Class: internetClassMessage})
		return value
	}
	ctx, cancel := context.WithCancel(t.Context())
	values := make(chan prepared, MaxDeliveryPaths)
	var next atomic.Int32
	var workers sync.WaitGroup
	for range MaxDeliveryPaths {
		workers.Go(func() {
			for {
				index := int(next.Add(1) - 1)
				if index >= MaxMessages || ctx.Err() != nil {
					return
				}
				value := build(index)
				select {
				case <-ctx.Done():
					return
				case values <- value:
				}
			}
		})
	}
	done := make(chan struct{})
	go func() { workers.Wait(); close(values); close(done) }()
	defer func() { cancel(); <-done }()
	started := time.Now()
	var first, last prepared
	count := 0
	for value := range values {
		if value.err != nil {
			t.Fatal(value.err)
		}
		if _, err := messageInsert.ExecContext(t.Context(), value.message.ID, value.message.From, value.message.CreatedAt, value.message.Status, value.record, value.packet); err != nil {
			t.Fatal(err)
		}
		if _, err := wrapInsert.ExecContext(t.Context(), value.wrap.ID.Hex(), value.message.ID, value.message.To, int64(value.wrap.CreatedAt), value.wrap.PubKey.Hex(), value.packet); err != nil {
			t.Fatal(err)
		}
		if _, err := seenInsert.ExecContext(t.Context(), value.wrap.ID.Hex(), value.source, value.seen); err != nil {
			t.Fatal(err)
		}
		if count == 0 {
			first = value
		}
		last = value
		count++
		if count%1000 == 0 {
			t.Logf("prepared %d genuine encrypted messages/envelopes/journal entries in %s", count, time.Since(started))
		}
	}
	if count != MaxMessages {
		t.Fatal("incomplete genuine fixture", count)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var pages, pageBytes int64
	if err := db.QueryRowContext(t.Context(), "PRAGMA page_count").Scan(&pages); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(t.Context(), "PRAGMA page_size").Scan(&pageBytes); err != nil || pages*pageBytes > 128*1024*1024 {
		t.Fatal("genuine full-store fixture exceeded the existing database ceiling", pages, pageBytes, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	wire, err := readStoreFile(s.options.DatabasePath)
	if err != nil || bytes.Contains(wire, []byte(first.message.Body)) || bytes.Contains(wire, []byte(last.message.Body)) || bytes.Contains(wire, []byte("wss://capacity.example/source/")) {
		t.Fatal("full-store fixture exposed message or source plaintext", err)
	}
	for _, sample := range []prepared{first, last} {
		rumor, err := s.unwrap(t.Context(), sample.wrap)
		if err != nil || rumor.ID.Hex() != sample.message.ID || rumor.Content != sample.message.Body {
			t.Fatal("genuine envelope did not authenticate its canonical message", err)
		}
	}
	for _, mode := range []string{"indexed", "backfill"} {
		if mode == "backfill" {
			db, err = sql.Open("sqlite", s.options.DatabasePath)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(t.Context(), "DELETE FROM giftwraps"); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
		}
		t.Run(mode, func(t *testing.T) {
			started := time.Now()
			stop := startMaximumMessageStore(t, s)
			defer stop()
			t.Logf("authenticated %d messages/envelopes/journal entries and %d sources in %s", MaxMessages, len(sources), time.Since(started))
			if err := s.ReceiveWrapped(t.Context(), first.packet); err != nil {
				t.Fatal("full store refused a genuine duplicate", err)
			}
			if err := s.ReceiveWrapped(t.Context(), prepare(t, a, b, "must not overflow the genuine full store")); err == nil {
				t.Fatal("full store accepted another genuine message")
			}
			active, ctx, release, err := s.acquire(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			var messages, wraps, seen, sourceCount int
			if err := active.db.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM messages),(SELECT count(*) FROM giftwraps),(SELECT count(*) FROM internet_seen),(SELECT count(*) FROM internet_sources)").Scan(&messages, &wraps, &seen, &sourceCount); err != nil || messages != MaxMessages || wraps != MaxMessages || seen != MaxMessages || sourceCount != len(sources) {
				t.Fatal("startup/backfill/admission changed full-store counts", messages, wraps, seen, sourceCount, err)
			}
		})
	}
	db, err = sql.Open("sqlite", s.options.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	last.wrap.Sig[0] ^= 1
	packet, err := json.Marshal(last.wrap)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "DELETE FROM giftwraps; UPDATE messages SET wrapped=? WHERE id=?", packet, last.message.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancelCorrupt := context.WithTimeout(t.Context(), time.Minute)
	defer cancelCorrupt()
	if err := s.Run(ctx); !errors.Is(err, ErrStore) || ctx.Err() != nil || s.Ready() {
		t.Fatal("invalid final signature reached readiness or timed out", err, ctx.Err())
	}
	db, err = sql.Open("sqlite", s.options.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	var backfilled int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM giftwraps").Scan(&backfilled); err != nil || backfilled != 0 {
		t.Fatal("invalid final signature committed tentative full-store backfill", backfilled, err)
	}
}

// A full store contains 10,000 distinct signature checks in addition to record
// and journal authentication. This is a test-owner deadline, not a transport or
// application timeout. Existing five-second readiness tests keep their bounds.
func startMaximumMessageStore(t *testing.T, s *Service) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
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
				t.Error("maximum-store Run did not join its operations")
			}
			if s.Ready() {
				t.Error("maximum-store service ready after Run stopped")
			}
		})
	}
	t.Cleanup(stop)
	deadline := time.Now().Add(time.Minute)
	for time.Now().Before(deadline) {
		if s.Ready() {
			return stop
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("maximum-store authentication did not finish within its test-owner deadline")
	return stop
}
