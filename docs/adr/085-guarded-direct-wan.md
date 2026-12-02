# ADR-085: Guarded Direct WAN Delivery

Date: 2026-12-02. Status: scoped native/browser and complete isolated gate proof.

Signed peer records and approved seed records now reach the real TCP/QUIC
transport beyond the LAN. The standalone constructor remains LAN-only unless
its owner supplies live WAN policy. The production root supplies that policy
and shares the same destination ledger, byte allowance and ordinary connection
budget as its WSS backend. This is direct WAN delivery, not lighthouse, NAT,
relay or mailbox service implementation.

Every outgoing numeric TCP/QUIC endpoint requires an exact current introduction
and one-use address claim. Just before native dial/first QUIC write, admission
charges the existing encrypted WAN ledger. Ports and transport changes to one IP
do not create independent destination quotas. Store waits count toward the
original attempt and source expiry. Identity, source revocation, policy and
backend cleanup retain the connection's ownership throughout its lifetime.

Incoming wider-network connections additionally require an explicit contact
action in this app session, a current subject-signed source IP and the exact
authenticated libp2p identity. Accepting an invite or successfully queueing a
message grants that session choice; a new app object does not restore it from
saved contacts. Service restarts within the same app retain it. UI acceptance,
the composer and CLI help explain its duration and delivery-policy boundary.
The existing record-router owner alone refreshes the bounded ingress snapshot.
IP permission permits the initial standard handshake; final peer identity still
has to match. It confers no human verification or geographic evidence.

TCP retains the native socket through the SDK's keepalive/linger setup and wraps
it at the Upgrade boundary before Noise/multiplexing. Wrapping earlier hid
optional native methods and failed the option regression. The guard accounts
for actual encrypted reads/writes against the shared minute allowance, holds
pending reservations until native completion and honors cancellation/deadlines.
Incomplete incoming TCP handshakes share the startup allowance with other WAN
owners. Actual native pressure checks leave remote sockets open while shutdown
joins the owned reads and refunds pending tickets without releasing other owners.

QUIC keeps the maintained TLS/transport and native packet metadata. Every WAN
read/write entry point has source/byte admission; unauthorized or unfunded UDP
packets are loss, never device acknowledgements. Fully funded GSO batches retain
the native fast path. Under partial funding only complete funded segments reach
the socket, preserving ECN/IP ancillary data and ciphertext boundaries. Linux
native receives verify payloads, TTL 42 and accounting; malformed segmentation
metadata is refused. LAN traffic remains available when the WAN budget is full.

The resource manager classifies actual remote endpoints inside the same ordinary
32-slot ceiling. WSS retains its separate four-connection ceiling. A coalesced
policy wake signals owned workers without performing I/O in the caller. A drill
cancels WAN source/byte waits and joins local scopes while preserving LAN links;
its completion does not promise immediate retirement of a remote UDP endpoint.

The first complete candidate gate exposed an incoming LAN policy gap in the
unchanged SMS offline-contact test: the host kept alive for Internet delivery
could accept an unsolicited Beacon-family introduction. A new real TCP/QUIC
regression failed for both transports. Incoming, secured and upgraded LAN
admission now honor the existing Beacon-family policy. The original SMS offline
assertion remains; the signed WAN test additionally requires successful delivery
to an Internet-only receiver, preserving the distinction between the families.

Messaging selects an existing authenticated connection in the allowed path
family, without hidden dial or cross-family substitution. Direct peer and WSS
delivery form one Internet lane. The first recipient proof can update the stored
result while the slower callback remains joined; public acceptance alone is not
a device proof. Direct receive binds the authenticated author and actual family,
retains encrypted delivery evidence and produces the appropriate receipt.

Newly observed connection hints wake only matching queued zero-failure work.
This repaired the existing five-second returning-contact regression without
changing fallback periods, hard-failure backoff or recipient/message identity.
Expired display evidence stays hidden, but cannot prevent a fresh authenticated
attempt on an existing source-bound connection. The existing evidence worker
now probes both actual families without dialing or extending source authority.

Reach and peer counts use fresh per-connection evidence. A wider route with an
opaque geographic bucket is classified as Internet and reach remains Unknown.
The drill report accepts that valid empty scope without inventing geography.
Real browser checks cover the report and permission copy in both languages and
themes, at 320 px, with axe AA and inspected screenshots. The core embedded-asset
budget and existing draft/focus, private API and safety-comparison checks remain.

The routed application lab builds the production binary and exercises two real
roots over distinct private subnets. It queues before introduction, accepts
signed invites, observes Internet delivery and zero LAN peers, runs the automatic
drill, and delivers the second queued message after recovery. Both stores agree
on the two message IDs; plaintext is absent from database/WAL bytes. Defaults
are removed only in the owned namespaces and no host port is published.
`scripts/lab/README.md` records resources, exact cleanup ownership and limitations.

The clean 27e2089 baseline passed the complete isolated gate. Affected native
race suites, Linux QUIC packet/segmentation tests and production/browser flows
have scoped evidence in STATE. The corrected frozen verification tree
255fb11d1a7f2714eab0c9b67d80ae41b5874961 passed the complete unchanged gate:
format, zero lint issues, default races, version injection, Windows/Linux/macOS
zero-CGO builds, tray and shipped scan. Command passed in 509.467s, app 539.844s,
Links 205.170s, server 45.400s, dashboard 3.981s and demo 1.569s; unchanged packages
reused their passing cache. Four-CPU/six-GiB limits, counts and deadlines stayed
unchanged. The reaping fixture ran 12:03:30Z-12:14:44Z, exited 0/no OOM, was
inspected/removed and its helper joined. Its verified-empty internal network was
removed; artifacts and cache remain. The source index matched the frozen tree
without unstaged changes. Only this ADR and STATE changed afterward.

The existing multistream dependency becomes direct without a version change.
No new cryptography, protocol, public endpoint, fifth service, resource ceiling,
retry deadline or gate exclusion is introduced. Native whole-repository timing
stability, maximum hostile-load fairness, lighthouse roles/CLI, NAT/relay/mailbox
and the remaining handover milestones are still open. No milestone is ticked.
