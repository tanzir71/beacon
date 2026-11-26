# ADR-051: Publication and Authenticated Peer Exchange

Date: 2026-11-26. Status: LAN publication/exchange implemented; signed seeds,
WAN policy, full B4/B5 and native whole-suite acceptance remain open.

## Behavior and Ownership

Links publishes its current signed self-description on listener changes and at
six-hour renewal. Authenticated Beacon peers exchange bounded pages of these
public signed records. A learned third-party record can reach the existing policy
router and establish an authenticated LAN path. Imports remain warm addresses;
they cannot create a contact, petname or human-comparison flag.

The existing Links transport scope owns publication and exchange workers, the
stream handler and a bounded address-event subscription. No fifth service,
listener, outbound dial mechanism or dependency. Both RPC directions recheck
current delivery policy. Client streams use libp2p's no-dial context, so exchange
requires an existing connection and cannot bypass ADR-050's source/budget gate.
Stopped/cautious transport does not publish or exchange over a peer connection.
Source failure cancels through existing Links supervision; requests/workers and
the subscription are closed/joined with their scope before the store closes.

Use the pinned libp2p EvtLocalAddressesUpdated subscription with one buffered
event, plus a five-second fallback check. A peer-confirmation/publication hint is
also bounded and coalesced. Publication runs independently of an RPC waiting on
the network. The exchange worker fairly visits fresh connected peers, advances
page cursors and backs off unsuccessful/unsupported partners. Neither a record
nor an exchange counter creates human trust, reach or message-delivery evidence.
The existing Beacon confirmation/recipient persistence ACK meanings remain.

## Durable Self Publication

An additive singleton local_record table stores a canonical envelope containing
actual publication milliseconds and the complete SDK-signed ADR-047 event.
Use existing NIP-44 self-encryption and beacon/address-book/local/v1:. Opening
the book verifies the encrypted owner, canonical envelope, full signature,
installation key/peer binding and self-record semantics. Missing owner proof
cannot bless an existing local row. It occupies no remote warm/contact slot.

Self records contain the current bounded listener snapshot, empty roles/bucket
and a 24-hour lifetime. Unchanged valid addresses reuse the event until six hours
from its stored publication time; a listener change signs a new one. Issuance is
max(clock seconds, previous issue plus one), preventing same-second address
changes or process/scope restart from losing the book's high-water ordering.
The existing five-minute skew bound still applies; no clock or expiry check is
relaxed. Expired self data remains only as a signing high-water, never served.

The live cache is invalidated when current listeners change before signing, and
missing listeners cannot return stale addresses. Only live available issue/expiry
facts are shown. No display name, contact metadata, automatic relay role, router
mapping, address observation or public reach claim is added.

## Wire Protocol and Authentication

Protocol /beacon/peer-records/1.0.0 carries one request and one response, each
prefixed by a four-byte big-endian JSON-body length. Total frame is at most
65536 bytes. Reserve stream memory before allocating/reading its bounded body.
Use the existing sixteen request slots, per-peer stream caps and ten-second
deadline, with policy checks before record reads/writes. No compression,
cryptographic primitive, cipher or new identity format is introduced.

The request is {self, cursor, want}: the sender's complete current signed event,
an integer row cursor 0..500 and count 1..8. The response is {records, next}, with
1..8 complete events and a bounded next cursor. The first event is the responder's
own current record. Strict UTF-8/JSON object parsing refuses missing, unknown or
duplicate keys, wrong types, trailing data, oversized events and unbounded counts.
Each event retains ADR-047's signature, semantic, key-binding and expiry checks.

A secure transport connection alone cannot retrieve data. The handler first
requires the exact remote transport key/peer ID to match fresh Beacon handshake
evidence; unauthenticated streams are reset before body reads, quota allocation,
record lookup or output. The offered self record must match that authenticated
identity. A response's first record must match its actual remote peer. All records
are verified and duplicate subjects refused before importing any response entry;
a bad last signature cannot purchase partial imports. Capacity/expiry races
withhold records without granting a route. Local storage failures remain local
supervision errors, distinct from hostile frame refusals.

