# ADR-061: Events-Owned Bounded WSS Client

Date: 2026-11-26. Status: source-bound client primitive implemented and locally
exercised with real Events stores. It is not installed in the application runtime.
Internet supported/running stays false; full B2/I6/I7/S7 remain incomplete.

## SDK Protocol and Owned Lifecycle

Reuse the selected fiatjaf.com/nostr event/envelope codecs, signature validation,
NIP-42 auth-event helper and the same installation signer. Events/NIP-17/NIP-44/
NIP-59 encryption, event IDs and receipt validation are unchanged. No SDK, shared
module-cache file, maintained-source hash or cryptographic construction changes.

Events owns a small protocol adapter around the already-selected coder/websocket
connection. The SDK Relay implementation's default 33 MB reads, 64-entry queues,
per-event dispatch workers and fixed 19-second keepalive do not meet this owner's
resource/lifecycle contract. Its codecs and cryptography can be reused without
starting those loops. The existing SDK Relay and S2 tests remain unchanged.

NewInternetClient allocates configuration only. One Run consumes exactly one live
signed route through ADR-059/060's guarded transport and long source context.
Pass the exact signed WSS URL directly to the WebSocket library; never normalize
meaningful path slashes or learn endpoint URLs from server input. Only after that
library validates the whole HTTP/WebSocket upgrade may HandshakeSucceeded reset
the current durable retry's progression. It never brings its due time forward or
proves message arrival. Failed/partial HTTP upgrades cannot call that hook.

One reader and the caller-owned Run loop handle the connection. A fixed eight-
entry incoming queue and two pending replies bound packet/auth work; user
publication is single-flight. Require valid UTF-8 JSON text, a 64 KiB frame bound,
no compression, canonical IDs and SDK signatures before queueing private kind-1059
events addressed to this identity. Each queued event is at most the existing
32 KiB payload limit. No per-frame goroutine, unbounded callback map, endpoint
crawl, raw payload logging or alternate dial path is introduced.

Use one exact private subscription with a 200-result initial query. Live input
is also checked for its subscription ID, kind and exact recipient. This is not
complete historical pagination, retention proof or a mailbox implementation.
EOSE alone cannot prove those properties. The receiver callback is bounded by a
two-second owned operation context and must honor it and commit before returning.

At most one bounded NIP-42 challenge is signed per connection using the SDK helper
and exact route URL. Auth control and user publication can each await one matching
OK. One initial auth-required subscription close may precede auth/re-subscription;
a missing challenge times out. Repeated/oversized challenges and repeated closes
fail closed. Other closure reasons for this subscription and malformed protocol
input also fail closed; unrelated subscription identifiers confer no authority.

Run stop/source expiry/disable/replacement closes the actual socket, cancels all
operations, joins its reader and publications and only then permits another Run.
The policy invocation owner MUST cancel it on mode changes. Network reader and
callback panics are contained by that connection owner. A caller-provided idle/
battery predicate gates initiated pings. Timers use new 25–30 second jitter for
each interval and are stopped on exit; no actual OS battery monitor is claimed.

## Acceptance and Privacy

Publish accepts only a bounded canonical SDK-signed gift wrap matching the supplied
recipient. A matching positive relay OK sets Accepted only. Wrong event IDs,
negative OK, cancellation and disconnection cannot claim acceptance, and this
client NEVER sets Acknowledged. Delivery continues to require an authenticated
recipient-signed receipt committed by the sender's existing receive boundary.
Public publication cannot retire the recipient's durable receipt return.

The runtime scheduler, policy invocation ownership and OS idle/battery observation
are still required before this primitive becomes an application backend. It must
reuse the same runtime connection/payload counters as LAN. Defaults remain empty
and no approved endpoint can enable an unsupported application capability.

## Dependency Metadata

Promote the already-selected github.com/coder/websocket v1.8.13 from indirect to
direct use; the module/version graph and go.sum remain unchanged. Its local
go.mod declares Go 1.19 and LICENSE.txt is ISC. The root remains Go 1.26.0. Direct
graph entries become 19 including the main module, matching STATE's convention.
No new module version or maintained SDK source is added.

## Verification and Remaining Work

Tests failed first on the missing client and keepalive APIs. External composition
tests use a test-only transport export compiled solely into the internet test
package variant. Application builds have no fixture trust/private-address option.
Every actual fixture connection still consumes signed approvals, durable retry,
destination/connection/payload admission, TLS verification and exact URL checks.

Two real encrypted Events stores exchange a message and signed recipient receipt
over guarded TLS/WSS using their real retry workers. Duplicate live arrivals yield
one chat row; first Internet confirmation is authenticated, and the receiver's
return remains pending after public OK. Separate tests cover SDK auth with exact
URL/identity, wrong/negative acknowledgements, source revocation, blocked policy,
concurrent offers, pending-publication joins, malformed/binary/oversized input,
queue overflow, repeated/missing auth and an actual scheduled keepalive. The live
timer test observes one ping in the permitted window and none for idle/battery.

Broader native races passed Events 44.575s, guarded transport 44.685s, policy
1.056s, book 14.374s and command 21.010s. Native scoped lint reports zero issues;
the local G404 annotation covers non-secret timer scheduling only. No frontend,
catalog, status, default endpoint, go.sum or maintained SDK source changed.

Complete isolated Linux gate passed at source tree
`2a018ae82ae2b6da2b1419c9b21895684dab7cfd`: formatting, zero lint issues, default
race scheduling (Events 73.685s, transport 47.161s, policy 1.053s, book 19.393s,
Links 99.759s, command 23.450s), version injection, all three zero-CGO builds,
tray and shipped scan. Only STATE/this evidence changed afterward. All handles
reached terminal results; both owned fixtures were inspected stopped at exit
0/no OOM and removed with their internal network. Logs/cache/source/graph artifacts
remain. No unchanged suite retry or weakened check obtained green. The separate
native whole-suite timing blocker and every unticked milestone remain open.
No PR, Actions, push, tag, release, publication or remote configuration change.

Still required: bounded four-source runtime scheduling; policy-change cancellation
and OS idle/battery ownership; exact historical reconciliation/pagination and
qualified receipt-return completion/replay; S7 retention/default-list human approval;
macOS offline native transport/proof; truthful actual usage/reach publication and
full blocked/open/adversarial B2/I6/I7 acceptance. No milestone is closed here.
