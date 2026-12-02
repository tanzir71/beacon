package addressbook

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync/atomic"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

const dialMarker = "beacon/address-book/dial/v1:"

type dialState struct {
	PublicKey   string `json:"public_key"`
	RecordID    string `json:"record_id"`
	LastAttempt int64  `json:"last_attempt"`
	NextAttempt int64  `json:"next_attempt"`
	Step        int    `json:"step"`
	SeedOrigin  bool   `json:"seed_origin,omitempty"`
}

// DialReservation is a persisted due time and an optional claimed retry receipt.
type DialReservation struct {
	state   dialState
	granted bool
	used    *atomic.Bool
	seed    *SeedRoute
	book    *Book
	claims  *atomic.Uint32
}

// Granted separates a newly claimed attempt from an existing future due time.
func (r *DialReservation) Granted() bool { return r != nil && r.granted }

// Matches binds a granted receipt to the exact signed event selected by routing.
func (r *DialReservation) Matches(public, recordID string) bool {
	return r.Granted() && r.state.PublicKey == public && r.state.RecordID == recordID
}

// Consume binds one granted receipt to one transport-source lease. Value copies
// share the use marker; a retry must return to the persisted scheduler.
func (r *DialReservation) Consume(public, recordID string) bool {
	return r.Matches(public, recordID) && r.used != nil && r.used.CompareAndSwap(false, true)
}

// NextAttempt reports the persisted earliest time, even after a process restart.
func (r *DialReservation) NextAttempt() time.Time { return time.UnixMilli(r.state.NextAttempt) }

// ReserveDial atomically commits a retry step BEFORE network I/O. It requires the
// latest stored authentic record; refreshed addresses cannot reset peer backoff.
// A non-granted receipt reports the existing due time; nil means superseded.
// Neither result grants transport access.
func (b *Book) ReserveDial(ctx context.Context, wire []byte, now time.Time) (*DialReservation, error) {
	v, err := decodeRecord(wire)
	if err != nil {
		return nil, err
	}
	if err := validAt(v.record, now); err != nil {
		return nil, err
	}
	if now.UnixMilli() <= 0 || now.UnixMilli() > math.MaxInt64-int64(2*time.Hour/time.Millisecond) {
		return nil, ErrRecord
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, ErrClosed
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	var encrypted string
	err = tx.QueryRowContext(ctx, "SELECT payload FROM records WHERE public_key=?", v.record.PublicKey).Scan(&encrypted)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrRecord
	}
	if err != nil {
		return nil, storeError(err)
	}
	current, err := b.decrypt(ctx, v.record.PublicKey, encrypted)
	if err != nil {
		return nil, err
	}
	if current.event.ID != v.event.ID {
		return nil, nil
	}
	reservation, err := b.reserveDialState(ctx, tx, v.record.PublicKey, v.event.ID.Hex(), now, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, storeError(err)
	}
	return reservation, nil
}

func (b *Book) reserveDialState(ctx context.Context, tx *sql.Tx, public, recordID string, now time.Time, seed bool) (*DialReservation, error) {
	if now.UnixMilli() <= 0 || now.UnixMilli() > math.MaxInt64-int64(2*time.Hour/time.Millisecond) {
		return nil, ErrRecord
	}
	state, err := b.loadDialState(ctx, tx, public)
	if err != nil {
		return nil, err
	}
	if now.UnixMilli() < state.NextAttempt {
		return &DialReservation{state: state}, nil
	}
	if state.LastAttempt == 0 {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM dial_state").Scan(&count); err != nil {
			return nil, storeError(err)
		}
		if count >= maxDialStates {
			return nil, ErrRetryFull
		}
	}
	state.SeedOrigin = state.SeedOrigin || seed
	state.RecordID = recordID
	state.LastAttempt = now.UnixMilli()
	state.NextAttempt = now.Add(policy.RetryDelay(state.Step)).UnixMilli()
	state.Step = min(state.Step+1, 3)
	if err := b.saveDialState(ctx, tx, state); err != nil {
		return nil, err
	}
	return &DialReservation{state: state, granted: true, used: &atomic.Bool{}, book: b, claims: &atomic.Uint32{}}, nil
}

