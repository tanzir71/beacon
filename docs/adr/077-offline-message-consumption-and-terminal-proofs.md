# ADR-077: Offline Message Consumption and Terminal Proofs

Date: 2026-11-27. Status: implemented; isolated core gate verified.

## Events Ownership and Delivery Evidence

B7 needs queued messages to reach an isolated recipient, with duplicate imports
changing nothing. Events now exposes ImportOffline, ExportOfflineProofs and
ApplyOfflineProofs. These use the current invocation, existing 32-request bound,
one cancellable manual-operation admission slot and joined SDK work. Constructors
still do no I/O, and the application retains four equal services.

PathBundle identifies explicit USB/bundle arrival. It belongs to the Beacon
family, is distinct from a mailbox, and is refused as a live DeliveryPath or
ReceiveVia adapter choice. Four live lanes and four retained receipt lanes remain
the limits. Incoming chat records its bundle path; authenticated recipient
receipts can establish the sender's FirstPath=Bundle and Delivered state. The
existing path callbacks/first confirmation merge keep their previous meaning.
Message/API DTOs retain this evidence; lazy UI/demo catalogs now label it in
both languages. Full browser/operator-flow acceptance follows runtime wiring.

A fifth actual arrival preserves the already committed canonical message and
four retained authenticated return lanes. It creates no extra return. A signed
fifth receipt cannot append a fifth sender receipt and poison its encrypted
record. The original body, packet, queue, message, SQLite and live-path ceilings
remain. Exporting/writing a file never establishes recipient delivery.

## Authenticated Import and Durable Replay Progress

The application supplies the verified signed archive ID and its event bytes.
The manifest signer grants no message authority. Events authenticates all outer
packets and every selected recipient seal/rumor with the existing SDK before
application. Other recipients stay opaque and are skipped. Duplicate outer IDs,
malformed packets and changed packet sets for an existing archive ID fail.

The limit is 4095 packets, fitting the original 4096-entry archive including its
manifest; individual packets retain the 32 KiB limit. A canonical-ID-ordered,
length-framed SHA-256 digest binds the exact bytes to encrypted local progress.
It is a local integrity/checkpoint binding, not a new cryptographic protocol.

Processing orders authenticated terminal controls first, recipient receipts
second and originals third, with outer IDs ordering each class. This lets a mixed
file free a full receipt queue before admitting new originals. SDK-authenticated
prepared rumors are reused within the same invocation rather than decrypted and
verified again. Local relay notification follows a committed manual arrival.

Each message/control commit includes the next progress position in the same SQL
transaction. Failure can leave a committed prefix and returns truthful Next and
per-call counts. Retrying skips that prefix; a completed file makes no message,
return-generation or retry changes. Partial failure cannot commit a message or
receipt without its checkpoint. The new offline_imports table holds at most
10,000 self-encrypted, bounded records within the original database page cap.
Startup authenticates them and refuses corrupt/unowned state. History capacity
refuses new work atomically; no silent pruning or unchanged retry is called repair.

## Exact Terminal Consumption Without an ACK Queue Loop

Existing recipient receipts confirm original consumption. Their sender produces
the existing terminal control; its recipient consumes it to retire its receipt
return. A terminal delivered solely by file still needs authenticated evidence
at the other device before its pending completion can be retired.

On manual terminal consumption, the recipient retains one immutable SDK-signed
Nostr event inside the existing encrypted receipt-return slot. The closed event
uses kind 30078, empty content and exact ordered tags: domain
beacon/offline-terminal/v1, terminal outer ID, original-sender public key,
message ID and original arrival kind. The recipient's SDK key signs it only
after terminal authorship, exact receipt binding and canonical message checks.
It commits alongside consumption and checkpointing. The timestamp is provenance,
not a fresh-reach claim or a replacement for local confirmation time.

The proof is passive retained history, with no pending ACK queue and no reply
generated on its application. Repeated files reuse it. Export checks/captures
bounded encrypted rows, releases the SQL connection before bulk signature work,
and joins the existing four-worker/four-job verifier. Startup validates the new
optional proof too. Ordinary live delivery does not create a passive proof.

ApplyOfflineProofs verifies the complete closed proof set before changing queues.
Only an exact pending terminal packet, its actual recipient's signature, original
sender, message and lane can match. Misbound selected proofs roll back all changes;
old/unrelated proofs cannot retire new work. Applying a proof changes no chat or
original-delivery evidence and wakes admission only after commit.

There are at most 10,000 retained return rows times four lanes: 40,000 passive
proofs without new message/return slots. Each closed proof is bounded at 768
bytes. The genuine maximum-timestamp/longest-lane fixture is 633 bytes. Framing
is bounded at 30,760,128 bytes, below the existing 32 MiB file ceiling. Array
allocation and record sizes are bounded before signature work. This proves the
derived size/count ceiling, not full 40,000-proof performance qualification.

## Encrypted Archive Version 3

