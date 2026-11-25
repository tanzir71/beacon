# ADR-020: Authenticated LAN Event Links

Status: accepted for the scoped B1 transport implementation, 2026-11-25.

## Context

Handover sections 6, S1 and B1 require real local peer links with no external
dependency, a persisted installation identity, honest peer evidence, bounded
resource use, and independent service lifetime. ADR-019 established that the
same secp256k1 installation key serves Nostr and libp2p authentication.

This initial decision covers transport, not the whole B1 milestone. It does not
replace `internal/links/discovery`. ADR-026 now adds signed UDP announcements and
the legacy listener; application supervision and messaging integration are
recorded separately. No whole-B1 completion follows from the transport alone.

## Service API

The package is `github.com/tanzir71/beacon/internal/links`.

```go
type Options struct {
    Identity    *identity.Identity
    DisplayName string
    Receive     func(context.Context, string, []byte) error
}

func NewService(Options) *Service
func (*Service) Run(context.Context) error
func (*Service) Ready() bool
func (*Service) Addresses() []string
func (*Service) ConnectLAN(context.Context, string, []string) error
func (*Service) Peers() []Peer
func (*Service) Send(context.Context, string, []byte) error
```

`Addresses` returns up to four sorted concrete, policy-allowed listener
multiaddrs with the host's `/p2p/<peerID>` suffix, or an empty slice when not
ready. It does not probe reachability. With more than four listener addresses,
only the first four sorted addresses are offered; these are interface-bound
addresses, not guaranteed reachable from another machine.

`ConnectLAN(ctx, peerID, addresses)` is a production explicit user-introduction
API for QR/CLI and deterministic application integration, not a test bypass or
scanner. It accepts one to four addresses, each at most 512 bytes, and a peer ID
of at most 128 bytes. Addresses may be bare direct-IP transport multiaddrs or
have a final `/p2p/<peerID>` suffix matching the supplied ID. All supplied
addresses must be valid and pass the existing LAN gater; a mixed LAN/WAN list
is rejected entirely, rather than silently using only its LAN entries. DNS,
indirect transports, own-ID introductions and mismatched suffixes are rejected.
Bare addresses are authenticated against the expected ID during the actual
libp2p handshake. It uses the same filtered introduction, rate limits, request
admission, timeout and stream handshake as mDNS. Its I/O is counted in the
service wait group, canceled by either caller or `Run`, and joined at shutdown.
One successful call establishes authenticated peer-ID/Nostr-key evidence on
both services. Its introduction ACK is never an event-delivery ACK.

`Send` takes the recipient's lowercase Nostr public key hex and opaque,
already-signed Nostr event JSON, normally an SDK-produced NIP-17/NIP-59 gift
wrap. `Receive` gets the authenticated transport sender's Nostr hex key and
the unchanged payload. The transport sender is not the outer gift-wrap author:
event validation, unwrapping, author policy, deduplication and durable storage
belong to the events service. Links neither signs nor encrypts application
events and does not invent any cryptographic format.

The receiving callback must validate and durably persist before returning nil.
Only then does the receiver write a positive delivery ACK. A nil callback,
callback error or panic never produces a success ACK. A callback must honor
its context and must not synchronously wait for this service's `Run` to return.
Go cannot forcibly terminate an arbitrary callback that ignores cancellation;
shutdown intentionally joins it rather than leaking a detached worker.

`Send` returns nil only after reading the recipient's positive ACK. A failure
after transmission is ambiguous: storage may have committed but its ACK may
have been lost. Callers own the durable outbox, retries and event-ID
deduplication. There is no links-level stored queue or mailbox.

Errors include `ErrNotRunning`, `ErrBusy`, `ErrTooLarge`,
`ErrPeerUnavailable`, `ErrRejected`, and underlying bounded transport errors.

`Peer` exposes `PeerID`, `NostrPublicKey`, `DisplayName`, `Addresses`,
`LastSeen` and `Evidence`. Evidence is `authenticated-lan-stream`, not proof
of a human's identity or of internet/ISP/country reach. Addresses are the
observed connection endpoint, which can be an ephemeral inbound source port,
not a promise that a new connection to that endpoint will succeed. Peer entries
are returned only while connected with evidence younger than two minutes.
Existing connections are reintroduced every 30 seconds without redialing.

