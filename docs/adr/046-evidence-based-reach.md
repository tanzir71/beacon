# ADR-046: Evidence-Based Reach

Status: accepted, 2026-11-26. Advances U1 Network CLI and reach foundations;
remote measurements, B5 field/lab criteria and full command ladder stay open.

## Decision

Add read-only network reach and a Network card backed by current owner evidence.
A pure internal/links/reach reducer infers Internet, Country only, My ISP only,
This network only, Off-grid and the filtered country/TCP-443 state from the
handover rules. Unknown represents unavailable monitoring or unclassified fresh
metadata; it never substitutes an unsupported outage or wider-reach claim.

Accept only authenticated response/completed-attempt facts from authorized
owners. Geography/bucket scope belongs to trusted records, never IP guesses,
unsigned discovery, names or configured addresses. Observation coverage is
separate from connectivity. Latest target/transport outcomes win, tied failures
win over answers, and conflicting tied scope loses its classification. Freshness
is 60 seconds; stale results and timestamps beyond five seconds in the future
are excluded. Negative outcomes immediately replace old success, permitting a
future monitor to remove abroad evidence within its own interval.

An internet service or abroad-flagged lighthouse answer establishes Internet.
Domestic lighthouse evidence, own-bucket evidence and LAN evidence produce the
narrower states. Filtered requires only TCP-443 domestic lighthouse answers plus
fresh failed QUIC and non-443 TCP attempts for every answering domestic target.
Absent attempts cannot prove filtering. Output is sorted/copied and expires at
the earliest contributing observation deadline (or one freshness window).

Current live capture covers LAN only: under one Links lifecycle lock, collect
fresh authenticated Beacon answers from currently connected peers. A bare
transport, stale handshake, address or legacy datagram cannot count. Stopped
Links gives Unknown, active observation without answers gives Off-grid. Existing
peer lifetime, dialing, resource limits, protocol and crypto stay intact. Reading
the snapshot performs no probe, dial or hostname lookup.

GET/HEAD /_beacon/api/network/reach and beacon network reach preserve machine
facts, no-store and empty HEAD behavior. A missing owner returns 503 and POST is
405. The lazy Network card uses the scoped paths catalog, one reach signal with
word/shape, evidence details and explicit LAN-only coverage. It retires cached
confirmation using server expiry plus monotonic elapsed request time, including
request latency, and clears evidence on outage. No new initial catalog/module
load, public host, dependency, cryptography, dial, retry or resource limit.

## Evidence

- Fresh full baseline passed at 785e21c. The new missing-owner test failed first
  with 404 instead of explicit unavailable evidence. Reducer fixtures cover all
  six states, unknown scope, missing/partial negative evidence, contradictory
  wider answers, failure replacement, input nonmutation and stale/future expiry.
- A real TCP service test proves a transport connection alone is insufficient;
  reciprocal Beacon introduction creates LAN evidence. Expiring that answer
  removes reach while preserving the existing two-minute peer snapshot lifetime.
  Stopping the scope clears monitoring/evidence. API tests retain machine target
  bytes, HEAD/no-store and read-only methods. CLI reads the owner once, no probes.
- The real two-serve/built-CLI browser proof passed discovery/confirmed LAN,
  target departure, policy-stopped monitoring and actual server outage, all
  same-origin requests, both languages/themes, 320px, axe AA and scoped identity
  evidence. A first browser failure selected a hidden matching key in another
  section; scoping the assertion to reach evidence fixed the fixture without
  changing deadlines. Inspected screenshots remain in reach47 browser artifacts.
- Full affected native races passed: command 12.496s, links 65.751s, reducer
  1.069s, app 4.710s, UI 2.409s, dashboard 2.670s, i18n 2.851s, scripts 2.499s
  and demo 1.429s. Initial lint caught missing exported-type documentation and
  an equivalent boolean-expression style issue; both were corrected and full
  native lint now reports zero issues. Native whole-suite acceptance stays open.
- The previous actual Network mode/persistence/queue/cautious/outage browser and
  complete shell browser passed with the new evidence view; all old assertions
  and bounds remain intact. Original embedded and complete-initial 100 KB bounds
  pass. Added 25 scoped keys, totaling 1315 per locale, outside initial copy.
- The complete isolated Linux gate exited 0: lint zero issues; all races (command
  16.730s, app 5.097s, events 34.426s, links 65.671s, reducer 1.032s, server
  21.812s, dashboard 4.146s), version injection, three zero-CGO builds, optional
  tray and shipped scan. Tree: e6eb08269513a39b19d2cdc839c316eee23b4dc1. Only
  evidence text changed afterward; STATE records terminal fixture cleanup.

Only LAN observations are wired today. Do not generate live ISP/country/Internet
states from classifier samples, config, Tailscale/local addresses or assumptions.
Trusted wider sources, signed lists, traffic policy, monitor interval/route-loss
proof, B5 NAT/field lab and native whole-suite timing acceptance remain open.
No PR, Actions, push, tag, release, publication, remote or installed-OS change.