// DialSucceeded resets progression for the current receipt without bringing its
// due time forward. A delayed result cannot reset a newer attempt's progression.
func (b *Book) DialSucceeded(ctx context.Context, receipt *DialReservation) error {
	if !receipt.Granted() || !validDialState(receipt.state) {
		return ErrRecord
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return ErrClosed
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	state, err := b.loadDialState(ctx, tx, receipt.state.PublicKey)
	if err != nil {
		return err
	}
	if state.RecordID != receipt.state.RecordID || state.LastAttempt != receipt.state.LastAttempt {
		return nil
	}
	state.Step = 0
	if err := b.saveDialState(ctx, tx, state); err != nil {
		return err
	}
	return storeError(tx.Commit())
}

func validDialState(s dialState) bool {
	public, err := hex.DecodeString(s.PublicKey)
	if err != nil || len(public) != 32 || hex.EncodeToString(public) != s.PublicKey {
		return false
	}
	id, err := hex.DecodeString(s.RecordID)
	delay := s.NextAttempt - s.LastAttempt
	return err == nil && len(id) == 32 && hex.EncodeToString(id) == s.RecordID && s.LastAttempt > 0 &&
		s.NextAttempt > s.LastAttempt && delay >= 24000 && delay <= 4320000 && s.Step >= 0 && s.Step <= 3
}

func (b *Book) decodeDialState(ctx context.Context, public, payload string) (dialState, error) {
	if len(payload) > 2048 {
		return dialState{}, ErrStore
	}
	plain, err := b.id.Signer().Decrypt(ctx, payload, b.id.NostrPublicKey())
	if err != nil || !strings.HasPrefix(plain, dialMarker) {
		return dialState{}, ErrStore
	}
	encoded := []byte(strings.TrimPrefix(plain, dialMarker))
	var state dialState
	if json.Unmarshal(encoded, &state) != nil || !validDialState(state) || state.PublicKey != public {
		return dialState{}, ErrStore
	}
	canonical, err := json.Marshal(state)
	if err != nil || !bytes.Equal(canonical, encoded) {
		return dialState{}, ErrStore
	}
	return state, nil
}

func (b *Book) loadDialState(ctx context.Context, tx *sql.Tx, public string) (dialState, error) {
	var payload string
	err := tx.QueryRowContext(ctx, "SELECT payload FROM dial_state WHERE public_key=?", public).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return dialState{PublicKey: public}, nil
	}
	if err != nil {
		return dialState{}, storeError(err)
	}
	return b.decodeDialState(ctx, public, payload)
}

func (b *Book) saveDialState(ctx context.Context, tx *sql.Tx, state dialState) error {
	encoded, err := json.Marshal(state)
	if err != nil {
		return ErrStore
	}
	payload, err := b.id.Signer().Encrypt(ctx, dialMarker+string(encoded), b.id.NostrPublicKey())
	if err != nil {
		return storeError(err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO dial_state(public_key,payload) VALUES(?,?)
		ON CONFLICT(public_key) DO UPDATE SET payload=excluded.payload`, state.PublicKey, payload)
	return storeError(err)
}

func (b *Book) validateDialStates(ctx context.Context, tx *sql.Tx) error {
	_, err := b.readSeedLists(ctx, tx)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT d.public_key,d.payload,r.public_key FROM dial_state d
		LEFT JOIN records r ON r.public_key=d.public_key LIMIT ?`, maxDialStates+1)
	if err != nil {
		return storeError(err)
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		var public, payload string
		var bound sql.NullString
		if err := rows.Scan(&public, &payload, &bound); err != nil {
			return storeError(err)
		}
		count++
		if count > maxDialStates {
			return ErrStore
		}
		state, err := b.decodeDialState(ctx, public, payload)
		if err != nil {
			return err
		}
		// Removed seed targets retain authenticated retry history, never authority.
		if !bound.Valid && !state.SeedOrigin {
			return ErrStore
		}
	}
	return storeError(rows.Err())
}
