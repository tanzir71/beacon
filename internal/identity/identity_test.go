package identity

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
	"fiatjaf.com/nostr/nip59"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
)

func openTestIdentity(t *testing.T) *Identity {
	t.Helper()
	id, err := Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPersistReloadIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "identity.key")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// #nosec G304 -- Fixed identity filename under this test's private t.TempDir, not external input.
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != 64 {
		t.Fatalf("persisted scalar length = %d, want 64 hex characters", len(before))
	}
	var sk nostr.SecretKey
	if _, err := hex.Decode(sk[:], before); err != nil {
		t.Fatal(err)
	}
	if first.NostrPublicKey() != sk.Public() {
		t.Fatal("Nostr key does not match persisted scalar")
	}
	raw, err := first.Libp2pPrivateKey().Raw()
	if err != nil || !bytes.Equal(raw, sk[:]) {
		t.Fatal("libp2p did not import the exact persisted scalar", err)
	}
	second, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// #nosec G304 -- Same private t.TempDir fixture as the pre-reload read above.
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("reload changed key file", err)
	}
	if first.NostrPublicKey() != second.NostrPublicKey() || first.PeerID() != second.PeerID() {
		t.Fatal("identity changed on reload")
	}
	other := openTestIdentity(t)
	if first.PeerID() == other.PeerID() || first.NostrPublicKey() == other.NostrPublicKey() {
		t.Fatal("independent installations share an identity")
	}
}

func writePrivateFixture(t *testing.T, path, contents string) {
	t.Helper()
	f, err := createPrivateTemp(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	defer func() { _ = os.Remove(f.Name()) }()
	if err := protectPrivateFile(f); err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(contents); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(f.Name(), path); err != nil {
		t.Fatal(err)
	}
}

func TestMalformedIdentityFailsClosed(t *testing.T) {
	for name, contents := range map[string]string{
		"empty": "", "truncated": strings.Repeat("1", 63),
		"oversized": strings.Repeat("1", 65), "newline": strings.Repeat("1", 64) + "\n",
		"nonhex": strings.Repeat("z", 64), "zero": strings.Repeat("0", 64),
		"order":    "fffffffffffffffffffffffffffffffebaaedce6af48a03bbfd25e8cd0364141",
		"overflow": strings.Repeat("f", 64),
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "identity.key")
			writePrivateFixture(t, path, contents)
			if _, err := Open(path); err == nil {
				t.Fatal("accepted malformed identity")
			}
			// #nosec G304 -- Fixed key filename within this subtest's private t.TempDir; only the contents are malformed.
			after, err := os.ReadFile(path)
			if err != nil || string(after) != contents {
				t.Fatal("invalid existing key was replaced", err)
			}
		})
	}
}

func TestScalarParityIsNotNormalized(t *testing.T) {
	// n-1 has odd compressed public-key parity; BIP-340 uses its x-only key.
	const scalar = "fffffffffffffffffffffffffffffffebaaedce6af48a03bbfd25e8cd0364140"
	path := filepath.Join(t.TempDir(), "identity.key")
	writePrivateFixture(t, path, scalar)
	id, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := id.Libp2pPrivateKey().Raw()
	if err != nil || hex.EncodeToString(raw) != scalar {
		t.Fatal("scalar was normalized", err)
	}
	pub, err := id.Libp2pPrivateKey().GetPublic().Raw()
	nostrPub := id.NostrPublicKey()
	if err != nil || pub[0] != 3 || !bytes.Equal(pub[1:], nostrPub[:]) {
		t.Fatal("unexpected compressed/x-only public key mapping", err)
	}
	event := nostr.Event{Kind: 1, Content: "odd-parity key"}
	if err := id.Signer().SignEvent(context.Background(), &event); err != nil || !event.VerifySignature() {
		t.Fatal("BIP-340 signing with unchanged odd-parity scalar failed", err)
	}
}

func TestConcurrentCreateNeverReplacesKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity.key")
	const workers = 24
	ids := make(chan *Identity, workers)
	errs := make(chan error, workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			<-start
			id, err := Open(path)
			ids <- id
			errs <- err
		})
	}
	close(start)
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	stable, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for id := range ids {
		if id.PeerID() != stable.PeerID() || id.NostrPublicKey() != stable.NostrPublicKey() {
			t.Fatal("concurrent creator observed a different key")
		}
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatal("temporary keys leaked", entries, err)
	}
}

func TestRejectNonRegularIdentity(t *testing.T) {
	if _, err := Open(t.TempDir()); err == nil {
		t.Fatal("accepted directory as identity")
	}
	if _, err := Open(""); err == nil {
		t.Fatal("accepted empty path")
	}
}

func TestIdentityCreateProcessHelper(t *testing.T) {
	path := os.Getenv("_BEACON_IDENTITY_TEST_PATH")
	if path == "" {
		t.Skip("subprocess helper")
	}
	id, err := Open(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(id.PeerID().String(), id.NostrPublicKey().Hex())
	os.Exit(0)
}

func TestConcurrentCreateAcrossProcesses(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "identity.key")
	const processes = 8
	commands := make([]*exec.Cmd, processes)
	outputs := make([]bytes.Buffer, processes)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for i := range commands {
		// #nosec G204 -- Re-exec only os.Executable(), with a fixed test-helper argument; no shell, PATH lookup, or external executable input.
		cmd := exec.CommandContext(ctx, executable, "-test.run=^TestIdentityCreateProcessHelper$")
		cmd.Env = append(os.Environ(), "_BEACON_IDENTITY_TEST_PATH="+path)
		cmd.Stdout, cmd.Stderr = &outputs[i], &outputs[i]
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		commands[i] = cmd
		t.Cleanup(func() { _ = cmd.Process.Kill() })
	}
	for i, cmd := range commands {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("creator process failed: %v: %s", err, outputs[i].String())
		}
	}
	id, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintln(id.PeerID().String(), id.NostrPublicKey().Hex())
	for i := range outputs {
		if outputs[i].String() != want {
			t.Fatalf("process %d observed a different installation identity: %q", i, outputs[i].String())
		}
	}
}

