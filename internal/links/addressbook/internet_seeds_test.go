package addressbook

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"fiatjaf.com/nostr"
)

func TestInternetSeedBundleSignsAllEndpointsAndPreservesVersionOne(t *testing.T) {
	m, id, _ := seedFixture(t)
	legacyContent, err := json.Marshal(struct {
		Version   int         `json:"version"`
		ID        string      `json:"id"`
		Name      string      `json:"name"`
		IssuedAt  int64       `json:"issued_at"`
		ExpiresAt int64       `json:"expires_at"`
		Entries   []SeedEntry `json:"entries"`
	}{m.Version, m.ID, m.Name, m.IssuedAt, m.ExpiresAt, m.Entries})
	if err != nil {
		t.Fatal(err)
	}
	legacy := nostr.Event{PubKey: id.NostrPublicKey(), Kind: 30078, CreatedAt: nostr.Timestamp(m.IssuedAt), Tags: nostr.Tags{{"d", seedDomain}}, Content: string(legacyContent)}
	if err := id.Signer().SignEvent(t.Context(), &legacy); err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(SeedBundle{Manifest: m, Signatures: []SeedSignature{{PublicKey: legacy.PubKey.Hex(), EventID: legacy.ID.Hex(), Signature: hex.EncodeToString(legacy.Sig[:])}}})
	if err != nil {
		t.Fatal(err)
	}
	if review, err := ReviewSeedBundle(wire, recordTime); err != nil || !review.Valid || len(review.InternetEndpoints) != 0 {
		t.Fatal("version-one signature changed", err)
	}
	if bytes.Contains(wire, []byte("internet_endpoints")) {
		t.Fatal("version-one canonical encoding changed")
	}
	m.Version = 2
	m.Entries = []SeedEntry{}
	m.InternetEndpoints = []string{"wss://z.example/inbox", "wss://a.example"}
	before := slices.Clone(m.InternetEndpoints)
	wire, err = CreateSeedBundle(t.Context(), id, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(before, m.InternetEndpoints) {
		t.Fatal("signing mutated caller endpoints")
	}
	review, err := ReviewSeedBundle(wire, recordTime)
	if err != nil || !review.Valid || len(review.Entries) != 0 || len(review.InternetEndpoints) != 2 || review.InternetEndpoints[0] != "wss://a.example" {
		t.Fatal("endpoint-only list refused", review, err)
	}
	other := testIdentity(t)
	cosigned, err := CosignSeedBundle(t.Context(), other, wire, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	var changed SeedBundle
	if err := json.Unmarshal(cosigned, &changed); err != nil {
		t.Fatal(err)
	}
	changed.Manifest.InternetEndpoints[0] = "wss://b.example"
	modified, err := json.Marshal(changed)
	if err != nil {
		t.Fatal(err)
	}
	bad, err := ReviewSeedBundle(modified, recordTime)
	if err != nil || bad.Valid || len(bad.Signers) != 2 {
		t.Fatal("edited endpoint retained approval", bad, err)
	}
	for _, signer := range bad.Signers {
		if signer.Verified {
			t.Fatal("edited endpoint verified")
		}
	}
}

func TestInternetSeedsRefuseAmbiguousURLsVersionsAndCapacity(t *testing.T) {
	m, id, _ := seedFixture(t)
	m.Version = 2
	m.Entries = []SeedEntry{}
	for _, endpoint := range []string{"wss://a.example#", "wss://2001:db8::1:443"} {
		m.InternetEndpoints = []string{endpoint}
		if _, err := CreateSeedBundle(t.Context(), id, m, recordTime); err == nil {
			t.Fatal("ambiguous delimiter signed", endpoint)
		}
	}
	for _, endpoint := range []string{"ws://a.example", "https://a.example", "wss://user:password@a.example", "wss://a.example?token=secret", "wss://a.example#part", "wss://a.example/../x", "wss://a.example/%2e/x", "wss://a.example\\x", "wss://a.example:0", "wss://a.example:65536", "wss://a..example", "wss://-a.example", "wss://a.example/" + strings.Repeat("x", 2048)} {
		m.InternetEndpoints = []string{endpoint}
		if _, err := CreateSeedBundle(t.Context(), id, m, recordTime); err == nil {
			t.Fatal("unsafe endpoint signed", endpoint)
		}
	}
	m.InternetEndpoints = []string{"wss://a.example", "wss://a.example"}
	if _, err := CreateSeedBundle(t.Context(), id, m, recordTime); err == nil {
		t.Fatal("duplicate endpoint signed")
	}
	m.Version = 1
	m.InternetEndpoints = []string{"wss://a.example"}
	if _, err := CreateSeedBundle(t.Context(), id, m, recordTime); err == nil {
		t.Fatal("version one silently gained endpoint authority")
	}
	m.Version = 2
	m.InternetEndpoints = nil
	if _, err := CreateSeedBundle(t.Context(), id, m, recordTime); err == nil {
		t.Fatal("empty version two signed")
	}
	m, _, _ = seedFixture(t)
	m.Version = 2
	for range MaxSeedEntries {
		m.InternetEndpoints = append(m.InternetEndpoints, "wss://a.example")
	}
	if _, err := CreateSeedBundle(t.Context(), id, m, recordTime); err == nil {
		t.Fatal("combined introduction ceiling grew")
	}
}

func TestApprovedInternetSeedAuthorityIsExactRevocableAndPrivate(t *testing.T) {
	m, curator, _ := seedFixture(t)
	m.Version = 2
	m.Entries = []SeedEntry{}
	m.InternetEndpoints = []string{"wss://a.example", "wss://b.example/inbox"}
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	review, err := ReviewSeedBundle(wire, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	owner := testIdentity(t)
	database := filepath.Join(t.TempDir(), "contacts.db")
	book, err := Open(t.Context(), database, owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	if routes, err := book.InternetSeedRoutes(t.Context(), recordTime); err != nil || len(routes) != 0 {
		t.Fatal("unapproved endpoint authority", err)
	}
	if _, err := book.ImportSeedBundle(t.Context(), wire, strings.Repeat("f", 64), recordTime); !errors.Is(err, ErrSeedApproval) {
		t.Fatal("wrong review digest approved", err)
	}
	if _, err := book.ImportSeedBundle(t.Context(), wire, review.Digest, recordTime); err != nil {
		t.Fatal(err)
	}
	if routes, err := book.SeedRoutes(t.Context(), recordTime); err != nil || len(routes) != 0 {
		t.Fatal("Internet endpoints became libp2p targets", err)
	}
	routes, err := book.InternetSeedRoutes(t.Context(), recordTime)
	if err != nil || len(routes) != 2 {
		t.Fatal("approved endpoint routes missing", err)
	}
	lease, cancel, err := book.AuthorizeInternetSeedRoute(t.Context(), routes[0], recordTime)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	changed := routes[0]
	changed.URL = routes[1].URL
	if _, cancel, err := book.AuthorizeInternetSeedRoute(t.Context(), changed, recordTime); err == nil {
		cancel()
		t.Fatal("mutable URL changed authority")
	}
	if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, recordTime); err != nil {
		t.Fatal(err)
	}
	select {
	case <-lease.Done():
	case <-time.After(time.Second):
		t.Fatal("disable did not cancel approval context")
	}
	if _, cancel, err := book.AuthorizeInternetSeedRoute(t.Context(), routes[0], recordTime); err == nil {
		cancel()
		t.Fatal("disabled route retained authority")
	}
	if _, err := book.SetSeedEnabled(t.Context(), review.Key, true, recordTime); err != nil {
		t.Fatal(err)
	}
	if _, cancel, err := book.AuthorizeInternetSeedRoute(t.Context(), routes[0], recordTime); err == nil {
		cancel()
		t.Fatal("re-enabled list revived old route")
	}
	exported, err := book.ExportSeedBundle(t.Context(), review.Key)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ReviewSeedBundle(exported, recordTime); err != nil || !got.Valid || !slices.Equal(got.InternetEndpoints, review.InternetEndpoints) {
		t.Fatal("export lost endpoint signatures", err)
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
		t.Fatal("read private endpoint store", err, closeErr)
	}
	if bytes.Contains(data, []byte(m.InternetEndpoints[0])) || bytes.Contains(data, []byte("internet_endpoints")) {
		t.Fatal("approved endpoint metadata was plaintext at rest")
	}
	reopened, err := Open(t.Context(), database, owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reopened.Close() }()
	if got, err := reopened.InternetSeedRoutes(t.Context(), recordTime); err != nil || len(got) != 2 {
		t.Fatal("endpoint approval did not survive restart", err)
	}
	if got, err := reopened.InternetSeedRoutes(t.Context(), time.Unix(m.ExpiresAt, 0)); err != nil || len(got) != 0 {
		t.Fatal("expired endpoint routes exposed", err)
	}
	fresh, err := reopened.InternetSeedRoutes(t.Context(), recordTime)
	if err != nil {
		t.Fatal(err)
	}
	if _, cancel, err := reopened.AuthorizeInternetSeedRoute(t.Context(), fresh[0], time.Unix(m.ExpiresAt, 0)); err == nil {
		cancel()
		t.Fatal("expired source authorized at I/O boundary")
	}
	closedLease, cancelClosed, err := reopened.AuthorizeInternetSeedRoute(t.Context(), fresh[0], recordTime)
	if err != nil {
		t.Fatal(err)
	}
	defer cancelClosed()
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-closedLease.Done():
	case <-time.After(time.Second):
		t.Fatal("book close left endpoint authority live")
	}
}

func TestInternetEndpointCanonicalAliasesCannotMultiplyIntroductions(t *testing.T) {
	for _, test := range []struct{ input, want string }{
		{"wss://A.Example:443/", "wss://a.example"},
		{"wss://[::ffff:127.0.0.1]:444/inbox", "wss://127.0.0.1:444/inbox"},
		{"wss://[2001:db8::1]/inbox/", "wss://[2001:db8::1]/inbox/"},
	} {
		if got, ok := canonicalInternetEndpoint(test.input); !ok || got != test.want {
			t.Fatal(test.input, got, ok)
		}
	}
	m, id, _ := seedFixture(t)
	m.Version = 2
	m.Entries = []SeedEntry{}
	m.InternetEndpoints = []string{"wss://A.Example:443/", "wss://a.example"}
	if _, err := CreateSeedBundle(t.Context(), id, m, recordTime); err == nil {
		t.Fatal("equivalent URLs bypassed duplicate admission")
	}
}

func FuzzInternetSeedEndpointCanonicalization(f *testing.F) {
	for _, value := range []string{"wss://a.example", "wss://A.Example:443/", "wss://[2001:db8::1]/inbox/", "wss://a.example#", "wss://user@a.example", "wss://a.example/<x>"} {
		f.Add(value)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		canonical, ok := canonicalInternetEndpoint(raw)
		if !ok {
			return
		}
		second, valid := canonicalInternetEndpoint(canonical)
		if !valid || second != canonical || len(canonical) > 2048 || !strings.HasPrefix(canonical, "wss://") {
			t.Fatal("canonical endpoint was unstable", raw, canonical, second, valid)
		}
	})
}
