package events

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"fiatjaf.com/nostr"
)

const MaxOfflineHostedBytes = MaxPhoneGuests*2048 + 128

type offlineHostedSet struct {
	Version int           `json:"version"`
	Claims  []nostr.Event `json:"claims"`
}

// ExportOfflineHosted exports only public signed host bindings of held phones
// with message history. Keys, names, cookies and sessions are never serialized.
// Use only the encrypted archive's private metadata, alongside selected work.
func (s *Service) ExportOfflineHosted(ctx context.Context) ([]byte, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	unlock, err := acquireOffline(ctx, a)
	if err != nil {
		return nil, err
	}
	defer unlock()
	codecs, err := s.offlinePhoneCodecs(ctx, a, a.db)
	if err != nil {
		return nil, err
	}
	rows, err := a.db.QueryContext(ctx, "SELECT DISTINCT owner FROM phone_messages ORDER BY owner LIMIT ?", MaxPhoneGuests+1)
	if err != nil {
		return nil, err
	}
	var owners []string
	for rows.Next() {
		var owner string
		if err := rows.Scan(&owner); err != nil {
			_ = rows.Close()
			return nil, err
		}
		owners = append(owners, owner)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	if len(owners) > MaxPhoneGuests {
		return nil, ErrStore
	}
	if len(owners) == 0 {
		return nil, nil
	}
	set := offlineHostedSet{Version: 1, Claims: make([]nostr.Event, 0, len(owners))}
	for _, owner := range owners {
		codec := codecs[owner]
		if codec == nil || codec == s {
			return nil, ErrStore
		}
		claim, err := s.hostedPhoneClaim(ctx, codec.options.Identity)
		if err != nil {
			return nil, err
		}
		set.Claims = append(set.Claims, claim)
	}
	wire, err := json.Marshal(set)
	if err != nil || len(wire) > MaxOfflineHostedBytes {
		return nil, ErrStore
	}
	return wire, ctx.Err()
}

// ImportOfflineHosted requires BOTH the phone's signature and endorsement by
// the cryptographically verified archive signer named as that phone's host.
// An expired binding is retained only as a non-dialing hint; no address or
// incoming/connection permission is imported. Verification precedes all writes.
func (s *Service) ImportOfflineHosted(ctx context.Context, signer string, wire []byte) (int, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	unlock, err := acquireOffline(ctx, a)
	if err != nil {
		return 0, err
	}
	defer unlock()
	if len(wire) == 0 {
		return 0, ctx.Err()
	}
	if len(wire) > MaxOfflineHostedBytes || !canonicalPublic(signer) {
		return 0, errReceipt
	}
	var set offlineHostedSet
	if json.Unmarshal(wire, &set) != nil || set.Version != 1 || len(set.Claims) == 0 || len(set.Claims) > MaxPhoneGuests {
		return 0, errReceipt
	}
	canonical, err := json.Marshal(set)
	if err != nil || !bytes.Equal(canonical, wire) {
		return 0, errReceipt
	}
	claims := make([]hostedClaim, len(set.Claims))
	previous := ""
	for index, event := range set.Claims {
		public := event.PubKey.Hex()
		if public <= previous || int64(event.CreatedAt) > time.Now().Unix()+5 {
			return 0, errReceipt
		}
		previous = public
		claim, err := s.verifyHostedClaim(event, public, signer, time.Unix(int64(event.CreatedAt), 0))
		if err != nil {
			return 0, err
		}
		claims[index] = claim
	}
	codecs, err := s.offlinePhoneCodecs(ctx, a, a.db)
	if err != nil {
		return 0, err
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	changed := 0
	for index, event := range set.Claims {
		if codecs[event.PubKey.Hex()] != nil {
			continue
		}
		old, _, err := s.readHostedRoute(ctx, tx, event.PubKey.Hex())
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
		if err == nil && (old.ID == event.ID || old.CreatedAt > event.CreatedAt) {
			continue
		}
		if err := s.saveHostedRoute(ctx, tx, event, claims[index]); err != nil {
			return 0, err
		}
		changed++
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return changed, nil
}
