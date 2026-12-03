package events

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"strings"
	"unicode/utf8"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

const internetSourceMarker = "beacon/events/internet-source/v1"
const internetSeenMarker = "beacon/events/internet-seen/v1"

// InternetInventoryItem is a private committed-set snapshot, not a UI message.
type InternetInventoryItem struct {
	ID         nostr.ID
	CreatedAt  nostr.Timestamp
	deferred   bool
	unconsumed bool
	class      uint8
}

type internetSourceRecord struct {
	Marker   string `json:"marker"`
	ID       string `json:"id"`
	Endpoint string `json:"endpoint"`
}

type internetSeenRecord struct {
	Marker    string          `json:"marker"`
	Source    string          `json:"source"`
	ID        string          `json:"id"`
	MessageID string          `json:"message_id"`
	CreatedAt nostr.Timestamp `json:"created_at"`
	Deferred  bool            `json:"deferred,omitempty"`
	Retry     bool            `json:"retry,omitempty"`
	Class     uint8           `json:"class,omitempty"`
	Owner     string          `json:"owner,omitempty"` // Empty preserves legacy desktop journals.
}

type internetMessageRef struct{ owner, id string }

func validInventoryEndpoint(endpoint string) bool {
	u, err := url.Parse(endpoint)
	return err == nil && len(endpoint) <= 2048 && utf8.ValidString(endpoint) && u.Scheme == "wss" && u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && !u.ForceQuery && !strings.ContainsAny(endpoint, "\r\n\t ") && u.String() == endpoint
}

func (s *Service) inventoryEncrypt(ctx context.Context, value any) (string, error) {
	wire, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return s.options.Identity.Signer().Encrypt(ctx, string(wire), s.options.Identity.NostrPublicKey())
}

func (s *Service) inventoryDecrypt(ctx context.Context, encrypted string, value any) error {
	if len(encrypted) > 8192 {
		return ErrStore
	}
	plain, err := s.options.Identity.Signer().Decrypt(ctx, encrypted, s.options.Identity.NostrPublicKey())
	if err != nil || json.Unmarshal([]byte(plain), value) != nil {
		return ErrStore
	}
	return nil
}

func (s *Service) inventorySources(ctx context.Context, tx *sql.Tx) (map[string]string, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id,record FROM internet_sources LIMIT ?", policy.Internet().RetryTargets+1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	sources := make(map[string]string)
	endpoints := make(map[string]bool)
	for rows.Next() {
		var id, encrypted string
		var record internetSourceRecord
		if err := rows.Scan(&id, &encrypted); err != nil {
			return nil, err
		}
		if s.inventoryDecrypt(ctx, encrypted, &record) != nil || record.Marker != internetSourceMarker || record.ID != id || len(id) != 26 || !validInventoryEndpoint(record.Endpoint) || endpoints[record.Endpoint] || len(sources) >= policy.Internet().RetryTargets {
			return nil, ErrStore
		}
		sources[id], endpoints[record.Endpoint] = record.Endpoint, true
	}
	return sources, rows.Err()
}

func (s *Service) readInternetSeenRecord(ctx context.Context, id, source, encrypted string) (internetSeenRecord, error) {
	var record internetSeenRecord
	if s.inventoryDecrypt(ctx, encrypted, &record) != nil || record.Marker != internetSeenMarker || record.Source != source || record.ID != id || !canonicalEventID(id) || !canonicalEventID(record.MessageID) || record.CreatedAt < 0 || record.CreatedAt == math.MaxInt64 || record.Class > internetClassMessage || (record.Deferred || record.Retry) && record.Class == 0 || record.Deferred && record.Retry || record.Owner != "" && (!canonicalPublic(record.Owner) || record.Owner == s.options.Identity.NostrPublicKey().Hex()) {
		return internetSeenRecord{}, ErrStore
	}
	return record, nil
}

func (s *Service) readInternetSeen(ctx context.Context, id, source, encrypted string) (InternetInventoryItem, error) {
	record, err := s.readInternetSeenRecord(ctx, id, source, encrypted)
	if err != nil {
		return InternetInventoryItem{}, err
	}
	parsed, err := nostr.IDFromHex(id)
	if err != nil {
		return InternetInventoryItem{}, ErrStore
	}
	return InternetInventoryItem{ID: parsed, CreatedAt: record.CreatedAt, deferred: record.Deferred || record.Retry, unconsumed: record.Deferred, class: record.Class}, nil
}

