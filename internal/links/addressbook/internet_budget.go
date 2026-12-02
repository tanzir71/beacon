package addressbook

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/policy"
)

const wanBudgetMarker = "beacon/wan-budget/v1:"
const internetRetryMarker = "beacon/internet-retry/v1:"

// Transport retry identity is the canonical WSS origin, not its editable path.
// Full signed URLs remain bound in every plan and source/permit revalidation.
func internetRetryKey(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return seedHash([]byte(parsed.Scheme + "://" + parsed.Host))
}

var (
	// ErrInternetBudget means a rolling distinct-destination ceiling was reached.
	ErrInternetBudget = i18n.Errorf("seeds.errorInternetBudget")
	// ErrInternetClock refuses backward clock movement beyond queued-call slack.
	ErrInternetClock = i18n.Errorf("seeds.errorInternetClock")
)

type wanDestination struct {
	IP   string `json:"ip"`
	Last int64  `json:"last"`
}
type wanBudgetState struct {
	Marker       string           `json:"marker"`
	UpdatedAt    int64            `json:"updated_at"`
	BurstUntil   int64            `json:"burst_until"`
	Destinations []wanDestination `json:"destinations"`
	PeerHistory  bool             `json:"peer_history,omitempty"`
}
type internetRetryState struct {
	URL         string `json:"url"`
	LastAttempt int64  `json:"last_attempt"`
	NextAttempt int64  `json:"next_attempt"`
	Step        int    `json:"step"`
	Attempts    uint64 `json:"attempts"`
}

// InternetReservation commits endpoint retry before resolution/connection work.
// It grants no network access. Copies share a single destination-claim marker.
type InternetReservation struct {
	book    *Book
	route   InternetSeedRoute
	state   internetRetryState
	granted bool
	used    *atomic.Bool
	dnsUsed *atomic.Int32
}

// Granted identifies a newly persisted retry plan, never a socket permission.
func (r *InternetReservation) Granted() bool { return r != nil && r.granted }

// NextAttempt retains the durable endpoint due time across source/store changes.
func (r *InternetReservation) NextAttempt() time.Time {
	if r == nil {
		return time.Time{}
	}
	return time.UnixMilli(r.state.NextAttempt)
}

// InternetPermit binds one admitted IP to one current retry/source and one use.
// Authorized hostname-to-IP resolution, address classification, current policy
// and connection capacity are separate
// mandatory transport checks; no resolver/socket operation is performed here.
type InternetPermit struct {
	reservation *InternetReservation
	address     netip.Addr
	used        *atomic.Bool
}

// WANBudgetSnapshot exposes conservative counts and limits, not physical dials.
type WANBudgetSnapshot struct {
	AdmittedHour int                   `json:"admitted_hour"`
	AdmittedDay  int                   `json:"admitted_day"`
	AfterReach   bool                  `json:"after_reach"`
	Limits       policy.InternetLimits `json:"limits"`
}

func validWANTime(now int64) bool {
	return now > 0 && now <= math.MaxInt64-int64(2*time.Hour/time.Millisecond)
}

