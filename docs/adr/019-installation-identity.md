# ADR-019: One Installation Scalar for Events and Peer Authentication

Date: 2026-11-25

Status: Accepted for S1. This is not completion of B1 or S4.

## Context

The authoritative sibling `BLACKOUT-BEACON-HANDOVER.md` sections 6.2, 7.4
(S1), and B1 require a persistent owner-only installation identity and evidence
that a single secp256k1 key can serve both Nostr events and libp2p authentication.
Nostr's maintained successor module is `fiatjaf.com/nostr`; the libp2p core
packages must come from the full `github.com/libp2p/go-libp2p` module, not the
separately versioned core module.

## Decision

Persist exactly one secp256k1 scalar as 64 hexadecimal characters, without a
newline. Generate it with `nostr.Generate`, validate it with the established
`secp256k1.ModNScalar.SetBytes` overflow result and `IsZero`, and only then import
the exact bytes with `crypto.UnmarshalSecp256k1PrivateKey(sk[:])`. The Nostr
public key comes from `sk.Public()` and serialization from `sk.Hex()`.

Do not normalize scalar parity. Nostr's x-only public key is the last 32 bytes
of the compressed libp2p public key, but the latter retains its parity byte.
Changing an odd-parity scalar to its negation would preserve the x-only key
while changing the libp2p peer ID. A deterministic `n-1` test proves the original
odd-parity scalar survives import and can sign valid BIP-340 events unchanged.

The libraries own all cryptographic operations. Nostr event signatures are
BIP-340 Schnorr, independently checked with the existing btcec Schnorr verifier
in tests. libp2p's secp256k1 signatures are ECDSA over its SHA-256 digest, not
Nostr signatures. The Nostr library's plain key signer provides signing and
NIP-44 encryption; no application cryptographic primitive is implemented here.
The shared scalar deliberately links these identities and shares their
compromise domain. This is the explicit S1 choice rather than an Ed25519
device key cross-signed by a separate event key.

### API and Ownership

`internal/identity.Open(keyFilePath) (*Identity, error)` loads or creates the
installation key. The returned capabilities are:

| Method | Result |
|---|---|
| `NostrPublicKey()` | `nostr.PubKey`, with `.Hex()` for public display |
| `PeerID()` | `peer.ID`, with `.String()` for transport addressing |
| `Signer()` | Library-backed `nostr.Keyer` |
| `Libp2pPrivateKey()` | `crypto.PrivKey` for the future transport owner |

Display names and local petnames remain configuration, not key material. This
package does not start hosts, discover peers, read seed lists, or contact any
network service. Production imports only libp2p core crypto/peer packages; the
full host and transport constructors occur only in the S1 test file. There are
zero production imports of libp2p's root host package or `p2p/` packages.

### Persistence

The caller supplies a key-file path inside its trusted state directory. Missing
parent directories are created with mode 0700 on Unix; existing directories are
not modified. An empty path, a non-regular file, a symlink, an insecure key,
wrong owner, truncated/oversized/non-hex contents, zero scalar, and scalar at or
above the curve order are errors. An existing bad file is never regenerated,
normalized, repaired, or replaced. Reads are limited to 65 bytes and validate
the opened file against its pre-open identity.

A same-directory temporary file is private before secret bytes are written,
then written, synced, and closed. Publishing uses a filesystem hard link,
which atomically exposes the complete file and cannot replace an existing
destination. A competing creator loads the winning key. No overwrite-capable
rename fallback exists. Temporary names are removed on ordinary return.
Tests cover 24 simultaneous goroutines and eight independent creator processes.

Unix keys require mode 0600 and current effective-user ownership. Windows uses
a real protected DACL, not Go's mode-bit approximation: the current process
user is the owner and the only allowed full-access trustee, with inheritance
disabled. The descriptor is supplied to `CreateFile` at creation time and
protection/validation operate on the file handle. This adapts the known
`internal/platform/tlsca` private-file pattern without modifying that package.
The native Windows test independently inspects the owner SID, protected flag,
ACE count, ACE type, access mask, and trustee SID; an actual Everyone grant is
then rejected by `Open`.

### Dependency Pins

Versions, Go floors, and licenses were checked in the downloaded modules'
`go.mod` and `LICENSE` files, rather than inferred from dependency metadata alone.

| New direct module | Pin | Go floor | License | Reason |
|---|---|---|---|---|
| `fiatjaf.com/nostr` | `v0.0.0-20261109232600-26892fc52a80` | 1.25 | Unlicense | Maintained Nostr successor, key generation, event signer, NIP-44/17/59 |
| `github.com/libp2p/go-libp2p` | `v0.52.0` | 1.26.0 | MIT | Core identity import plus executable offline host/transport proof |
| `github.com/decred/dcrd/dcrec/secp256k1/v4` | `v4.4.1` | 1.17 | ISC | Strict scalar validation; same module selected by libp2p |
| `github.com/btcsuite/btcd/btcec/v2` | `v2.3.4` | 1.17 | ISC | Independent BIP-340 verification in tests; already required by Nostr |
| `github.com/multiformats/go-multiaddr` | `v0.16.1` | 1.23 | MIT | Test loopback dial guard; already required by libp2p |

