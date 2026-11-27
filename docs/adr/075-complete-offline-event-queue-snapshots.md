# ADR-075: Complete Offline Event Queue Snapshots

Date: 2026-11-27. Status: implemented and verified.

## Decision

B7's application export must carry every queued original and pending return.
`WrappedEvents` intentionally supplies only the newest 200 gift wraps. It can
omit 56 entries from the existing 256-message outgoing queue, includes received
history, and does not supply the separate durable receipt/control queues. The
public forwarding query remains bounded to 200; it is not the offline export.

Add `events.Service.OfflineEvents(ctx) ([][]byte, error)`. The existing Events
owner acquires its current invocation/request slot and reads one SQL transaction:

- All outgoing originals whose stored status is queued, irrespective of their
  live retry schedule.
- Every pending recipient receipt, irrespective of its next live attempt time.
- Every pending terminal consumption proof, likewise including deferred work.

Each family retains its original 256-pending-item ceiling. Reads request one
extra row and check actual pending counts, refusing persisted overflow rather
than silently returning a prefix. Original packets retain the 32 KiB bound;
control packets retain the 4 KiB bound. Returned bytes are therefore at most
10 MiB before deduplication, with at most 768 distinct packets. No queue,
archive, network, connection, operation deadline or database ceiling increases.

Selected originals authenticate their local canonical record, queued status,
installation authorship, recipient, outer event ID/signature and payload size.
Return rows authenticate their encrypted records, pending/next indexes and signed
recipient-addressed packets. They also bind to their canonical message and, for
terminal proofs, its authenticated device-receipt evidence. Startup and this
snapshot share the existing binding checks without changing startup semantics.
These checks do not promise detection of every hostile edit to unselected SQL
indexes after startup, or decryption of outgoing recipient-only ciphertext.

One transaction supplies a consistent point across all three families. The
method changes no status, return generation, retry timing or acknowledgement.
Delivered/failed originals, received chat history and completed returns are
excluded. Distinct outer event IDs are sorted for stable output, and returned
bytes belong to the caller. Any error discards the entire snapshot.

Cancellation remains bound to the acquired Events invocation. No background
worker, database handle or request lease survives the call. Service shutdown
cancels admitted work and joins it through the existing request owner. The
constructor still does no I/O, and the application retains four equal services.

## Evidence

The fresh full isolated baseline passed at local main 5106d60. Tests first
failed to compile because OfflineEvents did not exist. The initial native race
run passed in 203.307s, including a 201.79s real maximum-queue test. It generated
distinct SDK messages, delivered originals and consumed recipient receipts to
fill all three real queues simultaneously. The public query still returned 200
while the offline snapshot returned all 768 pending packets. Deferred returns,
stable ciphertext/order, private bodies, caller mutation isolation, unchanged
encrypted queue state, actual terminal-consumption retirement and restart were
checked. No fake copied message/control records fill the positive fixture.

The final native boundary tests passed in 2.179s. Both return queues reject bad
encrypted records and otherwise authentic packets whose canonical messages no
longer bind the return recipient. Corrupt original syntax, an invalid signature
and a correctly signed wrong-recipient envelope all discard a valid earlier
prefix. Pre-cancelled and admitted-but-SQL-blocked operations release ownership;
unstarted and retired invocations cannot export. Native Events lint reported
zero issues. The maximum fixture additionally injects a genuine 257th original
past normal Send admission to test persisted overflow in the final whole gate.

The final full isolated gate passed at source tree
46b99614e4ac12e75b4e501d1a48da44641aac9a: format, zero lint issues, the default
race suite (command 23.186s, Events 421.638s, Links 84.461s, transport 521.854s,
server 14.156s, dashboard 1.859s), version injection, Windows/Linux/macOS
zero-CGO builds, optional tray and shipped-file scan. The final suite includes
the expanded persisted-overflow and adversarial boundary tests.

Whole gates ran sequentially. The checked module-cache capsule from iteration
75 was preloaded without enabling external networking or mounting host source.
Original four-CPU/six-GiB resources, default package concurrency and original
package/operation deadlines remain. The native whole-suite blocker stays open.

Baseline and final containers were inspected stopped at exit 0 without OOM,
then removed with their empty internal network. Every owned handle terminated.
Logs, archives, module/toolchain and shared build caches remain under the
beacon-bundle76-* artifact names. Only STATE/ADR evidence differs from the
validated source snapshot. This is native Windows and isolated Linux evidence;
no new physical USB or macOS runtime qualification is claimed.

## Remaining Application Work

This method is the Events-owned input to an offline bundle, not the complete
USB workflow. Signed peer-record/contact exchange and local-preference-preserving
merge, recipient consumption with truthful bundle arrival evidence, application
replay/idempotency, and a local operator API/CLI keeping passphrases off argv
remain required. Cache AlreadyImported must not skip unapplied owner work.
Writing/exporting a file cannot retire a queue or establish device delivery.
Saved-copy serving, installer shelves, drill and physical acceptance also remain.

No new dependency, schema, SDK cryptography, service, transport or default source
is introduced. No milestone flag, PR, Actions, push, tag, release, publication
or remote configuration change is part of this iteration.
