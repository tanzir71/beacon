# Contributing To Blackout Beacon

This is one app specified by the current Blackout Beacon handover, not by any
earlier project's documents. Read that specification and STATE.md. Historical
material in docs/history explains code reuse but is not product authority.

## Twelve Invariants

| ID | Required behavior | Proof begins |
|---|---|---|
| I1 | A folder becomes a reachable site within two seconds, with no manifest or restart. | U1: TestDropFolderBecomesReachable |
| I2 | Never create, change or delete a file inside a site folder. | U1: retain the existing read-only-folder tests |
| I3 | Every address shown by the interface resolves. | U1: TestAdvertisedURLsAllRespond |
| I4 | A broken site cannot stop another site. | U1: TestOneBrokenAppDoesNotAffectOthers |
| I5 | No exposure beyond LAN or OS trust installation without a specific action in that session. | U1: TestNoImplicitPublicExposure and TestTrustStoreRequiresExplicitConsent |
| I6 | Every beyond-LAN dial has a signed introduction or explicit action; refuse all others. | B4: TestNoDialWithoutIntroduction |
| I7 | Enforce the complete shared traffic budget even under hostile input. | B5: TestTrafficBudgetHolds |
| I8 | Internet is optional; endpoints come only from signed, visible, editable lists. | B1: TestWorksWithInternetPathAbsent and TestNoHostLiteralsOutsideSeedLists |
| I9 | A failure in sites, links, events or interface cannot stop the other services. | U1: TestServiceFailureIsContained |
| I10 | Relays and mailboxes hold ciphertext only; private-message plaintext stays on device. | B2: TestMailboxStoresOnlyCiphertext |
| I11 | Delivery, reach and reachable labels reflect fresh stored facts. | B2: TestShownStateMatchesStoredState |
| I12 | Offer messages to all allowed working paths and show each event once. | B2: TestMultipathDeliversOnce |

I5 applies to sites, lighthouse roles, router port mapping and square listings.
Do not treat a relay acknowledgment as device delivery or silence as reach.

## Iterative Development

Read STATE.md and the current worktree first. The owner's current verification
policy requires focused smoke checks only; it supersedes the earlier full-gate
workflow. Choose an unmet criterion, establish a focused failing check when
appropriate, implement the change, record exact bounded evidence and commit one
logical change, for example `feat(app): isolate services [U1]`. Preserve existing
assertions. Do not restart whole gates, stress/fuzz/platform matrices or unchanged
timing retries unless the owner changes that policy. Known failures and missing
native/field/release evidence remain open; a smoke is not full acceptance.

`TestShownStateMatchesStoredState` needs Node as a test tool to execute the actual
source and shipped chat renderers against encrypted-store transitions. It uses a
small DOM shim, makes no network request and launches no browser. Node is not a
runtime dependency of Beacon. The contract does not replace broader reach/site
freshness or native interface acceptance.

Preserve meaning of the hosting invariants while fitting reused code into
internal/sites. Keep a move-only commit separate from behavior changes.
Never rewrite history, commit secrets, write inside site folders, invent crypto,
bypass the policy dialer or add runtime host literals outside signed seed lists.
Document open product decisions in ADRs; library additions need current version,
Go floor and license review. Claim features only after their proofs pass.

Follow the owner's current instruction to run no GitHub Actions. Use full local
lint, race, security, browser and cross-build checks. Do not dispatch, rerun, or
push commits that trigger workflows. Record unavailable external proofs rather
than inventing them or declaring a milestone complete.

Linux validation containers must reap adopted child processes. Use Docker's
`--init` option with `docker run` or `docker create`, or an equivalent reaping
init. The shutdown acceptance test requires the descendant PID to disappear;
an exited but unreaped zombie still fails. A shell or Node wrapper as PID 1 can
leave these dead processes behind. The independent fixture check is:

```sh
go test -race -count=1 -run '^TestCommandFixtureReapsOrphans$' ./internal/sites/server
```

Then run the complete `make check` with its normal concurrency and limits.
Do not ignore zombie PIDs or retry an unchanged broken fixture. See
[ADR-030](docs/adr/030-linux-validation-reaping.md) for the controlled comparison.

Dashboard copy belongs in `internal/i18n`: keep language keys and numbered
arguments in sync, use template bindings and `text` calls, and retain the
server-rendered fallback. CSS must not inject words. Keep both the core-asset
and complete first-load budgets below 100,000 bytes. See
[ADR-031](docs/adr/031-shared-interface-catalogs.md) for rendering, lazy scripts
and the bundled code-font provenance.