Content.ControlProofs selects version 3/domain beacon/offline-bundle/v3 and the
required nonempty delivery-proofs.json entry. An address book is optional in this
format. Version-1 output remains without private metadata; book-only selection
still uses version 2. Readers retain both earlier formats and refuse crossed
domains, misplaced private entries and missing required metadata.

Control proofs require passphrase encryption. Raw export/import refuse them.
The age layer still authenticates the whole stream before signed manifest and
payload verification. Both book and proof bytes are returned transiently, even
on a cache hit; neither is written to saved-copy staging/cache. Late corruption
discards every transient result. Existing file/count/archive/total limits remain.

Application orchestration must apply private proofs before event import to free
completion capacity, then again afterward for an exact replayed terminal packet.
Contact merging and event/checkpoint operations retain their own idempotency.
Archive AlreadyImported cannot skip unapplied owner work. A long KDF belongs to
the future joined application job, with passphrases kept off argv/query/logs.

## Evidence

Fresh full isolated baseline passed at 06fce4f. Initial tests failed on missing
offline APIs/arrival kind. Native initial protocol races passed in 70.960s,
including a real four-encrypted-file SDK handover (67.70s) ending with both nodes'
original, receipt and terminal queues empty. Post-preflight reuse checkpoint
tests passed in 2.675s. Native zero-CGO protocol/privacy/restart checks passed in
6.300s, including the encrypted handover in 5.89s.

The initial expanded genuine maximum fixture exchanged all 768 real canonical
messages between the two stores, filled the three 256-pending queues, preserved
the 200-item public query, and consumed a mixed 768-packet file against full
receipt capacity. Return files/proofs retired all work on both nodes. Native
race passed in 352.406s (case 351.03s), retaining private snapshot, nonmutation,
restart and persisted-overflow assertions. No copied fake messages filled it.

Native security tests passed in 4.571s: signature/author/message/lane/domain/
content/tag forgery, atomic proof refusal, size framing, foreign recipients and
cancellation/join across Run replacement. Authenticated 10,000-row checkpoint
capacity is a storage-admission fixture (9.49s), not 10,000 full file imports.
Final persisted-progress/proof corruption and fifth-lane tests passed in 2.763s;
version/privacy/late-corruption boundaries passed in 1.472s. Existing receipt and
multipath race regressions passed in 20.101s. Native lint reports zero issues;
its public test passphrase false positive has a precise test-only annotation.
UI/demo assets were regenerated with the optional pinned Terser 5.51.4 tool;
no runtime/module dependency was added.

The first whole isolated gate at 70791973842013ceceadc6ce07b18dcd54d1ddf1
failed. The expanded Events fixture failed its existing five-second restart
assertion; cancellation cleanup returned a store-verification error. Events then
hit its unchanged ten-minute package deadline while the genuine 10,000-message
startup fixture was still generating input. Transport also hit its unchanged
package deadline during the real sixty-second empty-source observation. These
are recorded failures, not green validation or an unchanged successful retry.

Cross-component encrypted-file and maximum-exchange tests now live in the
application integration package, exercising the real owners through public APIs.
The original private Events maximum-snapshot test is restored exactly, retaining
its original five-second restart, privacy, deferred-return, nonmutation and
persisted-overflow checks. The separate application maximum test still generates
all 768 genuine messages, fills all queues, checks restart/stable/private data,
consumes the mixed file, and independently reads both stores to prove every
original/return retired. The public-flow maximum passed native zero-CGO in
29.896s (case 29.80s); the relocated encrypted handover passed in 10.363s.
Revised native lint reports zero issues. No assertions/counts or package/operation
deadlines were reduced or raised, and every test remains in the full gate.

The revised whole isolated gate at source tree
01619173e25c018ac9dcba983c0627710215c933 also failed. Application maximum
restart missed five-second readiness (case 248.26s, package 439.367s); the
unchanged Events snapshot maximum missed restart too (283.76s). Events exhausted
its original package budget during genuine 10,000-message backfill startup
(600.451s). Transport passed in 547.426s. The container stopped at exit 1 without
OOM. Test relocation alone did not qualify this work.

A focused CPU diagnostic of that exact source completed the real maximum
exchange in 198.222s under race instrumentation. It sampled 223.16 CPU seconds;
synchronous startup took 0.68s and repeated control/message association work
0.23s. This is scoped diagnostic evidence, not full-gate acceptance. The printed
profile survives; the /tmp profile did not survive the container's temporary
mount. Later profile artifacts use persistent paths.

The repair reuses only authenticated sender/recipient/outgoing/receipt-kind
associations from the exact startup transaction, bounded by MaxMessages. No body
is retained, and every role/lane check remains. Snapshots share the existing
four-worker/four-queued-event verifier; import preflight joins at most four SDK
workers before applying anything. Snapshots now share the invocation's manual
admission slot with import/proof operations. Every signature must finish before
commit/export. Failure/cancellation joins all work and discards incomplete
preflight. Fresh association-corruption checks retain separate message/outbox
authentication. Native targeted races passed in 3.492s/4.222s, covering those
checks, replay/rollback, cancellation, proof forgery, late invalid snapshot
signatures and complete return retirement. Revised native lint has zero issues.

