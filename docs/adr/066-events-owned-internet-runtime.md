# ADR-066: Events-Owned Internet Runtime

Date: 2026-11-26. Status: optional direct Internet runtime implemented;
retention/default approval and broader qualification remain open.

## Ownership and Capability

Install the existing guarded WSS client as an Events-owned resource, within the
same four-service application. Constructors copy configuration and allocate only
local state; they query no book, open no message database, read no roots, start
no worker and dial nothing. Run starts the controller after the encrypted store
is initialized. Cancellation joins its clients, readers, history requests and
publishers before the store closes or another Events invocation can start.
Unexpected controller failure cancels Events and returns its error to the
existing service supervisor. An individual source failure retires that source
without stopping local messaging.

InternetStatus distinguishes installed support, active workers including those
retiring, connected private readers and completed retained-set snapshots.
Attempts counts source worker starts, not physical sockets or wire bytes. The
capability probe does no I/O. Windows and Linux have the existing offline native
trust/DNS implementations; macOS remains unsupported by default. Test-only
explicit roots do not add a shipped override. Dashboard path facts use this
actual owner. Running means connected, never retention or device delivery.

This installs optional direct delivery using explicitly reviewed custom signed
sources. It does not approve a default list, qualify a public retention service,
implement a mailbox contract, or change landing/status milestone flags. Defaults
remain empty. S7 human approval and retention qualification stay open. Cautious,
Beacon-only and mailbox-only policies cannot use this direct Internet lane.

## Source Scheduling and Admission

One controller owns at most four source workers, including workers whose cleanup
is still pending. It cannot replace a URL until that worker's complete Run has
returned. Exact URLs are deduplicated across signed lists; list key, digest and
expiry identify the selected proof. The guarded transport still enforces the
sealed introduction, current approval epoch and policy at actual I/O.

Use independent bounded Internet source hints so LAN routing cannot consume its
notifications. Refresh on hints, policy changes, worker completion and at most a
minute between successful scans. One one-second local timer also catches policy
changes without probes. Expiry and source leases remain enforced independently
of that timer. If reading approvals fails, preserve only already-authorized live
leases, start no new source from cached routes, and retry the local read. Contacts
shutdown or approval revocation cancels the exact live leases immediately.

Round-robin selection uses the existing maximum of 256 signed candidates.
InternetRetryAt reads the encrypted origin schedule without reserving a dial,
advancing its clock or changing approval. Only the transport's actual upgrade
reserves an attempt before DNS/socket I/O. List changes, delivery-mode changes
and Events restarts cannot reset that durable schedule. A bounded one-second
local cooldown prevents loops on failures before a reservation can be made.

The app supplies its shared connection budget and one shared Internet traffic
budget, retained across Links and Events restarts. Keep 32 total/four Internet
sockets, 59,000 payload bytes in the conservative 61-second window, original
destination quotas, retry progression, parser/frame/packet limits and database
ceilings. This adds no discovery, crawling, default host or alternate dialer.

## Delivery and Recovery

Events adds its installed Internet lane to the existing logical path validation,
policy selection and evidence worker. Duplicate injected Internet lanes are
still ambiguous and rejected. The ordinary and receipt/terminal retry workers
recognize owned lanes even when no external callback was installed.

One aggregate publication at a time offers independent packet copies to every
ready source, up to four, and joins every result. The existing per-client
two-second operation bounds remain. Any matching positive public OK is Accepted
only. Device Delivered still needs an authenticated recipient receipt; mailbox
state requires its own qualified contract. An empty approved set records an
unavailable installed lane and creates no Internet attempt.

Every History client captures the exact Events invocation before connecting,
without holding an operation slot over network I/O. Reads, recovery snapshots,
admission snapshots and receive commits reject a replacement store invocation.
Store cancellation also cancels that source connection.

Committed capacity releases broadcast by closing and replacing a generation
channel. Every source can observe the same release; a long query cannot consume
another source's wake or miss a changed generation. Stale/no-op acknowledgements
and rollbacks emit no release. Deferred recovery waits for its existing query
owner, remains bounded, and wakes even when keepalives are suppressed. Initial
EOSE must still enable history before a capacity wake can start reconciliation.

No actual OS idle/battery monitor is supplied yet. Unknown state conservatively
suppresses keepalives. Implement that owner and qualify sustained backlog,
snapshot/request pacing and fairness separately, preserving operation deadlines.

## Evidence and Remaining Work

The constructor test first failed on the absent runtime API. Native tests verify
post-commit broadcast generations, stale-scope refusal, read-only retry schedules,
four actual guarded TLS/WSS sources, source revocation, policy shutdown, socket
joins, fresh-proof re-enabling and retry survival across Events restarts.

An automatic two-store test exposed retry workers skipping the newly owned lane;
their delivery-presence check now includes it. A separate fixture correction gives
each installation its own approval/retry book. The final native automatic
message/receipt/terminal exchange passed in 5.203s, with public acceptance leaving
the sender queued until authenticated device proof. The real-application LAN and
offline-recovery test passed natively in 6.327s after adding explicit unavailable
Internet evidence assertions; its existing acknowledgement checks remain.

The full isolated race run verified Events (86.305s), Links (92.845s), address book
(19.492s) and Internet transport (229.024s). The latter includes a real 60-second
empty-approved-set runtime with zero worker starts, sockets or socket-byte use,
and a full 256-return queue whose authenticated local capacity release wakes
deferred WSS recovery without a keepalive or caller Reconcile. That whole run
failed its old single-path application assertion; the final gate includes the
corrected explicit two-lane expectation. The first gate attempt also
required renaming a variable that shadowed Go's copy builtin. No unchanged failing
gate retry, weaker assertion/deadline or resource/scheduling change obtained green.

The final complete isolated Linux gate passed at source tree
ed771cf2630f5ac1be3114f88323ee60baa1da83: format, zero lint issues, default race
packages (command 24.191s, i18n 2.457s, server 15.202s, dashboard 3.220s; unchanged
successful packages cached), version injection, Windows/Linux/macOS zero-CGO
builds, tray and shipped scan. Only STATE and this evidence document changed
afterward. Whole gates ran sequentially with the original default package
concurrency, four-CPU/six-GiB fixture caps, deadlines and assertions. Baseline and
final fixtures exited 0; the two failed attempts exited 1, all without OOM. The
four exact owned containers and their sole internal network were inspected and
removed after terminal results; logs/archives/caches remain as beacon-runtime67-*.

Native whole-suite timing acceptance remains tracked separately. macOS native
trust/DNS proof, OS idle/battery ownership, sustained pressure/fairness and wire
measurement, S7 approval/retention and full B2/I6/I7 remain open. No module, SDK
source, cryptographic construction, endpoint default, fifth service, Actions,
push, PR, tag, release, publication or remote configuration change is included.
