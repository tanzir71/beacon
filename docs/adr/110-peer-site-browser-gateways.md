# ADR-110: Peer-site Browser Gateways and Fresh Live Entries

Date: 2026-12-03. Status: implemented with focused native, CLI and browser smoke
checks. Path selection, saved copies and full B6/S5 acceptance remain open.

## Browser origins and lifecycle

The real Sites invocation now owns a gateway manager. An explicit Open reads one
exact offered-site entry, binds a numeric loopback listener in 7400–7999 and proves
the site's current response before advertising its URLs. Each host/site tuple
keeps its own port until Sites stops. Kernel binding and the command-site process
reservation table prevent sharing a port with another starting or running site.

`httputil.ReverseProxy` maps the gateway root to only that captured remote site on
an already admitted secured peer stream. Exact loopback Host/remote-address checks
prevent aliases from selecting the origin. Existing source, policy, contact and
per-site session authority remain mandatory. There is no discovery, dial, new
network endpoint, credential forwarding or peer-page markup injection. Existing
8/64/256 KiB HTTP bounds, two-second secured exchanges, fixed sandbox, worker
refusal, request capacity and SDK memory/traffic owners remain unchanged.

The owned launcher names the host's full public key, states live/offline status
and links to the site's root only after an actual HEAD response. It uses existing
Beacon themes, Beam and local Anek/JetBrains fonts, with English/Banglish copy.
Its restrictive owned-page policy is separate from the peer page's fixed sandbox.
Stopping Sites cancels and joins browser requests, API operations, maintenance and
servers, and releases every listener. Unexpected server failure reaches Sites'
existing restart owner instead of leaving a silently dead origin advertised.

## Evidence and controls

Offered metadata never establishes liveness. Successful actual site responses
produce at most 60 seconds of local evidence; a missing current admitted private
path immediately removes a positive label. One manager-owned worker schedules
bounded due checks, using the existing Events-owned cached OS activity allowance.
Unknown or denied allowance suppresses automatic I/O. User opens still perform
deliberate checks. No extra OS-monitor worker or source connection is added.

Operator-only catalog/open/remote APIs retain exact Origin, fresh CSRF and strict
JSON mutation checks. CLI remote-list and remote-open use those same APIs and
validate the returned host/site and numeric loopback launcher before opening it.
Sites' lazy module offers saved-contact browsing, explicit per-site share/stop
controls and opened-site cards. Home shows only current live entries. Server time
and browser monotonic elapsed time expire labels conservatively; failed metadata
reads clear positives. A private status header bootstraps existing gateways after
Home reload without adding their module or strings to default Home's initial load.

## Focused evidence and remaining work

Two actual application owners prove distinct ports, repeat-open stability,
unchanged HTML, sandbox/worker enforcement, offline labels and shutdown cleanup.
Real main/CLI smoke proves remote listing and opening an actual listening launcher.
These two focused checks passed together in 1.209s; catalog parity passed in 0.033s.

One actual-main Chromium smoke passed share, browse, launcher, remote page script,
sandbox storage refusal, Home reload freshness and revocation, with no external
request or operator forwarding. The 390px dark launcher screenshot was inspected:
local fonts loaded, full host key wrapped and no horizontal overflow occurred.
The first smoke's final Stop step toggled an already-open action menu closed;
checking its actual expanded state corrected the smoke driver, without changing
product authorization or assertions.

Initial Home exceeded its unchanged 100 KB limit during implementation. Moving
controls, markup and copy into the lazy Sites module restored the existing gate:
99,615 bytes English, 99,992 bytes Banglish. The generated labelled demo includes
the new lazy resources without claiming a completed milestone.

This checkpoint does not prove fastest-path selection, all path-loss behavior,
saved-copy serving, WebSocket upgrades, large downloads, broad WAN/OS behavior or
full B6/S5 acceptance. No full gate, broad matrix, push, Actions, tag, release or
publication ran. Continue the full handover from these actual application flows.
