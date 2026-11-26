# ADR-065: Recovery Under Receipt Queue Pressure

Date: 2026-11-26. Status: durable deferred discovery, control-first recovery and
bounded startup verification implemented. Extends ADR-064; sustained traffic/
field qualification and application Internet runtime installation remain open.

## The Admission Cycle

A full ordinary receipt queue used to make ReceiveInternet return Busy and end
the source connection. Recovery could repeatedly encounter another new original
before reaching the authenticated terminal proof that frees a receipt slot.
Closing at that point prevents progress even though the needed proof is retained.
Increasing the 256-offer ceiling or treating relay OK as consumption is wrong.

After the complete receive boundary verifies author/recipient/original bindings,
a business transaction may still roll back on explicit queue pressure. For that
case only, retain encrypted source/packet/message/timestamp/class discovery in
the existing checkpoint table. This is a second, metadata-only transaction after
rollback. It retains no plaintext or packet body, chat, Delivered evidence or
promised reply. Failure to store metadata still fails closed normally. Invalid
controls, rejected signatures, unknown originals and pre-verification Busy cannot
enter discovery through this path.

Optional deferred/retry/class fields preserve version-one consumed records.
Deferred means an authenticated packet is known but not yet consumed through
this source. Retry marks later admission work for an already-consumed packet;
it never erases the earlier consumption fact. Public InternetInventory continues
to expose consumed packets only, including those awaiting repeat reply work.
The private recovery inventory also includes verified discoveries. Reject
incompatible flags, invalid classes and index/marker bindings. Missing message
rows are allowed only for unconsumed normal messages; controls and consumed
records still require their original message. Owner proof and original storage
bounds remain mandatory.

## Bounded Recovery

The SDK reconciles the private known catalog, including deferred IDs. Catalog
agreement is not completed consumption. Reconciled remains false while any
deferred/retry work remains. Ordinary EOSE or a matching fingerprint cannot
promote discovery into delivery evidence. Actual receive/reply state and the
consumed checkpoint still commit together when admission succeeds.

Fetch unknown packets first so later controls can be found. A deferral drains its
exact response through EOSE and closes the subscription, then continues catalog
discovery. Retry pending work in terminal, receipt, message order, with canonical
ID order inside each class. Read current queue admission before retrying; skip
blocked classes without repeatedly downloading their bodies. Refresh admission
after successful work. Terminal proofs can free ordinary return capacity even
when the data queue is full.

Deferral is a private Busy-compatible result, handled as nonfatal only by the
source-checkpointed History client. Legacy ReceiveVia/callback behavior remains
unchanged. One owner/gate and one coalesced wake continue to bound work. Live
success can wake deferred recovery, and a live-deferral generation prevents an
older snapshot from clearing newer work. Source cancellation still joins readers,
SDK rounds, history and publishers.

Keep 10,000 TOTAL catalog/checkpoint rows, 256 source records, 256 pending offers
per existing queue, one exact fetch at a time, the original eight-item shared
receive allowance, SDK round/message bounds, 32-total/four-Internet sockets,
59,000 socket payload bytes/61 seconds and the 128 MiB database page ceiling.
Discovery is metadata, not an added unbounded payload queue. A permanently full
catalog/database still requires space; it cannot fabricate completion. Deferred
body retrieval depends on the admitted source retaining it, so S7 remains required.

## Readiness Under Populated Stores

The new 256-slot restart regression exposed sequential signature verification
exceeding its existing five-second readiness assertion. Preserve that assertion
and every signature check. Startup now pipelines signatures through four joined
workers and four queued events. The caller retains all identity, ciphertext,
row, count, recipient and message-binding validation in its transaction. Normal
receive paths keep synchronous verification. No public option can select the
startup hook or bypass verification.

Commit/readiness awaits every result. Invalid signatures roll back tentative
index backfill; cancellation cannot admit work and joins the worker pool. Parser
panics fail closed. Constructors perform no I/O. The test helper registers owned
cleanup before readiness waiting, so a failing startup assertion cannot strand
its database handle. Package scheduling, CPU/memory fixture limits and readiness
or protocol deadlines are unchanged.

## Verification

Missing discovery APIs failed first. The first populated-store restart failed its
five-second readiness assertion; the first real full-queue WSS test disconnected
on Busy before catalog recovery. After the implementation, the full-queue/restart
native cases passed with the unchanged assertion. A new cancellation regression
also caught a ready-channel/cancel selection race; an explicit cancellation check
now prevents that admission. Startup invalid-signature backfill is refused before
commit. No unchanged failing-suite rerun obtained green.

The real guarded WSS test fills all 256 ordinary receipt slots. A new live message
is discovered without consumption; an unchanged full queue does not refetch its
body or claim Reconciled. A later retained terminal is fetched first, frees one
slot, and the postponed message then commits. Native WSS proof passed in 35.234s.
The encrypted-store test restarts the full store, preserves discovery without
chat/consumed-set advancement and admits the message only after the exact signed
terminal. Retry-work tests preserve an earlier consumed checkpoint and one chat.
Focused startup/inventory/retry checks passed in 4.573s; scoped lint reports zero
issues. The final whole-source gate carries all final-source regressions.

The final complete isolated Linux gate passed at source tree
e81fd20138bff454dca1dc2808cbb6a4a19ea5ca: format, zero lint issues, default race
packages (command 25.934s, Events 119.050s, i18n 3.636s, Links 95.159s, transport
165.725s, server 25.982s, dashboard 3.257s; unchanged packages cached), version
injection, Windows/Linux/macOS zero-CGO builds, tray and shipped scan. Only
STATE/ADR evidence changed afterward. No unchanged failing-suite retry, weaker
assertion/deadline, gate scheduling or fixture CPU/memory change obtained green.
Both exact owned baseline/final fixtures exited 0 without OOM and were removed
with their internal network; retained artifacts use beacon-pressure66-*.

Internet capability, retention/default approval, sustained traffic/retry and
admission-wake qualification, runtime source ownership, OS idle/battery monitoring,
macOS native proof and full B2/I6/I7 remain open. No dependency, maintained SDK
source, crypto construction, UI/catalog, endpoint/default, fifth service or
publication change is included. There are still 19 direct graph entries including
main; native whole-suite timing acceptance remains separate.
