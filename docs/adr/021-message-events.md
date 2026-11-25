# ADR-021: Encrypted Local Message Events

Date: 2026-11-25. Status: encrypted local messaging and S2 embedded relay
implemented and verified on Windows; bounded S3 SDK/libp2p reconciliation spike
verified. Production automatic reconciliation and the other B2 gaps below remain.

## Boundary And API

`internal/events` is a context-owned service, independent of the interface and
links services. Its constructor performs no I/O. `Run` opens the database,
checks its encrypted identity proof and message records, publishes readiness,
and runs one serial delivery/retry worker plus an owned notification worker.
It opens no listeners, HTTP server,
relay connection, bootstrap connection or WAN connection. The parent owns the
common HTTP API and wires these methods:

```go
NewService(Options{
    Identity:     installationIdentity, // *identity.Identity
    DatabasePath: databaseFilePath,
    Deliver:      linksService.Send, // func(context.Context, string, []byte) error
}) *Service

(*Service).Run(context.Context) error
(*Service).Ready() bool
(*Service).Send(ctx context.Context, recipientNostrHex, body string) (Message, error)
(*Service).Receive(ctx context.Context, authenticatedSenderNostrHex string, payload []byte) error
(*Service).Messages(ctx context.Context, peerNostrHex string) ([]Message, error)
(*Service).RelayHandler() http.Handler
(*Service).ReceiveWrapped(ctx context.Context, payload []byte) error
(*Service).WrappedEvents(ctx context.Context) ([][]byte, error)
```

The parent wires direct links' receive callback to `events.Receive` and mounts
`RelayHandler()` on the common, access-wrapped HTTP server when appropriate.
The returned handler remains usable across service restarts and returns 503
while messages are unavailable. Forwarding/bundle adapters use `ReceiveWrapped`:
the verified seal/rumor identifies the original author, independent of the
last-hop transport or bundle signer. This does not relax signature or recipient
validation. Forwarded/relay imports have an empty path, not invented local or
internet transport evidence. `WrappedEvents` exports at most the newest 200
serialized gift wraps, including pending outgoing ciphertext, never decrypted
records or identity keys. Export alone is not a delivery ACK. Pagination/full
history export is not implemented. No conversations
API is currently provided. `Message` JSON has `id`, `from`, `to`, `body`,
`created_at` (Unix seconds), `status` and `path`. Status is `queued`, `delivered`
or `failed`, not a socket state or an inferred reach label. Outgoing messages
initially have an empty path. The current acknowledged local transport path
is `beacon`; the parent may render this as "Beacon network". No internet-path
evidence is claimed by this callback interface.

`Deliver(ctx, recipientNostrHex, payload)` must honor cancellation and return
nil only after the destination's `Receive` has validated the message and
successfully committed its SQLite transaction. A socket write, stream close,
relay acceptance or mailbox acceptance is not success. Outgoing `delivered`
is persisted only after this nil result. Received messages are `delivered`
because they have reached this device. A lost ACK causes a replay, not a
second visible message. A crash after remote commit but before the sender's
status update leaves the sender queued until the same payload is acknowledged.

If no allowed route exists, `Deliver` returns (or wraps) `events.ErrNoPath`.
This includes an offline peer, a stopped links service, or a delivery policy
with no configured allowed transport. `errors.Is` classifies this as route
absence, so the message remains queued without consuming its rejection/failure
budget, however long the peer stays offline.

## Wire Format And Verification

Use the already selected `fiatjaf.com/nostr` version
`v0.0.0-20261109232600-26892fc52a80`, with its `nip17` and `nip59` packages.
`nip17.PrepareMessage` constructs a kind-14 unsigned canonical rumor, a
sender-signed kind-13 encrypted seal, and a recipient-addressed kind-1059
encrypted gift wrap signed by a fresh ephemeral key. The SDK owns NIP-44
conversation-key derivation, randomized encryption, authentication and signing.
There is no application-owned cipher, KDF or signature construction.

Each explicit send adds a random 16-byte hex `nonce` tag to the rumor, so two
same-body sends in one timestamp second have different canonical IDs. This is
an event uniqueness tag, not an encryption nonce. Serialize and persist the
recipient gift-wrap event once. Retries and restarts reuse its exact bytes;
they never re-sign or re-wrap the message. The sender's SDK-generated self wrap
is unwrapped in memory to obtain the canonical rumor ID, not transmitted.

