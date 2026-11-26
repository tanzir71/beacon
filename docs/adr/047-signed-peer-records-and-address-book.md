# ADR-047: Signed Peer Records and Durable Address Book

Date: 2026-11-26. Status: component implemented; application/invite/dialer
integration and full B4 acceptance remain open.

## Boundary

`internal/links/addressbook` is a local component for the Links owner. Its
constructor opens a trusted state database and its caller must close it. It
does not start a service, resolve names, open sockets, create identities, inspect
site folders, grant dial permission or change human-verification state. This
iteration adds no CLI command, API route, UI claim or new outbound path. Wiring
it into the independently supervised Links lifecycle follows with real invites.

```go
Sign(ctx, installationIdentity, record, now) ([]byte, error)
Verify(signedBytes, now) (Record, error)
Open(ctx, localDatabasePath, installationIdentity) (*Book, error)
(*Book).Import(ctx, signedBytes, now) (changed bool, err error)
(*Book).Records(ctx, now) ([][]byte, error)
(*Book).Close() error
```

Times are explicit for validation/reconciliation; production adapters must use
their current clock at ingestion and again before dialing. A record's addresses,
bucket and roles are issuer claims. A valid record proves control of a key; it
does not prove a route works, a role is available, or that a person was verified.
Names/petnames and the safety-number confirmation need their own application
state. No imported record is marked human verified.

## Signed Format

Reuse the already selected `fiatjaf.com/nostr` SDK and installation signer. The
envelope is a Nostr kind-30078 event with exactly one tag,
`["d","beacon/peer-record/v1"]`. Its content is canonical JSON of:

```json
{"public_key":"<Nostr hex>","peer_id":"<libp2p ID>","addresses":["<multiaddr>"],"network_bucket":"<opaque claim>","roles":["mailbox"],"issued_at":1806000000,"expires_at":1806043200}
```

Both the canonical event ID and the SDK signature must verify. The event key
equals `public_key` and its creation time equals `issued_at`. Extract the
secp256k1 public key from the libp2p peer ID and compare its SDK x-only BIP-340
serialization. Do not guess the original compressed-key parity from a Nostr key.
The signed peer ID carries that binding. All cryptography remains in the
existing libraries; no direct module, version, Go floor or license changes.

The outer object requires exactly the seven standard event fields, without
duplicate keys or trailing JSON. Extra unsigned fields are refused before SDK
decoding. Canonical content rejects extra/duplicate fields, null sets and
alternate encodings. String sets are sorted and distinct; Sign copies input
slices before sorting them. The signed wire limit is 16 KiB, with at most eight
512-byte addresses, four roles and a 64-character ASCII network bucket. An empty
bucket or role set is allowed. Buckets have no geographical meaning in this
component. Roles are observation, rendezvous, relay and mailbox.

Accept concrete IPv4/IPv6 and bounded lowercase DNS host multiaddrs over TCP or
QUIC v1, with a nonzero port and terminal `/p2p/<subject>`. A relay path includes
one relay identity and `/p2p-circuit` before the subject identity. Reject
unspecified/multicast/mapped IPs, other transport stacks, self relays and mismatched
subjects. Parsing a DNS address never resolves it. Future adapters must apply
their own family/provenance/budget policy; these formats cannot enable WAN.

Expiry must follow issuance and be no more than 24 hours later. Issuance may be
at most five minutes ahead of the supplied clock. A record is refused exactly
at its expiry second. The handover's six-hour republication/address-change owner
is still pending; the lifetime bound does not implement that scheduler.

## Durable Storage and Reconciliation

Use the selected pure-Go modernc SQLite driver, WAL, FULL synchronization, one
connection and an 8192-page cap (32 MiB at the default page size). A mutex joins
Import/Records with Close. Each
import verifies its input before a transaction. Admission, the 500-identity cap,
comparison and replacement occur in one transaction. There is no automatic
eviction of contacts to admit hostile new records. A full book permits updates
to existing entries. Database errors fail the operation without an import ACK.

Each identity retains one record. A later issuance replaces an earlier one;
equal issuance uses the lexicographically smaller canonical event ID, following
the Nostr replaceable-event tie rule. Exact replays are unchanged. An expired
latest record retains its slot/high-water mark so replay of an older, longer-
lived address cannot resurrect it. Records returns only currently valid signed
bytes, in public-key order, after authenticating/decrypting/verifying stored data.
Returned buffers are independent. No retry or dial backoff exists here.

An SDK NIP-44 encrypted owner proof binds the file to the installation. Each row
encrypts a domain prefix and complete canonical signed bytes to that installation
using the same documented self-encryption construction as ADR-021. The owner
proof, domain and row/public-key binding must verify on opening. Missing proof
with existing records, wrong identity, corrupt ciphertext or invalid signatures
fail closed without replacing the data. Startup still verifies signatures on
expired rows but retains them without making them available to a dial adapter.

Addresses, buckets, roles and signatures are encrypted in database/WAL payloads.
Contact public keys remain plaintext SQLite indexes; counts, file sizes and
access metadata remain observable. This component does not encrypt SQLite pages
or promise to hide the contact graph from someone who can read local state.
State paths remain trusted local inputs, as in the existing Events owner.

## Evidence and Remaining Work

- Fresh full isolated baseline passed at 92cefcd before changes. First tests
  failed on the missing APIs; a later hostile-envelope test failed on accepted
  unsigned fields. The strict envelope check fixes that regression.
- Focused native races passed: addressbook 2.210s and i18n 1.807s. Tests cover
  signatures, key/address binding, expiry, malicious signed semantics, caller
  ownership, close/reopen persistence, wrong key/corruption/missing proof,
  encrypted database/WAL/SHM payloads, transactional capacity, tied convergence,
  refresh at capacity and retained high-water marks after expiry. The final
  localization regression failed on the storage wrapper, then passed with the
  selected Banglish prefix and preserved errors.Is cause. Full native lint
  reported zero issues; native whole-suite timing acceptance stays open.
- The new parser passed its 60-second native fuzz run with 476878 inputs and
  terminal PASS at 61.079s, including a real signed seed. No crash occurred.
- The initial full source gate passed. After the localized prefix/test change,
  the final full isolated Linux gate passed: lint zero issues; all races
  (addressbook 2.678s, command 12.100s, app 4.023s, events 34.758s, links 64.955s,
  server 18.807s, dashboard 3.175s); version injection; three zero-CGO targets;
  optional tray; shipped scan. Validated tree:
  29396357882599599405fb8431262ab4c1565f63. Only STATE/ADR evidence changed after
  that gate. Existing tests, deadlines, scheduling and resource caps are intact.
- All three validation containers were inspected stopped/exit-0/no-OOM and then
  removed with their internal network. Cache/log/archive artifacts remain.
  No PR, Action, push, tag, release, publication, remote or installed-OS change.

The application currently still exposes live discovered people. Actual
invite/accept and safety-number UI/CLI, SMS coding/expiry, QR exchange, scheduled
record republication, authenticated/quota-limited peer exchange, signed seed
bundles, provenance-tagged policy scheduling, stale-address backoff and bundle
merge remain open. The new component cannot establish the full B4/I6 or B5
criteria. Native whole-suite timing acceptance remains separately open.
