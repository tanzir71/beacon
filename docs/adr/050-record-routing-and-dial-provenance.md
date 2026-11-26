# ADR-050: Record Routing, Dial Provenance and Persistent Backoff

Date: 2026-11-26. Status: signed-record LAN routing implemented; WAN policy,
full B4/B5 and native whole-suite acceptance remain open.

## Result and Ownership

A saved current signed introduction can reconnect without mDNS or broadcast
rediscovery. Accepting a contact wakes the Links router and can deliver an already
queued encrypted message. Acceptance still grants no human verification; the
full safety-number comparison remains separate. Records do not create reach or
delivery facts until the existing authenticated Beacon handshake/recipient ACK.

Links owns the router as a context-bound worker of its existing transport scope.
The supervised local ContactsService supplies canonical signed bytes and short
database reservations. It does not hold a store request slot during a network
wait. Stop cancels and joins workers/requests before the SQLite owner closes.
Policy-disabled/cautious transport performs no record dialing; the local contact
store remains available. There are still four equal app services.

## Provenance at Actual Transport I/O

The TCP and QUIC wrappers now require an exact-peer/exact-address source lease
before they can reserve a dial and call the underlying transport. Supported
sources are an existing explicit ConnectLAN introduction, filtered LAN discovery,
or an SDK-verified signed peer record. LAN discovery remains confined to actual
on-link prefixes/loopback. Every source still passes the original LAN-only gate;
this work enables no WAN, DNS resolution, relay, bootstrap or address scanning.

Signed authority retains the canonical event ID and Nostr public key. Its
compressed-key peer binding, content and expiry are checked using ADR-047's SDK
verification. It also needs an opaque granted database receipt for that exact
public key/event. One receipt creates one source lease; value copies share an
atomic use marker. Each record address is consumed once within that lease, so
library retries cannot repeat a stale address inside the same step. Other
addresses in the signed group can still provide TCP/QUIC fallback.

Leases own copied bounded address sets, parent cancellation and record expiry.
Authorization is checked after peer cleanup ownership and after budget waiting;
the app's current delivery policy is rechecked at both boundaries, so an old
introduction cannot bypass a newly blocked setting before its scope stops.
Record expiry bounds the backend context. Missing, cancelled, revoked, exhausted,
wrong-peer/address or expired authority fails before I/O. The context reaching
the backend carries the source and, for records, full event/public-key evidence.
The lease map is bounded by the original sixteen request slots and eight
addresses per peer. Revocation removes only its own lease.

TCP and QUIC retain ADR-044's shared per-peer backend reservation through cleanup.
Candidate filtering cannot spend actual dial credits; the original eight-per-
second limit and all connection/stream/request/peer/address caps are unchanged.
Opening a message stream uses libp2p's no-dial context, so a dropped connection
cannot cause an untagged peerstore reconnect. Its unavailable result retains the
underlying error cause and leaves the encrypted event queued for owned retries.

## Durable Per-Peer Backoff

The existing owner-validated contact database gains an additive `dial_state`
table. Each encrypted canonical payload binds public key, last attempted record
ID, last/next attempt milliseconds and progression step, using the SDK's existing
NIP-44 self-encryption and `beacon/address-book/dial/v1:` marker. Public-key
indexes, table counts and file metadata remain visible. No cipher/key change.

ReserveDial requires the authentic current stored event and atomically commits
the next time before any network I/O. First failure schedules 30 seconds, then
2 minutes, 10 minutes and 1 hour, each with uniform bounded 20 percent jitter.
Progression stays at the last step. A future due time is returned without a
granted receipt; a superseded event cannot claim a step. A crash/cancellation
after commit conservatively spends that step. Refreshing/reaccepting an address
does not erase the peer's schedule, and reopening the database preserves it.

Only the current receipt can record a successful Beacon handshake and reset
progression. It keeps the already reserved due time, so success cannot buy an
immediate retry. Delayed results cannot reset a newer attempt. Startup verifies
all bounded encrypted retry rows, their canonical fields and record bindings;
corrupt, cross-bound, oversized and orphan state fails closed. Existing signed
record high-water marks, expired contacts and human trust are unchanged.

