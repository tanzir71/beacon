# ADR-160: Finite Guarded Relay Transfers

Date: 2026-12-04. Status: larger guarded circuits implemented with focused native
and SDK lifecycle smokes. Scope: U1/B1/B5/B6/B7/B8. Full NAT, native/platform,
operator/ISP and distribution acceptance remains open.

## Keep the standard circuit bounded and usable

The previous circuit stopped at 128 KiB per direction, and its physical WAN
carrier used ordinary 59,000-byte minute credit. Neither could carry the large
site/file operations added in ADR-158/159. The standard SDK now advertises a
128-MiB-per-direction ceiling, retaining its two-minute lifetime, four circuits
per peer, 2-KiB copy buffers, existing reservation limits and stream/connection
admission. The extra headroom carries the existing 64-MiB application ceiling
plus inner framing/encryption; it does not enlarge that application ceiling.
Limits come from policy and are visible in the existing Network/lighthouse view.
The service still requires the specific current-session relay grant.

Forwarding endpoints receive finite raw owners from the SAME root TrafficBudget
as sites, files and reviewed downloads. Each owner permits four times its SDK
direction ceiling plus 64 KiB, covers both directions and cannot replenish with
time or borrow ordinary bytes after exhaustion. Pending I/O remains charged after
Close until its actual settlement. Runtime downloads retain their separate four
slots. Existing admitted relay streams join the bounded live native owner pool;
connection, stream, request, reservation and per-peer circuit caps are unchanged.

## Activate at the SDK's accepted-forwarding boundary

The pinned go-libp2p v0.52.0 relay sets only HOP's read deadline during admission.
After both accepted handshakes it clears STOP's handshake deadline, then installs
the absolute circuit deadline on HOP and STOP immediately before its two limited
copy workers. The owned stream adapter uses that trusted boundary to activate
each endpoint. Reservation/control traffic stays ordinary. It neither parses nor
re-encodes protobuf and adds no protocol, address source, dial or dependency.
Because the SDK ignores SetDeadline errors, rejected active admission also resets
the stream. Future SDK updates must preserve or revise this adapter boundary.

An owner binds the actual physical source, current relay consent and absolute
deadline. Permission/source withdrawal or deadline expiry cancels it and resets
the stream; SDK cleanup remains joined. The SDK still owns byte-limited forwarding,
vouchers and both circuit handshakes. STOP opens only to an independently current
connected destination with no dialing permission. No forwarding result becomes
private-message receipt evidence.

On endpoint nodes, a locally active site/file operation now funds its exact
already admitted relay carrier, while separately requiring the authenticated
destination's current circuit authorization. Its context retains both the circuit
session and carrier epoch. Replacing the destination record cancels a held
operation even if the carrier remains connected; an old capability cannot follow
a new destination. Raw encrypted traffic on that carrier shares the finite
aggregate, including framing/control; this is not per-stream ciphertext attribution.

## Focused evidence and limits

- The real native smoke introduces three signed identities on a local NIC that
  the fixture classifies off-link. The SDK reserves both endpoint paths, with no
  active owner during reservation controls. One secured limited circuit carries
  a 5,760,000-byte site response, a 192-KiB file object and a masked WebSocket echo.
  Relay byte counts and the unchanged sole limited connection prove the objects
  did not silently use a direct fallback. Both forwarding endpoints are funded,
  all actors keep ordinary credit within its cap, and runtime slots are untouched.
- Replacing the destination record closes the held original circuit operation
  and releases its request slot while the physical relay carrier remains live.
  Relay permission withdrawal and service shutdown then join all pending/active
  ownership. The strengthened final smoke passed (1.885s).
- Initial fixture failures exposed legitimate authority replacement: its manually
  signed one-listener relay record was superseded by the actual publication.
  The fixture now uses that real published record, selects its signed NIC subset
  and keeps explicit circuit-only destination records current. It uses actual-time
  durable reservations rather than a future fixture clock. No unchanged timing
  retry or transport/crypto substitute was used.
- Standard SDK forwarding/reservation/voucher and existing guarded relay-client
  source-withdrawal/fallback smokes passed (9.799s). Finite endpoint exhaustion,
  actual pending settlement and separate counters passed (0.044s). Real root
  Network/source facts passed (0.122s). Source/compiled Network validation accepts
  forwarding counts and rejects malformed sums, shared-pool overflow and missing
  limits. Catalogs and the local demo include the new facts and MiB units.
- Selected source/name/copy, catalog parity, generated-demo and dashboard size/
  catalog checks passed (1.602s/0.049s/0.069s/0.062s).

This is local TCP circuit/software evidence, not a physical different-network,
QUIC circuit, NAT matrix, operator/ISP, native Mac or whole-wire idle measurement.
No full gate, race/fuzz/stress/browser/platform matrix, public download, PR, push,
Actions, product signing/tag, release, publication or remote configuration occurred.
The full U1/B0–B9 goal and existing owner holds remain active. S7's qualified
publish/readback/retention proposal and approved signed defaults remain unfinished.
