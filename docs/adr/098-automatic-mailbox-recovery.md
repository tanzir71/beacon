# ADR-098: Automatic Mailbox Recovery

Date: 2026-12-03. Status: connected, introduced mailbox recovery implemented;
focused smoke checks only. Cautious/mailbox-only transport, circuit mailbox
clients and cross-network/field qualification remain unfinished.

Events now owns a joined recovery worker in its current Run. The production
adapter supplies at most four existing introduced mailbox connections, with
policy/source checks repeated on actual fetch/delete calls. No relay URL,
unintroduced address, listener, independent store or crypto implementation is
added. Recovery is independent of the ordinary message/receipt retry loop, so a
bounded network wait does not monopolize that worker. Cancellation joins it
before the message database closes; a callback panic fails the containing Run.

Sources are checked locally once per second, with authenticated-peer hints
waking discovery sooner. Per source, one fetch or exact deletion is attempted
every 20 seconds, within a two-second operation context. Each page has the
existing four-event/36 KiB bound. The unchanged remote four-request/minute and
shared byte/resource limits can postpone work further. No request, retry,
connection or traffic ceiling was raised. At most four source states and one
page of committed deletion IDs per source are retained in memory. Brief source
disappearance does not reset its current operation interval.

A complete page is checked before accepting its cursor or consuming anything:
bounded canonical fields, increasing outer IDs, a progressing continuation,
the recipient's signed encrypted envelope, and a live storage commitment bound
to that exact mailbox key, recipient and outer ID. Bad pages do not advance
recovery or authorize deletion. Valid envelopes pass through the same
invocation-bound durable receive boundary as other adapters. Message/control
and canonical receipt outbox commit together. Only successful local consumption
queues an exact delete; local admission failure or remote deletion failure
leaves the retained copy intact. Network operations never hold a SQL transaction.

Continuation walks the bounded remote pages and wraps after the end, revisiting
lower IDs and packets deferred by local queue pressure. No remote deletion is
inferred from a fetch. A crash loses only the in-memory cursor/delete hints: the
mailbox still has unacknowledged ciphertext and the recipient's existing
idempotent message/control and receipt boundaries handle re-fetch. This does not
add a new durable delivery state or infer device receipt from mailbox storage.

Receipt returns now retain verified mailbox storage facts in their existing
self-encrypted outbox. The total cap is four facts across that entire outbox,
preserving the original encrypted record bound with four return lanes. They
suppress repeated stores on a live held lane while other permitted lanes keep
trying. Retention alone never clears a recipient receipt's pending flag. Only
the existing authenticated consumption proof does that. Restart validates and
keeps the facts; a replayed original explicitly requests a new return generation
and clears its previous retention suppression. Late storage cannot revive a
consumed or superseded return. Terminal confirmations keep their existing
bounded acceptance semantics and do not create another control loop.

Native selection also accepts an authenticated incoming LAN connection for a
currently signed mailbox role. Its remote ephemeral source port is not the
advertised listener port. The secured identity and ordinary LAN admission bind
that connection; wider connections still need their exact advertised endpoint
and live typed source lease. This adds no dial or wider address authority.

Each outgoing mailbox RPC now reserves the same service-owned exchange request
allowance as outgoing record exchange before opening its stream. Frame spending
requires that current window. Previously it borrowed the allowance created by
an introduction; once that minute expired, later mailbox frames could fail
without any request renewing their local window. The reservation both enforces
the existing shared request cap on clients and permits bounded later windows.
It does not reset or increase either side's quotas.

Focused Events evidence covers bad-source proof rejection, busy-recipient
nondeletion, commit-before-delete, failed-delete retention, automatic Run
recovery, durable pending receipt retention across restart, suppression of
duplicate stores, and authenticated terminal retirement. A production three-app
smoke follows an initially stopped recipient through In mailbox, startup,
explicit signed mailbox-arrival proof, and committed copy/control deletion with
unchanged saved configuration. Ordinary LAN discovery can also connect those
apps: this smoke does not establish isolated mailbox-only return routing or
delivery across NATs. The first fixture incorrectly started the recipient before
checking offline retention; live direct-delivery evidence corrected that setup.
The corrected fixture also exposed the incoming-LAN ephemeral-port rejection,
which the native selection change addresses.

The final native flow passed in 124.34 seconds, with retained copies observed
falling from two to one to zero and receipt returns retired. An earlier
85-second cleanup expectation did not complete. The smoke now allows multiple
original shared quota windows; it does not claim an 85-second cleanup guarantee
or change a protocol/resource limit. The client reservation correction is
included in the passing flow. Broader native timing acceptance remains open.

English/Banglish operator copy and the labelled demo describe automatic
retrieval while keeping mailbox-only routing explicitly unfinished. Native
startup timing failures, WAN/circuit mailbox clients, cautious routing,
capacity/hostile-input and platform/field acceptance remain open. No extensive
test matrix, new external lab, public relay, PR, push, Actions, tag, release or
publication was used.
