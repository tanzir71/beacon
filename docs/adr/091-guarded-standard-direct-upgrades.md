# ADR-091: Guarded Standard Direct Connection Upgrades

Date: 2026-12-03. Status: guarded DCUtR integration implemented with a native
QUIC interoperability smoke. TCP source-port reuse, actual NAT/transport field
qualification and full B5 acceptance remain open.

Links explicitly owns the maintained libp2p hole-punch service on its existing
host and Identify service. It adds no socket, listener, discovery mechanism,
resolver, crypto or substitute coordination protocol. Coordination uses an
existing authenticated limited circuit. A failed upgrade leaves that circuit
available for ordinary application delivery.

The SDK normally starts one notification goroutine per incoming circuit and may
try arbitrary Identify addresses before coordinating. The host facade instead
lets Links' single bounded worker dispatch standard DirectConnect for an existing
inbound circuit. SDK peerstore address reads return empty; its uncoordinated
direct shortcut therefore grants no I/O. The worker waits for Identify, requires
a current source-bound circuit and signed peer record, and takes the same durable
per-peer retry receipt as normal routing. It checks only live connections, never
the address directory or a new relay. Existing request quotas also bound setup.

An initial incoming-circuit cooldown covers the first normal retry's full
30-second plus 20-percent jitter bound. Later wakes are delayed beyond the
locally persisted due time to accommodate independent remote jitter. Neither
delay can move a retry forward. A receiver independently checks its own persisted
receipt. Longer existing backoff may defer an upgrade until a later circuit;
transport optimization cannot bypass that backoff. Relayed message delivery does
not wait for optimization.

Every locally offered address must be in both the current signed self publication
and the current owned address snapshot. Numeric public TCP/QUIC candidates only
are offered in production. A source-owned observed NAT endpoint can be a signed
candidate without passing an inbound probe; its advertisement does not assert
direct or geographic reachability. Receiving SDK observations are intersected
with the final authenticated peer's exact latest signed record. DNS, different
IPs, unsigned ports, additional circuits and stale/replaced source records grant
no socket authority.

The adapter accepts only a standard forced simultaneous connect for the selected
peer. It narrows the existing exact-address authorization to the SDK-coordinated
candidates, at most one QUIC and one TCP address. The normal guarded transports
still enforce signed source claims, durable WAN destination admission, shared
socket bytes, native connection caps and per-peer serial startup. SDK retries
cannot reclaim already consumed target addresses or obtain a fresh group inside
the same operation. Existing incoming contact/public-serving permission remains
necessary at the authenticated transport boundary. No contact or human trust is
created by successful coordination.

Each operation has the unchanged ten-second setup deadline. Source, policy,
circuit or record withdrawal cancels control I/O and any in-progress direct dial.
The adapter retains the request/peer registration until its SDK caller actually
returns; a late callback cannot retire a later attempt for the same peer. Control
streams are separately owned through native Close/Reset, including a graceful
close waiting on byte allowance. Run shutdown resets owned streams, closes the
SDK and joins native owners. A handed-off direct connection has its own signed
record lifetime, independently of the short coordination operation.

After a direct authenticated connection is established, Links refreshes the
ordinary Beacon greeting. Only a successful application ACK resets retry
progression. SDK native success counters are separate from message delivery
evidence. Existing family-specific application streams now prefer a direct
connection within the requested family before a limited circuit; no replacement
dial or cross-family substitution is allowed.

The private API/CLI exposes connection_upgrades with installed-protocol
availability, currently owned setup count and aggregate transport attempt,
successful and refusal counters. Availability is not a reachability claim. The
public lighthouse role choices remain separate. Both help catalogs and the
labelled demo describe direct connection assistance without claiming mailbox or
router mapping support.

The focused smoke uses a real Beacon relay, a guarded Beacon QUIC client and an
ordinary maintained SDK peer. It first proves a limited coordination connection,
then performs actual standard DCUtR/QUIC and Beacon payload/ACK over the resulting
direct connection. An unsigned numeric endpoint offered alongside a DNS name
receives zero packets; the actual encrypted book refuses a second immediate
retry. Status does not claim a public serving role. Native owners join on cleanup.
Only this fixture accepts private candidate addresses and omits the initial
cooldown: the SDK peer has no prior Beacon attempt to cool down. It still obtains
a real current persisted receipt; no production source, socket or retry guard is
bypassed. This is protocol interoperability evidence, not a hardware NAT result.

The existing relay withdrawal/stalled-direct smoke and actual independent-role
API/CLI flow remain focused companion checks. No full gate, race/fuzz matrix,
external NAT lab, public endpoint, PR, push, tag, release or publication is used.
Real TCP source-port reuse, production cooldown timing, WAN/NAT direct ratios,
router mapping consent, mailbox and the prior observation burst-budget issue
remain required before the full handover can be considered complete.