First-run copy uses the `setup.` catalog namespace and the common fonts/theme
in `internal/ui/resources`. Appearance changes must preserve the draft without
initializing or saving an installation. Its real browser proof uses a race-built
test binary, with the same existing Playwright/axe overrides as the other browser
checks:

```sh
go test -race -c ./internal/platform/firstrun -o /tmp/beacon-setup.test
BEACON_SETUP_BROWSER_TEST_BINARY=/tmp/beacon-setup.test node internal/platform/firstrun/setup.browser.cjs
```

Set `BEACON_AXE` to the local axe-core script. On Windows, use an owned temporary
`.exe` path and PowerShell environment variables. See
[ADR-032](docs/adr/032-localized-first-run-and-shared-resources.md) for persisted
language defaults, browser overrides and Latin date formatting.

Command copy uses the `cli.` catalog namespace and explicit command-local
language metadata. Keep JSON/protocol output and user data intact. New command
diagnostics should use `i18n.Errorf` so callers can select their language without
losing the wrapped cause; render them through `Format`, `Text` or `ErrorText` at
the user boundary. Preserve printf verbs and their order in both catalogs. See
[ADR-033](docs/adr/033-command-language-and-structured-diagnostics.md).

Tray text uses the `tray.` catalog namespace. Keep the beam/dot geometry and
palette consistent with the bundled mark; state badges and tooltip words convey
application state. Native Windows icon-loader tests run with the normal traymenu
package tests. With the host's tray build dependencies available, the optional
adapter test can run without opening a tray:

```sh
go test -race -tags tray ./cmd/beacon -run '^TestTrayServerState|TestCLIFormattedCopyAndCatalogKeysStayCentralized$'
```

Set `BEACON_TRAY_PREVIEW_DIRECTORY` to an existing owned directory when running
`TestTrayPNGMatchesWindowsBitmapAndStateBadges` to export its actual PNGs for
inspection. See [ADR-034](docs/adr/034-tray-mark-and-localized-state.md).

Doctor captures a read-only report once and renders `doctor.` catalog bindings at
Write. Preserve raw paths, names, log/OS output and evidence; optional sites must
not become a required installation check. The live service probe uses the
persisted loopback API boundary, never discovery or a scan. See
[ADR-035](docs/adr/035-read-only-application-doctor.md).

For native binary acceptance, place a zero-CGO `beacon-doctor-fixture` executable
beside a race-built `cmd/beacon` test binary in an owned temporary directory
(append `.exe` on Windows). Set `BEACON_DOCTOR_BINARY_TEST=1` and run that test
binary with `-test.run=^TestDoctorNativeBinaryReadOnlyBilingual$`. This uses real
read-only platform probes and owned config/state/key files. The normal gate skips
only this opt-in binary fixture; ordinary doctor and live API tests still run.

Warnings that cross storage or publication boundaries use `i18n.Copy` and the
`notice.` catalog namespace. Retain an English fallback and raw arguments; clone
the argument slices when transferring ownership. Render at the request, command
or report boundary. Unknown/old descriptors keep their original message without
matching English strings or rewriting state. See
[ADR-036](docs/adr/036-localized-stored-warnings.md).

TLS/trust diagnostics use `platform.`, discovery/recovery diagnostics use
`discovery.`, and Tailscale explanations use `notice.`. Preserve wrapped causes
with `i18n.Errorf` and error groups with `i18n.Join`; keep raw OS/command output
intact. Controls must use machine facts instead of matching translated messages.
Keep the HTTPS status Diagnostic private to Go and render its Warning only at
the request boundary. See
[ADR-037](docs/adr/037-localized-https-and-discovery-diagnostics.md).

Optional-runtime and PHP diagnostics/descriptions use `runtime.`. Keep errors
structured while background work completes and preserve their metadata through
the production status adapter. Render on independently owned UI collections;
never translate raw identifiers, connection strings, hashes or foreign output.
Use `i18n.ErrorNotice` for live nested failures in the ordinary warning collection,
preserving their causes until the request boundary. See
[ADR-038](docs/adr/038-localized-runtime-status.md) and
[ADR-039](docs/adr/039-localized-file-and-inspection-diagnostics.md).

File/config/state/identity diagnostics use `platform.` and site inspection uses
`inspection.`. Keep default English text and concrete causes intact; translate
only owned context at the boundary. Serialized live notices retain their English
fallback; persistent key/string descriptors keep their existing language data.

Application/UI/command-app lifecycle copy uses `service.`. Keep service state and
counters as raw facts and retain private causes until requests render a copied
snapshot. Detection explanations use serializable `inspection.detect*` templates;
clone their arguments with index entries and persist their optional descriptor
only in the cache, excluding it from public Entry JSON. See
[ADR-041](docs/adr/041-localized-service-and-detection-copy.md).

