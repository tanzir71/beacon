# ADR-058: Durable WAN Admission and Shared Connections

Date: 2026-11-26. Status: local admission ledger and shared connection accounting
implemented. LAN uses the shared accounting through actual resource scopes.
No WAN resolver, TLS/WSS dialer/client or Internet capability is enabled. Full
I6/I7/B2 acceptance still requires the actual consumers and adversarial I/O proof.

## Durable Admission

An approved WSS URL proves a source introduction, not permission to connect.
Add three separate local stages in the existing owner-verified Contacts book:

1. ReserveInternetDial rechecks the complete current source and commits retry
   progression before resolution/connection work. A non-granted result reports
   the existing due time and cannot authorize I/O.
2. GrantInternetDestination binds one normalized actual IP to that current plan
   and atomically charges the shared distinct-destination ledger before a socket
   attempt. Copies of the plan share one claim marker; there is no IP fan-out.
3. ConsumeInternetPermit rechecks exact URL/IP, current source signatures,
   digest/approval/epoch/expiry and the current retry attempt after waits, at the
   intended socket boundary. Copies share one use marker. The returned context
   owns source revocation/expiry for the connection, which may outlive its plan.

All three perform local database/SDK work only. They are not an implementation
of DNS or outbound transport. The future dialer must bind the selected IP to
source-authorized resolution of that exact hostname (or its signed literal),
independently apply address classification and current delivery policy, acquire
connection capacity, set handshake deadlines and consume the permit immediately
before actual I/O. It must not learn endpoints from server advertisements. A
private/local IP declaration or ledger admission alone cannot grant private-
network access. No public API route is added for these internal Go operations.

Retry identity is the canonical WSS origin (host plus port), not the mutable URL
path or signer/list identity. Retain the full signed URL in the attempt/source
binding. Path edits, list renewal, co-signing and approval changes cannot reset
backoff to the same socket peer. A focused renewal regression first reproduced
the path-reset bug; origin indexing repairs it without broadening URL authority.
Different origins retain independent progression.

Use the existing 30-second, two-minute, ten-minute, one-hour retry schedule with
the same ±20% non-secret jitter. Persist before returning a plan. A successful
owner-reported connection resets progression only for the same current attempt
and never brings its due time forward; stale results cannot reset newer work.
Each plan must claim/consume its socket permit within a fixed ten-second start
window. The transport remains responsible for handshake and connection lifetime.
Keep a positive bounded attempt counter and refuse saturation instead of wrapping.

Retry tombstones survive source removal/reapproval and process restart, with a
256-origin lifetime ceiling. Refuse a new target when full instead of forgetting
history. These rows retain authenticated history only, never source authority.
Restart/prior-book plans and permits cannot revive after source/store shutdown.

## Rolling Destination Limits and Privacy

One SDK self-encrypted singleton holds at most 200 canonical unicast destination
IPs and their last admitted times, plus clock/reach-window state. Count distinct
IPs in rolling one-hour and 24-hour windows: 20 per hour steady, 60 during the
hour after an owned reach observation changes, and 200 per day. Repeated IPs do
not consume a new distinct slot, and mapped IPv4 aliases share one identity.
Reject invalid/scoped/multicast/unspecified/broadcast/link-local destinations.
Private/loopback admissions, if used by an approved internal transport, count
conservatively; the ledger is not their address-access authorization.

NoteWANReachChange is an internal observer operation, not a seed/server claim.
It changes only the bounded burst deadline, never the existing usage history.
Repeated reach changes cannot exceed the 60/hour or 200/day ceiling. Expire old
destination entries only at their rolling-window boundary; never reset usage
for a process restart, source edit, connection failure or canceled permit.

Keep a durable clock high-water. Up to one second of queued/concurrent observation
reordering is clamped to that high-water; it cannot move a window backward.
Larger backward movement is refused. Times/windows use the existing millisecond
persistence precision and bounded positive timestamps. The host clock remains
the observation source; remote input cannot choose these API timestamps.

Budget reservations are conservative: a failure or crash after commit can spend
admission without completing physical I/O. WANBudget reports admitted counts,
not actual/successful dials, and exposes no IP, URL, source identity or private
retry metadata. A future transport must count actual I/O separately at its backend.