func canonicalWANAddress(address netip.Addr) (netip.Addr, bool) {
	if address.Zone() != "" {
		return netip.Addr{}, false
	}
	address = address.Unmap()
	return address, address.IsGlobalUnicast() || address.IsLoopback()
}
func (s wanBudgetState) clock(now int64) (int64, error) {
	if !validWANTime(now) {
		return 0, ErrInternetClock
	}
	if now < s.UpdatedAt {
		if s.UpdatedAt-now > policy.Internet().ClockSlackMillis {
			return 0, ErrInternetClock
		}
		now = s.UpdatedAt // A queued observation cannot move a rolling window backward.
	}
	return now, nil
}
func (s wanBudgetState) snapshot(now int64) WANBudgetSnapshot {
	limits := policy.Internet()
	value := WANBudgetSnapshot{AfterReach: now < s.BurstUntil, Limits: limits}
	for _, destination := range s.Destinations {
		if now-destination.Last < limits.DaySeconds*1000 {
			value.AdmittedDay++
		}
		if now-destination.Last < limits.HourSeconds*1000 {
			value.AdmittedHour++
		}
	}
	return value
}
func (s *wanBudgetState) admit(address netip.Addr, now int64) error {
	var err error
	now, err = s.clock(now)
	if err != nil {
		return err
	}
	var valid bool
	address, valid = canonicalWANAddress(address)
	if !valid {
		return ErrSeedApproval
	}
	limits := policy.Internet()
	counts := s.snapshot(now)
	key := address.String()
	index := slices.IndexFunc(s.Destinations, func(value wanDestination) bool { return value.IP == key })
	newHour := index < 0 || now-s.Destinations[index].Last >= limits.HourSeconds*1000
	newDay := index < 0 || now-s.Destinations[index].Last >= limits.DaySeconds*1000
	hourLimit := limits.DestinationsHour
	if counts.AfterReach {
		hourLimit = limits.DestinationsAfterReach
	}
	if newHour && counts.AdmittedHour >= hourLimit || newDay && counts.AdmittedDay >= limits.DestinationsDay {
		return ErrInternetBudget
	}
	s.Destinations = slices.DeleteFunc(s.Destinations, func(value wanDestination) bool { return now-value.Last >= limits.DaySeconds*1000 })
	index = slices.IndexFunc(s.Destinations, func(value wanDestination) bool { return value.IP == key })
	if index < 0 {
		s.Destinations = append(s.Destinations, wanDestination{IP: key, Last: now})
	} else {
		s.Destinations[index].Last = now
	}
	slices.SortFunc(s.Destinations, func(a, b wanDestination) int { return strings.Compare(a.IP, b.IP) })
	s.UpdatedAt = now
	return nil
}

