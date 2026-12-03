# ADR-108: Phone Delivery Through Owned Internet Sources

Date: 2026-12-03. Status: implemented with focused smoke evidence. Broader
Internet/phone qualification, peer sites and the remaining handover remain open.

## Shared connection and subscription ownership

A held phone uses the host's existing Events-owned approved WSS clients, source
approvals, policy, traffic allowance and retry ledger. Its virtual codec shares
the actual Internet delivery manager; it never starts another client, scheduler,
database or network host. The four-source/socket ceiling stays unchanged.

Each source has one bounded gift-wrap subscription/filter covering the desktop
and at most 32 authenticated held phone keys. Public keys come from the encrypted
held-key records, never a browser-selected acting identity. A phone joining an
already connected invocation closes a local membership generation. The existing
history worker refreshes that same subscription, with byte funding under its own
lifetime and no SQL lease across I/O. It clears the old reconciliation fact and
uses a coalesced EOSE trigger for the updated retained-set query. No per-phone
connection, subscription backlog or additional recovery worker is introduced.

The sole source reader accepts only an exact single recipient in this owned set.
It retains the original message/frame/queue bounds and verifies the SDK outer
signature. History still uses NIP-77 and exact-ID gift-wrap fetches, with the
same source ownership, bounded query rounds and recipient set. Source revocation,
policy changes and shutdown cancel and join all existing I/O owners as before.

## Atomic phone consumption and durable source facts

The actual held key unwraps each phone packet. SDK-authenticated authorship and
recipient binding select its own message/control transaction. Phone data and
the exact source checkpoint commit together. Busy admission retains only the
existing bounded encrypted discovery metadata; it cannot create chat, delivery
evidence or a consumed-set checkpoint. Shared message/control/source ceilings,
capacity wakeups and terminal/receipt/original recovery priority still apply.

Phone checkpoints add an encrypted `owner` binding to the existing source
journal. Empty owner preserves legacy desktop records. Startup authenticates
held phone entries first, then requires each consumed journal entry to match
the authenticated `(owner,message ID)` anchor. Deferred originals must still
name a held owner. A replay cannot change that owner, message ID or timestamp.
Keys, names, sessions and journal metadata remain outside the public protocol.

Phone receipt/terminal retries use the same authenticated parent-source hints
and fallback manager as desktop retries. A hint is not source approval and
cannot introduce an endpoint. Private fallback/pacing metadata remains bounded
across the existing shared queues and source windows.

## Delivery evidence and terminal completion

An Internet relay's matching OK means forwarding acceptance. It cannot set
Delivered, In mailbox, a device receipt or a retention expiry. A phone original
stays queued until its own recipient-signed receipt commits, with the actual
arrival lane recorded in that receipt.

Terminal controls produce no further ACK loop. Only the guarded WSS manager can
set a private matching-OK fact, carried through the combined Internet lane. A
phone terminal may retire on that fact, an authenticated recipient ACK or an
exact verified mailbox retention proof. An external delivery callback's bare
Accepted flag cannot impersonate that WSS fact. Ordinary receipt returns remain
pending until authenticated terminal consumption.

## Focused evidence and remaining scope

The core smoke covers phone-owned consumption, exact per-source progress,
unknown-recipient refusal, desktop inbox isolation, restart/replay deduplication
and refusal to borrow a new invocation from a retired owner. One actual TLS/WSS
fixture covers joining after connection, Queued after public OK while the
recipient is offline, retained-set fetch after store restart, phone-to-phone
original/receipt/terminal retirement, one connection per host and joined socket
cleanup. Reopening both completed stores preserves all source-bound original/
control facts without rearming work. Existing desktop source/return/runtime and
phone mailbox smoke checks provide focused regression evidence.

No full gate, broad race/fuzz/load matrix, field test, source-list approval,
dependency change or publication is claimed. This checkpoint does not complete
the full B3/B5/B7 ladder or release acceptance. Continue peer sites and the rest
of the handover under the owner's minimal-smoke and local-main-commit policy.