Receive requires a bounded JSON gift-wrap event, a matching canonical outer ID,
a valid outer signature and exactly one `p` recipient matching this installation.
Use `nip59.GiftUnwrap` and `Identity.Signer().Decrypt` to decrypt the layers and
verify the seal's signature. Additional checks require kind 13 and a canonical
seal ID, no seal tags, kind 14, an unsigned rumor, a canonical rumor ID, matching
seal/rumor authorship, and one rumor recipient equal to this installation.
These author and ID checks happen before the current SDK normalizes those rumor
fields. For direct `Receive`, the authenticated transport sender must equal the seal/rumor author,
**not** the ephemeral outer gift-wrap signer. Requiring transport/author equality
is deliberately the direct-links contract, not a general third-party mailbox
ingestion API. `ReceiveWrapped` deliberately omits only this last-hop equality
test, retaining the SDK-verified original authorship and recipient checks.

The canonical rumor ID is the `messages` primary key; the outer event ID is the
separate `giftwraps` primary key. Duplicate detection, both quotas and insertion
occur in a single transaction. Importing the same outer
event repeatedly, or a different valid outer gift wrap of the same rumor, shows
one UI message. A fresh valid outer wrap of an existing rumor is retained and
queryable by its outer ID without a second UI row. Exact duplicate outer IDs
return the SDK's duplicate result and do not rebroadcast. On startup, the
outer-event index is transactionally backfilled from already encrypted outbox
records created before the relay existed, preserving exact retry bytes. No
connection or transaction is held while calling `Deliver`, so
the callback may invoke a destination service without database deadlock.

## Encryption At Rest

SQLite itself is **not encrypted**. Use the existing pure-Go
`modernc.org/sqlite` v1.57.0. Before any message plaintext reaches SQL, JSON-encode
the complete `Message` and call:

```go
Identity.Signer().Encrypt(ctx, messageJSON, Identity.NostrPublicKey())
```

This is the SDK's authenticated NIP-44 v2 encryption to the installation's own
public key, using its own installation secret key through the keyer interface.
Read with the corresponding `Signer().Decrypt` and own public key. Each record
and each changed status gets fresh library-managed encryption randomness.
This is a documented self-encryption construction, not SQLCipher or encrypted
SQLite pages. The installation key is managed separately by `internal/identity`;
its owner-only file protection is not implemented by the events module.

An encrypted singleton proof contains `beacon/events/nip44-self/v1:` followed
by the installation's public hex key. Every startup decrypts and compares this
proof, then decrypts all stored message records with a bounded row scan before
becoming ready. A wrong identity, modified ciphertext, or malformed record
fails closed. No legacy plaintext-store migration or silent key replacement is
performed. Ordinary SQLite tools can still read the schema and metadata with
no key, but cannot read message bodies. The service, not SQLite's file opener,
enforces the wrong-key refusal.

The canonical rumor ID, conversation peer public key, timestamp, status,
outgoing flag and retry scheduling fields remain plaintext indexed metadata.
The relay also indexes outer event IDs, ephemeral authors, recipient public keys
and outer timestamps; its payload column contains only encrypted gift wraps.
The persisted wire gift wrap is already recipient-encrypted ciphertext. Thus
this does not conceal identities, message counts, timing or status from someone
who can read the state directory. No plaintext body is bound as a SQL parameter,
including in journals. Functional tests check the live DB, WAL and SHM bytes for
a known message phrase and check them again after shutdown and restart. This
does not provide forward secrecy, secure deletion, protection from a compromised
running process, or protection after the installation key is stolen.

## Bounds And Lifetime

- Bodies: 1 to 4096 UTF-8 bytes, excluding blank-only input.
- Wire payloads: at most 32768 bytes, including event JSON and ciphertext.
- Local encrypted message records: at most 65536 bytes, separately bounded to
  allow JSON escaping to expand an otherwise valid 4096-byte message body.
- Store: at most 10000 canonical messages, 10000 outer gift-wrap events and 256
  queued outgoing messages. Additional valid rewrappings consume the separate
  outer-event quota, not extra UI rows.
- Queries: the latest 200 messages per peer, returned in chronological order
  with canonical ID tie-breaking for same-second messages.
- Public operations: at most 32 accepted concurrent calls; excess calls receive
  a friendly busy error. One coalesced notification slot and one retry worker.
