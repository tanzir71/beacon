package addressbook

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
)

func TestSeedBundleCannotWrapFarFutureIssuanceIntoThePast(t *testing.T) {
	m, curator, _ := seedFixture(t)
	m.IssuedAt = math.MaxInt64 - 10
	m.ExpiresAt = math.MaxInt64
	wire, err := CreateSeedBundle(t.Context(), curator, m, time.Unix(m.IssuedAt, 0))
	if err != nil {
		t.Fatal(err)
	}
	review, err := ReviewSeedBundle(wire, recordTime)
	if err != nil || review.Valid || !review.Future || !review.Signers[0].Verified {
		t.Fatal("far-future issuance passed by overflowing time arithmetic", review, err)
	}
	if _, err := CreateSeedBundle(t.Context(), curator, m, recordTime); err == nil {
		t.Fatal("local signing accepted far-future issuance")
	}
	// Keep the original five-minute boundary, including fractional clocks.
	m.IssuedAt = recordTime.Add(FutureSkew).Unix()
	m.ExpiresAt = m.IssuedAt + int64(time.Hour/time.Second)
	wire, err = CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal("exact skew boundary refused", err)
	}
	if review, err := ReviewSeedBundle(wire, recordTime); err != nil || !review.Valid {
		t.Fatal("exact skew boundary changed", err)
	}
	if review, err := ReviewSeedBundle(wire, recordTime.Add(-time.Nanosecond)); err != nil || review.Valid || !review.Future {
		t.Fatal("fractional skew boundary widened", err)
	}
}

func seedFixture(t testing.TB) (SeedManifest, *identity.Identity, *identity.Identity) {
	t.Helper()
	curator, err := identity.Open(t.TempDir() + "/curator.key")
	if err != nil {
		t.Fatal(err)
	}
	target, err := identity.Open(t.TempDir() + "/target.key")
	if err != nil {
		t.Fatal(err)
	}
	m := SeedManifest{Version: 1, ID: "campus", Name: "Campus <lighthouses>", IssuedAt: recordTime.Unix(), ExpiresAt: recordTime.Add(30 * 24 * time.Hour).Unix(), Entries: []SeedEntry{{PublicKey: target.NostrPublicKey().Hex(), PeerID: target.PeerID().String(), Addresses: []string{"/ip4/192.168.1.8/tcp/4001/p2p/" + target.PeerID().String()}, Roles: []string{"rendezvous"}, NetworkBucket: "campus"}}}
	return m, curator, target
}

func TestSeedBundleReportsEverySignerAndBindsTheCompleteManifest(t *testing.T) {
	m, curator, _ := seedFixture(t)
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	review, err := ReviewSeedBundle(wire, recordTime)
	if err != nil || !review.Valid || len(review.Signers) != 1 || !review.Signers[0].Verified || review.Signers[0].PublicKey != curator.NostrPublicKey().Hex() || len(review.Digest) != 64 || len(review.Key) != 64 {
		t.Fatal("signer evidence", review, err)
	}
	other := testIdentity(t)
	cosigned, err := CosignSeedBundle(t.Context(), other, wire, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	multi, err := ReviewSeedBundle(cosigned, recordTime)
	if err != nil || !multi.Valid || len(multi.Signers) != 2 || multi.Key == review.Key || multi.Digest == review.Digest {
		t.Fatal("co-signature not bound", err)
	}
	for _, s := range multi.Signers {
		if !s.Verified {
			t.Fatal("valid co-signer refused")
		}
	}
	var bundle SeedBundle
	if err := json.Unmarshal(cosigned, &bundle); err != nil {
		t.Fatal(err)
	}
	bundle.Manifest.Entries[0].Addresses[0] = "/ip4/192.168.1.8/tcp/4002/p2p/" + bundle.Manifest.Entries[0].PeerID
	changed, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	bad, err := ReviewSeedBundle(changed, recordTime)
	if err != nil || bad.Valid {
		t.Fatal("manifest edit retained signature authority", err)
	}
	for _, s := range bad.Signers {
		if s.Verified {
			t.Fatal("edited content verified")
		}
	}
	expired, err := ReviewSeedBundle(wire, time.Unix(m.ExpiresAt, 0))
	if err != nil || expired.Valid || !expired.Expired || !expired.Signers[0].Verified {
		t.Fatal("expiry confused signature evidence", err)
	}
}

func TestSeedBundleRefusesAmbiguityDuplicatesAndUnboundedInputs(t *testing.T) {
	m, curator, _ := seedFixture(t)
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{nil, bytes.Repeat([]byte("x"), MaxSeedBundleBytes+1), append(bytes.Clone(wire), []byte(" {}")...), []byte(`{"manifest":{},"manifest":{},"signatures":[]}`)} {
		if _, err := ReviewSeedBundle(bad, recordTime); err == nil {
			t.Fatal("invalid bundle accepted")
		}
	}
	var bundle SeedBundle
	if err := json.Unmarshal(wire, &bundle); err != nil {
		t.Fatal(err)
	}
	bundle.Signatures = append(bundle.Signatures, bundle.Signatures[0])
	bad, _ := json.Marshal(bundle)
	if _, err := ReviewSeedBundle(bad, recordTime); err == nil {
		t.Fatal("duplicate signer accepted")
	}
	m.Entries = append(m.Entries, m.Entries[0])
	if _, err := CreateSeedBundle(t.Context(), curator, m, recordTime); err == nil {
		t.Fatal("duplicate lighthouse accepted")
	}
}

func FuzzSeedBundleReview(f *testing.F) {
	m, id, _ := seedFixture(f)
	wire, err := CreateSeedBundle(f.Context(), id, m, recordTime)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(wire)
	f.Add([]byte(`{"manifest":{},"signatures":[]}`))
	f.Add([]byte("null"))
	f.Fuzz(func(t *testing.T, data []byte) {
		review, err := ReviewSeedBundle(data, recordTime)
		if err == nil && review.Valid {
			if len(review.Signers) < 1 || len(review.Signers) > MaxSeedSigners || len(review.Entries) < 1 || len(review.Entries) > MaxSeedEntries {
				t.Fatal("accepted unbounded seed bundle")
			}
			for _, s := range review.Signers {
				if !s.Verified {
					t.Fatal("accepted an unverified signer")
				}
			}
		}
	})
}

func TestUnsignedSeedManifestSigningRefusesAmbiguousOrExtraContent(t *testing.T) {
	m, id, _ := seedFixture(t)
	wire, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{
		bytes.Replace(wire, []byte(`"version":1`), []byte(`"version":1,"version":1`), 1),
		bytes.Replace(wire, []byte(`"version":1`), []byte(`"Version":1`), 1),
		bytes.Replace(wire, []byte(`"version":1`), []byte(`"version":1,"extra":true`), 1),
		append(bytes.Clone(wire), []byte(` {}`)...),
		[]byte(`null`),
	} {
		if signed, err := SignSeedManifest(t.Context(), id, bad, recordTime); err == nil || signed != nil {
			t.Fatal("ambiguous unsigned data acquired a signature", err)
		}
	}
	if signed, err := SignSeedManifest(t.Context(), id, wire, recordTime); err != nil {
		t.Fatal(err)
	} else if review, err := ReviewSeedBundle(signed, recordTime); err != nil || !review.Valid || len(review.Signers) != 1 {
		t.Fatal("valid unsigned manifest did not use the SDK", err)
	}
}
