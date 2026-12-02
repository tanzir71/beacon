// Package identity owns the single installation key used for Nostr events and
// libp2p authentication. It does not discover peers or open network connections.
package identity

import (
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/keyer"
	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/tanzir71/beacon/internal/i18n"
)

// Identity holds library-backed signing capabilities, not display names.
// Petnames and profile preferences belong in the application configuration.
type Identity struct {
	pub    nostr.PubKey
	peerID peer.ID
	key    crypto.PrivKey
	signer nostr.Keyer
}

// NostrPublicKey returns the installation's x-only event public key.
func (id *Identity) NostrPublicKey() nostr.PubKey { return id.pub }

// PeerID returns the peer identifier derived from the unchanged scalar.
func (id *Identity) PeerID() peer.ID { return id.peerID }

// Signer returns the library-backed event signer and NIP-44 cipher.
func (id *Identity) Signer() nostr.Keyer { return id.signer }

// Libp2pPrivateKey returns the authentication capability for the transport owner.
func (id *Identity) Libp2pPrivateKey() crypto.PrivKey { return id.key }

// Load reads and validates an existing installation key. It never creates,
// repairs or replaces a key, including when the file disappears during a read.
// The path has the same trusted local state-path contract as Open.
func Load(path string) (*Identity, error) { return load(path) }

// Open loads an existing installation key or creates it if absent. The path is
// a key file inside the caller's trusted state directory, not a directory.
// Existing invalid or insecure files are never repaired or replaced.
// The path must come from local startup/state configuration, never an HTTP
// request or untrusted path fragment; this API does not sandbox a caller's path.
func Open(path string) (*Identity, error) {
	if path == "" {
		return nil, i18n.Errorf("platform.errorIdentityKeyPathIsEmpty")
	}
	id, err := load(path)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return id, err
	}
	// #nosec G703 -- Callers are local startup/state owners (peer_runtime and firstrun), not HTTP handlers; see Open's trust contract.
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, i18n.Errorf("platform.errorCreateIdentityDirectory", err)
	}
	sk := nostr.Generate()
	if err := validateScalar(sk); err != nil {
		return nil, err
	}
	f, err := createPrivateTemp(filepath.Dir(path))
	if err != nil {
		return nil, i18n.Errorf("platform.errorCreateTemporaryIdentity", err)
	}
	defer func() {
		_ = os.Remove(f.Name()) // #nosec G703 -- only the owner-only temporary file created above in the local state directory.
	}()
	defer func() { _ = f.Close() }() // Success closes explicitly below; preserve earlier failures.
	// In particular on Windows, remove inherited grants before writing a secret.
	if err := protectPrivateFile(f); err != nil {
		return nil, i18n.Errorf("platform.errorProtectIdentity", err)
	}
	if _, err := io.WriteString(f, sk.Hex()); err != nil {
		return nil, i18n.Errorf("platform.errorWriteIdentity", err)
	}
	if err := f.Sync(); err != nil {
		return nil, i18n.Errorf("platform.errorSyncIdentity", err)
	}
	if err := f.Close(); err != nil {
		return nil, i18n.Errorf("platform.errorCloseIdentity", err)
	}
	// A hard link publishes a complete, protected file atomically without ever
	// replacing a competing creator's key. No rename/overwrite fallback is safe.
	if err := os.Link(f.Name(), path); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, i18n.Errorf("platform.errorPublishIdentityWithoutReplacement", err)
	}
	return load(path)
}

func load(path string) (*Identity, error) {
	// #nosec G703 -- Open/Load supply this trusted local state key path; Lstat intentionally rejects a final-component symlink.
	info, err := os.Lstat(path)
	if err != nil {
		return nil, i18n.Errorf("platform.errorInspectIdentity", err)
	}
	if !info.Mode().IsRegular() {
		return nil, i18n.Errorf("platform.errorIdentityMustBeARegularFileNotALinkOrDirectory")
	}
	// #nosec G304 G703 -- Open/Load callers supply a trusted local state key path, not a request path; identity and permissions are checked on this handle.
	f, err := os.Open(path)
	if err != nil {
		return nil, i18n.Errorf("platform.errorOpenIdentity", err)
	}
	defer func() { _ = f.Close() }() // Read-only handle; no buffered writes to flush.
	opened, err := f.Stat()
	if err != nil {
		return nil, i18n.Errorf("platform.errorStatIdentity", err)
	}
	if !os.SameFile(info, opened) || !opened.Mode().IsRegular() {
		return nil, i18n.Errorf("platform.errorIdentityFileChangedWhileOpening")
	}
	if err := checkPrivateFile(f); err != nil {
		return nil, i18n.Errorf("platform.errorInsecureIdentityFile", err)
	}
	encoded, err := io.ReadAll(io.LimitReader(f, 65))
	if err != nil {
		return nil, i18n.Errorf("platform.errorReadIdentity", err)
	}
	if len(encoded) != 64 {
		return nil, i18n.Errorf("platform.errorIdentityMustContainExactly64HexCharacters")
	}
	var sk nostr.SecretKey
	if _, err := hex.Decode(sk[:], encoded); err != nil {
		return nil, i18n.Errorf("platform.errorIdentityIsNotAHexScalar")
	}
	defer clear(sk[:])
	return FromSecret(sk)
}

// FromSecret imports an already owned scalar through the same validation and
// SDK constructors as a file identity. It performs no I/O and grants no network
// permission. Hosted phone keys use it after authenticating their encrypted row.
func FromSecret(sk nostr.SecretKey) (*Identity, error) {
	defer clear(sk[:])
	if err := validateScalar(sk); err != nil {
		return nil, err
	}
	key, err := crypto.UnmarshalSecp256k1PrivateKey(sk[:])
	if err != nil {
		return nil, i18n.Errorf("platform.errorImportLibp2pIdentity", err)
	}
	peerID, err := peer.IDFromPrivateKey(key)
	if err != nil {
		return nil, i18n.Errorf("platform.errorDerivePeerIdentity", err)
	}
	return &Identity{pub: sk.Public(), peerID: peerID, key: key, signer: keyer.NewPlainKeySigner(sk)}, nil
}

func validateScalar(sk nostr.SecretKey) error {
	var scalar secp256k1.ModNScalar
	defer scalar.Zero()
	if overflow := scalar.SetBytes((*[32]byte)(&sk)); overflow != 0 || scalar.IsZero() {
		return i18n.Errorf("platform.errorIdentityScalarMustBeNonzeroAndLessThanTheSecp256k1Order")
	}
	return nil
}
