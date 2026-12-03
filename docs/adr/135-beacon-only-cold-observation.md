# ADR-135: Beacon-Only Cold Observation Bootstrap

Status: approved-v3 cold observation implemented; wider circuit, role/callback,
NAT/platform/field and release integration remain open.
Date: 2026-12-03
Scope: B2/B5/B6, I5/I6/I7/I8/I11; handover section 6.12; continues ADR-134.

## Obtain the first observation without Internet delivery

The outgoing Beacon classifier required an independently live observer. On a
cold Beacon-only start no such observer existed, so even an explicitly approved
domestic observation lighthouse could not connect. Enabling Internet first was
an inappropriate dependency for Beacon startup.

Sealed v3 metadata now permits a bounded observation phase for its exact original
approved list/digest, introduced numeric endpoint and observation-role public key.
The entry must claim domestic/provider scope, but that claim alone does not
establish the client's audience or grant application use. The original SDK-verified
seed receipt, expected secured identity, one-use address authorization, approval
epoch, persisted backoff and shared physical resource/destination/byte limits
remain mandatory. A subject-signed role or forged inspection copy cannot grant
this phase. A service without a configured wider-policy callback stays LAN-only.

The existing seed worker and transport own the attempt. Its original window is
at most the existing ten-second request bound or earlier list expiry. The current
approval/source and service lifetimes can cancel it immediately. No default host,
DNS lookup, discovery worker, extra probe or retry loop is added.

## Separate control ownership from application permission

While unqualified, the admitted socket can carry standard SDK connection control,
including Identify. The normal introduction waits on that existing Identify owner
within its original request context. Peer readiness and the Beacon answer are not
published until the exact live observer, signed audience, secured target and local
socket establish current domestic/provider scope.

Private messages/sites, peer-record exchange, role selection, spoken invites and
mailbox application use keep their independent policy checks. An unqualified
observation source cannot supply those paths, including when a cached valid
subject record claims additional roles. Mailbox selection and its post-negotiation
write boundary now explicitly require an application-admitted route. QUIC also
requires the actual socket IP after secured handoff, so another UDP socket cannot
borrow the source.

Qualification stops the short dependency watches; the existing live source and
topology policy then own continued use. The original short timer cannot expire a
successfully qualified source, and later loss of proof cannot restart that window.
Cautious mode can obtain observation control but still cannot send or receive
ordinary private traffic directly. All off-link sockets remain physically counted.

## Publish real owned candidates and admit provider-internal evidence

The first actual cold-start smoke established Country but private reception
failed because the self record still contained only loopback. The old candidate
publication began only inside the Internet-enabled AutoNAT client.

An SDK Identify answer from the exact current approved observer and signed
audience can now supply the existing candidate logic, including provider-internal
addresses. Unapproved private observations remain rejected. Current domestic/
provider proof wakes the existing publication owner; candidates still require
actual owned listening sockets. Translated endpoints require the observed
connection to use such a socket, preserving the ephemeral-TCP-port refusal.
Candidates do not assert AutoNAT reachability, open another listener or install a
router mapping. Expired/withdrawn wider proof cannot continue their publication.

## Focused evidence and remaining work

Actual TCP and QUIC fixtures start the client with Internet permission always
false, use real curator signatures/approval, SDK security and Identify, publish
the actual owned candidate, and deliver a private payload over Beacon after the
recipient imports that current signed record with explicit session consent.
The Internet lane is refused and original dial/accounting ownership is retained.
A cautious case gets Country evidence while refusing direct private delivery.
The cold tests use the production private-address path without the old fixture
exception.

A mismatched audience stays unqualified even with additional curator and cached
subject-signed mailbox/relay/rendezvous claims. It cannot select an application
route, exchange records, deliver privately or produce positive peer/reach evidence;
its original deadline is bounded and real approval withdrawal joins native cleanup.
Exact metadata checks also reject a different approval and withdrawn bootstrap.

Focused cold/incoming/established/source/metadata smokes passed in 1.267s/0.069s.
Final cold/LAN-only/no-introduction checks passed in 0.776s. Existing ordinary and
mailbox-only native session smokes passed in 7.855s. No full gate or broad matrix ran.

These fixtures qualify the cold client against an explicitly enabled observation
lighthouse, not all Beacon-only server/callback roles, relayed destinations,
different-network NATs or public deployment. Circuit topology, remaining role/
AutoNAT callback policy, broader GP-5/GP-8/S7/defaults, desktop/install, field and
release requirements remain in the full goal. No milestone/shipped ID is promoted.
No Actions, push, tag, signing, release, publication or remote config occurred.