The module's existing `go 1.26.0` directive is unchanged. Relative to the starting
`go.mod`, there are 101 newly listed requirements: five direct and 96 indirect.
This counts requirement lines, including modules already reachable transitively
that now need explicit requirements; it is not a count of newly invented
runtime services. Three existing listed requirements move only as required by
minimal-version selection: `golang.org/x/mod` 0.40.0 to 0.43.0,
`golang.org/x/sys` 0.49.0 to 0.50.0, and `github.com/miekg/dns` 1.1.43 to
1.1.73. Other previously listed versions remain unchanged.

The large indirect set includes dependencies compiled by libp2p's root host
package in tests, even when the corresponding optional transports are not
enabled. It is not permission to enable WebRTC, WebTransport, UPnP, a DHT,
bootstrap peers, or relay discovery in Beacon. S4 must measure the actual
production transport owner's binary and memory impact separately.

## Executed Evidence

All commands below exited 0 on Windows/amd64 on 2026-11-25. The initial test-first
run failed to compile because `Identity`, `Open`, and private-file helpers did
not yet exist. Only focused identity tests were run, not fixture suites or the
full project gate.

| Command | Result |
|---|---|
| `go test -count=1 -v ./internal/identity` | PASS, including real QUIC and TCP/Noise stream exchanges |
| `CGO_ENABLED=1 CC=clang go test -race -count=1 -v ./internal/identity` | PASS, including concurrent goroutines/processes and both transports |
| `CGO_ENABLED=0 go test -count=1 ./internal/identity` | PASS, native zero-CGO execution |
| `GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test -count=1 ./internal/identity` | PASS with the actual minimum Go toolchain, not just a newer compiler |
| `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go test -c -o <temp>/beacon-identity-linux-amd64.test ./internal/identity` | PASS, test executable cross-compiled |
| `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go test -c -o <temp>/beacon-identity-darwin-arm64.test ./internal/identity` | PASS, test executable cross-compiled |
| `go vet ./internal/identity` | PASS |
| `go mod verify` | PASS, all modules verified |

Commands other than the explicit floor check used Go 1.27.4. The Go bin directory
was `C:\Users\tanzir\AppData\Local\Temp\kilo\go\bin`. The Windows race build
used clang from sibling `llvm-mingw-20261117-ucrt-x86_64\bin`. `<temp>` was the
pre-existing `C:\Users\tanzir\AppData\Local\Temp\kilo` directory. Artifacts
are outside the repository. Dependency/toolchain downloads happened at build
time; the cryptography and transport tests themselves use no WAN service.

`TestS1PersistedIdentityAuthenticatedTransports` creates a host, shuts it down,
reloads the persisted key, and creates a replacement host with the same peer
ID. A second independently persisted identity authenticates over each of:

- QUIC v1 on an ephemeral IPv4 loopback UDP port, with QUIC's authenticated TLS.
- TCP on an ephemeral IPv4 loopback port, with negotiated `/noise` security.

Both sides assert the authenticated local and remote peer IDs. A signed Nostr
event crosses the stream and its x-only signing key is checked against the
authenticated connection's compressed remote public key. Each transport also
rejects a dial to the same address under a wrong expected peer ID. The dial
guard observed two loopback-only dial attempts for each transport and zero
non-loopback attempts. QUIC does not populate the generic connection state's
`Security` string in this version; the test does not misreport it as Noise.
Only the selected transport is registered for each case. Relay support,
metrics, and identify address discovery are explicitly disabled; there is no
bootstrap list, seed, routing/DHT constructor, external address, or relay pool.

Other executable tests cover stable scalar/public key/peer ID after reload,
distinct installations, malformed inputs, owner permissions, atomic concurrent
creation, BIP-340 and ECDSA signatures with tamper rejection, NIP-44 encryption
with wrong-recipient and HMAC-tamper rejection, and NIP-17 preparation plus
NIP-59 unwrap for both sender and recipient copies offline. Gift-wrap tampering
and third-party unwrap are rejected. The subprocess helper's ordinary test
invocation is intentionally skipped; its body executes in all eight subprocesses.

## Limits and Follow-Up

- Runtime/first-run/profile wiring is not part of this change. No application,
  command, interface, or runtime file is modified here.
- Linux and macOS executables were compiled, not executed. Their Unix permission
  and symlink tests require native execution before claiming platform coverage.
- This is loopback transport authentication, not LAN discovery, broadcast
  signing, mDNS, a 60-second idle audit, a NAT/relay lab, or the full B1/I8 gate.
- S4 size/RSS measurements and the full zero-CGO application/release matrix remain
  separate work. A test executable's size is not a production binary delta.
- Filesystems without hard-link and Windows DACL support fail closed. FAT/exFAT
  support is not claimed. State directories must not be writable by untrusted
  users; ancestor-directory substitution is not defended against.
- File contents are synced before publication, but directory-entry durability
  across sudden power loss is not guaranteed. An interrupted process may leave
  an owner-only temporary file. No recovery/panic-wipe/secure-erasure promise is
  made here, nor can a syntactically valid replacement scalar be identified
  without an independent trusted identity reference.
- The owner, an administrator, or a compromised process can access the key. It
  is not encrypted at rest or locked in memory; this does not implement the
  encrypted event store, backup UX, hardware signing, or secret erasure.
- NIP-17/44/59 do not provide forward secrecy. This is a valid-input protocol
  interoperability proof, not an adversarial audit of the pinned libraries.
  `GiftUnwrap` does not itself verify the outer gift-wrap signature, kind, or
  recipient tag; a future event ingestion boundary must validate those first,
  along with quotas and the relevant rumor/seal semantics.

No genuine blocker to the scoped installation identity and S1 proof remains.
