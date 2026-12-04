# ADR-162: Qualify Real Public Offline Recovery and Keep Its Source Proof Current

Date: 2026-12-04. Status: research recovery mode and immediate status invalidation
implemented; two public encrypted-store recoveries recorded. Default proposal
drafted; longer retention, owner approval and installed signed defaults remain
open. Scope: U1/B2/S7, focused smokes only.

## Result

Bitcoiner.social and Ditto each accepted a disposable probe-owned private event.
The real product InternetClient subsequently discovered the unknown event ID,
fetched and authenticated/decrypted it, and committed the expected message into
a fresh encrypted Events database. Both completed retained-set reconciliation.
The latest conservative age at revisit start is 314 seconds after publication OK
for each. NOS and Primal's earlier events remained independently retrievable at
1,187 seconds; their complete-history capability remains explicitly unavailable.

The [draft proposal](../s7-relay-proposal.md) names Bitcoiner, Ditto and NOS as
three concrete candidates. Two have actual product complete-history evidence;
NOS has separately observed live/readback support. Guaranteed retention, day-scale
observation and operator independence remain unproved. No public message is
addressed to another person: both identities and random test content belong to
the probe. No product default endpoint was installed or changed.

## Fresh encrypted-store recovery owner

`scripts/relayretention -mode recover -state EXISTING_RESEARCH_DIRECTORY` uses the
existing protected recipient identity, signed research approvals and durable retry
ledger. It cannot accept a new candidate document, approve a route, regenerate
an event or publish an EVENT. A new encrypted database is created for each
candidate observation; prior observations and the publish packet never seed it.
The real Events service has no delivery backend or Internet manager, so generated
receipts stay local. Its directly owned InternetClient receives the existing
guarded transport, with automatic keepalive disabled for this research run.

Success requires both a complete retained-set exchange and verification that the
exact expected gift-wrap ID is in that endpoint's committed source inventory.
The stored rumor ID, sender, recipient and decrypted body hash must also match.
An empty database, a message from another source, a matching outer event without
the expected committed message, or a different body cannot qualify. This is an
actual unknown-ID product recovery, beyond ADR-161's known-ID research queries.
It proves the scoped public store/client path, not a dashboard, recipient device
receipt, full topology matrix or future relay availability.

The owner cancels and joins its reader, source socket and store before returning.
Fresh observation databases remain local for inspection and contain no installed
app state. Only public IDs, hashes, observations and counters are committed.
New optional report fields distinguish exact recheck from encrypted-store recovery
and record whether shared traffic admission waited. Older reports remain readable.

## The initial 15-second cutoff was a research admission error

Bitcoiner's first recovery succeeded; the next Ditto recovery hit the research
15-second cutoff. An independent exact query still retrieved Ditto's event.
Review then showed that each product exact fetch conservatively reserves its
maximum reply plus TLS/WebSocket overhead before I/O. After earlier candidate
traffic, that reservation can exceed the remaining shared ordinary window.
Waiting for the next window is correct product behavior, not a missing event or
proof of relay incompatibility.

Recovery mode now has a bounded 90-second candidate lifetime to cover one ordinary
window admission wait. Product attempt/response deadlines, the 59,000-byte ordinary
window, source epochs, retry plans and connection limits are unchanged. Publish
and exact-recheck modes retain their 15-second bound. No budget is reset between
candidates and no active-transfer allowance is granted to recovery. The corrected
run recorded `waited_for_shared_traffic: true` on Ditto, which then completed the
expected encrypted-store recovery after about 59.6 seconds. The original cutoff
failure remains in the observation history.

The final recovery report's `PayloadBytes: 12677` is a **current-window** snapshot,
not the entire run's cumulative bytes: this run crossed the conservative window.
After joining, connections, pending bytes, waiting exchanges and active owners
were zero. The later NOS/Primal exact-recheck run used 25,220 guarded socket bytes
within its short observation. None of these counters is a whole-wire measurement.

## Completed-history status must observe the original approval epoch

A focused actual-TLS smoke found that disabling an already-reconciled signed
source could briefly leave `Reconciled()` true. The source owner had already
cancelled its epoch, but asynchronous AfterFunc propagation to the transport
lease had not necessarily run. Checking the lease context alone was insufficient
for an immediate current-source status statement.

`InternetSeedRoute.ApprovalCurrent` now inspects its original sealed approval epoch
and expiry without I/O. It grants no signature verification, dial permission or
destination authority. `Client.IsCurrent` combines this check with its existing
validated-upgrade, closing, policy and lease checks. `Reconciled()` requires that
current transport before exposing the completed snapshot. Existing authorization,
native socket guards and joined asynchronous cancellation still own actual I/O;
this change does not claim a new global synchronous write barrier.

## Focused verification and public evidence

The selected research input/state and real encrypted-message/source-inventory
smokes passed in 0.113s. They verify an empty store, wrong source, wrong body and
refusal to approve new candidates in recovery. The actual guarded TLS group checks
disconnect/store restart, stalled-query revocation/owner exclusivity, and immediate
invalidation of an already-completed snapshot after signed-source disable. It
passed in 0.474s. No full gate, broad matrix or unchanged timing retry was run.
The existing guarded-resource download/reviewed-redirect smoke also passed
(0.096s), covering normal HTTPS use of the shared current-source transport check.

The public evidence is preserved in:

- [Bounded empty-set candidate observations](../measurements/s7-history-readers-2026-12-04.json).
- [Bitcoiner/Ditto publication acknowledgements](../measurements/s7-compatible-publish-2026-12-04.json).
- [Complete recovery history, including the original cutoff and actual budget wait](../measurements/s7-compatible-recovery-2026-12-04.json).
- [Later original-event NOS/Primal observations and Damus failures](../measurements/s7-retention-later-2026-12-04.json).

The empty-set probe also recorded failures on Nostr.net, Snort and Noswhere;
advertised support or a sent subscription is not treated as complete recovery.
No additional account was bought and no failed candidate was silently qualified.

Continue longer observations using the same events. Obtain handover §13 approval
of the concrete proposal before actual SDK-signed editable default shipment.
Recovery on a history-disabled source still has the ADR-153 limitation; selecting
compatible retained sources supplies the full-recovery path without substituting
a truncated NIP-01 page for a set proof. All broader native/field and release
requirements remain in the authoritative handover audit. Local main only, no PR;
pushes, product signing/releases and remote configuration remain held.
