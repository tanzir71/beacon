package events

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"fiatjaf.com/nostr/nip17"
	"github.com/tanzir71/beacon/internal/app/delivery"
)

func TestMultipathRetainsAllCountersAndOnlyBoundedRecentOffers(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "events.db"), Paths: func(context.Context, string) ([]DeliveryPath, error) {
		return []DeliveryPath{{Kind: PathInternet, Deliver: func(_ context.Context, _ string, payload []byte) (DeliveryResult, error) {
			payload[0] = '!'
			return DeliveryResult{Accepted: true}, nil
		}}}, nil
	}})
	db, err := sql.Open("sqlite", s.options.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	if err := s.initialize(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	rumor, wrap, err := nip17.PrepareMessage(t.Context(), "Bounded metadata while a recipient is offline", nil, a.Signer(), b.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(wrap)
	if err != nil {
		t.Fatal(err)
	}
	m := Message{ID: rumor.ID.Hex(), From: a.NostrPublicKey().Hex(), To: b.NostrPublicKey().Hex(), Body: rumor.Content, CreatedAt: int64(rumor.CreatedAt), Status: "queued"}
	if _, err := s.insert(t.Context(), db, m, m.To, payload, true); err != nil {
		t.Fatal(err)
	}
	invocation := &invocation{ctx: t.Context(), db: db}
	for range 100 {
		if err := s.retry(t.Context(), invocation); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(t.Context(), "UPDATE messages SET next=0 WHERE id=?", m.ID); err != nil {
			t.Fatal(err)
		}
	}
	var encoded string
	var original []byte
	if err := db.QueryRowContext(t.Context(), "SELECT record,wrapped FROM messages WHERE id=?", m.ID).Scan(&encoded, &original); err != nil {
		t.Fatal(err)
	}
	value, err := s.decrypt(t.Context(), m.ID, encoded)
	if err != nil || value.Status != "queued" || len(value.Paths) != 1 {
		t.Fatal("bounded history corrupted the queued event", value, err)
	}
	path := value.Paths[0]
	if path.Offers != 100 || path.Outcomes.Accepted != 100 || len(path.Recent) != MaxPathHistory || path.Recent[0].Offer != 101-MaxPathHistory || path.Recent[MaxPathHistory-1].Offer != 100 {
		t.Fatal("offers disappeared or history grew", path)
	}
	if string(original) != string(payload) {
		t.Fatal("a callback mutated stored ciphertext shared with another path")
	}
}

func TestMultipathWorstCaseMetadataFitsOriginalEncryptedRecordBound(t *testing.T) {
	a := newIdentity(t)
	s := NewService(Options{Identity: a})
	m := Message{ID: strings.Repeat("a", 64), From: a.NostrPublicKey().Hex(), To: a.NostrPublicKey().Hex(), Body: strings.Repeat("\x01", MaxBodyBytes), Status: "queued"}
	for _, kind := range []PathKind{PathBeacon, PathBeaconMailbox, PathInternet, PathInternetMailbox} {
		path := PathOutcome{Kind: kind, Status: "accepted", Offers: math.MaxUint64, StartedAt: math.MaxInt64, FinishedAt: math.MaxInt64, Outcomes: OutcomeCounts{Accepted: math.MaxUint64}}
		for index := range MaxPathHistory {
			path.Recent = append(path.Recent, PathAttempt{Offer: math.MaxUint64 - uint64(MaxPathHistory-1-index), Status: "accepted", StartedAt: math.MaxInt64, FinishedAt: math.MaxInt64})
		}
		m.Paths = append(m.Paths, path)
	}
	encoded, err := s.encrypt(t.Context(), m)
	if err != nil || len(encoded) > maxRecordBytes {
		t.Fatal("path metadata weakened the existing record bound", len(encoded), err)
	}
	if _, err := s.decrypt(t.Context(), m.ID, encoded); err != nil {
		t.Fatal("bounded metadata did not authenticate", err)
	}
}

// I12: both available lanes receive the same encrypted event, the later copy
// adds path evidence without another conversation entry or a changed first path.
func TestMultipathDeliversOnce(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "receiver.db")})
	start(t, receiver)
	started := make(chan PathKind, 2)
	internet, beacon := make(chan struct{}), make(chan struct{})
	var releaseInternet, releaseBeacon sync.Once
	defer releaseInternet.Do(func() { close(internet) })
	defer releaseBeacon.Do(func() { close(beacon) })
	path := filepath.Join(t.TempDir(), "sender.db")
	sender := NewService(Options{Identity: a, DatabasePath: path, Paths: func(context.Context, string) ([]DeliveryPath, error) {
		return []DeliveryPath{
			{Kind: PathBeacon, Deliver: func(ctx context.Context, _ string, payload []byte) (DeliveryResult, error) {
				started <- PathBeacon
				select {
				case <-ctx.Done():
					return DeliveryResult{}, ctx.Err()
				case <-beacon:
				}
				err := receiver.Receive(ctx, a.NostrPublicKey().Hex(), payload)
				return DeliveryResult{Acknowledged: err == nil}, err
			}},
			{Kind: PathInternet, Deliver: func(ctx context.Context, _ string, payload []byte) (DeliveryResult, error) {
				started <- PathInternet
				select {
				case <-ctx.Done():
					return DeliveryResult{}, ctx.Err()
				case <-internet:
				}
				err := receiver.ReceiveWrapped(ctx, payload)
				return DeliveryResult{Acknowledged: err == nil}, err
			}},
		}, nil
	}})
	stop := start(t, sender)
	message, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "One encrypted event offered to both paths")
	if err != nil {
		t.Fatal(err)
	}
	seen := make(map[PathKind]bool)
	for len(seen) < 2 {
		select {
		case kind := <-started:
			seen[kind] = true
		case <-time.After(time.Second):
			t.Fatal("a path waited for the other path to finish")
		}
	}
	before := messages(t, sender, b)[0]
	if len(before.Paths) != 2 || before.Status != "queued" {
		t.Fatal("offers were not durable before callbacks", before)
	}
	for _, offer := range before.Paths {
		if offer.Status != "attempting" || offer.Offers != 1 || offer.StartedAt <= 0 {
			t.Fatal("unclaimed offer reached callback", offer)
		}
	}
	releaseInternet.Do(func() { close(internet) })
	eventually(t, func() bool {
		value := messages(t, sender, b)[0]
		return value.Status == "delivered" && value.Path == "internet" && value.FirstPath == PathInternet
	})
	value := messages(t, sender, b)[0]
	if value.Paths[0].Status != "attempting" {
		t.Fatal("first arrival cancelled another offered path", value.Paths)
	}
	releaseBeacon.Do(func() { close(beacon) })
	eventually(t, func() bool {
		value := messages(t, sender, b)[0]
		return len(value.Paths) == 2 && value.Paths[0].Status == "delivered" && value.Paths[1].Status == "delivered"
	})
	if got := messages(t, receiver, a); len(got) != 1 || got[0].ID != message.ID {
		t.Fatal("multipath duplicated recipient presentation", got)
	}
	value = messages(t, sender, b)[0]
	for _, path := range value.Paths {
		if path.Offers != 1 || path.Outcomes.Delivered != 1 || len(path.Recent) != 1 || path.Recent[0].Status != "delivered" {
			t.Fatal("both completed paths must remain in delivery details", path)
		}
	}
	if value.FirstPath != PathInternet || value.Path != "internet" {
		t.Fatal("the second copy replaced the first confirmed path", value)
	}
	stop()
	reopened := NewService(Options{Identity: a, DatabasePath: path})
	start(t, reopened)
	value = messages(t, reopened, b)[0]
	if value.FirstPath != PathInternet || value.Path != "internet" || len(value.Paths) != 2 {
		t.Fatal("first/all path evidence lost on reopen", value)
	}
}

