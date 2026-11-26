# ADR-054: Multipath Message Evidence

Date: 2026-11-26. Status: owned dispatcher, durable evidence and private
API/CLI/interface integration implemented. Production Internet delivery, signed
Internet endpoint lists, retention-qualified mailbox protocol, S7 and full
I12/B2 acceptance remain open.

## Delivery Contract and Ownership

Events previously used one error-only callback and recorded every successful
delivery as Beacon. Add an optional bounded path snapshot and current delivery
policy, while preserving the existing callback as a Beacon adapter. Supplying
both interfaces is ambiguous and refused. The app uses the new dispatcher for
its real Beacon transport. Internet supported/running facts remain false until
an actual signed-list client is implemented; a logical lane is not a backend.

Four stable logical kinds distinguish Beacon/Internet direct lanes from their
mailbox-only lanes. Validate the whole set, callbacks, unique kinds and policy
before any offer. Stable logical IDs prevent endpoint churn from growing a
message's history. Endpoint fan-out and the four-long-lived-Internet-connection
cap remain transport responsibilities. No endpoint, URL, connection or new
outbound mechanism is introduced by this dispatcher.

Offer all allowed lanes together, including both families in automatic mode.
Policy derives family/mailbox admission from the kind; cautious still admits
only Beacon mailboxes. Actual transports independently recheck current policy,
source and budgets at I/O. The app's direct adapter retains its existing checks
and unavailable/busy mapping. No direct callback is offered when policy forbids
it. A snapshot performs no I/O and can be absent without exhausting retries.

Each callback receives an independent copy of the same SDK-prepared gift wrap.
No signature, rumor ID, body or encryption format changes, and duplicate arrivals
still produce one recipient message. `Acknowledged` is legal only after the
recipient validates and commits. `Accepted` alone never implies Delivered,
In mailbox, read, reach or retention. An error cannot manufacture an ACK. A
future mailbox protocol still needs named durable storage, quota and expiry
proof; ordinary forwarding acceptance is insufficient.

The existing serial message worker owns at most four concurrent lane callbacks
under the unchanged shared two-second attempt deadline. Persist selected claims
before releasing any callback. The first observed recipient confirmation is
saved immediately while slower offers continue; do not cancel another offered
lane merely because one succeeded. Capture completion times at callback return
and select the earliest confirmation. No SQLite transaction is held over a
network wait. Callback panics become failed lane outcomes; every callback result
is collected and workers joined before the containing operation ends. Parent
cancellation leaves unconfirmed claims, never invented delivery.

## Private Durable Evidence

Add optional first_path and paths to the existing SDK NIP-44 self-encrypted
message record. Legacy records remain valid. Each logical path holds its last
state, offer ordinal/time, cumulative delivered/accepted/failed/unavailable/
interrupted totals and the latest sixteen attempt records. Store machine enums,
not frozen translated error strings or potentially private transport causes.
One-off unavailable offers and long offline periods cannot grow the journal
without bound. Totals preserve all completed outcomes beyond the retained tail.

Validate kind/order/uniqueness, offer continuity, recent limits, timestamps,
counter accounting and first-confirmation consistency when decrypting. On open,
change prior attempting claims to interrupted, update their retained result and
counter, and keep the existing reserved next time. Reopen cannot create an ACK
or turn interruption into a fresh immediate attempt. First confirmed family
remains the existing path field; first_path identifies the exact logical lane.

No-path/acceptance rounds remain queued and do not exhaust the failure budget.
Only all-hard-failure rounds progress toward the existing sixteen-round failure
limit. Preserve the existing 250ms-to-four-second failure schedule and four-second
unavailable scheduling. No-path observations do not masquerade as transport
attempt counts; physical budgets/provenance remain enforced below this layer.
The worst possible body/counter/history encoding fits the original encrypted
record byte limit; no body, queue, store, payload or cipher bound is increased.

## Private Interface

The command runtime maps evidence to private message DTOs without exposing it
through public discovery or network summaries. CLI JSON carries the same data.
Lazy message details show the first confirmed lane, all lane outcomes, totals
and recent attempts with words and shapes. Keyed message rows preserve open
details, focus and compose drafts through polling, new messages and language
changes. Unsupported display dates cannot crash the renderer.

The delivery catalog loads only with Messages, keeping the initial core, fonts
and Home budgets unchanged. Static fixtures/demo include that catalog; sample
data never establishes a live path. Localized human labels replace raw family
codes. The interface does not advertise an Internet/mailbox service merely
because its logical type exists. No feature/status ID or milestone is promoted.

## Evidence and Remaining Work

Failing tests first required concurrent offers, first/all evidence, non-ACK
acceptance, complete policy filtering, restart interruption and invalid-source
zero-I/O refusal. Native dispatcher races pass, including 100 offers with a
sixteen-record tail/cumulative totals, independent ciphertext copies and
worst-case encrypted-record size. Real two-application SDK/LAN/API delivery and
offline recovery retain their assertions and now check path evidence.

The first browser test failed at the absent details control. The current real
two-app browser proof passes recipient persistence, private API/CLI/UI evidence,
one recipient event, keyed focus/disclosures/drafts, lazy catalog, both languages/
themes, 320px and axe AA. Controlled Internet adapters in core tests prove only
dispatcher semantics, not an actual Internet client or public relay retention.

Full affected native races passed Events 37.158s, command 20.080s, dashboard
3.633s and i18n 3.897s; dispatcher races passed 5.902s and real two-application
SDK/LAN/API recovery passed 5.961s. Native lint reports zero issues. Final
delivery, original-PNG QR/contact and Network browser proofs passed. Full shell
caught lost legacy path descriptors; retaining unknown raw path text repairs
the unchanged assertion. Final shell and rebuilt delivery passed. Current
screenshots were inspected. Both catalogs have 1459 keys; original initial
payload/font/core budget assertions pass.

The final whole isolated Linux gate passed at staged source tree
`7b1ea7670831ad4b0ec89cd479bb05f22fe270e6`: format, zero lint issues, all race
packages (command 17.475s, app 4.495s, Events 26.248s, Links 79.834s,
server 11.249s, dashboard 2.285s), version injection, three zero-CGO targets,
optional tray and shipped scan. Only STATE/ADR evidence changed afterward. All
current handles reached terminal results; exact owned baseline/final stopped
containers and internal network were inspected and removed. Cache/log/archive/
binary/browser artifacts remain. No unchanged whole-suite retry obtained green.

No cryptographic primitive, key, service, listener or dependency was added.
Production Internet sync/delivery, S7 approved infrastructure, mailbox protocol,
WAN budgets and later milestones remain unfinished. Windows whole-suite timing
acceptance remains open. No PR, Actions, push, tag, release, publication or
remote configuration change is authorized here.