## Transport And Discovery

`NewService` opens no sockets and starts no workers. `Run` creates and owns the
libp2p host, resource manager, bounded in-memory peerstore, local mDNS service,
one discovery worker and admitted requests. It rejects overlapping runs.
Cancellation stops admission, cancels requests, closes mDNS/host resources and
joins admitted work. After `Run` returns the same object can run again using
the same installation key. Cancellation returns nil; startup errors propagate.

The pinned go-libp2p v0.52.0 library supplies authenticated QUIC v1 with TLS 1.3
and TCP with Noise plus Yamux. Host identity comes exclusively from
`Identity.Libp2pPrivateKey()`. No custom cryptography is used. The sender key is
derived from the authenticated connection public key with `btcec.ParsePubKey`
and `schnorr.SerializePubKey`, and peer ID is checked with
`peer.IDFromPublicKey`. `Send` also checks that this key matches the requested
Nostr recipient, independently of routing-map metadata.

The libp2p mDNS service uses `_beacon._udp` in the local domain. Its random
instance name and IP/peer-ID introductions contain no display name. mDNS claims
are untrusted until the claimed peer ID completes the authenticated stream
handshake. Introductions are filtered and queued, never dialed in the mDNS
callback. Friendly names are deliberately deferred: `Options.DisplayName` is
reserved, and `Peer.DisplayName` is the authenticated peer-ID label. A future
signed profile/introduction protocol or local petname configuration may add
names; arbitrary mDNS or cloud metadata cannot do so.

No bootstrap, DHT, routing service, NAT router mapping, internet relay, relay
service, autorelay, AutoNAT v2, hole punching or ping service is enabled.
Static private reachability suppresses AutoNAT v1 probes; this is a library
control setting, not user-visible reach evidence. Identify observed-address
discovery is disabled. There are no public host/address literals or external
seed lists in the implementation.

## LAN Boundary And Limits

At each `Run`, actual up-interface prefixes are enumerated. Listeners bind
those individual interface addresses, not wildcard addresses. The gater allows
loopback and destinations inside those prefixes, not arbitrary RFC1918/ULA
space. It rejects unspecified/multicast IPs, IPv4-mapped IPv6, relay/indirect
addresses and unsupported transport stacks. IPv6 link-local addresses requiring
zones are currently omitted. Interface changes require a links restart to
refresh the prefix/listener snapshot.

The same policy guards outbound address dials, inbound acceptance, secured
connections and upgraded connections. A custom multiaddr resolver refuses all
DNS components, including DNSADDR, before DNS resolution can emit an external
lookup. Hostile addresses received through Identify therefore cannot bypass
the boundary with DNS. LAN multicast is confined to library mDNS; it is not
peer traffic or a WAN reachability probe.

| Resource | Fixed bound |
|---|---|
| Payload | 262,144 bytes, rejected before inbound allocation |
| Request / callback deadline | 10 seconds, or earlier service/caller cancellation |
| Connection dial timeout | 3 seconds |
| Connections | Hard resource-manager cap of 32 total |
| Streams | Hard resource-manager cap of 64 total, 8 per peer |
| Connections per peer | 2 |
| Accounted libp2p memory / file descriptors | 32 MiB / 64 |
| Admitted application requests | 16 total, immediate busy/reset when full |
| Discovery queue | 64 introductions, drop when full |
| Accepted addresses per introduction | 8, inspect at most 64 inputs |
| Public explicit introduction / shareable address list | 4 addresses; 512 bytes/address; 128 bytes/peer ID |
| New address dials | 8 per fixed one-second window across all peers/transports |
| Peer evidence cache | 256 entries, two-minute freshness |
| Peerstore unconnected addresses / signed records | 2,048 / 256 |
| Peerstore addresses / protocols per peer | 8 / 32 |

Incoming payload buffers reserve stream-scope memory. Disconnected peerstore
keys/metadata/addresses are pruned every 30 seconds. The memory figure is a
libp2p reservation limit, not a claim that total process RSS is 32 MiB. S4 size
and resident-memory measurements remain separate work. Limits are fixed
constants in `service_policy.go`; no WAN policy, WAN dial budget or configurable
Network-view policy is claimed.

### Multihomed mDNS Dial Admission Correction

