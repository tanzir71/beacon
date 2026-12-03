# ADR-131: Main Application WSS Loss And Beacon Fallback

Status: focused software integration smoke checked; full GP-8/field acceptance open.
Date: 2026-12-03
Scope: B2/B5, I8/I11/I12; continues ADR-128 through ADR-130.

## Actual application composition

The earlier transport/Events checks did not prove the command-owned application's
WSS construction, private operator API, native lane, reach merge and UI together.
This checkpoint adds one focused scenario through two actual serve commands and
the existing four-service supervisor. No application backend, delivery callback,
store, policy, receipt or reach callback is replaced.

Both applications explicitly review and approve the same curator-signed v2
Internet endpoint through their private operator API. An ordinary contact invite
and the real people CLI introduce the native path before sending. Automatic mode
is kept throughout. A message receives authenticated Internet and Beacon device
receipts, while the recipient stores one chat message. The bounded TLS relay
carries only SDK-verified kind-1059 events, supports actual retained-set
reconciliation/live subscriptions, and sees no plaintext message body. The test
waits for the real private message/receipt/terminal exchange, not public relay OK.

Closing that relay and its upgraded sockets removes Internet reach. The root's
live merged snapshot becomes LAN; the next message is delivered over Beacon
without a policy change. The recipient has exactly two chat entries and the
private path view reports automatic mode and no active Internet connections.
The existing application shutdown helper joins both command-owned runtimes.

## Isolated TLS fixture without a shipped exception

The production transport rejects private Internet destinations and validates
certificates through its offline trust boundary. Installing a fixture root into
the user's OS or adding a product option to bypass those rules is unnecessary.

`scripts/smoke/wss-fallback.ps1` creates a temporary Go build overlay for the
transport constructor. Only that test build enables its already-existing private
fixture fields and loads the owned temporary TLS certificate pool. The exact
constructor replacement is checked before use; if the source shape changes, the
script stops for review. The checked-in constructor, public API, configuration,
environment handling, trust store and shipped builds remain unchanged. The
normal internet package already uses these same private fields in its test-only
constructor. All other guards, source approval, persistent admission/backoff,
socket-byte/connection budgets, SDK processing and lifecycle ownership run as
implemented. This does not qualify production public trust or relay retention.

The temporary overlay is removed after the process joins. Cleanup verifies its
absolute target is under the system temporary directory with the owned prefix.
The only fixture environment variables are consumed by test sources or generated
overlay code; the normal constructor does not read them.

## Browser evidence and commands

With `-Browser`, the same single scenario pauses before relay loss. One 320 px
English browser visits the actual operator Network view, sees confirmed Internet,
requests the fixture's relay cut, and sees This network only after the same
native delivery assertions pass. No browser route or API is mocked. The browser
also checks overflow and JavaScript errors. An initial smoke selector confused
the marker span with the label; it now selects the actual labelled text without
changing product markup or behavior.

With Go and Node on PATH, run either the native scenario or that scenario with
the browser attached:

```powershell
./scripts/smoke/wss-fallback.ps1
# BEACON_PLAYWRIGHT may name an already installed Playwright package.
./scripts/smoke/wss-fallback.ps1 -Browser
```

The initial native scenario passed in 0.411s. The final combined native/browser
scenario, including compilation, passed in 6.625s. No broad browser matrix,
race/fuzz run or full gate ran. Production sources were checked unchanged, and
the normal non-overlay command Reach read smoke also passed.

## Scope still open

This is an isolated local relay and native LAN fallback. Both allowed paths are
available before the first message. It does not prove GP-8's first Internet-only
delivery between different networks, physical WAN cuts, NAT/relay permutations,
public relay retention/default curation, S7 or field acceptance. No shipped ID
or milestone is promoted by this evidence.

Source review also confirms a remaining implementation gap: the current native
gater classifies every off-link socket as Internet even when the new trusted
reach metadata establishes domestic/provider topology. Domestic/provider Beacon
delivery-family and policy handling need an authority-aware implementation;
reach labels alone do not repair that route selection. Preserve exact source,
audience and observer checks rather than treating an unsigned bucket as permission.

The full handover remains active, including those network changes, broader
GP-5/GP-8/NAT/field/platform, desktop/install and release requirements. No Actions,
push, product tag, signing, release, publication or remote configuration change
occurred; standing holds remain intact.