Encrypt the complete ledger and retry records with the existing SDK NIP-44 self
construction and installation identity. Only a public origin fingerprint indexes
retry rows; full URLs, times, counters and destinations stay encrypted. Authenticate
canonical structure, ownership, bounds and retry/ledger consistency on open.
Missing owner proof cannot bless either table; corrupt/orphan state is refused.
Worst-case destination data retains the original 64 KiB cipher bound, retries
have an 8 KiB cipher bound, and the book keeps its existing 32 MiB page ceiling.

## Shared Connection Accounting

Central policy supplies the admission values and an in-memory ConnectionBudget.
The ordinary-node cap remains 32 total owned connection scopes, with at most
four Internet scopes inside that total. Auxiliary/resolver scopes also consume
ordinary capacity. Admission is non-blocking, invalid categories fail closed,
and each release is idempotent. No constructor performs I/O.

The application allocates one budget per runtime and passes it to Links; a
standalone Links service creates its own default budget. Keep that pointer across
Run restarts. Wrap libp2p OpenConnection/ConnManagementScope.Done so actual LAN
resource scopes reserve global capacity and release only when backend cleanup
retires them. Base resource-manager per-peer/stream/FD/memory limits, LAN source
checks, eight-attempts-per-second budget and TCP/QUIC cancellation ownership stay
unchanged. Cancellation or an early swarm result cannot prematurely free a scope.
The future WSS consumer must use this same runtime budget, never another pool.

## Verification and Remaining Work

New API/resource regressions failed first on missing implementations. Tests cover
restart and list/path renewal preserving retry/usage, progression/jitter bounds,
success preserving due time, stale-success refusal, one-use and exact URL/IP
binding, revocation/non-revival, attempt expiry, clock rollback, encrypted private
history, corrupt/missing ledger/owner rejection, lifetime retry capacity, original
cipher ceilings and 10,000 hostile destination ticks. The address-edge regression
first admitted a broadcast address; canonical unicast checks repair it and reject
scoped mapped aliases as well. Tests cover 20/60/200 windows and reach flapping.

Connection tests borrow four Internet scopes and then open 28 actual libp2p
resource scopes: another ordinary scope is refused, retirement restores capacity,
and double release cannot corrupt accounting. Existing hard caps and canceled
dial retirement tests remain. The real two-application message/receipt/offline
test now also verifies actual LAN connections charge the runtime's shared budget.
Its deadline and all prior message evidence/deduplication assertions remain.

No new frontend flow is added. Two scoped diagnostics are localized; lazy demo
catalogs are regenerated without changing Home/core/font assets. Native race,
lint, rebuilt browser and complete isolated gate evidence are recorded in STATE.

Focused resource/retirement races passed 1.503s; the actual two-application
integration passed 7.010s. Broader native races passed policy 1.135s, book
12.592s, Links 89.572s, command 20.428s and i18n 3.968s. The final origin/address
hardening passed book races 11.267s (policy cached), and native full lint reported
zero issues after required exported API comments were added. Maximal retry/cipher
checks passed 1.530s. Rebuilt final command/test binaries and the actual delivery
browser passed both languages/themes, 320px and axe AA with private evidence,
deduplication, focus/disclosures/drafts and lazy catalog checks intact. Both
catalogs have 1464 matching keys; the two new diagnostics remain scoped.

The complete isolated Linux gate exited 0 at staged source tree
`32aadab28d2aed4e97fd308da20c12b87b59ffbf`: formatting, zero lint issues, all
race packages (command 27.920s, app 4.836s, Events 53.885s, i18n 3.648s,
Links 83.245s, book 9.123s, policy 1.028s, Sites/server 21.527s, dashboard
4.193s), version injection, Windows/Linux/macOS zero-CGO builds, optional tray
and shipped scan. Only STATE/this evidence changed afterward. All handles
reached terminal results; exact owned baseline/final fixtures were inspected
stopped at exit 0/no OOM and removed with their internal network. Cache/log/
archive/binary/browser artifacts remain. No unchanged suite retry or weakened
gate obtained green. Native whole-suite timing acceptance remains open.

No PR, Actions, push, tag, release, publication or remote configuration change.

Still required: source-owned resolver/TLS/WSS I/O, DNS/address pinning and
admission, at most four joined SDK connections, reader/keepalive/battery/lifecycle
bounds, qualified receipt completion/replay, retention-qualified mailbox storage,
live policy/usage publication, S7 infrastructure/default approval and full B2
acceptance. No supported/running Internet, reach or milestone fact is promoted.
