# ADR-062: Authenticated Receipt Consumption and Terminal Replay

Date: 2026-11-26. Status: authenticated completion boundary and durable terminal
reply implemented. Extends ADR-055/056/061. Historical reconciliation across
deduplicating relays and runtime wiring remain incomplete; Internet capability
is still disabled in the app and no milestone is closed.

## Three-Step Contract

The sender stores an outgoing message. The recipient commits the message and its
canonical signed receipt. The sender commits that receipt as delivery evidence
and, for an admitted forwarding arrival, a canonical terminal consumption reply.
Only the original sender's authenticated reply can retire the recipient's return
without a direct consumed-by-sender RPC result. A public relay OK cannot do so.

The terminal private kind-14 rumor uses the existing NIP-17/NIP-44/NIP-59 SDK and
installation identity. Its marker is `beacon/receipt/consumed/v1`, inside the
already-reserved receipt namespace. Older clients therefore reject the unfamiliar
control instead of rendering its JSON as chat. Version-one ordinary receipts
and direct consumed-by-sender RPC behavior are unchanged.

Closed canonical JSON binds version one, original message ID, the canonical
receipt gift-wrap event ID and original arrival lane. Require exact d/e/p tags,
canonical lowercase IDs, a known lane, this recipient and the original sender's
verified seal/rumor authorship. The existing unwrap boundary verifies all SDK
layers first. The target receipt outbox must contain that exact packet/lane for
an incoming message from that author. Wrong authors, message/packet IDs, targets,
lanes, tags or versions cannot retire any work or become conversation content.

The receiver commits a consumed bit and clears pending/due state atomically.
This durable fact dominates late path callbacks and duplicate originals: retained
canonical receipts remain available, but an ordinary history replay cannot rearm
a proven-consumed automatic return. Repeated terminal controls are idempotent and
generate no reply. The existing generation-bound direct-RPC completion behavior
is retained for compatibility; it does not fabricate this new signed fact.

## Crash Ownership and Bounds

A separate receipt_completions table holds one SDK self-encrypted record per
original outgoing message, with up to four sorted lane entries. Each contains
the receipt packet ID, canonical terminal packet, generation, pending flag and
due time. Packet/peer/lane metadata remain encrypted; only the already indexed
message ID and pending/due scheduling indices are plaintext. The delivery update
and first terminal reply commit in the SAME transaction. Failed reply admission
rolls back new delivered evidence instead of promising a reply that was lost.

Keep 10,000 rows, four lanes, 4 KiB per control packet, 64 KiB encrypted records
and 256 pending terminal offers, independently of the existing user and receipt
queues. Do not increase original message/body/payload/query/request/database page
or transport limits. Full terminal admission backpressures that forwarded receipt.
These are ceilings; the existing 128 MiB database may refuse a simultaneous worst
case before every individual ceiling is reached. No limit is weakened to fit it.

On open, validate owner proof, marker/identity, ciphertext, outer signature and
recipient, original outgoing message and recorded receipt lane, counts/order,
generation and pending/due indices. New terminal rows participate in missing-owner
refusal. Optional consumed metadata upgrades existing receipt records without
rewriting their canonical packet. Legacy stores get an empty new table normally.

The existing Run considers one user message, one receipt and one terminal reply
per iteration. All three use the same policy-selected, source-admitted delivery
paths, bounded callbacks and cancellation/join. No new endpoint, key, listener,
dependency or fifth service is introduced. Opaque offer roles/generations/Run
scopes prevent a terminal offer from being used as a receipt-retirement lease.

## Terminal Acceptance Is Not Delivery

A positive forwarding acceptance may stop active retries of the terminal reply,
because that reply is NOT itself delivery evidence requiring another ACK. Its
canonical packet stays in the bounded encrypted cache. An observed duplicate
receipt rearms the same terminal packet, preserving first delivery evidence; an
already-pending duplicate does not reset reserved due time or grow state. A new
valid receipt packet for the same lane replaces only that bounded lane's reply.

This does not promise liveness across every public relay. If a relay deduplicates
republication, loses a live notification or has incomplete history, runtime
reconciliation must query retained addressed packets and trigger replay. The
client's current 200-event initial query is insufficient to prove that contract.
Retention/default-list approval and full historical reconciliation remain required
before enabling the app's Internet backend. A dishonest relay cannot manufacture
the original sender's terminal signature. Public OK never directly retires the
recipient receipt, changes Delivered, or establishes a qualified mailbox.

## Verification

Missing-API regressions failed first. Tests use real SDK signatures/wraps and real
encrypted SQLite owners. They cover exact authorization and invalid bindings,
no ACK-of-ACK/chat loop, stable evidence, consumed replay/non-resurrection, mutable
snapshot isolation, encrypted packet metadata, restart/replay of identical bytes,
worker delivery without original replay, capacity rollback, corrupted scheduling
indices/ciphertext and missing/wrong owner proof. Legacy-store upgrade preserves
existing delivered evidence and adds an empty terminal queue. An old no-reply
assertion now requires one terminal control and verifies that consuming it returns
no control.

The real two-store guarded TLS/WSS test now waits for the signed terminal proof
to clear the receiver's return, keeping original ciphertext/deduplication/device-
receipt assertions and its deadline. Existing public-acceptance-only tests still
require the original receipt to stay pending without such proof.

Native scoped race checks passed Events 59.477s, guarded transport 48.269s and
command 26.483s; scoped lint reported zero issues. The final complete isolated
Linux gate passed at source tree b30ec346a4e57fbbf9890fce2f563a0815f21531: format,
zero lint issues, default race packages (command 25.274s, Events 66.901s, i18n
4.145s, Links 91.072s, transport 46.181s, server 21.519s, dashboard 4.266s;
unchanged packages cached), version injection, Windows/Linux/macOS zero-CGO
builds, tray and shipped scan. Only STATE/ADR evidence changed after that snapshot.
No suite scheduling, assertions, deadlines or fixture CPU/memory limits changed.
Both owned baseline/final fixtures exited 0 without OOM and were removed with
their internal network; retained artifacts use beacon-return63-*.

Still required: bounded four-source runtime ownership; exact history/reconciliation
and deduplicating-relay loss/restart liveness proof; OS idle/battery integration;
S7 retention/default-list human approval; macOS native transport proof and full
B2/I6/I7 acceptance. Native whole-suite timing acceptance remains separate.
