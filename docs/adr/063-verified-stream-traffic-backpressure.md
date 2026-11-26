# ADR-063: Verified Stream Traffic Backpressure

Date: 2026-11-26. Status: bounded socket waiting implemented; historical
reconciliation and runtime Internet integration remain incomplete. Extends
ADR-059/061/062 without increasing any resource or traffic ceiling.

## Why This Precedes Historical Reconciliation

The current 200-result subscription cannot establish complete retained history.
[NIP-01](https://github.com/nostr-protocol/nips/blob/master/01.md) specifies
inclusive time bounds and ordered initial results; a saturated timestamp cannot
be silently skipped by decrementing until. It also permits fewer initial results
than requested, so eventual qualified-service behavior needs explicit proof.
[NIP-59](https://github.com/nostr-protocol/nips/blob/master/59.md) deliberately
tweaks wrapper timestamps. A latest-seen timestamp alone cannot be a lossless
resume cursor for newly retained private packets. Exact bounded reconciliation,
same-second saturation handling and durable progress remain required.

Investigation exposed a transport prerequisite: an established WSS socket closed
as soon as its shared byte allowance was exhausted. A retained inbox larger than
one minute's allowance could therefore disconnect before draining, repeatedly
spending handshake bytes and receiving the same recent history. Raising the
allowance or removing the guard is not acceptable.

## Admission and Ownership

Keep ordinary Reserve immediate and fail closed. DNS, TLS and the HTTP upgrade
retain that behavior. Waiting becomes available on an existing socket only after
the existing HandshakeSucceeded hook follows the WebSocket library's complete
upgrade validation and durable current-attempt success. An HTTP 101 alone cannot
enable it. This changes neither dial authority nor retry due time.

ReserveOrWait atomically attempts the SAME reservation. If no bytes are available,
it returns one shared completion/refund signal and the earliest conservative
expiry of completed bytes. It grants no bytes to waiting work. Pending I/O still
never expires; its completion charges the completion window. Invalid requests
do not become waiting work. Once-only refund accounting, high-water clock behavior
and all existing shared rolling-window tests remain unchanged.

There is no budget-owned timer, worker, payload or per-waiter queue. The existing
socket call owns a cancellable wait, at most one timer, and retries admission
after a refund, completion, expiry or changed socket deadline. Keep 59,000 socket
payload bytes in the conservative 61-second window, 2,048-byte chunks, the same
32-total/four-Internet connection budget and original DNS/start/operation limits.
Waiting retains the live backend's connection slot; it does not redial or release
capacity early. No fairness or unlimited-throughput promise is introduced.

Read/write deadlines are independently tracked on the wrapper and still installed
on the native connection. SetDeadline updates both. Setter operations are
serialized so concurrent native/tracked changes agree. A past deadline interrupts
allowance waiting with the standard timeout error; clearing it permits reuse of
the same socket. Source cancellation interrupts the wait, closes the actual
backend and releases capacity through the existing once-only close owner.
Short publication/ping operation deadlines remain unchanged and may still abort
an operation that cannot obtain allowance in time.

The WSS reader distinguishes idle waiting from a started message body using the
pinned library's documented Reader API. Before a data header arrives, the source
lifetime governs its read. After the header, the existing two-second operation
bound applies to the whole body, including continuations and allowance waits.
Its cancellation timer is stopped or joined. Binary frames fail immediately;
the library still owns framing/control parsing and the unchanged 64 KiB ceiling.
This prevents an oversized/unfinished frame from lingering until the caller's
lifetime ends. Under pressure, a valid body's operation can also time out; future
history request pacing and durable progress must account for that bound.

## Verification

Missing-API and immediate-disconnect regressions failed first. New native race
tests cover no backend read before reservation, retaining the connection slot,
refund wake-up, unchanged pending accounting, conservative expiry notification,
changed/cleared combined/read/write deadlines, opposite-direction isolation and
source cancellation/backend cleanup. The original exhausted pre-upgrade socket
test still requires immediate failure and backend close.

A real-time stream test writes the entire original 59,000-byte allowance through
the guarded backend, then waits for another byte without redialing. It cannot
resume before the unchanged conservative window; its native focused run passed
in 61.470s. This is socket-payload accounting evidence, not TCP/TLS wire-overhead
measurement or full I7 acceptance. The original window, caps and assertions are
not shortened or overridden for the test.

A real guarded TLS/WSS client test occupies the shared remaining allowance with
other owners' pending reservations. A private publication waits without reaching
the fixture, then disabling the signed source joins the actual stream/publication
and releases its backend slot. The test uses the ordinary traffic budget and
existing SDK/ciphertext; no test-only allowance or product bypass exists. Native
focused guard/deadline checks passed in 1.922s; scoped lint reports zero issues.

The first complete candidate failed the existing oversized-frame assertion:
pacing delayed the size error past its unchanged deadline. Added the owned body
bound rather than changing that assertion, deadline or traffic limit. Extended
the same test with oversized valid JSON and an unfinished fragmented message;
native hostile-input checks passed in 11.353s. Idle keepalive behavior remains
covered by the original real-time test.

The corrected final complete isolated Linux gate passed at source tree
e6a4e7c45a645fcf79de0fae512d976c10342be5: format, zero lint issues, default race
packages (command 16.006s, Events 34.782s, i18n 2.463s, Links 80.553s, transport
105.231s, server 10.378s, dashboard 1.920s; unchanged packages cached), version
injection, Windows/Linux/macOS zero-CGO builds, tray and shipped scan. Only
STATE/ADR evidence changed after that snapshot. The earlier candidate failed at
fcf1c529cf785ab97db7908bdcec2a3dc09906ad; the source/body-bound fix precedes this
new run. No unchanged suite rerun, weaker assertion/deadline or gate CPU/memory/
scheduling change obtained green. Baseline/corrected final exited 0, first
candidate exited 1, all without OOM. All three exact owned fixtures and their
internal network were removed; artifacts remain under beacon-history64-*.

## Remaining Contract

This prerequisite does not implement history enumeration, durable query progress,
EOSE qualification, incoming history backpressure, periodic reconciliation or
receipt/terminal recovery across deduplicating relay loss. Those must be proven
before enabling the application's Internet backend. Runtime four-source ownership,
OS idle/battery integration, S7 retention/default approval, macOS native proof,
wire measurement and full B2/I6/I7 acceptance remain open. No endpoint, dependency,
SDK source, crypto, UI, catalog or fifth service changes. No public service was
contacted by the validation fixtures; publication remains on hold.
