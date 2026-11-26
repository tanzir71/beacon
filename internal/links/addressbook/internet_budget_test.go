package addressbook

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestInternetRetryAndDestinationReservationsSurviveRestart(t *testing.T) {
	m, curator, _ := seedFixture(t)
	m.Version = 2
	m.Entries = []SeedEntry{}
	m.InternetEndpoints = []string{"wss://a.example"}
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	review, err := ReviewSeedBundle(wire, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	owner := testIdentity(t)
	database := filepath.Join(t.TempDir(), "book.db")
	book, err := Open(t.Context(), database, owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	if _, err := book.ImportSeedBundle(t.Context(), wire, review.Digest, recordTime); err != nil {
		t.Fatal(err)
	}
	routes, err := book.InternetSeedRoutes(t.Context(), recordTime)
	if err != nil {
		t.Fatal(err)
	}
	reservation, err := book.ReserveInternetDial(t.Context(), routes[0], recordTime)
	if err != nil || !reservation.Granted() {
		t.Fatal("no initial retry reservation", err)
	}
	due := reservation.NextAttempt()
	if delta := due.Sub(recordTime); delta < 24*time.Second || delta > 36*time.Second {
		t.Fatal("retry jitter changed", delta)
	}
	ip := netip.MustParseAddr("203.0.113.7")
	permit, err := book.GrantInternetDestination(t.Context(), reservation, ip, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := book.GrantInternetDestination(t.Context(), reservation, ip, recordTime); err == nil {
		t.Fatal("retry reservation reused")
	}
	if _, cancel, err := book.ConsumeInternetPermit(t.Context(), permit, routes[0].URL, netip.MustParseAddr("203.0.113.8"), recordTime); err == nil {
		cancel()
		t.Fatal("permit widened destination")
	}
	ctx, cancel, err := book.ConsumeInternetPermit(t.Context(), permit, routes[0].URL, ip, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	if _, cancel, err := book.ConsumeInternetPermit(t.Context(), permit, routes[0].URL, ip, recordTime); err == nil {
		cancel()
		t.Fatal("socket permit reused")
	}
	if state, err := book.WANBudget(t.Context(), recordTime); err != nil || state.AdmittedHour != 1 || state.AdmittedDay != 1 {
		t.Fatal("admission not recorded", state, err)
	}
	if err := book.NoteWANReachChange(t.Context(), recordTime.Add(500*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if err := book.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("book close left permit live")
	}
	reopened, err := Open(t.Context(), database, owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reopened.Close() }()
	fresh, err := reopened.InternetSeedRoutes(t.Context(), recordTime)
	if err != nil {
		t.Fatal(err)
	}
	waiting, err := reopened.ReserveInternetDial(t.Context(), fresh[0], recordTime.Add(time.Second))
	if err != nil || waiting.Granted() || !waiting.NextAttempt().Equal(due) {
		t.Fatal("restart reset endpoint retry", err)
	}
	if _, err := reopened.GrantInternetDestination(t.Context(), reservation, ip, recordTime.Add(time.Second)); err == nil {
		t.Fatal("old book reservation revived")
	}
	if state, err := reopened.WANBudget(t.Context(), recordTime.Add(time.Second)); err != nil || state.AdmittedDay != 1 || !state.AfterReach {
		t.Fatal("restart reset destination budget", state, err)
	}
	m.IssuedAt++
	m.InternetEndpoints[0] = "wss://a.example/inbox"
	renewed, err := CreateSeedBundle(t.Context(), curator, m, recordTime.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	updated, err := ReviewSeedBundle(renewed, recordTime.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.ImportSeedBundle(t.Context(), renewed, updated.Digest, recordTime.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	fresh, err = reopened.InternetSeedRoutes(t.Context(), recordTime.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	next, err := reopened.ReserveInternetDial(t.Context(), fresh[0], due)
	if err != nil || !next.Granted() {
		t.Fatal("due retry refused", err)
	}
	if delay := next.NextAttempt().Sub(due); delay < 96*time.Second || delay > 144*time.Second {
		t.Fatal("endpoint progression reset", delay)
	}
	if _, err := reopened.ReserveInternetDial(t.Context(), fresh[0], recordTime); !errors.Is(err, ErrInternetClock) {
		t.Fatal("clock rollback refilled admission", err)
	}
	if err := reopened.InternetDialSucceeded(t.Context(), next, due); err != nil {
		t.Fatal(err)
	}
	waiting, err = reopened.ReserveInternetDial(t.Context(), fresh[0], due.Add(time.Second))
	if err != nil || waiting.Granted() || !waiting.NextAttempt().Equal(next.NextAttempt()) {
		t.Fatal("success brought due time forward", err)
	}
	third, err := reopened.ReserveInternetDial(t.Context(), fresh[0], next.NextAttempt())
	if err != nil {
		t.Fatal(err)
	}
	if delay := third.NextAttempt().Sub(next.NextAttempt()); delay < 24*time.Second || delay > 36*time.Second {
		t.Fatal("success did not reset progression", delay)
	}
	if err := reopened.InternetDialSucceeded(t.Context(), next, next.NextAttempt()); err != nil {
		t.Fatal(err)
	}
	fourth, err := reopened.ReserveInternetDial(t.Context(), fresh[0], third.NextAttempt())
	if err != nil {
		t.Fatal(err)
	}
	if delay := fourth.NextAttempt().Sub(third.NextAttempt()); delay < 96*time.Second || delay > 144*time.Second {
		t.Fatal("stale success reset newer progression", delay)
	}
}

func TestInternetRetryTombstonesAndWorstCaseCipherBounds(t *testing.T) {
	m, curator, _ := seedFixture(t)
	m.Version = 2
	m.Entries = []SeedEntry{}
	m.InternetEndpoints = []string{"wss://a.example"}
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	review, err := ReviewSeedBundle(wire, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	book, err := Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), testIdentity(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	if _, err := book.ImportSeedBundle(t.Context(), wire, review.Digest, recordTime); err != nil {
		t.Fatal(err)
	}
	routes, err := book.InternetSeedRoutes(t.Context(), recordTime)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := book.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	// Authenticated historical retries remain valid after their lists disappear.
	for index := range policy.Internet().RetryTargets {
		state := internetRetryState{URL: fmt.Sprintf("wss://history-%d.example", index), LastAttempt: recordTime.UnixMilli(), NextAttempt: recordTime.Add(30 * time.Second).UnixMilli(), Step: 1, Attempts: 1}
		if err := book.writeInternetRetry(t.Context(), tx, state); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.writeWANBudget(t.Context(), tx, wanBudgetState{Marker: wanBudgetMarker, UpdatedAt: recordTime.UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := book.ReserveInternetDial(t.Context(), routes[0], recordTime); !errors.Is(err, ErrRetryFull) {
		t.Fatal("list churn bypassed retry-history bound", err)
	}
	maximum := wanBudgetState{Marker: wanBudgetMarker, UpdatedAt: math.MaxInt64 - int64(2*time.Hour/time.Millisecond)}
	maximum.BurstUntil = maximum.UpdatedAt + int64(time.Hour/time.Millisecond)
	for index := range policy.Internet().DestinationsDay {
		maximum.Destinations = append(maximum.Destinations, wanDestination{IP: fmt.Sprintf("2001:ffff:ffff:ffff:ffff:ffff:ffff:%x", index+1), Last: maximum.UpdatedAt})
	}
	plain, err := json.Marshal(maximum)
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := book.id.Signer().Encrypt(t.Context(), string(plain), book.id.NostrPublicKey())
	if err != nil || len(encrypted) > maxCipher {
		t.Fatal("destination ledger weakened existing cipher bound", len(encrypted), err)
	}
	endpoint := "wss://a.example/" + strings.Repeat("x", 2048-len("wss://a.example/"))
	retry := internetRetryState{URL: endpoint, LastAttempt: maximum.UpdatedAt, NextAttempt: maximum.UpdatedAt + int64(time.Hour/time.Millisecond), Step: 3, Attempts: math.MaxUint64}
	plain, err = json.Marshal(retry)
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err = book.id.Signer().Encrypt(t.Context(), internetRetryMarker+string(plain), book.id.NostrPublicKey())
	if err != nil || len(encrypted) > 8192 {
		t.Fatal("endpoint retry exceeded its cipher ceiling", len(encrypted), err)
	}
	if _, err := book.decodeInternetRetry(t.Context(), internetRetryKey(endpoint), encrypted); err != nil {
		t.Fatal("maximum bounded retry did not authenticate", err)
	}
}

func TestInternetAdmissionRejectsCorruptStoreAndKeepsPrivateHistoryEncrypted(t *testing.T) {
	m, curator, _ := seedFixture(t)
	m.Version = 2
	m.Entries = []SeedEntry{}
	m.InternetEndpoints = []string{"wss://a.example"}
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	review, err := ReviewSeedBundle(wire, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	owner := testIdentity(t)
	database := filepath.Join(t.TempDir(), "book.db")
	book, err := Open(t.Context(), database, owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := book.ImportSeedBundle(t.Context(), wire, review.Digest, recordTime); err != nil {
		t.Fatal(err)
	}
	routes, err := book.InternetSeedRoutes(t.Context(), recordTime)
	if err != nil {
		t.Fatal(err)
	}
	reservation, err := book.ReserveInternetDial(t.Context(), routes[0], recordTime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := book.GrantInternetDestination(t.Context(), reservation, netip.MustParseAddr("203.0.113.7"), recordTime); err != nil {
		t.Fatal(err)
	}
	if err := book.Close(); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(filepath.Dir(database))
	if err != nil {
		t.Fatal(err)
	}
	data, err := root.ReadFile(filepath.Base(database))
	if closeErr := root.Close(); err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	if bytes.Contains(data, []byte(m.InternetEndpoints[0])) || bytes.Contains(data, []byte("203.0.113.7")) || bytes.Contains(data, []byte(wanBudgetMarker)) {
		t.Fatal("Internet admission history was plaintext")
	}
	db, err := sql.Open("sqlite", database)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var budget, retry, proof string
	if err := db.QueryRowContext(t.Context(), "SELECT payload FROM wan_budget").Scan(&budget); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(t.Context(), "SELECT payload FROM internet_retry").Scan(&retry); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(t.Context(), "SELECT proof FROM owner").Scan(&proof); err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []string{"UPDATE wan_budget SET payload='corrupt'", "UPDATE internet_retry SET payload='corrupt'", "DELETE FROM wan_budget", "DELETE FROM owner"} {
		if _, err := db.ExecContext(t.Context(), mutation); err != nil {
			t.Fatal(err)
		}
		opened, err := Open(t.Context(), database, owner)
		if err == nil {
			_ = opened.Close()
			t.Fatal("corrupted admission store opened", mutation)
		}
		if !errors.Is(err, ErrStore) {
			t.Fatal("wrong corruption refusal", err)
		}
		if _, err := db.ExecContext(t.Context(), "INSERT OR REPLACE INTO wan_budget(singleton,payload) VALUES(1,?)", budget); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(t.Context(), "UPDATE internet_retry SET payload=?", retry); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(t.Context(), "INSERT OR REPLACE INTO owner(singleton,proof) VALUES(1,?)", proof); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInternetDestinationPolicyHoldsForTenThousandHostileTicks(t *testing.T) {
	state := wanBudgetState{Marker: wanBudgetMarker}
	now := recordTime.UnixMilli()
	accepted := 0
	for index := range 10000 {
		ip := netip.MustParseAddr(fmt.Sprintf("2001:db8::%x", index+1))
		if err := state.admit(ip, now); err == nil {
			accepted++
		} else if !errors.Is(err, ErrInternetBudget) {
			t.Fatal(err)
		}
	}
	if accepted != 20 || len(state.Destinations) != 20 {
		t.Fatal("steady hourly limit changed", accepted, len(state.Destinations))
	}
	state.BurstUntil = now + int64(time.Hour/time.Millisecond)
	for index := 20; index < 100; index++ {
		if err := state.admit(netip.MustParseAddr(fmt.Sprintf("2001:db8::%x", index+1)), now); err == nil {
			accepted++
		}
	}
	if accepted != 60 {
		t.Fatal("reach-change ceiling changed", accepted)
	}
	// Repeated reach changes never erase usage in the rolling window.
	state.BurstUntil = now + int64(time.Hour/time.Millisecond)
	if err := state.admit(netip.MustParseAddr("2001:db8::ffff"), now); !errors.Is(err, ErrInternetBudget) {
		t.Fatal("reach flapping reset history", err)
	}
	for hour := 1; hour < 5; hour++ {
		at := now + int64(time.Duration(hour)*time.Hour/time.Millisecond)
		state.BurstUntil = at + int64(time.Hour/time.Millisecond)
		for index := range 60 {
			ip := netip.MustParseAddr(fmt.Sprintf("2001:db8:%x::%x", hour, index+1))
			if err := state.admit(ip, at); err == nil {
				accepted++
			}
		}
	}
	if accepted != 200 || len(state.Destinations) != 200 {
		t.Fatal("daily destination ceiling changed", accepted, len(state.Destinations))
	}
	if err := state.admit(netip.MustParseAddr("2001:db8:ff::1"), now+int64(24*time.Hour/time.Millisecond)); err != nil {
		t.Fatal("expired window failed to release capacity", err)
	}
}

func TestInternetBudgetRefusesScopedAndNonUnicastDestinations(t *testing.T) {
	for _, raw := range []string{"0.0.0.0", "::", "ff02::1", "255.255.255.255", "169.254.1.1", "::ffff:203.0.113.7%scope"} {
		state := wanBudgetState{Marker: wanBudgetMarker}
		if err := state.admit(netip.MustParseAddr(raw), recordTime.UnixMilli()); err == nil {
			t.Fatal("non-unicast/scoped destination admitted", raw)
		}
	}
}

func TestInternetPermitRechecksApprovalAndAttemptExpiry(t *testing.T) {
	m, curator, _ := seedFixture(t)
	m.Version = 2
	m.Entries = []SeedEntry{}
	m.InternetEndpoints = []string{"wss://a.example"}
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	review, err := ReviewSeedBundle(wire, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	book, err := Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), testIdentity(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	if _, err := book.ImportSeedBundle(t.Context(), wire, review.Digest, recordTime); err != nil {
		t.Fatal(err)
	}
	routes, err := book.InternetSeedRoutes(t.Context(), recordTime)
	if err != nil {
		t.Fatal(err)
	}
	reservation, err := book.ReserveInternetDial(t.Context(), routes[0], recordTime)
	if err != nil {
		t.Fatal(err)
	}
	ip := netip.MustParseAddr("203.0.113.9")
	permit, err := book.GrantInternetDestination(t.Context(), reservation, ip, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, recordTime); err != nil {
		t.Fatal(err)
	}
	if _, cancel, err := book.ConsumeInternetPermit(t.Context(), permit, routes[0].URL, ip, recordTime); err == nil {
		cancel()
		t.Fatal("revoked permit reached socket boundary")
	}
	if _, err := book.SetSeedEnabled(t.Context(), review.Key, true, recordTime); err != nil {
		t.Fatal(err)
	}
	if _, cancel, err := book.ConsumeInternetPermit(t.Context(), permit, routes[0].URL, ip, recordTime); err == nil {
		cancel()
		t.Fatal("re-enabled approval revived permit")
	}
	fresh, err := book.InternetSeedRoutes(t.Context(), reservation.NextAttempt())
	if err != nil {
		t.Fatal(err)
	}
	newer, err := book.ReserveInternetDial(t.Context(), fresh[0], reservation.NextAttempt())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := book.GrantInternetDestination(t.Context(), newer, ip, reservation.NextAttempt().Add(11*time.Second)); err == nil {
		t.Fatal("expired plan authorized another destination")
	}
}