func TestMultipathAcceptanceIsNotArrivalAndEveryOfferObeysPolicy(t *testing.T) {
	for _, policy := range []delivery.Policy{{Mode: "automatic"}, {Mode: "internet"}, {Mode: "beacon"}, {Mode: "beacon", Cautious: true, MailboxOnly: true}} {
		t.Run(policy.Mode+map[bool]string{true: "-cautious", false: ""}[policy.Cautious], func(t *testing.T) {
			a, b := newIdentity(t), newIdentity(t)
			var counts [MaxDeliveryPaths]atomic.Int32
			kinds := []PathKind{PathBeacon, PathInternet, PathBeaconMailbox, PathInternetMailbox}
			s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "events.db"), Policy: func() delivery.Policy { return policy }, Paths: func(context.Context, string) ([]DeliveryPath, error) {
				var paths []DeliveryPath
				for index, kind := range kinds {
					paths = append(paths, DeliveryPath{Kind: kind, Deliver: func(context.Context, string, []byte) (DeliveryResult, error) {
						counts[index].Add(1)
						return DeliveryResult{Accepted: true}, nil
					}})
				}
				return paths, nil
			}})
			start(t, s)
			if _, err := s.Send(t.Context(), b.NostrPublicKey().Hex(), "Acceptance alone cannot mean Delivered"); err != nil {
				t.Fatal(err)
			}
			wanted := 0
			for index, kind := range kinds {
				family, mailbox := kind.policy()
				if policy.Allows(family, mailbox) {
					wanted++
					eventually(t, func() bool { return counts[index].Load() > 0 })
				}
			}
			eventually(t, func() bool {
				value := messages(t, s, b)[0]
				if len(value.Paths) != wanted {
					return false
				}
				for _, offer := range value.Paths {
					if offer.Status != "accepted" {
						return false
					}
				}
				return true
			})
			value := messages(t, s, b)[0]
			if value.Status != "queued" || value.Path != "" || value.FirstPath != "" {
				t.Fatal("transport acceptance invented arrival", value)
			}
			for index, kind := range kinds {
				family, mailbox := kind.policy()
				if !policy.Allows(family, mailbox) && counts[index].Load() != 0 {
					t.Fatal("policy-blocked path performed an offer", kind)
				}
			}
		})
	}
}