- SQLite: one connection, 3-second busy timeout, WAL, FULL synchronization and
  a maximum of 32768 main-database pages (128 MiB with normal 4096-byte pages).
  WAL/SHM are additional SQLite-managed files; this is not a total-filesystem
  byte quota. A full store fails rather than dropping existing messages.
- Delivery: 2-second context per callback; at most 16 non-route-absence attempts
  per message; exponential delays of 250 ms, 500 ms, 1 s, 2 s, then 4 s maximum.
  Scheduling and attempt counts survive restarts. The worker checks every
  100 ms and on a coalesced send notification. Missing `Deliver` keeps queued
  messages queued without spending attempts. `ErrNoPath` keeps the message queued
  and schedules the next attempt 4 seconds later without spending its failure
  budget. Exhausted genuine failures end in `failed`, never in `delivered`;
  manual resend is a new explicit send.

`Run` rejects overlaps until all previous cleanup, including database close,
has finished. Readiness is revoked on cancellation/failure; new operations are
rejected. Existing operations combine their caller context with the current
Run context and are joined before database close. Delivery runs on the Run
goroutine, so there are no detached callback workers. Cancellation cannot
forcibly terminate a callback that violates its context contract; Run waits for
it rather than leaking it. Store failures in the retry loop propagate from Run
and cancel/join public operations. Request-specific validation and persistence
errors return to their caller.

## Embedded Relay

This is the actual `fiatjaf.com/nostr/khatru` HTTP/WebSocket relay, not a protocol
emulator. `relayStore` implements `eventstore.Store` over the Run-owned pure-Go
SQLite database, with explicit `StoreEvent`/`QueryStored` hooks preserving request
cancellation and generation ownership. It does not call `UseEventstore`, whose
extra expiration-manager goroutine is not needed here. Deletion and replaceable
events return explicit policy errors; COUNT and NIP-77 are not advertised or
enabled on the runtime handler. The internal store interface still provides a
bounded full-store count for its supported filters.

The parent owns the listener and root access gate. Independently, the handler
requires the actual TCP remote address to be loopback, a loopback literal or
`localhost` Host, and an absent or exact same-Origin browser header. It rejects
cross-site fetches. Forwarded address headers never grant access. There is no
option enabling remote/public/mailbox access in this slice. A future explicit
role must add authentication and suitable public rate/admission policy before
loosening this gate; binding the parent's common port to a LAN interface alone
does not expose this handler.

Only canonical-ID, correctly signed kind-1059 events with one recipient equal
to this installation pass `OnEvent`. Store then performs the complete SDK
seal/rumor validation and commits both indexes before khatru emits positive OK.
Outer ephemeral authors are not compared with a last-hop sender. Queries expose
only ciphertext addressed to this installation, not arbitrary outbox recipients.
Recipient/time/outer-ID ordering is SQLite-indexed; filters use SDK matching for
IDs, ephemeral authors, kind, recipient and timestamps. Results are newest-first,
at most 200, with outer ID tie-breaking. Explicit zero limits are honored. Search,
unrecognized tags, other recipients, other kinds and excessive filter sizes are
rejected rather than silently treated as general-relay queries.

Admission bounds: 8 upgraded connections; 8 accepted filter requests per
connection lifetime (including concurrent or multi-filter REQs); 200 IDs,
32 authors and 1 recipient tag per filter; event payload 32768 bytes and complete
WebSocket frame 33792 bytes. A connection must reconnect after its filter budget
is consumed. Writes have a 2-second deadline and idle clients need pong within
30 seconds. The existing 32-operation admission gate also bounds SQLite hooks.
No application goroutine is created per queued delivery or import notification.

Direct/forwarding imports notify live relay subscribers only after commit through
one owned worker and a 32-event queue. On overflow, existing sockets are closed
so subscribers must reconnect/query rather than silently miss an unbounded
backlog. Run cancellation closes tracked hijacked sockets, calls khatru
`DisconnectAll`, and joins the owned notification worker and admitted database
operations. Old hooks cannot acquire a new Run's database. Khatru internally owns
its WebSocket reader, ping and per-frame dispatch goroutines and provides no
public join primitive; closing/canceling its connections terminates that work.
The per-frame upstream dispatch model is not a strict hostile-client goroutine
quota, another reason this handler remains local-only rather than a public relay.

