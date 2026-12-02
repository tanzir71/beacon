# ADR-093: Session-Controlled Router Mapping

Date: 2026-12-03. Status: implemented with focused native wire, lifecycle,
application/command and 320px browser smokes. Real routers, SSDP interoperability,
IPv6, other native platforms and external reachability remain unqualified.

Router access has its own in-memory permission. It is off in a fresh app session
and requires an explicit confirmed action. It neither enables a lighthouse role
nor borrows the 512-connection profile. No configuration is saved. The root
transport worker watches both independent permission generations, cancels and
joins its former Run before replacing it, and keeps Contacts and Events alive.
An old captured grant cannot use a later confirmation.

The Links Run owns the mapping worker, device client and lease table. It requests
at most four entries for concrete IPv4 TCP/QUIC listeners actually owned by that
Run. UI/site HTTP ports, received peer addresses and arbitrary user ports cannot
become mapping authority. Permission does no work by itself: native transport
and current wider-network policy are also required. Pausing immediately hides
publication candidates, removes owned entries and stops renewal. Resuming can
renew under the same live session permission.
Policy refresh also cancels an in-flight discovery or renewal context, without
canceling the independent bounded removal calls. The synchronous NAT-PMP RPC
still joins within its at-most-200ms timeout.

The default backend reads the kernel's selected private IPv4 gateway/source and
requires both on the same active interface with an actual matching listener.
It tries NAT-PMP's external-address request, then bounded standard IGD SSDP
searches. These are local operations without DNS, public probes, bootstrap
hosts, DHT, route changes or background crawling. Discovery is bounded to eight
seconds; failed discovery retries after five minutes.

Use already-pinned go-nat-pmp v1.1.0 (Apache-2.0, Go 1.21) and goupnp v1.3.1
(BSD-3-Clause, Go 1.14). They become direct dependencies without a new version,
module-graph node or go.sum change. Shared connection allowance covers owned
native sockets. The root Go floor stays 1.26.0. No protocol or crypto fork.

NAT-PMP operations use synchronous maintained-client calls with at most one
datagram per RPC before retransmission, at most 200ms total timeout and no
detached call. Standard deletion uses zero lifetime and requested external port,
scoped to this device/client protocol/internal port. UPnP uses generated SOAP
clients with an owned HTTP transport. Description, URLBase and control URLs
must use HTTP and the exact selected numeric gateway. Proxies, redirects and
compression are disabled; headers are capped at 8 KiB and response bodies at
64 KiB before SDK parsing. SSDP uses the selected interface and multicast TTL 1,
one datagram per IGD target, at most 16 received packets per search, 4096 bytes
per packet and four accepted same-gateway responses. No ssdp:all or recursive
crawling. HTTP close joins pending dials and closes every owned socket.

Leases are finite, at most 60 seconds, honoring shorter acknowledged expiry.
Permanent-only UPnP remains unavailable. UPnP rows must match this owner's random
description and exact internal IP/port before renewal or deletion. Foreign rows
are never overwritten/deleted. Uncertain mutation results retain attempted
leases for bounded cleanup and remain unpublished. Only confirmed unexpired
entries for live listeners and the current grant/policy enter bounded address
publication. Router acknowledgement is not external reachability or message ACK.

Stopping closes the former peer listeners, joins the worker, attempts deletion
within bounded deadlines and closes owned device resources before a new Run.
If the router cannot acknowledge removal, finite expiry remains the boundary;
the former Run cannot serve its old listeners while cleanup waits. No permanent
entry or future-session re-enablement is requested.

The private operator API exposes GET/HEAD status and POST start/stop under
/_beacon/api/network/router. Public reads/mutations return no-store 403. Fresh
mutation nonces and strict JSON fields remain mandatory; start accepts only
confirmed:true and no custom ports. CLI: `beacon network router status`,
`beacon network router start --confirm router`, `beacon network router stop`.
The lazy Network view has a separate card, fresh unchecked consent, actual owner
counts and English/bn-Latn copy. Assets and the labelled static demo are updated.

Focused evidence only:

- TestSessionNATPMPWireSmoke and TestSessionUPnPWireSmoke: actual maintained
  clients against controlled loopback UDP/HTTP routers, create/renew/delete,
  shorter expiry, old-grant and foreign-ownership refusal; 0.053s.
- TestRouterMappingOwnerLifecycleSmoke: actual native TCP/QUIC listeners,
  default-off, confirmed publication, policy pause/resume, revocation, old epoch
  isolation, in-flight renewal cancellation, cleanup/join and ordinary connection
  ceiling; 0.127s.
- TestRouterCommandActualSessionSmoke: real command-owned app, operator API,
  root restart/join, only gateway replaced; exact consent, actual listener
  entries, no public access, separate serving role, cleanup, unchanged config;
  0.425s. TestRouterMutationConsentSmoke rejects missing/false/duplicate consent,
  arbitrary ports and absent CSRF before owner calls; 0.035s.
- Existing independent lighthouse-role smoke still passes; 0.710s.
- router.smoke.browser.cjs: one English/dark 320px flow with a simulated gateway,
  fresh consent, two entries, start/stop, no overflow/page errors, joined cleanup
  and unchanged config. Rendered active card inspected. Brand lint: zero errors;
  six key-capitalization heuristic warnings, unrelated to visible uppercase copy.

No full gate, race/fuzz/browser matrix, actual user router mutation, external NAT
lab, public endpoint, PR, push, Actions, tag or release. Full B5, mailbox,
field/platform proof and the remaining handover stay open.
