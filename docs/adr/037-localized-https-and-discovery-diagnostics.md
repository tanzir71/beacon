# ADR-037: Localized HTTPS and Discovery Diagnostics

Status: accepted, 2026-11-26. Advances U1/B1 interface acceptance. Other owned
runtime/inspection diagnostics, native timing and field proofs remain open.

## Decision

Preserve diagnostic bindings through local HTTPS status, certificate/trust
operations, network recovery and Tailscale discovery/sharing. 92 matching catalog
entries add 37 `platform.` entries for TLS/trust, 47 `discovery.` entries for
errors/log formats, and eight `notice.` explanations for Tailscale states.
These namespaces stay outside the initial dashboard catalog and resource budget.

Use the existing structured `i18n.Errorf` at owned error producers. Preserve
original English Error text, printf arguments and wrapped causes. External OS,
command and parser details remain data. Background logs keep their existing
English format through catalog lookups. Certificate subjects, PEM types, key
generation, trust-store calls, file modes/retries and Tailscale command arguments
are unchanged. No cryptographic construction or dependency changes.

`i18n.Join` retains ordered error groups through rendering, with the same English
text and `errors.Is`/`errors.As` chains as `errors.Join`. It owns its input slice
and returns independent unwrap collections. The recovery monitor can now retain
several localized failures together without flattening their causes into text.

The HTTPS controller retains its last error rather than an English warning
string. LocalHTTPSStatus carries the English Warning fallback and a private,
JSON-excluded Diagnostic until the dashboard renders its request language.
Legacy plain Warning callbacks still work. A failed operation while the TLS
listener is healthy says it needs attention; it does not claim HTTPS is off.
Listener failure has its own explanation. A failed read of the persisted root's
trust status cannot reuse a cached positive trust claim; it reports the read
failure and does not report verified trust. Status reads do not repair keys or
change trust, certificates, settings or listeners.
This includes disappearance of a root after an earlier successful action. A
never-enabled installation with no root remains an ordinary quiet state.

Tailscale explanations use the existing notice descriptor and English fallback.
Manager publication, snapshots and endpoints own their descriptor arguments.
The dashboard's advertised-URL DTO renders only Message for the selected
language, retains the verified URL/kind and adds optional raw backend `state`.
The missing-client install link uses `state == "NotInstalled"`, never English
message matching. CLI Tailscale status localizes Message while preserving raw
State and Host, and its error path retains structured probe diagnostics. Language
changes use the existing status/sharing refreshes rather than additional probes.

## Evidence

- New HTTPS status and parsed Tailscale endpoint tests failed first because
  Banglish requests returned English. A monitor test also failed first because
  joined probe/recovery diagnostics lost their language. They now retain raw
  percent/braces/Bengali-script details and original error causes.
- A real loopback TLS listener continues serving after an explicitly requested
  trust action fails at the injected trust-store boundary. Actual HTTP status
  requests alternate languages and retain honest enabled/trust facts. Repeated
  rendering makes no additional trust calls and preserves certificate file
  inventory, bytes, modes and modification times. Closing the owned TLS listener
  then produces a localized stopped-listener explanation.
- Invalid existing certificate/key files remain byte-identical and no leaf is
  issued after their parse failure. Nested certificate diagnostics resolve in
  Banglish. An unreadable trust root does not retain a positive trust claim.
  Final review added a disappearing-root regression which failed first on the
  cached positive flag, then passed after the read boundary stopped trusting
  cached action history. Missing-root status leaves the file absent.
- Endpoint fixtures cover stopped, login, starting, no-address, IP fallback,
  verified Serve, unverified Serve and missing-client explanations without
  inventing URLs. CLI probe tests permit only the existing read-only status
  command and preserve machine state, exit status and foreign failure details.
- The browser regression failed on the missing Banglish install link before the
  control changed. It now verifies the link by machine state, refuses to infer
  installation from diagnostic words and displays the refreshed HTTPS warning.
  All earlier shell/domain/registration, keyboard, 320px and axe checks remain.
  The checked-in lazy module and labelled demo were regenerated from source.
- Catalog/source binding and printf-argument tests cover both namespaces,
  including Windows-tagged producers. Existing error-chain, confirmation,
  listener recovery, certificate/trust and initial-budget assertions remain.
- Full native lint reports 0 issues. Native affected-package races and browser
  regressions pass. After the disappearing-root correction, the full isolated
  Linux gate exits 0: lint, complete race suite, version injection, all three
  zero-CGO targets, optional tray build and shipped-file scan. No assertion,
  deadline, bound or scheduling setting changed. Native whole-suite timing
  acceptance remains open.

## Limits

The trust-store mutation boundary and Tailscale CLI are controlled test probes;
these tests do not establish real OS trust installation, actual Tailscale reach,
desktop interaction or field acceptance. The listener/HTTP/certificate evidence
uses owned local fixtures. Human Banglish read-aloud remains outstanding.
No publication, release, Actions run, push, tag or remote configuration change.