## Maintained Upstream Fix

The final race suite reproduced an actual race in the selected/latest upstream
khatru: `listener.go` candidate iteration called `set.SliceSet.Slice` while a
concurrent CLOSE called `SliceSet.Remove`. A previous smaller race run had passed;
that result was not treated as proof once the larger suite exposed the race.
Both `nostr@latest` and `fiatjaf.com/lib` version lookup confirmed no newer fix.

Root `go.mod` therefore replaces `fiatjaf.com/lib v0.3.7` with the maintained
source subset at `internal/events/upstream/fiatlib`, not a cache patch. Only the
actual `channelmutex` and `set` packages consumed by khatru are carried, with
upstream provenance headers and the original Unlicense. Channel mutex, HashSet
and the Set interface are unchanged apart from headers. SliceSet changes are:

- A per-instance RWMutex around reads and mutations.
- Detached constructor/iteration slices, so readers never retain mutable backing
  arrays after a lock is released.
- Set algebra using detached snapshots rather than direct unlocked access to
  another SliceSet's internal storage; no nested cross-set locks.

Khatru protocol handling and all cryptography remain the actual pinned upstream
code. ADR-023 subsequently adds a separate SDK subscription synchronization
patch after the combined Linux gate exposed a second race. This is explicitly **not** unmodified-upstream
acceptance. Review/remove the replacement when upstream supplies a safe fix;
review it again if khatru starts importing other `fiatjaf.com/lib` packages.
The subset's Go directive remains upstream's 1.23.0; the root stays 1.26.0.
HashSet is not claimed to be concurrently safe; khatru's dispatcher uses SliceSet.

The regressions execute from the root `internal/events` test package, not hidden
nested-module tests: concurrent Snapshot/Add/Remove/Reset/read/set-algebra and
alias ownership checks, plus real SDK concurrent publish and EOSE/Unsub/CLOSE.
Those and the original failing filter test passed 10 race-enabled repetitions
after the source fix. Tests were not serialized, assertions suppressed, or
timing delayed to hide the race.

## Dependency Review

No SDK, SQLite or existing selected dependency version was upgraded for S2 and
the root Go 1.26.0 floor is unchanged. The selected modules newly made explicit
relative to the identity/events handoff are below. Versions come from the
existing SDK/MVS graph, not `go get -u`. The lib requirement is direct because the
root race regression imports it; the other eight requirements are indirect.

| Module | Version | Declared Go Floor | License |
| --- | --- | --- | --- |
| `fiatjaf.com/lib` | `v0.3.7`, local maintained subset above | 1.23.0 | Unlicense |
| `github.com/andybalholm/brotli` | `v1.1.1` | 1.13 | MIT |
| `github.com/bep/debounce` | `v1.2.1` | none declared | MIT |
| `github.com/fasthttp/websocket` | `v1.5.12` | 1.21, upstream toolchain 1.23.4 | BSD-2-Clause |
| `github.com/klauspost/compress` | `v1.20.1` | 1.25 | BSD-3-Clause; Apache-2.0 for `gzhttp` subtree |
| `github.com/rs/cors` | `v1.11.1` | 1.13 | MIT |
| `github.com/savsgio/gotils` | `v0.0.0-20240704082632-aef3928b8a38` | 1.20 | Apache-2.0 |
| `github.com/valyala/bytebufferpool` | `v1.0.0` | none declared | MIT |
| `github.com/valyala/fasthttp` | `v1.59.0` | 1.21 | MIT |

The unchanged `fiatjaf.com/nostr` module is Unlicense. `go mod tidy` additionally
records upstream-test checksums for `github.com/PowerDNS/lmdb-go v1.9.3`
(Go 1.17, BSD-3-Clause wrapper/OpenLDAP-2.8 bundled LMDB) and
`github.com/xyproto/randomstring v1.0.5` (Go 1.17, BSD-3-Clause).
`go mod why` identifies LMDB only through `khatru.test -> eventstore/lmdb`.
Neither LMDB nor its C sources are in the events service/test build graph.
Our tests run the actual khatru server against modernc SQLite, not upstream's
LMDB fixtures. `CGO_ENABLED=0 go list -deps -test` selects no CgoFiles and the
entire focused suite runs with CGO disabled. Race testing enables CGO only for
Go's race runtime. Distribution must retain applicable MIT/BSD copyright and
license notices and Apache notices where required; this review is not a claim
that a final installer notice bundle has already been produced.

