# ADR-059: Guarded DNS and TLS I/O

Date: 2026-11-26. Status: transport boundary implemented and locally exercised.
It is not installed as an Events/Nostr backend. Internet supported/running stays
false; B2 and full I6/I7 acceptance remain open. This extends ADR-057/058.

## Exact Source and Actual I/O

`internal/links/internet.New` allocates no network, store, clock or goroutine work.
Its caller supplies the local source owner, the SAME connection budget used by
LAN, one payload budget retained across service restarts, and the current policy
predicate. Each Client must belong to a policy invocation context that is cancelled
on policy changes and service stop. A predicate alone is not idle-socket revocation.

A Client validates the full live signed source before exposing a route-bound
standard HTTP client. It admits one HTTP upgrade attempt for exactly the HTTPS
equivalent of the approved WSS URL, including meaningful trailing path slashes.
Changed URLs, non-upgrades, other methods, HTTP credentials/cookies and redirects
are refused. No proxy or ordinary HTTP dialer is installed. There is no default
endpoint, endpoint learning, crawler, implicit URL fallback or public test traffic.

Commit the durable origin retry BEFORE DNS. The owned resolver uses the existing
golang.org/x/net/dns/dnsmessage codec to query the absolute approved hostname only,
with search-suffix expansion suppressed. Every UDP/TCP resolver socket rechecks
the source/current attempt, current policy and
shared capacity before actual numeric I/O. Linux's bounded /etc/resolv.conf supplies
at most three numeric DNS servers; a server reply or signed list cannot supply one.
No implicit fallback server, search domain or remote lookup of DNS servers exists.
Windows/macOS configured-DNS ownership remains blocked with their verifier work.
Each attempt admits at most eight resolver sockets, including TCP fallback, with one
shared counter across reservation copies. Each DNS socket has a one-second deadline
inside the ten-second attempt; TCP DNS messages are capped at 8,192 bytes, UDP at
512 bytes without EDNS, and local resolver configuration at 64 KiB. Bind response
ID, question name/type/class and opcode, bound CNAME chains, and reject loops.
An incomplete alias answer cannot trigger a new hostname lookup. DNS cannot
continue after endpoint selection or the ten-second admission window.
Configured DNS destinations count
in the same encrypted rolling WAN ledger; private/loopback DNS counts conservatively.
Link-local DNS cannot be a WAN destination, but still consumes socket/payload caps.

Accept at most eight resolved addresses, canonicalize IPv4 aliases and refuse an
answer set containing private, loopback, link-local, multicast, unspecified, scoped
or locally assigned endpoints. A signed local declaration alone cannot authorize
private endpoint access. Select one IP deterministically and pin the actual TCP
socket to it; there is no hidden family fallback or second lookup. The endpoint
grant/consume stages charge and recheck the exact source/URL/IP immediately before
I/O. Acquire the Internet slot AFTER DNS, avoiding a reserved-slot/DNS deadlock.

TLS uses the standard Go TLS 1.3 client, normal certificate/hostname verification,
HTTP/1.1 ALPN, no HTTP/2, proxy, fingerprint customization or insecure-verification
escape. The whole attempt, DNS, dial and TLS phases have bounded owned contexts.
The upgraded socket belongs to the long source/policy context and survives release
of the short HTTP handshake context. Failure/source revocation closes the backend.
Each Close joins request, dial and resolver callbacks before reporting cleanup;
capacity is released only by actual backend close. UDP datagrams and standard TCP
DNS framing are distinct; neither uses a hidden resolver socket path.

## Offline Certificate Verification

Do not silently use a platform verifier that can dial outside the policy boundary.
The installed Go Windows verifier calls CertGetCertificateChain without its cache-
only flags. Microsoft documents possible issuer/CTL/root retrieval and separate
cache-only requirements for chain building and revocation:
https://learn.microsoft.com/en-us/windows/win32/api/wincrypt/nf-wincrypt-certgetcertificatechain

