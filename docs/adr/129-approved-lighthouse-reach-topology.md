# ADR-129: Approved Lighthouse Reach Topology

Status: implemented; focused native and browser smoke checked, wider B5 acceptance open.
Date: 2026-12-03
Scope: B4/B5, I6/I8/I11; handover sections 6.3 and 6.8.

## Missing authority

The six-state reducer existed, and ADR-128 connected current Internet protocol
answers. Native Links still reported every wider authenticated answer with
unknown topology. A self-signed record's opaque `network_bucket`, an IP address,
a delivery preference or a transport connection cannot establish a country or
provider. A globally relative `abroad` flag also becomes wrong when the observing
computer changes networks. No external location service, fixed host probe or
user question is introduced to solve this.

## Signed relative assertions with an audience

Seed manifest version 3 adds optional per-entry `reach_scope` values
`own_network`, `domestic` and `abroad`, and a required `reach_from` array naming
the networks from which those relative assertions apply. The latter contains
one to eight canonical masked numeric CIDR prefixes, sorted and unique. A
default route, mapped IPv4, unspecified/non-unicast prefix base or host bits are
refused. Prefixes are classification data only: they never authorize scanning,
resolving, dialing or inbound access. Private audience prefixes may be signed
for private deployments/labs; production observation still requires a public
address under the existing Identify policy.

Version 3 requires at least one scoped entry and an introduced observation
lighthouse. Both the target and observer must appear with their exact secured
key and numeric socket address in the same approved signed list. The actual
address reported by that observer must match its signed audience. A different
observer, endpoint, audience or self-claimed bucket supplies no scope. The node
does not derive geography from the numeric address: the assertion belongs to
the explicitly approved curator. A curator should issue separate audience-bound
lists when the same lighthouse has different relative scopes for different users.

The new fields use `omitempty`; versions 1 and 2 forbid nonempty topology
metadata and retain their canonical signed content. Version 3 can include the
existing Internet endpoint list. All existing bounds remain: 32 KiB wire, eight
lists/signers, 32 combined computer/Internet entries per list, eight addresses
per computer and at most thirty days. All attached SDK signatures still cover
the entire canonical manifest. Sign, co-sign, exact reviewed-digest approval,
disable and export use the existing private API/CLI/store owners. The review UI
shows audience and scope before consent and on saved lists in both languages.

## Native observation and lifetime

The book creates one immutable, opaque `SeedReachAuthority` per verified enabled
list. Exported route inspection fields cannot manufacture or widen it. Its
epoch is canceled on approval changes, disable or book close; expiry and future
issuance are checked again at classification. The existing seed worker refreshes
at most eight authorities before skipping already-connected peers. There is no
new worker, timer, source, keepalive, probe or dial. Snapshot reads do no store,
signature, DNS or network work.

Links reads the existing maintained libp2p Identify observation from an exact
live introduced observation connection. Its source lease and current policy
must still permit it. It must be fresh within sixty seconds. A fresh Beacon
answer on the same TCP connection can sustain its observed endpoint because
that socket cannot migrate. QUIC always requires a fresh Identify observation;
a fresh application message alone cannot renew a possibly migrated address
claim. Target connections must use the same local source IP as the observation
connection, so another local interface/address family cannot borrow its audience.

Reach now consumes fresh Beacon answers per live connection rather than the
merged freshest peer. Separate transports survive. It checks current connection
authority synchronously, before an asynchronous policy worker necessarily closes
the socket. Direct LAN answers stay LAN. Circuits cannot borrow a nearby relay's
first-hop LAN classification. Unclassified wider answers remain unknown; conflicting
applicable signed assertions also produce unknown. A classified answer is a
lighthouse observation with its actual TCP/443/QUIC transport. Validity is clipped
to answer age, observer age and signed-list expiry. Reading never renews an answer.

The existing reducer and root Internet/native merge supply the resulting
Country only, My ISP only and abroad-lighthouse Internet states to Network,
the private API, CLI and drill owner. Missing alternate transports do not count
as failures, so a TCP-443 answer alone still cannot claim filtered reach.

## Focused evidence and remaining work

`TestReachUsesCurrentApprovedLighthouseTopologyOnActualAnswers` runs an actual
TCP/Noise/Identify/Beacon route for each newly connected positive classification.
The existing fixture-only private-observation switch permits the isolated local
interface; no Identify event, timestamp, socket or reducer input is fabricated.
It checks exact evidence, one approved-seed dial, non-renewing reads, synchronous
policy withdrawal and source revocation. Together with the existing transport-
only/stale-answer smoke, the final Links checks passed in 0.671s.

Signed-book smoke checks complete audience review, signature invalidation after
an audience edit, mismatched target/observer/socket/audience refusal, inspection
copy/forgery refusal, expiry, disable and malformed metadata. The existing v1
canonical proof/v2 endpoint compatibility smoke also passed (package 0.134s).
Catalog parity and complete initial Home budget passed (0.046s/0.061s).

`seed-reach.live.browser.cjs` uses actual command-owned applications, signing,
API/CLI and encrypted approval store. One 320 px browser flow reviews and imports
v3 metadata, checks that review alone did not approve it, and sees both English
and Banglish claims on saved lists. It passed in 2.537s. An initial assertion
selected a hidden prior review node after import; scoping it to the current saved
list fixed the smoke selector. No product behavior was weakened for that check.

Actual admitted failed-attempt evidence for filtered classification remains to
be connected. Full WAN-loss/GP-5/GP-8/NAT, dual-stack/migration, country/provider
field validation, main WSS/browser integration, approved default curation, S7,
installer/platform and release acceptance remain separate. This checkpoint does
not complete B5 or promote a shipped feature. Only focused smoke checks ran;
no full gate, broad race/fuzz/browser matrix, Actions, push, product tag, signing,
release, publication or remote configuration change occurred. The full goal
and standing holds remain intact.