`links/policy` owns the fixed admission values shared by routing/transport and
Network's live limit snapshot. Jitter uses standard math/rand/v2 for public
scheduling, not a key, credential, cryptographic nonce or traffic disguise. The
specific gosec G404 suppression documents that non-secret use; no gate/rule is
disabled globally. Millisecond timing and the fixed defaults retain the specified
bounds. WAN destination/day/reach-change budgets are not implemented here.

## Scheduler and Live Facts

One owned worker reads at most 500 bounded records, skips self, malformed,
expired, off-link, DNS/relay and currently authenticated/pending peers, and
advances fairly after an attempt. It reserves at most one peer group per tick;
the transport independently enforces physical attempts and cleanup admission.
Ordinary dial failure keeps the committed schedule. Storage corruption fails
through Links supervision. No imported record can create a verified person.

The initial 10000-tick race proof passed but spent 263.472 seconds repeatedly
decrypting/verifying an unchanged book. A new failing idle-rescan test exposed
that waste. The worker now sleeps until a persisted due time, a bounded local
book-change hint, or a one-minute freshness scan, with fair follow-up work paced
at one second. A hint cannot bypass database backoff. The same 10000 ticks,
signature/provenance assertions and database reopen checks remain intact.

Network paths API/CLI and lazy Network details show current scope availability,
coherent connected-peer count, enforced LAN caps/retry schedule and aggregate
attempt sources/refusals. Snapshot reads do no network or book I/O and reveal no
contact names, addresses, public keys or human trust. Counters reset with a new
transport invocation and are explicitly unavailable while stopped. The initial
Home payload and existing resource limits remain unchanged. Both locale
catalogs have 1380 keys; Network-only copy/assets stay lazy.

## Verification and Open Work

The final whole isolated Linux gate passed at source tree
`ba1335f13d21d61b111dfdcffb72223b4efd368c`: format, lint zero issues, all race
packages (command 22.407s, app 5.624s, Events 48.203s, Links 93.065s, addressbook
6.813s, server 24.558s, dashboard 5.393s), version injection, three zero-CGO
targets, optional tray and shipped scan. Only STATE/ADR evidence changed after
that snapshot. All current handles reached terminal results; baseline/final
containers were inspected stopped at exit 0/no OOM and removed with their owned
internal network. Shared cache, logs, archives and browser artifacts remain.

Native component races passed, and final targeted signature/receipt/10000-tick/
encrypted/current-policy races passed (Links 14.900s, command 2.557s, i18n
1.108s; addressbook 2.512s). Native lint reported zero issues. The catalog
contract caught literal percent text as different printf verbs; spelling out
percent fixes the copy while retaining that assertion. Actual Network, SMS,
original-image QR and complete shell browser regressions passed with a race-built
application fixture; rebuilt Network passed after the final policy guard.
Both languages/themes, 320px, axe, live limits/counters, blocked/restarted LAN,
cautious mode and outage assertions remain. Screenshots were inspected. The final
generic unavailable copy also covers absent data without inferring a cause.

New tests cover the source boundary, receipt/address reuse,
cancellation/expiry while waiting without I/O credits, durable backoff/reopen/
address refresh, stale completion, corruption, hostile source bounds and LAN/DNS
refusal. Two real hosts exercise TCP and QUIC with discovery disabled. An actual
encrypted-events/contact/transport flow queues without a route, accepts a signed
contact, wakes delivery and requires recipient persistence before Delivered.
The same contact remains unverified. Existing backend ownership, eight-attempt
rate, cancellation and reach assertions retain their original meaning.

Scheduled six-hour/address-change publication, authenticated quota-limited peer
exchange, signed seed bundles, WAN provenance/budgets/backoff, lighthouses and
NAT/field proof remain open. No complete B4/I6/I7 or milestone is claimed. No PR,
Actions, push, tag, release, publication, dependency or installed-OS change.
