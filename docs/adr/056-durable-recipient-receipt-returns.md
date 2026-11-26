# ADR-056: Durable Recipient Receipt Returns

Date: 2026-11-26. Status: implemented in Events and exercised through the actual
Beacon Links adapter. Production Internet endpoint/client and mailbox work remain
open; this does not promote Internet capability or complete B2.

## Problem and Ownership

ADR-055 authenticated a returned receipt but initially left returning it to a
caller after message commit. A stop between those actions could strand the
sender's delivery state. Repeated publication of the original is insufficient
when an upstream service suppresses duplicate callbacks.

Persist the canonical return packet in the same SQLite transaction as its
incoming message and gift-wrap index. Return bytes only after all three commit.
If receipt admission, encryption or storage fails, roll back the whole new
arrival. Duplicates retain one conversation event, reuse exactly the same signed
packet per original/arrival lane, and requeue that packet. Existing direct
Receive commit acknowledgements and unknown-provenance ReceiveWrapped imports
do not create new return work. Control receipts are still consumed without chat
rows, envelope inventory entries or receipt-of-receipt events.

The existing Events Run loop owns returns. Each iteration considers one user
message followed by one due receipt, so neither queue monopolizes the worker.
Use the existing delivery-path snapshot and current policy filtering; actual
transports retain their independent source, policy and I/O budget admission.
No new dial, endpoint, key, listener, dependency or fifth service is introduced.

## Encrypted Bounded Store

One receipt_outbox row per original ID holds a versioned SDK NIP-44 self-encrypted
record: the original ID, original sender, and up to four sorted unique return
lanes. Each lane retains its canonical SDK packet, positive generation, pending
flag and next due time. Lane metadata and packets are encrypted. Only the already
indexed original message ID, pending count and earliest due time are plaintext
queue indices. Verify those indices against decrypted state when loading it.

Original messages remain capped at 10,000, and receipt rows at that same ceiling.
There are at most four packet references per original and at most 256 pending
returns across the installation, independently of the existing 256 user-message
queue. Full return admission backpressures the forwarded arrival with ErrBusy;
it never acknowledges an arrival whose receipt cannot be retained. A duplicate
of an already pending lane does not allocate another pending slot. Reactivating
a completed lane requires capacity. Completed packets stay available for replay
within the original-message/row limits, without retaining an unbounded journal.

Canonical receipt packets have a separate 4 KiB ceiling. Four maximum packets
plus metadata, including base64 encoding and SDK self-encryption padding, fit
the unchanged 64 KiB encrypted-record limit. Keep the original message, payload,
database page (128 MiB), query, request-slot and transport bounds. These are
ceilings, not a promise that every simultaneous worst-case record fits the page
budget; a storage failure atomically rejects the arrival.

On open, authenticate every bounded outbox record and outer signature/recipient,
check exact message ownership/binding, pending/due indices, lane order, counters
and total limits. Reject orphan rows, bad ciphertext, altered indices and another
identity. An absent owner proof cannot bless an existing message, envelope or
receipt store. Preserve reserved due times through cancellation and restart.

## Leases, Retry and Completion

PendingReceipts returns at most 200 independent private packet copies. It is an
internal Go service API, not a new HTTP endpoint. Its opaque completion lease
binds the original ID, arrival lane, generation and exact Run invocation. Mutable
display fields cannot change the leased lane. Every original replay increments
that lane's generation; refuse saturation instead of wrapping. Prior generations
and prior invocations cannot retire newly queued work. Duplicate completion is
idempotent. AcknowledgeReceipt requires the original sender to have consumed the
control; possession of a pending packet or forwarding acceptance is insufficient.

Reserve the next due time before callback I/O. A return attempt offers all
currently allowed lanes together under the existing shared two-second deadline,
with independent payload copies, panic containment and joined cancellation. The
message dispatcher shares that exact helper without changing its first-arrival
or per-path evidence semantics. No database transaction/connection is held over
a network wait. Keep the existing four-second logical no-path/retry scheduling;
physical destination/retry/traffic budgets remain transport-owned.

Only a successful Acknowledged result retires a pending return. Accepted alone,
failure, no path, panic or cancellation leaves it durable. Retiring a receipt is
bookkeeping and does not invent another user-message offer or acknowledgement.
The original sender's verified receipt records the original arrival lane, even
when the receipt comes back through a different family.

The real Beacon adapter can acknowledge original-sender receipt consumption.
A future Internet client must provide a qualified completion/replay protocol;
ordinary public publication acceptance cannot clear this queue. Pending work is
bounded and can backpressure while no qualified completion path exists. S7,
signed editable Internet lists, retention and client reconnect/reconciliation
remain required before Internet capability is advertised. No named mailbox,
retention, read or reach evidence is inferred from this mechanism.

## Verification

New regressions failed first on absent outbox APIs. Core tests cover atomic
message/receipt rollback, restart return without any original replay, canonical
requeue, duplicate/stale/mutated-lane/prior-invocation completion, independent
snapshot bytes, full-queue backpressure and bounded snapshots, ownership/index/
ciphertext/orphan rejection, original encrypted-record size, acceptance remaining
pending, policy filtering including mailbox-only, and joined cancellation with
the retry reservation retained. Bulk encrypted capacity fixtures avoid redundant
SDK signatures; cryptographic and restart tests use actual prepared packets.

The two-application API test retains all original LAN/offline recovery checks.
It now discards the immediate result of a controlled forwarded replay at Bob;
Bob's durable worker returns the receipt through the actual secure Links path,
Alice's private API preserves the earlier LAN confirmation, and Bob's queue
retires only after consumption. Controlled forward input does not prove a real
Internet client. Native/browser/whole-gate terminal evidence is recorded in STATE.

Final affected native races passed: Events 36.889s, command 24.188s; full native
lint reported zero issues. Rebuilt real-delivery browser passed private
API/CLI/UI evidence, recipient deduplication, focus/disclosures/drafts, lazy
catalog, both languages/themes, 320px and axe AA. No interface asset or catalog
changed. The initial new fixture incorrectly JSON-encoded already raw exported
bytes; correcting it retained the actual packet and all assertions. One unused
test setup reported by lint was removed.

The complete isolated Linux gate exited 0 at staged source tree
`f850b3c54c71718bf4b95f91bb2f5219b25ff4d8`: formatting, zero lint issues, all
race packages (command 20.193s, Events 37.446s, i18n 3.454s, Links 87.701s,
Sites/server 16.011s, dashboard 2.875s; normal unchanged-package cache use),
version injection, Windows/Linux/macOS zero-CGO builds, optional tray and shipped
scan. Only STATE/this evidence changed afterward. All handles reached terminal
results; exact owned baseline/final fixtures exited 0 without OOM and were
removed with their internal network. Retain cache/log/archive/binary/browser
artifacts. No unchanged whole-suite retry or weakened gate obtained green.

The native whole-suite timing blocker and later milestone proofs remain open.
No PR, Actions, push, tag, release, publication or remote configuration change.
