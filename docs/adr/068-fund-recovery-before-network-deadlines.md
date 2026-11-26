# ADR-068: Fund Recovery Before Network Deadlines

Date: 2026-11-26. Status: request/reply byte admission implemented and controlled
backlog progress verified; maximum-catalog and broader fairness qualification open.

## Problem and Admission Boundary

A healthy WSS stream could close while a publication waited for the local shared
byte allowance. Its two-second write context expired before a frame could leave;
the WebSocket library correctly treated that interrupted write as fatal. Recovery
had the same problem. Reconnecting then spent source retry authority even though
local byte pressure, rather than a failed remote path, caused the interruption.

Fund a bounded exchange before starting its frames. Local admission waiting is
separate from the original network send/response deadlines. User publication and
authentication still keep their existing overall operation contexts. A publication
that cannot start within that context returns unavailable without touching socket
deadlines or closing a healthy stream. Recovery may wait within its owned query
lifetime; actual sends, response waits and started bodies retain their two-second
bounds. No Events store request slot, rows or transaction is held across that wait.
The transport operation remains owned/joinable until completion or cancellation.

Each admitted source has one bounded exchange owner. Funding has a conservative
proportional framing allowance plus protocol-control slack: 14 bytes for a masked
WS header, 64 bytes per 512-byte planning unit and 4096 bytes of slack. These are
admission estimates, not custom TLS record sizes or extra bandwidth. Standard
TLS/WebSocket framing remains unchanged, and every actual encrypted socket chunk
still spends the original shared budget. Unexpected costs remain subject to that
same guard and original deadlines.

NIP-77 rounds fund the bounded response envelope as well as the request. Exact
single-event fetches fund the existing maximum packet plus bounded EOSE/control
overhead. Funded reads and writes share the source's exchange; incoming payload
does not gain a second allowance. No larger packet, frame, queue or store is
accepted. Maintenance pings use nonblocking admission and skip a busy/exhausted
exchange; permitted recovery wakes stay coalesced. Initial subscription, actual
DNS/TLS/upgrade admission, signed-source authority and durable dial retry remain
subject to their existing contracts.

## Byte Ownership and Completion

TrafficCredit transfers bytes already reserved from the SAME 59,000-byte,
conservative 61-second budget used by Reserve/ReserveOrWait. It grants no dial,
source, policy or socket authority. No separate refill, logical-message coupon,
background worker or unbounded waiter queue exists.

Take transfers funding to one actual native chunk. Its completion reports unused
bytes once. While the exchange stays open, unused chunk bytes remain available
inside that exchange; only actual completed bytes move from pending to the
completion-time window. Closing the exchange returns only its unallocated
remainder. A pending read/write keeps its funding until its own native completion,
even after exchange closure or more than a minute waiting. It cannot expire early
or be charged twice. Close and chunk completions serialize short accounting
sections, without holding locks over I/O or waiting for another operation.

The aggregate snapshot distinguishes completed socket payload from pending I/O
and funded work. It contains no addresses, names or delivery claim, and is not a
wire-bandwidth measurement. Existing source/policy checks still run around every
native chunk. Source revocation, mode change, cancellation and stop retire waiters
and sockets through their existing owners. Unused funding is refunded once.

## Evidence

Fresh complete isolated baseline passed at 6e10b57. Traffic-credit tests first
failed on the absent API. The real WSS publication regression reproduced local
byte admission closing a healthy stream in 2.56s. Recovery independently reproduced
a write deadline expiring before its request could be sent in 2.40s. Neither
regression needed a slower remote, altered timer or raised byte allowance.

After the change, publication timeout leaves its exact stream connected, then
the same stream publishes successfully when the held allowance is refunded.
Revocation still joins a publication waiting for funding (native package 4.105s).
The recovery regression holds all remaining shared bytes longer than the original
operation timeout, proves local message reads remain available, refunds them,
and verifies authenticated recovery resumes. These checks and the automatic
runtime exchange passed in 7.508s.

Policy tests verify credit transfer, unchanged shared admission/wakes, no early
pending expiry, partial-read refund reuse, idempotence and concurrent close/native
completion. A 512-chunk race retains exactly the actual payload total and zero
pending bytes afterward. The native policy package passed in 1.075s; scoped
Windows lint reported zero issues before the final naming-only clarification of
the allowance planning fields.

The sustained test uses two actual Events stores, separately approved guarded
TLS/WSS sources and their real shared budgets. Eight roughly 1000-byte messages
require original, authenticated recipient receipt and terminal exchanges.
Every sampled admission total stays within its original cap, all messages retain
one device receipt and the Internet path, chat remains deduplicated, all ordinary
returns retire, and stopping both runtimes leaves no pending byte funding or
socket. It crossed a real traffic-window boundary and completed in 61.980s
(native package 63.634s), without a private clock or allowance override.

The longer-lived fixture is limited to this new sustained test; all previous
fixture timeouts and assertions remain. Its forwarding loop now drops a failed
recipient subscription while retaining/acknowledging the publisher's valid packet,
so a recipient disconnect cannot fabricate failure at an independent healthy
publisher. Public OK still asserts acceptance only, never device delivery.

## Remaining Qualification

The final complete isolated Linux gate passed at source tree
fa4a2b857860e92b0d6eb4d36f2e4dadd9a1f462: format, zero lint issues, default race
packages (command 26.047s, Events 111.507s, i18n 3.646s, Links 104.719s, address
book 23.443s, transport 311.591s, policy 1.165s, server 20.880s, dashboard 2.327s;
unchanged packages cached), version injection, Windows/Linux/macOS zero-CGO
builds, tray and shipped scan. Only STATE and this evidence document changed
afterward. Gates stayed sequential with the original default package scheduling,
four-CPU/six-GiB fixtures, limits and assertions. Both exact owned baseline/final
containers exited 0 without OOM and were inspected/removed with their sole
internal network. All handles joined; retained artifacts use beacon-backlog69-*.

The controlled eight-message window proof and existing full-queue regressions do
not establish fairness for every peer/source under maximum sustained load. Next
qualify the 10,000-entry encrypted catalog/snapshot boundary, competing peers and
four-source pressure, preserving every original operation and queue limit.
Pre-upgrade budget/retry behavior, native host/wire measurement, S7 retention and
default approval, macOS native support, native whole-suite timing acceptance and
full B2/I6/I7 remain separate. No dependency, SDK source, cryptographic
construction, endpoint default, service count, publication, Actions, PR, push,
tag, release or remote configuration change is included.
