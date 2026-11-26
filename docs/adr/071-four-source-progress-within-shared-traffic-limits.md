# ADR-071: Four-Source Progress Within Shared Traffic Limits

Date: 2026-11-26. Status: controlled four-source/eight-message progress implemented
and verified natively; full production/network qualification remains open.

## Pressure and Ownership

Four approved sources sharing one allowance exposed several cooperating failures.
Early recovery exhausted bytes needed by later handshakes. Unordered funding could
repeatedly favor a busy source; strict ordering could instead leave spare bytes
unused behind a large recovery reservation. Automatic original retries repeated
already-acknowledged ciphertext every four seconds, crowding out recipient returns.
Recovery also waited to fetch packets that arrived live during that wait.

Funded exchanges now retain a bounded queue position in the existing shared
TrafficBudget. Its fixed four slots match physical Internet capacity; each client
still serializes its own exchanges. The oldest affordable request has priority.
An unaffordable head permits at most three smaller exchanges, then must be served
before further funded bypasses. Cancellation releases only queue ownership, never
admitted credit or pending native I/O. Unqueued maintenance cannot barge.

A bounded count of pending guarded handshakes pauses new funded exchanges until
upgrade validation or failure/close. This grants no dial, source or connection
authority and reserves no bytes. Native socket work retains its existing guards
and shared allowance. Constructors acquire no resources. The original attempt,
send, response and started-body deadlines and physical limits remain.

A socket that began waiting before funding was installed now rechecks its current
exchange credit and observes credit changes. This avoids waiting on an exhausted
raw budget while its own already-reserved bytes sit unused. Transferred chunks
retain the existing actual-completion accounting and cannot be charged twice or
refunded early. No extra token bucket, worker or bandwidth is introduced.

## Original Acknowledgements and Concurrent Commits

Only the ordinary-message worker marks an automatic original offer. After an exact
source returns a matching positive OK, this Run may reuse that acknowledgement for
one conservative traffic window. Hits never extend it. Metadata is bounded by the
existing 256-message queue ceiling, uses monotonic-bearing times, and disappears
with the source/Run. Every hit rechecks current source/policy/closing state. It does
not establish recipient delivery or retention; messages remain Queued. Other lanes
still run on their existing retry schedule. Explicit publications and all receipt/
terminal replays continue to send afresh.

Recovery captures the committed-change generation and rechecks the exact source/ID
checkpoint before fetching. Only authenticated consumed membership can skip a fetch;
deferred work and pending control replays cannot. Queries bind the original Events
invocation and release SQL/request leases before network admission. Successful
Internet commits broadcast progress; unverified/failed packets cannot. A changed
generation can abandon unstarted funding and recheck the store, but cannot cancel
an operation after frames start. SDK reconciliation and packet limits remain intact.

## Evidence

Fresh complete isolated baseline passed at e9ed711. New queue/handshake/change APIs
first failed on absence. A work-conserving admission regression reproduced small
receipt work blocked by an unaffordable recovery. A real owned runtime published
one acknowledged original three times in nine seconds while correctly retaining
Queued status; after pacing it publishes once across multiple logical offers.
An already-waiting native pipe read independently reproduced a timeout despite
available exchange credit. A real committed checkpoint independently reproduced
the missing observer wake. Both regressions pass after their targeted fixes.

The final focused native wake-up packages passed (Events 4.208s, transport 2.147s).
The queue/accounting package passed in 1.100s. Exact membership tests cover source
binding, deferred work, ciphertext corruption and actual Run replacement. Admission
change tests prove unstarted work releases ownership and started work keeps its
context. Acceptance tests cover expiry, no renewal on hit, no cross-Run reuse and
bounded metadata. Existing publication timeout, recovery wait, native source/SDK,
four-source policy/revocation/retry and pending-publisher regressions pass in 17.597s.

The real pressure test uses five independent encrypted Events stores: four sending
peers with separate approvals/budgets and one recipient connected to all four
approved TLS/WSS sources. Eight genuine messages from four conversations complete
original, recipient-receipt and terminal consumption exchanges in 185.262s after
the receiver starts (native test 192.580s, package 193.878s). The existing six-second
readiness and new three-window-plus-ten-second owner bound remain unchanged.
Every sampled allowance stays within 59,000 bytes, funding/startup counts within
four, sockets within 32/four per installation, and every source remains connected.
All messages retain one device receipt and the Internet path, each source has the
expected original/terminal checkpoints, chat stays deduplicated and ordinary
returns retire. Shutdown leaves zero pending funding, startup slots, waiters or
sockets. Peak funding waiters reached four. No private traffic clock/rate override.

The complete isolated gate passed at source tree
7764b771f772d760e375449b0d46936fb482d5aa: format, zero lint issues, default race
packages (command 27.727s, app 5.965s, Events 116.429s, i18n 3.734s,
Links 95.136s, book 18.118s, transport 505.819s, policy 1.100s,
server 23.203s, dashboard 2.195s, demo 1.352s), version injection,
Windows/Linux/macOS zero-CGO builds, tray and shipped scan. Only STATE and this
evidence changed afterward. Native lint is clean. Whole gates stayed sequential
with default scheduling, original four-CPU/six-GiB fixtures and unchanged limits.

Docker stopped before the first final fixture could start. After restoration,
the earlier successful baseline container was already absent and could not be
reinspected. The corrected final fixture exited 0 without OOM and was inspected/
removed with its sole internal network. All owned native/gate/cleanup runs
terminated; artifacts use beacon-fair72-*. Temporary tracing was removed.

This controlled workload does not establish fairness for every hostile or maximum
load, native whole-suite timing acceptance, wire-bandwidth compliance, S7 retention/
default approval or complete B2/I6/I7. SDKs, crypto, dependencies, schema, defaults,
service count and original ceilings remain. No PR, Actions, push, tag, release,
publication or remote configuration change is included.
