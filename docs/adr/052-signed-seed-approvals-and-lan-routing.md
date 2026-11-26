# ADR-052: Signed Seed Approvals and LAN Routing

Date: 2026-11-26. Status: format, encrypted approval store and owned LAN routing
implemented. Operator API/CLI/UI import and signing flows, distributed initial
lists, WAN transport and full B4/B5 acceptance remain open.

## Introductions and Signatures

A lighthouse list is a curator introduction, not a claim that each listed
computer signed a current address record. Keep it separate from ADR-047's
subject-signed warm records and contact trust. List membership and role strings
cannot create a contact, human comparison, implemented lighthouse role, reach
observation or message-delivery evidence. Actual transport and Beacon handshakes
still prove the target's installation identity.

The JSON bundle is `{manifest, signatures}`. The version-one manifest contains
`id`, `name`, `issued_at`, `expires_at`, and sorted unique `entries`. Each entry
contains the bound Nostr public key/libp2p ID, sorted unique addresses, network
bucket and nonempty sorted roles. Reuse existing address syntax, identity binding
and per-entry bounds; stored WAN/DNS/circuit claims do not enable those paths.

Each detached signature includes its full public key, event ID and 64-byte
signature. Reconstruct a normal SDK Nostr event: kind 30078, created_at equal to
manifest issuance, one d-tag `beacon/seed-bundle/v1`, and content equal to Go's
canonical JSON manifest. The existing pinned SDK signs and verifies every proof;
no new cipher, signature construction, key or dependency. Any edit to any member,
role, timestamp or display name invalidates every attached signature.

The pure review returns every signer's full key and independent verified flag.
Expiry/future time is separate from signature evidence. Import requires every
attached proof to verify and the list to be current; a valid first proof cannot
purchase partial import of a bundle with a bad second proof. Verification does
not itself establish human trust in a curator. No curator or remote endpoint is
hardcoded or automatically trusted; a new store has no approved lists.

Input is bounded before verification. Strict UTF-8 JSON rejects duplicate keys
at every depth, unknown fields, case aliases, trailing data, excessive nesting,
noncanonical ordering of identity/address/role sets and invalid field bounds.
Whitespace and object-key order are harmless. Creation sorts deep copies of
caller-owned entries; co-signing requires a fully valid current bundle.
Compare positive issuance against the skew in integer seconds; converting an
arbitrary int64 Unix timestamp to a Go Time before subtraction can wrap a far
future claim into the past. A signed extreme-timestamp regression proves refusal
while preserving independently valid signature evidence.

## Explicit Approval and Persistence

SHA-256 of the canonical whole bundle identifies the exact reviewed content and
signer evidence. Import requires this digest; the future operator surface must
show the signers and obtain explicit approval for that exact review. The registry
key is SHA-256 of domain, manifest ID and sorted signer set. Another curator
cannot replace a list by reusing its display name or ID. Changing the signer set
requires a separate local approval. These hashes are public fingerprints only.

The additive `seed_lists` table indexes the registry key and stores an envelope
of signed bundle, enabled flag and approval time with SDK NIP-44 self-encryption
under `beacon/seed-list/approval/v1:`. Opening requires the existing encrypted
owner proof, authentic canonical envelope and all SDK signatures. Verify the
stored bundle at its authenticated approval time, retaining expired lists and
issuance high-water across restart. Current route selection independently checks
current time. A missing owner proof cannot adopt existing list rows.

Same registry key: newer issuance may replace the manifest; older issuance and
different content at equal issuance are refused. Disabled/expired approvals
retain this high-water. Export returns signed public bundle bytes without local
enabled/approval/retry/contact state. List/enable/export operations perform no
network I/O. Enabling requires current validity. The local ContactsService store
owner remains usable while transport is stopped; it owns all short operations
with the existing sixteen-slot scope and joins them before closing the book.

## Scoped Routing Authority

The Links transport scope owns a bounded seed router. It uses only enabled,
current approvals, skips self/fresh connected/in-flight targets, applies the
unchanged LAN filter, and fairly selects one attempt group per tick. A separate
coalesced seed update channel prevents the record router from consuming its
wakeup. A one-minute bounded scan covers missed hints. Errors/panics use existing
Links supervision and shutdown joins the worker.