The first implementation incorrectly spent the eight-per-second dial budget
inside `ConnectionGater.InterceptAddrDial`. In go-libp2p v0.52.0 this hook runs
in `swarm.filterKnownUndialables` during candidate filtering, not immediately
before transport I/O. `CanDial` uses it too. Concurrent explicit/mDNS requests
repeat this filtering in `dialWorker.loop` before the worker coalesces pending
address dials. Consequently repeated checks could exhaust the entire budget
without establishing a connection. Normal multihomed hosts expose more
candidates than the old single-address transport tests did.

Reproduction used the parent's unmodified
`TestTwoApplicationsDeliverEncryptedMessagesAndRecoverOffline`: first explicit
introduction failed with `no good addresses` and every LAN/loopback address
reported gated (package failure in 0.540 seconds). A new ordinary two-host,
normal-mDNS regression, without private listener/discovery hooks, independently
failed: four gate credits were spent before explicit introduction, then eight
allowed checks / twenty denied checks with zero connected peers. The failure
also showed outbound connection resource-limit errors: the library's default
30ms multi-interface fanout filled the unchanged two-connection per-peer cap
with pending QUIC handshakes before TCP fallback could reserve a connection.

Policy candidate checks are now idempotent. A thin wrapper around the existing
library TCP/QUIC transports reserves the unchanged global eight-per-second
budget immediately before `Dial`/`DialWithUpdates`. A full window waits only
inside the existing dial context, without socket retries, detached workers or
extra deadline. The wrapper preserves TCP dial updates and forwards transport
closure. WAN policy is checked again before reserving a real dial; DNS remains
disabled. Address ranking bounds candidates to eight, prefers local loopback
QUIC then TCP for same-host introductions, and spaces candidates just beyond
the unchanged three-second dial timeout. Swarm advances immediately on early
failure. This avoids parallel per-peer reservation starvation without raising
the 32-total / 2-per-peer connection limits or any rate limit. A slow first
candidate consumes part of the existing ten-second request budget, not an
additional fallback budget.

Proof after the code correction: the ordinary normal-mDNS regression passed
initial introduction, reciprocal payloads and same-key restart (7.83 seconds);
the unchanged parent application test passed actual encrypted delivery,
persist-before-ACK and offline stop/restart recovery (7.36 seconds; package
8.080 seconds). A boundary test now proves 100 candidate checks consume zero
transport credits, eight actual backend dials are admitted, and a ninth cannot
reach its backend when its context expires before the next rate window. A
separate ranking test verifies candidate bounds and nonoverlapping fallback
delays. No test deadline, parent test, WAN/DNS policy or resource cap was relaxed.

The first full race verification exposed a second restart-specific issue in
the new regression: zero policy denials but a five-second timeout while a fresh
connection already existed. libp2p merges address-book entries across restarts
of the same installation peer ID; stale listener ports could occupy the pending
dial worker ahead of the new explicit endpoints. Explicit introductions now
clear that peer's cached address set before adding the supplied validated fresh
addresses in the admitted introduction scope. They do not clear identity keys
or disconnect existing authenticated connections. mDNS introductions retain
their normal cache behavior. This refresh fixed the new regression without
extending its five-second context (focused race pass, package 2.359 seconds).

After both corrections the unchanged parent application integration test also
passed with `-race` (test 3.29 seconds; package 4.405 seconds). Full focused
`go test -race -count=1 -timeout 180s ./internal/links/...` passed including the
60-second zero-WAN audit (links 64.083 seconds, discovery 1.116 seconds).
Minimum Go 1.26 pure-Go short tests passed (6.449 / 0.698 seconds), as did vet.
Final configured lint reported zero issues. After replacing the deprecated
ranker option with its equivalent supported `SwarmOpts(WithDialRanker(...))`,
the short race suite passed again (4.233 / 1.140 seconds).

## Stream Framing

Protocol ID: `/beacon/lan-events/1.0.0`. Each authenticated libp2p stream carries
exactly one request and one one-byte response. All integers are unsigned.

| Request bytes | Meaning |
|---|---|
| 0 | Operation: `0` introduction or `1` event delivery |
| 1-4 | Big-endian uint32 payload length |
| 5 onward | Exactly that many opaque event JSON bytes |

