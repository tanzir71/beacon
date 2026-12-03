# ADR-152: Traffic Contract and Metered Native TCP Boundary

Date: 2026-12-04. Status: implemented with focused owner and one live TCP smoke;
full physical whole-wire/native-battery/field acceptance remains open.
Scope: B2/B5, I6/I7/I8 and the remaining named traffic invariant.

## Repair an unmetered native path

The first `TestTrafficBudgetHolds` run failed at the raw TCP boundary: a wrapped
WAN socket did not disable kernel keepalive. The SDK can enable that option
before handing a socket to the upgrader; incoming listeners can also inherit it.
Kernel-generated packets bypass the guard's Read/Write budget and cannot be
paused through the existing application allowance. This was a software gap,
not evidence that a limit should be raised.

`newPeerTCPConn` now disables native TCP keepalive before exposing the guarded
socket. A native option failure closes/retires the connection before returning
an error. The SDK-compatible SetKeepAlive and SetKeepAlivePeriod interfaces stay
available, but cannot re-enable unmetered kernel traffic. The period setter is
not forwarded: Go's Windows SIO_KEEPALIVE_VALS fallback explicitly uses OnOff=1.
Both inbound and outbound WAN paths use this adapter; LAN sockets still use
their existing path. Protocol framing, source authorization, shared counters,
request deadlines, maintained transports and cryptographic settings are intact.
No service, background loop, runtime dependency, endpoint or larger cap is added.

The existing pre-upgrade native-option fixture also proved stale: its manually
created session omitted the current required lease and panicked before dialing.
It now uses an actual signed record, persisted reservation, current authorization
and registered/released source session. All original native socket-option
assertions remain; no production permission exception was introduced.

## Substantive named contract

`TestTrafficBudgetHolds` contains direct assertions at production boundaries:

- Eight explicitly reviewed signed fixture lists supply independent one-use
  reservations to the real encrypted address book. The test enforces 20 steady
  destinations/hour, 60 after reach change, 200/day, no reset by repeated reach
  changes or reopen, release after 24 hours and persisted retry delays of
  30/120/600/3600 seconds within their specified jitter. Reserved retries alone
  create no socket or destination grant. A separate actual signed native peer
  exercises the same per-peer progression and duplicate refusal through reopen.
  Fixture sources never reach DNS/I/O.
- A source offering 5,000 records is rejected before refresh, reservation or
  dialing. A valid JSON frame containing 5,000 tiny records is rejected within
  the existing frame byte bound. Repeated authenticated exchange requests and
  both-direction byte/record spending retain peer/global quotas. The handover
  specifies a warm book of 200–500 entries (§6.3); its cap is not enlarged to
  admit adversarial input. This is not a claim of 5,000 admitted signed rows.
- Real maintained-SDK resource scopes share the ordinary 32 or explicitly owned
  lighthouse 512 slots with four WSS owners. Excess attempts fail; idempotent
  retirement releases the same counters. Distinct documentation-prefix fixture
  endpoints preserve the SDK's additional per-IP limit rather than bypass it.
- Actual bytes cross a guarded native net.Pipe until the shared 59,000-byte
  window is occupied; the next byte is refused. Kernel-option calls cannot
  bypass the guard, and option failure retires the socket. This checks socket
  payload accounting, not physical TCP/IP overhead or a whole-wire idle average.
- 5,000 attempted broadcast claims within five seconds produce one admission;
  the boundary admits the next, announcements verify as signed and tampering
  fails. Retry jitter and 25–30-second application keepalive jitter stay bounded.

The name inventory now guards thirteen implemented entry points. Its last absent
entry point is the host-literal contract; fixed update/runtime download origins
must still be reconciled without broad package exclusions or obscured strings.

## Focused evidence and limits

The initial combined check demonstrated the native keepalive failure. An early
resource fixture also hit the SDK's correct per-IP ceiling; assigning distinct
fixture IPs tests the shared global ceiling without changing either limit.
The corrected named contract passed (1.087s), followed by the selected contract,
SDK-option and existing byte-boundary group (1.274s); name/product-copy checks
passed (0.472s). One existing actual source-approved TCP scheduler, native
handshake and revocation smoke passed (0.246s). No unchanged timing retry or
broader native/browser matrix was run. Final native per-peer/reopen and
four-WSS-sublimit assertions passed with the named contract (1.328s); the final
name/product-copy group passed (0.363s).

No physical whole-wire idle budget, every native application keepalive's
idle-on-battery behavior, complete NAT matrix, operator/ISP/SIM or full platform
scope is established by these results. Existing WSS activity and native byte/
admission fragments remain distinct from that acceptance. Required source-host,
S7/default relay, native Mac and release/publication work remains open. No full
goal or broad milestone completion is asserted.

There was no full gate, stress/fuzz run, installer, push, PR, Actions, product
signing/tag, release, publication or remote configuration change. All standing
holds and the owner's smoke-only policy remain in force.