Linux uses Go's offline verifier with a file-backed system root pool. The default
Windows/macOS path currently FAILS CLOSED before DNS. A native cache-only verifier
and corresponding offline/no-network proof are required before those platforms
can enable this consumer. Do not bypass that gap with insecure TLS, a copied trust
policy, host trust changes, or automatic certificate downloads. Tests use an
explicit local fixture trust pool through unexported hooks only; no configuration,
environment or exported option can grant that access in the product.

## Payload Capacity and Lifetimes

One policy TrafficBudget admits at most 59,000 socket payload bytes in a conservative
61-second rolling window, shared by DNS and encrypted TLS records in both directions.
Reads/writes use bounded 2,048-byte chunks and fail closed on exhaustion. An unfinished
I/O reservation NEVER expires; completion records transferred bytes at completion
time and refunds only unused bytes once. Long blocked reads, rollback, repeated
cleanup or replacing a Client cannot refill the shared allowance. This is a payload
bound, not a claim about TCP/IP overhead, idle wire bandwidth or full I7 completion.
It currently covers all traffic rather than granting an active-transfer bypass.

Book source/permit methods now distinguish the short database-operation context
from the connection lifetime. Contacts links both to the SAME Run invocation,
releases the bounded operation slot after the store call and promptly cancels
leases on Run stop, even while it waits to join another outstanding operation.
Source expiry/disable/replacement/store close still revokes the long lease.

## Verification and Remaining Work

Tests failed first on the missing transport/admission APIs. Real local UDP DNS,
truncated UDP-to-TCP fallback, trusted TLS 1.3 and an actual WebSocket upgrade/echo
exercise the boundary. Tests cover exact absolute names and paths, private/rebound
answers, policy/source changes during lookup, close during pending DNS, origin
retry before second resolution, certificate rejection, blocked policy, changed
URLs, real four-socket admission/fifth refusal, redirects, actual socket cleanup,
the shared payload ceiling and long-read accounting. Book tests exercise source,
attempt expiry, DNS quota sharing, literal-IP DNS refusal and durable destination
charging. Contacts tests prove short-operation release and Run-stop cancellation
before outstanding operations finish. No public fixture publication occurs.

The first DNS run caught a resolver cleanup race; joining callback operations fixes
the leaked auxiliary slot. Bind the fixture's TCP socket before choosing the same
UDP port, avoiding Windows TCP excluded ranges. All original product test deadlines,
resource limits, gate scheduling and acceptance assertions remain unchanged.

The first full source gate passed, then source review found Go's RFC 6724 sorter
calls DialUDP directly for address route probes. Go documents that these send no
packets, but their sockets still bypass shared capacity and source classification.
The final implementation therefore uses bounded DNS messages with explicit socket
ownership, not net.Resolver IP lookup or its address sorter. Parser/configuration
regressions failed before that replacement, and a new source gate validates it.

Still required: native offline verifier support; runtime/Events Nostr client wiring;
bounded SDK frames, readers, keepalive jitter/battery policy and joined lifecycle;
qualified recipient receipt completion/replay and retention-qualified mailbox storage;
S7/default-list human approval; live usage presentation and blocked/open adversarial
wire/traffic proof. This transport alone enables none of those capabilities.

Final validation: source tree `35904004ad81f1c30893992e439f277774f1c80d` passed
the complete isolated Linux gate: formatting, zero lint issues, default race
packages (Internet transport 3.457s, policy 1.019s, book 7.930s, Links 83.766s,
command 22.344s), version injection, all three zero-CGO builds, tray and shipped
scan. The preceding replacement snapshot stopped on one gofmt alignment; only
that formatting was repaired before this run. Native transport races passed
4.558s and two ten-second/two-worker fuzz runs passed 30,409 DNS reply inputs
and 22,650 resolver configurations. Other native evidence is in STATE. Catalogs
have 1465 matching keys; only the new scoped diagnostic/demo copy changed.

All handles reached terminal results. Four exact owned stopped containers
(three exit 0, one recorded format-stop exit 1; no OOM) and their internal
network were inspected and removed; cache/log/source artifacts remain.
Only STATE/this evidence changed after the validated source snapshot. Native
whole-suite timing acceptance and all unticked milestones remain open. No PR,
Actions, push, tag, release, publication or remote configuration change.