An opaque route retains its complete bundle and live approval epoch. Reservation
revalidates every proof, exact entry, list key, digest and expiry, then checks the
current stored approval inside the same transaction as the retry claim. Editing
exported route fields cannot widen authority or spend a retry. The target shares
ADR-050's persisted per-public-key schedule with subject records: 30 seconds,
2 minutes, 10 minutes and 1 hour with +/-20 percent jitter. Renewing, disabling,
removing/re-adding or reopening a list cannot reset this schedule.

Every actual TCP/QUIC backend call has a distinct `approved-seed` source carrying
the target key, exact review digest and registry key. A source string cannot
authorize it. The single-use opaque reservation rechecks the full bundle and
live approval, binds exact target/address subsets and consumes each address only
once. A curator receipt cannot become a subject-signature receipt. Existing
transport source checks, current policy, eight-attempts-per-second LAN budget,
shared backend cleanup and connection/stream/request caps remain in force.

Updating or disabling a list, or closing its store, cancels its approval epoch.
Waiting transport observes cancellation before reserving credits/backend I/O;
the direct epoch check also refuses later authorization. Bundle expiry bounds
the actual backend context. Revocation stops pending list-based introductions;
independently learned authentic records or existing connections are separate
authority and are not erased. An approved public endpoint still cannot enable
WAN, DNS or circuit transport. This is no claim of complete I6/I7 acceptance.

## Bounds and Retry Tombstones

| Bound | Default |
|---|---|
| Complete signed JSON bundle | 32 KiB |
| Entries per bundle | 32 |
| Signatures per bundle | 8 |
| Approved lists, including disabled/expired | 8 |
| Curator-list lifetime | 30 days |
| Future issuance tolerance | Existing 5 minutes |
| JSON nesting | 16 |
| Combined persisted retry identities | 756 (500 warm records + 8 x 32 seeds) |

Removing a target from a renewed list retains its encrypted retry tombstone.
An authenticated optional `seed_origin` field allows reopening this history
without requiring current membership; it never grants introduction authority.
The optional omitted field preserves old canonical retry rows. New identities
are refused once all 756 lifetime slots are occupied, while existing identities
can continue their schedule. Routers skip capacity refusals without I/O or
history eviction. List churn cannot grow storage or erase retry progression.

The existing 500-record book, eight addresses per entry, discovery queue and
all network admission limits remain unchanged. The extra approval/history bounds
are local storage bounds, not a wider bandwidth or resource-budget claim.

## Verification and Remaining Work

Failing tests preceded implementation for bootstrap, cancellation, renewal
tombstones and edited route lifetime. Native scoped race checks cover encrypted
approval/reopen, exact digest, high-water, mixed signatures, shared backoff,
expiry evidence, list/history caps, exact backend provenance, one-use receipts,
live import wakeup and real TCP/QUIC Beacon authentication without subject
records or automatic contact trust. The pure parser also has a 60-second native
fuzz run after the timestamp repair (71,848 executions, terminal PASS 62.000s).

The final whole isolated Linux gate passed at source tree
`cf2d566a3f285c55733e328afcbe5ece51e6572c`: format, zero lint issues, all race
packages (command 19.645s, Links 97.614s, addressbook 13.338s, server 27.658s,
dashboard 4.911s), version injection, three zero-CGO targets, optional tray and
shipped scan. Only STATE/ADR evidence changed afterward. Native component races
passed Links 79.102s, addressbook 41.955s and i18n 10.982s; the final timestamp/
signature group passed 3.039s. All current handles reached terminal results;
the three exact owned stopped containers and internal network were inspected
and removed. Cache/log/archive artifacts remain. No unchanged whole-suite retry
obtained green; Windows whole-suite acceptance remains open.

This iteration exposes internal store/service contracts and the distinct runtime
source counter. Operator review/import/sign/export controls and corresponding
API privacy, browser/CLI/accessibility evidence are the next iteration. No seed
bundle feature is added to landing status and no full criterion is ticked.
Actual first curators/lighthouse deployments and field tests remain section 13
work. No publication, push, tag, Actions run or release is authorized here.