func (b *Book) readWANBudget(ctx context.Context, tx *sql.Tx) (wanBudgetState, error) {
	var payload string
	err := tx.QueryRowContext(ctx, "SELECT payload FROM wan_budget WHERE singleton=1").Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return wanBudgetState{Marker: wanBudgetMarker}, nil
	}
	if err != nil {
		return wanBudgetState{}, storeError(err)
	}
	var state wanBudgetState
	if len(payload) > maxCipher {
		return state, ErrStore
	}
	plain, err := b.id.Signer().Decrypt(ctx, payload, b.id.NostrPublicKey())
	if err != nil || json.Unmarshal([]byte(plain), &state) != nil || state.Marker != wanBudgetMarker || !validWANTime(state.UpdatedAt) || state.BurstUntil < 0 || state.BurstUntil > state.UpdatedAt+policy.Internet().HourSeconds*1000 || len(state.Destinations) > policy.Internet().DestinationsDay {
		return wanBudgetState{}, ErrStore
	}
	for index, value := range state.Destinations {
		ip, err := netip.ParseAddr(value.IP)
		canonical, valid := canonicalWANAddress(ip)
		if err != nil || !valid || canonical != ip || ip.String() != value.IP || value.Last <= 0 || value.Last > state.UpdatedAt || index > 0 && value.IP <= state.Destinations[index-1].IP {
			return wanBudgetState{}, ErrStore
		}
	}
	canonical, err := json.Marshal(state)
	if err != nil || !bytes.Equal(canonical, []byte(plain)) {
		return wanBudgetState{}, ErrStore
	}
	return state, nil
}
func (b *Book) writeWANBudget(ctx context.Context, tx *sql.Tx, state wanBudgetState) error {
	plain, err := json.Marshal(state)
	if err != nil {
		return err
	}
	payload, err := b.id.Signer().Encrypt(ctx, string(plain), b.id.NostrPublicKey())
	if err != nil {
		return storeError(err)
	}
	if len(payload) > maxCipher {
		return ErrStore
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO wan_budget(singleton,payload) VALUES(1,?) ON CONFLICT(singleton) DO UPDATE SET payload=excluded.payload", payload)
	return storeError(err)
}
func validInternetRetry(state internetRetryState) bool {
	canonical, ok := canonicalInternetEndpoint(state.URL)
	delay := state.NextAttempt - state.LastAttempt
	return ok && canonical == state.URL && validWANTime(state.LastAttempt) && state.NextAttempt > state.LastAttempt && delay >= 24000 && delay <= 4320000 && state.Step >= 0 && state.Step <= 3 && state.Attempts > 0
}
func (b *Book) readInternetRetry(ctx context.Context, tx *sql.Tx, endpoint string) (internetRetryState, error) {
	var payload string
	err := tx.QueryRowContext(ctx, "SELECT payload FROM internet_retry WHERE endpoint_id=?", internetRetryKey(endpoint)).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return internetRetryState{URL: endpoint}, nil
	}
	if err != nil {
		return internetRetryState{}, storeError(err)
	}
	return b.decodeInternetRetry(ctx, internetRetryKey(endpoint), payload)
}
func (b *Book) decodeInternetRetry(ctx context.Context, key, payload string) (internetRetryState, error) {
	var state internetRetryState
	if len(payload) > 8192 {
		return state, ErrStore
	}
	plain, err := b.id.Signer().Decrypt(ctx, payload, b.id.NostrPublicKey())
	if err != nil || !strings.HasPrefix(plain, internetRetryMarker) {
		return state, ErrStore
	}
	encoded := []byte(strings.TrimPrefix(plain, internetRetryMarker))
	if json.Unmarshal(encoded, &state) != nil || !validInternetRetry(state) || internetRetryKey(state.URL) != key {
		return internetRetryState{}, ErrStore
	}
	canonical, err := json.Marshal(state)
	if err != nil || !bytes.Equal(canonical, encoded) {
		return internetRetryState{}, ErrStore
	}
	return state, nil
}
func (b *Book) writeInternetRetry(ctx context.Context, tx *sql.Tx, state internetRetryState) error {
	plain, err := json.Marshal(state)
	if err != nil {
		return err
	}
	payload, err := b.id.Signer().Encrypt(ctx, internetRetryMarker+string(plain), b.id.NostrPublicKey())
	if err != nil {
		return storeError(err)
	}
	if len(payload) > 8192 {
		return ErrStore
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO internet_retry(endpoint_id,payload) VALUES(?,?) ON CONFLICT(endpoint_id) DO UPDATE SET payload=excluded.payload", internetRetryKey(state.URL), payload)
	return storeError(err)
}
func (b *Book) internetRouteTx(ctx context.Context, tx *sql.Tx, route InternetSeedRoute, now time.Time) error {
	if route.epoch == nil || route.epoch.ctx.Err() != nil || route.URL != route.url || b.seedEpochs[route.ListKey] != route.epoch {
		return ErrSeedApproval
	}
	_, review, err := decodeSeedBundle(route.wire, now)
	if err != nil || !review.Valid || review.Key != route.ListKey || review.Digest != route.Digest || review.ExpiresAt != route.ExpiresAt || !slices.Contains(review.InternetEndpoints, route.URL) {
		return ErrSeedApproval
	}
	current, exists, err := b.loadSeed(ctx, tx, route.ListKey)
	if err != nil {
		return err
	}
	if !exists || !current.state.Enabled || current.review.Digest != route.Digest {
		return ErrSeedApproval
	}
	return nil
}

// ReserveInternetDial persists the endpoint retry BEFORE resolution/network work.
// List renewal/removal/reapproval does not erase the bounded retry tombstone.
func (b *Book) ReserveInternetDial(ctx context.Context, route InternetSeedRoute, now time.Time) (*InternetReservation, error) {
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
	budget, err := b.readWANBudget(ctx, tx)
	if err != nil {
		return nil, err
	}
	at, err := budget.clock(now.UnixMilli())
	if err != nil {
		return nil, err
	}
	if err := b.internetRouteTx(ctx, tx, route, time.UnixMilli(at)); err != nil {
		return nil, err
	}
	state, err := b.readInternetRetry(ctx, tx, route.URL)
	if err != nil {
		return nil, err
	}
	if at < state.NextAttempt {
		return &InternetReservation{book: b, route: route, state: state}, nil
	}
	if state.Attempts == 0 {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM internet_retry").Scan(&count); err != nil {
			return nil, storeError(err)
		}
		if count >= policy.Internet().RetryTargets {
			return nil, ErrRetryFull
		}
	}
	if state.Attempts == math.MaxUint64 {
		return nil, ErrStore
	}
	state.URL = route.URL
	state.LastAttempt = at
	state.NextAttempt = time.UnixMilli(at).Add(policy.RetryDelay(state.Step)).UnixMilli()
	state.Step = min(state.Step+1, 3)
	state.Attempts++
	budget.UpdatedAt = at
	if err := b.writeInternetRetry(ctx, tx, state); err != nil {
		return nil, err
	}
	if err := b.writeWANBudget(ctx, tx, budget); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, storeError(err)
	}
	return &InternetReservation{book: b, route: route, state: state, granted: true, used: &atomic.Bool{}, dnsUsed: &atomic.Int32{}}, nil
}

