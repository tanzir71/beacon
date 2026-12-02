# ADR-087: Guarded Standard Address Observation

Date: 2026-12-02. Status: local implementation checkpoint; burst/pressure and full
B5 acceptance remain open. The owner now requests minimal smoke checks only.

Links owns libp2p Identify and AutoNAT v2 from the pinned maintained SDK. There
is no custom reachability protocol, nonce or cryptography. An ordinary node can
check its addresses through a current subject-signed or explicitly approved
observation introduction. Serving other nodes requires separate, specifically
confirmed observation permission in the current app session. Rendezvous and
observation can coexist; withdrawing either revokes the old shared native epoch
and joins it before the remaining role is installed. No consent is saved.

The actual Run owns the SDK, bounded Identify subscription and one check worker.
Identify reports are unverified claims. The owner accepts one only on its exact
live outgoing connection, with current source authority and a numeric public
address. Candidate addresses come from owned listeners and the observed address
only when the connection uses that listening transport/socket. Ephemeral TCP
source ports are excluded. Listener changes recompute candidates for the signed
self publication. Merely publishing a candidate does not verify it.

Before the SDK requests a callback, the client registers its current signed self
record using the existing authenticated record protocol. The temporary callback
allowance is then bound to the exact request connection's introduced server
identity, IP, live source and probe context. A different identity, IP or retired
source cannot borrow it, and it never enters the personal-contact map. TCP
pending reads, pre-TLS QUIC packets and secured connection admission use that
same allowance. The SDK validates its own nonce on the callback stream.

The SDK server requires a separate callback host. That child has no listener,
resolver or bootstrap and uses the installation identity, a separately bounded
peerstore and the primary host's borrowed resource manager. SDK cleanup cannot
erase primary peer addresses or close the primary manager. Its guarded handler
admits one request at a time, reads only the exact authenticated subject's
encrypted stored record, verifies its signature/binding/expiry and permits only
signed callback addresses on the actual requester IP. Unsigned ports and
different-IP amplification requests are refused before dialing.

The child reserves the existing durable signed-record attempt and uses the
ordinary guarded native transport. NewStream permits only the SDK's callback
protocol on an already established connection. It shares destination, startup,
connection, request, resource-memory and encrypted socket-byte limits with the
rest of the application. Actual callback provenance appears in the root network
snapshot. Only actual read-back bytes qualify server-side retry success; the
SDK's successful socket return alone does not. The client can independently
verify the address from a valid callback nonce. A queued stream close must stop
its cancellation watch before the request context is canceled, or a late reset
can discard the response. Child work joins before the primary manager closes.

Observation-only WAN registration serves just the server's self record. It
does not expose other registered clients. LAN directory behavior remains under
its existing boundary. Neither public role grants human comparison, personal
message reception or permission to expose a site. Source changes, withdrawal,
WAN policy and exact Run shutdown remain effective at native I/O boundaries.

The private API, CLI and lazy Network card distinguish requested roles from
actually installed roles and the held 512/32 profile. Each role needs its own
fresh consent; stopping one retains the other. The legacy singular API role
identifier remains rendezvous; roles/active_roles are authoritative. The local
address card distinguishes the unverified Identify report from current checked
address evidence. Positive evidence expires after one minute or when its source
is revoked. This never upgrades geographic Internet/country reach, establishes
NAT topology or claims a message was delivered. The SDK's two-minute per-server
throttle is retained, so expired or resource-limited evidence can remain unknown.

Candidate order is independent of native listener enumeration: QUIC is preferred
and at least one TCP candidate is retained when available, within the four-address
limit. Since the SDK checks one selected address per call, a failed admitted
check advances the next scheduled call instead of retrying the same first
candidate forever. SDK throttling/no-peer results consume no candidate, and a
verified candidate remains preferred until its live connection or address set
changes. The schedule is Run-local and makes no extra protocol requests. It does
not shorten the SDK throttle or qualify burst behavior.

Production diagnostics exposed real shared-byte pressure. One diagnostic pass
left only 601 of 59,000 bytes; a subsequent burst exhausted the window before
the second callback's Identify exchange. A failing-first real Contacts-owner
regression showed duplicate self registration by the record worker and address
check. A bounded coalescer now shares one in-flight/successful exchange for the
same publication revision, cursor and live authenticated connection during the
existing 15-second refresh interval. New publications, canceled callers,
withdrawn authority, replacement connections and expired entries cannot borrow
that registration. This saves traffic but does not qualify burst throughput:
the final-source observation6 burst still failed at 58,978 bytes. Keep that
failure and the SDK throttle limitation open; a paced recovery pass is separate
evidence and must not be presented as its repair.

Native tests cover exact signed/unsigned TCP and QUIC callbacks, old-epoch
refusal, real Contacts ownership with two clients, source isolation among
multiple server addresses, withdrawal, private-message separation, shared
budgets and changed self publications. The production lab runs actual binaries
on owned isolated public-looking /24s, with no external default routes,
masquerading, host ports or test-only SDK address allowances. It is software
integration evidence, not external Internet, NAT, ISP or physical-device proof.
Detailed run names and current acceptance gaps are recorded in STATE.md.

The final candidate passed formatting, lint and several complete package race
runs before the owner requested that extensive testing stop. The remaining full
gate was canceled and its owned fixture cleaned up; it is not recorded as a
complete pass. Subsequent implementation uses minimal smoke checks. This changes
the work's verification policy, not the meaning of unverified field, burst or
release requirements.