Only signed public events travel. Query a bounded ordered SQLite page before
decrypting; do not load the whole 500-row book per request. Keep row positions
through expired/filtered entries, skip invalid-time/self/receiver echoes, and
advance or wrap the cursor. Frame construction stops before overflow and retains
the unprocessed position. Local petnames, verification, retry metadata and the
encrypted singleton envelope are never serialized for a peer.

## Quotas and Live Facts

All new defaults live in links/policy.Exchange and are copied to Network facts:

| Bound | Default |
|---|---|
| Window | 60 seconds |
| Requests per peer, both RPC directions combined | 4 |
| Requests across all identities/directions | 16 |
| Frame bytes per peer, in each direction | 128 KiB |
| Frame bytes overall, in each direction | 512 KiB |
| Records per peer, in each direction | 32 |
| Records overall, in each direction | 128 |
| Events per response | 8 |
| Total bytes per frame, including length prefix | 64 KiB |

The bounded peer ledger belongs to Service, so reconnect and transport policy
restart do not replenish a window. Unauthenticated identities allocate no entry;
global request admission also bounds authenticated identity churn. Negative
charges/clock rollback cannot refill an allowance. Bytes are charged before body
allocation or output and records before importing/exporting. Denied/cancelled
operations conservatively retain spent allowance. Limits are application record
frames, not a claim about all wire overhead or future WAN idle bandwidth.

Network API/CLI and lazy details expose live publication issue/expiry, handled
exchanges, authentic new/updated imports, refusals and quota values. They contain
no identities, addresses, signed events or private contact metadata. Handled
exchange counts do not assert remote persistence or delivery. Missing/stopped
facts stay unavailable. Nine scoped keys bring both catalogs to 1389; the initial
Home payload, existing fonts and original core budget remain unchanged.

## Verification and Open Work

The final whole isolated Linux gate passed at source tree
`350cecc0b8e798e73b298ad10a89a334aaff0c75`: format, lint zero issues, all races
(command 19.769s, app 5.997s, Events 40.493s, Links 84.798s, addressbook 7.135s,
server 16.769s, dashboard 3.871s), version injection, Windows/Linux/macOS
zero-CGO targets, optional tray and shipped scan. Only STATE/ADR evidence changed
afterward. Native component races passed (Links 95.811s, addressbook 14.886s,
dashboard 2.821s, i18n 2.876s), and final native lint reported zero issues.

The new object parser passed 68355 inputs over a 60-second two-worker native fuzz
run, terminal PASS at 61.183s. Actual race-built serve/CLI Network, SMS and
original-image QR browser proofs passed. The unchanged full-shell WCAG 2.2 check
caught adjacent 22px summaries; 44px targets/padding in the lazy module fixed
them without changing the initial payload budget. Regenerated shell and rebuilt
Network proofs passed both languages/themes, 320px, axe, publication/quota facts,
policy/cautious/restart/outage and all prior assertions. Screenshots were inspected.
All handles reached terminal results. Both baseline/final containers were
inspected stopped at exit 0/no OOM and removed with their owned internal network;
shared cache, logs, archives and browser artifacts remain. No unchanged retry
or weakened assertion, deadline, concurrency or resource bound obtained green.

New real-host TCP/QUIC proofs learn a third party, persist its signed
record and use the real router; the sender's private name/verified flag do not
become recipient contacts. Other live proofs refuse transport-only and exhausted
peers without data, reject an invalid last signature before any response import,
track a real listener addition and clear publication with scope shutdown.
Store tests cover six-hour renewal, same-second address changes, reopen ordering,
missing listeners, corrupt ciphertext and bounded pagination. Quota tests cover
both directions, reconnect/window/rollback and identity churn. No assertion,
deadline, concurrency or prior traffic/resource cap is relaxed.

Signed seed bundles, spoken invites, WAN exchange/provenance/destination limits,
lighthouses, NAT/field proof and release work remain open. This establishes no
complete B4/I6/I7 or milestone. No PR, Actions, push, tag, release, publication,
remote configuration or installed-OS change.