func (s *Service) validateInternetInventory(ctx context.Context, tx *sql.Tx, messageIDs map[internetMessageRef]struct{}) error {
	sources, err := s.inventorySources(ctx, tx)
	if err != nil {
		return err
	}
	// Phone key indexes were authenticated earlier in this startup transaction.
	// Deferred originals need a held owner even before a message anchor exists.
	owners := map[string]bool{"": true}
	keys, err := tx.QueryContext(ctx, "SELECT public FROM phone_guests LIMIT ?", MaxPhoneGuests+1)
	if err != nil {
		return err
	}
	for keys.Next() {
		var owner string
		if keys.Scan(&owner) != nil || !canonicalPublic(owner) || owners[owner] || len(owners) > MaxPhoneGuests {
			_ = keys.Close()
			return ErrStore
		}
		owners[owner] = true
	}
	err = keys.Err()
	_ = keys.Close()
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT id,source,record FROM internet_seen LIMIT ?", MaxMessages+1)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		var id, source, record string
		if err := rows.Scan(&id, &source, &record); err != nil {
			return err
		}
		count++
		value, err := s.readInternetSeenRecord(ctx, id, source, record)
		if err != nil || sources[source] == "" || count > MaxMessages || !owners[value.Owner] {
			return ErrStore
		}
		if !value.Deferred || value.Class != internetClassMessage {
			if _, exists := messageIDs[internetMessageRef{owner: value.Owner, id: value.MessageID}]; !exists {
				return ErrStore
			}
		}
	}
	return rows.Err()
}

// InternetInventory exposes only packets committed from this exact source. A
// different source must replay its controls even if another source supplied them.
// The protocol snapshot is bounded by MaxMessages, independently of UI queries.
func (s *Service) InternetInventory(ctx context.Context, endpoint string) ([]InternetInventoryItem, error) {
	return s.internetRecoveryInventory(ctx, endpoint, false)
}

func (s *Service) internetRecoveryInventory(ctx context.Context, endpoint string, discoveries bool) ([]InternetInventoryItem, error) {
	return s.internetRecoveryInventoryFor(ctx, endpoint, discoveries, nil)
}

func (s *Service) internetRecoverySnapshot(ctx context.Context, endpoint string, scope *invocation) ([]InternetInventoryItem, error) {
	op, cancel := internetOperation(ctx)
	cursor, err := s.beginInternetInventory(op, endpoint, scope)
	cancel()
	if err != nil {
		return nil, err
	}
	items := make([]InternetInventoryItem, 0, cursor.capacity)
	for !cursor.done {
		op, cancel := internetOperation(ctx)
		page, err := s.nextInternetInventory(op, cursor)
		cancel()
		if err != nil {
			return nil, err
		} // A failed prefix is never a reconciled snapshot.
		items = append(items, page...)
	}
	return items, nil
}

func (s *Service) internetRecoveryInventoryFor(ctx context.Context, endpoint string, discoveries bool, scope *invocation) ([]InternetInventoryItem, error) {
	if !validInventoryEndpoint(endpoint) {
		return nil, ErrStore
	}
	a, ctx, release, err := s.acquireFor(ctx, scope)
	if err != nil {
		return nil, err
	}
	defer release()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	sources, err := s.inventorySources(ctx, tx)
	if err != nil {
		return nil, err
	}
	var source string
	for id, value := range sources {
		if value == endpoint {
			source = id
		}
	}
	items := make([]InternetInventoryItem, 0)
	if source == "" {
		return items, nil
	}
	rows, err := tx.QueryContext(ctx, "SELECT id,record FROM internet_seen WHERE source=? ORDER BY id LIMIT ?", source, MaxMessages+1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		var id, record string
		if err := rows.Scan(&id, &record); err != nil {
			return nil, err
		}
		item, err := s.readInternetSeen(ctx, id, source, record)
		count++
		if err != nil || count > MaxMessages {
			return nil, ErrStore
		}
		if discoveries || !item.unconsumed {
			items = append(items, item)
		}
	}
	return items, rows.Err()
}

