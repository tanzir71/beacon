package addressbook

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestSeedRouteCannotEditAuthorityOrLifetime(t *testing.T) {
	m, curator, _ := seedFixture(t)
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	review, _ := ReviewSeedBundle(wire, recordTime)
	b, err := Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), testIdentity(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	if _, err := b.ImportSeedBundle(t.Context(), wire, review.Digest, recordTime); err != nil {
		t.Fatal(err)
	}
	routes, err := b.SeedRoutes(t.Context(), recordTime)
	if err != nil || len(routes) != 1 {
		t.Fatal(err)
	}
	for _, mutate := range []func(*SeedRoute){
		func(r *SeedRoute) { r.ExpiresAt++ },
		func(r *SeedRoute) { r.ListKey = fmt.Sprintf("%064x", 1) },
		func(r *SeedRoute) { r.Digest = fmt.Sprintf("%064x", 1) },
		func(r *SeedRoute) { r.Entry.Roles = []string{"relay"} },
	} {
		route := routes[0]
		route.Entry = cloneSeedEntry(route.Entry)
		mutate(&route)
		if receipt, err := b.ReserveSeedDial(t.Context(), route, recordTime); !errors.Is(err, ErrSeedApproval) || receipt != nil {
			t.Fatal("edited route acquired authority", err)
		}
	}
	if receipt, err := b.ReserveSeedDial(t.Context(), routes[0], recordTime); err != nil || !receipt.Granted() {
		t.Fatal("invalid route spent the retry", err)
	}
}

func TestSeedRetryHistoryHasAHardLifetimeBound(t *testing.T) {
	b, err := Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), testIdentity(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	tx, err := b.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	for index := 1; index <= maxDialStates; index++ {
		state := dialState{PublicKey: fmt.Sprintf("%064x", index), RecordID: fmt.Sprintf("%064x", 1), LastAttempt: recordTime.UnixMilli(), NextAttempt: recordTime.Add(30 * time.Second).UnixMilli(), Step: 1, SeedOrigin: true}
		if err := b.saveDialState(t.Context(), tx, state); err != nil {
			t.Fatal(err)
		}
	}
	if receipt, err := b.reserveDialState(t.Context(), tx, fmt.Sprintf("%064x", maxDialStates+1), fmt.Sprintf("%064x", 1), recordTime, true); !errors.Is(err, ErrRetryFull) || receipt != nil {
		t.Fatal("new target bypassed retry history bound", err)
	}
	if receipt, err := b.reserveDialState(t.Context(), tx, fmt.Sprintf("%064x", 1), fmt.Sprintf("%064x", 2), recordTime.Add(time.Minute), true); err != nil || !receipt.Granted() {
		t.Fatal("full history refused existing target", err)
	}
	if err := b.validateDialStates(t.Context(), tx); err != nil {
		t.Fatal("authentic retained history failed validation", err)
	}
}