The command-app status-page browser check uses the actual Go renderer:

```sh
node internal/sites/supervisor/localization.browser.cjs
```

It uses the existing Playwright/axe environment overrides and the installed Go
race toolchain. Stable pages run axe; the starting page keeps its real refresh.
Optional screenshots use `BEACON_SCREENSHOTS`, as in the shell browser check.

Owned LAN, message/relay, bundle, SQLite and static diagnostics use `transport.`,
`message.`, `bundle.`, `storage.` and `static.`. Keep protocol/wire output at its
explicit English default while HTTP/CLI/report presentation selects its language.
Do not rewrite upstream SDK diagnostics or cryptographic/data formats. The same
actual-renderer browser command above now includes generated static pages. See
[ADR-042](docs/adr/042-localized-transport-message-bundle-and-static-copy.md).

After changing `assets/favicon.svg`, run `make landing-icons` with the existing
Playwright toolchain and Python Pillow to regenerate the 16/32/48px ICO. Normal
`make landing` copies the checked-in icon into both publication trees and their
project-root fallback paths; it needs neither image tool at runtime.


Access-control pages use `access.` copy and the request language; their form
retains that language through a wrong PIN. Standalone PIN/PHP pages inline the
bundled theme without font faces so protected assets need no policy exception.
Startup/launch/update, watcher and port diagnostics use `platform.`; nested OS
action labels retain Notice bindings while OS output stays raw. See
[ADR-043](docs/adr/043-localized-access-and-platform-control-copy.md).

The opt-in real PIN browser flow uses the existing local Playwright/axe overrides:

```sh
go test -race -c ./internal/platform/access -o /tmp/beacon-pin.test
BEACON_PIN_BROWSER_TEST_BINARY=/tmp/beacon-pin.test node internal/platform/access/localization.browser.cjs
```

It exercises the real gate with a test-only non-loopback address wrapper, both
languages/themes, wrong and correct PINs, cookie properties and the protected app.
The status/static browser command also covers the PHP-needed page.


Message family selection is owned by `internal/app/delivery`. The LAN sender and
Network facts use the same policy. Keep capability, policy, live transport and
stored arrival evidence separate. Network uses a lazy script and `paths.` catalog;
include new assets in the demo generator without enlarging the initial 100 KB
budget. See [ADR-045](docs/adr/045-live-message-delivery-path-controls.md).

The real Network proof runs the serve command, config watcher and built CLI with
owned temporary state; it uses the existing Playwright/axe overrides:

```sh
go build -o /tmp/beacon-network ./cmd/beacon
go test -race -c ./cmd/beacon -o /tmp/beacon-network.test
BEACON_NETWORK_COMMAND_BINARY=/tmp/beacon-network BEACON_NETWORK_BROWSER_TEST_BINARY=/tmp/beacon-network.test node internal/ui/dashboard/network.live.browser.cjs
```

It verifies mode persistence/application, transport stop/restart, queued-message
behavior, cautious rejection, actual outage, lazy loading, language/theme, focus,
320px and axe. It changes no installed OS settings or user installation.


Reach reduction is owned by `internal/links/reach` and performs no I/O. Feed only
validated owner observations; never infer scope from an address or name. Current
Links capture uses one lifecycle lock and authenticated, connected Beacon answers.
The API and `network reach` are read-only. See
[ADR-046](docs/adr/046-evidence-based-reach.md).

The real two-node reach browser proof uses the same built command/race-test binary
and existing Playwright/axe settings:

```sh
BEACON_REACH_COMMAND_BINARY=/tmp/beacon-network BEACON_REACH_BROWSER_TEST_BINARY=/tmp/beacon-network.test node internal/ui/dashboard/reach.live.browser.cjs
```

Both nodes run the serve command. The script observes actual discovery/answers,
departure and policy-stopped monitoring, both languages/themes, 320px and axe;
no product API data is replaced. Classifier fixtures separately cover all six
specified states and failed-attempt/expiry rules without making public probes.


Private contact storage is owned by the supervised Links lifecycle alongside
transport, including when policy stops transport. Warm records and explicitly
accepted contacts are separate; importing a record cannot grant human trust.
Changes must retain atomic accept/name updates, wrong-key/corruption rejection,
expiry high-water marks, explicit safety confirmation and public/private API
separation. See [ADR-048](docs/adr/048-contact-invites-and-human-verification.md).