## Verification And Remaining Work

Focused offline tests cover two real persisted installation identities and SDK
signatures/encryption, persistence-before-ACK state, duplicate imports including
fresh wrapping of the same rumor, concurrent duplicate imports, delayed offline
delivery, byte-identical retries across restart, tampered outer signatures and
ciphertext, wrong recipients, wrong transport authors, false rumor authors/IDs,
restart persistence, wrong store identity, corrupt local ciphertext, DB/WAL/SHM
plaintext absence, no-I/O construction, overlapping Run rejection through cleanup,
joined/canceled callbacks and public operations, bounded operations/queries/queue,
unique explicit sends and finite retry failure. No external network is required.
An additional deterministic retry-driver test proves 20 wrapped `ErrNoPath`
results preserve queued state and the same payload, each schedules a bounded
4-second retry, and a subsequent real receiver-persistence ACK delivers once.

S2 tests use real SDK clients on dynamic ephemeral loopback WebSocket listeners
mounted under a parent mux, and cover publish/positive OK only after persistence,
query/filter/order/limit/EOSE, live subscriptions, duplicate outer and rumor IDs,
new wrappers of an existing rumor, restart through the same mounted handler,
old-outbox index backfill, foreign Host/Origin/remote rejection, connection/filter
bounds, malformed SDK NOTICE, invalid kind/ID/signature, wrong recipient, corrupt
NIP-44 content, event oversize and actual oversized-frame disconnect. Runtime
code still opens no listener. Guarded clients refuse DNS/non-loopback dials.

The bounded S3 spike is also real: two distinct persisted identities/SQLite
stores each write two messages while partitioned. The SDK NIP-77 engine exchanges
OPEN/MESSAGE/CLOSE envelopes over one actual loopback TCP/Noise libp2p stream,
finds both missing-ID sets, and SDK NIP-01 REQ/EVENT/EOSE/OK envelopes transfer
only those ciphertexts. Recipient `ReceiveWrapped` commits before OK. Both stores
converge to the four outer IDs and four UI messages, without sharing installation
keys or plaintext. The connection gater records exactly one loopback dial and
zero external attempts. The stream protocol ID is explicitly test-only,
`/beacon/s3-spike/nip77/1`; there is no invented production reconciliation endpoint.

Focused verification on Windows after the maintained race fix:

- `GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test -mod=readonly -count=1 ./internal/events`:
  all 18 tests passed, 5.450 s.
- `CGO_ENABLED=1 CC=<llvm-mingw>/clang.exe go test -mod=readonly -race -count=1 ./internal/events`:
  all 18 tests passed, 24.415 s, no race reports. CGO enables the race runtime,
  not the SQLite driver.
- `go vet -mod=readonly ./internal/events`: passed.
- Scoped `golangci-lint run ./internal/events/...`: 0 issues, no configuration
  exclusions or disabled rules added.
- `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly ./internal/events`
  and the equivalent `darwin/arm64` build: passed; package compilation only,
  not native platform execution evidence.
- `go mod verify` and `go mod tidy -diff`: passed after recording the required
  upstream-test checksums and maintained local replacement.

Final commands also set `GODEBUG=goindex=0` to avoid the shared Go module-index
cache issue reported during concurrent work; no shared cache was deleted.

The initial encrypted-events-only slice could not probe khatru because dependency
checksum edits were then forbidden. The subsequent explicit S2 authorization
allowed the module changes above and replaced that blocker with actual runtime
tests. S2 publish/query/store/restart and this bounded S3 stream spike now pass on
Windows, including race checks after the disclosed upstream fix. Native Linux
and macOS relay execution remains unverified; cross-compilation is not execution.

This slice does not complete B2: production S3 scheduling/pagination/resumption,
runtime NIP-77 enablement and independent limits/security review, public/ISP
relay or mailbox roles and authorization, S7 signed editable internet relay lists,
internet-path and multipath evidence, delivery settings, UI/API wiring, read
receipts, retention/deletion controls and attachments remain outside this service.
Forwarding ciphertext import/export is an API capability, not completion of the
whole B5 mailbox or B7 signed bundle product workflow.
No full fixture gate, deployment, commit, push or Actions run is part of this
verification.
