# ADR-064: Source-Bound Retained-Set Reconciliation

Date: 2026-11-26. Status: guarded SDK reconciliation and durable source progress
implemented; runtime integration, queue/traffic-pressure qualification, default
retention approval and full B2 acceptance remain open. Extends ADR-061/062/063.

## Exact Sets, Not A Timestamp Cursor

[NIP-77](https://github.com/nostr-protocol/nips/blob/master/77.md) exchanges a
timestamp/ID set using Negentropy, then transfers missing events through ordinary
REQ. This avoids silently skipping saturated timestamp seconds under NIP-01's
inclusive time bounds and 200-result initial pages. Randomized gift-wrap times
also prohibit a latest-seen-time-only resume cursor. Use the already pinned SDK's
Negentropy implementation, vector storage and NIP-77 envelopes. No cryptography,
protocol fingerprint implementation, endpoint discovery or SDK source is added.

InternetClientOptions.History selects the installation's existing Events service
as the receive/checkpoint owner; its public key must match the client before I/O.
That mode requests a recipient-bound kind-1059 live subscription with limit zero.
After its EOSE, one owned worker starts exact set recovery on the SAME admitted
WSS connection. The ordinary initial-query mode remains compatible and cannot
claim Reconciled. No unsupported-NIP fallback fabricates complete history.

One reconciliation owns one SDK session and one exact-ID fetch at a time. Keep
4 KiB binary/8 KiB hex SDK messages, 256 rounds and at most 10,000 distinct missing
IDs per invocation. Drain the SDK's existing bounded output channel concurrently
with each round; contain parser panics and abort/join the worker on cancellation.
Both receive consumers share the ORIGINAL eight-item queue allowance, rather than
creating another eight-packet backlog. Existing envelope, packet, publication,
pending-OK, callback, socket and byte limits remain unchanged.

The SDK filter is exactly kind 1059 plus this identity's p tag, with no time,
author or ID widening. Each missing packet uses its exact ID, kind and recipient,
limit one, a fresh bounded subscription ID and explicit close. Require the
correct subscription/ID, canonical SDK ID/signature, packet limit, full private
unwrap/binding checks and a committed receive before accepting its EOSE. Refusal,
missing payload, oversized/malformed protocol data, overlap or stalled operations
cannot claim a completed snapshot. Retired query replies cannot enter a new one.

Fetch and checkpoint each bounded SDK batch before requesting another round.
When a socket, byte allowance, queue or source interrupts recovery, the next Run
recomputes only the remaining set from durable committed packets. It never
advertises an unconsumed missing ID or persists a speculative timestamp cursor.

## Durable Source Ownership

New internet_sources and internet_seen tables are owned by the SAME encrypted
Events database and installation signer. A source gets a random grouping nonce,
not a new identity/key. Source URL, marker and nonce bind in a self-encrypted
record. Each self-encrypted checkpoint binds marker, source nonce, gift-wrap ID,
original message ID and wrapper timestamp. Only outer ID/source grouping indices
are plaintext; URLs and original-message associations remain encrypted. Grouping
indices still reveal which cached IDs share a source, not its URL.

Incoming messages, recipient receipts and terminal consumption controls write
their checkpoint in the SAME transaction as business state and canonical reply
work. Capacity failure rolls everything back. Duplicate messages do not become
another chat; duplicate controls preserve first evidence. A consumed terminal
still checkpoints idempotently when observed from a different source.

Checkpoints belong to exact signed source URLs. Global receipt suppression would
be wrong: a receipt consumed through one relay may still need its canonical
terminal replayed through another. Independent source inventories cause that
verified duplicate to rearm the cached reply while preserving original evidence.
No source URL supplies dial authority; the existing sealed route/dialer still
owns actual network admission, revocation and budget consumption.

Bound source history by the existing 256-target ceiling and TOTAL source/packet
checkpoints by 10,000, across all sources. Copies across sources spend that same
checkpoint ceiling. Keep encrypted record bounds and the original 128 MiB database
page limit. Sources persist as tombstones rather than silently evicting recovery
history. On open, validate owner proof, counts, ciphertext, marker/index bindings,
source existence and original-message existence. Source-only data cannot acquire
a fresh owner after proof deletion. Constructors still perform no I/O.

## Lifecycle And Meaning

Public Reconcile admits one owner; overlap returns Busy. Run cancels and joins
the history worker, active query, SDK round and publishers before returning.
Source revocation stops history without stopping Events. Initial recovery runs
after live subscription establishment; subsequent allowed keepalive ticks trigger
coalesced recovery. The existing idle/battery predicate suppresses those background
ticks. Actual OS predicate ownership and four-source runtime installation remain
separate work. Reads retain ADR-063's bounded started-body completion.

Reconciled means the latest declared retained set in this Run was successfully
consumed. It is NOT proof of relay honesty, retention duration, future delivery,
public default-list approval or a qualified mailbox. Large recovery can still
hit unchanged queue/traffic/operation limits; durable progress permits retry but
complete pressure/fairness qualification and runtime retry ownership remain open.
The application's Internet supported/running flags stay false.

## Verification

Missing checkpoint/SDK-round APIs failed first. Native races cover encrypted,
private, source-separated snapshots, canonical replay, restart, source capacity
rollback, owner refusal and corrupted source indices. SDK round tests reconcile
201 IDs at an identical timestamp with zero or 200 initially known IDs, draining
more than the SDK output-channel capacity without lost IDs. Malformed/cancelled
rounds fail closed. Envelope fuzzing passed 18,149 cases in ten seconds/two workers.

A real guarded TLS/WSS fixture holds 201 SDK-encrypted packets at one timestamp.
The missing packet is the greatest lexical ID, deliberately outside a compliant
200-result initial page. Recovery fetches only that packet; another sync fetches
none. Other real fixtures refuse unsupported NIP-77, missing payload after a
declared ID, oversized SDK data, stalled-source revocation and overlapping owners.

Two real Events stores run their actual queue/retry/receive workers while the
fixture drops EVERY live notification and deduplicates publication. History alone
recovers original, recipient receipt and terminal proof; forwarding OK never
claims delivery and the exact return retires only after the signed terminal.
A separate interrupted transfer checkpoints one packet, disconnects at the next,
restarts the Events store and fetches only the uncommitted remainder. Connection
fixture admission state is independently approved; this does not replace the
durable WAN retry/restart proof already recorded in ADR-058/059.

The final complete isolated Linux gate passed at source tree
0d7367b11d28ddbc30b48d78141759e5522fe244: format, zero lint issues, default race
packages (command 35.139s, Events 83.463s, i18n 4.694s, Links 100.978s, transport
168.722s, server 34.451s, dashboard 4.108s; unchanged packages cached), version
injection, Windows/Linux/macOS zero-CGO builds, tray and shipped scan. Only
STATE/ADR evidence changed afterward. Both owned baseline/final fixtures exited
0 without OOM and were removed with their internal network; retained artifacts
use beacon-reconcile65-*. No unchanged suite retry or weaker assertion/deadline/
scheduling/resource cap obtained green.

No public relay traffic, runtime capability, retention promise, catalog/UI change
or publication is included. Module files, graph and maintained SDK sources are
unchanged; there are still 19 direct graph entries including main. Existing
default race scheduling, assertions, deadlines and fixture CPU/memory limits
remain intact.
