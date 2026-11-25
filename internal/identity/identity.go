// Package identity owns the single installation key used for Nostr events and
// libp2p authentication. It does not discover peers or open network connections.
package identity

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/keyer"
	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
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
		return nil, errors.New("identity key path is empty")
	}
	id, err := load(path)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return id, err
	}
	// #nosec G703 -- Callers are local startup/state owners (peer_runtime and firstrun), not HTTP handlers; see Open's trust contract.
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create identity directory: %w", err)
	}
	sk := nostr.Generate()
	if err := validateScalar(sk); err != nil {
		return nil, err
	}
	f, err := createPrivateTemp(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("create temporary identity: %w", err)
	}
	defer func() {
		_ = os.Remove(f.Name()) // #nosec G703 -- only the owner-only temporary file created above in the local state directory.
	}()
	defer func() { _ = f.Close() }() // Success closes explicitly below; preserve earlier failures.
	// In particular on Windows, remove inherited grants before writing a secret.
	if err := protectPrivateFile(f); err != nil {
		return nil, fmt.Errorf("protect identity: %w", err)
	}
	if _, err := io.WriteString(f, sk.Hex()); err != nil {
		return nil, fmt.Errorf("write identity: %w", err)
	}
	if err := f.Sync(); err != nil {
		return nil, fmt.Errorf("sync identity: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("close identity: %w", err)
	}
	// A hard link publishes a complete, protected file atomically without ever
	// replacing a competing creator's key. No rename/overwrite fallback is safe.
	if err := os.Link(f.Name(), path); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, fmt.Errorf("publish identity without replacement: %w", err)
	}
	return load(path)
}

func load(path string) (*Identity, error) {
	// #nosec G703 -- Open/Load supply this trusted local state key path; Lstat intentionally rejects a final-component symlink.
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("inspect identity: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("identity must be a regular file, not a link or directory")
	}
	// #nosec G304 G703 -- Open/Load callers supply a trusted local state key path, not a request path; identity and permissions are checked on this handle.
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open identity: %w", err)
	}
	defer func() { _ = f.Close() }() // Read-only handle; no buffered writes to flush.
	opened, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat identity: %w", err)
	}
	if !os.SameFile(info, opened) || !opened.Mode().IsRegular() {
		return nil, errors.New("identity file changed while opening")
	}
	if err := checkPrivateFile(f); err != nil {
		return nil, fmt.Errorf("insecure identity file: %w", err)
	}
	encoded, err := io.ReadAll(io.LimitReader(f, 65))
	if err != nil {
		return nil, fmt.Errorf("read identity: %w", err)
	}
	if len(encoded) != 64 {
		return nil, errors.New("identity must contain exactly 64 hex characters")
	}
	var sk nostr.SecretKey
	if _, err := hex.Decode(sk[:], encoded); err != nil {
		return nil, errors.New("identity is not a hex scalar")
	}
	if err := validateScalar(sk); err != nil {
		return nil, err
	}
	key, err := crypto.UnmarshalSecp256k1PrivateKey(sk[:])
	if err != nil {
		return nil, fmt.Errorf("import libp2p identity: %w", err)
	}
	peerID, err := peer.IDFromPrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("derive peer identity: %w", err)
	}
	return &Identity{pub: sk.Public(), peerID: peerID, key: key, signer: keyer.NewPlainKeySigner(sk)}, nil
}

func validateScalar(sk nostr.SecretKey) error {
	var scalar secp256k1.ModNScalar
	defer scalar.Zero()
	if overflow := scalar.SetBytes((*[32]byte)(&sk)); overflow != 0 || scalar.IsZero() {
		return errors.New("identity scalar must be nonzero and less than the secp256k1 order")
	}
	return nil
}