func (b *Book) checkInternetReservation(ctx context.Context, tx *sql.Tx, reservation *InternetReservation, at int64) error {
	if !reservation.Granted() || reservation.book != b || reservation.used == nil || at < reservation.state.LastAttempt || at-reservation.state.LastAttempt >= policy.Internet().AttemptMillis {
		return ErrSeedApproval
	}
	if err := b.internetRouteTx(ctx, tx, reservation.route, time.UnixMilli(at)); err != nil {
		return err
	}
	current, err := b.readInternetRetry(ctx, tx, reservation.route.URL)
	if err != nil {
		return err
	}
	if current.LastAttempt != reservation.state.LastAttempt || current.Attempts != reservation.state.Attempts {
		return ErrSeedApproval
	}
	return nil
}

// GrantInternetDestination atomically charges a normalized actual IP before a
// socket can be attempted. Repeated addresses do not gain extra distinct slots.
// Each retry reservation yields exactly one immutable, one-use socket permit.
func (b *Book) GrantInternetDestination(ctx context.Context, reservation *InternetReservation, address netip.Addr, now time.Time) (*InternetPermit, error) {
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
	budget, err := b.readWANBudget(ctx, tx)
	if err != nil {
		return nil, err
	}
	at, err := budget.clock(now.UnixMilli())
	if err != nil {
		return nil, err
	}
	if err := b.checkInternetReservation(ctx, tx, reservation, at); err != nil {
		return nil, err
	}
	if reservation.used.Load() {
		return nil, ErrSeedApproval
	}
	if err := budget.admit(address, at); err != nil {
		return nil, err
	}
	if !reservation.used.CompareAndSwap(false, true) {
		return nil, ErrSeedApproval
	}
	if err := b.writeWANBudget(ctx, tx, budget); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, storeError(err)
	}
	return &InternetPermit{reservation: reservation, address: address.Unmap(), used: &atomic.Bool{}}, nil
}

// ConsumeInternetPermit revalidates source/retry/expiry and exact URL/IP after
// waits, at the socket boundary. It performs no I/O outside the local database.
// The caller must still bind IP to authorized resolution and enforce live delivery
// policy, address admission and shared
// connection capacity; the returned source context must own the connection.
func (b *Book) ConsumeInternetPermit(ctx context.Context, permit *InternetPermit, endpoint string, address netip.Addr, now time.Time) (context.Context, context.CancelFunc, error) {
	return b.ConsumeInternetPermitFor(ctx, ctx, permit, endpoint, address, now)
}