func TestSeedAndSubjectRecordShareBackoffAndExpiryKeepsSignerEvidence(t *testing.T) {
	m, curator, target := seedFixture(t)
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	review, _ := ReviewSeedBundle(wire, recordTime)
	owner := testIdentity(t)
	path := filepath.Join(t.TempDir(), "book.db")
	b, err := Open(t.Context(), path, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if b != nil {
			_ = b.Close()
		}
	})
	if _, err := b.ImportSeedBundle(t.Context(), wire, review.Digest, recordTime); err != nil {
		t.Fatal(err)
	}
	routes, err := b.SeedRoutes(t.Context(), recordTime)
	if err != nil || len(routes) != 1 {
		t.Fatal(err)
	}
	receipt, err := b.ReserveSeedDial(t.Context(), routes[0], recordTime)
	if err != nil || !receipt.Granted() {
		t.Fatal(err)
	}
	e := m.Entries[0]
	record, err := Sign(t.Context(), target, Record{PublicKey: e.PublicKey, PeerID: e.PeerID, Addresses: e.Addresses, Roles: e.Roles, IssuedAt: recordTime.Unix(), ExpiresAt: recordTime.Add(time.Hour).Unix()}, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Import(t.Context(), record, recordTime); err != nil {
		t.Fatal(err)
	}
	if other, err := b.ReserveDial(t.Context(), record, recordTime.Add(time.Second)); err != nil || other.Granted() || !other.NextAttempt().Equal(receipt.NextAttempt()) {
		t.Fatal("subject record reset seed retry", err)
	}
	expired := time.Unix(m.ExpiresAt, 0)
	if _, err := receipt.SeedAuthority(expired); !errors.Is(err, ErrSeedApproval) {
		t.Fatal("expired authority remained usable", err)
	}
	lists, err := b.SeedBundles(t.Context(), expired)
	if err != nil || len(lists) != 1 || lists[0].Valid || !lists[0].Expired || !lists[0].Signers[0].Verified {
		t.Fatal("expiry lost independent signature evidence", err)
	}
	if routes, err := b.SeedRoutes(t.Context(), expired); err != nil || len(routes) != 0 {
		t.Fatal("expired list supplied introductions", err)
	}
	if _, err := b.SetSeedEnabled(t.Context(), review.Key, true, expired); !errors.Is(err, ErrSeedApproval) {
		t.Fatal("expired list enabled", err)
	}
	if exported, err := b.ExportSeedBundle(t.Context(), review.Key); err != nil || !bytes.Equal(exported, wire) {
		t.Fatal("export changed signed bytes", err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	b, err = Open(t.Context(), path, owner)
	if err != nil {
		t.Fatal("expired list prevented reopen", err)
	}
}

func TestSeedListCapacityIncludesDisabledApprovals(t *testing.T) {
	m, curator, _ := seedFixture(t)
	b, err := Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), testIdentity(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	for index := 0; index <= MaxSeedLists; index++ {
		m.ID = fmt.Sprintf("list-%d", index)
		wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
		if err != nil {
			t.Fatal(err)
		}
		review, _ := ReviewSeedBundle(wire, recordTime)
		_, err = b.ImportSeedBundle(t.Context(), wire, review.Digest, recordTime)
		if index == MaxSeedLists {
			if !errors.Is(err, ErrSeedFull) {
				t.Fatal("disabled lists bypassed capacity", err)
			}
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.SetSeedEnabled(t.Context(), review.Key, false, recordTime); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSeedRenewalRetainsRetryHistoryForRemovedIntroductions(t *testing.T) {
	m, curator, _ := seedFixture(t)
	owner := testIdentity(t)
	path := filepath.Join(t.TempDir(), "book.db")
	b, err := Open(t.Context(), path, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if b != nil {
			_ = b.Close()
		}
	})
	approve := func() SeedReview {
		t.Helper()
		wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
		if err != nil {
			t.Fatal(err)
		}
		review, err := ReviewSeedBundle(wire, recordTime)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.ImportSeedBundle(t.Context(), wire, review.Digest, recordTime); err != nil {
			t.Fatal(err)
		}
		return review
	}
	approve()
	routes, err := b.SeedRoutes(t.Context(), recordTime)
	if err != nil || len(routes) != 1 {
		t.Fatal(err)
	}
	receipt, err := b.ReserveSeedDial(t.Context(), routes[0], recordTime)
	if err != nil || !receipt.Granted() {
		t.Fatal(err)
	}
	original := m.Entries[0]
	other, _, _ := seedFixture(t)
	m.Entries[0] = other.Entries[0]
	m.IssuedAt++
	m.ExpiresAt++
	approve()
	if _, err := receipt.SeedAuthority(recordTime); !errors.Is(err, ErrSeedApproval) {
		t.Fatal("renewal retained old authority", err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	b, err = Open(t.Context(), path, owner)
	if err != nil {
		t.Fatal("renewing a list stranded an authentic retry tombstone", err)
	}
	m.Entries[0] = original
	m.IssuedAt++
	m.ExpiresAt++
	approve()
	routes, err = b.SeedRoutes(t.Context(), recordTime)
	if err != nil || len(routes) != 1 {
		t.Fatal(err)
	}
	if again, err := b.ReserveSeedDial(t.Context(), routes[0], recordTime.Add(time.Second)); err != nil || again.Granted() || !again.NextAttempt().Equal(receipt.NextAttempt()) {
		t.Fatal("remove/readd reset backoff", err)
	}
}

func TestSeedImportRefusesEveryInvalidProofWithoutChangingApproval(t *testing.T) {
	m, curator, _ := seedFixture(t)
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	wire, err = CosignSeedBundle(t.Context(), testIdentity(t), wire, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	var bundle SeedBundle
	if err := json.Unmarshal(wire, &bundle); err != nil {
		t.Fatal(err)
	}
	bundle.Signatures[1].Signature = string(bytes.Repeat([]byte("0"), 128))
	bad, _ := json.Marshal(bundle)
	review, err := ReviewSeedBundle(bad, recordTime)
	if err != nil || review.Valid || !review.Signers[0].Verified || review.Signers[1].Verified {
		t.Fatal("mixed signature evidence missing", review, err)
	}
	b, err := Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), testIdentity(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	if _, err := b.ImportSeedBundle(t.Context(), bad, review.Digest, recordTime); !errors.Is(err, ErrSeedApproval) {
		t.Fatal("partly signed bundle accepted", err)
	}
	if lists, err := b.SeedBundles(t.Context(), recordTime); err != nil || len(lists) != 0 {
		t.Fatal("bad proof changed state", err)
	}
}

func TestSeedApprovalPersistsAndDisabledListsRevokeOutstandingAuthority(t *testing.T) {
	m, curator, _ := seedFixture(t)
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	review, err := ReviewSeedBundle(wire, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "book.db")
	owner := testIdentity(t)
	b, err := Open(t.Context(), path, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	if _, err := b.ImportSeedBundle(t.Context(), wire, "unreviewed", recordTime); !errors.Is(err, ErrSeedApproval) {
		t.Fatal("unreviewed list accepted", err)
	}
	if lists, err := b.SeedBundles(t.Context(), recordTime); err != nil || len(lists) != 0 {
		t.Fatal("review wrote local state", err)
	}
	saved, err := b.ImportSeedBundle(t.Context(), wire, review.Digest, recordTime)
	if err != nil || !saved.Enabled || saved.Key != review.Key || saved.Digest != review.Digest {
		t.Fatal("approval missing", saved, err)
	}
	routes, err := b.SeedRoutes(t.Context(), recordTime)
	if err != nil || len(routes) != 1 {
		t.Fatal("approved introduction missing", err)
	}
	receipt, err := b.ReserveSeedDial(t.Context(), routes[0], recordTime)
	if err != nil || !receipt.Granted() {
		t.Fatal("approved route was not reserved", err)
	}
	if _, err := receipt.SeedAuthority(recordTime); err != nil {
		t.Fatal("valid authority refused", err)
	}
	if _, err := b.SetSeedEnabled(t.Context(), review.Key, false, recordTime); err != nil {
		t.Fatal(err)
	}
	if _, err := receipt.SeedAuthority(recordTime); !errors.Is(err, ErrSeedApproval) {
		t.Fatal("disabled list retained dial authority", err)
	}
	if routes, err := b.SeedRoutes(t.Context(), recordTime); err != nil || len(routes) != 0 {
		t.Fatal("disabled list still produced routes", err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	b, err = Open(t.Context(), path, owner)
	if err != nil {
		t.Fatal(err)
	}
	lists, err := b.SeedBundles(t.Context(), recordTime)
	if err != nil || len(lists) != 1 || lists[0].Enabled {
		t.Fatal("disabled state lost on reopen", err)
	}
	if _, err := b.SetSeedEnabled(t.Context(), review.Key, true, recordTime); err != nil {
		t.Fatal(err)
	}
	routes, err = b.SeedRoutes(t.Context(), recordTime)
	if err != nil || len(routes) != 1 {
		t.Fatal(err)
	}
	if again, err := b.ReserveSeedDial(t.Context(), routes[0], recordTime.Add(time.Second)); err != nil || again.Granted() {
		t.Fatal("enable/reopen erased per-computer backoff", err)
	}
	if records, err := b.Records(t.Context(), recordTime); err != nil || len(records) != 0 {
		t.Fatal("curator signature was relabelled as subject-signed record", err)
	}
	if contacts, err := b.Contacts(t.Context()); err != nil || len(contacts) != 0 {
		t.Fatal("seed import created human trust", err)
	}
}

func TestSeedApprovalRejectsRollbackAndAuthenticatesEncryptedState(t *testing.T) {
	m, curator, _ := seedFixture(t)
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	review, _ := ReviewSeedBundle(wire, recordTime)
	owner := testIdentity(t)
	path := filepath.Join(t.TempDir(), "book.db")
	b, err := Open(t.Context(), path, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	if _, err := b.ImportSeedBundle(t.Context(), wire, review.Digest, recordTime); err != nil {
		t.Fatal(err)
	}
	m.IssuedAt++
	m.ExpiresAt++
	newer, err := CreateSeedBundle(t.Context(), curator, m, recordTime.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	updated, _ := ReviewSeedBundle(newer, recordTime.Add(time.Second))
	if updated.Key != review.Key {
		t.Fatal("renewal changed list identity")
	}
	if _, err := b.ImportSeedBundle(t.Context(), newer, updated.Digest, recordTime.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ImportSeedBundle(t.Context(), wire, review.Digest, recordTime.Add(time.Second)); !errors.Is(err, ErrSeedRollback) {
		t.Fatal("approval high-water rolled back", err)
	}
	var payload string
	if err := b.db.QueryRowContext(t.Context(), "SELECT payload FROM seed_lists").Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains([]byte(payload), []byte(m.Name)) || bytes.Contains([]byte(payload), []byte(curator.NostrPublicKey().Hex())) {
		t.Fatal("seed approval stored as plaintext")
	}
	if _, err := b.db.ExecContext(t.Context(), "UPDATE seed_lists SET payload=?", payload+"!"); err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if reopened, err := Open(t.Context(), path, owner); !errors.Is(err, ErrStore) {
		if reopened != nil {
			_ = reopened.Close()
		}
		t.Fatal("corrupt seed approval reopened", err)
	}
}