func TestMultipathInterruptedOfferReopensWithoutPhantomArrival(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	path := filepath.Join(t.TempDir(), "events.db")
	started := make(chan struct{}, 1)
	s := NewService(Options{Identity: a, DatabasePath: path, Paths: func(context.Context, string) ([]DeliveryPath, error) {
		return []DeliveryPath{{Kind: PathInternet, Deliver: func(ctx context.Context, _ string, _ []byte) (DeliveryResult, error) {
			started <- struct{}{}
			<-ctx.Done()
			return DeliveryResult{}, ctx.Err()
		}}}, nil
	}})
	stop := start(t, s)
	if _, err := s.Send(t.Context(), b.NostrPublicKey().Hex(), "Interrupted delivery"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("offer did not start")
	}
	stop()
	reopened := NewService(Options{Identity: a, DatabasePath: path})
	start(t, reopened)
	value := messages(t, reopened, b)[0]
	if value.Status != "queued" || value.FirstPath != "" || len(value.Paths) != 1 || value.Paths[0].Status != "interrupted" || value.Paths[0].Offers != 1 {
		t.Fatal("interrupted offer lost history or invented ACK", value)
	}
}

func TestMultipathRejectsDuplicateAndUnboundedSourcesBeforeIO(t *testing.T) {
	for _, duplicate := range []bool{false, true} {
		t.Run(map[bool]string{true: "duplicate", false: "oversized"}[duplicate], func(t *testing.T) {
			a, b := newIdentity(t), newIdentity(t)
			var calls atomic.Int32
			path := DeliveryPath{Kind: PathBeacon, Deliver: func(context.Context, string, []byte) (DeliveryResult, error) {
				calls.Add(1)
				return DeliveryResult{Acknowledged: true}, nil
			}}
			count := MaxDeliveryPaths + 1
			if duplicate {
				count = 2
			}
			s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "events.db"), Paths: func(context.Context, string) ([]DeliveryPath, error) {
				paths := make([]DeliveryPath, count)
				for index := range paths {
					paths[index] = path
				}
				return paths, nil
			}})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- s.Run(ctx) }()
			eventually(t, s.Ready)
			if _, err := s.Send(t.Context(), b.NostrPublicKey().Hex(), "Do not partially offer invalid sources"); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if !errors.Is(err, ErrDeliveryPaths) {
					t.Fatal("invalid source did not fail locally", err)
				}
			case <-time.After(time.Second):
				t.Fatal("invalid source retained its service")
			}
			if calls.Load() != 0 || s.Ready() {
				t.Fatal("invalid path set performed I/O or retained ownership")
			}
		})
	}
}