The actual two-node invite browser proof uses the built command/race-test binary,
Playwright/axe settings above, and a development-only independent QR reader.
Install `zxing-cpp==3.2.0` into an isolated Python directory and provide that path
as `BEACON_QR_READER_PATH`; Pillow must be available to the verification Python.
These are verification tools and are not dependencies of the shipped binary.

```sh
BEACON_CONTACTS_COMMAND_BINARY=/tmp/beacon-network BEACON_CONTACTS_BROWSER_TEST_BINARY=/tmp/beacon-network.test BEACON_QR_READER_PATH=/tmp/beacon-qr-reader node internal/ui/dashboard/contacts.live.browser.cjs
BEACON_CONTACTS_COMMAND_BINARY=/tmp/beacon-network BEACON_CONTACTS_BROWSER_TEST_BINARY=/tmp/beacon-network.test node internal/ui/dashboard/sms.live.browser.cjs
```

The SMS proof needs no QR reader. It exchanges actual API/CLI/UI codes with both
transports stopped, refuses a changed character, checks independent human trust,
private API boundaries and both languages/themes at 320px with axe. It does not
send carrier messages. The parser must retain one single-septet GSM7 message,
strict error/expiry checks and the complete existing SDK signature; see
[ADR-049](docs/adr/049-signed-sms-introductions.md).

Both serve instances, operator credentials, SQLite stores and CLI calls are real.
The script decodes each original PNG, imports its decoded text, checks independent
unverified/verified transitions, wrong comparisons, guest refusal, local names,
policy-disabled storage, drafts/focus, both languages/themes, 320px and axe. It
opens no external service and changes no installed OS setting. QR reader/camera
behavior on physical phones remains a separate field proof.

Signed address-book routes now use the same owned TCP/QUIC admission boundary.
Preserve exact peer/address source leases, SDK signature/expiry checks, one-use
persisted reservations, per-address consumption, shared backend cleanup and the
original eight actual LAN attempts/second limit. Message streams cannot redial
from an untagged peerstore cache. The 10000-tick test retains provenance and
persisted backoff checks, including database reopen; the real-host proof disables
discovery and wakes encrypted queued delivery by accepting a contact. Direct
transport fixtures state their explicit introduction without relaxing their
resource, cancellation, reach or timing assertions. See
[ADR-050](docs/adr/050-record-routing-and-dial-provenance.md).

Public-record exchange requires a fresh authenticated Beacon peer, rechecks
current policy, and opens only no-dial streams. Preserve strict frame/object/
record bounds, per-peer and global quotas across reconnect/scope restart, batch
signature validation before imports, and page reads before decryption. The
local encrypted self-record stores publication time and issue high-water;
listener updates and six-hour renewal cannot lose ordering on reopen. Imported
records never import petnames or human verification. Real TCP/QUIC tests cover
third-party learning/routing, unauthenticated zero-data refusal and malformed
signed replies; fuzz the new record-exchange objects for 60 seconds. Network's
lazy publication/quota details must remain available in both languages at 320px.
See [ADR-051](docs/adr/051-publication-and-authenticated-peer-exchange.md).

Seed operator regression uses `internal/ui/dashboard/seeds.live.browser.cjs`
with `BEACON_SEEDS_BROWSER_TEST_BINARY` (race-built cmd/beacon test binary),
`BEACON_SEEDS_COMMAND_BINARY` (actual CLI), the same local Playwright/axe paths
and optional `BEACON_SCREENSHOTS` directory. It owns the existing two-application
contact fixture, joins it on completion and keeps all requests on the local
origins. Axe is installed with test initialization; product CSP stays enforced.
Preserve both languages/themes, 320px, WCAG 2.2 AA, guest refusal, exact digest
consent, full signer evidence, raw duplicate-key refusal, stopped-transport
storage, export privacy and focus/draft assertions. List polling has one owned
timer and must not replace focused controls. New assets/catalogs remain lazy;
the initial core payload and its original budget stay unchanged. API signing
uses only the existing SDK identity and cannot approve/import its own result.
See [ADR-052](docs/adr/052-signed-seed-approvals-and-lan-routing.md) and
[ADR-053](docs/adr/053-private-seed-operator-workflows.md).

`internal/ui/dashboard/delivery.live.browser.cjs` uses
`BEACON_DELIVERY_TEST_BINARY` (race-built cmd/beacon test binary),
`BEACON_DELIVERY_COMMAND_BINARY` (actual CLI), local Playwright/axe and optional
`BEACON_SCREENSHOTS`. It owns two real applications and checks recipient commit,
private per-path API/CLI/UI evidence, deduplication, focus/disclosure/draft
retention, both languages/themes, 320px and WCAG 2.2 AA. Keep the original
recipient-ACK meaning, two-second offer deadline, request/transport limits and
first-load budgets. Core dispatcher tests use controlled adapters to prove
concurrent logical lanes; those tests do not prove a production Internet client.
Keep ciphertext copies independent, claims persisted before callbacks, bounded
history plus cumulative counts, and cancellation joined before releasing the
service. See [ADR-054](docs/adr/054-multipath-message-evidence.md).