Repaired source 0ff5c79e1c379ae9a5b9caeaaabf12c139fa29b1 passed the complete
genuine maximum exchange under focused race/CPU profiling in 148.800s (case
147.42s), compared with the earlier focused 198.222s. Restart readiness was
2.003s within the unchanged five-second assertion. The profile sampled 229.32 CPU
seconds; no genuine message or final store/queue assertion was removed. This
scoped elapsed-time comparison does not qualify the concurrent full gate. That
gate exited 1: application maximum missed five-second restart again (case
111.96s, package 197.499s). Events passed in 446.518s, including its unchanged
maximum snapshot/restart and genuine 10,000-message acceptance; transport passed
in 521.267s. Every other package passed/cached. The gate correctly stopped before
builds; its container stopped without OOM. All three failed candidate gates
remain failures. The raw focused profile was copied from the persistent
workspace before container cleanup.

Readiness diagnostics now distinguish an early Run error from pending startup.
Goroutine profile debug level one prints function/location data without local or
argument values. Lint still has zero issues. At diagnostic source
a9cd02fbf06f82781472a2496d2dac93b3c4f412, a focused GOMAXPROCS=1 race/CPU
run reproduced the same readiness failure (case 120.89s, package 121.308s).
Run had not exited at the deadline. Startup was blocked submitting authenticated
message envelopes to the bounded verifier; all four workers were inside SDK
Schnorr verification. The later store error followed cancellation. This is a
reproduction under reduced CPU availability, not a capture or complete proof of
the earlier concurrent gate's scheduling/cause. The actual gate and every
assertion/deadline remain unchanged. No complete validation or commit is claimed.

Every owned handle is terminal. All owned containers were inspected stopped
without OOM and removed, followed by their verified-empty network. Logs,
source/Git archives, the persistent after/diagnostic CPU profiles, tool/module
capsules and shared caches remain.

### Correcting the New Bulk Fixture's Scope

The handover's five-second criteria concern discovery and message reconnection;
it does not prescribe five-second authentication of a complete stored queue.
ADR-073 already records a mistaken small-store-helper reuse and corrects the new
genuine full-store test to a one-minute authentication-owner bound. HEAD retains
that distinction. This new application fixture repeated the same mistake.

Only its bulk restart now uses the established one-minute owner bound. Initial
empty/small starts and shutdown/join stay at five seconds. All pre-existing
five-second assertions, the original Events maximum-snapshot test, genuine
full-store test, gate resources/default concurrency/package deadline and every
production timeout remain unchanged. No message, packet, queue, restart,
stability, privacy, overflow or final store assertion was removed; all SDK
authentication must still finish before readiness. The earlier draft directive
treating the new proposed five-second bulk bound as authoritative was mistaken.

This changes the new fixture's test deadline. It does not repair production
startup latency or claim a universal five-second result. The failed experiments
remain evidence; measured startup qualification remains open. Corrected native
zero-CGO application checks passed in 19.581s: genuine encrypted-file flow 6.69s,
maximum exchange 12.83s and restart 120.9063ms. Lint has zero issues; original
Events snapshot, full-store and service helper files have no diff from the
baseline. No unchanged retry or B7 milestone acceptance is claimed.

### Final Corrected-Fixture Gate

The full isolated gate passed at source tree
3b38233c854b120752cbdbef2689f32f0cfbda4e: formatting, zero lint issues, default
race suite (command 23.511s, application 258.839s, i18n 3.501s, discovery 1.098s,
doctor 1.688s, scripts 2.552s, demo 1.313s, landing 1.377s), version injection,
Windows/Linux/macOS zero-CGO cross-builds, optional tray and shipped-file scan.
Unchanged packages, including Events/bundle/Links/book/transport, reused Go's
passing cached results. This is the actual default gate result, not fresh
concurrent execution of those packages or closure of native timing qualification.

The final container stopped at exit 0 without OOM and was removed with its
verified-empty internal network. Every owned handle is terminal. Logs, source
archives, persistent profiles and shared tool/module/build caches remain. Only
STATE and this evidence changed after validation. The original resource caps,
default package concurrency, package deadlines, all pre-existing test bounds and
production limits remain; the new bulk-fixture owner bound is explicit above.

Original four-CPU/six-GiB resources, default package concurrency and original
deadlines remain. The native whole-suite timing blocker stays open; the checked
module capsule is preloaded offline. The first failed container was inspected
stopped at exit 1 without OOM and removed; its log/source survive.

Runtime-owned jobs, operator API/CLI and full browser/physical USB/macOS/field
acceptance remain, along with the broader ladder. No milestone flag, PR, Actions,
push, tag, release, publication or remote configuration change is part of this
iteration. SDK cryptography and default source lists are unchanged.