// ConsumeInternetPermitFor separates the short database operation from the
// connection lifetime. The source epoch still revokes the returned lease.
func (b *Book) ConsumeInternetPermitFor(ctx, lifetime context.Context, permit *InternetPermit, endpoint string, address netip.Addr, now time.Time) (context.Context, context.CancelFunc, error) {
	if err := lifetime.Err(); err != nil {
		return nil, nil, err
	}
	canonical, valid := canonicalWANAddress(address)
	if !valid || permit == nil || permit.used == nil || permit.reservation == nil || permit.reservation.book != b || endpoint != permit.reservation.route.URL || canonical != permit.address {
		return nil, nil, ErrSeedApproval
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, nil, ErrClosed
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	budget, err := b.readWANBudget(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	at, err := budget.clock(now.UnixMilli())
	if err != nil {
		return nil, nil, err
	}
	if err := b.checkInternetReservation(ctx, tx, permit.reservation, at); err != nil {
		return nil, nil, err
	}
	if !permit.used.CompareAndSwap(false, true) {
		return nil, nil, ErrSeedApproval
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, storeError(err)
	}
	route := permit.reservation.route
	lease, cancel := context.WithTimeout(lifetime, time.Unix(route.ExpiresAt, 0).Sub(time.UnixMilli(at)))
	stop := context.AfterFunc(route.epoch.ctx, cancel)
	return lease, func() { stop(); cancel() }, nil
}

// InternetDialSucceeded resets progression for the same live attempt, never its
// reserved due time. A stale result cannot modify a newer endpoint attempt.
func (b *Book) InternetDialSucceeded(ctx context.Context, reservation *InternetReservation, now time.Time) error {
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
	if reservation == nil || reservation.book != b || !reservation.Granted() {
		return ErrSeedApproval
	}
	if err := b.internetRouteTx(ctx, tx, reservation.route, now); err != nil {
		return err
	}
	state, err := b.readInternetRetry(ctx, tx, reservation.route.URL)
	if err != nil {
		return err
	}
	if state.LastAttempt != reservation.state.LastAttempt || state.Attempts != reservation.state.Attempts {
		return nil
	}
	state.Step = 0
	if err := b.writeInternetRetry(ctx, tx, state); err != nil {
		return err
	}
	return storeError(tx.Commit())
}

// NoteWANReachChange is for the owned reach observer, not a list/server claim.
// It enables the bounded one-hour burst without erasing destination history.
func (b *Book) NoteWANReachChange(ctx context.Context, now time.Time) error {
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
	state, err := b.readWANBudget(ctx, tx)
	if err != nil {
		return err
	}
	at, err := state.clock(now.UnixMilli())
	if err != nil {
		return err
	}
	state.UpdatedAt = at
	state.BurstUntil = at + policy.Internet().HourSeconds*1000
	if err := b.writeWANBudget(ctx, tx, state); err != nil {
		return err
	}
	return storeError(tx.Commit())
}

// WANBudget reports conservative admission counts, not successful physical dials.
// It exposes no endpoints, IPs, source identities or private retry records.
func (b *Book) WANBudget(ctx context.Context, now time.Time) (WANBudgetSnapshot, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return WANBudgetSnapshot{}, ErrClosed
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return WANBudgetSnapshot{}, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	state, err := b.readWANBudget(ctx, tx)
	if err != nil {
		return WANBudgetSnapshot{}, err
	}
	at, err := state.clock(now.UnixMilli())
	if err != nil {
		return WANBudgetSnapshot{}, err
	}
	return state.snapshot(at), nil
}

func (b *Book) validateInternetBudget(ctx context.Context, tx *sql.Tx) error {
	state, err := b.readWANBudget(ctx, tx)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT endpoint_id,payload FROM internet_retry LIMIT ?", policy.Internet().RetryTargets+1)
	if err != nil {
		return storeError(err)
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		var key, payload string
		if err := rows.Scan(&key, &payload); err != nil {
			return storeError(err)
		}
		retry, err := b.decodeInternetRetry(ctx, key, payload)
		if err != nil {
			return err
		}
		count++
		if count > policy.Internet().RetryTargets || state.UpdatedAt == 0 || retry.LastAttempt > state.UpdatedAt {
			return ErrStore
		}
	}
	if err := rows.Err(); err != nil {
		return storeError(err)
	}
	if state.PeerHistory {
		var peers int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM dial_state").Scan(&peers); err != nil {
			return storeError(err)
		}
		if peers == 0 {
			return ErrStore
		}
	}
	if count == 0 && !state.PeerHistory && len(state.Destinations) > 0 {
		return ErrStore
	}
	return storeError(rows.Err())
}
