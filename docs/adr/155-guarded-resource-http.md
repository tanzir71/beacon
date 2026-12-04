# ADR-155: Guarded Resource HTTP and Finite Explicit Transfers

Date: 2026-12-04. Status: implemented and smoke checked at real local TLS/socket
boundaries. Update/runtime caller migration and the host-literal contract remain
unfinished. Scope: U1/B1/B2/B8, I6/I7/I8 and ADR-154 resource introductions.

Follow-up: [ADR-156](156-reviewed-update-runtime-callers.md) implements the root
caller migration and live Network reporting. The source contract remains open.

## Bind resources to existing network owners

`ResourceInternetRoute` converts one exact approved resource URL into an opaque
source for the existing DNS, destination, retry and connection owners. The
original SDK-signed resource purpose, digest, redirects, expiry and approval epoch
remain sealed. Arbitrary edits or ordinary peer/WSS lists cannot construct this
authority. Every later reservation, DNS authorization and actual numeric socket
permit rechecks that same source. HTTPS retry records share the existing bounded
encrypted retry table and WAN destination ledger; they retain the same retry
timing and 20/60/200 distinct-destination limits.

`ResourceClient` accepts one initial GET and up to three exact reviewed redirects.
It uses the existing guarded numeric DNS/TLS dialer, mandatory offline native
trust and shared connection owners. It adds no resolver, proxy, discovery path,
default endpoint, trust override, crypto or runtime dependency. The WSS client
continues to reject HTTPS resources. No signed resource becomes a relay source.

Same-origin redirects reuse the admitted HTTP/1.1 connection. At most four
origins are retained; a second physical socket for one origin cannot reuse the
one-use permit. Unreviewed destinations, credentials, cookies, proxy/framing
headers, request bodies, content encodings and changed source URLs are refused.
Declared and streaming body sizes both obey the signed ceiling. Existing header,
DNS, TLS and attempt limits apply; an owned five-minute request context bounds
the complete body lifetime. Body close/cancellation releases all client owners.
Raw socket reads/writes now join the client's existing operation owner as well,
so closing a cached HTTP connection waits for its pending raw read to settle.

## Keep idle and explicit active bytes distinct

The existing 59,000-byte ordinary window would make a large explicit runtime
download impractically slow. The handover §6.5 specifies an idle bandwidth cap.
A verified runtime resource request now obtains a finite `ActiveTransfer` from
the SAME shared traffic owner. Metadata checks and all existing background/WSS
traffic retain ordinary admission. Only the explicit runtime resource path uses
the active capability; merely approving a list starts no transfer.

The active capability funds the signed body ceiling plus 1/16 and 64 KiB of
bounded TLS/HTTP/DNS overhead, including redirects. There are at most four
active owners, each signed body is at most 1 GiB, and raw chunks retain their
2 KiB cap. These limits live in the policy package. The final body guard applies
the exact signed byte ceiling independently. Exhausting the active capability
fails; it cannot fall back to ordinary bytes or obtain an unlimited allowance.
Closing preserves ownership of pending I/O until actual settlement. Each ticket
settles once, including after cancellation and delayed completion.

`TrafficSnapshot` separately reports ordinary payload/pending/limit and active
payload/pending/owner counts in conservative 61-second windows. These remain
socket payload observations, not whole physical wire or battery measurements.
The ordinary limit is unchanged; active transfers still share DNS/connection/
destination/attempt/source admission. Root Network-view integration belongs with
the pending update/runtime caller migration and is not claimed by this adapter.

## Focused evidence

- A real SDK-signed resource and TLS server deliver exactly 138,000 bytes through
  a reviewed same-origin redirect. Actual guarded sockets and WAN ledger assert
  one admitted destination, two HTTP requests, fully accounted active bytes and
  zero sockets, active owners, pending bytes or startup owners after body close.
- Disabling the current source interrupts an incomplete streaming body; it
  cannot appear complete. The reader joins and all raw/active owners release.
  These two transport smokes passed in 0.126s.
- Focused refusal cases cover an unreviewed redirect, declared oversize,
  unknown-length streaming oversize and a mixed-case credential header. No
  unreviewed request occurs; counters release. Final group passed in 0.207s.
- The finite-active policy smoke verifies more than the ordinary window without
  spending or enlarging idle admission, hard transfer capacity, exact exhaustion,
  closed-capability refusal and pending-I/O ownership through idempotent close.
  Policy smoke passed in 0.028s. Existing guarded WSS capacity/raw-budget and
  source-authority smokes passed with the selected group (0.212s/0.096s).
- The real command-owned operator resource review/import/export/disable smoke
  passed after Contacts integration (0.322s). No public server or application
  EVENT was used by these local transport smokes.

## Required caller migration

The current update checker and runtime catalogue still contain their original
fixed URLs and default HTTP-client paths. The root must select exact reviewed
resource identities, bind its policy invocation to download cancellation, hold
source ownership through runtime verification/atomic registration, and inject
this guarded client before removing those paths. Runtime SHA-256 verification
and staging remain required; this transport does not certify artifact contents.
Surface active limits/counters in Network, add the substantive host-literal
contract, and keep its approved exceptions narrow. No root migration, passing I8
contract, approved default source, shipped feature or full handover completion
is claimed here. Standing local-main and remote/publication holds remain active.