Recipient receipt tests use the existing SDK and controlled forwarding adapters.
Keep the original author/recipient binding, exact versioned control format,
commit-before-return boundary, no receipt loops, and bounded encrypted evidence.
Callback results must merge concurrently committed recipient confirmations.
The shell browser fixture covers receipt-only and acceptance-plus-receipt
rendering; it does not establish actual Internet delivery. Production forwarding
adapters must own policy-admitted receipt return and retry. See
[ADR-055](docs/adr/055-authenticated-recipient-receipts.md).

The receipt outbox commits with the incoming message and uses the existing
Events worker/path admission. Preserve its generation/invocation leases,
canonical ciphertext reuse, 256 pending-return bound, private 200-offer snapshot,
record/database limits and commit/cancellation semantics. Only actual sender
consumption retires a return; forwarding acceptance remains pending. The real
two-app test discards the immediate receipt and proves its return through the
secure Links adapter. Public Internet completion/replay still needs a qualified
protocol; see [ADR-056](docs/adr/056-durable-recipient-receipt-returns.md).

Seed manifest version 2 supports signed WSS introductions through the existing
store/API/CLI/card. Preserve version-one canonical content/signatures, the
combined 32-introduction limit, strict signed JSON, every proof and exact reviewed
consent. The endpoint route/context proves only current source approval, never
transport admission. Source checks perform no DNS or network I/O and revocation
must cancel leases. The actual seeds browser includes endpoint-only review and
mixed lists with inert address text; it does not prove an Internet backend. Use
`BEACON_SEEDS_BROWSER_TEST_BINARY` and `BEACON_SEEDS_COMMAND_BINARY` for the owned
fixture. See [ADR-057](docs/adr/057-signed-internet-endpoint-introductions.md).

WAN admission stages remain separate from actual I/O. Preserve origin-based
durable retry, exact full-URL/IP permits, source revalidation/revocation, rolling
20/60/200 destination windows, non-resetting clock/history and conservative
admission counts. A future resolver/dialer must prove hostname/IP binding, policy
and address admission at actual I/O. Use the runtime's shared 32-total/four-
Internet connection budget and hold releases through backend retirement. The
resource-manager bridge keeps every original LAN/per-peer/stream limit. See
[ADR-058](docs/adr/058-durable-wan-admission-and-shared-connections.md).

## Desktop Icons And Bundles

`assets/favicon.svg` is the canonical flat Beam artwork. `make app-icons`
regenerates `packaging/icons/` and both icon-only Windows resource objects in
`cmd/beacon`. Generation uses the existing Playwright/Pillow development tools
and LLVM windres. Set `BEACON_PLAYWRIGHT`, `BEACON_CHROMIUM`, `BEACON_PYTHON` or
`BEACON_WINDRES` when their executables/modules are outside the normal lookup
paths. The Windows compiler must support both `x86_64-w64-mingw32` and
`aarch64-w64-mingw32` resource targets. Generated assets and resource objects are
checked in; ordinary zero-CGO builds need none of these generation tools.

For a focused Windows resource smoke after building the actual binaries, run
`scripts/appicons/windows-smoke.ps1 -Binaries ./bin/beacon.exe,./bin/beacon-cli.exe -PreviewDirectory ./bin/app-icon-preview`.
It loads resource data without running either executable, checks seven native
sizes and writes 256px previews. Inspect the previews. It does not install the
app or prove Explorer/installer/desktop interaction acceptance.

GoReleaser's macOS build writes its executable directly into
`Beacon.app/Contents/MacOS/beacon`. The post-build `scripts/appbundle` tool checks
the actual Mach-O, adds the ICNS and versioned Info.plist, and stages the latter
for the archive. The binary is archived exactly once with executable mode; its
bytes remain unchanged. The post-hook runs on the build host, even for a cross
target. The bundle is an agent that opens Beacon's existing browser interface,
without adding an empty native window or terminal. Linux DEB/RPM contents install
the desktop entry and scalable hicolor icon alongside `/usr/bin/beacon`.

Use the owner's current minimal-smoke direction during this handover. Signing,
publication, actual installer lifecycle and native macOS/Linux desktop acceptance
remain separate from resource decoding, bundle construction and config checks.
See [ADR-127](docs/adr/127-desktop-and-installer-icons.md).
