# ADR-107: Guarded Mailbox Recovery for Held Phones

Date: 2026-12-03. Status: implemented; focused smoke evidence recorded in STATE.
Phone WSS recovery, peer sites and the remaining handover are still unfinished.

## Recipient authorization

The legacy `/beacon/mailbox/1.0.0` protocol continues to fetch/delete only for the
secured transport identity. It accepts no caller-selected recipient. A separate
`/beacon/mailbox-hosted/1.0.0` protocol carries closed, canonical version-2 page
and batch-delete requests. It is installed only by the captured explicit mailbox
session grant and an Events backend that implements held-recipient operations.

Each additional recipient supplies its own SDK-signed, current 24-hour hosted
identity claim. The claim must name the exact secured requesting host. Whole
claim sets authenticate before any mailbox read/delete; expired routing hints
cannot authorize access. The page includes that host and only those authorized
phones. Batch deletes bind each outer event ID to its actual recipient, validate
the whole batch first and commit in one transaction. No key, display name, cookie
or CSRF value travels in these authorizations.

The client reads authenticated SDK protocol evidence on an already admitted
mailbox connection. This lookup probes and dials nothing. A phone mailbox lane
requires this support; existing legacy sources can still recover desktop mail.
Every operation repeats the existing signed-role/source, current policy, captured
session, circuit, cancellation, memory, byte and connection checks. Cautious
mailbox permission never enables private contact dialing.

## One recovery owner and unchanged budgets

The existing Events mailbox recovery owner keeps at most four source clocks,
each at the unchanged 20-second interval and two-second operation bound. The
unchanged exchange budget permits four requests per peer per minute, so adding a
separate request/worker for every phone would violate the design.

Instead, a request authorizes at most eight phones, matching the existing
per-frame record ceiling. Authorizations spend the existing per-peer/global
record quota in their actual direction. Groups rotate within the same source
clock; the existing 32-phone limit needs at most four bounded cursors. The host
is included in every group. A source still retains only one page of at most four
committed cleanup IDs, now with their authenticated recipient owners. Failed
cleanup retains those owners for retry; changing capability cannot delete a
phone envelope under the desktop key. Page, store, traffic and source limits
are unchanged.

The whole page's public SDK envelopes and exact named mailbox commitments
authenticate before cursor advancement or consumption. The actual held phone
key unwraps its packet, authenticates the original author and commits its own
message/control record through the existing phone consumer. Only a durable
commit permits cleanup. Originals, signed recipient receipts and terminal
controls retain their existing identity and arrival-path semantics. A terminal
may retire on its exact verified mailbox retention proof; bare forwarding
acceptance cannot deliver a message or retire an ordinary receipt return.

The phone's missing-connection text now describes the absence of a direct
connection. Queued, named In mailbox and recipient-confirmed Delivered remain
separate stored facts; mailbox availability is not recipient reachability.

## Scope

Focused checks cover phone authorization/isolation, bounded group rotation,
invalid-page refusal, atomic recipient-bound cleanup, cleanup retry and signed
receipt/terminal consumption. A real three-application cautious-mode smoke uses
the normal native request window and recovery clocks. No transport matrix,
full gate, broad race/fuzz/soak, field acceptance or release qualification is
claimed. Phone WSS recovery and the remaining handover still require work.