// ReceiveInternet commits an authenticated message/control and its source-set
// checkpoint atomically. A valid packet postponed by a business queue retains
// encrypted discovery metadata and returns a Busy-compatible error; it stays
// absent from InternetInventory until consumed. Invalid packets and a full
// checkpoint store create no discovery. This method performs no network I/O.
func (s *Service) ReceiveInternet(ctx context.Context, endpoint string, packet []byte) error {
	return s.receiveInternetFor(ctx, endpoint, packet, nil)
}

func (s *Service) receiveInternetFor(ctx context.Context, endpoint string, packet []byte, scope *invocation) error {
	if !validInventoryEndpoint(endpoint) {
		return ErrStore
	}
	return s.receiveInternetOwned(ctx, endpoint, packet, scope)
}

func (s *Service) internetCheckpoint(ctx context.Context, endpoint string, event, rumor nostr.Event) func(*sql.Tx) error {
	return s.internetCheckpointState(ctx, endpoint, event, rumor, false)
}

func (s *Service) internetCheckpointState(ctx context.Context, endpoint string, event, rumor nostr.Event, deferred bool, owners ...string) func(*sql.Tx) error {
	if endpoint == "" {
		return nil
	}
	messageID := rumor.ID.Hex()
	owner := ""
	if len(owners) == 1 {
		owner = owners[0]
	}
	class := internetPacketClass(rumor)
	if isReceipt(rumor) {
		var body struct {
			MessageID string `json:"message_id"`
		}
		if json.Unmarshal([]byte(rumor.Content), &body) != nil {
			messageID = ""
		} else {
			messageID = body.MessageID
		}
	}
	return func(tx *sql.Tx) error {
		if !canonicalEventID(messageID) || event.CreatedAt < 0 || event.CreatedAt == math.MaxInt64 || len(owners) > 1 || owner != "" && (!canonicalPublic(owner) || owner == s.options.Identity.NostrPublicKey().Hex()) {
			return ErrStore
		}
		sources, err := s.inventorySources(ctx, tx)
		if err != nil {
			return err
		}
		var source string
		for id, value := range sources {
			if value == endpoint {
				source = id
			}
		}
		if source == "" {
			if len(sources) >= policy.Internet().RetryTargets {
				return ErrBusy
			}
			source = rand.Text() // Database grouping nonce, never an identity or protocol key.
			record, err := s.inventoryEncrypt(ctx, internetSourceRecord{Marker: internetSourceMarker, ID: source, Endpoint: endpoint})
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO internet_sources(id,record) VALUES(?,?)", source, record); err != nil {
				return err
			}
		}
		var existing string
		err = tx.QueryRowContext(ctx, "SELECT record FROM internet_seen WHERE id=? AND source=?", event.ID.Hex(), source).Scan(&existing)
		if err == nil {
			previous, err := s.readInternetSeenRecord(ctx, event.ID.Hex(), source, existing)
			if err != nil || previous.Owner != owner || previous.MessageID != messageID || previous.CreatedAt != event.CreatedAt {
				return ErrStore
			}
			item := InternetInventoryItem{deferred: previous.Deferred || previous.Retry, unconsumed: previous.Deferred}
			if item.deferred == deferred {
				return nil
			}
			record, err := s.inventoryEncrypt(ctx, internetSeenRecord{Marker: internetSeenMarker, Source: source, ID: event.ID.Hex(), MessageID: messageID, CreatedAt: event.CreatedAt, Deferred: deferred && item.unconsumed, Retry: deferred && !item.unconsumed, Class: class, Owner: owner})
			if err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, "UPDATE internet_seen SET record=? WHERE id=? AND source=?", record, event.ID.Hex(), source)
			return err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM internet_seen").Scan(&count); err != nil {
			return err
		}
		if count >= MaxMessages {
			return ErrBusy
		}
		record, err := s.inventoryEncrypt(ctx, internetSeenRecord{Marker: internetSeenMarker, Source: source, ID: event.ID.Hex(), MessageID: messageID, CreatedAt: event.CreatedAt, Deferred: deferred, Class: class, Owner: owner})
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO internet_seen(id,source,record) VALUES(?,?,?)", event.ID.Hex(), source, record)
		return err
	}
}

func commitCheckpoint(tx *sql.Tx, checkpoint func(*sql.Tx) error) error {
	if checkpoint != nil {
		if err := checkpoint(tx); err != nil {
			return err
		}
	}
	return tx.Commit()
}