func TestNostrAndLibp2pSignatures(t *testing.T) {
	id := openTestIdentity(t)
	event := nostr.Event{Kind: 1, CreatedAt: nostr.Now(), Content: "offline signed record"}
	if err := id.Signer().SignEvent(context.Background(), &event); err != nil {
		t.Fatal(err)
	}
	if event.PubKey != id.NostrPublicKey() || !event.VerifySignature() || event.ID != event.GetID() {
		t.Fatal("invalid signed Nostr event")
	}
	pubkey := id.NostrPublicKey()
	pub, err := schnorr.ParsePubKey(pubkey[:])
	if err != nil {
		t.Fatal(err)
	}
	sig, err := schnorr.ParseSignature(event.Sig[:])
	if err != nil || !sig.Verify(event.ID[:], pub) {
		t.Fatal("event is not a BIP-340 signature", err)
	}
	event.Content += " tampered"
	if event.VerifySignature() {
		t.Fatal("tampered Nostr event verified")
	}
	message := []byte("libp2p ECDSA proof")
	transportSig, err := id.Libp2pPrivateKey().Sign(message)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := id.Libp2pPrivateKey().GetPublic().Verify(message, transportSig)
	if err != nil || !ok {
		t.Fatal("libp2p signature failed", err)
	}
	ok, _ = id.Libp2pPrivateKey().GetPublic().Verify([]byte("tampered"), transportSig)
	if ok {
		t.Fatal("tampered libp2p message verified")
	}
	extracted, err := id.PeerID().ExtractPublicKey()
	if err != nil || !extracted.Equals(id.Libp2pPrivateKey().GetPublic()) {
		t.Fatal("peer ID does not bind imported public key", err)
	}
	if id.Libp2pPrivateKey().Type() != crypto.Secp256k1 {
		t.Fatal("unexpected transport key type")
	}
	wantPeer, err := peer.IDFromPrivateKey(id.Libp2pPrivateKey())
	if err != nil || wantPeer != id.PeerID() {
		t.Fatal("peer ID mismatch", err)
	}
}

func TestNIP44RoundTripAndTamper(t *testing.T) {
	a, b, outsider := openTestIdentity(t), openTestIdentity(t), openTestIdentity(t)
	ctx := context.Background()
	const plaintext = "private offline message"
	ciphertext, err := a.Signer().Encrypt(ctx, plaintext, b.NostrPublicKey())
	if err != nil {
		t.Fatal(err)
	}
	got, err := b.Signer().Decrypt(ctx, ciphertext, a.NostrPublicKey())
	if err != nil || got != plaintext {
		t.Fatal("NIP-44 roundtrip failed", err)
	}
	if _, err := outsider.Signer().Decrypt(ctx, ciphertext, a.NostrPublicKey()); err == nil {
		t.Fatal("wrong recipient decrypted message")
	}
	encoded, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	encoded[len(encoded)-1] ^= 1
	if _, err := b.Signer().Decrypt(ctx, base64.StdEncoding.EncodeToString(encoded), a.NostrPublicKey()); err == nil {
		t.Fatal("tampered ciphertext decrypted")
	}
}

func TestNIP17PrepareAndNIP59UnwrapOffline(t *testing.T) {
	a, b, outsider := openTestIdentity(t), openTestIdentity(t), openTestIdentity(t)
	ctx := context.Background()
	const plaintext = "gift-wrapped offline message"
	toUs, toThem, err := nip17.PrepareMessage(ctx, plaintext, nil, a.Signer(), b.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var rumorID nostr.ID
	for _, item := range []struct {
		wrap nostr.Event
		id   *Identity
	}{{toUs, a}, {toThem, b}} {
		if item.wrap.Kind != nostr.KindGiftWrap || !item.wrap.VerifySignature() || strings.Contains(item.wrap.String(), plaintext) {
			t.Fatal("invalid or plaintext gift wrap")
		}
		rumor, err := nip59.GiftUnwrap(item.wrap, func(pk nostr.PubKey, ciphertext string) (string, error) {
			return item.id.Signer().Decrypt(ctx, ciphertext, pk)
		})
		if err != nil || rumor.Content != plaintext || rumor.PubKey != a.NostrPublicKey() || rumor.Kind != nostr.KindDirectMessage {
			t.Fatal("failed to unwrap NIP-17 message", err)
		}
		if rumorID != (nostr.ID{}) && rumor.ID != rumorID {
			t.Fatal("sender and recipient copies have different rumor IDs")
		}
		rumorID = rumor.ID
	}
	if _, err := nip59.GiftUnwrap(toThem, func(pk nostr.PubKey, ciphertext string) (string, error) {
		return outsider.Signer().Decrypt(ctx, ciphertext, pk)
	}); err == nil {
		t.Fatal("outsider unwrapped gift")
	}
	encoded, err := base64.StdEncoding.DecodeString(toThem.Content)
	if err != nil {
		t.Fatal(err)
	}
	encoded[len(encoded)-1] ^= 1
	toThem.Content = base64.StdEncoding.EncodeToString(encoded)
	if toThem.VerifySignature() {
		t.Fatal("tampered gift-wrap signature verified")
	}
	if _, err := nip59.GiftUnwrap(toThem, func(pk nostr.PubKey, ciphertext string) (string, error) {
		return b.Signer().Decrypt(ctx, ciphertext, pk)
	}); err == nil {
		t.Fatal("tampered gift unwrapped")
	}
}