An introduction has length zero, never invokes `Receive`, and acknowledges
only transport/protocol identity. An event response is `0x01` only after
`Receive` succeeds; `0x00` means rejection without exposing callback errors.
Unsupported operations, malformed introductions, oversize/truncated requests,
capacity exhaustion and deadline violations reset/close the stream and cannot
be interpreted as a delivery ACK. There is no app-level encryption, signature,
custom handshake, or custom event envelope.

## Verification

Tests first failed to compile on the absent service API. Final native Windows
focused verification used Go 1.27.4 and the approved temporary llvm-mingw clang:

- `go test -race -count=1 -v -timeout 180s ./internal/links`: PASS, 66.145 seconds.
- `go test -short -count=1 ./internal/links/...` with `CGO_ENABLED=0`: PASS,
  including the unchanged discovery package.
- `go vet ./internal/links/...`: PASS.
- Repository-configured `golangci-lint run ./internal/links/...`: zero issues.
- Final lint-only cleanup recheck: `go test -race -short -count=1
  ./internal/links/...`: PASS (links 5.776 seconds; discovery 1.618 seconds).
- Minimum Go 1.26.0, `CGO_ENABLED=0`, focused short tests: PASS (2.118 seconds).
- `CGO_ENABLED=0` test executables crosscompiled for Linux/amd64 and
  macOS/arm64 into the approved temporary directory; not executed there.

The integration proof creates two real loopback service instances for each
transport, introduces the expected peer via public `ConnectLAN` and `Addresses`, verifies
reciprocal authenticated peer IDs/Nostr keys and exchanges signed-event JSON.
A blocked receiver callback proves no success ACK can arrive before callback
completion. Other tests cover wrong expected peer ID, corrupt recipient routing,
oversize outbound payload/inbound frame, error/panic negative ACK, cancellation
unblocking and joining, actual-prefix/loopback-only policy, real host WAN/DNS
denial, rate/queue/admission bounds, refusal of a 33rd connection and 65th stream,
real mDNS lifecycle, and same-identity service restarts.

`TestWorksWithInternetPathAbsent` executes a full 60-second idle interval with
real local mDNS enabled and no internet path configured: zero allowed or denied
outbound peer dial attempts. This proves the service's idle dial behavior, not
whole-application WAN silence or all B1 criteria. Deterministic two-peer tests
use explicit introductions rather than relying on multicast reflection in CI.
No two-computer/multicast-firewall interoperability claim is made.

The production introduction API extension was tested first against the absent
API (compile failure). Its focused `go test -race -short -count=1 -v
./internal/links` run passed in 21.594 seconds, covering public introductions on
both transports, input counts/lengths, WAN/DNS/mixed-list/mismatched-suffix
rejection before dials, bare-address wrong-peer authentication rejection,
already-canceled calls, request-admission caps, empty addresses while stopped,
and `Run` cancellation joining an introduction stalled waiting for its ACK.
Final extension verification also passed the full `go test -race -count=1
-timeout 180s ./internal/links/...` suite including the 60-second I8 audit
(links 63.789 seconds, discovery 1.133 seconds), minimum Go 1.26.0 pure-Go
short tests (2.669 / 0.453 seconds), and repository-configured focused lint
(zero issues; independent lint runners allowed because the parent was linting).

After a root interruption, Go's shared module index was corrupt and recently
written scoped files contained NUL tails. Only these scoped files were repaired;
verification used `GODEBUG=goindex=0` without clearing shared caches. An initial
aggregate run exceeded the five-second QUIC startup test deadline; isolated
diagnosis and the final full race suite passed without changing that deadline.
Its original timing cause was not established. Windows zeroconf emitted
closed-socket multicast warnings during rapid shutdown/restart; lifecycle and
race assertions passed. No full application gate, B1 milestone completion,
signed broadcast, internet reach, ISP reach, or external transport is claimed.


## Dial Reservation Ownership (iteration 45)

ADR-044 extends admission through the actual TCP/QUIC backend call, including
cancelled-request cleanup. Per-peer attempts share ownership until the backend
returns; a waiting replacement retains its caller context and spends no dial
credit. Other peers proceed independently. The original connection, stream,
request, address, LAN and dial-rate limits stay intact. See
[ADR-044](044-lan-dial-reservation-ownership.md) for the failed baseline,
controlled regression and verification evidence.
