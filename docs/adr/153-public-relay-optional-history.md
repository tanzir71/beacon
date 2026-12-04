# ADR-153: Preserve Private Delivery When Public Relay History Is Disabled

Date: 2026-12-04. Status: implemented with focused smokes and read-only public
observations. S7 publish acceptance, retention and default approval remain open.
Scope: B2, I8/I10/I11 and S7; no new default endpoint or network permission.

Follow-up: ADR-161 records subsequent disposable public EVENT acceptance and
bounded independent exact readback. Longer retention, unknown older-event
recovery, three-to-five qualified defaults and approval remain open.

## Observed failure and resulting behavior

A fresh-key private-reader probe against NOS received EOSE, followed by the
explicit NOTICE `ERROR: bad msg: negentropy disabled`. Beacon then retired the
connection when its optional NIP-77 history operation timed out. This discarded
an otherwise usable filtered live subscription. NIP-77 is an optional protocol;
its explicit unavailability must not fabricate a complete snapshot or prevent
independent live private delivery.

The client now recognizes only explicit disabled-negentropy reasons. A matching
NOTICE must arrive during an active history invocation; a NEG-ERR must match
the active query. The history invocation returns a distinct unsupported result
and leaves the current admitted connection alive. Generic blocked queries,
authentication failures, invalid replies and incomplete sets retain their
existing failure behavior. Shared incoming queue bounds, source leases, byte
limits, recipient filters, authentication and event signatures still apply.

`Reconciled()` remains false. `RetainedSetUnavailable()` reports this explicit
capability refusal only while the same source invocation remains current.
Subsequent recovery changes can retry already-known deferred IDs using the
existing exact, recipient-bound queries. The client does not substitute a
truncated NIP-01 page for a complete retained set. Its existing live-only
subscription cannot establish recovery of unknown older messages on such a
relay. Offline recovery qualification therefore remains unfinished.

## Read-only development probe and recorded evidence

`scripts/relayreview` accepts an explicit bounded JSON candidate document and
has no built-in destinations. It creates a fresh private identity, encrypted
stores and reviewed runtime seed for each candidate. The installation's state
and defaults are untouched. The real signed-source DNS/TLS transport and shared
traffic/connection budgets own all public reader I/O. At most four candidates
run concurrently; the complete set is bounded to five.

The message store has no delivery backend. Only the direct private-reader client
receives a transport, preventing automatic receipt publication. The probe calls
neither Send nor Publish; NIP-42 authentication may sign an AUTH response. Each
15-second observation cancels and joins its reader and store before closing the
address book and releasing its state lock. Private state stays in a reported
local temporary directory for inspection; committed observations omit that
directory and all private keys.

The December 4 local-date observations are recorded in
[`s7-nip11-2026-12-04.json`](../measurements/s7-nip11-2026-12-04.json) and
[`s7-readers-2026-12-04.json`](../measurements/s7-readers-2026-12-04.json).
NOS, Primal and Damus all established a private subscription and explicitly
disabled retained-set reconciliation. None qualified a complete snapshot. Their
readers joined in 1.3–1.6 seconds; the real connection counters and pending byte
reservations returned to zero. NIP-11 metadata did not advertise a retention
duration. A separate 0xchat metadata request failed local DNS resolution; no
working-reader result is claimed for that candidate. Metadata SHA-256 values
describe the bounded original response bytes, not the summarized JSON record.

These observations prove neither new-key EVENT acceptance nor persistent
storage, retention duration, availability guarantees or default suitability.
The candidate file is research input, not an installed signed seed list.

## Focused verification

The actual local TLS relay fixture returns the observed disabled NOTICE to two
SDK identities. Both retain private subscriptions with reconciliation false;
one publishes a real NIP-17 gift wrap, and the other commits the expected body
in its encrypted store. Relay acceptance remains distinct from recipient
acknowledgement. Existing unsupported/malformed/incomplete history assertions
remain intact. The selected group also checks exact refusal classification and
bounded explicit probe input. It passed in 0.090s / 0.622s / 0.061s for events,
internet and the probe. A separate existing supported-history disconnect/store
restart smoke passed in 0.187s after review of the new unsupported branch.

No broad gate, race/fuzz/stress loop, platform matrix or unchanged timing retry
was run. No product default, endpoint grant, runtime dependency or larger limit
was added. All commits remain local on main; publication holds remain active.

## Remaining S7 decision

Before proposing three to five defaults, demonstrate fresh-key gift-wrap
acceptance, readback from another fresh connection and measured retention using
disposable test messages and recorded revisit times. Document actual offline
recovery limitations and operators' stated retention terms separately. Obtain
the handover §13 default-list approval before shipping any signed editable list.
The present three successful live readers are an investigation shortlist only.

Primary protocol references: [NIP-77](https://github.com/nostr-protocol/nips/blob/master/77.md),
[NIP-11](https://github.com/nostr-protocol/nips/blob/master/11.md),
[NIP-17](https://github.com/nostr-protocol/nips/blob/master/17.md) and
[NIP-59](https://github.com/nostr-protocol/nips/blob/master/59.md).
