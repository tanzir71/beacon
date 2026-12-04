# ADR-158: Finite Active Native Site Transfers

Date: 2026-12-04. Status: direct native TCP/QUIC site transfers implemented with
focused socket, source, policy and application smokes. Scope: U1/B1/B5/B6/B8.
Circuit forwarding, other bulk native protocols, native/platform/field acceptance
and distribution remain separate unfinished work.

## Keep active site data out of idle shaping

ADR-126 implements the S5 ReverseProxy, large-response and WebSocket spike.
Its real two-main example proves a delayed five-MiB download and a WebSocket
through both proxies and the native secured stream. Inspection now found that
raw off-link TCP/QUIC still charged these active bytes to the ordinary
59,000-byte minute allowance. A sufficiently large WAN download could therefore
not complete within its five-minute site lifetime.

The existing root TrafficBudget now issues finite native-site owners alongside
its explicit runtime-download owners. A gateway's local SiteContext action may
fund only its exact already admitted source. The publisher enables an owner
only after resolving the current site grant. Headers cannot create one. The
original short header deadline, source/identity/family admission and existing
stream/request/memory/connection limits stay in force. No dial, destination,
protocol, service or dependency is added.

Each operation retains the existing 64-MiB response, 64-MiB-per-direction tunnel,
30-second I/O-idle and five-minute absolute bounds. Its finite 256-MiB raw
allowance includes both directions, encryption, framing, acknowledgements and
retransmission. It neither replenishes with time nor borrows ordinary bytes when
exhausted. Both native TCP boundaries and every guarded UDP/GSO/batch path spend
from the exact source owner; unrelated sockets cannot use it. TCP budget waits
wake when a local action grants an owner. UDP shaping remains packet loss.

At the encrypted multiplexed socket, stream attribution is unavailable. All raw
traffic on that exact connection therefore shares the finite aggregate while
its admitted site operations live. No connection-wide permanent exemption is
installed. Each source has only the existing bounded number of request slots.
Completed/aborted owners stop acquiring bytes immediately; pending native I/O
keeps its actual reservation and admission count until settlement. A separate
finite owner ceiling covers live requests plus one pending read and write per
maximum admitted connection. Runtime downloads retain their own four-slot cap.

## Retain ownership through buffered output

A successful SDK Write may leave bytes queued for native transmission. The
publisher now half-closes its completed HTTP response and retains the captured
grant/source allowance until the response reader closes, a source/grant is
withdrawn, or the existing idle/lifetime deadline expires. It reads at most one
unexpected trailing byte; it does not admit another request. This avoids returning
the queued response tail to idle shaping. A failed or revoked body never gains
successful completion framing. Upgrades keep their existing bidirectional owner.

Network receives actual aggregate active/ordinary bytes and separate runtime/site
owner counts, resource limits and site limits. Its source/compiled module checks
the sum and each ceiling. English/Banglish copy describes active data transfers
and the existing live-site payload/lifetime bounds. The demo is regenerated.

## Focused evidence

- The native smoke introduces real signed records on an actual local NIC that
  the fixture classifies off-link. TCP and QUIC each transfer 608 KiB through the
  production site/native/raw guards, beyond the ordinary minute cap. A second
  response is cut by its grant revocation and cannot appear complete. Actual
  service shutdown joins all active/pending ordinary/site ownership (0.436s).
- A funded native TCP action wakes a writer whose shared idle allowance is fully
  occupied; another source still cannot reach native I/O. Cleanup preserves the
  unrelated ordinary reservation (0.071s). Pending native settlement cannot take
  runtime slots, vanish on Close, acquire more bytes after Close or settle twice
  (0.048s). Existing path-selection/socket/deadline and runtime-owner checks had
  passed after the initial integration (0.299s/0.031s).
- The actual two-main five-MiB/form/WebSocket/grant-withdrawal smoke and real root
  reviewed-source/Network-facts smoke passed together (5.647s). Source/compiled
  Network validation accepts separate site/runtime counts and rejects malformed
  sums, missing facts and over-limit counts without a browser or network call.
- Selected source/name/copy, catalog parity, generated-demo currency and dashboard
  size/catalog checks passed (2.012s/0.120s/0.079s/0.053s).

These are bounded software observations, not a physical Internet/NAT/OS matrix.
Circuit forwarding and native file/chunk operations still retain their existing
ordinary/relay byte owners; the site-only allowance does not qualify them. S5's
specified spike behavior is implemented, while broader B6 qualification remains
open. No full gate, fuzz/race/stress matrix, unchanged timing retry, public
download, push, PR, Actions, product signing/tag, release, publication or remote
configuration was performed. The full handover goal stays active.

Follow-up: ADR-159 adds separate exact-size native file owners for attachment
and saved-site/copy objects, preserving producing invocation leases through
transport cleanup. Circuit forwarding remains separate unfinished work.
