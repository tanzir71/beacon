# Build State

**Current milestone:** U1 runtime completion with B1/B2 dependency integration
**Last updated:** 2026-12-04
**Gate status:** iteration 87 complete isolated gate green; iteration 88 gate stopped at owner's request; smoke checks only going forward
**Iterations completed:** 87
**Latest implementation checkpoint:** iteration 176, preview published with acceptance deferred

## Current Verification Policy

On 2026-12-04 the owner authorized finishing release/publication now, deferring
testing and acceptance. ADR-167 records the single-tag v0.1.0-preview.4 exception,
project signing setup, offline shelf production and main /docs Pages publication.
The earlier remote/signing/publication holds are lifted for this work. No broad
milestone or native/field acceptance is completed by publication.

On 2026-12-02 the owner requested: "You should skip extensive testing, and only
do minimal smoke tests." This supersedes earlier instructions to run exhaustive
gates for ongoing implementation. Use focused smoke checks for changed behavior;
do not launch full gates, broad race/fuzz runs or browser matrices unless the
owner changes this direction. Existing tests and assertions remain intact.
Historical evidence remains recorded. Unverified field/release requirements and
known failures are not promoted to complete by this policy change.

## Milestone Progress

- [ ] U1 - The app's own skeleton
- [ ] B0 - New repository, the gate, and the landing page
- [ ] B1 - Identity and people on this network
- [ ] B2 - Messages on the LAN and over the internet
- [ ] B3 - Phones join by QR
- [ ] B4 - Invites and the address book
- [ ] B5 - Lighthouses, links beyond the LAN, reach
- [ ] B6 - Sites over peers
- [ ] B7 - Off-grid: saved copies, shelves, USB, fire drill
- [ ] B8 - Safety and squares
- [ ] B9 - Hardening and release 1.0

## Current Milestone Criteria

- [x] `cmd/beacon` starts one `internal/app` supervisor with four equal services: sites, links, events, ui.
- [x] First run asks for a display name and creates the identity key; adding a site is optional.
- [x] One configuration has sites, people, messages, network and safety sections; one state directory and HTTP port.
- [x] One left-rail shell: Reachable now Home with On this computer and fresh On this network evidence; hosting controls under Sites; no launchpad.
- [x] The CLI is organised by sites, people, messages, network, bundle and global commands. Area/global dispatch is implemented; full network/platform qualification remains separate.
- [x] One behavior-preserving commit moves reused code into the layout in section 7.3; gate green before and after.
- [x] Product-controlled shipped strings, generated output, environment variables and owned state use Beacon identifiers; history and unchanged user inputs remain distinct from product copy.
- [x] `beacon.json` and legacy-only site manifests are honoured, and neither is written.
- [x] `TestServiceFailureIsContained` proves independent panic containment for each of the four services.
- [ ] I1-I5 tests pass with unchanged meaning through the new skeleton.
- [x] Earlier documents are in docs/history, ADR-015 is rewritten, and both revision sections are recorded.

## B0 Criteria

- [ ] Unqualified default-scheduled `make check` acceptance is stable; see BLOCKED-U1-native-package-parallel.md.
- [ ] Beacon install/uninstall preserves an existing Dropserve installation; actual native per-user coexistence is proved at iteration 144, administrative/all-user scope remains open.
- [x] Landing translations have identical keys; generated pages are current.
- [x] HTML validation, 150 KB budget, and outside-resource checks pass.
- [x] Browser language precedence and privacy tests pass.
- [x] Both languages and themes pass axe AA and the 320 px layout check.
- [x] Empty release metadata produces no dead download links.
- [x] ADR-015, ADR-016 (S6) and ADR-017 (delivery paths) are written with verified evidence.
- [ ] Required main /docs publication and live demo are verified; historical main / URL-200 evidence does not establish the new publication tree.
- [ ] Demo transcript, commit, milestone tag, push, and binary pre-release exist.

## Starting Point

- The repository contains reused hosting code from `tanzir71/dropserve` at
  `1c1e433`, being fitted under Blackout Beacon's own application skeleton.
  That earlier project is prior work, not the base or specification of this app.
- Work directory: `D:\claude-upgrade-26\local-lan\beacon`.
- Repository: https://github.com/tanzir71/beacon.
- Cloned with `--no-tags`; source remote removed before adding Beacon origin.
- Neither the earlier hosting checkout nor Python prototype was modified.
- The prior build ledger is available in Git at `1c1e433:STATE.md`.
- The prior handover and ADRs 001-014 are historical references only, now moved
  unchanged into `docs/history/` under revision 1.2.

## Handover Revision 1.1 Applied

- Read and adopted on 2026-11-24. U1 now precedes B0; B2 is Messages on the LAN
  and over the internet. Added requirements are recorded, not claimed complete.
- There is one app with four equal services, not one product inside another.
- Internet delivery is optional: automatic offers every allowed available path;
  internet/beacon modes restrict paths; cautious implies beacon and mailbox-only.
- B1 adds I8: empty internet lists give zero WAN dials and no host literals
  outside seed lists. B2 adds S7, signed editable internet lists, max four
  connections, delivery-path labels, blocked-path tests and I12 deduplication.
- B5 adds fastest-path site/file selection and GP-8 internet-loss fallback.
- Refresh landing copy/designs from the authoritative sibling handover directory
  after U1. B0 adds the delivery rule, six FAQs, internet-delivery status,
  and ADR-017. No unchanged 1.0 copy is considered authoritative.

## Handover Revision 1.2 Applied

- Re-read revision 1.2 in full on 2026-11-24 after the owner's update. This
  document alone specifies Blackout Beacon; prior project documents bind nothing.
- Kept commits `2691ff8` and `0e553cf`, history, independent install identifiers,
  and the gate. No history rewrite or force push.
- Renamed Repository Bootstrap to Starting point, made U1 current, inserted
  all U1 criteria, renamed B2, and kept factual toolchain/test proof.
- Rewrote README/CONTRIBUTING/SECURITY, moved prior documents to history,
  replaced withdrawn ADR-015 with 015-one-app, put storage in ADR-018, and
  added delivery-path ADR-017. API documents explicitly note the U1 transition;
  the full API rewrite follows the app-owned shell/API implementation.
- Deleted the old landing page/screenshots. Hosting-centred setup/launchpad
  removal follows runtime restructuring; they are no longer presented as the
  product in active documentation. The move-only commit is separate from
  supervisor, configuration, identity, shell and CLI behavior changes.
- The old-name child environment decision is withdrawn. U1 emits only Beacon
  names and reads the legacy site manifest only without changing user files.
- Owner instruction at 2026-11-24T23:23Z: run no GitHub Actions. Use local
  equivalents; do not dispatch, rerun or push commits that trigger workflows.
  Local commits continue. External release/publication proofs stay pending.

## Iteration Evidence

### 1: Initial Gate Repair

- This shell initially had neither Go nor Make on PATH.
- Installed portable Go 1.27.4 under the approved temporary directory, verified
  SHA-256 `178ab98950ac69ab25069307dc6ade79f3816e414cce95b4da166a115cde1e7e`.
- Installed portable LLVM-MinGW 20261117 UCRT x86_64 for race tests, verified
  SHA-256 `4d002e330a0f703625aa5ccbc37e96f8f824413e163bfc7336774aabd2c3a412`.
- Existing Make: Android NDK 28.2.13676358 `prebuilt/windows-x86_64/bin`.
- Commands prepend these toolchain bin directories to process PATH. Race tests
  use CGO_ENABLED=1; every shipped cross-build and tray build forces 0.
- First full gate failed the TLS monitor's 250 ms deadline at 260.9589 ms and
  cleanup raced the still-writing goroutine. Joined the monitor after cancel,
  keeping the deadline and assertions. Twenty focused repetitions passed in
  0.03-0.05s; cold-start contention remains a recorded timing risk.
- `make check` and separate uncached `go test -race -count=3 ./...` exited 0.
- Committed as `2691ff8`.

### 2: Product Identifier Isolation

- Two new identity tests failed first on module, config/state/Apps roots, binary
  outputs, OS registrations and missing Beacon command/installer paths.
- Isolated the module, binaries, task, firewall, service, LaunchAgent, storage,
  API, sessions/CSRF, updates and release scripts. New installer AppId:
  `49BAE7EA-599A-4F46-A24B-7905900A85E9`.
- Preserved attribution, history, tests and prior documents. Kept legacy app
  manifest/environment contracts at that time; revision 1.2 now changes output.
- Focused tests and the full local gate exited 0. No OS task/firewall/trust or
  Tailscale action was run. This is not the side-by-side installer proof.
- Committed as `0e553cf`; pushed before the no-Actions instruction.
- No milestone tag or release was created.

### 3: U1 Gate Repair Before New Features

- Prior hosted run 45506076380 failed full lint and module-only security. It was
  read before the owner's no-Actions instruction. No workflow has been started,
  rerun or triggered since that instruction.
- Installed portable golangci-lint v2.15.0, verified SHA-256
  `cd7ea6063c95de245e17e5246e42bdc14bb221792c429dbd239ab3a6ade6ca6a`.
  Add its `golangci-lint-2.15.0-windows-amd64` directory to the temporary PATH.
- `make check` reproduced three errcheck failures locally. Child exit-status
  receives now explicitly document intentional discard during liveness/shutdown.
  Neither process behavior nor lint configuration was weakened.
- Local govulncheck reproduced eight x/net module advisories. Upgraded x/net
  v0.56.0 to the minimum all-fixed v0.62.0, requiring x/sys v0.49.0 and Go 1.26.0.
  Inspected module floors and BSD license; documented the new Go floor.
- The supported Go floor exposed deprecated ReverseProxy Director use. Moved
  to Rewrite, SetURL and SetXForwarded while preserving public Host and site
  prefixes. Proxy, cookie, download and WebSocket regression tests pass.
- Full `make check` exited 0: full lint `0 issues.`, race suite, version injection,
  Windows/Linux/macOS zero-CGO builds, tray build and shipped-file scan.
- Local Linux-target lint: `0 issues.`. Verbose govulncheck v1.7.0:
  `No vulnerabilities found.` across 20 modules including module-only results.
- Standalone gosec v2.29.0 could not decode Go 1.27 export data; used current
  v2.30.0 (Go floor 1.26) instead. `gosec -quiet ./...` exited 0. This is a
  local tooling workaround, not a source or rule exclusion. Tool-only modules
  were not added to the app's go.mod.
- Committed locally as `a832ce4`; not pushed.

### 4: Revision 1.2 Product Documents And History

- New history/product documentation assertions failed first on both root
  documents, all fourteen active prior ADRs, missing new ADRs and old framing.
- Moved the prior handover, blocker and ADRs unchanged under docs/history;
  added the required one-line historical notice. Replaced the withdrawn first
  ADR-015 draft with 015-one-app, added ADR-017 and moved storage to ADR-018.
- Rewrote README, CONTRIBUTING and SECURITY around this product, twelve
  invariants and delivery/safety requirements. Unimplemented guarantees and
  commands are explicitly labelled; no former dashboard screenshots are shown.
- Deleted docs/index.html and docs/screenshots as required. Retargeted existing
  outside-resource, installer-elevation, plain-copy and Sigstore assertions to
  active product docs; replaced the obsolete screenshot requirement with an
  assertion that neither superseded landing page nor screenshots are published.
  B0 must replace that interim absence assertion with real generated-page tests.
- The shipped-file scanner now exempts docs/history, instead of exempting the
  old root handover by name. Runtime scanning and all other checks remain.
- Updated repository description/topics to one app for messages, people and
  sites. Metadata editing runs no workflow and pushed no source commit.
- `go test ./scripts -count=1` and full local `make check` exited 0 with full
  lint, race tests, injection, three zero-CGO targets, tray and shipped scan.
- UI, setup, manifest compatibility and CLI runtime changes remain unchecked;
  no U1 completion claim is made by this documentation pass.

### 5: Test Watcher Ownership Repair Before The Move-Only Commit

- Pre-move full local `make check` was green. Mechanically moved 27 complete
  package trees and adjusted import/linker/source/fixture paths only.
- First post-move full race run failed `TestSSEStreamSurvivesThreeAppChanges`:
  `no apps-changed event for change 3` after 4.29 seconds. Full lint passed.
- This is treated as a failing flaky test, not accepted by retrying. Reversed
  only the uncommitted mechanical move and verified a clean worktree before
  recording this incident. Diagnosis/repair will be a separate [U1] commit so
  the eventual layout commit contains no behavior changes. No deadlines or
  event assertions have been weakened. No GitHub Actions were run.
- Diagnostic stress could not reproduce the original SSE timeout: isolated
  30/30, mixed live-watcher 50/50, traced mixed 50/50 and wider shuffled 15/15
  passed. Its exact cause remains unproven and is retained as a timing risk.
- Native Windows traces did prove orphaned test watchers falling back to the
  shared TEMP directory after their owned roots were removed. The independent
  ownership audit found 11 never-closed servers plus two fatal-path gaps.
- Added immediate cleanup ownership to all 13 constructor results across
  dashboard, preference and trust-lifecycle tests. Preserved explicit early
  Close calls and every assertion/deadline. Production code is unchanged.
- An invalid concurrent verification attempt ran two full fixture processes;
  they reached each other's command apps and failed on wrong response bodies.
  The 7400-7999 reservation map is process-local. Run whole suites sequentially,
  preserving each suite's usual internal parallelism; do not change test limits.
- With only one fixture suite active, full `make check` exited 0; shuffled
  `go test -race -count=3 -shuffle=on ./internal/server` exited 0 (59.177s).
- Full native-traced race suite exited 0 with zero `AddWith` calls for shared
  TEMP. This verifies the demonstrated watcher leak was removed, not that the
  original one-off SSE timeout's causality has been conclusively established.
- Committed separately as `b395409`, without runtime changes or a push.

### 6: Behavior-Preserving Package Relocation

- Full local `make check` passed immediately before and after the move, with
  full lint, the complete race suite, version injection, all three zero-CGO
  targets, optional tray and the shipped-file scan unchanged.
- Moved 27 complete package trees: hosting code to internal/sites, shared OS
  code to internal/platform, discovery to internal/links/discovery and the
  current dashboard/preferences to internal/ui. Package declarations and public
  APIs are unchanged. Kept embedded assets, platform files, tests and fixtures.
- Existing sites/app remains the hosted-site model; sites/supervisor remains
  the hosted-child-process manager. Neither is the future app supervisor.
- Updated only imports, linker symbols, fixture/source paths and the fuzz
  workflow's package targets. Editing workflow source did not execute it.
- A read-only mechanical verifier compared all 274 tracked files against HEAD
  with exactly the declared path transformations and gofmt. It found no other
  content changes; resources are byte-identical. This STATE entry is the sole
  additional non-path bookkeeping change in the refactor commit.
- The moved server race suite passed in 37.414s. No GitHub Actions, source
  pushes, OS registration changes or dependency changes were performed.
- The executable still has the earlier entry-point behavior until the next
  U1 iterations; this move is not app-supervisor or unified-shell completion.
- Committed locally as `2c9fcbf`, after the separate `b395409` ownership fix.

### 7: Independent Application Supervisor Core

- Added failing tests in the newly free internal/app package first; compilation
  failed on absent Service, Options and Supervisor definitions as expected.
- Added a stdlib-only supervisor requiring exactly sites, links, events and ui.
  Each service has its own cancellation context, panic boundary, bounded
  exponential retry delay, status facts and independent lifecycle controls.
- Cancellation joins all service invocations. Restart does not overlap the old
  and replacement invocations. Normal shutdown is not counted as a failure;
  unexpected clean exits are failures, and sibling failures never cancel peers.
- Service entry points must honor cancellation and join their internal workers;
  worker failures must return to the supervised entry point, not panic in an
  unowned goroutine. Lifecycle state is explicitly not reach/readiness evidence.
- `TestServiceFailureIsContained` injects a panic into each of four service
  areas and verifies restart without restarting/failing the other three.
  Other tests cover independent controls, retry timing, cancellation of a
  one-hour backoff, invalid setup, concurrent Run rejection, early clean exits,
  constructor/snapshot ownership, and already-canceled parent startup.
- `go test -race -count=100 -shuffle=on ./internal/app` exited 0 (14.224s).
  Full local `make check` exited 0 with full lint, complete race suite, injection,
  zero-CGO targets, tray and shipped-file scanning. No dependencies were added.
- This is the supervisor core, not command-entry-point integration: actual
  services are not yet wired through it. The corresponding U1 integration
  criteria deliberately remain unchecked until cmd/beacon starts all four.
- Independent lifecycle review found no concrete defect, but identified missing
  cleanup-joining and exponential-policy proofs. Added blocked-cleanup tests
  proving no overlapping replacement, concurrent Stop/Start while draining,
  and no application return before final cleanup. Extracted the pure backoff
  policy to test growth, saturation, healthy-run reset and overflow bounds
  without wall-clock-dependent assertions. The real timer delay remains tested.
- Local native/Linux standalone gosec and module security checks were clean in
  the prior gate repair. No GitHub Actions or pushes were run in this iteration.
- Committed locally as `8537f05`.

### 8: Shared HTTP Transport Ownership

- Startup ownership review found that shared HTTP/TLS types still lived under
  sites/server, and the site snapshot still constructs UI. Wrapping that server
  unchanged would not make four equal independently owned services.
- New `TestSharedHTTPTransportIsNotOwnedBySites` failed first on the absent
  platform package. It now enforces transport implementation outside Sites and
  forbids dependencies from production transport code into app service packages.
- Moved ListenerRuntime, HTTPSRuntime and their shared 256-connection limiter to
  internal/platform/httptransport. Updated command/controller callers directly;
  no compatibility aliases or service-specific listening ports were introduced.
- Kept the same common access-wrapped handler for HTTP and optional HTTPS.
  Listener acquisition/recovery, deadlines, certificate/trust semantics and
  current handler composition are unchanged. Moved all existing TLS/recovery/
  limiter tests with their assertions intact; kept site-log limits under Sites.
- Focused race tests for transport and scripts exited 0. Full local `make check`
  exited 0: full lint, race suite (sites/server 45.288s), version injection,
  three zero-CGO targets, tray and shipped-file scan. No dependencies added.
- This is a prerequisite boundary extraction, not completed four-service wiring.
  UI snapshot/preferences and stream lifetimes still need separation from Sites.
  Site constructor rollback and joining the discovery monitor are also needed
  before repeatedly restarting those resources under the app supervisor.
- U1 explicitly permits clean empty links/events shells; dashboard SSE is only
  invalidation plumbing and must not be misrepresented as the messaging service.
- No GitHub Actions, pushes, OS trust or public-exposure actions were performed.
- Committed locally as `e651790`.

### 9: Independent UI Site Views And Raw Site Publication

- Added failing tests first for independent UI state, UI rebuild failure versus
  new site routes, cloned presentation data and last-good UI publication.
- Added indexer.Snapshot as the raw site-data boundary with deep Clone ownership
  for entries, search filenames, warnings and discovered database allowlists.
- Moved preferences, last-use/pinned/hidden ordering, UI index persistence,
  discovered-database presentation callbacks and last-good HTTP handler ownership
  into ui.SiteView. A UI preference update no longer rescans or rebuilds sites;
  strengthened the existing durable-preferences integration test to assert this.
- Site routing snapshots no longer contain a dashboard handler. Options.Publish
  transfers raw data to an external UI owner after routes are published, without
  opening UI preferences, writing its cache or rendering interface assets.
  The callback must enqueue without blocking; the following UI service will
  provide that bounded receiver under its own supervised context.
- Nil Publish keeps the current standalone constructor behavior for existing
  CLI/tests/scripts during migration. This is not full command-entry-point
  integration: production startup must explicitly select the external boundary
  and keep UI ownership separate before the U1 wiring criterion is checked.
- Proved corrupt UI preferences do not prevent externally published Sites from
  starting; failed UI cache persistence does not prevent a newly added route;
  and an independently constructed UI's root/status keep answering after the
  site owner closes. These are boundary proofs, not full service panic injection.
- An independent review found no concrete correctness/concurrency defect.
  Fixed one local revive builtin-shadowing finding without changing lint rules.
- Full local `make check` exited 0 with full lint, race suite (sites/server
  18.129s), version injection, three zero-CGO targets, tray and shipped scan.
- Shuffled race repetitions: UI/indexer 50 times (4.844s / 4.587s), plus the
  port-free boundary/preferences integration group 20 times (3.495s), all green.
- No dependencies, GitHub Actions, pushes, trust or exposure changes.
- Committed locally as `13d8a57`.

### 10: Owned Restart Work And Native Gate Diagnostics

- The proposed UI entrypoint passed its new tests first and 20 shuffled race
  repetitions (2.817s). It is not committed or selected by cmd/beacon.
- Its full gate passed lint but failed two timing-sensitive server cases:
  `TestRapidChangesAreDebounced`: `burst did not settle: apps=0 rebuilds=0`
  after 3.93s; `TestHealthyCommandIsRestartedAfterLaterExit`: never reached
  run 2 within its existing deadline, last response the starting page (11.34s).
- Treat this as a red gate, not a pass obtained by retry. Paused all new UI
  entrypoint work and moved its two untracked files, byte-preserving, to
  `C:\Users\tanzir\AppData\Local\Temp\kilo\beacon-ui-service.pending.go`
  and `beacon-ui-service.pending_test.go`. Reverted only the pending generic
  test-helper signature; verified git status clean at 13d8a57 before this note.
- Read-only diagnosis ran one traced native server suite: passed 22.292s;
  RapidChanges 2.71s and command restart 6.34s. No shared-TEMP watches among
  288 registrations. This was non-reproduction, not accepted as a repair.
- UI lifecycle review identified two additional proofs for eventual restoration:
  post-Ready renderer failure must cancel/join a held request and allow restart;
  overlapping Run must be rejected while joining. Narrow its panic comment to
  renderer panics; ordinary request panics follow net/http per-request isolation.
  These review items remain pending until the red gate is repaired.
- No GitHub Actions, pushes or source-checkout changes outside Beacon.
- A deterministic new test failed before repair: a blocked OnChange held the
  notification caller for over five seconds. Replaced direct callbacks with one
  owned, serialized, coalescing worker, not untracked goroutines. A blocked
  callback now cannot stop the restart monitor reaching its replacement attempt.
- Joined callback/startup/monitor work and made concurrent Close callers wait
  for the same completed shutdown. Manager cancellation precedes startup locks;
  startup/health/retry timers observe it. Server cancellation now precedes
  activity/watcher joins. Constructor errors roll back and join acquired state.
- Callback panics are reported on an owner-facing error stream, recorded for
  diagnostics/Close, and do not permanently disable later notifications. The
  future Sites Run must observe Server.ServiceErrors when wiring the app.
- Added watcher event/debounce/active-reconcile/error evidence and nonblocking
  command-operation/log evidence to failure reports. Kept all prior deadlines,
  assertions and intra-package test parallelism unchanged.
- Default full-gate attempts still failed intermittently: one showed apps=20,
  rebuilds=1 with reconciliation active; another showed restart ManagerBusy
  and only 8.9867ms of notification work. Root causes remain unproven.
- Focused race proofs passed 20 shuffled repetitions after review fixes. A
  second independent review found both shutdown/error findings resolved and
  no concrete regression in the resulting lifetime/WaitGroup/atomic ordering.
- The full native `make check` exited 0 with process-local GOFLAGS=-p=1:
  full lint, all race tests (server 17.031s), injection, three zero-CGO targets,
  tray and shipped scan. This is a local package-scheduling workaround, not
  unqualified acceptance or proof that scheduling caused the original failures.
- After three failing default validation iterations, recorded
  BLOCKED-U1-native-package-parallel.md and left that acceptance criterion open.
  Gate/CI source was not changed to serialize or skip tests. Future default
  validation must be uncached to avoid reusing this serialized passing result.
- Committed locally as `89d3e93`.

### 11: Independently Owned UI Entrypoint

- Restored the pending UI service and its original tests, whose first red
  compilation was recorded before implementation in iteration 10. Restored the
  generic http.Handler test helper. Temporary pending copies have been moved
  back into the repository, not left as divergent source copies.
- ui.Service.Run now owns preference loading and rendering. Its source receiver
  clones data and retains one latest snapshot plus one coalesced notification,
  without waiting on rendering or UI file I/O, including while the UI is stopped.
- A stable ServeHTTP handler admits requests under the current invocation,
  merges service cancellation into request contexts, and counts work for joined
  shutdown. Failed/stopped invocations withdraw readiness; replacement Run is
  rejected until old requests finish. No listeners or workers start in New.
- Clarified renderer panic propagation versus normal net/http per-request panic
  handling. Added both post-Ready error and panic proofs: parent remains live,
  admitted request is canceled/held in cleanup, overlapping Run is rejected,
  failure is preserved, and the next Run renders the latest queued snapshot.
- Normal shutdown, canceled startup, option refresh, corrupted-preference
  recovery, deep ownership and bounded backlog are also covered. All UI tests
  passed 100 shuffled native race repetitions (35.728s). Independent review
  found the earlier proof gaps resolved and no concrete new flaw.
- The native full gate later failed even with GOFLAGS=-p=1: SSE, slow-command,
  rename and debounce cases (server 194.548s). That comparison is no longer
  treated as a reliable workaround. No timeout, assertion or CI change was made.
- Read-only host inspection after the run showed 68% CPU use, about 23 GiB free
  memory, no measured disk queue at that instant, and unrelated development
  processes. These snapshots are not proof of causality; none was terminated.
- Existing Docker Desktop was started locally for isolated validation. Optional
  Pinokio search could not connect to its configured control plane; no app was
  downloaded through it. No remote validation host or GitHub Actions was used.
- Built `beacon-local-check:20261125` from official Go 1.27.4/Node 24 images,
  with Python/PHP and full lint. Verified Linux linter archive SHA-256
  `9b7fe6a6bf6334b98decf8d86b11415ea7889afdabdd1959fdce23af2a9ebcea`.
- Container setup differences were corrected, not hidden: Python executable
  alias; --init for orphan reaping; Git executable modes restored after copying
  from Windows. Observed static fixture mode 755 before / 644 after normalization
  of 287 tracked files. Contents and application/tests were not altered.
- The corrected offline Linux full gate exited 0: format, full lint, race tests
  (server 10.280s), injection, Windows/Linux/macOS zero-CGO builds, optional tray
  and shipped-file scan. Four CPUs / 6 GiB, /tmp executable tmpfs, no network or
  published ports, copied source rather than a writable host mount; no GOFLAGS.
- Reusable machine-local setup is in approved temporary files:
  `C:\Users\tanzir\AppData\Local\Temp\kilo\beacon-check.Dockerfile` and
  `beacon-linux-check.cjs`. Build cache volume: beacon-go-build-cache. The stopped
  owned container beacon-ui-validation-debug holds the validated snapshot and
  can be removed before the next fresh-copy run. Keep Docker engine available.
- This is a component entrypoint, not completed command wiring or a new visual
  shell. Windows acceptance stays open; no U1/B0 completion, pushes, Actions,
  application dependencies, trust changes or public exposure are claimed.
- Committed as `0d6c9df`; the owner subsequently requested publication of all
  local commits. All nine ahead-of-origin commits were pushed. Repository Actions
  were disabled before that push and remain disabled; no workflow was dispatched.

### 12: Repair The Actual GitHub Pages Publishing Root

- Owner set Pages to main / and reported that it rendered the README. Verified
  Pages source main /, legacy build, public URL https://tanzir71.github.io/beacon/.
  Root index.html was absent: the README fallback was not a landing-page deploy.
- This owner-requested public-site correction takes priority over the normal
  U1-before-B0 implementation order. It does not complete U1 or all of B0.
- Added a real root index.html plus en/index.html and bn/index.html generated
  from one Go template and matched local English/Banglish dictionaries. Added
  .nojekyll, local stylesheet/script, self-hosted Anek Latin and its OFL license,
  README website/language links, and make landing. No remote font/script CDN.
- Followed supplied flat Beam/night/day design, with clearly labelled sample
  interface and reach examples. Prominent development notice and status table
  distinguish plans from shipped capabilities. No fake or dead binary links.
- Language selection uses explicit query, saved choice and browser language;
  manual links work without JS. Theme persists; mobile shares the page link.
  No country lookup or analytics is performed. S6/ADR-016 and owner read-aloud
  review remain pending; do not claim complete B0 language-selection acceptance.
- Generator tests failed before implementation, then passed stale-output,
  equal-key, full-root-HTML, six-FAQ, no-unverified-download and initial-byte
  checks: root 74,963 bytes, English 74,977, Banglish 74,606 including CSS/JS/font.
- html-validate 11.22.1 passed all three outputs after fixing doctype/group
  semantics. Playwright with axe 4.12.1 passed WCAG AA including 2.2 tags for
  both languages, day/night and 1440/320 px: no overflow, external requests or
  script errors. Language precedence, theme persistence and reach demo passed.
- Full offline Linux gate exited 0 with full lint, race tests, generation tests,
  injection, all three zero-CGO targets, tray and shipped-file scan. Native
  Windows timing acceptance remains open as previously recorded.
- Committed and pushed as `513989b`. Verified live on 2026-11-25 after the
  configured Pages deployment: root serves the real hero/landing document with
  HTTP 200 rather than the README; /en/ and /bn/ serve their correct language
  documents; CSS, JavaScript and the local font all return HTTP 200.
- Repository About homepage is https://tanzir71.github.io/beacon/, matching the
  README links. Repository Actions remain disabled. No workflow or manual build
  was dispatched; used the owner's configured main / Pages source.
- The temporary loopback preview server was stopped after browser validation.

### 13: Full Application Runtime And Protocol Integration Checkpoint

- Owner requested the full app and release, not another hosting-engine preview.
  Do not publish an incomplete build as the full product or claim B1-B9 done.
- Added app.Runtime and changed the executable to start its single supervisor
  with independently owned Sites, Links, Events and UI. Sites owns optional
  runtime managers; Links owns both local discovery and peer-host work; Events
  owns the encrypted store; UI owns rendering and its HTTP requests. Shared
  HTTP/TLS transport remains outside these service lifetimes.
- Startup now waits for the matching initial site/UI publication before serving
  requests, preserving the existing persisted-port fallback contract. Shutdown
  cancels streams and joins services before stopping shared listeners. Update
  and config watcher tasks are joined rather than untracked goroutines.
- Integrated runtime tests prove real Sites/UI stop independently, partial setup
  rolls back, SSE cancels on service stop, and injected failures in each service
  do not restart siblings. Focused native runtime/CLI race tests passed after
  fixing an initial-publication race; no deadline/assertion was relaxed.
- Added actual identity/S1 implementation: one strict persisted secp256k1 scalar
  shared by SDK Nostr signing and libp2p authentication. Owner-only Windows DACL,
  concurrent creation, corruption rejection, NIP-44/17/59 and authenticated
  loopback QUIC/TCP-Noise exchange are tested. ADR-019 records dependency
  versions, floors and licenses; Go 1.26 floor and zero-CGO requirements remain.
- Canonical TOML now writes five sections; identity-first setup requires a name,
  creates the protected key, and optionally registers an untouched folder. No
  example-site creation or required default folder. Automatic update checks are
  opt-in to avoid a hidden WAN dial with empty internet lists.
- Added real LAN links and encrypted Events modules. Direct authenticated ACK
  follows recipient SQLite commit, not just a socket write. Local message
  records use library NIP-44 self-encryption; stable NIP-17 giftwraps are retried
  and rumor IDs deduplicate. ErrNoPath preserves queued messages without
  exhausting the rejection budget. No internet relay/default bootstrap is used.
- Main now wires these modules to real People/Messages callbacks and the new
  Home/Sites shell. Operator message APIs are loopback-only until explicit guest
  authorization exists; an unpaired LAN browser cannot read or send host DMs.
  Cautious/mailbox-only/internet-only policies do not silently use direct peers.
- Added functional sites/people/messages/network CLI dispatch with local-only
  bounded HTTP and existing Origin/CSRF checks. Canonical beacon.json now takes
  precedence over read-only legacy manifests; child environments emit Beacon
  names, not earlier-product names. Combined verification is recorded below.
- The initial denied-address integration exposed candidate policy checks
  spending the actual dial budget. The transport wrapper now reserves the
  unchanged rate budget only immediately before I/O, and address ranking avoids
  exhausting the unchanged per-peer connection cap. WAN/DNS rejection remains.
  Two real applications now verify durable recipient ACK and offline recovery.
- Embedded khatru/SQLite S2 and a bounded real NIP-77 S3 stream spike pass. The
  signed offline bundle primitive is implemented separately, with no app/CLI
  integration or passphrase encryption claim. Production S3 scheduling, internet
  multipath, phone guests, address-book introductions, peer sites, field drills
  and the remaining B8/B9 proofs stay open.
- The requested Beam favicon is generated in all three landing entrypoints.
  No release, Actions run or public deployment is part of this checkpoint.

#### Combined gate repair and verification

- The first continuation gate failed three native lint checks. Closed the
  rejected test HTTP responses, annotated the fixed temporary key-read path,
  and added actual desktop credential reload/missing-key regression coverage.
  The operator capability stays self-encrypted in local state and never appears
  in public status, HTTP queries, static requests or redirected requests.
- Updated two obsolete launchpad/autofocus assertions to the required Reachable
  now shell, retaining routing/status checks. Copy review now inspects the actual
  first-run wizard rather than the deleted example-site asset and normalizes
  escaped apostrophes before checking the unchanged safety copy.
- Real multicast tests were discovering legitimate nodes from other test
  processes. Pair assertions now check both intended transport/event identities
  rather than claiming exclusive LAN ownership. The 60-second zero-peer audit
  uses a unique test-only mDNS service name, retaining real multicast, its full
  duration and zero actual dial assertion. Production uses its unchanged name.
- The Windows concurrent bundle test failed for real. Preserved the hidden
  verification error and reproduced transient DELETE/share conflicts. A native
  non-replacing move alone did not fix winner verification; that failing stress
  result was retained rather than accepted on retry. Deterministic held-handle
  tests then failed on the exact OpenRoot sharing violation before the repair.
- Publication now uses non-replacing Windows MoveFileEx with extended path
  support. Narrow, cancelable 500 ms waits handle temporary staging locks and
  only OpenRoot sharing violations; permission/path/content checks still fail
  closed. Permanent locks, cancellation, long paths and no-overwrite are tested.
  Final 1,000 race-enabled eight-way first-import repetitions passed (369.950s).
- The first Linux lint found unsafe UID narrowing and deliberate insecure-mode
  test fixtures. Compared UIDs through int64 and documented only the intentional
  negative fixtures and owned temporary-file cleanup; no lint rules changed.
- Linux race testing exposed an additional upstream SDK send/close race.
  ADR-023 records the maintained pinned source subset and existing-mutex fix.
  All 93 source/metadata files have original hashes; only subscription.go differs.
  Cryptographic implementations are unchanged. Both real relay lifecycle and
  concurrent publish/unsubscribe tests passed 20 native race repetitions
  (39.872s). Module verification and tidy pass; SDK cache files were untouched.
- The fixture-backed browser suite passed actual form callbacks, message-state
  rendering, registration/reconciliation, keyboard/focus behavior, error states,
  operator-token privacy and axe AA in both themes at desktop and 320 px widths.
  This is browser/API-contract evidence alongside the real two-node Go flow;
  it is not a phone-pairing or public internet-delivery claim.
- Full isolated Linux gate exited 0: format, full lint (0 issues), race suite,
  version injection, Windows/Linux/macOS zero-CGO builds, optional Windows tray
  and shipped-file scan. Runtime/CLI 10.664s, Events 25.347s, Links 62.404s.
  The network-none setup lacked a multicast interface; the final container used
  an internal-only Docker LAN with no WAN route or published ports, four CPUs,
  6 GiB and an executable temporary filesystem. Copied source/Git modes were
  normalized inside the container; there was no writable host source mount.
- One uncached Windows comparison overlapped container compilation and failed
  timing checks across CLI, setup, TLS, discovery and site watchers. This was an
  orchestration mistake and not isolated Windows acceptance or a demonstrated
  new source cause. Its transcript is retained. No deadline, assertion or
  package-scheduling rule changed.
- With container work stopped, the sequential uncached native suite passed
  Runtime/CLI (33.981s), Events (77.059s), Bundle (42.889s), identity, setup, TLS,
  UI and scripts. It still failed mDNS restart readiness at its unchanged 5s
  bound and the slow-command publication check (construction 1.9200383s).
  The exact native causes remain unproven; this is not a green Windows gate.
  Extended the existing blocker with these facts rather than retrying unchanged
  tests to claim a repair. I1-I5/U1/native acceptance remain unchecked.
- Rewrote the current API/development README to describe the implemented shell,
  operator authorization and stored delivery evidence. No milestone was marked
  complete, and there was no push, tag, release or GitHub Actions run.

### 14: Working Site Actions In The Area CLI

- Re-read STATE and the U1/CLI requirements. Worktree was clean at `5dfddfa`;
  the preceding goal turn was progress. The full isolated Linux baseline gate
  exited 0 before implementation. Historical native timing acceptance stays open.
- Added failing area-CLI regressions first (missing opener dispatch), then
  implemented `sites logs SLUG`, `sites restart SLUG` and `sites open SLUG`.
  Logs return the actual command snapshot; restart reports only acknowledgment
  of the request, never invented readiness. Existing CSRF/Origin checks apply.
- Open validates the requested slug, matching metadata identity, ready status
  and canonical local site path. A further failing real separate-origin test
  required using a confirmed child port for sites with absolute paths. The
  chosen origin must match the recorded loopback host and child port, with no
  credentials, query, fragment, external authority or substitution of Home.
  Operator capabilities are not put into site navigation URLs.
- Primary help now presents site actions under Sites. Earlier root aliases
  retain their behavior for local compatibility but are not the primary help.
  The full CLI criterion stays open: invite/accept, reach/paths/lighthouse/drill
  and complete bundle workflows are still unfinished, not represented by stubs.
- Hardened the shared bounded local API reader: null, trailing JSON values and
  responses above 4 MiB fail explicitly. An initial valid prefix can no longer
  turn an oversized/ambiguous response into a stored fact or browser action.
- Tests cover real dashboard restart/CSRF callbacks, log snapshots, missing and
  unavailable sites, slug rejection before state I/O, launcher failure, unsafe
  metadata and child origins, a real Runtime serving the opened static site,
  static-site logs/restart refusal, and a real separate-origin site response.
  Focused native race checks passed, ending at 6.677s; no full native retry or
  claim that the historical timing blocker is resolved.
- Initial full Linux lint found a backslash fixture spelling false positive
  and an HTTP test request without context. Corrected the fixture component and
  added a bounded request context, keeping all rules and assertions enabled.
  Final full isolated Linux gate exited 0: format, full lint, all race tests
  (CLI 9.927s), version injection, three zero-CGO targets, optional tray and
  shipped-file scan. All suites ran sequentially. README lists the new commands.
- No dependencies, site files, OS trust/firewall registrations, remote source,
  GitHub Actions, pushes, tags, milestone claims or releases changed.

### 15: Product Copy Across Manifest Diagnostics And Owned State

- Re-read STATE after `661f202`; the fresh isolated Linux baseline gate exited 0.
  New regression tests failed first on malformed-manifest warnings, filesystem
  errors, scanner warning locations, access-denied HTML and four shipped strings.
- Canonical and compatibility manifests remain read-only and keep canonical
  precedence. Parse messages now describe the site manifest; read errors retain
  the quoted real site directory and underlying filesystem cause without
  formatting the compatibility filename through os.PathError.
- Manifest warnings identify their existing site directory instead of inventing
  an earlier-product filename (including for sites with only beacon.json).
  Missing-index fallback and warning codes remain intact. Visibility denial
  explains beacon.json; 403, HEAD behavior and correct content lengths remain.
- A full Runtime/API/state test found a further real leak: the persisted search
  index included root manifest filenames as searchable content. A failing index
  regression confirmed it. Centralized control-file identification in Sites/app
  and excluded both root manifests from the filename index. Nested user assets
  remain searchable, and no source file is renamed, edited or created.
- Added a shipped-copy audit covering source string literals, help, assets,
  generated pages, environment/config identifiers and active documentation.
  It decodes Go literals and checks all letter cases. The sole old-name literal
  is the mandated compatibility input constant, private to the control-file
  package. Test fixtures, the build ledger and historical documents are not
  application copy; arbitrary user content is not rebranded or edited.
- Focused native race tests passed for App, detection, indexing, scanning,
  routing and scripts. The full Runtime test verifies both API warning surfaces,
  the real persisted index and all owned state after joined shutdown, live static
  fallback, unchanged manifest bytes/inode/mtime and no new site files.
- The first full lint rejected a test walker read. Changed that check to a
  confined os.Root read after shutdown, rather than weakening the rule. Final
  full isolated Linux gate exited 0: full lint, race suite (Runtime 1.436s,
  Sites/server 9.890s), version injection, three zero-CGO targets, optional tray
  and shipped scan. All suites remained sequential; native timing stays open.
- No dependency, OS registration, remote source, Actions, push, tag or release
  changed. The product-identifier criterion now has direct source/runtime/state
  evidence. U1 and the complete CLI/I1-I5 acceptance are still incomplete.

### 16: Isolate Site Inspection Failures Without Accepting Bad Registrations

- Re-read STATE at `9c3d7d6`; the full isolated Linux baseline gate exited 0.
  New scanner regressions failed on unreadable manifest/Procfile inputs, invalid
  package JSON and missing registrations; the actual Runtime regression could
  not publish healthy sites before repair.
- Scans now skip only the uninspectable site, root or registered path and retain
  an operator warning with its real location and cause. A non-directory root
  is diagnosed consistently on Windows and Linux. Source inputs remain read-only;
  registrations stay configured so they can return on a later scan.
- A site claims its slug only after successful inspection. A broken earlier
  entry cannot rename a healthy same-named site or invent a collision warning.
  Repair restores the normal ordered collision behavior.
- The first full gate exposed the existing atomic hot-configuration assertion:
  a newly requested missing registration must not replace the last good state.
  Kept that test unchanged and added tests for new uninspectable registrations
  versus existing registrations that disappear. Preflight only new registrations
  before changing configuration; existing missing inputs remain isolated.
- Runtime tests cover actual routes and the UI index, truthful status warnings,
  no exposure of uninspected sites, zero Sites failures/restarts, unchanged bad
  input bytes, owner repair and registration recovery. A later bad update removes
  its previous route while another newly added site and healthy neighbors work.
- Focused native race tests pass for scanner, Runtime and hot reload. Lint first
  rejected a test file read; the assertion now reads through a confined os.Root.
  Final full isolated Linux gate exited 0: full lint, all race tests (Runtime
  1.448s, Sites/server 9.007s), version injection, three zero-CGO targets, optional
  tray and shipped scan. No checks, deadlines or scheduling flags changed.
- U1/I1-I5 and native timing acceptance remain open. The native watch constructor
  can still fail globally on an unreadable root/tree; that separate I4 path is
  next. No dependencies, remote source, Actions, pushes, tags or releases changed.

### 17: Keep Native Watching Alive Beside Failed Roots And Subtrees

- Re-read STATE at `9927dbc`; a fresh isolated Linux baseline gate exited 0.
  Failing tests then reproduced a real self-referencing filesystem link: native
  watcher construction aborted, and the actual Runtime returned 503 for a
  healthy root with Sites in backoff. Other services remained independent.
- Watch refresh now attempts every root, site and readable sibling subtree
  within the existing depth/watch limits. Local failures are accumulated with
  their paths in LastRefreshError rather than aborting all watching. The initial
  diagnostic is retained; a successful later refresh clears it and reinstalls
  watches after repair. Failure to create the native watcher itself stays fatal.
- The runtime regression verifies healthy serving, an operator root warning,
  a newly added file reaching the real UI index/route within two seconds using
  the normal native debounce, and no Sites failure/restart. This also passed
  natively on Windows (0.61s), alongside watch-budget and root-recovery checks.
- Added a real mode-000 subtree test. The privileged Linux gate and Windows
  cannot exercise that denial, so it explicitly skips there. Separately built
  its race-instrumented test binary and ran it as uid/gid 65534 in an offline
  Linux container: the preceding implementation failed on permission denied;
  the new code passed. It verifies native events from a healthy site and a
  readable sibling, diagnostic recovery and events from the repaired subtree.
- A focused run briefly overlapped a restarted gate during reproduction; that
  validation run is discarded. Subsequent focused checks and the final gate ran
  sequentially. Lint required two narrowly documented G302 exceptions to restore
  owner traversal on a test-owned directory; no lint rule or test limit changed.
- Final full isolated Linux gate exited 0: full lint, race suite (Runtime 1.939s,
  Sites/server 8.566s, watcher 1.055s), version injection, three zero-CGO targets,
  optional tray and shipped scan. U1/I1-I5 and native full-suite timing remain
  open. No dependencies, Actions, push, tag, release or site-source writes.

### 18: Isolate Returned Handler Errors And Restore Repaired Sites

- Re-read STATE at `4b60993`; a fresh isolated Linux baseline gate exited 0.
  The preceding goal turn made progress. New actual-Runtime tests first failed
  with healthy sites returning 503: a directory at one command's log-file path
  aborted Sites startup in both synchronous and asynchronous modes. A returned
  PHP handler error caused the same service-wide failure.
- Routing rebuilds now retain only successfully constructed site handlers and
  their observed metadata, with site_handler_unavailable warnings identifying
  the failed site and actual cause. Failed handlers are neither mounted nor
  indexed; no PHP source/static fallback is exposed. Each iteration owns its
  error so a preceding failure cannot contaminate the next healthy site.
- Tests run real Node sites beside the log failure, verify static and command
  neighbors plus truthful UI index/status, remove the test-owned blocker and
  confirm recovery. PHP tests also withdraw a previously valid route on a later
  error while publishing a newly added healthy site. No ordinary handler error
  restarts any of the four application services.
- Kept panic containment behavior and its tests unchanged. The constructor
  rollback test now causes a real service-owned state-storage error after
  acquiring preferences and the manager, rather than using an ordinary site
  error as its trigger. It retains the original error-chain and worker-join
  assertions; constructor-fatal resource cleanup still has direct coverage.
- Focused native race tests passed for both modes, PHP recovery, constructor
  rollback and independent service panic containment (Runtime 2.074s). Final
  full isolated Linux gate exited 0: full lint, all race tests (Runtime 2.539s,
  Sites/server 15.834s), version injection, three zero-CGO targets, tray and
  shipped-file scan. All suites ran sequentially; no deadlines/rules changed.
- U1 remains open for the complete CLI and I1-I5 acceptance with native timing
  proof. No dependencies, Actions, remote source, pushes, tags or releases changed.

### 19: B0 Country-Based Language Choice And Browser Privacy Proof

- Re-read STATE at `48a08ec`; the fresh isolated Linux baseline gate exited 0.
  The new browser regression failed first because the default/no-JavaScript
  document was English. Existing code also omitted the required country request,
  Dhaka fallback, canonical preference key and explicit no-JavaScript link.
- The default document now starts in Banglish. Query then beacon.lang wins,
  persists explicit choices and skips the lookup. Otherwise the default entry
  document makes one country request: BD stays Banglish; other countries use
  location.replace to English. Direct localized documents make no extra lookup.
- The request omits credentials and Referer, disables cache and refuses redirects.
  Its 1,500 ms controller covers fetch and body reading. Failure, malformed data,
  bad status or timeout uses Asia/Dhaka or a Bengali browser, then English.
  Storage denial leaves the page working; choosing a language cancels pending
  inference. Navigation and footer choices both persist. No inferred location or
  visitor IP is saved. One endpoint constant is confined to the landing script.
- S6 real-browser proof: normal Chromium loaded the live Pages origin with HTTP
  200, then read GeoJS's country JSON as a CORS response with HTTP 200 (BD).
  First request took 404 ms; the header-capture request took 77 ms and confirmed
  Access-Control-Allow-Origin *, the actual Pages Origin, and no Cookie/Referer.
  Only the country and protocol facts were recorded, not the visitor's IP.
  ADR-016 links primary provider documentation and records scope/limitations.
  ADR-015/017 remain the app/path decisions; B2/B5 implementation is not implied.
- Added make landing-browser, using actual generated pages beneath a project
  path. Seventeen response/preference/failure cases plus no-JavaScript and
  navigation/footer checks passed. They intercept the lookup and refuse every
  other outside request; verify omit/no-referrer/no-store/redirect-error, zero
  cookies, exactly one or zero lookups, cancellation timing, no page errors and
  saved choices. These regression runs themselves make no real country request.
- Restored the supplied bilingual privacy footer, generated all three pages and
  kept the owner's configured main / publication layout. New source audits
  cover local resources and the one endpoint. Focused native race/generation
  checks passed; initial complete asset sizes are 76,417/76,813/76,433 bytes.
- Final full isolated Linux gate exited 0: full lint, all race tests, generated
  page/byte checks, version injection, three zero-CGO targets, tray and shipped
  scan. Then html-validate 11.22.1 passed all pages, and Playwright/axe AA passed
  both locales, both themes and 1440/320 px with no overflow, script error or
  outside request on localized documents. Inspected the Banglish mobile render.
  The preview server/browser closed; suites remained sequential.
- Browser language and S6 evidence are complete locally; these changes are not
  published. U1, all milestones, installer coexistence, native timing, downloads
  metadata and later protocol acceptance remain open. No dependency, Actions,
  push, tag or release changed.

### 20: Release Metadata Reader And Honest Download States

- Re-read STATE at `f2b3ef4`; the preceding goal turn made progress and the fresh
  isolated Linux baseline gate exited 0. New browser regressions failed first
  because the page had neither an explicit disabled download control nor a
  release reader. Absent downloads by omission did not exercise section 9.3.
- Added same-origin docs/releases.json, currently JSON null. The static and
  no-JavaScript documents have disabled Coming soon controls and no binary link.
  Browser reads omit credentials/Referer, disable cache, refuse redirects and
  enforce a 3-second/128 KiB bound. There is no view-time GitHub API call or
  artifact probe. Missing/empty data preserves the fallback; failures are honest.
- A complete manifest supplies version/date and OS, architecture, kind, URL,
  byte size and SHA-256 for every asset. Validate the whole document before
  exposing links: this repository's HTTPS/versioned release path, matching tag
  and platform filename, supported kind/architecture, real date, positive safe
  size, full hash, unique URLs and at most 32 assets. No partial bad release is
  rendered. Existing archive/package and Windows setup naming are supported.
- Desktop primary actions name the OS and lead to its options; every artifact
  row shows architecture/kind, size and the full checksum. No CPU architecture
  is guessed from an ambiguous browser platform. Missing OS builds remain
  disabled. Phones get the computer-link share action and a clipboard fallback;
  Android is not assigned a Linux installer. Added checksum comparison commands
  and conditional SmartScreen instructions in both languages. Banglish read-aloud
  remains human-owned. Version metadata does not imply planned features shipped.
- Additional regression caught the release renderer overwriting its honest
  feature-status explanation with the version. Separated that update and kept
  the assertion. Static accessibility no longer depends on a never-ending busy
  state. SHA strings wrap at mobile widths; no site or app runtime files changed.
- Browser regressions passed ten empty/error/timeout cases, eleven invalid-asset
  cases, four invalid-manifest cases, all three desktop OS choices, Banglish,
  a missing platform, phone share/copy and no JavaScript. An actual downloaded
  intercepted fixture matched the displayed SHA-256 via Node's standard library.
  Fixtures publish nothing and are absent from product metadata. Valid download
  pages pass axe AA in both themes, including English/Banglish at 320 px.
  The existing language/privacy suite also remains green.
- Focused native race/generation tests passed (1.112s). Full isolated Linux gate
  exited 0: full lint, race suite (landing 1.105s), version injection, three
  zero-CGO targets, tray and shipped scan. Then html-validate 11.22.1 passed all
  outputs; shipping empty-state pages passed axe AA in both locales/themes at
  1440/320 px with no overflow, script errors or outside requests. Inspected
  the English mobile-width render. Initial complete assets, including metadata,
  are 85,920/86,330/85,936 bytes. All suites ran sequentially; preview closed.
- ADR-024 specifies the reader/schema/platform choice. The artifact producer
  and release workflow update are still missing; no actual release availability,
  signed artifact or complete B0/U1 proof is claimed. No dependencies, Actions,
  source push, tag, release or OS integration changed. Native timing stays open.

### 21: Deterministic Metadata From Published Records And Actual Bytes

- Re-read STATE at `1b2b86c`; a fresh isolated Linux baseline gate exited 0.
  New producer tests failed first at the absent command implementation. Checked
  GitHub's primary REST release schema for draft/publication, uploaded state,
  browser download URLs and digests; ADR-024 links the exact source.
- Added offline scripts/releases with required repository/tag, saved REST record,
  downloaded artifact directory and output arguments. Require an explicit
  non-draft state, publication timestamp, expected repository/tag and completed
  uploads. Classify actual Beacon archive, package and setup filenames; verify
  regular files, exact byte sizes and standard-library SHA-256 against the
  published digest. Missing/changed/unproven inputs fail instead of making links.
- The producer opens inputs through confined os.Root handles, rejects artifact
  symlinks/path traversal/duplicates, bounds record/output sizes and file reads,
  and forbids output over its record or inside the artifacts directory. It writes
  a complete candidate, syncs/closes it, then renames it over the destination.
  Invalid inputs preserve existing metadata. No input artifact is modified.
- Publication dates use the record's UTC timestamp. Sorting is deterministic
  across API ordering. Tests cover sixteen invalid input/file cases, unchanged
  previous output, no temporary output left, repeated output equality, UTC date
  boundaries, ambiguous/oversized JSON, output/input separation and a safe
  separate-volume output on Windows. Focused native race checks passed (1.317s).
- Browser integration now creates real test files and a release record, runs the
  Go command, compares its complete output, serves that generated metadata to
  actual pages and verifies a downloaded fixture against the displayed checksum.
  The first integration assertion used locale collation rather than byte-order
  URLs; corrected the expected ordering without loosening content equality.
  All download failure/schema/platform/share/no-JavaScript checks and both-theme
  axe/320 px checks pass with the producer output. Fixture cleanup checks its
  resolved path stays inside the owned temporary area before recursive removal.
- Full lint initially rejected two error strings beginning with proper nouns.
  Added lowercase articles, preserving their meaning and every rule. Final full
  isolated Linux gate exited 0: full lint, all race tests (producer 1.106s), version
  injection, three zero-CGO targets, optional tray and shipped scan. All suites
  ran sequentially. No dependency or production landing asset changed in this
  iteration, so the preceding HTML/layout proof remains applicable.
- This completes the local producer, not release publication. The existing
  workflow still leaves drafts and does not update docs/releases.json. It must
  establish public artifact availability before committing public metadata;
  offline record validation alone does not prove anonymous download availability.
  No workflow, Action, source push, tag, release or OS setting changed. Product
  metadata is still null; all milestones and native timing acceptance stay open.

### 22: Real Milestone Tag Packaging And Shared Builder Versions

- Re-read STATE at `6aa5d49`; the preceding goal turn made progress and the
  fresh isolated Linux baseline gate exited 0. New release-plan tests failed
  first on the absent helper. The v-only workflow could not produce a release
  for the handover's milestone tags.
- Added scripts/releaseplan for u1-complete, b0-complete through b9-complete and
  v-prefixed semantic tags. ADR-025 records build-version mappings, prerelease
  rules and publication order. Numeric versions fit Inno's four 16-bit fields;
  malformed/injected tags, leading zeroes and overflow fail before outputs.
  The helper emits JSON and appends validated GitHub outputs directly, preserving
  existing step values and avoiding a Windows dependency on jq/path conversion.
- Release workflow now accepts milestone tags, serializes releases, requires
  both Windows and Linux full gates, and feeds the same plan to archives and
  Windows builds/installer. Milestone snapshots are uploaded to a draft for the
  actual milestone tag. GoReleaser configuration validation precedes packaging;
  snapshot mode does not replace the gate or invent a semver product tag.
- A new strict-template regression first rejected the unset environment key.
  Changed lookup to index, retaining the local 0.0.0-next default while accepting
  an explicit planned version. Native race checks passed for plans, GitHub output
  append/refusal and scripts (1.060s/1.429s), including installer version limits.
- Downloaded GoReleaser 2.20.3 and actionlint 1.7.12 plus the existing pinned
  Syft 1.51.1, verifying their SHA-256 against official release digests. Pinned
  GoReleaser in the workflow. actionlint and goreleaser check pass on the updated
  files. No application dependency or source-floor change was required.
- In a disposable copied repository on an internal-only Docker network, made
  a fixture commit/tag solely for the packaging test. The actual plan drove
  GoReleaser snapshot packaging: eight binaries, six archives, four Linux
  packages and ten SPDX SBOMs. First build took 7m12s; after the template repair
  the relevant rebuild passed in 44s. Verified all twenty checksum entries and
  SPDX identities, and executed the built Linux binary: version 0.1.0-b0.
  Publishing was disabled; the product checkout has no new product tag.
- Final full isolated Linux gate exited 0: full lint, all race tests (plan
  1.027s, scripts 1.475s), version injection, all three zero-CGO targets, tray and
  shipped scan. Suites ran sequentially. Windows full-suite timing acceptance
  stays open and is now a release prerequisite, not bypassed by snapshot mode.
- Found an existing downstream signing gap: Windows ZIP executables are built
  on Linux, while the Windows job currently signs only its own installer inputs.
  Before promotion, ZIP contents must also be signed and their SBOM/checksums
  regenerated. Publication/metadata/Pages wiring remains unfinished. No Action,
  source push, product tag, release or host OS integration was executed.

### 23: Offline Publication Sequence And Anonymous Metadata Proof

- Re-read STATE at 8d0e9c3; the fresh isolated Linux baseline gate exited 0.
  Added failing regressions first for draft preflight and the absent publisher.
  Product metadata remains null and no milestone is marked complete.
- Added --preflight to scripts/releases: it verifies the same draft record,
  completed uploads, actual regular files, sizes and digests without producing
  public JSON. Output is forbidden in this mode; unknown draft state and a
  published record without its publication date still fail. Default metadata
  generation remains strictly published-only.
- Added scripts/releasepublish, deliberately not invoked by the workflow yet.
  It verifies the clean tagged source SHA/origin, public repository and existing
  main / Pages source, preflights authenticated artifacts before promotion,
  proves anonymous downloads, re-reads release facts against asset replacement,
  and compares the complete producer outputs before committing exact bytes.
  Only docs/releases.json is committed, with an ordinary push and explicit
  Pages build request. Success requires the exact built commit and live JSON.
- Offline tests compile both actual helpers, use real local Git commits and
  bare remotes, and fake only the GitHub/download boundaries. A real concurrent
  remote commit proves non-fast-forward rejection without force. Bad draft or
  anonymous bytes, incomplete promotion, asset replacement, wrong source,
  failed/mismatched/never-completed Pages builds and stale public JSON all fail
  without advertising unverified metadata. Failures after promotion can leave a
  public release; failures after push can leave a metadata commit. ADR-025
  documents those separate transactions and verified rerun behavior honestly.
- Native tests caught a CRLF rerun reporting dirty output that staged to the
  existing blob. Fixed the decision to use staged contents plus the exact Git
  blob, avoiding empty commit/push churn. Another failing regression proved an
  old published tag could revert newer metadata; publication-date verification
  now refuses that retry while allowing a proved newer release to replace it.
- Independent TLS-server tests prove environment tokens are not sent, no Cookie
  or Referer crosses redirects, HTTPS and three-redirect limits hold, oversized
  declared/streamed bodies fail and cancellation is honored. Command output is
  bounded without a promoted ReaderFrom bypass, and diagnostics omit arguments
  and output. Temporary cleanup verifies its owned absolute runner path and
  removes worktrees even when publication fails or its context expires.
- Final native race suites passed: publisher 50.395s, producer 1.309s. Full
  isolated Linux gate exited 0 with lint 0 issues, all race tests (publisher
  6.579s, producer 1.169s), version injection, three zero-CGO targets, optional
  tray and shipped scan. Suites ran sequentially; no timing limits weakened.
- Windows ZIP signing/final SBOM/checksum regeneration and draft-only upload
  guards still precede final workflow wiring. Installer shelves, native timing
  acceptance and milestone proofs remain open. No Action, remote push, product
  tag, release, signing trust or host integration was executed.

### 24: Final Windows ZIP Bytes, Installer Reuse And Updated Proof Files

- Prior goal turn made authoritative progress in 544b219. Re-read STATE and
  confirmed a clean checkout; a fresh isolated Linux baseline gate exited 0.
  New failing tests first proved the missing Windows archive finalizer,
  missing signer manifest interface and absent workflow ordering.
- Added scripts/releasewindows. It verifies the original checksums against all
  regular downloaded files, extracts only the four expected files in each
  architecture's wrapper directory, signs the two EXEs per architecture, repacks
  the ZIPs, regenerates SPDX SBOMs with Syft and replaces ZIP/SBOM checksum rows.
  Non-executable document bytes are preserved and signer sidecars are excluded.
  Output is promoted from owned staging only after success; existing output and
  original downloads are preserved on failure.
- Archive tests reject traversal, absent wrappers, symlinks, duplicate paths,
  unexpected executables, missing/bad/duplicate/unsafe checksum records, signer
  and Syft failures, changed documents and invalid regenerated SBOMs. A new
  missing-wrapper regression first exposed an acceptance gap and then passed
  after requiring the exact prefix. Decompression and file reads are bounded.
- Extended sign-windows.ps1 with mutually exclusive direct-file and bounded
  JSON-manifest parameter sets. Password may come from SIGNING_PASSWORD, keeping
  it out of Go child-process arguments. Manifest paths must be absolute .exe
  files; both interfaces reject duplicate/non-regular/reparse-point inputs and
  empty/oversized lists before certificate access. Existing project certificate,
  embedded signer and signtool verification remain the signing boundary.
- Windows workflow now preflights authenticated draft downloads, finalizes both
  ZIP architectures, and uses the exact signed amd64 EXEs as installer inputs.
  After installer checks, new installer/SBOM hashes replace previous checksum
  rows instead of appending duplicates. The changed ZIPs, SBOMs, installer and
  final checksum file receive fresh Sigstore bundles and provenance. Only the
  final checksum file is uploaded; Windows processing/upload refuse public or
  unknown release state.
- Native tests execute the actual PowerShell workflow bodies with fake external
  tools: checksum replacement preserves unchanged rows, all fifteen upload files
  and seven new bundles are present, and a public release never reaches upload.
  Separate actual PowerShell signer-interface tests reject unsafe manifests
  before any certificate access; valid fixture paths reach only a deliberately
  nonexistent PFX. Parsed the signer and all eleven PowerShell workflow steps
  without executing host integration. No trust store was changed.
- Reverified cached official GoReleaser 2.20.3, actionlint 1.7.12 and Syft 1.51.1
  archive digests. actionlint and goreleaser check pass. On an internal-only
  Docker network, actual snapshot packaging built eight binaries, six archives,
  four Linux packages and ten SBOMs in 47s. The fixture commit/tag existed solely
  inside the disposable copy. The finalizer consumed the actual Windows ZIPs
  with a marker-appending fixture signer and real Syft: both new SPDX documents
  include the changed hashes of all four EXEs, installer sources match their
  ZIP bytes, and all twenty final checksum entries match. This is archive/data
  proof, not an Authenticode or real Sigstore signing proof.
- Native race suites passed (finalizer 6.526s, scripts 1.555s). Final full isolated
  Linux gate exited 0: lint 0 issues, all race tests (finalizer 1.181s, scripts
  1.394s), version injection, three zero-CGO targets, tray and shipped scan.
  Whole fixture suites were sequential. Native whole-suite timing acceptance,
  project-certificate signing, installer lifecycle and coexistence proofs remain
  open; no existing limits or assertions were weakened.
- Archive-job draft creation/upload guards and safe reruns still precede final
  publication wiring. Installer shelves and full milestone proofs remain open.
  Product metadata stays null. No Action, remote push, product tag, release,
  project signing identity or host OS integration was executed.

### 25: Guarded Draft Reruns And Final Publication Job

- Prior goal turn made authoritative progress in 10aafeb. Re-read STATE and
  verified the clean checkout; a fresh isolated Linux baseline gate exited 0.
  New failing tests first proved the absent draft guard and missing final
  workflow wiring. No milestone was marked complete.
- Added scripts/releasedraft. It requires a successful complete paginated release
  listing before proving absence, creates only a draft for an existing verified
  tag, and rechecks its planned draft/prerelease state. Existing matching drafts
  are reused without replacing release notes. Published, duplicate, unknown or
  malformed state, absent drafts without --create, failed creation/postconditions,
  authentication/network errors and oversized output fail closed. Command stdout
  is bounded and diagnostics omit credentials/output/arguments.
- Archive workflow now proves/creates the draft before packaging and rechecks it
  immediately before both artifact and Sigstore-bundle uploads. Both semantic
  and milestone packaging feed the same guarded explicit upload. Semantic
  GoReleaser uses --skip=publish, preserving its ordinary tag validation while
  disabling its own upload path; snapshots remain milestone-only. The shared
  plan controls prerelease state, including major-zero semantic versions.
- Connected the existing tested publication helper as the final workflow job,
  depending on Windows finalization and the validated plan. Helpers build under
  RUNNER_TEMP so source remains clean. The job has explicit contents/Pages write
  permissions, proves anonymous artifacts, commits exact generated metadata,
  requests Pages and compares its expected commit/live bytes. Failed upstream
  builders/signers/installer checks/provenance prevent promotion. ADR-025 records
  the read-before-write guard limitation and separate publication transactions.
- Guard tests cover later pages, safe reruns, creation postconditions, malformed
  and unknown pages/tags, public releases, wrong prerelease flags, command/API
  failures and output limits. Native race checks passed (guard 1.118s, scripts
  1.435s). Existing publication tests retain real local Git/push-conflict and
  anonymous TLS boundary proofs; no real GitHub boundary is claimed verified.
- In a disposable source copy on an internal-only Docker network, actual normal
  semantic GoReleaser packaging for a fixture v0.1.0 tag passed with publishing
  disabled and tag validation enabled: eight binaries, six archives, four Linux
  packages, ten SBOMs and twenty verified checksums, in 51s. actionlint and
  goreleaser check passed. The fixture commit/tag existed only in the container.
- That integration also executed the actual archive Bash workflow bodies with
  real Go helpers and fake GitHub/Sigstore executables. Exactly one verified
  draft was created; archive and signature uploads each received all twenty-one
  expected file paths. A draft rerun reused it. Changing the fake release to
  public stopped upload, and an API failure could not create a draft. No real
  GitHub or Sigstore call was made. A slow source-copy observation was followed
  through the same live handle; no replacement process was started.
- Final full isolated Linux gate exited 0: lint 0 issues, all race tests (guard
  1.573s, scripts 1.693s), version injection, three zero-CGO targets, optional tray
  and shipped scan. Whole fixture suites ran sequentially; no limits weakened.
  Current source metadata is still null, and the workflow was only edited/tested
  locally. No Action, remote push, product tag, release or host integration ran.
- Real certificate signing, installer coexistence/lifecycle, native whole-suite
  timing acceptance, installer shelves and milestone/publication proofs remain
  open. The acceptance audit also confirms docs/status.json is still absent;
  add an honest feature ledger before any milestone/landing completion claim.

### 26: Signed UDP Discovery And Honest Legacy Presence

- Prior goal turn made authoritative progress in 5ec60f4. Re-read STATE, verified
  the clean checkout and ran the fresh full isolated Linux baseline gate: exit 0.
  Audit confirmed production Links had mDNS but no signed UDP announcement or
  prototype listener. Added failing codec/socket/API tests before implementation.
- Added ADR-026 and production Links datagram lifetime. IPv4 broadcast targets
  derive only from up broadcast-capable interfaces; one global announcement per
  five seconds rotates across at most eight subnets, with the rate clock retained
  across supervised restarts. Source-bound transient sender sockets advertise
  only their own actual listener IP, covering multiple addresses on one subnet.
  No fixed host/IP literal, DNS probe, new direct module or custom cryptography.
- BEACON3|DISCOVER| carries the pinned libp2p signed PeerRecord envelope, with
  the installation peer ID, direct addresses and timestamp sequence. It includes
  no display name. Verification binds key/ID, canonical payload, on-link source
  and exact advertised IP, with four addresses/1,200 bytes, 30-second age and
  five-second future skew. Wrong key, tampering, replay, unsupported/DNS/WAN/zero
  port and mismatched source inputs are dropped before discovery admission.
  Hints use the existing bounded queue, dial policy and authenticated handshake;
  UDP alone never creates reachable or messaging identity evidence.
- Read-only UDP 50504 validates the bounded BEACON2 prototype format and stores
  only fresh unsigned observations, separately from authenticated peers. It never
  emits that format, replies or dials the observed port. Both listeners share a
  64-input/second budget; caches cap legacy observations at 64 and signed hint
  sequences at 256, with two-minute expiry. All workers/sockets and cancellation
  callbacks are owned/joined; failure/restart clears presence and retains identity.
- Native real-socket/API regressions prove standard signature/key validation,
  no plaintext name, source/time/address checks, rate/replay/cache bounds,
  shared loopback broadcast, automatic reciprocal peers with mDNS off, read-only
  legacy receipt, failure cleanup and a real datagram in the people HTTP API.
  The API marks legacy=true without a libp2p ID, messaging key or reach claim.
- A new oversized-packet regression first stopped Links on Windows WSAEMSGSIZE.
  Fixed that platform truncation error to drop input and continue receiving;
  other socket/worker failures still return to the supervisor. A multihomed
  source-selection regression also precedes the explicit source-binding fix.
  Focused native race suites passed (Links 1.882s, command/API 1.374s).
- UI labels unsigned legacy observations in English/Banglish, uses unknown reach
  and disables Message. The initial output exceeded the unchanged 100 KB cap by
  487 bytes. Enabled ordinary Terser compression while retaining named functions,
  translation markers and reviewable output; compacted redundant English copy.
  Current embedded total is 99,892 bytes, with font/license/assets retained.
  The People outage browser assertion now checks explicit unavailability/stale
  evidence instead of claiming the newly implemented protocol does not exist;
  all other existing assertions/deadlines remain. Full shell browser suite passes,
  including long legacy names/IDs, no messaging action, locale changes, axe AA
  and no horizontal overflow in both themes/languages at 320/1440 px.
- Two isolated LAN containers ran the actual race-built default Links code with
  mDNS disabled and no explicit addresses/introductions. A confined fixture volume
  supplies only public identities/readiness/ACK barriers. Both default broadcasts
  produced reciprocal authenticated peers and acknowledged signed-event payloads:
  final 51.347ms / 48.885ms after both nodes ready, under the five-second limit.
  Earlier runs passed at 84/81ms and, after source binding, 42/40ms. The initial
  fixture command failed before tests because PowerShell split unquoted dotted
  flags; corrected quoting without changing any test or deadline. Full-gate lint
  then exposed unconfined fixture path analysis; switched coordination I/O to
  os.Root and reran the pair. No peer address comes from the fixture volume.
- Final full isolated Linux gate exited 0: lint 0 issues; all race tests, including
  the unchanged 60-second I8 idle audit (Links 62.888s), application/CLI 9.807s,
  app 2.559s, Sites server 10.048s, dashboard 1.089s and scripts 1.672s; version
  injection, all three zero-CGO targets, tray and shipped scan. Whole fixture
  suites ran sequentially. Native whole-suite timing acceptance stays open.
- No whole-B1, encrypted application delivery, NAT/Internet or field-test proof
  follows from this scoped LAN fixture. Home network grouping, S4 measurements,
  remaining CLI/backend flows and later acceptance remain open. Product metadata
  stays null; no Action, push, product tag, release or host OS integration ran.

### 27: Fresh Home Network Evidence And Real Browser Delivery

- Prior goal turn made authoritative progress in 1a2d482. Re-read STATE and
  checked the clean checkout; a fresh full isolated Linux baseline gate passed.
  API/root/identity checks failed before implementation. No milestone is closed.
- Added the Home On this network group before the On this computer sidebar,
  following the reference. Cards require authenticated, connected non-self LAN
  evidence younger than sixty seconds. Stale, disconnected, non-LAN, malformed,
  excessively future-dated and unsigned legacy observations cannot become
  reachable cards. Fresh legacy observations get a separate People link.
- The people API now reports discovery availability separately from local
  identity availability and stamps an observation time at the HTTP boundary.
  Clients calculate age from the server clock plus monotonic time since request
  start, conservatively including latency. An independent timer expires cached
  cards while a refresh stalls, before its unchanged eight-second timeout.
  Errors/off/private-access refusal withdraw cached reach claims explicitly.
- Home/People share the existing visible-area poller; Messages reads only the
  selected conversation. Hidden/inactive areas stop polling. Timestamp-only
  snapshots preserve People rows; Home restores action focus on peer updates
  and rechecks freshness on click. Rendering uses textContent. Local Sites keeps
  working independently when the discovery snapshot fails.
- The initial full gate caught warning-dismissal identifiers renamed by the
  expanded Terser variable compaction. Reserved both names; the original copy
  assertions, dismissal behavior and 100,000-byte cap remain unchanged. Final
  embedded total is 99,818 bytes, retaining the font, mark and license. No new
  production dependency or limit increase. ADR-027 records the design/proofs.
- Native dashboard race tests passed (1.152s), targeted peer-runtime tests passed
  (1.329s), and the existing copy guard passed after the compactor fix (1.056s).
  Focused Home and complete shell browser suites pass on final generated assets,
  including stalled-fetch expiry, errors/off/private/invalid-clock states, safe
  long names, focus, routing and hidden polling. Both languages/themes pass
  axe AA and no-overflow checks at 320/1440px; screenshots were inspected.
- Added an opt-in race-built two-application browser fixture. Home opens the
  actual remote identity's conversation, sends through the operator API and
  real authenticated Links/Events owners, then shows the stored delivery ACK.
  The remote API confirms its stored body and from/to identities. Stopping its
  Links owner removes the Home card while the local site remains. Final exact
  fixture passed in 5.89s; browser/runtimes close and ephemeral capabilities are
  removed without logging them. No mock message or delivery callback is used.
- Two initial fixture expectations assumed later signed-profile names and
  detailed path labels. It now asserts the existing documented authenticated
  peer ID and exact stored beacon path. Production behavior and existing tests
  were not weakened. Detailed path reporting and signed profiles remain open.
  This UI fixture explicitly introduces actual LAN addresses; iteration 26
  separately proves automatic default UDP discovery without introductions.
- Final full isolated Linux gate passed: lint 0 issues, all race tests (command
  10.138s, app 2.782s, Sites server 9.625s, dashboard 1.095s, scripts 1.507s),
  version injection, three zero-CGO targets, tray and shipped-file scan. Whole
  fixture suites ran sequentially. Native whole-suite timing acceptance remains
  open; no test deadline, assertion or package-concurrency setting was weakened.
- Product metadata remains null. No Action, remote push, product tag, release,
  signing identity or host OS integration ran. Full localization/S4/demo/status
  ledger, remaining CLI/backends and later milestones are still unfinished.

### 28: Static Browser Demo, Feature Ledger And The Required Pages Tree

- Prior goal turn made authoritative progress in 3ea2d83. Re-read STATE/spec and
  verified the clean checkout; a fresh full isolated Linux baseline gate passed.
  The audit confirmed missing demo/status artifacts and root landing generation
  despite the required /docs source and existing CI's docs/index.html target.
  New generator/ledger/path checks failed before their implementations.
- Added scripts/demo, make demo and the complete docs/demo static tree. It runs
  the checked-in dashboard JavaScript, font, mark and license, with CSS changed
  only to rebase its font URL. The generated entrypoint adds a persistent
  localized sample-data notice, static paths and a same-origin CSP. No demo
  adapter, sample data or dependency enters the application's embedded assets.
- The browser adapter reads one same-origin JSON fixture and answers API calls
  in memory. Typed sample messages stay Queued and reset on reload; no delivery
  ACK is invented. All host mutations, unknown/outside requests and API/external
  navigations are refused. Backend QR actions are disabled. There is no real API,
  EventSource connection, worker or service worker. A labelled static sample
  site is available. Check mode detects stale assets and unexpected demo files.
- Added docs/status.json with the ten fixed feature IDs and an empty shipped
  list. The strict reader rejects malformed/unknown/duplicate states and bounds
  input. Delivery, off-grid and feature blocks now carry IDs and localized Coming
  labels. The Go DOM gate and computed-visibility browser checks reject missing,
  empty, hidden or unknown labels; component proof never becomes a shipping flag.
  The implementation table now honestly calls encrypted messaging in progress.
- One landing generator now creates the complete main /docs site, locales,
  assets/licenses and .nojekyll, while generating current root entrypoints too.
  Each tree uses its own metadata/demo paths. The publisher requires main /docs
  before any external write and verifies releases.json at the published root.
  The added old-root regression initially succeeded incorrectly, then passed
  after the guard fix. No remote Pages configuration was changed.
- The first full gate found two path-analysis issues. Generator/fixture output
  writes now use os.Root confinement. A later gate caught the earlier test's ban
  on docs/index.html from the prior hosting-page removal. Replaced that path ban
  with current-product content requirements and explicit old-content rejection;
  the superseded screenshot-directory ban remains. No old product is republished.
- Native race checks passed: demo 1.100s, landing 1.211s (later expanded budget
  proof 1.679s), old-content guard 1.047s and real local Git/publication fixtures
  55.424s. The latter retained promotion/push order, anonymous-byte, stale metadata,
  root-source refusal and conflict checks. Its specific live handle was followed
  to terminal success; no replacement process was started on observation expiry.
- Final static-demo browser proof passes with the published adapter itself and a
  static-only HTTP server: safe message input/reset, refused folder/HTTPS actions,
  disabled QR, sample-site return, zero HTTP API/outside requests/service workers,
  both static bases, and landing-link -> demo -> sample conversation. All six
  areas pass both languages/themes, 320/1440px overflow checks and mandatory axe AA.
  Screenshots were inspected. CSP initially refused inline auditor injection;
  the test now serves its auditor on the same origin, retaining the actual policy.
- Existing language/privacy and full download suites pass against the /docs
  source, preserving all fallback, checksum, malformed metadata and phone-sharing
  assertions. Feature labels pass computed visibility in English/Banglish and
  both themes. html-validate 11.10.0 passes all three landing pages and the sample
  site. The hydrated app/demo markup uses rendered axe; full localization/static
  fallback work is still open. Largest initial landing load: 87,307 bytes including
  font/metadata, below 150 KiB; the embedded dashboard remains 99,818/100,000 bytes.
- ADR-028 records these boundaries and supersedes ADR-025's source-path assumption.
  Existing x/net v0.62.0 is now a direct development-only DOM-check dependency;
  there is no new module/version or application linkage. CI definitions include
  local generation/HTML/browser checks, with the pinned browser dependencies.
  actionlint 1.7.12 passes; its archive hash matched the previously verified tool
  record. No Action was run.
- Final full isolated Linux gate passed: lint 0 issues, all race tests (scripts
  1.390s, landing 1.133s; unchanged packages use the normal cache), version
  injection, Windows/Linux/macOS zero-CGO targets, tray and shipped scan. The
  previous uncached relevant runs also passed (demo 1.045s, publisher 7.539s).
  Whole fixture commands ran sequentially; no assertion, deadline, package
  concurrency or size budget was weakened. Native whole-suite timing stays open.
- No milestone was closed, and the live-demo/publication criterion remains open.
  Product releases.json remains null. No remote push, product tag, release,
  signing identity, Pages source change or host OS integration ran. S4/full
  localization, remaining CLI/backend flows and later milestones remain unfinished.

### 29: S4 Actual-Binary Size And Resident-Memory Evidence

- Prior goal turn made authoritative progress in 95c3cb1. Re-read STATE/spec and
  verified the clean checkout; a fresh full isolated Linux baseline gate passed.
  S4 was still absent, and the retained memory tool exercises Sites alone. Added
  failing measurement-admission tests before implementing the actual-process tool.
- Added scripts/footprint and reproducible build/test targets. The builder
  archives 4c52a11 and rebuilds it plus current 95c3cb1 with the current dependency
  graph, Go 1.27.4, release-style stripping, trimpath and zero CGO. It modifies no
  checkout, ref or remote. Per-target dependency inspection and each actual
  binary's build info verify target/CGO settings. All eight comparison builds
  passed; a host-to-target inspection correction retained every measured hash.
- Current Linux amd64 is 35,365,024 bytes (33.73 MiB), up 17.37 MiB; Windows
  amd64 foreground 36,039,168 bytes (34.37 MiB), up 17.58 MiB; GUI/tray
  36,211,200 bytes (34.53 MiB), up 17.58 MiB; macOS arm64 34,393,170 bytes
  (32.80 MiB), up 16.80 MiB. These combine runtime/identity/events/network/UI
  integration, not an isolated libp2p cost. Dependency versions are held constant.
- The first historical readiness fixture failed. Source inspection showed that
  commit's foreground CLI still serves Sites directly, even though runtime
  skeleton work existed elsewhere. The historical profile now checks that real
  scope and leaves four-service/store proof unset. Current LAN/loopback profiles
  retain all four running-service counters plus real identity/discovery and
  Events conversation API probes. No current readiness assertion was removed.
- Each experiment owns fifty temporary static sites, separate state/config,
  actual compiled foreground process and cleanup. It warms up five seconds,
  issues paced HTTP reads, samples the child process RSS and checks site inputs
  unchanged. No mocks, forced GC or GC/GOMAXPROCS override. All experiment
  commands ran sequentially. Readiness failure and invalid/zero/overflow counter
  tests prevent an unready app or unreadable counter becoming memory evidence.
- The actual Linux LAN app completed 26,037 requests over 300.06 seconds; final
  reported RSS 43,868,160 bytes (41.84 MiB), sampled maximum 42.15 MiB, below the
  retained 60 MiB final-RSS floor. Four services stayed healthy without restart;
  sites were unchanged, and SIGINT joined with exit 0. Short comparisons used
  the same first-minute window: Linux historical / current loopback / current LAN
  medians 19.56 / 36.05 / 41.27 MiB; Windows 28.96 / 36.38 / 44.39 MiB.
  Observed LAN increases over historical / current-loopback: Linux 21.72 / 5.22
  MiB; Windows 15.42 / 8.01 MiB. Sample counts/work differ and are recorded.
- Windows observations were sixty seconds, ending with owned process termination;
  they do not establish five-minute or graceful-shutdown acceptance. macOS and
  GUI/tray residency are not measured. Linux counters are approximate VmRSS;
  Windows uses fresh WorkingSet64. Both include shared resident mappings. These
  are idle-network/static-site observations, not peer/message/adversarial load,
  whole-app WAN-silence or B9 acceptance. Limits and precise scope are in ADR-029.
- Added the machine-readable S4 record with every sample, binary/source/module
  hashes, platform settings and deltas. It validates each measured binary against
  the build matrix. The existing Sites-only five-minute memory job/60 MiB limit
  stays unchanged; a separate full-app job now checks that final-RSS floor with
  real Links/Events readiness. Short/historical/loopback profiles leave full
  five-minute LAN acceptance unset. No new module/version was introduced.
- Docker Desktop stopped before the container build began. Its missing API and
  stopped Desktop state were verified; Desktop was restored. The original idle
  measurement container was confirmed exited 137 before resuming it. Native
  builds supplied all binaries, including the Linux targets. No live measurement
  was replaced because an observation timed out. All observation handles were
  followed through completion; owned application processes and fixture roots close.
- Five Node admission/lifetime tests passed natively and on Linux, including a
  real wrong-executable child failure with joined exit and removed fixture.
  actionlint passes the updated memory workflow. The final whole isolated Linux
  gate exited 0: lint 0 issues, all race tests (scripts 1.532s, landing 1.163s;
  unchanged packages use normal cache), version injection, all three zero-CGO
  targets, optional tray and shipped scan. No size/memory bound or existing test
  assertion, deadline, scheduling/concurrency setting was weakened.
- ADR-029 accepts S4's observed footprint and retains standard go-libp2p TCP/QUIC
  and cryptography; later load/field measurements must revisit capacity. No
  milestone was closed. Native whole-suite timing and remaining U1/B1 criteria
  stay open. No Action, push, product tag, release, signing, host installation,
  trust/firewall change or publication ran. Product metadata remains null and
  the shipped-feature list empty.

### 30: Linux Validation Fixture Reaps Exited Descendants

- Began the localization audit with a clean ad51ce4 checkout. Its fresh full
  isolated Linux baseline failed TestShutdownLeavesNoCommandChild: child PID
  1947 still existed after the retained fifteen-second deadline. No localization
  code or font changed. Per the handover, baseline repair became this iteration.
- Inspected the existing stopped fixture and followed a diagnostic run to
  completion. A separate /proc observer saw Node PID 87 become Z (zombie),
  parent 1; the unchanged shutdown test failed on that same PID after 15.82s.
  Its shell parent was also an adopted zombie. Docker's init setting was unset,
  and the synchronous Node wrapper at PID 1 was not reaping those dead children.
- Changed the validation fixture to Docker --init, holding the source, image,
  four-CPU/6-GiB limits, internal network, build cache and Node wrapper constant.
  The original shutdown assertion passed in 1.56s. This is demonstrated fixture
  correction, not a claim that retrying unchanged repaired an application leak.
- Added an independent Linux fixture test before accepting the correction. Its
  fixed shell command creates a short-lived orphan without using Beacon or npm.
  It failed in the original fixture in 3.04s, reporting sleep PID 83 as Z with
  parent 1; with --init it passed in 0.10s. Ten paired race-enabled repetitions
  of this check and the real shutdown test passed in 5.348s. Existing PID-removal
  assertions, fifteen-second shutdown deadline and normal concurrency remain.
- Corrected only the shutdown diagnostic's mistaken five-second text and its
  restart comment. CONTRIBUTING and ADR-030 now specify reaping init for Linux
  container validation and retain the strict descendant-removal requirement.
  No application process-control, global subreaper or Windows job-object change.
- The first final gate caught a context API lint error in the new test helper;
  it now uses t.Context. Final full isolated Linux gate exited 0: lint 0 issues,
  all race tests (server 12.741s, scripts 1.678s, demo 1.072s, landing 1.331s;
  unchanged packages use normal cache), version injection, Windows/Linux/macOS
  zero-CGO builds, optional tray and shipped scan. No test, size/memory limit,
  deadline or scheduling setting was weakened. All fixture commands were
  sequential and live handles were followed through terminal results.
- Owned validation containers and the internal network were removed after
  terminal verification; the shared build cache is retained. No milestone was
  closed. Localization, remaining U1/B1 criteria and the independent native
  whole-suite timing blocker remain open. Commit directly to main as requested;
  no PR, Action, push, tag, release, host integration or publication.

### 31: Shared Dashboard Copy, Rendered Fallback And Deferred UI Scripts

- Previous turn committed ca5bb92; this turn started clean on main and a fresh
  full isolated Linux baseline passed with reaping init. New localized-page and
  mutation-error HTTP tests first failed on the existing English-only behavior.
- Added internal/i18n with 323 matching English/Banglish keys and argument-parity,
  selection, immutable-copy and interpolation checks. Dashboard/network-help
  source templates bind all words to that catalog, including accessible labels.
  Go serves complete escaped fallback pages before JavaScript; query language
  overrides weighted browser languages, and noscript links select either table.
- The client uses one active inline JSON catalog, validates the second table
  before switching, remembers the language and updates its URL for reloads.
  API requests carry the selected language through the existing private operator,
  CSRF/origin and redirect boundary. Dashboard-owned error prefixes and notices
  use the tables. Status notices refresh independently on a language change.
- Bundled a 4,656-byte JetBrains Mono subset and full OFL, alongside Anek Latin.
  Codes, keys and address fields use it. ADR-031 records the pinned official
  source, hashes, subset command, architecture and remaining scope. No module,
  runtime dependency, external font/translation request or OS installation added.
- Initial asset-budget failure led to actual deferred chat and Sites scripts.
  Home loads neither module nor hidden command logs. Conversation controls stay
  disabled until the chat handlers are installed. All lazy actions keep using
  the shell API boundary. Both the old aggregate test and a new fully rendered
  first-load test retain the strict 100,000-byte limit. Final native evidence:
  core assets 87,037 bytes; complete English load 96,738, Banglish 97,083, counting
  the inline catalog, CSS, JS, mark and both fonts even when one is not visible.
- Production-rendered browser fixtures replace raw-template file serving. Copy
  wiring checks resolve only referenced catalog keys across the actual scripts;
  rendered DOM checks retain Sites containment and permanent-warning behavior.
  Old private-index test references, builtin-shadow lint errors and a template
  glyph check were repaired. Explicit constant asset choices removed the new
  path-taint lint finding without suppressing that security check.
- Screenshot review caught stale English sharing rows and a CSS hidden suffix.
  Sharing now refreshes on opening; the suffix is catalog-backed. Expanded tests
  prove Banglish menus, QR/public confirmation, address/code fonts, status-notice
  refresh, no overflow at 320px, and axe AA. Images were inspected. No existing
  assertion, deadline, concurrency setting, budget or safety boundary was weakened.
- Existing shell/domain/registration and Home lifecycle browser suites pass.
  Final static-demo proof passes both bases, all six areas, both languages/themes,
  320/1440px and axe AA with zero HTTP API/outside requests/service workers.
  The demo uses the actual Go renderer, copied feature scripts, tables and fonts.
- A fresh native race-built two-runtime browser fixture passed in 7.48s: real
  authenticated Home discovery, private API, encrypted receiving event store and
  delivery ACK. It also proves no eager feature requests, real Banglish HTTP
  errors and JavaScript-disabled fallback, plus remote withdrawal/local-site
  containment. This is local runtime proof, not a NAT/mobile/field-test claim.
- Final complete Linux gate exited 0: lint 0 issues; race tests including command
  10.826s, app 3.915s, server 14.810s, dashboard 2.306s, scripts 2.625s, demo 1.134s
  and landing 1.227s; version injection; three zero-CGO targets; tray; shipped
  scan. Native budget checks passed in 1.103s. Whole fixture commands stayed
  sequential and every live handle was followed to completion. Owned Linux
  fixture/network were removed after exit 0; shared build cache remains.
- No milestone is closed. First-run/CLI copy, backend-provided diagnostics and
  the native whole-suite timing blocker remain open. Verify Latin date formatting
  under bn-Latn before closing localization. Commit locally to main without PRs;
  no Action, push, product tag, release, signing, host integration or publication.

### 32: Landing Favicon Delivery And Conventional Fallback

- The owner reported the missing favicon while iteration 31 was finishing.
  Committed that verified UI work as 2789b1c on main, then started this fix from
  a clean checkout. The new full isolated Linux baseline passed with reaping init.
- Read-only public HTTP checks confirmed the live page returned 200 with no icon
  metadata, while /beacon/assets/favicon.svg and /beacon/favicon.ico returned 404.
  Local generated pages already had the SVG link; the older deployment had not
  received it. No remote source/configuration/publication action was taken.
- Added a failing regression for all six locale/publication pages, genuine ICO
  frames, and generated fallback copies. It failed on missing metadata and the
  missing ICO asset before implementation. Kept the canonical SVG and added a
  real 16/32/48px ICO generated from it with the existing Chromium renderer and
  Pillow 11.3.0. The optional make landing-icons helper requires no runtime tool
  or application module. Normal landing generation copies the source icon to
  /docs/assets and both project-root favicon.ico aliases.
- All locale pages now declare the ICO fallback alongside the SVG. Source ICO
  SHA-256: 404d2dd14e300a5e1fb97fe21384da4099a54f41ec93018f8a09e39d7e8387b5;
  canonical SVG SHA-256: b8af0dad907a772c1467fb2b182429fc49a53717ec058a774246bbdbf7784430.
  The 4,233-byte ICO decodes at all three resolutions and retains the amber dot
  and white beam. Aliases are byte-identical. The encoder's PNG-backed frames
  follow the documented Pillow ICO format:
  https://pillow.readthedocs.io/en/stable/handbook/image-file-formats.html#ico
- Browser tests prove declared project-path URLs return icon data with the proper
  MIME type, Chromium decodes the real ICO, and the root fallback is identical.
  Controlled diagnostics found Playwright interception broke ICO transport even
  with an unconditional continue. Existing language/privacy routing and every
  assertion complete first; the separate same-origin image proof uses native
  transport afterward. No lookup assertion or deadline was relaxed.
- Full language/privacy and release-download browser suites pass, including
  precedence/fallback/privacy, refused malformed metadata, checksums, platforms,
  and phone sharing. Updated all affected static fixture MIME/file allowlists.
  Native landing race tests passed in 1.253s; html-validate 11.10.0 passed all six
  pages. Largest conservative initial landing load, including both icon formats,
  is 91,635 bytes, below the unchanged 150 KiB bound.
- Final full isolated Linux gate exited 0: lint 0 issues; race suite (server
  10.752s, scripts 1.663s, demo 1.084s, landing 1.142s; unchanged packages cached),
  version injection, all three zero-CGO targets, tray and shipped scan. Fixtures
  ran sequentially, all live handles reached terminal results, and the owned
  container/network were removed after exit 0. Shared build cache remains.
- The fix is local to main as requested, without a PR. Live publication and all
  milestone closure remain pending under the no-Actions/no-push/publication hold.
  No tag, release, signing, OS change or remote configuration change occurred.

### 33: Localized First Run, Shared Screen Resources And Latin Dates

- Started clean on main at 132211c. The complete isolated Linux baseline passed
  with reaping init, normal concurrency and unchanged bounds. The new real HTTP
  test first failed on English-only setup, an absent font route and the missing
  preference endpoint.
- Moved setup copy into internal/i18n: 349 matching keys, comprising 25 setup
  keys and 324 dashboard keys. Scoped immutable tables/JSON keep setup copy out
  of the initial dashboard catalog. Go renders setup and completion in the
  chosen language before JavaScript. Both language and theme controls work
  without JavaScript and keep private draft values in POST bodies.
- Appearance changes preserve and escape the name, optional folder and checkbox
  without creating identity/config/state, touching the selected folder or
  enabling autostart. Tests retain exact Host/Origin, cross-site, 16 KiB body,
  optional-folder, four setup-choice and retry/state assertions. Only Start
  saves people.language and the existing theme setting in the original setup
  completion order. Empty language preserves old configurations; round-trip and
  enum checks cover supported stored values. Explicit queries and remembered
  browser preferences can override the installation default.
- Extracted the common fonts, licenses, theme and mark to internal/ui/resources.
  Git records all five bundled asset moves as byte-identical renames; compiled
  dashboard CSS is unchanged. Both existing size bounds remain below 100,000
  bytes: conservative core 89,079 (including the extra raw shared CSS and
  licenses), complete English load 96,769 and Banglish 97,117, including the
  inline catalog and both fonts. No module or runtime dependency was added.
- Native Intl evidence showed bn-Latn falling back to Bengali-script dates.
  Catalog date locales plus explicit Latin numbering now give Latin timestamps
  and modified dates. Browser regressions retain invalid-date fallbacks and
  Bengali-script user names/messages; no user data is transliterated.
- A race-built native first-run fixture passed the real browser -> loopback
  handler -> identity/config/state -> saved-language/theme Home flow. Keyboard,
  JavaScript-disabled preferences, draft preservation, input escaping, browser
  override and no outside requests are checked. Both languages/themes pass axe
  AA and 320px overflow checks; screenshots were inspected. Native focused race
  tests pass, including first-run in 1.573s. Shell/domain/registration, Home
  lifecycle and static-demo browser suites also pass with their prior assertions.
- A fresh native race-built two-node application fixture passed in 8.28s:
  authenticated Home discovery, operator API, encrypted receiving event store,
  delivery ACK and remote withdrawal with local Sites retained. This is local
  runtime evidence, not a phone/NAT/field acceptance claim.
- The first final gate caught an unchecked shutdown error in the new test
  cleanup; it now checks the joined Run result. The final complete isolated
  Linux gate exited 0: lint 0 issues; race suite (command 14.900s, app 6.936s,
  config 1.679s, first-run 2.008s, server 25.888s, dashboard 2.827s, scripts
  3.178s, demo 1.316s, landing 1.577s); version injection; all three zero-CGO
  targets; optional tray; shipped scan. No assertion, deadline, scheduling
  setting or size/memory bound was weakened. Fixtures ran sequentially and all
  live handles reached terminal results. Owned validation containers/network
  were removed afterward; the shared build cache remains.
- ADR-032 records resource/catalog boundaries, persisted defaults and the Latin
  date fallback; README and CONTRIBUTING describe the choices and real setup
  browser proof. CLI/backend diagnostic localization, the tray mark, native
  whole-suite timing and remaining milestone criteria are open. No milestone,
  shipped feature ID or release metadata changed. Local commit to main only;
  no PR, Action, push, tag, release, signing, OS integration or publication.

### 34: Command Language And Structured Operation Diagnostics

- Started clean on main at bd03a56. The complete isolated Linux baseline passed
  with reaping init and normal concurrency. New tests first failed on English-only
  saved-language help and the absent --lang option.
- Centralized formatted command help, usage, flag descriptions, validation,
  status words and command/controller errors under 169 cli. keys. The tables now
  have 518 matching keys. A read-only people.language lookup selects the saved
  default; --lang en|bn-Latn before the command overrides it (bn is an alias).
  Missing/invalid/duplicate choices return 2 before running the command. The
  parser leaves option-looking message content intact and initializes no files.
- Command writers hold immutable per-invocation language metadata and forward
  bytes unchanged. JSON fields, enum values, public keys, paths and user text
  remain data; version/health protocol output and existing exit statuses are
  retained. The tray's doctor subprocess forwards the selected language. No
  new environment variable, locale probe, runtime/module dependency or service.
- Added structured i18n.Errorf diagnostics and explicit user-boundary rendering.
  Tests preserve nested errors.Is causes, printf verbs/order, original English
  log rendering and literal percent/markup/Bengali-script arguments. Numbered
  Text arguments can render structured details in their requested language too.
- A real HTTPS-controller/dashboard test first showed a Banglish prefix followed
  by English detail. The eleven operation-error append boundaries now localize
  structured details by request language. The test passes and proves rejected
  port input creates no TLS material; raw imported error data remains intact.
- Local command requests carry Accept-Language through a cloning transport that
  refuses another scheme/authority, retains disabled proxies/redirect refusal,
  and composes with operator authentication. Both wrappers forward idle-connection
  cleanup. Tests retain authorization, CSRF, response bounds and raw JSON, and
  check manual message-send language, Origin/token and a body equal to --lang=en.
- Native affected-package race tests pass: command 21.954s, i18n 1.569s, first-run
  2.470s, dashboard 4.430s and demo 1.909s. An actual zero-CGO Windows binary
  passed saved Banglish help/config validation, English override, area help and
  invalid-key diagnostics. Configuration hash and the single owned file stayed
  unchanged; the owned smoke directory was removed. Version output remains
  beacon 0.0.0-dev (unknown), not a release claim.
- Early final checks caught body-close/switch issues in new tests, then a voice
  guard that still searched for literal Go-file copy. Corrected the helpers;
  the guard now reviews actually referenced catalog text in both languages and
  retains the required unchanged-files warning plus its CLI output binding. The
  real trust-command test also checks the rendered English warning with its
  existing injected trust store. No real trust installation/removal occurred.
- The final whole isolated Linux gate exited 0: lint 0 issues; race suite
  (command 11.104s, server 11.960s, dashboard 1.777s, scripts 1.804s, demo 1.134s,
  landing 1.159s; unchanged packages use normal cache); version injection; all
  three zero-CGO targets; optional tray; shipped scan. Initial UI catalogs still
  exclude cli. keys; both unchanged 100,000-byte bounds pass. No assertion,
  deadline, concurrency or resource bound was weakened. All fixture runs were
  sequential and live handles reached terminal results. Owned containers/network
  were removed after terminal inspection; the shared build cache remains.
- ADR-033, README and CONTRIBUTING record the language/diagnostic boundaries.
  Tray labels/tooltips, stored status warnings, doctor fields and other platform/
  runtime/discovery diagnostics still need localization. Native full-suite timing
  remains open. No milestone, shipped feature ID or release metadata changed;
  local main commit only, with no PR, Action, push, tag, release or publication.

### 35: Canonical Tray Mark And Localized Application States

- Started clean on main at ed9db92. The complete isolated Linux baseline passed
  with reaping init and unchanged scheduling/bounds. The first new regressions
  failed on the old 16px letter artwork, wrong mark colors/locations and
  hosting-centered English menu actions.
- Replaced the glyph with the exact beam/dot geometry and Night primary/amber
  colors. A flat rounded Night canvas keeps contrast on either system theme.
  All states retain the same mark; warning, public sharing and pause add distinct
  white shapes in the unused lower-right region. Running is an application
  state, never a reach claim. The initial arrow touched the protected mark-pixel
  region; moved its artwork down without relaxing the regression assertion.
- Generate antialiased 32px artwork using only standard Go image/PNG support.
  Windows receives one 32-bit DIB ICO with correct bottom-up pixels/AND mask;
  other tray backends receive the identical PNG. Tests decode and compare every
  pixel, check alpha/mask bits, canonical reference points and bundled SVG
  geometry, and require distinct state shapes without recoloring the mark.
- Native Windows LoadImageW successfully loaded all four generated ICOs at
  both 16 and 32 px and destroyed all eight handles. This opens no tray or
  desktop window and is decoding evidence, not full desktop interaction proof.
  Exported the actual PNGs to an owned preview directory and inspected them at
  small/enlarged sizes on light/dark backgrounds. No image service, module,
  runtime asset file or font dependency was added.
- Added 23 tray. entries to the central catalogs (541 matching total keys).
  Actions, hints, release/resume labels and state tooltips resolve in English
  and Banglish. The seven menu actions retain their order/behavior and now name
  the one application. A stopped app overrides its last public-sharing fact;
  the real tray adapter test proves that state selection without opening a UI.
- Successful setup now hands its newly saved language to desktop output/tray
  metadata. An explicit --lang choice retains priority. Tests check both paths,
  preserve previous writer metadata and retain raw output bytes. Catalog-key
  checks also resolve the native adapter's local text bindings.
- Native affected-package race tests passed: command 12.024s, traymenu 1.266s,
  dashboard 2.458s, first-run 1.892s, scripts 3.682s (i18n cached). Native
  tray-tagged state/key tests passed in 1.229s; native tray-tagged lint reported
  0 issues. The first final complete Linux gate exited 0: lint 0 issues; all race
  tests (command 10.260s, app 3.526s, traymenu 1.098s, server 12.432s, dashboard
  2.063s, scripts 1.967s, demo 1.134s, landing 1.162s); version injection; all
  three zero-CGO targets; optional tray; shipped scan. Both initial UI budgets
  still pass; tray copy/artwork stays outside that initial bundle.
- No assertion, deadline, concurrency setting or resource bound was weakened.
  Whole fixtures ran sequentially and all live handles reached terminal output.
  Owned validation containers/network were removed after terminal inspection;
  shared build cache and the explicit preview artifacts remain. ADR-034 records
  the rendering/state/language decisions and their field-verification limits.
- Doctor report fields, stored status warnings and other runtime/platform copy
  remain open, alongside executable/installer icon wiring, native whole-suite
  timing, desktop/OS acceptance and the other milestone criteria. No milestone,
  shipped ID, release metadata, installed trust/autostart/firewall or remote
  configuration changed. Local main commit only: no PR, Action, push, tag,
  release, signing or publication.

### 36: Read-Only Application Doctor In Both Languages

- Started clean on main at 5eb6a94. The complete isolated Linux baseline passed
  with reaping init and normal concurrency. A new real identity/config/state
  regression then failed because doctor still required an Apps folder after a
  complete identity-only setup.
- Doctor now treats no site folders as valid optional setup. Explicit unreadable
  configured folders and required missing runtimes still fail. Added display-name
  and read-only identity-file metadata checks; a configured missing/empty/nonregular
  identity fails without repair. Presence is explicitly not a key-content or
  permission validation claim. Startup/first-run identity initialization is unchanged.
- Captured report facts retain their copy keys until rendering, with 75 doctor.
  entries (616 matching total catalog keys). One snapshot renders English and
  Banglish without repeating probes. Raw paths, names, versions, tool output,
  log lines and stored diagnostics keep their original data. Existing support
  coverage and missing-root assertions retain their meaning with Sites labels.
- Added one bounded GET of the existing recorded-root services API through the
  production local client. It reports all four lifecycle facts, warning on
  missing/unknown/disabled/unavailable states and distinguishing lifecycle from
  readiness/reach. A real four-service runtime test stops Links and observes that
  independently of running Events, then verifies the actual Banglish command
  report. Redirect refusal, selected request language and absent-key refusal pass.
- Credential reads now use identity.Load, a read-only entry to the existing key
  validator. It cannot enter Open's create-if-absent path, including a file-loss
  race. Tests cover missing directories, unchanged existing keys and rejection
  without repair of invalid files. No key format or cryptography changed.
- Report tests compare root-scoped file snapshots, including bytes, modes,
  modification times and inventory, before/after collection and both renderings.
  Probes run once, percent/braces/Bengali-script data remains intact, and private
  key bytes are absent from output. The existing 1 MiB log read, newest-20 filter,
  500-byte summary and diagnostic timeouts remain.
- Native affected-package race tests passed: doctor 1.251s, identity 3.360s,
  i18n 1.079s, command 11.449s and scripts 2.033s. Native lint caught an
  environment-selected test executable and path-based snapshot read. The fixed
  sibling executable/root-scoped APIs corrected those findings; native lint now
  reports 0 issues. The zero-CGO Windows command passed real read-only platform
  probes in both languages through a race-built opt-in harness in 0.72s, with
  owned config/state/key bytes unchanged and no additional files/directories.
  A final native doctor-package run passed the revised rooted snapshot in 1.263s.
- The first final full isolated Linux gate exited 0: lint 0 issues; all race
  tests (command 10.231s, app 3.964s, bundle 8.553s, events 22.598s, identity
  3.588s, Links 63.076s, doctor 1.292s, server 12.501s, dashboard 1.638s,
  scripts 2.589s, demo 1.293s, landing 1.185s); version injection; three zero-CGO
  targets; optional tray; shipped scan. Initial dashboard budget checks still
  pass with doctor copy excluded from that bundle. No assertion, bound, deadline
  or scheduling setting was weakened. Whole fixtures were sequential and all
  live handles reached terminal results. Owned containers/network were removed
  after exit-0 inspection; shared build cache and native acceptance artifacts remain.
- ADR-035, README and CONTRIBUTING record the report/identity/API boundaries.
  Stored scanner/runtime/status warnings and remaining platform/discovery copy
  still need structured localization. Native whole-suite timing, app-icon/OS
  acceptance and other milestone gaps remain open. No milestone, shipped ID,
  release metadata, trust/autostart/firewall setting or remote state changed;
  local main commit only, without PR, Action, push, tag, release or publication.

### 37: Localized Stored and Published Warnings

- Started clean on local main at `8beaaee`. The full baseline isolated Linux
  gate exited 0. Its original live handle had been lost during context rollover;
  authoritative container exit/state/log inspection recovered that result
  without restarting it. The native full-suite timing blocker remains open.
- A new real scanner -> Sites/UI handler test failed first: Banglish status
  contained English unknown-manifest-key and missing-root warnings. It now
  checks status and site detail while alternating languages, preserving literal
  percent signs, braces and Bengali-script manifest/path data.
- Added 23 matching `notice.` catalog entries (639 total keys per language).
  Copy descriptors retain a key and raw string arguments alongside an English
  fallback. Only known warning keys with the exact argument count resolve;
  legacy, unrelated, unknown/newer and incomplete descriptors keep Message.
  No English-string matching, data translation or state migration is used.
- Scanner/manifest/handler warnings keep codes/paths and English Message. Sites
  publication, cloned indexer snapshots and dashboard handlers preserve and own
  their descriptor arguments. Status/site-detail JSON remains string arrays,
  rendered for each request. UI preference republication stays independent of
  caller mutations. No initial dashboard assets or scoped UI catalog grew.
- Actual port acquisition against an occupied TCP preference now saves optional
  copy metadata with its existing fallback warning. The actual status command
  renders that warning and runtime notices in English/Banglish through a live
  dashboard HTTP server, then renders the stored warning after the server stops.
  State bytes remain unchanged; the fixture closes and joins its server.
- Doctor's captured scanner and persisted port warnings now resolve with the
  report language. Its existing once-only probes, raw-data/private-key checks
  and unchanged file inventory/bytes/modes/timestamps assertions still pass.
  Round-trip/fallback/clone tests and producer-to-catalog argument checks cover
  descriptor storage and every new warning binding in both languages.
- Native affected-package race tests passed: i18n 1.256s, state 1.250s,
  doctor 1.513s, app detection 1.222s, scanner 1.309s, UI 1.622s,
  server 15.771s and command 11.747s; unchanged indexer/dashboard results reused
  the Go test cache. Native lint caught new fixture issues and three existing
  Windows bundle-test if chains. Root-scoped reads, wrapped-error checks, copy
  variable naming/comments/imports and behavior-preserving switches corrected
  them. Full native lint now reports 0 issues. Final focused native races pass:
  i18n 1.102s, state 1.058s, command 1.140s and Windows bundle tests 2.210s.
  No assertion, deadline, limit or scheduling setting was weakened.
- The existing Playwright shell/domain/registration fixture passed with axe:
  both languages/themes, keyboard/focus, 320px layout, language refresh,
  operator boundaries, registration, path preservation and unchanged assertions.
  This is browser regression evidence, not a new desktop/OS field proof.
- Final full isolated Linux gate exited 0: lint 0 issues, complete race suite
  (command 14.839s, app supervisor 7.321s, i18n 1.405s, doctor 1.846s,
  state 1.144s, server 27.917s, UI 2.262s, dashboard 3.106s, scripts 3.163s,
  demo 1.326s, landing 1.487s; unchanged packages reused the Go test cache),
  version injection, all three zero-CGO targets, optional tray and shipped scan.
  Baseline/final containers used the existing reaping-init image, 4 CPUs, 6 GiB,
  internal network and build-cache volume. Whole fixtures ran sequentially;
  live handles and authoritative container states reached exit 0. Owned stopped
  containers and their network were removed; shared cache/artifacts remain.
- ADR-036, API documentation and CONTRIBUTING record compatibility and ownership. Remaining nested
  platform/runtime errors, local HTTPS/trust status and discovery endpoint copy
  remain separate work. Native timing, real app-icon/OS acceptance and all other
  milestone gaps remain open. The earlier favicon fix is local; publication
  remains held. Local main commit only: no PR, Action, push, tag or release.

### 38: Localized HTTPS/Discovery Diagnostics and Honest Trust Status

- Started clean on local main at `2293326`; full isolated Linux baseline gate
  exited 0. The existing native whole-suite timing blocker was not retried or
  declared repaired. Whole fixtures continued sequentially.
- New HTTPS status and parsed Tailscale endpoint regressions failed first on
  English text in Banglish requests. A monitor regression failed first on joined
  recovery errors losing language bindings. All now preserve selected copy,
  original wrapped causes and literal OS/command/path percent/braces/script data.
- Added 92 matching catalog entries: 37 `platform.` TLS/trust entries, 47
  `discovery.` error/log entries and eight `notice.` Tailscale explanations,
  giving 731 keys per language. Moved 73 distinct diagnostic formats without
  changing their English Error text, plus seven existing English log formats.
  Printf/key/argument guards include Windows-tagged producers. Initial UI
  catalogs/assets retain their unchanged strict sub-100,000-byte assertions.
- `i18n.Join` preserves ordered multi-error rendering and errors.Join's English
  text/Is/As chains, including independent input/unwrap collections. The monitor
  retains several owned errors through the final language boundary. Foreign
  diagnostics remain raw data; background logs keep their existing English text.
- HTTPS stores the diagnostic error until request rendering, with a private
  JSON-excluded field and the existing string Warning fallback. A failed trust
  action while TLS is healthy now says it needs attention instead of claiming
  HTTPS is off. Unexpected listener closure has its own localized explanation.
  Failed root/trust reads do not reuse a cached positive trust claim. A normal
  never-enabled installation with no root stays quiet.
- Actual local TLS keeps serving after an explicitly requested injected trust
  failure. Actual HTTP status alternates languages without repeating trust calls
  or changing certificate inventory/bytes/modes/timestamps. Broken existing keys
  are not replaced and no leaf is issued on their parse failure. No private-key
  bytes or internal error field reach JSON. Trust mutation and Tailscale execution
  tests use controlled boundaries, not actual OS trust/config changes.
- Tailscale notices survive publication/snapshot/endpoint cloning. Missing,
  stopped, login, starting, no-address, IP fallback, verified and unverified Serve
  cases retain URL/kind/state facts. CLI status preserves raw machine State/Host,
  selected Message, read-only arguments, exit status and foreign error detail.
- The browser regression failed on the missing Banglish install link before the
  UI changed. Advertised URLs now carry optional backend `state`, and the control
  uses `NotInstalled` rather than English diagnostic matching. The full existing
  shell/domain/registration browser fixture then passed with axe, keyboard/focus,
  both themes/languages, 320px layout, the refreshed HTTPS warning and unchanged
  prior assertions. Diagnostic words cannot create an installation action.
  The checked-in lazy Sites module and labelled demo were regenerated.
- Native affected-package race tests passed: command 11.075s, tlsca 1.284s,
  HTTP transport 1.240s, discovery 1.131s, dashboard 1.930s, i18n 1.161s and
  scripts 2.772s. After the endpoint/UI change, discovery 1.113s, dashboard
  1.662s, scripts 1.594s and demo 1.184s passed. Full native lint: 0 issues.
- The first final isolated Linux gate passed, then final review added a
  disappearing-root regression. It failed first on TrustInstalled=true with no
  root/diagnostic. Status now verifies rather than trusting action history;
  the missing file remains absent. Focused native trust/listener tests passed
  in 1.223s, full native lint still reports 0 issues, and a fresh full gate
  validated this revised source rather than reusing the earlier candidate.
- The final full isolated Linux gate exited 0: lint 0 issues; complete race
  suite (command 11.556s, i18n 1.314s, discovery 1.175s, doctor 1.499s,
  server 16.042s, dashboard 2.696s, scripts 2.540s, demo 1.165s, landing
  1.236s; unchanged packages reused Go's test cache); version injection; three
  zero-CGO builds; optional tray; shipped scan. Validated source tree:
  `9626658d84e985dacba20837dd0a5f90b999ed8b`. No assertion, bound, deadline or
  scheduling option changed. All live handles and container states were terminal
  exit 0 before the three owned containers/network were removed. Shared build
  cache and artifacts remain; unrelated containers were untouched.
- ADR-037, API documentation and CONTRIBUTING record display/diagnostic/control
  boundaries. Certificate subjects, cryptographic construction, trust-store
  calls, private-file modes/retries and Tailscale mutation arguments are intact.
  Remaining runtime/add-on/inspection/config diagnostics and broader milestone
  acceptance are open. No milestone, shipped ID, release metadata or remote state
  changed. Local main commit only: no PR, Action, push, tag, release or publication.

### 39: Localized Runtime Status and Integrity Diagnostics

- Started clean on local main at `009f015`; full isolated Linux baseline gate
  exited 0. The native whole-suite timing blocker remains open and was not
  retried unchanged. All whole fixtures continued sequentially.
- A real asynchronous manager/download/HTTP API regression failed first because
  a busy Banglish status described PHP in English. The production adapter now
  carries description bindings and diagnostic causes with the existing runtime
  facts. The same fixture alternates languages during busy/terminal states,
  retains raw version/state/hash data, performs exactly one download, excludes
  raw downloaded content and leaves no rejected staging payload registered.
- Added 85 `runtime.` entries for 79 existing diagnostic formats, four
  descriptions and two error contexts. Replaced the ephemeral preparation
  notice with a structured error; catalogs now have 815 matching keys per
  language. Existing English defaults and printf order/argument counts remain.
  The source-binding guard now covers runtime/PHP producers as well as prior
  platform/discovery copy, including tagged files.
- Manager terminal diagnostics remain errors rather than flattened strings.
  Status retains English fallbacks, a private description key and diagnostic.
  The UI renders on a copy of the provider's collection, excludes internal
  metadata from JSON and preserves legacy strings, raw identifiers, connection
  fields, installation/running/busy flags and progress. Shared source slices
  remain unchanged across repeated English/Banglish reads.
- WarningErrors carries live nested preparation failures through handler/UI
  publication and preference republication, cloning the containing collections.
  Nested runtime errors now resolve with their outer context. No state migration
  or language-driven runtime/config write is introduced.
- Installer/database/PHP validation, settings, process and close diagnostics use
  structured errors and grouped causes. The final PHP session handoff resolves
  owned Error text before gofast logs it, preserves Is/As/Unwrap, and leaves
  foreign output/fatal classifiers intact. Pinned versions, URLs, hashes,
  archive/path checks, process arguments, timeouts, cleanup/removal scope and
  explicit lifecycle behavior are unchanged; no new dependency or crypto.
- Browser verification follows mobile close/change/reopen and desktop live
  refresh without queueing add-on actions. A realistic 64-character integrity
  digest exposed horizontal overflow at 320px; the assertion failed before
  adding `overflow-wrap:anywhere`. Full checksum text now wraps visibly. All
  prior shell/domain/registration, language/theme, keyboard/focus, operator and
  axe assertions passed. The generated CSS/demo are current; inspected image:
  `C:\Users\tanzir\AppData\Local\Temp\kilo\beacon-runtimes39-browser\beacon-addon-diagnostics-bn320.png`.
- Native affected races passed: command 12.494s, runtime manager/installer
  1.458s, UI 1.836s, dashboard 2.633s, i18n 1.576s, scripts 2.202s,
  demo 1.457s; unchanged PHP result reused Go's test cache after its earlier
  1.565s pass. Full native lint reports 0 issues. No test meaning, assertion,
  deadline, byte bound or package scheduling option was weakened.
- Full final isolated Linux gate exited 0: lint 0 issues; complete race suite
  (command 10.934s, app 4.086s, i18n 1.713s, doctor 1.275s, PHP 1.345s,
  runtime packs 1.096s, server 12.354s, UI 1.433s, dashboard 2.811s,
  scripts 2.450s, demo 1.129s, landing 1.209s; unchanged packages reused Go's
  test cache); version injection; all three zero-CGO targets; optional tray;
  shipped scan. Both strict initial UI budget tests retain their original
  sub-100,000-byte limits. Validated tree:
  `09d82298fa42fc19cd1ee0eaf5a47dcdf3b08fae`. Every live handle and owned
  container state reached terminal exit 0 before the two containers/network
  were removed. Shared cache, artifacts and unrelated containers remain.
- ADR-038, API documentation and CONTRIBUTING record binding/ownership behavior.
  The local download/probe evidence does not establish new production PHP/DB
  installation or desktop/OS/field acceptance. Other inspection/config/state
  diagnostics, native timing, human read-aloud and milestone/release gaps remain
  open. Local main commit only: no PR, Action, push, tag, release or publication.

### 40: Gate Repair for LAN Introduction Replacement

- The iteration began at `a00d7dd` with a green isolated Linux baseline. During
  final validation of pending file/inspection localization work, the unchanged
  normal-mDNS restart test failed with a remote QUIC resource-limit closure.
  Localization work was held while the gate repair was isolated.
- Focused diagnostic runs reproduced peer connection-slot exhaustion. New
  controlled tests failed first on a fresh introduction using the superseded
  listener and on a pending dial ignoring an authenticated incoming connection.
  Earlier partial repairs stayed red and were not treated as acceptance.
- Introduction ownership now coalesces background work per peer. Explicit fresh
  requests cancel and join stale discovery, retire superseded connections and
  replace cached endpoints. A newly authenticated connection cancels the stale
  dial; the Beacon stream uses that connection with dialing disabled and still
  requires reciprocal authentication/ACK. Send has no new retry.
- Existing peer/global connection, stream, request and dial limits, protocol,
  LAN policy, assertions and deadlines remain unchanged. Ownership records are
  removed on completion; cancellation and service shutdown still join work.
- All five selected Linux race tests passed twenty times (100 results, 13.539s),
  including normal mDNS/restart and hard caps; no resource-limit block was logged.
  Full native lint: 0 issues. Complete native links races passed in 65.099s.
- A repair-only candidate passed the full isolated Linux gate, exit 0: lint,
  complete race suite (links 63.228s, command 10.044s, dashboard 1.687s,
  landing 1.138s; unchanged packages reused Go's cache), version injection,
  three zero-CGO builds, optional tray and shipped scan. Validated tree:
  `62a5d82b251f82d6c4ba6dab20ec11b35759bcc4`. Its container exited 0 without OOM.
- ADR-040 records the ownership/connection decision and scoped evidence. Native
  whole-suite timing and all milestone/field/release gaps remain open. Pending
  localization changes are separate from this repair and will receive their own
  final gate and local commit. No PR, Actions, push, tag, release or publication.

### 41: Localized File and Inspection Diagnostics

- Resumed the pending diagnostic changes after the repair-only full gate and
  local commit `fe379de`. The earlier regressions had failed first on English
  nested config validation and scanner inspection text in Banglish output.
- Added 96 catalog entries (76 platform, 20 inspection), replacing two flattened
  transient notice contexts: 909 matching keys per locale. Config validation,
  loading/watching, state I/O, identity validation and site inspection retain
  their English fallback, wrapped causes and raw parser/path data until rendering.
  File/schema/ACL/scalar/crypto rules and persistence operations are unchanged.
- ErrorNotice carries a private live error graph through the existing Notice
  collection, replacing ADR-038's parallel WarningErrors option. Collection
  cloning keeps language bindings. JSON omits private causes and retains the
  English fallback. Existing stored Copy descriptors and legacy fallbacks remain.
- Scanner warnings keep code/path/message facts and nested causes through
  registration, handler publication and doctor output. A bad root does not
  displace healthy sites. A controlled PHP failure retains the OS permission
  cause and nested runtime explanation. Repeated language reads preserve raw
  percent/braces/Bengali-script path data without repairing or creating files.
- Malformed-edit watcher recovery, registration rejection, doctor failure facts,
  file inventory/bytes and Notice ownership/serialization tests pass. Native
  affected-package races passed (command 14.614s, config 2.574s, state 1.304s,
  doctor 2.832s, identity 7.500s, app 1.905s, scanner 3.248s, server 32.366s,
  UI 3.763s, dashboard 5.835s, i18n 5.094s, scripts 5.384s). Late handler/source
  guard tests passed separately; final full native lint reports 0 issues.
- The existing shell/domain/registration browser fixture reached terminal exit
  0 with all prior assertions, axe, themes/languages, keyboard/focus and 320px
  checks. Its recorded terminal result was recovered after output truncation;
  the fixture was not restarted. No frontend/generated assets changed here;
  strict initial UI byte limits remain intact.
- Final full isolated Linux gate exited 0: lint 0 issues; complete races
  (command 11.388s, i18n 1.453s, links 63.351s, doctor 1.263s, server 15.259s,
  dashboard 1.857s, scripts 1.949s, landing 1.299s; valid cached results reused),
  version injection, three zero-CGO builds, optional tray and shipped scan.
  Validated source tree: `ff6494328e05086ec656fe5ef00329559b484a7e`.
- Every live handle and all ten owned containers were terminal before cleanup.
  Failed diagnostic candidates retain their red exit records; baseline, final
  repair/stress and final localization fixtures exited 0, without OOM. Removed
  only those stopped containers and their internal network. Shared cache,
  transcripts/artifacts and unrelated containers remain.
- ADR-039, API docs and CONTRIBUTING record diagnostic lifetime and compatibility.
  Native whole-suite timing, remaining interface/service diagnostics, human
  read-aloud and milestone/field/release gaps remain open. No PR, Actions, push,
  tag, release, publication or remote configuration change.

### 42: Localized Service, Detection and Command-App Status Copy

- Started clean at `b42e0a0`; full isolated Linux baseline gate exited 0. The
  existing native whole-suite acceptance limitation was not retried unchanged.
- New tests failed first on flattened service errors, English UI outages and
  detection explanations, and command-app status text. A stopped-page fixture
  exposed a comment terminator becoming executable HTML. The actual Go-rendered
  browser fixture also failed first on a 980px mobile layout.
- Added 112 matching keys: 98 `service.` diagnostic/page entries and 14
  `inspection.detect*` explanations, totaling 1021 per locale. Moved 79 distinct
  diagnostic formats while preserving default English, printf verbs/order,
  wrapped/grouped causes and foreign data. Source/arity guards cover tagged
  producers; the initial dashboard catalog and byte limits remain unchanged.
- Services API reads render private retained diagnostics on copied snapshots,
  preserving state/counters and the supervisor's English fallback. Application,
  UI, command lifecycle and preferences/port/index errors retain nested causes.
  Port allocation, process isolation, retry/health/shutdown, listener, permission
  and crypto rules are unchanged.
- Detection bindings survive scanner/indexer, publication, list/detail/search
  and doctor. Entry clones own metadata arguments. Version-1 caches add optional
  `detection_copy`, excluded from public JSON; older entries keep fallback text.
  Only detection templates join the Copy allowlist; unrelated printf keys and
  incomplete descriptors retain fallback. Reads leave cache/site bytes, raw
  user descriptions and percent/braces/Bengali-script filenames unchanged.
- Command status pages localize and escape interpolated names/diagnostics, with
  mobile wrapping and system themes. HTTP statuses, empty HEAD, Retry-After and
  real one-second starting refresh remain intact. Both languages/themes pass
  actual-renderer browser checks; stable pages pass axe AA. Inspected images:
  `C:\Users\tanzir\AppData\Local\Temp\kilo\beacon-interface42-browser`.
- The shell fixture exposed a detached sharing link. A new assertion failed on
  both replaced links and lost keyboard focus before the fix. Identical rows now
  remain connected; changed facts/language still render. All prior shell/domain/
  registration font/layout/language/operator/focus/axe assertions passed. Lazy
  Sites and the labelled demo were regenerated; core JS/CSS are unchanged.
- Full native lint: 0 issues. Affected races passed command 12.713s, app 5.152s,
  detection 1.855s, scanner 1.981s, indexer 1.634s, command supervisor 1.883s,
  UI 2.727s, dashboard 3.311s, preferences 1.429s, doctor 1.866s, i18n 3.228s
  and scripts/demo/landing. Server failed its unchanged persisted-port assertion
  (7402 after restart, expected 7400; package 16.130s). BLOCKED-U1 records this;
  no cause/repair is inferred and no unchanged retry occurred. After the asset
  change, dashboard 2.639s, scripts 2.522s and demo 1.612s passed.
- Full final isolated Linux gate exited 0: lint 0 issues; complete races
  (command 11.964s, app 4.103s, i18n 2.072s, links 64.473s, server 11.958s,
  dashboard 1.996s, scripts 1.805s, demo 1.138s, landing 1.186s), version
  injection, three zero-CGO builds, optional tray and shipped scan. Validated
  tree: `b96943f1a3ddbdb91c453ddd12eec5e1e3482a7d`. Whole fixtures ran sequentially;
  no previous assertion, bound, deadline or scheduling option changed. Both
  containers stopped at exit 0 without OOM before their removal with the owned
  internal network. Shared cache/artifacts and unrelated containers remain.
- ADR-041 and API/contribution docs record compatibility and evidence. Native
  acceptance, other owned diagnostics, human read-aloud and milestone/field/
  release gaps stay open. Local main only; no PR, Actions, push, tag or publication.

### 43: Localized Transport, Message, Bundle, SQLite and Static Copy

- Started clean at `38fc93c`; full isolated Linux baseline gate exited 0.
  Previous native whole-suite/port acceptance limitations remain open and were
  not retried unchanged. Whole fixtures continued sequentially.
- Invalid message, rejected bundle cache, SQLite and generated-page tests failed
  first on English diagnostics. Moved 128 existing error formats in ten owned
  files; added 142 matching entries (transport 27, message 37, bundle 49,
  storage 11, static 18), totaling 1163 per locale. Default English, printf
  verbs/order, wrapped/grouped causes and sentinel identities remain intact.
  Source/arity guards include all new producers and platform-tagged files.
- Human HTTP failures localize at the boundary; NIP-01/NIP-11 protocol defaults
  stay English. A real Banglish-requested NIP-11 response retains its relay name;
  filter rejection text/prefixes remain unchanged. SDK trees, signed content,
  wire records, crypto, validation limits, private-directory/ACL checks, dial,
  relay-access, delivery/ACK/retry and publication policies are unchanged.
- Transport size rejection preserves ErrTooLarge with zero dials. SQLite
  missing-file errors retain os.ErrNotExist and literal percent/braces/Bengali
  path data. Actual database API failures retain 422 and raw driver detail
  without changing invalid bytes or creating sidecars. A rejected signed-bundle
  cache stays untouched and acquires no new content.
- Generated static pages now localize with language/Vary metadata, viewport,
  wrapping and system themes, preserving statuses, empty HEAD, ordinary files,
  ETags, listing opt-in and containment. A parsed filename-link regression failed
  first when raw&copy.txt became raw©.txt and returned 404; escaping the href
  attribute restores the original file. No file mutation is introduced.
- Actual Go-rendered status/static pages pass both languages/themes and 320px
  layout. Dark directory links initially failed axe contrast; inheriting the
  foreground fixes this while retaining underlines. All stable pages pass axe
  AA; starting keeps its real refresh. Inspected artifacts remain in
  `C:\Users\tanzir\AppData\Local\Temp\kilo\beacon-diagnostics43-browser`.
- Full native lint: 0 issues. Affected native races passed command 12.387s,
  app 6.596s, links 67.667s, events 23.580s, bundle 8.790s, SQLite 1.577s,
  static 1.565s, UI 3.203s, dashboard 3.342s, i18n 3.287s, scripts 2.620s and
  demo 1.699s. These scoped results do not close native whole-suite acceptance.
- Final full isolated Linux gate exited 0: lint 0 issues; complete races
  (command 10.648s, app 4.198s, bundle 8.639s, events 21.157s, i18n 1.799s,
  links 63.296s, server 11.997s, SQLite 1.095s, static 1.088s, dashboard
  2.215s, scripts 1.951s), version injection, three zero-CGO builds, optional
  tray and shipped scan. Initial UI budgets retain their original bounds.
  Validated tree: `ee20375692212b180573c83e00e6f3b5452132c7`. All handles were
  terminal before the two exit-0/no-OOM containers and their internal network
  were removed; shared cache/artifacts and unrelated containers remain.
- ADR-042 and API/contribution docs record scope and compatibility. No previous
  assertion, bound, deadline or scheduling changed. Other owned copy, native,
  human read-aloud and milestone/field/release gaps remain. Local main commit
  only: no PR, Actions, push, tag, publication or remote configuration change.

### 44: Localized Access and Platform Control Copy

- Read STATE and completed a fresh full isolated Linux baseline gate from
  a9f5a55 before changing code. PIN/startup/port/stream/PHP regressions were red
  first. Kept the existing native whole-suite timing blocker open.
- Moved 58 owned error formats in access/startup/launch/update/memory/first-run,
  watcher and port paths into structured platform diagnostics. Preserve default
  English, nested/grouped causes and raw OS/path data. Startup action labels keep
  their own language binding; rendering never reruns the registration probe.
  Systemd's display description now names Blackout Beacon; unit IDs/args stay
  intact. Added 93 matching keys, totaling 1256 per locale, outside the unchanged
  initial dashboard catalog/budgets. Source/printf guards cover tagged producers.
- PIN pages select request language and retain it through submission and wrong
  PINs. Contextual templates escape return paths/text. PIN/PHP pages share the
  canonical day/night palette without font faces or protected asset requests.
  Hash/key/constant-time check, bypasses, 4 KiB form cap, safe return path and
  signed 30-day cookie construction/flags are unchanged. Rejections set no cookie.
- Localized stream/log/body-limit refusals and empty PHP-pool guidance; wire SSE
  names/frames, JSON/state, statuses, methods, bounds/caps and deadlines remain
  intact. The PHP-needed page now has localized metadata, responsive styling
  and an empty HEAD body with the GET representation length.
- A pre-cancelled numeric-IP probe unexpectedly bound port 80. Check cancellation
  before each candidate and preserve its cause; the new regression requires zero
  attempts and closes any unexpected listener. Active-context ladder is unchanged.
- Native affected races passed: i18n 3.599s, access 1.186s, autostart 1.196s,
  updatecheck 1.224s, first-run 1.710s, ports 1.127s, watcher 1.195s, PHP 1.580s,
  resources 1.052s, landing 1.300s. Launch/memory compile; targeted server
  body-limit/SSE/log/PHP/reconcile/close tests passed 3.168s. Full native lint:
  zero issues. No unchanged retry of the known native whole-suite blocker.
- Race-built real PIN browser flow passed both languages/themes at 320px, axe AA
  on initial and wrong-PIN states, correct-PIN redirect to the protected app,
  signed HttpOnly/Strict 30-day cookie and zero asset/outside requests. Actual
  Go-rendered status/static/PHP pages also passed both languages/themes, 320px,
  inert data and axe on stable pages; starting retains its real refresh. Inspected
  screenshots: C:\Users\tanzir\AppData\Local\Temp\kilo\beacon-control44-browser.
- Final review caught an edit-script encoding error in existing punctuation.
  Intentionally stopped that obsolete candidate (container exit 143, no OOM),
  restored explicit UTF-8 and verified all 1163 prior values in each locale match
  HEAD. It was never counted as a passing gate.
- Corrected full isolated Linux gate exited 0: lint zero issues; complete races
  (command 15.573s, app 5.742s, bundle 17.004s, events 36.903s, links 65.162s,
  i18n 3.058s, server 14.148s, dashboard 2.314s), version injection, three zero-CGO
  builds, optional tray and shipped scan. Validated source tree:
  f34082c1ef3950c5734b87e324a0507f83a314f3. Only evidence text changed afterward.
  All handles were terminal before removing the two exit-0 containers, the
  intentionally stopped candidate and their internal network; shared cache and
  browser artifacts remain. ADR-043 and API/contribution docs record the decision.
- Local main commit only. No PR, Actions, push, tag, release, publication, remote
  configuration or installed startup/trust change. Human/read-aloud, installer,
  field, native acceptance and remaining milestone requirements stay open.

### 45: Gate Repair for LAN Dial Reservation Ownership

- Read STATE on clean main at 69303b1. The fresh isolated baseline failed before
  feature work: TestTwoApplicationsDeliverEncryptedMessagesAndRecoverOffline
  rejected its initial introduction on all four current TCP/QUIC endpoints with
  "cannot reserve outbound connection: resource limit exceeded" (test 0.51s,
  command package 6.884s). Kept this whole iteration repair-only under section 11.
- A resource-manager/swarm-debug diagnostic run passed thirty application tests
  (80.490s) without reproducing the rejection. This does not erase the failed
  baseline or establish which resource scope rejected it. No unchanged full-gate
  retry was used to claim repair.
- Pinned swarm code permits a cancelled caller to return before backend dial
  cleanup completes. Introduction ownership and address ranking did not cover
  overlap between retiring and new workers. A controlled real-resource-manager
  regression failed first when a fresh same-peer QUIC dial entered while a
  cancelled TCP dial retained its reservation.
- TCP/QUIC now share per-peer backend ownership until Dial/DialWithUpdates
  returns. A waiting replacement retains its caller context and spends no dial
  credit; other peers proceed. Completed attempts remove their ownership record.
  No new retry, detached worker, socket, dependency or cryptographic change.
  Connection/stream/request/address caps, actual dial rate, LAN/DNS policy,
  deadlines, TCP dial updates and event ACK/retry behavior are unchanged.
- The new regression proves cleanup admission, independent peer progress, caller
  deadline, credit accounting, subsequent admission and ownership removal.
  Fresh isolated focused races passed six tests twenty times (120 results),
  covering actual encrypted app delivery/offline recovery, normal mDNS restart,
  stale discovery cancellation, arriving authenticated connections, dial cleanup
  and hard caps. Selected links tests passed in 11.930s. The explicit same-key
  replacement test is also covered by the complete native/Linux links suites.
- Full affected native races passed: command 10.890s, links 65.611s, including the
  mandatory 60-second idle/no-WAN-dial proof. Full native lint reports zero
  issues. These scoped results do not close the older native whole-suite blocker.
- Final full isolated Linux gate exited 0: lint zero issues; complete races
  (command 11.985s, links 66.412s, i18n 3.414s; unchanged packages use the normal
  Go cache), version injection, Windows/Linux/macOS zero-CGO builds, optional
  tray and shipped-file scan. Validated source tree:
  7b46403565ad5fbf1f3dc5deb616b90091c9e8e9. Only evidence text changed afterward.
- All handles reached terminal status before removing four stopped/no-OOM
  containers (baseline exit 1; diagnostic, repetitions and final exit 0) and their
  internal network. Logs/archive artifacts and shared build cache remain.
  ADR-044 records the decision; ADR-020 links the reservation-ownership extension.
- CLI/service integration, all unticked acceptance and human/field/release work
  remain open. Local main commit only: no PR, Actions, push, tag, release,
  publication, remote configuration or installed OS setting change.

### 46: Live Message Delivery Policy, Network Controls and CLI

- Read STATE on clean main at 4a58b2e and completed a fresh full isolated baseline
  gate before changes. The new missing-owner API regression failed first with
  404 rather than explicit 503. No prior deadline, bound or gate was weakened.
- Added beacon network paths [--mode automatic|internet|beacon], backed by the
  running application, plus the Network delivery card. Shared family selection
  in internal/app/delivery is used by both LAN delivery and path reporting;
  invalid/cautious combinations fail closed. Configuration schema and validation,
  existing transport limits, crypto, event retries and delivery ACKs are intact.
- GET/HEAD /_beacon/api/network/paths returns active policy, optional validated
  saved mode, and separate supported/allowed/running/count facts. Missing owners
  fail explicitly. Internet capability/running remain false; selecting Internet
  only blocks LAN and queues messages. No service/socket/setting implies reach
  or confirmed delivery. HEAD is empty; snapshots are no-store.
- Mode changes require loopback operator capability, exact Origin/current CSRF
  and one bounded known-field JSON object. A 204/CLI saved result acknowledges
  persistence, not application. Cautious conflicts reject without changing bytes.
  The form reads a fresh CSRF token because UI publication can rotate it.
- A real browser/CLI race initially timed out: another saved mode superseded a
  pending browser request between polls. Saved/active evidence now retires that
  pending request without inventing application or increasing the test deadline.
- Validated delivery policy applies and Links restarts before Sites reconfiguration.
  A stopped Sites service cannot indefinitely block a message-policy change.
  A real Runtime test stops Sites, applies Internet-only, observes LAN stopped,
  and still gets UI path facts while Events answers. StartupReady remains false
  with Sites stopped; service independence does not redefine overall readiness.
- The lazy Network script/catalog loads only on that view. Both languages/themes,
  320px, axe AA, focus/draft retention, capability scoping, real mode save/reload,
  LAN block/restart, actual encrypted queued message, cautious rejection and actual
  server outage passed against the serve command and built CLI. The old full shell
  browser passed; only its Network outage assertion reflects the new behavior.
  Inspected screenshots remain in the owned beacon-network46-browser artifacts.
- Added 34 paths keys, totaling 1290 per locale; namespace remains outside the
  unchanged original dashboard catalog. Original embedded/complete-initial 100 KB
  bounds passed. Generators copy the lazy module and scoped catalogs into the
  labelled demo. README, API, contribution docs and ADR-045 record scope/evidence.
- Final affected native races passed: command 13.400s, app 5.543s, delivery 1.086s,
  UI 2.303s, dashboard 3.149s, config 1.808s, i18n 3.939s, scripts 2.378s and demo
  1.433s. Full native lint reports zero issues. These are scoped results; the
  existing native whole-suite timing blocker remains open.
- Final complete isolated Linux gate exited 0: lint zero issues; all races
  (command 11.147s, app 3.245s, delivery 1.025s, events 20.686s, links 63.590s,
  server 10.562s, dashboard 1.896s), version injection, three zero-CGO builds,
  optional tray and shipped scan. Validated source tree:
  5d3f8e79cd6eb46cdd0dfc5bad99c77a3991e4ce. Only evidence text changed afterward.
- All handles were terminal before removing the two exit-0/no-OOM containers and
  their internal network. Logs, archives, screenshots and shared cache remain.
  No PR, Actions, push, tag, release, publication, remote configuration or installed
  OS change. All unticked milestone, human/field and release requirements remain.

### 47: Evidence-Based Reach API, CLI and Network Signal

- Read STATE on clean main at 785e21c and completed a fresh isolated full baseline
  gate before changes. The new missing reach-owner regression failed first with
  404 instead of explicit 503. No existing assertion, deadline or limit weakened.
- Added beacon network reach and GET/HEAD /_beacon/api/network/reach. Snapshots
  are no-store, HEAD empty, POST refused, missing owners unavailable. Machine
  state, active observation coverage, target/transport outcomes and observation/
  validity times are separate from selected policy, addresses or service state.
  CLI reads the running owner once and performs no target probe or discovery.
- Pure internal/links/reach inference covers all six handover labels. Internet
  needs an internet-service/abroad-lighthouse answer; narrower metadata produces
  country/provider/LAN labels. Unknown scope cannot establish a confined label.
  Filtered country requires fresh failed QUIC and non-443 TCP attempts for every
  answering domestic TCP-443-only lighthouse; absent attempts are insufficient.
- Latest target/transport outcomes replace earlier answers, tied failures win,
  conflicting tied scopes lose classification, and stale/far-future results are
  excluded. Evidence is copied/sorted and expires within the 60-second window.
  The reducer does no I/O; wider metadata belongs to future authorized owners,
  never IP guesses, unsigned announcements, names or configured addresses.
- Live production capture is LAN only under one Links lifecycle lock. It requires
  a connected, authenticated Beacon answer, not merely a transport. The real TCP
  test proves bare connection -> no evidence, reciprocal introduction -> LAN,
  expired answer -> no reach while retaining the existing peer lifetime, and
  stopped scope -> Unknown. No source running does not become an Off-grid claim.
- The lazy Network card has one word/shape signal, explicit LAN-only coverage,
  evidence details and no general-internet-access claim. It retires cached
  confirmation using server expiry and monotonic elapsed request time including
  request latency, and hides prior evidence on outage. No new initial JS/catalog
  load; original 100 KB asset/complete-first-load bounds pass unchanged.
- Real two-serve/built-CLI browser proof passed actual discovery/confirmed LAN,
  target departure, policy-stopped monitoring, same-origin capability scoping,
  both languages/themes, 320px, axe AA and actual server shutdown. An initial
  fixture selected a hidden matching key elsewhere; the scoped evidence selector
  fixes that test without changing its deadline. Inspected reach47 artifacts
  remain under the owned temporary browser directory. Existing actual Network
  mode/reload/queue/cautious/outage and complete shell browser regressions pass.
- Added 25 matching paths keys, totaling 1315 per locale, outside the initial
  catalog. Updated CLI help, demo scoped catalogs, README/API/contribution docs
  and ADR-046. No dependency, cryptography, dial, retry or resource change.
- Affected native races passed: command 12.496s, links 65.751s, reducer 1.069s,
  app 4.710s, UI 2.409s, dashboard 2.670s, i18n 2.851s, scripts 2.499s and demo
  1.429s. Lint first identified exported-type documentation and equivalent boolean
  style issues; after correction full native lint reports zero issues. The older
  native whole-suite timing blocker remains open.
- Final complete isolated Linux gate exited 0: lint zero issues; all races
  (command 16.730s, app 5.097s, events 34.426s, links 65.671s, reducer 1.032s,
  server 21.812s, dashboard 4.146s), version injection, three zero-CGO builds,
  optional tray and shipped scan. Validated source tree:
  e6eb08269513a39b19d2cdc839c316eee23b4dc1. Only evidence text changed afterward.
- All handles were terminal before the two exit-0/no-OOM containers and their
  internal network were removed. Shared cache/log/archive/browser artifacts stay.
  Wider reach owners/monitor interval/route-loss, signed lists, network commands,
  field/lab and all unticked milestone proofs remain open. No PR, Actions, push,
  tag, release, publication, remote configuration or installed OS setting change.

### 48: Signed Peer Records and Durable Address-Book Component

- Read STATE on clean main at 92cefcd and completed the fresh full isolated
  Linux baseline before changes. New tests first failed because the signed-record
  and book APIs did not exist. All milestone boxes remain unchanged.
- Added internal/links/addressbook as the local component needed by real invite
  integration. SDK-signed Nostr kind-30078 records carry the event public key,
  bound libp2p identity, addresses, opaque network bucket, roles and issuance/
  expiry. Existing SDK key extraction/x-only serialization validates both key
  identities without guessing compressed-key parity or implementing cryptography.
- Verify requires the canonical event ID/signature/domain, exact signed content,
  identity-bound direct/relay addresses, bounded sets, valid times and expiry.
  A new hostile-envelope regression failed on accepted unsigned outer fields;
  checking exactly seven nonduplicate event fields before SDK decoding fixes it.
  Unknown/duplicate content, wrong IDs/keys/domains/times/transports and malformed
  addresses are rejected. Parsing signed DNS addresses performs no resolution.
- Bounds are 16 KiB per wire record, eight 512-byte addresses, four roles,
  64 ASCII bucket characters, 24-hour lifetime and five-minute issuance skew.
  These are validation choices, not a replacement for the handover's six-hour
  republication owner or policy dialer. Signed claims do not establish reach or
  human verification, and no new outbound connection path was added.
- The SQLite book validates its SDK NIP-44 owner proof and stored signatures,
  encrypts signed row payloads and joins operations with Close. Admission and
  replacement are transactional under the 500-identity cap. Existing identities
  can refresh at capacity; later issuance wins and tied issuance uses the smaller
  event ID. Exact replay is unchanged. Expired latest rows retain their slot/
  high-water mark, so older still-unexpired addresses cannot be resurrected.
- Records returns independent, ordered, currently valid signed bytes. Tests
  cover concurrent admission, deterministic arrival-order convergence, refresh
  at capacity, rollback/replay, expiry, close/reopen recovery, wrong identity,
  missing proof, corruption, cancellation and copied result ownership. Known
  addresses/bucket/wire markers are absent from live database/WAL/SHM and after
  close. Public-key indexes, counts and file metadata remain visible locally;
  this is payload encryption, as documented in ADR-047.
- Added seven matching scoped keys, totaling 1322 per locale outside the initial
  UI catalog. A final localization regression caught an English-only storage
  wrapper in Banglish; the corrected prefix preserves the underlying error cause.
  Native focused races passed (addressbook 2.210s, i18n 1.807s); full native lint
  reported zero issues. Native whole-suite timing acceptance remains open.
- The new peer-record parser passed a 60-second native fuzz run: 476878 inputs,
  terminal PASS in 61.079s, including a real signed seed, with no crash. This
  covers one parser; other B9 fuzz/security/soak proofs remain open.
- The initial full source gate passed. After the localized prefix/regression
  change, the final fresh isolated full gate also exited 0: lint zero issues;
  all races (command 12.100s, app 4.023s, events 34.758s, links 64.955s,
  addressbook 2.678s, i18n 2.314s, server 18.807s, dashboard 3.175s); version
  injection; three zero-CGO builds; optional tray; shipped-file scan. Validated
  source tree: 29396357882599599405fb8431262ab4c1565f63. Only STATE/ADR evidence
  text changed afterward. No assertion, timeout, concurrency or bound weakened.
- All handles reached terminal results. Inspected all three owned containers
  stopped with exit 0/no OOM before removing them and their internal network;
  shared cache, logs and archives remain. No unchanged retry obtained green.
- The component is not yet wired into Links startup, People API/UI or CLI.
  Actual QR/SMS invite/accept, safety-number confirmation, republication, peer
  exchange authorization/quotas, seed bundles, provenance scheduling/backoff and
  USB merge remain open. No milestone, feature ID, release metadata, dependency,
  installed OS setting or remote configuration changed. Local main commit only;
  no PR, Actions, push, tag, release or publication.

### 49: Real QR Invites, Private Contacts and Explicit Human Verification

- Read STATE on clean main at 11eeaa4 and completed the fresh full isolated Linux
  baseline before changes. First tests failed on missing invite/contact/safety
  APIs. All milestone boxes remain unchanged; this is the QR vertical flow.
- The supervised Links lifecycle now owns the durable local contact worker
  alongside transport/monitor. Transport-disabled policy keeps the local store
  available. Sixteen local request slots are cancelled/joined before store close;
  no fifth service, listener, dial path or transport/resource-policy change.
- Warm records and accepted contacts are distinct. Atomic Accept stores the
  valid signed record and encrypted local petname; Import cannot create human
  trust. Canonical encrypted metadata binds the public key and comparison time.
  Names permit 80 Unicode code points/320 bytes, with no controls/outer whitespace.
  Rejection leaves no partial record/contact. Corrupt/orphan metadata fails
  closed. Address refresh/reacceptance preserves trust only for the same key.
- The QR text contains the complete SDK-signed peer record, zlib compressed and
  strict unpadded base64url encoded. Text is capped at 2200 characters and
  decompression at 16 KiB plus a sentinel. Trailing data, bad signatures/binding,
  expansion and expiry are rejected. Current listener snapshots expire after
  24 hours and carry no names/roles/bucket claim. Missing listeners is explicit.
- Original-image QR checks exposed inconsistent OpenCV 4.12.0 decoding. Kept the
  full signed payload, compressed it and increased actual PNG resolution to
  640px at medium correction. Pinned development-only ZXing-C++ 3.2.0/Pillow
  decoded original PNGs without resizing and matched UI text before acceptance.
  No runtime dependency or physical-camera compatibility claim was added.
- The full standard-library SHA-256 fingerprint of the two sorted raw event keys
  is displayed as 78 decimal digits in thirteen groups. A separate Python
  cryptography/hashlib vector pins it. The explicit comparison accepts all digits
  with optional ASCII spaces; wrong/different keys fail. Confirmation is local,
  persists once and never propagates another node's verified flag. No cipher,
  signature, curve or key-derivation implementation was written.
- Operator-only contacts/invite GET/HEAD and accept/verify POST routes retain
  loopback, exact-origin, current CSRF, strict JSON/body bounds and no-store.
  Invalid input is 400, capacity 409, unavailable/corrupt storage 503; a regression
  first caught store failure misreported as 400. Public discovery has no private
  names/trust. CLI people invite/accept/verify is real; list combines discovery
  with a required private contact array. Missing/null data cannot become empty.
- Lazy People controls show acceptance, comparison, expiry and reach separately.
  Keyed rows preserve drafts/details/focus through polls/language changes; saved
  contacts open Messages and queue without a route. Literal markup remains text.
  Added 43 scoped keys (1365 each locale), demo/fixture assets and ADR-048.
- The actual two-serve/built-CLI browser passed independent decoding of both PNGs,
  reciprocal unverified acceptance, wrong-number rejection, independent explicit
  verification, private guest refusal, persisted state through policy restart,
  offline queued message with empty path, current CSRF read before POST, drafts/
  focus, both languages/themes, 320px and axe AA. Final screenshots were inspected.
  Existing actual Network stop/restart/cautious/outage and complete shell browser
  regressions passed, including all prior assertions. Missing Go PATH in the
  first shell launch was a harness setup error; corrected before its execution.
- The shell exposed missing lazy-asset fixture mappings and a loader failure
  overwriting public People status. Added the real mappings and a separate
  private-loader status. The queued-message flow exposed cached CSRF after UI
  publication; the common mutation helper now reads current status and sends once.
- The first final full gate caught a separate read/POST CSRF race during render
  publication plus a 75-byte Banglish initial-load overrun. A deterministic view
  regression first failed with 403. The UI invocation now owns an opaque random
  nonce across snapshots; a new invocation rotates it. Wrong-token/origin and
  other-invocation rejection remain tested. People-only CSS is now lazy; both
  original embedded/complete-initial 100 KB bounds pass without changing a limit.
- A native affected run passed components but failed the existing five-second
  delivery restart transition (18.38s test, 37.579s command package), plus an
  outdated CLI language fixture. Corrected that fixture without changing raw data
  assertions; native component races passed (book 4.037s, identity 4.597s, invite
  1.533s, dashboard 3.169s, i18n 3.555s); targeted CLI passed 2.684s. After the
  nonce repair targeted view/budget/origin/mode/contact races passed (UI 1.369s,
  dashboard 1.181s, command 3.406s). Full native lint is zero issues. The failed
  native timing run was not retried unchanged, no timing cause/repair is claimed,
  and BLOCKED-U1-native-package-parallel.md records the evidence. Failure
  diagnostics now include lifecycle facts without changing the deadline/assertion.
- QR parsing passed a 60-second native fuzz run: 444294 inputs, terminal PASS at
  61.114s, including a signed seed and bounded decompression. Other B9 parsers/
  security/soak proofs remain open; the previous peer-record fuzz proof remains.
- The repaired full isolated gate exited 0: lint zero issues; all races (command
  18.616s, app 6.222s, i18n 3.919s, server 27.358s, UI 2.341s, dashboard 4.396s;
  unchanged packages use the normal cache); version injection; all three zero-CGO
  builds; optional tray; shipped scan. Validated source tree:
  d81ca4dcc731f9e55366ea8c51c12ce08932a3ea. Only STATE/ADR evidence changed after
  that gate. No assertion, concurrency, deadline, font or resource bound weakened.
- All handles were terminal. Inspected baseline/first-final/repaired-final exits
  0/1/0, all stopped with no OOM, before removing the three owned containers and
  their internal network. Shared cache/log/archive/browser/decoder artifacts stay.
  No milestone, feature ID, release metadata, Go dependency, installed OS setting,
  remote configuration, PR, Actions, push, tag, release or publication changed.
- SMS/spoken invites, record republication/provenance/backoff, authenticated peer
  exchange/quotas, seed bundles, USB merge, phone guests and wider paths remain
  open. The whole CLI and B4/I6/B5/B9 acceptance are not established by this flow.

### 50: Signed Introductions in One GSM7 SMS

- Read STATE on clean local main at a511a7e and completed a fresh full isolated
  Linux baseline before implementation. B4's SMS software criterion is the
  next independent invite increment; no milestone box or feature ID changed.
- SMS carries a losslessly compact form of the existing signed Nostr record,
  including its full 64-byte SDK signature and compressed-key parity. Restore
  the same event/ID/signature locally, with existing identity, semantic and
  clock verification. No lookup, new cryptography, key/storage migration,
  dependency, service, listener or outbound path was introduced.
- The producer selects one current direct IPv4/IPv6 TCP/QUIC endpoint before
  signing, empty roles/bucket and exactly 24 hours. Packing already signed
  unsupported fields refuses them rather than dropping data. Frames are
  109/121 bytes and retain an unsigned 32-bit issue time. QR keeps its existing
  complete listener set and remains the default.
- BS1 text uses 100 single-septet GSM7 symbols, strict prefix/framing and CRC32C
  over digit indexes; the greatest possible frame fits 160 septets. A changed
  digit is a one-byte checksum error. CRC never replaces SDK authentication;
  valid-CRC corrupted signatures fail. Decode bounds bytes/runes and frame
  lengths, rejects noncanonical encoding and enforces the exact expiry boundary.
  ETSI default-alphabet source and full wire choices are in ADR-049.
- Real operator-only API GET/HEAD format dispatch, CLI --format qr|sms and lazy
  People SMS controls use the existing contact lifecycle and accept/verify
  endpoints. No-store, loopback/operator, Origin/CSRF, encrypted petnames and
  independent full safety-number comparison retain their meanings. Seven new
  scoped keys bring both catalogs to 1372; generated demo assets are current.
- Targeted native race tests passed across invite/addressbook/Links/dashboard
  and the two-app command boundary (command 2.283s). Full native component races
  passed: invite 3.080s, addressbook 5.195s, Links 67.029s, dashboard 2.390s.
  Native lint reported zero issues. No unqualified native retry was used to
  erase the existing package-parallel/lifecycle blocker.
- A 60-second two-worker SMS fuzz run passed 365510 inputs, terminal 61.239s,
  with a valid signed seed and canonical/signature assertions. Tests cover all
  four endpoint combinations, exact event restoration, both key parities,
  unsupported signed fields, every tested GSM single-character replacement,
  insertion/deletion/adjacent swap, expiry and valid-CRC signature corruption.
- The actual two-serve/built-CLI SMS browser passed UI/CLI generation, QR/SMS
  switching, independent GSM7/count checks, corrupt-code refusal, reciprocal
  acceptance with both transports stopped, separate UI/CLI human confirmation,
  private guest refusal, no outside requests/operator leakage, literal names,
  320px and axe AA in both languages/themes. Screenshots were inspected.
  Original-image QR, real Network and complete shell browser regressions passed.
- Final whole isolated Linux gate passed at staged source tree
  d808a7d30b18ed47919ccb0c9de09acc446d6e58: lint zero issues; all race packages
  (command 18.279s, app 5.381s, Events 22.500s, Links 64.125s, addressbook
  2.746s, server 12.540s, UI 1.744s, dashboard 1.949s); version injection;
  Windows/Linux/macOS zero-CGO builds; optional tray; shipped scan. Normal cache
  use for unchanged packages is retained. Only STATE/ADR evidence changed after
  that snapshot; no assertion, timeout, concurrency or bound was weakened.
- All current validation handles reached terminal results. Inspected baseline
  and final owned containers stopped at exit 0/no OOM, then removed both and
  their internal network. Shared cache, logs, archives and browser tools remain.
  No unchanged retry was used to obtain green.
- This is software encoding/exchange proof, not a carrier transmission or
  physical-phone claim. Spoken formats, republication, record provenance and
  backoff, peer exchange, signed seed bundles, WAN/field and release work remain
  open. No PR, Actions, push, tag, release, publication or remote/installed-OS
  change; this iteration is one local main commit after terminal checks.

### 51: Signed Record Routing, Dial Provenance and Durable Backoff

- Read STATE on clean local main at 961e727; a fresh whole isolated Linux
  baseline passed before implementation. New boundary/persistence/router tests
  first failed on missing APIs; no milestone box or shipped feature ID changed.
- Links now consumes current owned address-book records, authenticates an
  existing signed peer/address binding and reconnects within the current LAN
  policy. A real contact acceptance can wake an already queued encrypted message
  without mDNS/broadcast rediscovery. No human verification is inferred.
- Actual TCP/QUIC I/O requires a bounded exact-peer/exact-address source lease:
  signed record, existing explicit introduction or filtered LAN discovery. A
  signed source also requires an opaque, committed receipt for the exact event.
  Receipts are single-use across value copies, and each record address is
  consumed once per lease. Backend contexts carry full source/event/key evidence.
  Cancellation, revocation, expiry, wrong scope, untagged work and receipt/address
  replay are refused. Current delivery policy is rechecked at the boundary,
  including while an older scope is being stopped after a setting change.
- The prior per-peer TCP/QUIC backend cleanup reservation and eight actual LAN
  attempts/second limit retain their meaning. Original connection/stream/request/
  peer/address limits now share fixed policy values with the live snapshot.
  Direct transport/reach fixtures state their explicit action using real peer
  IDs; their original resource, timing, cancellation and evidence assertions stay.
  Message streams use no-dial contexts and retain upstream failure causes, so a
  missing connection cannot silently redial an untagged peerstore address.
- An additive dial_state table uses existing SDK NIP-44 self-encryption with
  canonical peer/event/last/next/step bindings. Reserve commits before network
  I/O. Failed peer groups progress through 30 s, 2 min, 10 min, 1 h, each with
  bounded 20 percent jitter. Address refresh/reacceptance and database reopen
  cannot erase the schedule; stale completions cannot reset a newer attempt.
  Success resets progression without advancing the already reserved due time.
  Startup refuses corrupt, oversized, cross-bound and orphan retry rows.
- The 10000-tick race proof first passed at 263.472s but exposed unchanged-book
  signature/SQL work on every tick. A new idle-rescan test failed at 100 reads
  instead of one. The owned worker now sleeps until a persisted due time, a
  bounded book-change hint or a one-minute freshness scan, and fairly paces
  follow-up peer groups at one second. The same 10000 ticks, provenance checks,
  ten database reopens, backoff boundaries and expiry assertions remain.
- Native real-host tests pass TCP and QUIC with discovery disabled. The encrypted
  Events/contact/transport proof queues with no route, accepts a signed contact,
  wakes delivery and checks recipient persistence before Delivered, ciphertext
  on the transport and unchanged unverified human trust. Hostile/oversized/source
  overflow, unrecorded/off-link/DNS candidates, signature/expiry, consumed receipts
  and changed delivery settings cannot obtain unowned I/O.
- Network API/CLI and lazy details expose coherent current-scope availability/
  peer count, enforced LAN limits and aggregate source/refusal counts without
  private contact data. Missing/stopped counters are unavailable. Eight scoped
  keys bring both catalogs to 1380; demo assets are current. ADR-050 records the
  decisions and public non-secret jitter's specific gosec G404 justification.
- Native component races passed Links 84.374s, addressbook 6.655s and dashboard
  3.228s. The catalog contract caught literal percent text as different printf
  verbs; copy now spells percent without weakening that test. Fresh full i18n
  passed 5.152s. Final targeted source/receipt/10000-tick/encrypted/policy races
  passed Links 14.900s, command 2.557s and i18n 1.108s; addressbook passed 2.512s.
  Final native lint reported zero issues. The unrelated native whole-suite
  timing blocker remains open; no unchanged failing native run was retried.
- Actual serve/built-CLI/race-test-binary Network, SMS, original-image QR and
  complete shell browser regressions passed. Rebuilt Network proof passed again
  after adding the current-policy guard, retaining all prior assertions plus
  real API limits, source-counter UI, stopped availability, both languages/themes,
  320px and axe AA. Screenshots were inspected. The final generic unavailable
  wording also covers missing data without assuming a stopped transport.
- Final whole isolated Linux gate passed at staged source tree
  ba1335f13d21d61b111dfdcffb72223b4efd368c: format; lint zero issues; all race
  packages (command 22.407s, app 5.624s, Events 48.203s, i18n 2.237s, Links
  93.065s, addressbook 6.813s, server 24.558s, dashboard 5.393s); version
  injection; Windows/Linux/macOS zero-CGO targets; optional tray; shipped scan.
  Normal cache use for unchanged packages is retained. Only STATE/ADR evidence
  changed afterward; no assertion, timeout, concurrency or bound was weakened.
- All current validation handles reached terminal results. Inspected both owned
  baseline/final containers stopped at exit 0/no OOM, then removed them and their
  internal network. Shared cache, logs, archives and browser artifacts remain.
  No unchanged retry obtained green.
- No WAN/DNS/relay path, new cryptography/dependency, service or installed-OS
  change. WAN provenance/destination budgets/backoff, scheduled publication,
  authenticated peer exchange, signed seeds, lighthouses and field/release work
  remain open. This does not establish full B4/I6/I7 or native whole-suite
  acceptance. Local main commit only; no PR, Actions, push, tag or publication.

### 52: Durable Self Publication and Authenticated Peer Exchange

- Read STATE on clean local main at 78b65fc and passed a fresh whole isolated
  Linux baseline. First publication/quota/codec/live tests failed on missing
  methods/protocol owners. No milestone, feature ID or release claim changed.
- The existing Links scope now owns publication and record-exchange workers,
  a one-buffer SDK listener-address subscription and a bounded coalescing hint.
  Listener events plus a five-second fallback capture current addresses; the
  signed self record renews at six hours. No fifth service, listener, outbound
  dial path, dependency, role opt-in or installed-OS action was added.
- An additive encrypted local_record singleton stores canonical publication time
  and the complete SDK-signed self event. It occupies no remote/contact slot.
  Actual publication time controls renewal; persisted issue high-water prevents
  same-second listener changes and reopen from losing record ordering. Existing
  five-minute skew/24-hour life stay intact. Startup rejects corrupt/cross-owner
  data, missing listeners cannot serve stale data, and scope stop clears live
  availability. Existing crypto/key/storage formats remain SDK-backed.
- Protocol /beacon/peer-records/1.0.0 uses one length-prefixed JSON request/reply,
  at most 64 KiB per complete frame and eight events per response. Parse bounds
  bytes/counts/cursors and refuses invalid UTF-8, unknown/missing/duplicate keys,
  bad types/trailing data. Stream memory is reserved before body allocation;
  original request/resource caps and ten-second deadlines are unchanged.
- A secure transport alone gets no record data: fresh exact-key/peer Beacon
  handshake evidence is required before body read, quota state, lookup or output.
  The offered self record and first response record must match the authenticated
  endpoint. All response subjects/signatures/expiry verify before any import;
  a bad last signature buys no partial import. Client streams are no-dial and
  both directions recheck current policy. Quota/private data do not create reach,
  message-delivery or human-comparison facts.
- Warm imports use the encrypted canonical book and wake the existing policy
  router. Query at most one bounded ordered page before decryption; preserve
  cursor positions through expired/filtered entries and frame truncation. Only
  signed public events travel: no names, verification flags, retry state or
  encrypted singleton envelope. Existing comparison/high-water/backoff survives.
- Shared policy defaults per 60 seconds: four combined requests per peer and
  sixteen overall; each direction gets 128 KiB/32 records per peer and
  512 KiB/128 records globally. Application-frame bytes and records are charged
  before allocation/output/import. The bounded ledger belongs to Service, so
  reconnect/scope restart cannot reset a window; rollback/negative charges and
  authenticated identity churn cannot replenish it. No unauthenticated ledger
  allocation. These are LAN frame limits, not complete WAN/I7 acceptance.
- Network API/CLI and lazy details now show current publication issue/expiry,
  handled/import/refusal counts and quota values without private record data.
  Nine scoped keys bring both catalogs to 1389; generated demo assets and ADR-051
  are current. Missing/stopped facts remain unavailable, and publication is not
  a reach or recipient-persistence claim.
- Native real-host TCP/QUIC tests passed three-node third-party learning,
  persistence and actual routing while the sender's private verified contact
  remains absent from the receiver's contact list. Other live tests prove
  transport-only/exhausted peers receive no record bytes, bad last-signature
  replies import nothing, real listener additions republish and shutdown joins.
  Store/quota tests cover six hours, same-second/reopen ordering, missing
  addresses, encrypted corruption, pagination, both directions and identity churn.
- Native targeted races passed Links 5.611s/addressbook 2.541s. Full affected
  component races passed Links 95.811s, addressbook 14.886s, dashboard 2.821s and
  i18n 2.876s; policy has no duplicate implementation-mirroring tests. Final
  native lint reported zero issues. The new object parser passed 68355 inputs
  over 60 seconds/two workers, terminal PASS at 61.183s. No native full-suite
  retry was used to erase the existing timing blocker.
- Actual race-built serve/CLI Network, SMS and original-PNG QR browser proofs
  passed. Full shell first caught adjacent 22px disclosure targets under its
  unchanged WCAG 2.2 check. Lazy Network summaries now have 44px targets/padding;
  regenerated assets restore shell acceptance without spending initial Home
  budget or relaxing axe. Rebuilt Network passed publication/quota UI/API facts,
  both languages/themes, 320px, policy stop/restart/cautious/outage and prior
  assertions. Screenshots were inspected. All completed native/browser/fuzz
  handles reached terminal results.
- Final whole isolated Linux gate passed at staged source tree
  350cecc0b8e798e73b298ad10a89a334aaff0c75: format; lint zero issues; all race
  packages (command 19.769s, app 5.997s, Events 40.493s, i18n 2.842s, Links
  84.798s, addressbook 7.135s, server 16.769s, dashboard 3.871s); version
  injection; Windows/Linux/macOS zero-CGO targets; optional tray; shipped scan.
  Normal unchanged-package cache use is retained. Only STATE/ADR evidence changed
  after this snapshot; no assertion, timeout, concurrency or bound was weakened.
- All validation handles reached terminal results. Inspected baseline/final
  containers stopped at exit 0/no OOM, then removed both and their internal
  network. Shared cache, logs, archives and browser artifacts remain. No unchanged
  retry obtained green.
- Signed seeds, spoken invites, WAN exchange/provenance/destination budgets,
  lighthouses, NAT/field and release work remain open. B4/I6/I7 and native whole
  acceptance are not complete. Local main commit only; no PR, Actions, push,
  product tag, release, publication or remote configuration change.

### 53: Signed Seed Approvals and Owned LAN Bootstrap

- Began at d152492 with a fresh whole isolated Linux baseline, terminal exit 0.
  Failing tests first required seed-only TCP/QUIC bootstrap and cancellation of
  a waiting attempt when its list is disabled. This iteration implements the
  format/store/routing foundation; operator API/CLI/UI import remains next.
- A lighthouse bundle contains a canonical manifest and one to eight complete
  SDK Nostr proofs under beacon/seed-bundle/v1. Every proof binds every entry,
  address, role, name and time. Pure review reports each full signer key and
  verified flag, independently of expiry/future validity. Import requires all
  signatures and the exact review digest; a bad last signer buys no partial
  import. Strict bounded UTF-8 JSON refuses duplicates, unknown/case-alias fields,
  trailing data, noncanonical sets and excessive nesting before verification.
- Curator introductions remain separate from subject-signed warm records and
  human trust. Approval creates no contact, petname, comparison flag, live role,
  reach or delivery claim. No initial curator/host is hardcoded or trusted.
  Existing SDK signing/co-signing and NIP-44 self-encryption add no dependency,
  cipher, identity or service. Six scoped keys bring both catalogs to 1395.
- Encrypted seed_lists rows retain complete bundle, enabled flag and approval
  time. Registry identity includes manifest ID and signer set; another signer
  cannot overwrite a name. Older issuance and changed equal-time content are
  refused. Disabled/expired lists preserve high-water and full signer evidence
  across reopen. Export contains signed public bytes only. Local ContactsService
  wrappers remain available while transport is stopped, with bounded operations
  and a dedicated coalesced seed-routing wakeup channel.
- Bounds: 32 KiB signed bundle, 32 entries/list, eight signatures, eight retained
  lists including disabled/expired, thirty-day lifetime, existing five-minute
  future tolerance and JSON depth sixteen. The retry ledger has 756 lifetime
  identities (500 warm + 8 x 32 seeds), refuses new targets at capacity and keeps
  existing schedules. An authenticated optional seed_origin tombstone permits
  removed targets to reopen without granting current introduction authority.
- Owned routing filters current enabled approvals through the unchanged LAN
  policy and fairly schedules one group per tick. Subject records and seed
  targets share durable per-key backoff; refresh, disable, remove/readd, restart
  and source switching cannot reset it. Opaque single-use receipts bind exact
  bundle/entry/lifetime and actual TCP/QUIC backend provenance approved-seed.
  String tags, copied receipts and edited route fields cannot widen authority.
- Updating/disabling an approval or closing its book cancels its epoch. Waiting
  transport exits before spending credits/backend I/O; bundle expiry also bounds
  backend contexts. Independent authentic records/connections are separate
  authority. Public/DNS/circuit claims still cannot enable those paths. Existing
  connection/stream/request/discovery caps, eight-attempt LAN rate and backend
  cleanup ownership remain unchanged; no full I6/I7 claim is made.
- A failing renewal test caught removed seed targets stranding retry history;
  authenticated bounded tombstones repair reopen without erasing backoff. A
  later signed extreme-timestamp test caught Go Time subtraction wrapping an
  int64 far-future issuance into the past. Integer comparison repairs it while
  retaining signature evidence and the exact fractional five-minute boundary.
  The first whole final gate passed, but the subsequent timestamp fix required
  another complete gate on changed source; no unchanged retry obtained green.
- Native race checks passed Links 79.102s, addressbook 41.955s and i18n 10.982s;
  the timestamp/signature regression group passed 3.039s. Tests cover exact
  approval, mixed proofs, corruption, high-water, expiry, list/history capacity,
  shared retries, removed/readded targets, exact backend source, receipt reuse,
  cancellation before I/O, live-import wakeup and real seed-only TCP/QUIC Beacon
  authentication with discovery disabled and no automatic human trust.
  Corrected-source parser fuzzing passed 71,848 inputs over sixty seconds/four
  workers (terminal PASS 62.000s). Native lint's two style findings were corrected;
  the fresh whole Linux lint passed with zero issues.
- Final whole isolated Linux gate passed at staged source tree
  cf2d566a3f285c55733e328afcbe5ece51e6572c: format; lint zero issues; all race
  packages (command 19.645s, i18n 3.762s, Links 97.614s, addressbook 13.338s,
  discovery 1.240s, server 27.658s, dashboard 4.911s); version injection;
  Windows/Linux/macOS zero-CGO targets; optional tray; shipped scan. Normal
  unchanged-package cache use remains. Only STATE/ADR evidence changed afterward;
  no gate assertion, timeout, scheduling option or network limit was weakened.
- All native/fuzz/gate handles reached terminal results. Inspected baseline,
  first-final and corrected-final containers stopped at exit 0/no OOM, then
  removed those exact containers and their owned internal network. Shared cache,
  logs, archives and unrelated containers remain. The Windows whole-suite timing
  blocker is still open; scoped Linux acceptance does not close it.
- ADR-052 records format/trust/lifetime/storage/authority/bounds. Next: concrete
  private operator review/import/enable/export/sign controls through real API,
  CLI and lazy UI with complete signer evidence, explicit reviewed approval,
  CSRF/privacy/browser/accessibility proof and original initial-load budgets.
  Spoken invites, distributed initial lists, WAN/B5 and later milestones remain
  unfinished. No full criterion or landing feature is ticked. Local main commit
  only: no PR, Actions, push, tag, release, publication or remote config change.

### 54: Private Seed Review, Import, Signing and Operator Controls

- Began at 1b13de0 with a fresh whole isolated Linux baseline, terminal exit 0.
  Failing real-application tests first required guest denial on seed reads and
  actual network seeds commands; the first browser test failed on the missing
  import control. Implemented the concrete API/CLI/lazy Network flow over the
  existing Links store and SDK identity, with no new service or dependency.
- All seed methods, including GET/HEAD and unknown subpaths, require the OS-local
  operator capability and loopback boundary. Responses are no-store. POST keeps
  exact Origin/current invocation CSRF and the unchanged 40 KiB request bound.
  Outer duplicate/unknown/case-alias fields and ambiguous enable values are
  refused; nested signed JSON keeps ADR-052's strict 32 KiB parser. Review is
  pure and preserves every signer's full key/verified flag separately from time.
- Import requires explicit confirmed true and the exact reviewed digest; partial
  proof validity, stale approval and editing a reviewed draft cannot grant trust.
  API/CLI/browser preserve signed JSON as a raw value instead of normalizing away
  duplicates or rounding its numbers. Extreme unsupported display dates keep
  signer evidence visible, while import remains refused. Only canonical current
  fully signed bytes can reach the encrypted approval store.
- CLI commands now list/review/import/enable/disable/export/sign/cosign, using
  validated persisted loopback state with no proxy/redirect and one fresh nonce
  read per mutation. Options retain the existing area parser. Compact JSON files
  are bounded to 32 KiB plus one terminal export newline; local input must be a
  regular file. SDK signing strictly parses unsigned manifests, never exports a
  key and never imports its result; co-signing cannot bless a bad existing proof.
- The local owner works while transport is disabled. Real API tests prove two
  installation signatures, mixed-proof review, exact consent, missing CSRF and
  guest GET/HEAD/POST refusal, envelope/size refusal, private export, absent
  automatic contact trust and disabled approval surviving an actual policy/service
  restart. Fixtures synchronize on real store readiness after reload under the
  original deadline, without retrying a mutation.
- Network loads a separate seed script/CSS/catalog after navigation. It shows
  full signer/date/computer/address/claimed-service evidence, a separate trust
  checkbox, saved list enable/disable and signed export. Keyed cards, one owned
  visible-screen timer and notification coalescing preserve drafts, focus and
  disclosures without duplicate polling. Names/claims use textContent. Guest
  controls expose no metadata. Service claims do not prove a running lighthouse,
  person verification, reach or delivery. Neutral controls preserve the existing
  single amber Network action; wrapping and 44px targets retain accessibility.
- Both catalogs now have 1442 matching keys. The original 324-key initial core,
  bundled fonts and strict sub-100,000-byte budget tests remain unchanged and
  pass. Network adds the actual approved-seed source counter and computer wording.
  Embedded/static fixture/demo assets are current; the demo refuses live private
  operations. No landing feature/status ID or milestone was promoted.
- Native scoped races passed command 3.266s, addressbook 3.823s, i18n 1.135s and
  dashboard 1.149s; the final real restart/approval test passed 2.538s. Scoped
  native lint reports zero issues after three style corrections. Existing SDK
  format/future/backoff bounds and all transport limits remain unchanged.
- Final actual two-app race-built seed browser proof passed SDK co-signatures,
  file/paste review, exact consent, stale/duplicate/mixed-proof/future refusal,
  disable/export, private API/CLI state, stopped transport, keyed focus/drafts,
  both languages/themes, 320px and axe including WCAG 2.2 AA. Product CSP rejected
  initial inline axe injection; test initialization fixes the harness without
  relaxing CSP. Final existing Network and complete shell/domain/registration
  regressions passed. Fresh English Night and Banglish Day screenshots were
  inspected; keyboard focus and full keys wrap without overflow.
- Final whole isolated Linux gate passed at staged source tree
  2357a67a0636107a7daf5b015fd0e1677495948e: format; lint zero issues; every race
  package (command 18.981s, app 4.588s, Events 31.895s, i18n 2.381s, Links
  84.434s, addressbook 8.446s, discovery 1.194s, server 17.260s, dashboard 2.540s);
  version injection; Windows/Linux/macOS zero-CGO targets; optional tray; shipped
  scan. Normal unchanged-package cache use remains. Only STATE/ADR evidence
  changed afterward; no assertion, deadline, scheduling option or bound weakened.
- All native/build/browser/gate handles reached terminal results. Inspected the
  exact baseline/final containers stopped at exit 0/no OOM, then removed them and
  their owned internal network. Shared cache, logs, archives, binaries and browser
  artifacts remain. No unchanged whole-suite retry obtained green. The Windows
  native whole-suite timing blocker remains open.
- ADR-053, API docs, README and CONTRIBUTING record the concrete contract. Actual
  curators/lighthouse deployment and field checks remain section 13 work. S7's
  internet-list/production delivery contract, wider links/budgets, session-owned
  lighthouse/mapping controls, spoken formats and later milestones remain open;
  signed lighthouse approvals do not complete those features. Local main commit
  only: no PR, Actions, push, tag, release, publication or remote config change.

### 55: Owned Multipath Dispatch and Private Message Evidence

- Began at b57410c with a fresh whole isolated Linux baseline, terminal exit 0.
  Events had one callback and hardcoded every successful send as Beacon. Failing
  tests first required concurrent offers, first/all evidence, acceptance without
  a fabricated arrival, policy filtering, restart interruption and invalid-source
  zero-I/O refusal. Implemented the dispatcher and wired the real application
  through it, retaining only its implemented Beacon lane.
- Up to four stable logical kinds distinguish Beacon/Internet and their mailbox
  variants. Validate the entire source set, unique kinds, callbacks and policy
  before I/O. Automatic offers every allowed lane together; cautious admits only
  Beacon mailboxes. Transport callbacks independently retain current policy,
  source and budget admission. A logical kind does not install a backend. Current
  Internet supported/running facts remain false, and no endpoint was added.
- Preserve the original serial message worker and shared two-second attempt
  deadline. It owns/joins at most four lane callbacks and supplies independent
  ciphertext copies of the same SDK-prepared event. Persist every selected claim
  before releasing callbacks; hold no SQLite transaction over network waits.
  First recipient-persistence confirmation becomes visible while slower offers
  continue. Later outcomes remain recorded. Callback panics become failed lane
  results; parent cancellation joins work and cannot fabricate an ACK.
- Acknowledged means recipient validation/commit. Accepted alone stays Queued
  and proves neither device arrival nor named mailbox retention. Unavailable/
  acceptance rounds do not exhaust the failure budget; only all-hard-failure
  rounds use the existing sixteen-round limit and existing retry schedule.
  Runtime's direct adapter preserves its previous policy/busy/unavailable checks.
  The legacy callback remains an ACK-only Beacon adapter; ambiguous dual
  configuration is refused. No crypto, key, service, listener or dependency added.
- Private SDK-self-encrypted records now retain first logical path, all lane
  latest outcomes, cumulative counts and the most recent sixteen attempts/lane.
  Strict decryption checks kinds/order, consecutive offer ordinals, timestamps,
  counts and first-confirmation consistency. Old records remain valid. Reopen
  marks interrupted pending offers without inventing completion/arrival or
  erasing reserved due times. One hundred offers retain all counts and only
  sixteen recent entries. Worst-case body/history/counters fit the original
  encrypted-record bound; all body/payload/queue/store limits remain unchanged.
- Private message API/CLI JSON includes the same evidence, with Unix-millisecond
  attempt times and the unchanged Unix-second message creation time. It is not
  exposed through public people/network snapshots. Counts describe callback
  offers, not physical socket calls. Logical endpoint fan-out and its four-live-
  Internet-connection cap remain future transport responsibilities, not a bypass.
- Lazy message details show first confirmation, each lane, totals and recent
  attempts with words/shapes and human family names. Keyed rows preserve focus,
  disclosures and compose drafts through polling, new messages and language
  changes. Display-range checks prevent extreme timestamps crashing rendering.
  Both catalogs have 1459 matching keys; the new delivery namespace leaves the
  original 324-key core, fonts and strict first-load budgets unchanged. Generated
  fixture/demo assets are current. No landing/status ID or milestone promoted.
- Native dispatcher races passed 5.902s, including 100-offer history bounds,
  independent stored ciphertext, maximal encrypted-record size, two controlled
  SDK-backed lanes, first arrival, one recipient event, all policy modes and
  interrupted restart. Full affected native races passed Events 37.158s, command
  20.080s, dashboard 3.633s and i18n 3.897s. The real two-application SDK/LAN/API
  delivery/offline-recovery test retains its assertions and passed 5.961s with
  added acknowledgement evidence. Native lint reports zero issues after three
  style corrections; no native whole-suite retry erased the timing blocker.
- The first browser test failed at the absent details control. Current rebuilt
  real delivery proof passed private API/CLI/UI acknowledgement evidence, one
  recipient event, lazy catalog, keyed focus/disclosures/drafts, both languages/
  themes, 320px and axe including WCAG 2.2 AA. Existing original-PNG QR/contact
  and Network regressions passed. Full shell first caught dropped legacy path
  text (LAN/TCP); restoring raw unknown descriptors preserves that unchanged
  assertion. Final shell and rebuilt delivery passed. Screenshots were inspected.
- Final whole isolated Linux gate passed at staged source tree
  7b1ea7670831ad4b0ec89cd479bb05f22fe270e6: format; zero lint issues; every race
  package (command 17.475s, app 4.495s, Events 26.248s, i18n 2.213s, Links
  79.834s, server 11.249s, dashboard 2.285s); version injection; Windows/Linux/
  macOS zero-CGO targets; optional tray; shipped scan. Normal unchanged-package
  cache use remains. Only STATE/ADR evidence changed afterward; no assertion,
  timeout, package scheduling or bound was weakened.
- All native/build/browser/gate handles reached terminal results. Inspected exact
  baseline/final containers stopped at exit 0/no OOM, then removed them and their
  owned internal network. Shared cache, logs, archives, binaries and screenshots
  remain. No unchanged whole-suite retry obtained green. Windows native whole-
  suite acceptance remains open.
- ADR-054/API/README/CONTRIBUTING record the contract. Controlled Internet lanes
  in core tests prove dispatcher semantics, not real Internet transport. S7
  signed Internet lists/default infrastructure, a real client with authenticated
  device receipts, named mailbox quota/14-day retention, production reconciliation,
  WAN budgets and later milestones remain unfinished. Local main commit only;
  no PR, Actions, push, tag, release, publication or remote config change.

### 56: Authenticated Recipient Receipt Boundary and Private Evidence

- Fresh complete isolated baseline at 6a8b1d1 passed before edits. New receipt
  regressions failed first on the missing protocol boundary and durable fields.
- ReceiveVia authenticates the SDK message and prepares a recipient-signed,
  SDK-encrypted receipt, returning it only after the original message commits.
  Duplicates regenerate lost replies without duplicate conversation events.
  A failed transaction returns no receipt. Existing direct RPC acknowledgement
  and unknown-provenance imports retain their prior behavior.
- Reserved versioned control tags bind canonical version/message-ID/arrival
  content. Require the original outgoing message, its actual recipient as the
  verified seal author, this sender as recipient, exact tags, lowercase ID and
  one of four lanes. Refuse ambiguous/unknown data. Controls create neither chat
  rows nor receipt-of-receipt loops. The production receipt-return client remains
  unfinished; no outbox, transport, key, crypto primitive or dependency is added.
- Store optional local confirmed_at and at most four sorted first receipt
  references in the existing self-encrypted record. Replay preserves first
  arrival. Keep callback counters/history separate, including receipt-only
  arrivals with no fabricated offers. A short invocation-owned evidence lock
  merges durable confirmations into late callback saves without holding a
  transaction over network I/O. Late acceptance cannot revert Delivered.
- Private message API/CLI mapping and lazy bilingual details show recipient
  confirmation separately. The initial core catalog/Home assets remain unchanged.
  Both catalogs now have 1460 matching keys. Existing payload/store/history/
  request/transport/time limits and the native timing blocker remain intact.
- Expanded affected native races passed: Events 51.060s, command 26.791s,
  dashboard 4.943s, i18n 5.501s. Coverage includes concurrent receipt/late callback,
  restart, replay bounds, malformed/unrelated controls, failed commit and original
  maximum encrypted-record size. The real two-app private API regression retains
  LAN/offline recovery and preserves its earlier LAN confirmation when a later
  signed test receipt arrives. Native full lint has zero issues; race test and
  actual CLI binaries were built for browser verification.
- Full shell and rebuilt actual-app delivery browsers passed. The new shell
  test first caught a selector pointing at an older hidden row; corrected its
  scope without changing assertions/deadlines. Screenshot review caught saved
  Night overriding emulated system Day, so the receipt/functional matrix now
  selects and asserts the actual product theme and computed color scheme.
  Strengthened shell passed receipt-only and acceptance-plus-receipt rendering,
  English/Banglish, Day/Night, 320px, open details and WCAG 2.2 AA. Current Night
  English and Day Banglish screenshots were inspected. All prior shell assertions
  remain, including raw legacy path text. Controlled fixtures do not prove a
  production Internet/mailbox backend.
- Complete isolated Linux gate exited 0 at staged source tree
  935012b0420fe736f05be40fb2c638baea545011: format, zero lint issues, all races
  (command 28.840s, app 7.342s, Events 51.657s, i18n 3.454s, Links 89.884s,
  Sites/server 26.512s, dashboard 4.275s), version injection, Windows/Linux/macOS
  zero-CGO targets, optional tray and shipped scan. Only STATE/ADR evidence text
  changed afterward. No unchanged whole-suite retry, scheduling change, deadline
  increase or weakened assertion obtained green; normal test cache use remains.
- Every native/build/browser/gate handle reached a terminal result. Inspected
  exact owned baseline/final containers at stopped exit 0/no OOM, then removed
  both containers and their owned internal network. Shared cache/log/archive/
  binary/screenshot artifacts remain. Native full-suite timing acceptance stays
  open; this isolated green gate does not close that separate blocker.
- ADR-055/API/README/CONTRIBUTING record the internal receipt contract and its
  limits. S7, signed Internet endpoint lists/client, admitted receipt returns,
  durable named mailbox quota/expiry, reconciliation, WAN budgets and later
  milestones remain open. Local main commit only; no PR, Actions, push, tag,
  release, publication or remote configuration change.

### 57: Durable Receipt Outbox and Owned Return Dispatch

- Previous turn was progress: 516edcf added the authenticated receipt boundary.
  A fresh complete isolated baseline at that commit passed before edits. New
  outbox regressions failed first on absent queue/completion APIs.
- ReceiveVia now atomically commits its incoming message, gift-wrap index and
  canonical SDK receipt return. Receipt admission/storage failure rolls all
  three back. Replays reuse the same signed packet, retain one conversation
  event, and increment the lane's generation without allocating duplicate slots.
- Added a versioned SDK self-encrypted outbox row per original, capped at 10,000
  rows/four lanes each and 256 pending returns. Snapshots expose at most 200
  private copies through an internal Go API, with no new HTTP route. Outer
  signatures, owner/message bindings, encrypted pending/due indices, orphan rows
  and total bounds are checked on open. An absent owner proof cannot bless an
  existing message, envelope or receipt store. Packet/record/page limits remain
  4 KiB/64 KiB/128 MiB; original user-message and transport limits are unchanged.
- The existing serial Events loop considers one user message then one due
  return, using the same current-policy path filtering and independent transport
  admission. Both dispatchers share payload copying, panic containment and joined
  cancellation under the original two-second offer deadline. Reserve receipt
  retries before I/O and retain the existing four-second logical schedule. No
  transaction/connection is held over network I/O; no fifth service/dial/listener/
  endpoint/key/primitive/dependency is added.
- Completion leases bind original/lane/generation/exact Run. Stale generations,
  changed public lane fields and prior invocations cannot erase newer pending
  returns. Only successful sender-consumption acknowledgement retires work;
  forwarding acceptance, errors, unavailable paths and cancellation remain
  durable. Completed packets remain bounded replay records. Returning controls
  through another family does not rewrite the original arrival evidence or add
  chat events, acknowledgement loops or invented user-message offers.
- Core outbox races passed 8.081s and the changed real two-app integration passed
  6.309s. The test discards Bob's immediate receipt bytes: its owned worker must
  return through the actual secure Links adapter and retire only after Alice
  consumes it. All original LAN/offline/deduplication/API assertions remain.
  Controlled forward input is not a production Internet transport.
- Final affected native races passed: Events 36.889s and command 24.188s; native
  full lint has zero issues. A new fixture initially JSON-encoded an already raw
  WrappedEvents packet; corrected that fixture to use the actual bytes. Lint
  caught an unused test setup; removed it. No assertion/deadline/scheduling/bound
  was weakened. The actual CLI and race fixture binaries built successfully.
- Rebuilt real-delivery browser passed private API/CLI/UI evidence, one recipient
  event, focus/disclosures/drafts, lazy catalog, both languages/themes, 320px and
  axe AA. No frontend string/asset changed; catalogs retain 1460 matching keys.
- Complete isolated Linux gate exited 0 at source tree
  f850b3c54c71718bf4b95f91bb2f5219b25ff4d8: format, zero lint issues, all races
  (command 20.193s, Events 37.446s, i18n 3.454s, Links 87.701s, Sites/server
  16.011s, dashboard 2.875s; normal unchanged-package cache use), version
  injection, all three zero-CGO targets, optional tray and shipped scan. Only
  STATE/ADR-056 evidence text changed afterward; no unchanged whole-suite retry,
  scheduling change, timeout increase or weakened assertion obtained green.
- Every native/build/browser/gate handle reached a terminal result. Both exact
  owned baseline/final containers were inspected stopped at exit 0/no OOM, then
  removed with their owned internal network. Shared cache/log/archive/binary/
  screenshot artifacts remain. The native whole-suite timing blocker stays open.
- ADR-056 supersedes ADR-055's caller-only return ownership. Ordinary public
  publication acceptance is not qualified completion: a future Internet client
  still needs a consumption/replay protocol, signed editable endpoint lists, S7,
  retention and admission/budget proof. Bounded pending returns may backpressure
  while no qualified completion path exists. No Internet/mailbox capability,
  reach, retention, read state or milestone is promoted. Native whole-suite
  timing acceptance and the hold on PRs/Actions/pushes/tags/releases/publication
  remain open.

### 58: Signed WSS Introductions and Revocable Source Approval

- Previous turn was progress in 81c10ca. Fresh complete isolated baseline at
  that commit passed before edits. New tests failed first on absent version-two
  endpoint fields and source APIs. Extended the existing registry instead of
  introducing another approval store or cryptographic construction.
- Manifest version 2 adds signed canonical internet_endpoints and supports
  entries=[] for endpoint-only lists. Combined computers/endpoints retain the
  original 32-introduction limit, 32 KiB bundle, eight signers/lists and 30-day
  lifetime. A legacy explicit-structure signature still verifies, and version-one
  canonical content omits the new field. Complete SDK proofs, exact digest
  consent, issuance high-water and encrypted owner-bound approvals are retained.
- Canonical WSS validation performs no resolver/network I/O; it bounds ASCII
  URL bytes and refuses credentials/query/fragment forms, unsafe/ambiguous
  authorities/paths, invalid ports/labels and duplicate canonical aliases. The
  focused delimiter regression failed on empty # before explicit checks fixed
  that case and unbracketed IPv6. Lint's character-check style issue was repaired.
  URL fuzzing passed 71,585 executions in ten seconds with two bounded fuzz
  workers; whole-gate default scheduling and all original assertions are intact.
- InternetSeedRoutes exposes only current enabled fully verified introductions.
  Source authorization rechecks exact sealed URL/wire/proofs/list/digest/expiry
  and live approval epoch. Mutable URL fields, stale/disabled/expired/re-enabled
  scopes cannot widen authority. Contexts expire/revoke on list changes/book
  close/caller cancellation. Contacts exposes the same source-only contract;
  policy, DNS/address, retry/destination/traffic and connection admission remain
  mandatory future transport work. No endpoint becomes a libp2p target or contact.
- The existing private API/CLI sign/co-sign/review/import/disable/export carries
  both versions through the actual Contacts owner. The lazy bilingual Connection
  lists card displays inert endpoint text before approval and in saved details,
  including zero-computer lists, combined counts and all signer evidence.
  Screenshot review caught computer-only consent; it now explicitly includes
  message addresses. No new route, trust grant or supported/running Internet
  claim is introduced. Two new scoped keys give 1462 matching catalog keys;
  initial core/Home/font budgets and source/connection limits remain unchanged.
- Affected native races passed first across book 11.818s, Links 108.219s,
  command 38.255s, dashboard 2.694s and i18n 2.706s. Final book/command/dashboard/
  i18n races after URL hardening passed 11.374s/21.093s/3.392s/3.574s. Native full
  lint reports zero issues, including the new fuzz target. Actual CLI/race test
  fixture binaries were rebuilt after the consent correction.
- Real SDK/API/CLI/browser checks passed mixed lists and endpoint-only review,
  complete co-signatures, exact/stale/invalid consent, raw ambiguous JSON refusal,
  approve/disable/export, private guest refusal, stopped transport, focus/drafts,
  both languages/themes at 320px and WCAG 2.2 AA. Final rebuilt consent assertion
  passed; an initial invocation used the wrong fixture environment variable and
  failed before spawning an app, then the correct documented variable was used.
  All observed browser requests remained local. Existing full shell passed
  without weakened legacy assertions. Current Night English and Day Banglish
  screenshots were inspected; regenerated lazy demo assets are current.
- Complete isolated Linux gate exited 0 at source tree
  57890b8119d0c6280ea19533afacaf8bbdec2d6d: format, zero lint issues, all races
  (command 16.809s, app 3.933s, Events 30.354s, i18n 2.128s, Links 79.878s,
  book 6.625s, Sites/server 12.701s, dashboard 2.132s), version injection,
  Windows/Linux/macOS zero-CGO targets, optional tray and shipped scan. Normal
  unchanged-package cache use remains; only STATE/ADR-057 evidence changed after
  the validated snapshot. No unchanged whole-suite retry, package scheduling or
  resource-limit change, timeout increase or weakened assertion obtained green.
- All native/fuzz/build/browser/gate handles reached terminal results. Inspected
  exact baseline/final owned containers stopped at exit 0/no OOM, then removed
  both with their owned internal network. Shared cache/log/archive/binary/browser
  artifacts remain. The native whole-suite timing blocker stays open.
- ADR-057 records compatibility, URL/source authority and remaining work. The
  built-in endpoint list stays empty. S7 qualified infrastructure/default-list
  approval, owned bounded WSS client, resolver/TLS and durable WAN budget/retry
  admission, four-connection lifecycle/SDK limits, qualified receipt completion/
  replay and mailbox retention remain open. No Internet/backend/reach/milestone
  is promoted; native whole-suite timing acceptance and publication hold remain.

### 59: Durable WAN Admission and Shared Connection Accounting

- Previous turn was progress in 0711145. A fresh complete isolated baseline
  passed before edits. New ledger/resource regressions failed first on absent
  implementations; no source-only introduction was treated as a dial permit.
- Added local reservation, actual-IP admission and one-use consumption stages
  to the owner-verified Contacts book. Recheck exact signed full URL/digest/epoch/
  current approval/expiry and retry identity after waits. Plans have a ten-second
  start window; old-book, stale, revoked, re-enabled, wrong-IP or reused permits
  cannot authorize work. No resolver/socket operation is performed by these APIs.
- Persist 30s/2m/10m/1h ±20% retries before resolution/connection work, preserving
  due time through restart and success. Retry identity is canonical host/port,
  with the full signed URL retained in each attempt. A path-renewal regression
  first reset progression to about 30s; origin indexing repairs that bypass.
  Success only resets the same current attempt, never brings due forward, and
  stale success cannot reset a newer attempt. Keep 256 lifetime retry origins.
- One SDK self-encrypted rolling ledger caps admitted distinct normalized IPs
  at 20/hour steady, 60/hour after an owned reach change, 200/day. Repeated reach
  changes do not erase history. Tests run 10,000 hostile ticks and prove hourly,
  burst, daily and expiry boundaries. Mapped aliases share an identity. The
  address-edge test first admitted broadcast; canonical unicast checks now also
  reject scoped mapped, unspecified, multicast, broadcast and link-local inputs.
- Clock high-water clamps up to one second of queued observation reordering
  without refilling windows and refuses larger backward movement. Usage counts
  are conservative admissions, not actual/successful physical dials. Private
  URLs/IPs/times/counters stay encrypted; only a public origin fingerprint indexes
  retries. Authenticate bounds, ownership/canonical data and ledger consistency
  on open. Corrupt/missing ledger/owner state is refused. Existing book page and
  64 KiB cipher ceilings remain; retries have an 8 KiB ceiling, both tested at
  maximal metadata sizes. Retry tombstones and budgets survive source renewal.
- Central shared connection accounting holds 32 total scopes with at most four
  Internet scopes inside that total. Runtime/standalone constructors do no I/O.
  Actual libp2p connection scopes now reserve/release the same runtime budget,
  retained across Run restarts and until backend scope retirement. Four borrowed
  Internet scopes plus 28 actual LAN scopes refuse a 33rd; double retirement is
  idempotent. Original per-peer/stream/FD/memory caps, source gates, eight LAN
  attempts/second and TCP/QUIC cleanup ownership remain unchanged.
- Focused resource/retirement tests passed 1.503s; actual two-app LAN/message/
  receipt/offline API integration passed 7.010s with an added assertion that
  real LAN connections charge runtime accounting. Broader native races passed:
  policy 1.135s, book 12.592s, Links 89.572s, command 20.428s and i18n 3.968s.
  Final book after origin/address hardening passed 11.267s; policy was cached.
  New maximal retry/cipher checks passed 1.530s. Native full lint has zero issues
  after adding required exported API comments, without suppressions.
- Rebuilt final CLI/race fixture and actual delivery browser passed private
  API/CLI/UI acknowledgement evidence, recipient deduplication, focus/disclosure/
  draft retention, lazy catalog, both languages/themes, 320px and axe AA. Only two
  scoped diagnostics/demo catalog entries were added (1464 matching keys); no
  frontend flow, Home/core/font asset, dependency, key or service is added.
- Full isolated Linux gate exited 0 at source tree
  32aadab28d2aed4e97fd308da20c12b87b59ffbf: format, zero lint issues, all races
  (command 27.920s, app 4.836s, Events 53.885s, i18n 3.648s, Links 83.245s,
  book 9.123s, policy 1.028s, Sites/server 21.527s, dashboard 4.193s), version
  injection, all three zero-CGO targets, optional tray and shipped scan. Normal
  unchanged-package cache use remains. Only STATE/ADR-058 evidence changed after
  the validated snapshot; no unchanged suite retry, package scheduling/limit
  change, timeout increase or weakened assertion obtained green.
- All native/build/browser/gate/cleanup handles reached terminal results. Both
  exact owned baseline/final containers were inspected stopped at exit 0/no OOM,
  then removed with their owned internal network. Shared cache/log/archive/
  binary/browser artifacts remain. Native whole-suite timing acceptance stays
  open; the isolated green gate does not close that separate blocker.
- ADR-058 records the admission/transport distinction. Actual hostname/IP binding,
  resolver/TLS/WSS I/O, shared-budget consumption by that client, DNS/socket retry
  ownership, SDK frame/keepalive/battery/lifecycle bounds, live usage publication,
  qualified receipt completion/replay, mailbox retention, S7/default approval and
  full I6/I7/B2 acceptance remain open. Internet supported/running remains false.
  Native whole-suite timing acceptance and the publication/Actions/push/tag/
  release hold remain; local main commits only, no PR.

### 60: Guarded DNS/TLS Sockets and Independent Source Lifetimes

- The fresh complete isolated baseline passed at ec7df33 before edits. Added
  failing transport/admission regressions first. Internet supported/running
  remains false: this is an internal transport boundary, not the Nostr owner.
- The route-bound HTTP client permits one exact signed WSS upgrade, retaining
  meaningful path slashes, with durable origin retry committed before DNS.
  Refuse changed URLs, credentials/cookies, proxies, ordinary HTTP and redirects.
  Recheck source/attempt, current policy and shared capacity at actual numeric
  sockets. Pin one classified answer IP; private/rebound/local-interface endpoints
  cannot gain access merely by appearing in a signed list or DNS reply.
- Every DNS UDP/TCP socket uses the same source/retry/connection/payload guard.
  Bound configured Linux resolvers to three numeric /etc/resolv.conf entries,
  64 KiB config, eight sockets per attempt, one-second socket deadlines, eight
  addresses, 512-byte UDP and 8 KiB TCP replies. Bind response ID and exact
  absolute question/type/class/opcode; bound aliases and refuse loops. No search
  suffix, implicit DNS destination, alias-name query or route-probe bypass exists.
- An initial source gate passed at b5ee30442643a5040234b185d2d5c28454f8810a.
  Subsequent Go source review found net.Resolver's RFC 6724 address sorter opens
  unaccounted UDP route-probe sockets (without sending packets). Replaced that
  IP lookup with the already-pinned x/net DNS codec and explicit owned sockets;
  new parser/config regressions failed first. No new dependency/version/crypto.
- TLS uses standard verified TLS 1.3, ordinary HTTP/1.1 ALPN and bounded handshake
  ownership. Linux uses the offline file-backed system pool. Default Windows/
  macOS verification and configured-DNS consumers deliberately fail closed until
  their offline native implementations are proven: native chain verification
  may fetch outside the policy dialer. Explicit test roots/private fixtures are
  unexported, with no product config/environment escape or OS trust changes.
- Contacts separates the short database operation from the long connection
  context, with both tied to the same Run. Releasing a store slot does not cancel
  a socket; Run stop revokes leases before waiting for other operations. Source
  disable/expiry/replacement/close still revokes them. Joined requests/dials/DNS
  cleanup fixes the auxiliary-slot race caught by the first real DNS tests.
- The runtime-supplied connection pool caps actual owned scopes at 32 total/four
  Internet. A supplied shared payload pool admits 59,000 bytes per conservative
  61-second window in bounded chunks, including DNS and encrypted TLS records.
  Pending reads cannot expire before completion; unused-byte refunds are once-only.
  This does not establish idle wire bandwidth/TCP overhead or full I7 acceptance.
- Real local DNS, UDP truncation/TCP fallback, TLS/WSS echo, source/policy changes
  during lookup, close during pending DNS, fifth actual socket refusal, certificate
  rejection, redirects and payload exhaustion pass. Native races passed the
  transport (final resolver 4.558s), policy, book, Links (92.833s), commands and
  i18n. Two ten-second/two-worker fuzz runs passed: 30,409 reply inputs and 22,650
  resolver-config inputs. Scoped lint reports zero issues. Both catalogs retain
  1465 matching keys; only one scoped diagnostic/demo catalog changed. Home/core,
  fonts, initial assets and frontend behavior did not change.
- The replacement snapshot 3621e89df42995e47930c30f2b1a9a3ccd5f9b54 stopped at
  format on one policy-field alignment. Applied gofmt only and checked all owned
  Go files before the new whole run. No test, resource limit, deadline, scheduling
  or acceptance assertion was weakened; no unchanged suite retry obtained green.
- Final complete isolated Linux gate exited 0 at source tree
  35904004ad81f1c30893992e439f277774f1c80d: format, zero lint issues, default race
  packages (command 22.344s, app 3.668s, i18n 2.489s, Links 83.766s, book 7.930s,
  Internet transport 3.457s, policy 1.019s, server 15.911s, dashboard 3.579s;
  unchanged Events cached), version injection, Windows/Linux/macOS zero-CGO
  builds, tray and shipped scan. Only STATE/ADR-059 evidence changed afterward.
- All live native/fuzz/gate/cleanup handles reached terminal results. Inspected
  four exact owned fixtures: baseline/first/final exit 0; format-stop fixture
  exit 1 as recorded, all without OOM. Removed those stopped containers and their
  internal network; retained cache/log/archive artifacts under beacon-io60-*.
- ADR-059 records these bounds and platform gaps. Nostr runtime wiring, bounded
  SDK readers/keepalive/battery/lifecycle, qualified receipt completion/replay,
  retention/default approval, actual usage presentation and full B2/I6/I7 remain
  open. Native whole-suite timing acceptance remains open. Local main only;
  no PR, Actions, push, product tag, release, publication or remote config change.

### 61: Offline Windows Certificate Verification and Configured DNS

- Fresh complete isolated baseline passed at 8cd117a before edits. Added failing
  native verifier/TLS factory/adapter-consumer tests first. The guarded transport
  can now use Windows primitives; no Events/Nostr backend or Internet capability
  is enabled, and the default macOS path remains fail-closed.
- Windows replaces the network-capable default certificate verifier with a
  mandatory cache-only native callback. Require exact Go SAN/IP hostname checks,
  server-auth EKU, zero native chain trust errors and zero SSL policy errors;
  no ignore flag is set. Disable chain URL retrieval, AIA and automatic root
  updates, with cache-only revocation retrieval. Offline missing information is
  refused; no fresh online revocation proof or download exception is claimed.
- Import presented certificates only into temporary memory stores. Bound peer
  and selected chains to 16 certificates/64 KiB; copy bounded native DER and
  recheck chain signatures with Go x509, retaining curve/algorithm checks.
  Native stores/contexts/chains retire on every return path. No OS trust or
  registry write, root installation or cryptographic construction is introduced.
- ADR-060 explains the local G402 exception: InsecureSkipVerify disables only
  Go's network-capable default verifier while the non-optional callback performs
  full verification. No product option can remove it or ignore its result.
  Audited G103/G115 annotations cover fixed OS ABI pointers and bounded copies;
  no global lint suppression, TLS version downgrade or fingerprint change.
- Windows GetAdaptersAddresses reads local configured numeric DNS servers from
  up/gateway adapters, preserving OS order and IPv6 link-local scope. Bound its
  buffer to 64 KiB, calls to three and adapter/DNS lists to 128 nodes, selecting
  at most three deduplicated servers. Ignore deprecated site-local placeholders,
  invalid/multicast/unspecified addresses; empty/no-data configuration has no
  implicit fallback. No OS DNS query or hidden address-sort socket is used.
- All actual DNS and endpoint sockets retain the same signed-source, durable
  retry/destination, exact IP, live-policy and shared connection/payload guards.
  Signed numeric endpoint IPs need no DNS configuration. Linux's file-backed
  resolver and offline verifier are preserved; constructors still perform no I/O.
- Native Windows tests use unique roots/exclusive in-memory engines. Valid
  chains pass; wrong names, expired/future time, wrong usage, unknown roots,
  missing issuers, modified signatures and unknown critical extensions fail.
  Real local AIA/OCSP/CRL URLs received zero requests. Native-verified WSS echoes
  through an actual charged socket, while the production callback rejects an
  untrusted wire chain before HTTP and releases capacity. Native enumeration
  returned two configured servers without lookup; synthetic adapter tests cover
  absence/down/no-gateway/duplicates/mapped/invalid/placeholder/scoped/bounded data.
- Native races passed Internet transport 6.313s (Windows-specific checks 1.744s),
  policy, book 12.244s and command 27.835s; native scoped lint reports zero issues.
  No frontend, catalog, status, module version, default endpoint or SDK changed.
  Browser behavior and all original product assertions/deadlines remain intact.
- Final complete isolated Linux gate passed at source tree
  efd725562e3927f9dbd83aa476828d3f33959623: format, zero lint issues, default race
  packages (command 19.528s, app 4.906s, i18n 3.291s, Links 94.501s, book 14.637s,
  transport 5.226s, policy 1.047s, server 23.200s, dashboard 4.418s; unchanged
  Events cached), version injection, Windows/Linux/macOS zero-CGO builds, tray
  and shipped scan. Only STATE/ADR-060 evidence changed after that snapshot.
- All handles reached terminal results. Both exact owned baseline/final fixtures
  were inspected stopped at exit 0/no OOM and removed with their internal network;
  cache/log/archive artifacts remain under beacon-win61-*. No unchanged suite
  retry, scheduling/limit/deadline change or weakened assertion obtained green.
- Native whole-suite timing acceptance remains open. macOS native proof, actual
  Nostr wiring/success hook, bounded SDK lifecycle, qualified receipt completion/
  replay, retention/default approval and full B2/I6/I7 remain open. Local main
  only; no PR, Actions, push, product tag, release, publication or remote change.

### 62: Events-Owned Bounded WSS Protocol Client

- Fresh complete isolated baseline passed at 528afa5 before edits. New client/
  keepalive regressions failed on missing APIs. NewInternetClient performs no I/O;
  one Run owns one exact signed WSS source and joins its reader/publications.
  The application runtime still installs no Internet backend or capability.
- Reuse the pinned SDK's envelope/event codecs, canonical IDs, signatures,
  NIP-42 helper and installation signer; encryption and maintained SDK sources
  are unchanged. Events owns bounded protocol loops rather than the SDK Relay's
  default 33 MB reads, 64-entry queues, per-event workers and 19-second ping.
  Existing real SDK Relay/S2 tests remain unchanged and enabled.
- The concrete policy-enforcing transport supplies the long source context and
  actual HTTP client. Preserve signed URL/path slashes and never learn endpoints.
  Only a fully validated WebSocket upgrade calls the current-attempt success
  hook; no early/partial HTTP upgrade can reset retry. Due time stays durable.
- One reader, eight queued packets, 64 KiB UTF-8 JSON text frames, existing 32 KiB
  payload bound, one user publication and two pending replies bound work. Check
  subscription, kind 1059, exact recipient, canonical ID and SDK signature before
  queueing. Malformed/binary/oversized input, queue overflow and repeated/oversized
  auth fail closed. One SDK-signed exact-URL NIP-42 challenge is allowed; missing
  auth after an initial auth-required close times out. Operations have owned
  two-second contexts. Stop/revocation closes real sockets and joins publishers.
- Each keepalive gets fresh 25-30 second non-secret jitter and the supplied
  idle/battery predicate may suppress it. Timers retire with Run; no actual OS
  idle/battery monitor or runtime scheduling is claimed. A live timer test observed
  one ping in the allowed window and none for idle/battery without shortening it.
- A matching positive publication OK returns Accepted only, never Acknowledged.
  Wrong IDs, negative replies, cancellation and disconnect cannot claim device
  delivery or retire returns. The 200-result initial query and EOSE do not prove
  complete history, retention, reconciliation or a qualified mailbox.
- Two real encrypted Events stores use their real retry/receive workers through
  guarded TLS/WSS: ciphertext message delivery and a recipient-signed receipt
  confirm Internet arrival. Duplicate live packets produce one chat row. The
  receiver's canonical return remains pending after public OK, preserving the
  unfinished completion/replay contract. The bounded in-memory protocol fixture
  is not public-relay retention evidence. No public service was contacted.
- Other composition tests cover real committed receive/outbox, exact auth URL/
  identity, wrong/negative OK, blocked policy, source disable, single-flight/overlap
  admission, pending-publication cleanup, input bounds and missing/repeated auth.
  Fixture trust/private-address exports exist only in the test package variant,
  with no product configuration escape. Native races passed Events 44.575s,
  guarded transport 44.685s, policy 1.056s, book 14.374s and command 21.010s.
  Native scoped lint reports zero issues; G404 is locally justified for public
  scheduling jitter only. No frontend, catalog, status or default list changed.
- Promoted the already-pinned coder/websocket v1.8.13 to direct use (Go 1.19,
  ISC); module/version graph comparison is identical and go.sum/maintained SDK
  sources are unchanged. There are 19 direct graph entries including main. Root
  Go floor remains 1.26.0. ADR-061 records the protocol/ownership decision.
- Final complete isolated Linux gate passed at source tree
  2a018ae82ae2b6da2b1419c9b21895684dab7cfd: format, zero lint issues, default race
  packages (command 23.450s, Events 73.685s, i18n 4.317s, Links 99.759s, book
  19.393s, transport 47.161s, policy 1.053s, server 23.222s, dashboard 3.830s;
  unchanged app cached), version injection, Windows/Linux/macOS zero-CGO builds,
  tray and shipped scan. Only STATE/ADR-061 evidence changed after that snapshot.
- All native/gate/cleanup handles reached terminal results. Both exact owned
  baseline/final fixtures were inspected stopped at exit 0/no OOM and removed
  with their internal network. Cache/log/source/module-graph artifacts remain
  under beacon-wss62-*. No unchanged suite retry, scheduling/resource/deadline
  change or weakened product assertion obtained green.
- Four-source runtime scheduling, policy/OS battery ownership, full historical
  replay/pagination, qualified return completion, S7 retention/default approval,
  macOS native proof and full B2/I6/I7 remain open. Native whole-suite timing
  acceptance remains open. Local main only; no PR, Actions, push, product tag,
  release, publication or remote configuration change.

### 63: Authenticated Receipt Consumption and Durable Terminal Replies

- Fresh complete isolated baseline passed at 12a5cb2 before edits. Missing-API
  regressions failed first. Forwarded receipt consumption now commits Delivered
  evidence and a canonical terminal reply in the same SQLite transaction; full
  reply admission rolls back new evidence instead of losing promised work.
- The existing SDK/identity produces a private terminal control binding the
  original message, exact receipt gift-wrap ID and original arrival lane. Its
  reserved receipt namespace makes legacy clients reject it rather than show
  JSON as chat. Wrong authors, targets, IDs, lanes, tags and versions fail closed.
  Direct consumed-by-sender RPC and version-one receipt wire remain compatible.
- Only the original sender's authenticated terminal proof marks the exact return
  consumed. This survives duplicate originals and late callbacks without rearming
  automatic work. Repeated terminal controls are idempotent and generate no reply.
  Public relay acceptance still cannot retire an ordinary receipt return.
- A separate encrypted terminal queue/cache retains canonical packets across
  restart and duplicate receipts. It shares existing admitted paths and bounded
  worker cancellation/join, with 10,000 rows, four lanes, 4 KiB packets, 64 KiB
  ciphertext and 256 pending offers. Original limits and the 128 MiB database
  ceiling are unchanged. Queue roles prevent cross-queue completion leases.
- Terminal acceptance can clear only its own active queue, retaining cached bytes
  for observed receipt replay. Already-pending duplicates preserve their due time;
  completed-cache replay uses the same packet. Historical reconciliation remains
  necessary when relays deduplicate publication or lose live notifications; the
  existing initial 200-event query does not establish that liveness contract.
- Real encrypted-store/SDK regressions cover exact proof, no control/chat loop,
  non-resurrection, restart/canonical replay, private snapshots/metadata, worker
  recovery without original replay, capacity rollback, authenticated indices and
  owner refusal. Legacy-store upgrade preserves existing delivery evidence and
  creates no spurious terminal work. The two-store guarded TLS/WSS test now waits
  for signed proof to retire the return within its unchanged deadline.
- Native scoped race checks passed Events 59.477s, transport 48.269s and command
  26.483s; scoped lint reported zero issues. Final complete isolated Linux gate
  passed at source tree b30ec346a4e57fbbf9890fce2f563a0815f21531: format, zero
  lint issues, default race packages (command 25.274s, Events 66.901s, i18n 4.145s,
  Links 91.072s, transport 46.181s, server 21.519s, dashboard 4.266s; unchanged
  packages cached), version injection, Windows/Linux/macOS zero-CGO builds, tray
  and shipped scan. Only STATE/ADR-062 evidence changed after that source snapshot.
- Whole-gate and cleanup handles reached terminal exit 0. Both exact owned
  fixtures were inspected stopped at exit 0/no OOM and removed with their internal
  network; cache/log/source artifacts remain under beacon-return63-*. No unchanged
  suite retry, scheduling/resource/deadline change or weakened assertion obtained
  green. ADR-062 records the decision; modules, SDK sources, UI and catalogs stay
  unchanged. There are still 19 direct module-graph entries including main.
- Runtime four-source ownership, historical reconciliation/deduplicating-relay
  loss proof, OS idle/battery integration, S7 retention/default approval, macOS
  native proof and full B2/I6/I7 remain open. App Internet supported/running stays
  false; native whole-suite timing acceptance remains open. Local main only;
  no PR, Actions, push, product tag, release, publication or remote configuration.

### 64: Verified Stream Traffic Waiting and Bounded Message Bodies

- Fresh complete isolated baseline passed at a763260 before edits. Historical
  reconciliation investigation found that immediate byte-exhaustion disconnects
  prevent retained history from draining across allowance windows. Missing-API
  and disconnect regressions failed first; the required socket prerequisite is
  implemented without claiming history enumeration or enabling Internet runtime.
- ReserveOrWait attempts the same shared reservation and exposes one shared
  completion/refund signal plus the earliest conservative completed-byte expiry.
  Waiting grants no bytes and creates no budget-owned worker, timer, payload or
  per-waiter queue. Pending I/O never expires; completion/refund/high-water and
  once-only charging semantics stay unchanged. Ordinary Reserve still fails fast.
- Only the existing verified-WebSocket handshake-success hook enables waiting on
  that existing socket. DNS/TLS/HTTP-upgrade exhaustion still closes immediately;
  an HTTP 101 alone cannot enable pacing. Keep 59,000 payload bytes/61 seconds,
  2,048-byte chunks, 32-total/four-Internet socket accounting and all old limits.
- Each existing socket call owns its deadline/cancellation wait and at most one
  timer. Read/write deadline changes wake the correct waiter; combined updates
  are serialized with native deadline installation. Cleared deadlines allow reuse.
  Waiting retains its actual backend slot; source cancellation closes the backend
  and releases it once. No redial, endpoint, extra service or admission bypass.
- The first full candidate fcf1c529cf785ab97db7908bdcec2a3dc09906ad failed the
  existing oversized-frame assertion because pacing hid its size error past the
  unchanged deadline. Fixed the reader using the pinned library's Reader API:
  idle header waiting keeps source lifetime, while a started message body uses
  the existing two-second operation bound. Its timer is stopped or joined; the
  64 KiB ceiling/framing/control handling remain owned by the library. Added valid
  oversized JSON and unfinished-frame cases without weakening the old assertion.
- Native races prove no read before byte admission, live-slot retention, refund
  wake-up, independent/changed/cleared deadlines, pending-accounting preservation,
  cancellation/backend cleanup and unchanged pre-upgrade immediate close. A real
  stream spends the full original allowance and resumes only after its actual
  conservative window (61.470s). Guarded TLS/WSS revocation joins a publication
  waiting on the same budget without sending it (latest focused checks 1.922s).
  Native hostile-input checks passed in 11.353s; scoped lint reported zero issues.
- Corrected final complete isolated Linux gate passed at source tree
  e6a4e7c45a645fcf79de0fae512d976c10342be5: format, zero lint issues, default
  race packages (command 16.006s, Events 34.782s, i18n 2.463s, Links 80.553s,
  transport 105.231s, server 10.378s, dashboard 1.920s; unchanged packages cached),
  version injection, Windows/Linux/macOS zero-CGO builds, tray and shipped scan.
  Only STATE/ADR-063 evidence changed after that snapshot. No unchanged suite
  retry, gate scheduling/resource change or weaker product assertion obtained green.
- Whole-gate/cleanup handles reached terminal results. Baseline and corrected
  final exited 0, the first candidate exited 1, all without OOM; all three exact
  owned fixtures and their internal network were removed. Cache/log/source artifacts
  remain under beacon-history64-*. ADR-063 records this prerequisite and the
  failure/repair. Modules, SDK sources, catalogs and UI remain unchanged; still
  19 direct module-graph entries including main. Local main only; no PR, Actions,
  push, product tag, release, publication or remote configuration change.
- Exact durable history reconciliation, saturated-second handling, incoming
  history backpressure, periodic recovery and deduplicating-relay loss/restart
  proof remain required. A body can still time out under allowance pressure;
  history request pacing/progress must respect that bound. Runtime four-source
  ownership, OS idle/battery integration, S7 approval/retention, macOS native proof,
  wire measurement, full B2/I6/I7 and native whole-suite timing acceptance stay
  open. Application Internet supported/running remains false.

### 65: Exact Retained Sets and Durable Per-Source Recovery

- Fresh complete isolated baseline passed at 930831b before edits. Missing
  checkpoint/SDK-round APIs failed first. Events now uses the already pinned
  SDK's NIP-77 envelopes, Negentropy and vector storage on the same guarded WSS
  connection. No timestamp-only cursor or saturated-second skip is introduced.
- An optional same-identity History owner selects the existing Events store,
  recipient-bound live subscription with limit zero and one owned recovery
  worker. Initial EOSE starts reconciliation; allowed keepalive ticks coalesce
  later recovery. Idle/battery suppression and actual OS ownership stay explicit.
  Legacy initial-query mode remains compatible and cannot claim Reconciled.
- One owner reconciles up to 10,000 distinct missing IDs in at most 256 SDK
  rounds, with 4 KiB binary/8 KiB hex messages. Drain the SDK's bounded channel
  concurrently, contain parser panics and abort/join on cancellation. History and
  live consumers share the original eight-item allowance; payload/frame/callback/
  publication/pending-OK/socket/traffic limits remain unchanged.
- Fetch each missing exact ID with kind/recipient binding and limit one, fresh
  subscription identity and explicit close. Verify canonical outer signature,
  complete private unwrap/original bindings and committed receive before its
  EOSE can complete a fetch. Unsupported/refused, malformed/oversized, missing,
  stale or stalled responses cannot create a completed snapshot or chat control.
- Self-encrypted source/seen records bind exact URL, random grouping nonce,
  packet ID, original message and timestamp. The source and checkpoint are
  written in the SAME message/receipt/terminal transaction. Capacity failure
  rolls back business state and reply work. Keep 256 lifetime source records,
  10,000 TOTAL source/packet checkpoints and the original 128 MiB database cap.
  URLs/message associations are encrypted; plaintext indices reveal only outer
  IDs and opaque grouping. Open validates owner/counts/ciphertext/index/source/
  original-message relations, including refusal of source-only owner adoption.
- Progress belongs to each exact source: a receipt consumed through one relay
  cannot suppress canonical terminal replay through another. Duplicate controls
  preserve first evidence, and consumed terminals checkpoint idempotently.
  Each bounded SDK batch commits before requesting another round, so disconnect,
  cancellation or queue/traffic pressure leaves durable progress for the next Run.
- Native tests proved source separation, private snapshots, restart, capacity
  rollback, owner/corruption refusal, SDK channel draining and 201 equal-timestamp
  IDs. A real guarded WSS fixture's missing packet is deliberately the largest
  lexical ID outside its first 200 results: only that packet is fetched and a
  second sync fetches none. Negative/overlap/revocation checks passed in 2.886s;
  focused inventory/history runs passed in 3.714s/26.363s, interrupted/full-control
  recovery in 3.805s. Scoped lint reports zero issues. Envelope fuzzing passed
  18,149 cases in ten seconds/two workers; maintained SDK sources are unchanged.
- Two real Events stores and their actual workers recover original, receipt and
  signed terminal with EVERY live notification dropped and publication deduped.
  Public OK still cannot claim delivery. Another fixture commits one item,
  disconnects on the next, restarts Events and downloads only the remainder.
  Fixture admission state is independently approved; existing durable WAN retry
  restart proof remains separate. These are local protocol/ownership proofs,
  not public-relay retention or full pressure/fairness qualification.
- Final complete isolated Linux gate passed at source tree
  0d7367b11d28ddbc30b48d78141759e5522fe244: format, zero lint issues, default
  race packages (command 35.139s, Events 83.463s, i18n 4.694s, Links 100.978s,
  transport 168.722s, server 34.451s, dashboard 4.108s; unchanged packages cached),
  version injection, Windows/Linux/macOS zero-CGO builds, tray and shipped scan.
  Only STATE/ADR-064 evidence changed after that snapshot. Gate/native/fuzz and
  cleanup handles reached terminal results. Both exact owned fixtures exited 0
  without OOM and were removed with their internal network; cache/log/source
  artifacts remain under beacon-reconcile65-*. No unchanged suite retry or weaker
  assertion/deadline/scheduling/resource cap obtained green.
- ADR-064 records the contract. Modules, SDK sources, catalogs and UI are unchanged;
  still 19 direct module-graph entries including main. Queue/traffic-pressure
  fairness and sustained backlog qualification, runtime four-source/retry ownership,
  OS idle/battery integration, S7 retention/default approval, macOS native proof,
  wire measurement and full B2/I6/I7 remain open. Internet supported/running and
  all milestone completion flags remain false. Native whole-suite timing acceptance
  remains open. Local main only; no PR, Actions, push, product tag, release,
  publication or remote configuration change.

### 66: Recovery Through Full Receipt Queues and Bounded Startup Verification

- Fresh complete isolated baseline passed at c44c370 before edits. New missing-
  discovery APIs failed first. A real full-queue WSS regression then reproduced
  Busy ending the stream before recovery; a populated-store restart exceeded
  its unchanged five-second readiness assertion. Both required product fixes.
- Verified packets postponed by explicit business admission now retain encrypted
  metadata-only discovery AFTER the business transaction rolls back. Invalid
  controls, unknown originals, rejected signatures and pre-verification Busy do
  not enter that path. Discovery adds no chat, delivery evidence, reply promise
  or retained packet body; total records/source/database limits stay unchanged.
- Optional discovery/retry/class fields preserve old consumed records. Discovery
  is unconsumed; retry work for a previously consumed packet keeps that fact.
  Public inventory remains consumed-only; private SDK catalog recovery includes
  authenticated discoveries. Reject incompatible flags/classes and orphan controls;
  only unconsumed normal messages may lack a committed message row.
- Recovery drains/closes a postponed exact fetch, continues unknown catalog work,
  then retries terminal, receipt, message classes in stable ID order. Current
  admission skips full classes without re-downloading blocked bodies and refreshes
  after success. Reconciled stays false until pending work is admitted. A typed
  Busy-compatible result keeps History streams alive; legacy callbacks/ReceiveVia
  keep their prior behavior. Coalesced live wakes and a deferral generation protect
  newer work from an older snapshot. Source cancellation still joins every owner.
- The 256-slot restart test exposed sequential persisted signature validation.
  Startup now uses four workers/four queued events while retaining every signature,
  canonical ID/recipient, ciphertext, row, count and binding check. Commit/readiness
  waits for all results; bad signatures roll back tentative index backfill. Normal
  receive verification stays synchronous. Cancellation/panics fail closed and
  workers join. A cancellation regression caught a select race; an explicit
  canceled-context check fixes it. Test cleanup registers before readiness waiting.
  The five-second assertion and all original gate/operation deadlines are unchanged.
- Native full-queue WSS proof passed in 35.234s: a new live body is discovered
  without consumption; unchanged pressure does not refetch it or claim completion;
  a later signed terminal is fetched first, frees one slot and allows its commit.
  Native populated-store recovery also passes the unchanged readiness assertion.
  Final focused startup/inventory/retry checks passed in 4.573s; scoped lint reports
  zero issues. The final-source gate includes the added unknown-control refusal,
  discovery restart/privacy, consumed-fact preservation and signature rollback tests.
- Final complete isolated Linux gate passed at source tree
  e81fd20138bff454dca1dc2808cbb6a4a19ea5ca: format, zero lint issues, default
  race packages (command 25.934s, Events 119.050s, i18n 3.636s, Links 95.159s,
  transport 165.725s, server 25.982s, dashboard 3.257s; unchanged packages cached),
  version injection, Windows/Linux/macOS zero-CGO builds, tray and shipped scan.
  Only STATE/ADR-065 evidence changed afterward. No unchanged failing-suite retry,
  weaker assertion/deadline, package scheduling or fixture CPU/memory change
  obtained green. Both exact owned fixtures exited 0 without OOM and were removed
  with their internal network. All native/gate/cleanup handles reached terminal
  results; retained cache/log/source artifacts use beacon-pressure66-*.
- ADR-065 records the decision. Keep 256-offer queues, 10,000 total catalog rows,
  256 source records, shared eight-item incoming allowance, original SDK round/
  packet/frame bounds, 32-total/four-Internet sockets, 59,000 bytes/61 seconds
  and 128 MiB pages. No module, SDK source, crypto construction, catalog/UI,
  endpoint/default or service count changed; 19 direct graph entries include main.
- Application Internet supported/running remains false. Runtime four-source/retry
  ownership, admission-change wake/pacing across sustained backlog, idle/battery
  monitoring, S7 retention/default approval, macOS native/wire proof and full B2/
  I6/I7 remain open. Native whole-suite timing acceptance and all milestone flags
  remain open. Local main only; no PR, Actions, push, product tag, release,
  publication or remote configuration change.

### 67: Events-Owned Approved Internet Sources and Admission Wakes

- Fresh complete isolated baseline passed at c96b62b. The new constructor test
  failed first on missing runtime APIs. Read-only retry observations and broadcast
  admission generations then gained native proofs. A fixture initially used wall
  time against its fixed signed-list clock; its observations now use recordTime.
- Events now owns the optional direct Internet manager after store initialization,
  within the same four services. Constructors do no I/O. At most four source
  workers include those still joining; no replacement can overlap a retiring URL.
  Exact signed introductions, current policy and all existing transport guards
  remain authoritative. Source failures preserve local messaging; controller
  failures cancel Events and return through the supervisor.
- Independent Internet hints cannot be consumed by LAN routing. One bounded local
  timer catches policy changes; successful route scans refresh at a minute or on
  source/configuration/completion hints. Read failures retain only existing live
  leases and start no cached source. Source expiry/revocation and Contacts stop
  still cancel exact leases. Round-robin selection reads durable origin due times;
  only actual guarded I/O reserves a dial. Re-enabling lists, changing modes and
  restarting Events cannot reset retries. A local cooldown bounds pre-reservation
  errors. Default source lists stay empty and discovery/crawling stays absent.
- The real app supplies shared connection capacity and one shared Internet byte
  budget retained across restarts. Events installs the actual Internet delivery
  lane, including ordinary/receipt/terminal retry presence checks, and joins each
  bounded fan-out. Public OK remains Accepted only; authenticated recipient proof
  alone supplies Delivered. Cautious, Beacon-only and mailbox-only policies cannot
  use this direct lane. An empty source set records unavailable path evidence.
- InternetStatus exposes actual Windows/Linux direct capability and connected
  reader counts without addresses, retention or delivery claims; macOS stays
  unsupported by default. The config watcher signals this owner before restarting
  Links. No fifth service, qualified mailbox, default approval or landing/status
  milestone flag is added. Unknown idle/battery state suppresses keepalives until
  a real OS owner exists.
- Recovery clients capture the exact Events invocation without retaining an
  operation slot across I/O. Snapshot/admission/receive calls refuse replacement
  stores. Committed capacity releases close/replace a broadcast generation;
  every source can observe it after a busy query. Stale/no-op completion and
  rollbacks do not signal. Deferred recovery waits for its existing query owner,
  requires initial EOSE, and wakes with keepalives suppressed.
- Native four-source/revocation/policy/restart and read-only due checks passed
  (transport 4.647s, book 2.104s). The automatic exchange test exposed a missing
  owned-lane retry guard; fixing that guard and giving each fixture installation
  its own approval/retry book produced the complete message/receipt/terminal
  exchange in 5.203s. Public acceptance alone stayed queued. Native stale-store
  checks passed with Events 5.097s. The real-app LAN/offline recovery test passed
  in 6.327s with its original ACK checks plus explicit unavailable Internet proof.
- Complete gate attempts required two corrections: a variable shadowed Go's copy
  builtin, and the old real-app assertion expected only one lane. The latter now
  waits for all offered lanes to finish and requires Beacon Delivered plus
  Internet Unavailable with zero acceptance/dials. No original ACK assertion,
  deadline, gate scheduling or fixture CPU/memory limit was weakened.
- Full isolated race evidence includes Events 86.305s, Links 92.845s, book 19.492s
  and transport 229.024s. This includes the real 60-second empty-approved-set
  runtime with zero worker starts/sockets/socket-byte use, and all 256 ordinary
  return slots occupied while an authenticated local terminal wakes deferred WSS
  recovery without a ping or caller Reconcile. The final complete gate passed at
  source tree ed771cf2630f5ac1be3114f88323ee60baa1da83: format, zero lint issues,
  default race packages (command 24.191s, i18n 2.457s, server 15.202s, dashboard
  3.220s; unchanged successful packages cached), version injection, Windows/Linux/
  macOS zero-CGO builds, tray and shipped scan. Only STATE/ADR evidence changed
  afterward. Failed complete gates were corrected before their sequential reruns.
- Baseline/final fixtures exited 0; the two failed attempts exited 1. All four
  exact owned containers were inspected without OOM and removed with their sole
  internal network. All verification/cleanup handles reached terminal results.
  Logs, archives, toolchains and caches remain under beacon-runtime67-*.
- ADR-066 records ownership and capability boundaries. Original queue/catalog/
  socket/traffic/store ceilings, 19 direct graph entries, module versions, SDK
  sources and crypto constructions are unchanged. Native whole-suite acceptance,
  OS idle/battery ownership, sustained pressure/fairness and wire proof, macOS
  native support, S7 approval/retention and full B2/I6/I7 remain open. Local main
  only; no PR, Actions, push, tag, release, publication or remote configuration.

### 68: OS Activity and Battery Ownership for Keepalives

- Fresh complete isolated baseline passed at 30522fa. Failing tests first named
  the missing monitor/state/parser APIs and missing Events activity ownership.
  The real app now supplies one native activity owner to its Events Internet
  manager. Constructors perform no OS query, clock read, worker/timer launch or
  helper execution. Supported backends own/join the sampler; unsupported ones
  start none. The application still has four services.
- The keepalive predicate reads cached local facts only. Known power/input and
  a sample no older than ten seconds are required. Idle on battery pauses;
  activity on battery and idle/active AC permit existing scheduled maintenance.
  Unknown, failed, stale, future/clock-rollback and canceled observations fail
  closed. Freshness starts before the query. A five-second poll delay, one-second
  observation context, 65,536-byte output cap and five-minute Windows/macOS idle
  threshold are fixed in the existing live Internet policy; original limits stay.
- Windows reads system power, calling-session last input and tick count through
  fixed system APIs. ABI/wrap/future tests and actual native calls passed; the host
  sample reported known AC power and recent input. Review found per-sample lazy
  DLL construction after a first green gate; final code reuses one bounded set
  of lazy system bindings. Native Windows checks passed again in 1.075s and
  scoped native lint reports zero issues. No OS state or input is changed.
- Linux queries existing UPower/logind through fixed busctl Properties.Get calls
  on an explicit local Unix bus. Service activation, interactive authorization,
  shell/PATH lookup and inherited bus redirection are disabled. macOS uses fixed
  read-only pmset/ioreg queries with strict source/idle parsing; this cannot enable
  its unimplemented Internet trust/DNS backend. Missing native facts remain
  unknown. The Linux validation image lacks those desktop services/utilities;
  positive desktop/macOS and physical transition acceptance remains separate.
- Unix helper output/deadlines/process groups and pipe joins are bounded. Actual
  isolated helper tests reject oversized/stalled output, ignore a poisoned bus
  environment and observe descendant PID retirement (focused package 2.220s).
  Unexpected monitor Run failure/panic retires Events through its existing
  supervisor boundary; ordinary query failure simply pauses keepalives. Stop
  joins probes and connections before store cleanup. No stale run grants work.
- Controlled managed-WSS proof now uses real Events owners/stores and guarded
  source connections. The original 25-30 second jitter and 31-second observation
  show one active-source ping and zero paused-source pings, with both connected
  and all activity/socket owners joined (native 32.765s). This proves wiring,
  not physical power changes. Activity policy/lifecycle/native tests passed in
  1.069s and Events ownership/failure tests in 1.503s. Native parser fuzzing passed
  545,598 cases in ten seconds/two workers; full B9 fuzz acceptance stays open.
- The first whole gate stopped at five lint findings. Checked error results,
  range-checked numeric conversion and a justified test-only private PID-path
  annotation repaired them. The next complete race run passed (command 18.702s,
  Events 79.772s, Links 89.748s, book 12.303s, transport 245.639s, activity 2.243s).
  Final-source verification was repeated after the Windows binding fix, rather
  than claiming the earlier green tree covered that change.
- The final complete isolated gate passed at source tree
  b7f0160aa1b1fecb080887ec922792a28f0c2ad0: format, zero lint issues, default race
  packages (command 23.375s, i18n 2.765s, server 16.130s, dashboard 2.853s; unchanged
  successful packages cached), version injection, Windows/Linux/macOS zero-CGO
  builds, tray and shipped scan. Only STATE/ADR evidence changed afterward.
  Whole gates stayed sequential with original package concurrency, four-CPU/
  six-GiB fixtures, readiness/operation/jitter assertions and deadlines.
- All five exact owned baseline/focused/gate fixtures reached terminal results:
  four exited 0 and the lint failure exited 1, without OOM. Containers and both
  generations of their sole internal network were inspected/removed; all handles
  joined. Logs/archives/toolchains/caches remain as beacon-power68-*.
- ADR-067 records the implementation, thresholds, source contracts and proof
  limits. No dependency, SDK, crypto, endpoint default, catalog/UI, service count,
  PR, Actions, push, tag, release, publication or remote configuration change.
  Original socket/traffic/store/queue/frame bounds and all milestone completion
  flags remain. Sustained backlog/fairness and wire qualification, native whole-
  suite acceptance, S7 approval/retention and remaining full B2/I6/I7 stay open.

### 69: Fund Request/Reply Work Before Network Deadlines

- Fresh complete isolated baseline passed at 6e10b57. Traffic-credit tests first
  failed on the absent API. Actual WSS regressions then reproduced a publication
  closing a healthy stream while waiting for local byte allowance (2.56s), and
  recovery exhausting its write deadline before sending a request (2.40s).
- A validated source now funds one bounded exchange from the SAME shared byte
  allowance before starting frames. User publication/authentication retain their
  overall operation contexts; admission failure does not touch socket deadlines.
  Recovery waits within its owned query lifetime without retaining an Events
  store request slot, rows or transaction. Actual sends/responses/started bodies
  retain their original two-second bounds. Pings use nonblocking admission and
  skip unavailable funding while recovery wakes remain coalesced.
- NIP-77 rounds fund bounded response envelopes; exact single-event requests fund
  the existing maximum packet plus bounded EOSE/control overhead. The fixed
  proportional framing/control padding is admission planning inside the original
  allowance, not an extra token bucket, custom TLS record size or raised limit.
  Every native encrypted read/write chunk still checks source/policy and spends
  the same budget. DNS/TLS/upgrade admission and durable retry are unchanged.
- TrafficCredit transfers already-reserved bytes into actual native chunks.
  Partial-read unused bytes remain funded while their exchange is open. Closing
  returns only unallocated bytes; pending I/O survives closure/time passage and
  settles at actual completion. Concurrent close/completion, idempotence, shared
  wakes, partial reuse, exact actual charging and no early pending expiry have
  native race tests (policy 1.075s). Aggregate pending/completed snapshots expose
  no addresses and are not wire-bandwidth measurements.
- The same healthy stream now publishes after a local admission timeout and
  refund; source revocation still joins a waiting publisher (native 4.105s).
  Recovery waits beyond the old operation timeout before I/O, leaves local
  message reads available, then consumes the authenticated retained message after
  refund. These checks and the automatic runtime exchange passed in 7.508s.
- A real two-store, separately approved guarded-WSS backlog test crosses an
  actual traffic-window boundary with eight roughly 1000-byte messages. Original,
  recipient receipt and terminal work completes in 61.980s (native 63.634s), with
  exactly one device receipt per outgoing message, one chat copy per original,
  all ordinary returns retired and zero pending funding/sockets after stop.
  Sampled completed-plus-pending bytes stay within 59,000 and connections within
  original caps. No private clock, allowance override or shortened window is used.
- Only this new sustained fixture gets its explicit multi-window lifetime;
  existing fixture timeouts/readiness/operation/jitter assertions remain. The
  relay fixture now drops a failed live recipient independently of retaining/
  acknowledging a healthy publisher's packet. Public OK remains acceptance only.
  Scoped native lint reports zero issues. No failed gate was rerun unchanged.
- Final complete isolated gate passed at source tree
  fa4a2b857860e92b0d6eb4d36f2e4dadd9a1f462: format, zero lint issues, default race
  packages (command 26.047s, Events 111.507s, i18n 3.646s, Links 104.719s, book
  23.443s, transport 311.591s, policy 1.165s, server 20.880s, dashboard 2.327s;
  unchanged packages cached), version injection, Windows/Linux/macOS zero-CGO
  builds, tray and shipped scan. Only STATE/ADR evidence changed afterward.
  Whole gates stayed sequential with default package concurrency and original
  four-CPU/six-GiB fixtures, limits, assertions and deadlines.
- Both exact owned baseline/final containers exited 0 without OOM, were inspected
  and removed with their sole internal network. All native/gate/cleanup handles
  reached terminal results; retained artifacts/caches use beacon-backlog69-*.
- ADR-068 records the boundary and proof limits. Maximum 10,000-entry catalog
  snapshots, competing-peer/four-source sustained fairness, pre-upgrade pressure,
  native host/wire proof, S7 approval/retention, native whole-suite acceptance and
  full B2/I6/I7 remain open. All milestone flags remain incomplete. No dependency,
  SDK/crypto construction, endpoint default, service count, PR, Actions, push,
  tag, release, publication or remote configuration change is included.

### 70: Bounded Maximum Encrypted Recovery Catalog

- Fresh complete isolated baseline passed at c2ac8ec. The initial native
  regression failed when the existing single-operation snapshot reached 6,462
  encrypted rows and its two-second context expired. This used the allowed
  10,000-row journal and all 256 source records, without artificial slowdown.
- Internal recovery now authenticates the bounded source directory and global
  count, captures an exact source/upper-ID fence, and reads at most 128 rows per
  operation. Each operation keeps the original two-second context within the
  caller's query lifetime. Network send/response/body deadlines, request slots,
  SQL connection count, journal/source limits and public inventory behavior stay
  unchanged. No transaction, rows, connection or slot is retained between pages.
- Every page authenticates ciphertext and source/ID/metadata bindings before
  advancing. Corrupt empty IDs cannot hide below a synthetic lower bound; failed
  pages discard the whole accumulated result. A cursor cannot enter a replacement
  Events Run, even with the same database/identity/source ID or after reaching EOF.
  The immutable upper-ID fence bounds growth; this is a paged committed enumeration,
  not a transaction-wide point-in-time snapshot. Existing live deferral epochs and
  idempotent exact-ID recovery retain their completion protection.
- Native race checks passed in 14.339s. All 10,000 encrypted rows and 256 sources
  loaded in 2.358s across short operations while three additional distinct-source
  readers competed and a real Send committed within its original operation bound.
  The other three sources were empty under the global row ceiling. Synthetic
  journal IDs use real encryption and a real committed message anchor; this is
  storage/local-contention evidence, not 10,000 actual network deliveries.
- Tests check every ID/timestamp/deferred flag, corruption on first/second pages
  with no returned prefix, global over-capacity rows at another source, caller
  cancellation without advancement, no retained SQL/request lease, fenced growth
  and an actual stop/restart rejecting the old cursor. Scoped native lint reports
  zero issues. No failing gate was rerun unchanged to claim repair.
- Final complete isolated gate passed at source tree
  97a2f2952dcf5753bc5dead980140e8e46645c16: format, zero lint issues, default race
  packages (command 27.841s, Events 149.421s, i18n 2.734s, Links 96.118s,
  transport 360.680s, server 31.133s, dashboard 4.493s, scripts 3.930s;
  unchanged packages cached), version injection, Windows/Linux/macOS zero-CGO
  builds, tray and shipped scan. Only STATE/ADR evidence changed afterward.
  Whole gates stayed sequential with default package concurrency and original
  four-CPU/six-GiB fixtures, limits, assertions and deadlines.
- Both exact baseline/final containers exited 0 without OOM, were inspected and
  removed with their sole internal network. Recorded native/gate/cleanup runs
  reached terminal results; retained artifacts/caches use beacon-catalog70-*.
- ADR-069 records enumeration semantics and proof limits. Maximum-store startup,
  sustained competing-peer/four-source wire fairness, pre-upgrade pressure,
  native host/wire proof, S7 approval/retention, native whole-suite acceptance and
  full B2/I6/I7 remain open. All milestone flags remain incomplete. No schema,
  dependency, SDK/crypto construction, endpoint default, service count, PR,
  Actions, push, tag, release, publication or remote configuration change.

### 71: Align Message Input With the Existing UTF-8 Bound

- Fresh complete isolated baseline passed at a1a35af. Native regressions
  reproduced API 202 and CLI success for 4097-byte ASCII/three-/four-byte text,
  despite Events' existing 4096-byte bound. Invalid CLI UTF-8 also silently changed
  during JSON encoding instead of being refused before a request.
- One shared delivery constant now supplies Events' existing exported limit,
  API/CLI checks and the rendered composer ceiling. The lazy chat module counts
  UTF-8 bytes against that rendered bound; HTML maxlength alone counts UTF-16
  units. Rejection preserves the draft and gives localized explanatory copy.
  CLI invalid/oversized text issues no API request; oversized decoded API text
  returns 413 before invoking its owner. Nonblank requirements and independent
  40 KiB JSON/32 KiB packet/store/admission ceilings stay intact.
- API/CLI native race cases cover exact/overflow ASCII, three-/four-byte Unicode,
  JSON escape expansion, invalid CLI UTF-8 and no callback/request on rejection.
  Focused packages passed (command 1.605s, dashboard 1.254s, Events 23.549s,
  i18n 1.184s); scoped native lint reports zero issues. Regenerated app/demo
  assets/catalogs and API documentation match the corrected input contract.
- A real two-app browser/API/CLI/Events flow passed in 8.915s: exact 4096-byte
  ASCII/three-/four-byte messages and a 4096-character HTML-escaped CLI body
  persist and reach Delivered once at the recipient. Oversized UI drafts issue
  no POST; direct oversized API requests return 413. Both languages/themes,
  320px, axe AA, inspected screenshots, lazy chat and fixture shutdown passed.
- Final complete isolated gate passed at source tree
  caf17c39247d8bcb93c0122d332a0f59e9ca0062: format, zero lint issues, default race
  packages (command 22.778s, app 5.825s, bundle 14.210s, Events 122.393s,
  i18n 2.793s, Links 91.386s, book 14.063s, transport 314.690s, server 18.708s,
  dashboard 2.837s, scripts/demo 1.329s), version injection, Windows/Linux/macOS
  zero-CGO builds, tray and shipped scan. Only STATE/ADR evidence changed after
  that snapshot. Gates stayed sequential with default package scheduling,
  original four-CPU/six-GiB fixtures, limits, assertions and deadlines.
- Both exact baseline/final containers exited 0 without OOM, were inspected and
  removed with their sole internal network. All owned native/build/browser/gate/
  cleanup runs reached terminal results; artifacts remain under beacon-body71-*.
  ADR-070 records the boundary and flow evidence. Native whole-suite acceptance,
  broader CLI/service integration, network fairness and full milestones stay open.
  No dependency, schema, crypto, endpoint default, service count, PR, Actions,
  push, tag, release, publication or remote configuration change is included.

### 72: Progress Under Four-Source Byte Pressure

- Fresh complete isolated baseline passed at e9ed711. Four-source pressure
  exposed early recovery starving handshakes, unordered funding and then strict
  ordering blocking affordable small work, repeated acknowledged originals
  exhausting receiver allowance, stale recovery fetches after live arrivals,
  missing commit wakes and native reads unable to adopt subsequently installed
  credit. Each targeted change has a failing regression; no timer, original
  ceiling, fixture assertion or package concurrency was weakened to obtain green.
- Funded requests now own a bounded four-slot queue. Oldest affordable work keeps
  priority; an unaffordable head permits at most three smaller exchanges before
  further funded bypasses stop. Cancelled requests release only queue positions.
  Pending guarded handshakes pause new funding until validated upgrade or cleanup;
  native sockets still use their original authority, counters and byte budget.
- Only automatic original offers may reuse a matching exact-source positive OK
  for one traffic window within this Run. Hits do not extend it; at most 256
  metadata entries are retained. Source/policy/closing state is checked on every
  hit. Queued status and other delivery lanes keep their existing behavior;
  explicit publications and receipt/terminal replays always send afresh.
- Exact authenticated source checkpoints now avoid obsolete fetches after live
  commits. Deferred/pending controls cannot be skipped, ciphertext is verified
  and replacement Runs are rejected. Internet commits broadcast progress only
  after success. A local change can abandon unstarted funding; started frames
  retain their existing contexts. No SQL/request lease spans network admission.
- Already-waiting native socket work observes new exchange credit and transfers
  its existing funding instead of deadlocking on the exhausted raw allowance.
  Independent native-pipe and committed-checkpoint regressions reproduced both
  missing wakes. Focused packages pass (Events 4.208s, transport 2.147s); queue
  accounting passes in 1.100s. Existing timeout, source/SDK, policy/revocation/
  retry and pending-publisher regressions pass in 17.597s. Native lint is clean.
- A real five-store test recovers eight genuine messages from four sending peers
  through four approved guarded TLS/WSS sources. Original, device receipt and
  terminal consumption work finishes in 185.262s after receiver startup (native
  test 192.580s/package 193.878s), inside the unchanged readiness and three-window
  owner bounds. All four sources stay connected. Every sampled completed-plus-
  pending total stays within 59,000, queue/startup counts within four and physical
  caps within 32/four per installation. All eight messages retain one Internet
  device receipt, source checkpoints are complete, chat is deduplicated and all
  ordinary returns retire. Stop leaves zero funding, waiters, startup slots and
  sockets. Peak funding waiters reached four; no private traffic clock/rate override.
- Final complete isolated gate passed at source tree
  7764b771f772d760e375449b0d46936fb482d5aa: format, zero lint issues, default race
  packages (command 27.727s, app 5.965s, Events 116.429s, i18n 3.734s,
  Links 95.136s, book 18.118s, transport 505.819s, policy 1.100s, server 23.203s,
  dashboard 2.195s, demo 1.352s), version injection, Windows/Linux/macOS zero-CGO
  builds, tray and shipped scan. Only STATE/ADR evidence changed afterward.
  Whole gates stayed sequential with default scheduling and four-CPU/six-GiB
  fixtures. Native whole-suite timing acceptance remains separately blocked.
- Docker stopped before the first final fixture could start. It was restored;
  the earlier successful baseline container was already absent and could not be
  reinspected. The corrected final container exited 0 without OOM, was inspected
  and removed with its sole internal network. All owned native/gate/cleanup runs
  reached terminal results; artifacts use beacon-fair72-*. Temporary tracing was
  removed. ADR-071 records the decisions and proof limits. Maximum-store startup,
  hostile/maximum-load fairness, remaining pre-upgrade pressure, native host/wire,
  S7 approval/retention and full B2/I6/I7 remain open. All milestone flags remain
  incomplete. No dependency, SDK/crypto, schema, default, service count, PR,
  Actions, push, tag, release, publication or remote configuration change.

### 73: Authenticate the Maximum Encrypted Startup Journal Once

- Fresh complete isolated Linux baseline passed at af46f27. A new native race
  regression with 10,000 encrypted journal rows and 256 sources failed the
  unchanged five-second readiness helper. Its fixture contains one genuine
  committed message and synthetic journal IDs with real identity encryption;
  it does not claim 10,000 actual messages or network deliveries.
- Startup now authenticates each journal record once and checks associations
  against a bounded set of message IDs authenticated in that same transaction.
  This removes duplicate decryption and one SQL probe per consumed row. All
  source/index/ID/class/timestamp/deferred/retry checks and original global bounds
  remain. Every envelope/control signature still finishes through the existing
  four-worker/four-queue verifier before commit and readiness.
- The native maximum-journal test now logs readiness in 1.9688544s. Corrupting
  the final inserted journal row prevents readiness, returns ErrStore before
  its separate five-second context expires and rolls back tentative envelope
  index backfill. Association cases reject missing canonical messages for
  consumed originals, retries and deferred receipts, while preserving recovery
  of unconsumed deferred originals. Scoped native race regressions passed in
  2.940s; Events lint reports zero issues.
- Final whole isolated Linux gate passed at source tree
  6575f9f42d6b7600f70e7c47fe6eb71a6c3389d9: format, lint, default race suite
  (command 17.744s, Events 94.180s, i18n 3.297s, Links 83.284s, transport
  537.650s, server 10.770s, dashboard 2.048s), version injection, all three
  zero-CGO targets, tray and shipped scan. Whole gates stayed sequential with
  default package concurrency and the original four-CPU/six-GiB fixtures.
- Both owned containers were inspected stopped at exit 0 without OOM and
  removed with their empty internal network. All owned regression/lint/gate/
  cleanup handles terminated; artifacts use beacon-startup73-*. Only STATE
  and ADR-072 evidence changed after the validated source archive.
- Genuine maximum-message/envelope startup, wider hostile/maximum-load fairness,
  pre-upgrade pressure, native host/wire, S7 approval/retention and full B2/I6/I7
  remain open. The native whole-suite blocker and milestone flags are unchanged.
  No crypto, SDK, dependency, schema, service, deadline, limit, PR, Actions,
  push, tag, release, publication or remote configuration change.

### 74: Genuine Maximum-Store Startup and Bounded Envelope Index

- Fresh complete isolated Linux baseline passed at 88b8e4e. The new fixture
  creates 10,000 distinct genuine SDK rumors/seals/ephemeral envelopes, real
  encrypted canonical records, 256 sources and 10,000 matching journal entries.
  Four setup workers/four result slots bound preparation. These are short-body
  bulk storage fixtures, not 10,000 network deliveries or every body/count mix.
- Startup now loads the transaction's bounded envelope ID/rumor map once, reuses
  parsed recipient keys by exact string and prepares backfill insertion once.
  It retains same-envelope rumor binding, all shared count limits and every
  message/control signature check through the four-worker/four-queue verifier before
  commit/readiness. Ordinary receive admission remains synchronous.
- The initial five-second full-store experiment failed natively before and
  after optimization and in isolated Linux. Applying the small-store helper
  to this new 10,000-signature case was an incorrect test-design assumption;
  the handover sets no such full-store startup bound. Its failed logs/profile
  remain. All existing five-second tests retain their assertions. The new
  full-capacity functional test has a one-minute test-owner bound per attempt
  and five-second stop/join bound, without configuring product/protocol limits.
  ADR-073 records the correction; five-second full-capacity startup is unproven.
- Indexed restart and complete index backfill preserve exact 10,000/10,000/
  10,000/256 counts. A genuine duplicate is accepted and another genuine message
  refused. The fixture enforces the original page ceiling, fits 128 MiB and
  exposes no known message/source plaintext. Corrupting the last inserted
  message's signature prevents readiness and rolls back all tentative backfill.
  Separate regressions reject bad signatures despite matching existing indexes,
  wrong rumor bindings and mismatched recipients.
- Native race functional proof passed in 243.553s, measuring 39.3026757s indexed
  and 50.6329245s backfill readiness. The final native uninstrumented zero-CGO
  proof passed in 64.180s, measuring 18.2205203s/18.6747731s. These are observed
  short-body results, not a universal latency guarantee. Native scoped binding/
  inventory/verifier regressions passed in 8.088s; final Events lint is clean.
- Final whole isolated gate passed at source tree
  a4d30345f5339412f81b87db7d0dcdc4d29f97fb: format, lint, default race suite
  (command 31.991s, Events 470.921s, i18n 5.447s, Links 104.666s, transport
  552.433s, server 39.026s, dashboard 4.517s), version injection, all three
  zero-CGO targets, tray and shipped scan. Whole gates stayed sequential, with
  default package concurrency, four CPUs/six GiB and the original package timeout.
- Baseline/final containers exited 0; the diagnostic five-second scope exited 1.
  All were inspected without OOM and removed with their empty internal network.
  Every owned handle terminated. Artifacts use beacon-capacity74-*. Final Git
  metadata was transferred as a TAR; tracked modes/source contents and all gate
  steps remained. Only STATE/ADR evidence changed after the validated archive.
- Full-capacity startup latency, hostile/maximum-load fairness, pre-upgrade
  pressure, native host/wire, S7 approval/retention and full B2/I6/I7 remain open.
  The native whole-suite blocker and milestone flags remain. No SDK, crypto,
  dependency, schema, service, default, original resource/protocol limit, PR,
  Actions, push, tag, release, publication or remote configuration change.

### 75: Passphrase-Encrypted Bundles and Exclusive File Publication

- Fresh complete isolated Linux baseline passed at 4d80fa5. Initial tests failed
  on absent encrypted APIs and then on absent exclusive file publication.
- Added age-backed ExportEncrypted/ImportEncrypted around the existing signed
  ZIP. Export streams directly into encryption; import authenticates the complete
  age stream before signed-archive validation and private-cache publication.
  Legacy raw APIs and content/count/size bounds remain. This is a prerequisite,
  not the runtime/CLI USB workflow or completed B7 acceptance.
- Passphrases preserve exact valid UTF-8 bytes, with nonblank/12-code-point/
  1024-byte bounds. One whole encrypted operation owns admission; waiting work
  cancels without file I/O. The standard work factor 18 is fixed and input cannot
  increase it or request other recipients/plugins. Already-started SDK KDF work
  joins before return and resource release; cancellation is not instantaneous.
- Encrypted file publication uses native exclusive moves on Windows/Linux/macOS,
  with only exclusive-link fallback on unsupported Unix systems. Existing paths,
  source-equals-destination and racing winners cannot be replaced. Physical
  FAT/exFAT/macOS acceptance remains separate. Raw Export retains its contract.
- Pinned age v1.3.2 (Go 1.25.0, BSD-3-Clause) and indirect hpke v0.4.0
  (Go 1.24.0, BSD-3-Clause); existing root requirements/Go 1.26.0 remain.
  Upstream test metadata adds CCTV age vectors/x/term checksums and selects
  go-internal v1.16.0. Module verification passed. govulncheck v1.10.0 reported
  no bundle-source vulnerabilities using its 2026-11-24 database.
- Native full bundle/i18n races passed in 107.333s/4.557s. Tests cover standard
  SDK interoperability, private transfer bytes, stable proof, duplicate import,
  wrong passphrases, final-tag corruption/truncation despite a valid ZIP prefix,
  signed-inner tampering, excessive work, oversized inputs and cancellation.
  Final cancellation proof passed in 9.823s, joining an observed 8.409s SDK step.
  Native publication/Windows regressions passed in 1.706s; eight-writer exclusion
  passed in a 1.206s package run. Final native lint reports zero issues; the
  zero-CGO encrypted round trip passed in 11.491s.
- A tool-runtime replacement interrupted the first final preparation shell;
  authoritative inspection found no surviving shell or final container. Recovery
  kept staged source/completed checks and resumed packing. Final whole isolated
  gate passed at source tree ccf2be06f3037f3889b96aca6ec1a7df2f3d44bb: format,
  lint, default race suite (command 24.903s, app 5.671s, bundle 168.560s,
  Events 318.376s, i18n 3.517s, Links 95.576s, book 18.449s, transport 497.960s,
  server 23.167s, dashboard 3.101s), version injection, Windows/Linux/macOS
  zero-CGO builds, tray and shipped scan. Whole gates stayed sequential with
  four CPUs/six GiB, default concurrency and original deadlines. Checked new
  module archives were preloaded without enabling external networking.
- Both owned containers were inspected stopped at exit 0 without OOM and removed
  with their empty internal network. All owned handles terminated or were
  authoritatively missing with no surviving original process/container. Only
  STATE/ADR evidence changed after the validated snapshot. Artifacts use
  beacon-bundle75-*; future isolated baselines must preload its checked module
  cache (or equivalent) because the base image is unchanged. ADR-074 records
  dependency, cancellation, format/publication decisions and proof limits.
- Queued-message/control snapshots and consumption, signed peer-record exchange,
  real owner API/CLI with passphrases off argv, cached-site serving, installer
  shelves, field proof and the remaining milestones stay open. No fifth service,
  SDK crypto change, milestone flag, PR, Actions, push, tag, release, publication
  or remote configuration change.

### 76: Complete Events-Owned Offline Queue Snapshots

- Fresh complete isolated Linux baseline passed at 5106d60. Initial native
  tests failed to compile on the missing OfflineEvents method.
- Added an invocation-bound, one-transaction snapshot of all queued outgoing
  originals and pending receipt/terminal returns. It includes deferred work,
  excludes received/completed history, and keeps the public query limit at 200.
  All three queues retain their 256-pending-item ceilings; packet sizes and return
  counts are checked before any complete result is returned. Output is sorted
  by distinct outer event ID and contains independent ciphertext bytes.
- Selected message/return records, indexes, outer signatures, recipients and
  canonical-message associations authenticate before success. Startup shares
  its existing return-binding checks with the new snapshot. Reading/exporting
  changes no status, retry time, generation, acknowledgement or ownership.
  Cancellation remains joined to the current Events invocation; no worker,
  file handle or cursor survives the call. No new service or dependency.
- The initial native race run passed in 203.307s (maximum case 201.79s), using
  distinct genuine SDK messages and actual recipient/control consumption to
  fill all three queues. It verified all 768 pending packets while the public
  view remained at 200, future retry inclusion, stable/private bytes, mutation
  isolation, unchanged encrypted state, actual return retirement and restart.
  Final native boundary tests passed in 2.179s: corrupt/misbound receipt and
  terminal queues, corrupt originals, invalid signatures, wrong recipients,
  cancellation while waiting for SQL, and unstarted/retired owner rejection.
  Native Events lint reported zero issues. The final maximum fixture also
  injects a genuine 257th original past normal admission to test fail-closed
  persisted overflow. Artifacts use beacon-bundle76-*.
- Final whole isolated gate passed at source tree
  46b99614e4ac12e75b4e501d1a48da44641aac9a: format, zero lint issues, default
  race suite (command 23.186s, Events 421.638s, Links 84.461s, transport 521.854s,
  server 14.156s, dashboard 1.859s), version injection, Windows/Linux/macOS
  zero-CGO builds, tray and shipped-file scan. Original resources, concurrency,
  deadlines and the native whole-suite blocker remain. The checked module capsule
  was preloaded without external networking or a host source mount.
- Both owned containers were inspected stopped at exit 0 without OOM, then
  removed with their empty internal network. Every owned handle reached a
  terminal result. Logs, archives, module/toolchain and shared build caches
  remain. Only STATE/ADR evidence changed after the validated snapshot.
  ADR-075 records the snapshot/ownership decision and proof limits.
- This is the complete Events input to a bundle. Signed peer-record/contact
  exchange, recipient consumption with truthful bundle evidence, application
  idempotency and local operator API/CLI still remain, along with the broader
  handover. No milestone flag, SDK crypto/schema/default/limit change, PR,
  Actions, push, tag, release, publication or remote configuration change.

### 77: Encrypted Address-Book Transfer Through the Links Owner

- Fresh full isolated baseline passed at 1319dd3. Initial corrected tests failed
  on missing offline owner APIs and the bundle address-book payload field.
- Links now owns full ExportOffline/MergeOffline operations: signed records and
  saved-contact choices transfer, while source petnames, human comparisons,
  approvals and retry state stay local. Learned peers remain learned; new saved
  contacts are unnamed/unverified; local names/trust/newer records are preserved.
  Receiver-self records cannot replace its identity. One transaction rolls back
  the entire merge on error; duplicates rewrite no rows or routing wake.
- Authentic expired records retain contact history; future claims fail and
  existing current-validity routing/exchange checks remain. Ordinary live
  Import/Accept semantics are unchanged. The decoder bounds records/allocation
  before SDK work and rejects ambiguous framing under the original 500-record/
  16 KiB limits. Private merged state uses existing SDK self-encryption.
- A selected book uses encrypted archive version 2 with a distinct signed domain
  and reserved entry. Raw transfers refuse it. Version-1 output remains when no
  book is selected. All archive resource limits remain. Verified book bytes are
  transient, never cached on disk; cache hits return them for unapplied owner
  work. Late corruption discards the result, and extra plaintext cache files fail.
- Native initial new tests passed: book 53.585s (genuine full-500 case 48.63s),
  bundle 35.274s, Links owner 26.546s. Full native bundle/book/i18n race
  regressions passed in 140.250s/84.167s/16.128s. New format/original manifest
  boundaries passed in 1.987s; book rejection/rollback in 2.634s; final bounded
  parser tests in 3.030s. A test-only path read was replaced with os.Root;
  final native lint has zero issues. Final native zero-CGO owner transfer passed
  in 2.298s. Tests cover unavailable owner/cache retry, privacy, trust/expiry,
  malformed/signature/domain/capacity refusal, duplicate nonmutation and restart.
- Final whole isolated gate passed at source tree
  32d7503d8a9da0d73ddaf5792471ef3a17a6f28c: format, zero lint issues, default
  race suite (command 22.490s, app 3.991s, bundle 141.197s, Events 362.246s,
  Links 116.336s, book 58.630s, transport 488.382s, server 13.359s, dashboard
  2.345s), version injection, Windows/Linux/macOS zero-CGO builds, tray and
  shipped-file scan. Original resources/concurrency/deadlines and the native
  whole-suite blocker remain. The checked module capsule was preloaded without
  external networking or a host source mount.
- Both owned containers were inspected stopped at exit 0 without OOM and removed
  with their empty internal network. Every owned handle reached a terminal
  result. Artifacts use beacon-bundle77-*; logs, archives, module/toolchain and
  shared build caches remain. Only STATE/ADR evidence changed after validation.
- ADR-076 records formats, privacy, merge choices and proof limits. Runtime
  orchestration, recipient consumption/device confirmation and API/CLI remain,
  along with the broader ladder. No new service, dependency, schema, crypto,
  original limit, milestone flag, PR, Actions, push, tag, release, publication
  or remote configuration change.

### 78: Offline Message Consumption and Exact Terminal Proofs

- Fresh full isolated baseline passed at 06fce4f; initial tests failed on missing
  offline APIs/arrival kind. Events now owns ImportOffline, ExportOfflineProofs
  and ApplyOfflineProofs, with current-invocation admission/cancellation/join.
- USB arrival has a distinct bundle label, remains in the Beacon family, and
  cannot be a fifth live path/ReceiveVia choice. Four live/retained lanes remain.
  A fifth actual arrival preserves existing evidence; a signed fifth receipt
  cannot poison bounded sender state. UI/demo labels and assets are current.
- All selected SDK seals/rumors authenticate before application. Terminal-first
  processing frees full return queues; prepared authenticated data is reused.
  Each commit includes encrypted progress in the same transaction. Completed
  file replay changes nothing; partial failure resumes its committed prefix.
  The new bounded 10,000-row offline_imports table stays inside the original
  database cap and is verified on startup. Foreign recipients remain opaque.
- Manual terminal consumption retains an immutable SDK-signed exact packet/
  recipient/message/lane proof inside the existing encrypted return slot.
  Passive history creates no pending ACK queue. Authenticated matching proofs
  alone retire terminal returns; file writing/exporting does not. Proof arrays
  are bounded before SDK work, and all signatures finish before atomic changes.
  The derived 40,000-proof/30,760,128-byte ceiling fits the old 32 MiB file cap;
  a genuine maximum-field fixture is 633 bytes. Full history performance remains
  separate from this size/admission proof.
- Encrypted version-3 archives carry transient delivery-proofs metadata with an
  optional book; earlier formats remain. Raw transfers refuse private metadata;
  cache hits return it, and late corruption discards it. No decrypted book/proof
  bytes enter saved-copy staging/cache. Application jobs must apply proofs before
  and after event import and never equate archive caching with applied owner work.
- Native initial races passed in 70.960s (four real encrypted-file handovers
  67.70s); final checkpoint tests passed in 2.675s. The expanded genuine maximum
  race passed in 352.406s (case 351.03s): 768 canonical messages in both stores,
  three full queues, mixed 768-packet consumption, return/proof exchange and all
  pending work retired, preserving query/privacy/overflow/restart assertions.
  Native security passed in 4.571s; 10,000-record history admission in 9.49s;
  final corruption/fifth-lane and v3 boundaries in 2.763s/1.472s. Existing
  receipt/multipath regressions passed in 20.101s. Zero-CGO native checks passed
  in 6.300s (encrypted handover 5.89s). Native lint has zero issues after a
  precise public-fixture annotation. Optional asset tool: Terser 5.51.4.
- First whole isolated gate at 70791973842013ceceadc6ce07b18dcd54d1ddf1 failed:
  the expanded Events maximum fixture missed the original five-second restart
  assertion and cleanup returned a verification error; Events then exhausted
  its unchanged ten-minute package budget while generating the genuine 10,000
  startup fixture. Transport also exhausted its original package budget during
  the sixty-second empty-source observation. These are retained failed results.
- Cross-component encrypted-file/full-exchange tests now use public owner APIs
  in application integration. The original private Events snapshot maximum test
  is restored exactly, including all timing/privacy/deferred/overflow assertions.
  Application maximum still generates 768 genuine messages, fills all queues,
  checks restart/stable private data, consumes a mixed full file, and independently
  reads both stores to prove all work retired. Native zero-CGO passed in 29.896s
  (case 29.80s); relocated encrypted handover passed in 10.363s; revised lint has
  zero issues. No assertion/count/deadline was weakened and every test remains
  in the full gate. This is a changed test layout, not an unchanged green retry.
- The revised whole isolated gate at source tree
  01619173e25c018ac9dcba983c0627710215c933 also failed: application maximum
  restart missed its original five-second readiness bound (case 248.26s,
  package 439.367s); the unchanged Events snapshot maximum also missed restart
  (283.76s). Events exhausted its original ten-minute package limit during
  genuine 10,000-message backfill startup (600.451s). Transport passed in
  547.426s. The revised container stopped at exit 1 without OOM. This is not
  green evidence, and no changed-layout acceptance is claimed.
- A focused diagnostic on that exact source passed the complete real maximum
  exchange in 198.222s under race instrumentation. Its CPU profile measured
  223.16 CPU seconds, including 0.68s in synchronous startup and 0.23s in
  repeated control/message association work. This scoped diagnostic does not
  close the failing full gate. Its container stopped at exit 0 without OOM;
  the printed profile/log survive, but /tmp profile data did not survive the
  container's temporary mount. Later profile artifacts use persistent paths.
- Repair now reuses bounded authenticated message associations within the
  startup transaction, retaining all role/outgoing/receipt-lane checks. Bulk
  snapshots use the existing four-worker/four-event signature verifier, and
  import preflight joins at most four SDK workers before any owner application.
  The invocation's manual-operation slot also serializes snapshots, keeping
  these bulk operations bounded. All signatures finish before export/commit;
  cancellation/failure joins all workers and discards incomplete preflight.
  Native targeted races passed in 3.492s/4.222s, covering association corruption,
  replay/rollback, cancellation, forged proofs, late invalid snapshot signatures
  and complete return retirement; revised native lint has zero issues.
- Repaired source 0ff5c79e1c379ae9a5b9caeaaabf12c139fa29b1 passed the full
  genuine application maximum under focused race/CPU profiling in 148.800s
  (case 147.42s), down from the earlier 198.222s focused result. Restart took
  2.003s within the unchanged five-second check. The profile sampled 229.32 CPU
  seconds; all genuine cryptographic work and final store/queue assertions
  remain. This scoped comparison does not establish concurrent-gate acceptance.
  Its raw profile was copied from the persistent workspace before cleanup.
- The full repaired gate at that tree exited 1: application maximum missed
  five-second restart again (case 111.96s, package 197.499s). Events passed in
  446.518s, including its unchanged original maximum snapshot/restart and genuine
  10,000-message acceptance; transport passed in 521.267s. All other packages
  passed/cached, but the gate correctly stopped before builds. The container
  stopped without OOM. Three failed candidate gates are retained, not acceptance.
- New readiness-failure diagnostics distinguish an already returned Run error
  from work still pending at the deadline; goroutine profile debug level one
  prints function/location data without local/argument values. Lint still has
  zero issues. At diagnostic source a9cd02fbf06f82781472a2496d2dac93b3c4f412,
  a focused GOMAXPROCS=1 race/CPU run reproduced the same readiness failure
  (case 120.89s, package 121.308s). At the deadline, Run had not returned: startup
  was blocked admitting authenticated message envelopes to the bounded verifier,
  and all four workers were inside SDK Schnorr verification. Its later store
  error followed cancellation. This reproduces CPU-sensitive startup at that
  diagnostic constraint; it does not capture the earlier concurrent gate's
  exact scheduling or prove its complete cause. The actual gate remains unchanged.
- All owned handles are terminal. Baseline, three failed gate fixtures and both
  focused profile fixtures plus the one-P diagnostic were inspected stopped
  without OOM and removed; the empty owned network was removed. Logs, source/Git
  archives, raw after/diagnostic profiles and shared caches remain under
  beacon-bundle78-* in the task temporary directory. The first diagnostic raw
  /tmp profile loss is recorded above. No broad cleanup was used.
- Before qualification, the candidate remained uncommitted. Reviewing the
  actual handover and existing ADR-073 identified a test-scope error: this new
  application fixture copied the small-store five-second helper for bulk
  authentication, a latency requirement the handover does not make. ADR-073
  already records the same correction for the genuine full-store test, whose
  authentication owner bound is one minute in HEAD. The earlier note treating
  this new fixture's proposed five-second bound as authoritative was mistaken.
- Only the new bulk integration restart now uses that established one-minute
  authentication-owner bound. Empty/small starts and stop/join stay at five
  seconds. All pre-existing five-second assertions, original Events snapshot
  maximum, genuine full-store test, gate resources/concurrency/package deadline,
  SDK checks and production timeouts are unchanged. No packet/message/return,
  restart/stability/overflow/privacy or final store assertion was removed.
  This corrects a new test deadline; it is not a production latency repair or
  evidence of universal five-second startup. Actual startup latency remains
  measured qualification work. Corrected native zero-CGO application checks
  passed in 19.581s (real encrypted-file flow 6.69s; genuine maximum 12.83s,
  restart 120.9063ms); lint has zero issues. Original Events snapshot, full-store
  and service helper files have no diff from the baseline. No unchanged retry
  or B7 milestone acceptance is claimed; the native blocker remains.
- Final corrected-fixture whole isolated gate passed at source tree
  3b38233c854b120752cbdbef2689f32f0cfbda4e: format, zero lint issues, default
  race suite (command 23.511s, application 258.839s, i18n 3.501s, discovery
  1.098s, doctor 1.688s, scripts 2.552s, demo 1.313s, landing 1.377s), version
  injection, Windows/Linux/macOS zero-CGO builds, tray and shipped-file scan.
  Unchanged packages, including Events/bundle/Links/book/transport, reused Go's
  passing cached results. This is the actual default gate result, not a claim
  that those packages executed afresh together or that native timing is fixed.
- Final fixture was inspected stopped at exit 0 without OOM and removed with
  its verified-empty internal network. All owned handles are terminal, and logs,
  source archives, profiles, tools/modules and shared caches remain. Only STATE
  and ADR evidence changed after the validated source snapshot. The original
  resources/concurrency/package deadlines, all pre-existing test bounds and
  production limits remain; the one new bulk-fixture bound is explained above.
- ADR-077 records ordering, replay, schema, proof formats and bounds. Runtime
  jobs, operator API/CLI, full browser/physical/field acceptance and broader
  milestones remain. No new service, SDK crypto/module/default/limit increase,
  milestone flag, PR, Actions, push, tag, release, publication or remote change.

### 79: Root-Owned Encrypted Offline Jobs

- Fresh whole isolated baseline passed at f1e0738. New runtime tests first failed
  on missing bundle job APIs/options. Runtime now owns asynchronous export/import,
  current status, cancellation and bounded encrypted result reads. Constructors
  and unused starts create no workspace or worker; the four equal services remain.
- One job or chunk read holds admission until joined; status polling is separate.
  The admitting request can end without abandoning root-owned work. Cancellation
  remains canceling until the worker returns. Root completion now joins jobs and
  removes owned export staging even when only its parent context is canceled.
  Worker panic data never enters status or service supervision failures.
- Actual Events/Links snapshots feed standard age encryption. Import always
  verifies the file, applies proofs before and after messages, merges the book,
  and preserves committed prefix counts on owner failure. A cached archive never
  bypasses owners. Book-only operations do not require Events. Status retains no
  passphrase, body, private name/book or input request; errors render by language.
- The dedicated private workspace is checked against configured source trees
  before creation/removal, including aliases and missing child paths. Existing
  unsafe permissions/symlink parents are refused. Only one previous result can
  coexist with current work, and 1 MiB independent result chunks share admission.
  Persisted verified cache remains separate from transient export staging.
  Configuration adapters must keep this private state tree outside source
  configuration for the root lifetime; operator/config wiring is still required.
- A real negative test exposed completed-result reads following a replaced
  workspace pathname outside its private root (0.706s failure). Reads now use
  the already-opened private parent descriptor. Another negative test exposed
  export staging surviving parent cancellation (0.960s failure); root completion
  now includes job join/cleanup before publishing its done barrier.
- Native race owner flow passed in 55.019s (case 53.80s): real encrypted message
  and signed contact transfer, stopped Events after cache publication, truthful
  partial contact progress, cached recovery after restart, duplicate nonmutation,
  and all receipt/proof returns retired. Controlled cancellation passed in 1.276s;
  final failure/path/descriptor/root-lifetime boundaries passed in 9.414s.
- Final native zero-CGO job checks passed in 8.133s (owner flow 7.07s); catalog
  argument/key checks passed in 0.039s and current-demo verification in 0.360s.
  The controlled owner gate tests cancellation/join, not fake cryptography; real
  transfer acceptance uses SDK/age and both real service owners. Native lint was
  zero after documentation and a test-only raw read changed to os.Root.
- ADR-078 records lifecycle, admission, file contracts and remaining adapters.
  The first whole gate at 5fce6d99c4410ec07e1bb19e69a04fe119d7bf3d failed:
  application exhausted the unchanged package deadline during the genuine
  maximum exchange (600.409s); Events missed its original five-second maximum
  restart (case 266.17s), then exhausted its package deadline during genuine
  full-store authentication (600.309s). Transport fairness also reached its
  existing three-minute context after partial progress (package 510.969s).
  Bundle/Links/book passed in 288.070s/135.082s/104.234s. These are failed
  results, not acceptance; the stopped exit-1/no-OOM container was removed.
- The timeout stack was in standard SDK receipt-completion preparation. Source
  inspection identified two-recipient NIP-17 preparation: return controls
  discarded the self envelope, and Send wrapped/unwrapped its own copy to recover
  metadata that was already local. A new helper retains the SDK's rumor layout
  and uses SDK NIP-59 GiftWrap once for the actual recipient. The canonical local
  record stays SDK-encrypted to self; all incoming/storage/startup checks remain.
  No cryptographic primitive, signature-result cache, SDK dependency/version,
  wire shape, tag, ID/nonce rule or timeout is changed.
- The new helper test first failed on the missing API. Focused native receipt/
  offline/SDK interoperation races passed in 2.415s. Its counting wrapper performs
  real SDK work and requires exactly one seal encryption/signing callback, no
  local self-decrypt, canonical recipient rumor/outer data, deep tag ownership and
  successful recipient SDK authentication. The unchanged genuine application
  maximum passed native race in 174.132s (case 172.15s), retaining every real
  message, full-queue, mixed-file, restart, privacy and final retirement assertion;
  its restart measured 2.999s. This is scoped functional evidence, not a
  cross-environment speed comparison or concurrent-gate acceptance. The unchanged
  Events maximum-snapshot case and final helper test passed native race in
  91.565s (cases 90.37s/0.06s), retaining the original five-second restart check.
  Revised native lint reports zero issues.
- The focused native four-source fairness run failed in 193.767s (case 193.11s),
  with seven messages delivered and one return still pending near the deadline.
  Temporary fixture-only publication tracing then completed in 185.025s (case
  183.91s; receiver exchange 182.566s). The trace changes only observations and
  was removed. This differing outcome is timing-instability evidence, not a
  fairness repair or an unchanged retry accepted as proof. The existing limits,
  fanout, queues, retry schedule, assertions and deadlines remain unchanged;
  fairness timing qualification remains open alongside the native blocker.
- The revised full isolated gate passed at source tree
  b6afb156c9b7a4f9e5e3e689b05b418c8405c8bf: formatting, zero lint issues,
  default race tests (command 22.911s, application 359.286s, Events 375.231s,
  i18n 2.262s, Links 106.486s, transport 474.197s, Sites/server 14.663s,
  dashboard 2.251s, scripts 2.154s, demo 1.264s, landing 1.315s), version
  injection, Windows/Linux/macOS zero-CGO builds, tray and shipped-file scan.
  Unchanged bundle/book/policy and other packages reused passing Go cache entries.
  This records the actual default gate, not fresh concurrent execution of every
  cached package or native timing qualification. No fairness algorithm changed.
- Baseline and revised fixtures were inspected stopped at exit 0 without OOM,
  then removed with their verified-empty internal network. All owned shell/gate
  handles are terminal; logs, source archives, modules, tools and shared caches
  remain under beacon-bundle79-*. Only STATE and ADR evidence changed after the
  validated source. Original four-CPU/six-GiB/default-concurrency/package-deadline
  resources and offline module capsule remain. No original test bound or product
  limit changed.
  No new service, dependency, milestone flag, PR, Actions, push, tag, release,
  publication or remote configuration change. Full B7/CLI/browser/field and the
  wider handover remain incomplete.

### 80: Private Operator API for Root-Owned Offline Jobs

- Fresh complete isolated baseline passed at 42fcec4. New production API test
  first failed because guest bundle metadata returned an ordinary 404 instead of
  the private operator boundary. All bundle routes now require the root's exact
  loopback capability, including GET/HEAD and malformed/unknown paths.
- Export/import/cancel POSTs use the current UI invocation's nonce, same-origin
  check and strict bounded JSON decoder, rejecting duplicate/case-alias fields.
  Admission returns 202 with a job ID; no admitting request owns worker lifetime.
  Job status and at-most-1-MiB encrypted chunk reads belong to the root and remain
  available while UI is stopped/replaced. Responses are no-store; errors render
  in the requesting language, and request secrets are absent from public status.
- Production state-backed commands bind actual Events/Contacts owners and a
  hidden private .beacon-offline tree. Source validation resolves existing
  ancestors/aliases without scanning or writing. Collection roots remain distinct
  from their child sites; missing possible site children and explicit registered
  ancestors/descendants are protected. Configuration application refuses overlap
  before changing Sites. Relative source paths retain scanner semantics.
- A meaningful startup regression failed in 0.04s: refusing the new bundle
  configuration happened after identity.key/network.json had already been written
  inside a source. Validation now runs before listener/state/identity setup.
  The unchanged refusal assertion passed native race in 1.220s (case 0.03s),
  preserving the original index.html as the sole file.
- Real production two-node API exchange passed native race in 86.132s (file
  exchange case 76.85s, private API case 7.79s). LAN was stopped and relay lists
  remained empty. Actual queued content traversed encrypted chunks/files/import,
  replay retained owner idempotency, authenticated receipt/terminal/proof files
  confirmed USB arrival and retired all pending packets. Inputs stayed unchanged;
  writing the export alone left the sender queued.
- UI replacement/source-policy native races passed in 6.731s (cases 5.37s/0.03s).
  Root reads work with UI stopped, retired nonces fail after replacement, and
  foreign origins cannot admit work. Controlled HTTP cancellation passed native
  race in 1.419s (case 0.27s), proving canceling and 409 Busy persist until the
  callback joins; it does not substitute for the real cryptographic exchange.
- Native lint initially identified two public fixture passphrases as credentials;
  narrow fixture-only explanations were added, and the controlled test request
  now uses its test context. Final native lint has zero issues.
- Complete isolated gate passed at source tree
  eb9174aedb601d0eaed6dabe901cbd238bf1597e: formatting, zero lint issues, default
  race suite (command 163.928s, application 418.387s, bundle 175.844s, Events
  419.011s, i18n 2.531s, Links 116.998s, scanner 1.133s, Sites/server 18.182s,
  UI 1.719s, dashboard 2.687s, scripts 3.442s, demo 1.314s, landing 1.389s),
  version injection, Windows/Linux/macOS zero-CGO builds, tray and shipped scan.
  Unchanged transport/book/policy and other packages reused passing Go results;
  this does not claim fresh concurrent execution or resolve native/fairness
  timing qualification. Original four-CPU/six-GiB/default scheduling, all existing
  assertions/deadlines and product resource ceilings remain unchanged.
- Baseline/final fixtures were inspected stopped at exit 0 without OOM, then
  removed with their verified-empty internal network. All owned handles are
  terminal. Logs/source archives/modules/tools/shared caches remain; artifacts
  use beacon-bundle80-*. Only STATE and ADR evidence changed after validation.
  ADR-079 records HTTP ownership and source protection. Command-line
  export/import, off-argv input and exclusive USB destination publication, UI
  file selection/upload, ephemeral-session enabling and broader B7/field proof
  remain. No CLI/milestone completion, default/SDK/limit change, PR, Actions,
  push, tag, release, publication or remote configuration change is claimed.

### 81: Encrypted Bundle CLI and Exclusive Root-Owned Output

- Fresh full isolated baseline passed at e478fd4. New CLI/destination tests first
  failed on absent command/input functions and Sources/Destination options.
  The real dispatcher now provides bundle export/import plus status/cancel,
  --state targeting and English/Banglish help. Transfer selection is explicit.
- Passphrases arrive only through --passphrase-stdin, bounded to the archive
  policy's 1024 UTF-8 bytes and used exactly, including whitespace/newlines.
  Invalid/oversized input and unsafe password options fail without echoing it.
  No passphrase argument/environment option or secure-erasure promise is added.
  Each mutation reads a fresh UI nonce and expects the actual 202 admission;
  existing seed mutations retain their original 200 response contract.
- Export/import wait for application-owned work, keep each local call at five
  seconds and return one terminal JSON status, including truthful failed counts.
  Ending the CLI does not cancel a root-owned job. Current status recovers its
  ID after disconnect; explicit cancel reports the actual canceling/terminal
  state rather than claiming the worker already joined. All metadata stays
  behind the existing exact loopback operator capability.
- Optional explicit export destinations use the existing standard age writer
  and platform exclusive publication directly in an existing trusted folder.
  Existing files are refused and caller-owned output survives root cleanup.
  Private export/chunk behavior remains available when no destination is given.
  The new Saved result means actual external publication, not device delivery.
- The root owns a copied source-configuration snapshot. Destination admission
  and configuration promotion share one bounded guard; no job queues behind a
  promotion, and active/canceling destinations stay protected until work and
  cleanup finish. Successful promotion updates the snapshot before releasing
  the guard. Source-policy filesystem checks do not hold the status mutex.
  Collection files remain distinct from potential child sites; explicit source
  trees, HTML site files, aliases and managed private storage are refused.
- Real CLI subprocess/native race acceptance passed in 233.296s (case 227.54s):
  two real state-backed nodes with LAN stopped and empty relay lists exchanged
  actual queued content, merged signed saved contacts while preserving local
  names/comparison choices, replayed a cached file idempotently, and consumed
  receipt/terminal/proof files until both complete packet snapshots were empty.
  Exact passphrase whitespace, immutable imports, overwrite refusal, truthful
  wrong-passphrase failure, current-job recovery and no stray USB fixture files
  were checked. Software file fixtures are not physical USB/phone/field proof.
- Focused native race admission/input/help/cancel checks passed (application
  2.011s, command 2.018s). Final source-promotion/destination/cancel checks passed
  in 1.568s/1.208s, including immediate Busy during a held source promotion.
  Controlled gates/UI callbacks prove lifecycle/protocol behavior; the actual
  subprocess exchange above supplies SDK/age and owner acceptance evidence.
- Lint findings were fixed without global exclusions: fixture error matching,
  test imports/parameter, ineffective reference clearing, and an unconditional
  finalization guard in place of a detached-context expression. An initial
  test-only os.Root.ReadDir typo was corrected, not counted as a product failure.
  A full catalog check exposed CLI keys in the library namespace; product keys
  moved to cli.bundle*, leaving the verifier unchanged. Catalog/demo checks
  then passed in 0.531s/0.142s. Final native lint has zero issues.
- The first whole gate at 3b95a7ecf145ee8805636be9d15fd8e3d789c577 failed.
  Command/application/bundle passed in 429.522s/570.562s/195.352s. Events missed
  its original five-second full-queue restart (case 149.04s), and both indexed
  and backfill genuine 10,000-message authentication missed their original
  one-minute owner bounds (60.10s/60.06s), followed by SQLITE_BUSY during cleanup;
  Events package 493.063s. WSS delivery's shutdown returned sql.ErrTxDone
  (case 0.51s, transport 512.857s). The unchanged HTTP/TLS rotation test observed
  the superseded leaf (case 0.05s, package 0.476s). Formatting/lint passed;
  cross-build steps were not reached. The stopped fixture exited 1 without OOM.
  These are failures, not acceptance. No original assertion, count, deadline,
  scheduling or resource limit is being weakened.
- The receive/shutdown regression first reproduced sql.ErrTxDone deterministically;
  live store errors and operation-only timeouts were correctly reported. The
  WSS client now treats errors after owner cancellation like its existing Done
  branch, without hiding live errors. All three cases, actual two-store delivery
  and unchanged hostile-input cases pass native race in 20.786s. TLS traces did
  not reproduce the failure in 50 native or 100 Linux iterations; these diagnostic
  passes do not establish repair. Local Go transport code confirms unread Body.Close
  can return before drain/idle publication. The fixture now reaches EOF first and
  explicitly checks that rotation uses a fresh connection (native race 1.622s),
  preserving the original new-leaf assertion and production TLS logic.
- The original-source scoped startup diagnostic passed in 440.652s (full-queue
  case 214.94s; maximum-store indexed/backfill 37.19s/37.74s). It does not qualify
  full-suite load. Its profiles were mistakenly placed in ephemeral /tmp and
  disappeared at stop; logs/test binary remain. A capacity-only diagnostic now
  writes profiles into the durable workspace. Four stopped baseline/final/scoped
  fixtures were inspected without OOM and removed; the profiling fixture still
  owns the internal network.
- The durable capacity-only profile passed in 206.748s (readiness 31.46s/38.26s).
  It attributes 109.14 sampled CPU seconds to the SDK signature workers across
  three starts, versus 35.54 seconds in the initialize caller, including SQL;
  message decryption is roughly 3.9 seconds. This does not qualify load latency.
  Logs, CPU/memory profiles and the test binary are retained; the inspected
  stopped profiling fixture exited 0 without OOM and was removed.
- Events now keeps only exact positive SDK signature facts in memory across a
  Service's Runs. Keys bind SDK-recomputed ID, public key and full signature;
  new/mutated/evicted packets still invoke the unchanged SDK. Lazy bounded FIFO
  capacity is MaxMessages+3*MaxQueued, with no plaintext or persisted trust.
  Current packet/recipient/record/control checks and joined validation stay in
  place; cold maximum-store startup still authenticates all 10,000 distinct
  packets. New tests first failed on the missing cache, then exact reuse,
  changed body/tags/kind/time/key/signature with a forged claimed ID, invalid
  nonretention, bounded eviction/reverification and concurrent checks passed
  native race with existing corrupt-index/backfill/recipient/cancellation cases
  (4.064s). The first revised whole gate at be7ba35abd832dd09b8490257f9f1e4cbeb0202a
  stopped at two SA4000 warnings about deliberate repeated test calls; each call
  now has an explicit result variable, preserving all assertions and ensuring
  both calls execute. No race/cross-build acceptance came from that stopped run.
  The fixture exited 1 without OOM. Changed-source gate and cleanup remain pending.
- The next whole gate at 9798b9ea687c38108bb33c64287fbf904aa4f4fc passed
  format/lint but reached the unchanged ten-minute package limit in command
  (600.810s), application (601.819s) and Events (600.496s). The active command
  case was ContactInvites after the bundle CLI exchange; application was still
  signing recipient terminal controls in its genuine maximum exchange; Events
  was inserting backfill rows. This does not qualify those packages or cold
  startup. Transport passed in 564.267s and HTTP/TLS in 1.453s, including the
  earlier shutdown/rotation corrections. Cross-build steps were not reached.
  No OOM occurred; sampled memory-limit events and approximately 151 MiB swap
  were observed, without a proven causal attribution. The stopped fixture exited
  1, was inspected, its state/log preserved, and was removed.
- The pinned local SDK signer rebuilt the same library key/public-key
  representation on every event. Its existing signing body is now extracted
  into a retained immutable library capability for KeySigner; the same Schnorr
  call/options, canonical serialization, event signatures and ephemeral NIP-59
  keys remain. Optional libsecp256k1 retains its existing fallback behavior;
  versions/dependencies are unchanged. A new golden/concurrency test first failed
  on the absent helper, then reproduced exact original SDK ID/public key/signature
  bytes and passed independent BIP-340 verification and concurrent use. Native
  race benchmark (100 operations) measured 1.032ms direct versus 0.823ms retained,
  a scoped observation rather than a whole-suite guarantee. Native identity and
  receipt/wrap/corruption/binding/cache regressions passed in 1.766s/17.120s.
  The changed-source gate result is recorded below.
- The final whole isolated gate passed at source tree
  690800b4a339563bc7eda2a2bf5c61ae773bea85: format, zero lint issues, the
  default race suite (command 417.201s, application 465.010s, bundle 181.700s,
  Events 458.067s, identity 6.117s, Links 173.480s, address book 81.603s,
  transport 480.947s, HTTP/TLS 1.187s, Sites/server 17.847s, UI 1.865s,
  dashboard 3.765s, scripts 3.826s, demo 1.440s, landing 1.618s), version
  injection, Windows/Linux/macOS zero-CGO builds, optional tray and shipped scan.
  Other unchanged packages reused passing Go results. The earlier failed runs
  remain part of the evidence; this does not establish universal latency,
  native default-scheduling acceptance, new physical/OS proof or a whole milestone.
  No original assertion/count/deadline, package schedule, four-CPU/six-GiB
  fixture, crypto primitive, SDK version, dependency or protocol ceiling changed.
- All iteration-81 fixtures were inspected stopped without OOM and removed;
  the final fixture exited 0. Its internal network was verified empty and removed.
  Every owned tool/process handle joined. Logs, source/Git/module archives,
  retained diagnostic test binaries, durable CPU/memory profiles, toolchains
  and shared caches remain (beacon-bundle81-*). Only STATE and ADR-080 evidence
  changed after the accepted source. This is one local-main CLI checkpoint.
  ADR-080 records output ownership and the exact stdin/command lifetime choices.
  Browser file controls, ephemeral-session enabling, saved copies, shelves,
  drill, native timing/OS/physical qualification and wider handover remain.
  No full CLI/milestone flag, dependency/SDK-version/limit change, PR, Actions, push,
  tag, release, publication or remote configuration change is claimed.

### 82: Private Browser Export and Bounded Encrypted Downloads

- Fresh full isolated baseline passed at local main 5ea5d91, including format,
  zero lint issues, default race (command 446.453s, application 520.118s;
  unchanged Events/other packages reused passing Go results), version injection,
  all three zero-CGO builds, optional tray and shipped scan. The fixture exited
  0 without OOM, was inspected and removed. Its internal network remains for
  this iteration's final gate; no source changes preceded that baseline.
- New protected browser-capability tests first failed with 404/503. The root
  now serves GET/HEAD /_beacon/api/bundle under the existing exact loopback
  operator boundary, reporting configured owners, current-job presence and
  original archive/chunk/passphrase limits. No request nonce, message/book data,
  file operation or filesystem access is introduced by this read. It survives
  a stopped UI and reports unavailable after root closure; private method/query,
  disabled-owner and unused-workspace checks pass native race in 1.301s, then
  1.654s with the final current-job-presence field. Existing reads share their
  unchanged JSON writer; mutations retain the UI's fresh nonce and origin checks.
- The new browser-asset test first failed on the absent module. Network now
  loads a separate offline-file script, stylesheet and English/Banglish catalog;
  Home loads no bundle controls or polling. Initial embedded dashboard/shared
  assets remain 91,545 bytes under the original 100,000-byte gate. Checkbox
  selection, exact single-line passphrase entry, phase/status recovery, explicit
  cancel and encrypted-file download use the real root API. The passphrase is
  cleared after an admission attempt and never put in browser storage. Browser
  entry refuses multiline pastes rather than silently trimming them; the CLI
  retains its already-verified exact multiline stdin support.
- Browser downloads validate every encrypted chunk's range, length and fixed
  total, using the owner's original bounds. Only a complete file becomes a
  download. UI says Download started, without claiming the browser saved it;
  completed external CLI outputs are distinguished from downloadable private
  results. No file write/download claims recipient delivery. Configured-owner
  support is distinct from later operation success; disabled/ephemeral jobs
  remain unavailable and an unprivileged browser makes no bundle API reads.
- Real native browser -> root -> actual Events/Contacts -> encrypted file ->
  actual CLI import -> recipient message proof passed. The final file was 3,561
  bytes with the age header and no known message plaintext; refresh recovered the
  admitted job, exact leading/trailing spaces survived, import left the input
  unchanged, one actual message arrived, and sender status stayed Queued before
  and after download and recipient import without a returned receipt file.
  Browser-level canceling/joined-state and malformed/complete two-chunk checks
  use controlled responses and prove UI protocol facts only. Existing Go tests
  retain actual worker/cancellation ownership proof. No physical USB/field proof.
- Both languages and light/dark themes passed four axe WCAG AA/2.2 scans at
  320px without horizontal overflow or focus/draft loss; screenshots were
  inspected. Complete native dashboard/catalog race packages passed in
  2.365s/2.457s. Review found stale operation-error detail across a language
  switch; the client now drops old-locale detail and the revised real-browser
  check passed. A mismatched development Playwright driver was replaced with
  the installed matching Python-packaged Node runtime/Chromium 140. Optional
  Terser/axe tooling remains outside the app; no production dependency changed.
- Native lint reported zero issues for the browser implementation. The whole
  isolated gate at tree 3df9b3b29423793208ec00ac62ccd1a127794e2d passed format/lint
  but application and Events exceeded the unchanged ten-minute package limit
  (601.914s/600.283s). Command passed in 590.755s and bundle in 334.543s.
  Application was exporting genuine terminal proofs during the full-queue
  exchange; Events was constructing its 10,000-row encrypted catalog fixture.
  These stacks show active work but do not establish the full timeout cause.
  No builds or whole-gate acceptance can be claimed from this run.
  The generated-demo check also failed because its copied Network script was
  stale. Demo generation now includes the new lazy module, styles and language
  tables; the sample adapter permits those local tables without admitting
  private jobs. Static-browser coverage now serves the actual lazy Network
  assets and checks visible offline-file guidance with the private form hidden.
  Internet transport passed in 535.734s. The failed container exited 1 without
  OOM, was inspected and removed; its log/state and module/cache artifacts remain.
- The retained iteration-81 capacity CPU profile includes 41.50 sampled CPU
  seconds in NIP-44 conversation-key creation. Inspection found its two-result
  btcec constructor derives and discards a public key before the shared-secret
  operation. The SDK wrapper now calls the same already-pinned secp256k1
  private-key constructor directly; btcec's PrivateKey is that exact type alias.
  Scalar checks, peer parsing, HKDF and ciphertext are unchanged. The existing
  manual ECDH x-coordinate sequence now delegates to the pinned library's exact
  GenerateSharedSecret helper. Native reference/interoperability/concurrency
  and invalid-key checks passed before this delegation in 2.709s. An initial
  100-operation comparison against the library-helper reference measured the
  revised constructor/manual ECDH at 5.156ms versus reference 2.706ms; this did
  not demonstrate a throughput improvement. After helper delegation, native
  identity/receipt/wrap/signature-cache/binding and generated-demo race checks
  passed (1.826s/4.845s/1.995s). A 1,000-operation paired native race sample
  measured the two-result-constructor/library-helper reference at 1.269ms and
  revised SDK at 0.938ms, approximately 26% less in that scoped comparison;
  this does not establish whole-gate causation or a general speed guarantee. No
  cryptographic algorithm, version, dependency, resource or deadline changed.
- The revised static demo passed the actual browser sweep: all six areas in
  both languages/themes at 320/1440px, axe AA, both static bases, sample message
  reset/site behavior and zero server API/outside requests/service workers.
  Both bundle catalogs loaded and private export forms stayed hidden.
- The revised whole gate at 54ec88a75cf4bf0714d56b5e99c6fa5bf19da61b passed
  format/lint but command/application/Events again exceeded the original
  ten-minute package limit (602.151s/601.085s/600.518s). Bundle passed in
  372.518s. Command was in the actual CLI exchange, application in the maximum
  exchange, and Events in genuine 10,000-message backfill. The SDK preparation
  improvement does not repair or explain these whole-gate timeouts.
- That run also caught a concrete terminal-admission ordering race in the
  original worker-panic/book-only test: the next export returned Busy after the
  failed status was observed. Finalization unlocked the status mutex before
  releasing source admission. It now releases that gate while still holding
  the mutex, so an observed terminal state cannot precede its own release.
  This retains nonqueuing admission and keeps active/canceling protection until
  work/source promotion joins. The original failure and a new bounded
  512-admission completed/failed/canceled regression passed native race in
  8.028s. The new loop alone also passed before repair (1.192s); it supplements
  the observed full-gate failure rather than claiming deterministic reproduction.
  Separate native race checks for root/HTTP cancellation, destination protection
  and nonqueuing source promotion passed in 1.602s, retaining their original
  blocked-worker and join assertions.
- Final complete isolated gate passed at source tree
  35ea7f92bb9022caa7457414551618bc7ef3fd38: format, zero lint issues, default
  race suite (command 286.474s, application 305.072s, Events 301.632s,
  dashboard 2.434s, demo 1.192s), version injection, Windows/Linux/macOS zero-CGO
  builds, optional tray and shipped scan. Unchanged bundle, identity, Links and
  Internet transport packages reused their passing Go cache. This is the actual
  default gate result, not fresh simultaneous execution of every large package
  or a repair claim for the two recorded timeout runs. Original test meanings,
  counts/deadlines, scheduling and four-CPU/six-GiB resources remain intact.
- Baseline, both failed candidates and final fixture were inspected and removed;
  the final exited 0 without OOM. The sole internal network was removed after
  verifying no attachments. Logs, snapshots, tooling and shared Go cache remain.
  All recorded native/browser/gate/cleanup handles are joined. Only STATE/this
  ADR changed after the validated source. Local main commit; no PR or push.
- Browser upload/
  import controls, ephemeral-session jobs, saved copies, shelves, drill and the
  wider handover/native/physical/human-language qualifications remain. No whole
  bundle-flow or milestone flag, original-bound change, PR, Actions, push, tag,
  release, publication or remote configuration change is claimed.

### 83: Expiring Internet-Path Practice Drill and Control Return Routing

- Fresh complete isolated baseline passed at local main b00c8b9: format, zero
  lint issues, default race (command 180.617s, application 197.601s, unchanged
  Events/others reused passing cache), version injection, all three zero-CGO
  builds, optional tray and shipped scan. It exited 0 without OOM, was inspected
  and removed. Its internal network was retained through the changed-source
  checks and removed after the final successful gate.
- The next explicit U1 CLI gap is network drill/lighthouse. This iteration
  implements a temporary Internet-delivery pause through real policy, root
  ownership, private API, CLI and Network controls, with automatic expiry and
  fresh observation evidence. It does not claim an OS-wide outage or enable
  another path. Saved preferences remain the base policy throughout the drill.
- New restrictive-policy/root-lifecycle tests first failed on the missing
  policy field/controller. A separate report test then failed functionally:
  the first implementation counted an answer first observed after expiry.
  Report collection now retains one bounded frame observed while paused and
  intersects it with fresh positive end observations. Initial constructor,
  request detachment, expiry, cancellation/join, bounds and report checks are
  passed native race (policy 1.053s, controller 11.185s). The controller samples
  existing evidence without adding probes; its report cannot promote an answer
  first seen after expiry into proof of in-drill availability.
- New private root/API tests first failed on the absent binding, then passed
  native race (1.181s): exact loopback operator, no-store/nosniff, HEAD, rejected
  query/origin/duration, UI-independent reads, fresh mutation nonce after UI
  replacement and joined root close. There remain exactly four services.
- Production app integration first failed because the owner was not installed.
  It then exposed a stale pause bit when false was omitted from JSON; full
  policy snapshots now explicitly carry that bit in both states. The actual
  saved-file/live-watcher test passed (1.597s): starting did not write config,
  edits during a drill stayed restricted, and stopping retained those edits.
  The fixture's initial 204-only client was corrected to the existing strict
  202/fresh-nonce job helper, without changing the product response contract.
- The CLI first failed on its absent duration/command grammar. Real production
  network drill start/status/stop and pre-state invalid-input checks passed
  native race (1.499s). Accepted jobs require 202/canonical IDs; commands read
  observed state and retain normal five-second local HTTP bounds.
- Actual approved-source TLS/WSS integration passed (27.186s): existing owned
  clients joined and released connection permits before running was reported;
  new guarded clients were refused without spending/resetting durable retry;
  automatic expiry resumed real WSS work at its original due time. This uses
  signed approvals and fixture-only local certificate/routing roots, not a live
  public relay or a claimed WAN field test. Two actual production nodes also
  committed a LAN message during an eight-second pause and reported the target's
  fresh response at automatic completion (9.885s).
- The lazy browser-asset test first failed at 404. Network script/style and
  English/Banglish catalogs now exist separately from Home. Initial complete
  dashboard/catalog native race packages passed (2.198s/2.374s).
- The actual two-app browser/CLI flow passed: explicit start/early stop, refresh
  recovery, automatic expiry, real recipient LAN delivery, confirmed report and
  unchanged configuration bytes. Controlled read responses separately prove a
  cached countdown stops claiming a pause after its remaining time elapses,
  and failed reads clear stale facts. These are UI freshness proofs, not fake
  network/worker acceptance. Guest viewers make no private drill reads.
- Both languages/themes passed four axe WCAG AA/2.2 scans at 320px with no
  overflow and preserved duration/focus. Screenshots were inspected. Review
  added the completed drill's actual duration beside its before/after evidence;
  the revised actual-browser flow and all four scans passed again. Constructors
  remain idle; core Home assets are unchanged.
- A delayed-final-report test proves the policy expires while final callback
  work still holds admission; root close joins it. A panic after restriction
  publication clears the guard, retains selected error copy and exposes no
  panic data. Final targeted native delivery/controller/API races passed in
  1.043s/16.085s/1.194s. Native lint initially required comments for exported
  errors; those comments are present and the full native lint has zero issues.
- Final full native dashboard/catalog/demo races passed (3.300s/3.921s/1.709s).
  The regenerated static demo passed all six areas in both languages/themes at
  320/1440px and axe AA, both static bases, sample reset/site behavior and zero
  server API/outside requests/service workers. Private drill controls remain
  hidden there; both actual drill catalogs load. All recorded native/browser
  handles are joined. At that point, the changed-source whole gate and final
  fixture cleanup were still pending. No whole milestone/status flag is ticked.
- A final specification review caught the technical word peer in the new report
  copy, contrary to section 8.1. It now says computer in both languages. Revised
  native dashboard/catalog/demo races passed (2.405s/2.593s/1.547s); the actual
  browser/CLI/LAN/report flow and all four 320px axe scans passed again, with
  revised screenshots inspected. This copy was kept separate from the first
  full-gate snapshot; its subsequent gate and repair evidence follows.
- The first changed-source gate passed at tree
  6fd1753ddd67e3e361055f91b87685033e1ca352 (transport race 498.307s).
  The final-copy tree c9dc2e36eeb0891fdadd87aff080b4f8e0340dbf then failed the
  existing four-source/eight-message fairness test at its original 193-second
  owner deadline. All four sources stayed ready; only four messages reached
  confirmed delivery and four recipient returns remained. The container exited
  1 without OOM and was inspected/removed; its full log is retained. No unchanged
  retry is accepted as a repair. Diagnostic publication/retention counts were
  added without changing scheduling, deadlines, counts or limits.
- The diagnostic-only native workload passed in 185.080s; that is not accepted
  as a repair of the full-gate failure. A separate real TLS/WSS regression then
  failed because a receipt consumed bytes at an unrelated approved source even
  though its authenticated parent supplied a usable arrival route.
- Control returns now first use exact committed parent-source hints, read from
  existing authenticated encrypted journal records under the current Events
  invocation. Originals retain normal fan-out. Missing, legacy/unclassified or
  inactive hints retain fan-out; a failed preferred attempt permits ordinary
  fan-out on retry. At most 512 private packet hashes are retained per Run for
  failed preference hints; exhaustion disables the optimization. No positive
  control acknowledgement is cached, and public OK still cannot retire receipts.
- Native parent/restart/legacy/wrong-parent/terminal checks passed (2.222s), and
  the actual preferred-return regression passed (initial package 2.132s).
  A refined fault fixture keeps the first source connected but drops receipt
  responses and suppresses the secondary's initial live duplicate so the test
  actually exercises preference failure. Real fallback then passed (6.108s),
  retaining the original two-second response deadline and both ready connections.
  The original four-source/eight-message workload passed in 123.550s (package
  124.707s), completing actual originals/receipts/terminals and zero leftover
  funding/sockets, within unchanged assertions, traffic windows and owner bound.
  These are focused repair proofs; final whole-gate evidence follows.
- Review caught the bounded routing lookup propagating a local attempt timeout
  as a service failure. That timeout now leaves the already-claimed control
  queued on its unchanged retry schedule; corruption still fails closed.
  The gate at tree 88dcefc38c5afad12682832932f25dc2fba61b26 was intentionally
  superseded during race tests after format/zero lint, exited 143 without OOM,
  was inspected/removed and its helper joined. It is not passing evidence.
  Revised native parent/terminal and actual preferred/fallback races passed
  (Events 1.659s, transport 6.466s).
- Final complete isolated gate passed at source tree
  7aabe49dbe64e8bba97a2de1ca3f17e8b7022258: format, zero lint issues,
  default race (command 356.860s, application 401.182s, Events 395.111s,
  Links 132.786s, Internet 460.137s, dashboard 3.176s, demo 1.366s), version
  injection, Windows/Linux/macOS zero-CGO builds, optional tray and shipped
  scan. Unchanged delivery/drill/bundle/book/identity and other packages reused
  passing Go cache. Whole gates stayed sequential with default package
  scheduling, four CPUs/six GiB and the original deadlines/counts/ceilings.
  The final container ran 14:28:28Z-14:39:52Z on 2026-11-27 and exited 0 without
  OOM; it was inspected/removed, its helper joined, and the now-empty sole
  internal network was inspected/removed. Every owned gate/native/browser handle
  is joined; logs, snapshots, screenshots and shared build cache are retained.
  Only STATE and ADR-082 changed after the accepted source tree. The native
  whole-suite stability blocker, wider coverage and publication holds stay open.
- ADR-082 records the session-only scope, five-to-600-second bounds, independent
  monotonic deadline and existing-owner evidence. No milestone/status flag is
  ticked; native stability, wider handover and publication holds remain open.

### 84: QUIC Packet Admission Before Stateless Replies

- Fresh complete isolated baseline passed at local main b6b469a: format, zero
  lint issues, default races (command 314.785s, application 343.566s, unchanged
  Events/Internet and other packages reused passing cache), version injection,
  all three zero-CGO builds, tray and shipped scan. The four-CPU/six-GiB fixture
  ran 14:43:51Z-14:50:51Z on 2026-11-27, exited 0 without OOM, was inspected/
  removed and its helper joined. The sole internal network was retained through
  verification, then inspected empty and removed after the revised gate.
- Lighthouse implementation requires guarded wider-network transport. Review
  found QUIC stateless responses can precede the existing connection gater.
  A real UDP/production-service regression first hit Windows' refusal to route
  a NIC-bound source to loopback; both destinations were corrected to owned
  local listeners. The functional regression then failed on an actual 31-byte
  version-negotiation response outside the test service's LAN-only policy.
  The allowed loopback probe answered, so this was not an inactive fixture.
- A socket adapter now applies the existing on-link predicate before QUIC sees
  incoming packets or sends responses. Ordinary, OOB and batched native paths
  are covered. Batch admission retains the SDK's original buffer-slot ownership
  and OOB/flags/address metadata; insufficient compaction storage fails closed.
  Socket options and the SDK's ECN/GSO/batching interfaces remain available.
  No cryptography, wire construction, library version, source authority,
  default address, resource limit or service count changes.
- The functional socket regression passed after the fix (package 1.578s).
  Additional native batch/pool/write-admission checks passed (1.693s), including
  all-rejected batches, unsafe compaction and allowed writes after refusals.
  Added real ordinary/OOB/batch read tests retain absolute deadlines and join
  close after rejected traffic. The first full native Links run failed the new
  batch-deadline case because x/net has no batch receive syscall on Windows;
  that is also why the pinned QUIC stack uses single-packet reads there.
  The adapter now supplies that native single-packet Windows path and preserves
  x/net batching elsewhere. Revised targeted races passed (2.485s), including
  actual IPv6 authenticated delivery, ordinary/OOB/batch deadline and close,
  and the existing TCP/QUIC reciprocal payload/persistence-ACK test.
  Revised complete native Links races passed (100.683s), including the existing
  introduction, retry/provenance, quota, cancellation, mDNS, UDP discovery and
  encrypted transport checks. Native lint then flagged an unchecked native batch
  count. A bounded malformed-reader regression reproduced an out-of-range panic;
  an earlier negative-count fixture was stopped and joined rather than left
  spinning. Batch counts now fail closed before indexing, without a lint
  exclusion. Revised targeted races passed (2.377s) and full native lint has zero
  issues. The first changed-source gate at tree
  07cd882603041fbaee6b4fb3d0c9f669893e8d1e failed the new Linux batch-deadline
  test: x/net returns count -1 with a native timeout/close error, and count
  validation incorrectly replaced it with ErrShortBuffer. The failed fixture
  exited 1 without OOM and was inspected/removed; its helper joined.
  A separate native regression reproduced that error replacement. Native errors
  now take priority when no packet was read, while impossible successful counts
  still fail closed. Revised focused races passed (2.369s). A test error-chain
  assertion was adjusted to errors.Is after errorlint feedback, without a rule
  exclusion. Final full native lint has zero issues.
- A focused Linux race run passed in 2.101s with no skips: actual IPv6 delivery,
  default stateless-response refusal, pool/OOB metadata, native timeout/close and
  malformed-count handling, plus reciprocal TCP/QUIC persistence-ACK behavior.
  The revised full gate used that exact same source tree
  70ef79ea0f67aaa8f58f39cd68bd365a9f0b8fcd and passed format, zero lint issues,
  default races (command 204.579s, application 217.897s, Links 111.375s,
  dashboard 2.515s, demo 1.249s), version injection, all three zero-CGO builds,
  optional tray and shipped scan. Unchanged Events/Internet/bundle/book and
  other packages reused passing Go cache. Default package scheduling, original
  counts/deadlines and four-CPU/six-GiB fixtures stayed unchanged and sequential.
  The final fixture ran 15:16:51Z-15:21:49Z on 2026-11-27, exited 0 without OOM,
  was inspected/removed and its helper joined. The focused fixture was also
  inspected/removed; all owned handles are joined and the empty sole internal
  network is removed. Artifacts and shared cache remain. Only STATE and ADR-083
  changed after the accepted source. Native whole-suite stability stays open.
- ADR-083 records the packet boundary and prerequisite scope. No lighthouse
  role/API/CLI, WAN dial path or milestone criterion is claimed complete.

### 85: Live Source Lifetimes For Introduced Connections

- The fresh complete isolated baseline at local main 6bab2e6 passed on
  2026-11-28: zero lint issues, default races, version injection, three zero-CGO
  targets, tray and shipped scan. The four-CPU/six-GiB fixture exited 0 without
  OOM, was inspected/removed and its helper joined. Work was then explicitly
  paused with the source change uncommitted and resumed on 2026-12-02.
- A real TCP/QUIC regression reproduced established connections surviving their
  source book's closure. An initial receiver callback rejected the probe payload;
  after correcting that fixture, both transports failed specifically on source
  retirement. The transport now rechecks the current encrypted source and durable
  retry at actual dial admission, claims each exact signed address once across
  receipt copies, and binds the resulting connection to that live source.
- Committed record replacements, including offline merge, revoke bounded
  per-record epochs. Replays and older records preserve current authority.
  Approved seeds retain their separate live approval epochs. Book/Contacts owner
  cancellation and expiry retire connections without retaining a store-operation
  slot. Connection Close/CloseWithError preserve backend results/codes and join
  concurrent retirement before resource ownership is released. Constructors
  remain free of I/O; no crypto, library, protocol or resource ceiling changes.
- A second regression reproduced book-lock waits extending both the ten-second
  retry-admission window and source expiry. Monotonic elapsed operation time now
  counts against both. The first broader native run failed the original
  10,000-tick routing check (one backend call for six reservations) because its
  advanced scheduler clock and the new source clock differed. Source checks now
  share that fixture clock; production still uses time.Now. Counts, expiry,
  restart, provenance and backoff assertions remain unchanged.
- Revised focused races passed (Links 14.732s, address book 5.048s), including
  the store-wait regression and existing Contacts-run lease shutdown check.
  Broader native races passed (Links 123.383s, address book 70.934s), including
  real TCP/QUIC closure after record refresh, offline refresh, seed withdrawal,
  owner cancellation and book closure, with successful payload/ACK first.
  Controlled cleanup checks cover error codes, concurrent Close/revocation,
  repeated close and refused new streams. Full native lint has zero issues
  after correcting two context-argument ordering diagnostics without exclusions.
- Frozen source dc4caf0e849090c9fdc16bca493ab28d9a19bd7b passed the complete
  isolated gate: format, zero lint issues, default races (command 264.239s,
  application 272.693s, Events 265.344s, Links 112.836s, book 81.106s,
  Internet 435.443s), injection, Windows/Linux/macOS zero-CGO builds, tray and
  shipped scan. Unchanged packages reused passing Go cache. The sequential
  four-CPU/six-GiB fixture used the original counts/deadlines and reaping init,
  ran 07:00:48Z-07:12:55Z on 2026-12-02, exited 0 without OOM, was inspected/
  removed and its helper joined. The empty sole internal network was removed;
  logs, source archives and shared cache remain. The verification snapshot had
  no unstaged changes. Only STATE and ADR-084 changed after the frozen source.
- ADR-084 records this prerequisite. LAN-only scope remains enforced; WAN
  destination/byte admission, delivery-family classification, session consent,
  lighthouse roles/services/CLI and native whole-suite stability remain open.
  No milestone criterion, publication or release is claimed complete.

### 86: Guarded Direct WAN Delivery

- The clean 27e2089 baseline passed the complete isolated gate on 2026-12-02,
  07:15:46Z-07:19:53Z, with exit 0 and no OOM. The owned baseline container
  was inspected/removed and its helper joined. Evidence remains in the temporary
  `beacon-wan86-baseline.log` and `beacon-wan86-baseline-state.json` artifacts.
- The transport now admits exact signed-record/approved-seed WAN addresses
  against the same encrypted destination ledger used by WSS. TCP/QUIC share
  the root byte allowance and ordinary connection ceiling. Inbound wider routes
  additionally require a current-session contact action, exact authenticated
  identity, signed source IP and live source lease. This is direct transport
  work, not implemented lighthouse, mapping or relay services.
- Production message dispatch/receive now retain the actual connection family.
  One Internet lane combines the direct peer and WSS adapters, reports the
  first device proof, and joins both. Ordinary public acceptance stays distinct
  from device acknowledgement. Live path counts distinguish LAN from Internet.
- Direct Internet scopes have their own aggregate counter inside the existing
  32-slot budget; WSS retains its independent four-source cap. The drill reads
  both owners and signals Links cleanup without doing I/O in its callback.
  Cancellation interrupts pending dial/byte waits before native cleanup joins.
  Real TCP/QUIC checks retire each node's WAN scopes while a LAN peer still
  receives payloads. A stopped UDP endpoint cannot promise immediate remote
  retirement; each fixture now checks its own node's policy cleanup.
- A failing TCP option test reproduced the SDK wrapper hiding keepalive/linger
  methods. The custom dialer now preserves the native socket until the SDK's
  Upgrade boundary; the guard wraps it before Noise/multiplexing bytes.
- The broader native race run passed Events (384.425s), address book (109.882s),
  policy (1.405s) and drill (18.633s). Links failed the existing five-second
  accepted-contact delivery check; its exact host timing cause remains open.
  A new regression separately reproduced WAN source work in LAN-only routing;
  that work is now skipped. Original timing bounds/meaning stay intact, with
  bounded failure diagnostics for offer/receive phases. Command tests also
  exposed the old one-receipt fixture assumption: family-aware direct receive
  now produces a Beacon proof. The updated real two-app check requires both
  Beacon and later Internet proofs and preserves the original first-confirmation
  timestamp and exact Beacon proof, rather than discarding either receipt.
- Final focused native races passed Links (10.769s), policy (1.069s), drill
  (1.206s), command (7.775s); the complete i18n package passed (1.841s).
  Full native lint reports zero issues after fixing three diagnostics without
  exclusions. No unchanged retry establishes native whole-suite stability.
- Follow-up found that new authenticated connections did not wake queued Events
  work before its four-second periodic fallback. A real two-store regression
  failed within its independent one-second wake bound before Run consumed the
  new bounded hint channel. Links now emits once per observed connection;
  repeated streams do not rearm it, and a returning connection emits again.
  Events alone moves matching queued, zero-failure work forward. Other
  recipients, failure backoff, message identity, policy and transport/source
  admission remain unchanged; ending the hint source preserves later delivery.
  The production root and real contact-routing fixture use the same wiring.
- The unchanged five-second contact check now passes in a broader default-
  scheduled native race run: Links 119.909s, book 64.238s, policy 1.085s,
  Events 264.070s, drill 16.214s and command 226.832s, exit 0. Command:
  `go test -race ./internal/links ./internal/links/addressbook ./internal/links/policy ./internal/events ./internal/app/drill ./cmd/beacon -count=1`.
  Output is retained in `beacon-wan86-availability-native1.log`. This repairs
  the missing wake and supplies affected-package evidence, not unqualified
  acceptance of the whole native repository gate.
- Real TCP/QUIC tests reproduced approved WAN seeds never being scheduled.
  Seed routing now uses the same admitted route predicate as signed records.
  Its actual automatic dial preserves curator provenance, charges the shared
  destination ledger, confers no human trust or invented subject record, and
  retires the native socket when the approved list is disabled.
- A Linux native-socket regression reproduced a partially funded GSO batch
  dropping all segments. Whole funded batches retain SDK/native GSO. A batch
  that cannot be wholly funded now admits complete individual segments with
  unchanged control metadata, while unfunded datagrams remain UDP loss. Real
  receives verify payload boundaries, TTL 42 and exact shared byte counts;
  revoked sources cannot send. The initial TTL fixture was corrected after
  inspecting x/net: ControlMessage.Marshal does not emit IP_TTL; it now supplies
  the standard kernel message and retains the same TTL assertion. Truncated
  ancillary headers also failed first and are now refused before source/I/O.
- All three native UDP read entry points and both write entry points now have
  real allowance-exhaustion/revocation checks with continuing LAN traffic.
  The expanded isolated Linux checks (QUIC metadata/bytes, actual approved and
  subject-signed WAN routes, and connection hints) passed in 7.306s. Four-CPU/
  six-GiB containers were inspected for terminal exit/no OOM, removed, and all
  helpers joined. Logs, source archives and state JSON remain; the network is
  empty. Latest native focused races passed Events 2.212s, Links 5.950s and
  command 4.278s; full native lint is clean with no exclusions.
- The routed production application lab now passes with two actual roots on
  distinct private IPv4 subnets, signed invite acceptance, an initially queued
  message, Internet delivery/zero LAN peers, and a second queued message delivered
  after automatic five-second drill recovery. Both stores have the same two IDs;
  known plaintext is absent from database/WAL bytes and config is unchanged.
  Opaque geography stays Unknown. First lab attempts failed topology preflight;
  the fixture now removes only owned-namespace defaults, installs explicit private
  routes and disables Docker masquerading. No host networking changes or ports.
  app3 passed 11:05:17Z-11:06:40Z; all four containers exited 0/no OOM and their
  exact containers, empty networks and private volumes were inspected/removed.
  Public result/log/inspection artifacts remain under beacon-wan86-app3.
- Unknown-scope report observations first reproduced the browser hiding the
  completed report. The lazy parser now accepts the valid empty scope; other
  invalid scopes remain rejected. The real drill browser passed both languages/
  themes, 320 px, four axe scans and unchanged configuration, with actual LAN
  recipient/recovery and the additional controlled unknown-scope report.
- Acceptance and sending now explain session connection permission inline in
  both languages and CLI help. A new SSR regression failed before disclosure.
  A new Contacts object cannot inherit saved incoming permission; same-object
  service restarts retain it, and reacceptance grants it again without changing
  human trust. Focused native UI/i18n/Contacts tests passed, including the original
  embedded-asset budget. Actual two-node QR PNG decoding, private acceptance and
  independent safety comparison passed with draft/focus checks; People and composer
  passed eight axe scans across both languages/themes at 320 px. Screenshots were
  inspected. The decoder initially used the extension directory instead of its
  parent package root; correcting only the fixture environment fixed DLL loading.
- An idle-connection regression failed TCP and QUIC when old display timestamps
  blocked sends on still-live authenticated connections. Display/reach expiry is
  unchanged, but actual sends and the existing periodic evidence worker can now
  obtain fresh responses on an existing source-bound connection. Neither dials,
  spends another destination nor extends the source lease. Focused native races
  passed in 8.550s, requiring actual payload/ACK, fresh family evidence and no
  source-count change after expiring the displayed evidence.
- Real incomplete TCP pressure shares two remaining startup slots while two
  independent WSS owners retain theirs. Eight native clients send no handshake;
  no peer/delivery evidence is created. With clients still open, Links cancellation
  joins within the unchanged five-second helper bound, drains its socket registry
  and pending bytes, and preserves the other owner's slots. Native race check
  passed in 1.394s. Full native lint reports zero issues. Maximum hostile-load
  fairness and complete native repository timing acceptance remain separate.
- ADR-085 records the completed direct transport change and its remaining scope.
  No whole milestone, PR, push, tag, release or publication is claimed.
- The latest production lab app4 also passed after the idle fix and stricter
  terminal cleanup checks, 11:46:41Z-11:47:30Z; all four containers exited 0/no
  OOM and were removed with their exact networks/private volumes. Its public
  results/logs/inspection remain under beacon-wan86-app4.
- The first candidate tree 62a33cc881d1fa5fa5d1da6b2aab2cf699dd3a71 failed
  the unchanged SMS offline-contact assertion: Internet-only mode kept the host
  running, but LAN admission still allowed an unsolicited Beacon introduction.
  A new real TCP/QUIC regression independently failed both protocols. Incoming,
  secured and upgraded LAN admission now check the existing Beacon-family policy.
  The original SMS assertion remains; signed WAN tests additionally require an
  Internet-only receiver to accept actual permitted payloads. No acceptance or
  unchanged retry is claimed for the failed gate.
- The first gate also detected stale generated demo assets after the permission
  and report changes. Regenerated through the existing demo command; its unchanged
  current-assets test now passes. The full failed run ended 12:01:50Z with exit 1,
  no OOM; its terminal inspection/log/source archives remain, and its container
  was removed after joining. It passed the remaining race packages, including
  app 315.829s, Events 301.896s, Links 133.589s, book 51.470s and Internet 480.716s.
  With the policy correction, focused native races passed Links 13.834s and
  command 15.024s, including the original SMS, contact-store and stopped-Sites
  checks. Full native lint is clean; the rebuilt live contacts/composer browser
  again passed QR decoding, persistence, privacy, focus and eight axe scans.
- Corrected frozen source 255fb11d1a7f2714eab0c9b67d80ae41b5874961 passed the
  unchanged complete isolated gate: format, zero lint issues, default races
  (command 509.467s, app 539.844s, Links 205.170s, server 45.400s, dashboard
  3.981s, demo 1.569s; unchanged packages reused passing cache), injection,
  Windows/Linux/macOS zero-CGO builds, tray and shipped scan. The reaping fixture
  retained four CPUs/six GiB, original scheduling/counts/deadlines, and ran
  12:03:30Z-12:14:44Z with exit 0/no OOM. Its terminal inspection/log/archives
  remain in beacon-wan86-gate2 artifacts. The helper joined, container was removed,
  and the verified-empty sole internal network was removed. The source index had
  no unstaged changes and matched the frozen tree; only STATE and ADR-085 changed
  afterward. Local main commit only. Native whole-repository timing stability,
  maximum hostile-load fairness, lighthouse/NAT/relay/mailbox roles and the full
  handover remain open; no milestone checkbox or publication status is promoted.
  Docker was found stopped, restarted, and verified available; the owned
  `beacon-wan85-lan` network is empty. No validation container remains running.

### 87: Session-Enabled Rendezvous Lighthouse

- The clean local main 4d9f23f baseline passed the complete isolated gate on
  2026-12-02, 12:18:44Z-12:26:27Z, exit 0/no OOM. Its helper joined, terminal
  inspection/log/source archives remain under beacon-wan87-baseline, and its
  container was removed. The owned beacon-wan87-lan internal network is empty.
- New failing-first consent/capacity tests preceded the session owner and shared
  policy changes. Only specifically confirmed rendezvous permission is accepted;
  other roles remain unavailable. The permission is independent of a command's
  short context, is not restored in a new app, and its exact epoch is revoked on
  stop/close. Coalesced notifications perform no transport work. The actual Run
  owns the 512-slot profile through cleanup, inside the same pool as WSS's four
  slots. Revocation prevents new admission above the ordinary 32 even while old
  native ownership is draining. Native session and policy races pass.
- A new local-publication regression preceded the role-aware publisher. The
  current rendezvous role produces a signed newer self record; normal publication
  after reopening withdraws the role without restoring permission. Unsupported
  local roles are refused. Existing signature, encryption, issue high-water and
  publication timing semantics remain. Focused native races passed in 1.714s.
- Uncommitted transport/exchange code now admits explicitly enabled public
  rendezvous TCP/QUIC ingress with the existing shared byte, startup, request,
  peer and connection guards. Personal-message reception still requires its
  separate source/session authority. Ordinary nodes serve no WAN directory;
  clients query only a current authentic rendezvous introduction. Native role
  ownership revokes accepted and pending work, and its resource profile is held
  until actual Run cleanup. There is no new cryptography, fifth service, default
  public endpoint, port mapping, AutoNAT, relay or mailbox implementation.
- The new actual three-node WAN test initially exposed the old second listener
  filter excluding owned WAN publication; the same session-checked owned-address
  predicate now controls both publication boundaries. Its next registration
  failure was fixture ordering: direct Book.Import after the first empty router
  tick has no Contacts update channel. Importing the signed introduction before
  the client Run exercises the real initial automatic scheduler without changing
  deadlines. The completed native TCP/QUIC check passed in 3.208s: registration,
  discovery of the first client's authentic record by a second client, no human
  trust or implicit private-message reception, revoked native WAN sockets and
  role withdrawal, and joined capacity restoration. Full affected native races
  passed: Links 128.352s, book 66.689s, policy 1.133s and session 1.156s. Their
  helper joined; output remains in beacon-lighthouse87-native1.log.
- Root/API/CLI now own the role epoch and joined Links transport restart without
  adding a service or saving exposure configuration. The strict private API
  requires exact role and confirmation, origin/CSRF and operator capability;
  GET/HEAD metadata stays private. Actual CLI start/stop and the live signed QR
  role publication pass. The drill observes only the held 32/512 profile while
  retaining WSS's four-slot ceiling.
- The lazy Network card now exposes specific session consent, actual readiness,
  WAN policy and draining/ordinary capacity in English/Banglish and both themes.
  Actual browser/CLI verification passed with eight axe scans, 320px layout,
  draft/focus retention, no guest metadata fetch, unchanged saved role config,
  Internet-only LAN refusal with WAN host retained, cautious mode and outage.
  Evidence: beacon-lighthouse87-network-final.log and eight captured screenshots;
  all four lighthouse language/theme captures were visually inspected. The earlier
  stale mode wait now waits for actual WAN readiness
  inside its original ten-second bound, rather than observing restart mid-state.
- Anonymous public TCP pressure shares the two startup slots left by two WSS
  owners. Permission revocation interrupts real pending native reads before Run
  stops, settles byte tickets, and never revives the old scope on re-enable.
  Native SDK scopes exercise four WSS plus 508 direct slots, refuse a 513th and
  retain the original 64-stream/32MiB ceilings. Focused native race check passed
  in 1.576s (beacon-lighthouse87-pressure1.log).
- The first three-subnet production lab proved A's registration and C's new
  record import through B. Its stop check incorrectly required all WAN sockets
  to remain zero after the old role host joined; ordinary signed-record routes
  had already reconnected under the restored 32-slot profile. Exit/OOM inspection
  and exact cleanup completed; failure evidence remains in
  beacon-wan87-rendezvous1. The corrected lab checks joined profile restoration
  plus an authentic role withdrawal verified by both clients.
- That reciprocal-connection observation prompted a new actual TCP/QUIC security
  regression. Both initially accepted private payloads on an automatically
  opened signed-record socket without a contact choice. Receiving now requires
  current-session contact/Send authority, or the existing explicit seed approval;
  source-bound directory connectivity alone is insufficient. The same live
  connection accepts a payload after the current choice is granted. Red evidence
  is beacon-lighthouse87-reception-red.log; the combined native regression,
  original approved-seed/direct WAN and role/pressure checks passed in 9.185s
  (beacon-lighthouse87-reception-green1.log).
- The second lab run failed a fixture shape check: People returns a snapshot
  with an empty contacts array, not an array at the root. The assertion now
  checks that field. Failed endpoint states were inspected/no OOM, stopped and
  removed; beacon-wan87-rendezvous2 retains the failure/cleanup evidence.
- Frozen source a87260d4dfce6ea754a19c358b6418190bf87479 passed both production
  routed scenarios. beacon-wan87-rendezvous3 proves actual role publication,
  registration/discovery, no client-to-client route, no private message or saved
  contact on B, joined 512-to-32 restoration and authentic withdrawal accepted
  by both clients. B imported two records and C imported A's record through B.
  beacon-wan87-direct1 preserves the original two-app encrypted delivery, unknown
  geography, Internet drill, automatic recovery, exact IDs/deduplication and
  durable plaintext absence. All nine builder/router/endpoint containers exited
  0/no OOM, were inspected and removed; the sequential helper joined.
- Regenerated the labelled static demo with current lazy assets and scoped copy.
  Full native lint passed with zero issues after renaming one test-local builtin
  alias (beacon-lighthouse87-final-lint2.log). No lint rule/exclusion was changed.
- The complete unchanged isolated gate passed against that frozen source on
  2026-12-02, 13:55:39Z-14:09:30Z, exit 0/no OOM: formatting, zero lint issues,
  default go test -race ./..., injection, Windows/Linux/macOS zero-CGO builds,
  tray and shipped scan. Command passed in 278.409s, app 312.348s, Events 300.758s,
  Links 140.710s, book 47.355s, Internet 446.951s, drill 16.298s and dashboard
  2.629s; unchanged packages reused their passing cache. Original four-CPU/six-GiB,
  init/reaping, counts, deadlines and scheduling were preserved. The helper
  joined, terminal inspection was retained, the container was removed and its
  verified-empty internal network removed. Artifacts retain the
  beacon-wan87-candidate prefix. ADR-086 records actual scope/remaining roles;
  only STATE/ADR edits followed the source freeze. This is one scoped local-main
  checkpoint, not a full milestone, native whole-suite or later-role acceptance.

### In progress 88: Guarded Address Observation (not accepted)

- Previous turn made progress: iteration 87 was committed locally as fd0ea3b,
  with a clean worktree and complete isolated gate. The clean fd0ea3b baseline
  passed the same complete gate again on 2026-12-02, 14:12:51Z-14:17:26Z, exit
  0/no OOM, original four-CPU/six-GiB/init/default scheduling. The helper joined,
  terminal inspection was retained under beacon-lighthouse88-baseline, and its
  container was removed. The beacon-lighthouse88-lan internal network is empty.
- Next feature remains full address observation through standard Identify and
  AutoNAT v2, not a substitute custom probe. Read the pinned SDK's actual client,
  server and options. Its server calls a separate host's Connect/NewStream for a
  genuine callback, so enabling it unwrapped would bypass Beacon provenance and
  shared admission. Its amplification guard can request 30-100KB for a different
  IP; this adapter instead refuses any callback IP other than the authenticated
  requester IP and requires the exact current subject-signed address.
- Failing-first session tests now require separate observation/rendezvous consent,
  preserve an already chosen role when another is explicitly enabled, allow
  withdrawing just one role, clone returned role sets and revoke old shared
  native epochs. Grant.Has checks the specific role. The existing native
  rendezvous predicate now checks that role, so a mere observation choice cannot
  implicitly expose the directory. Session/policy races passed in 1.113s/1.083s.
- Failing-first bounded lookup tests preceded Book.Record and Contacts.Record.
  One callback reads/decrypts/verifies only its current requested signed subject,
  with canonical keys, expiry/corruption/cancellation/close checks and independent
  returned bytes. No names/trust mutate. A corrupt unrelated row demonstrates
  that the callback does not enumerate/decrypt the whole directory. Green native
  race evidence: beacon-lighthouse88-lookup-green.log (1.332s).
- New observationDialer is the production transport adapter for the maintained
  AutoNAT server, now installed by Run. It has no listener or resolver and
  shares the primary SDK resource manager and root socket/destination/traffic
  policy. Its independent bounded peerstore prevents callback cleanup from
  erasing primary-host addresses; borrowed manager Close cannot close the main
  manager. Exactly one admitted signed request can authorize a callback; only
  its recorded addresses on the authenticated source IP pass CanDial. Connect
  durably reserves the current signed source and uses the existing guarded
  native TCP/QUIC path. NewStream allows only the SDK callback protocol on an
  existing connection. Actual read-back ACK bytes qualify retry success, not
  mere socket connection. Close is idempotent and retires child ownership.
- Real maintained AutoNAT client/server tests exercise both TCP and QUIC callback
  connections, accepted exact signed addresses and rejected unsigned ports,
  source counters, shared destination/byte admission and continued primary-host
  usability after child Close. Private fixture addresses are explicitly allowed
  only by the test SDK options; this is not public Internet or NAT field proof.
- First native protocol run failed QUIC's unsigned-address response: inner
  cleanup cancelled the watched context after the SDK queued a successful Close,
  allowing a late Reset to discard the response. Cleanup now stops that watch
  before cancellation. The changed test passed all four cases three times in
  6.157s (beacon-lighthouse88-autonat2.log), without deadline/assertion changes.
- A new old-host regression then proved that reading the latest Session grant
  could lend a new permission to an unjoined former host. Construction now uses
  the actual native scope's captured grant/public context. Red evidence is
  beacon-lighthouse88-epoch-red.log; combined focused native races passed in
  2.934s/1.099s/1.409s (beacon-lighthouse88-epoch-green.log).
- Full affected native races passed: Links 134.599s, book 76.189s, session 1.123s
  and policy 1.091s (beacon-lighthouse88-native1.log). Subsequent child-peerstore
  bounds/idempotent-close changes passed fresh native SDK/epoch checks in 2.873s
  (beacon-lighthouse88-autonat3.log). Full native lint is zero issues after using
  errors.Is in the test (beacon-lighthouse88-lint2.log), with no rule exclusion.
- Run now owns the actual SDK, bounded Identify subscription, one client worker,
  separate callback host and shutdown join before the primary manager closes.
  Only a live signed/approved observation source can supply an Identify claim or
  receive a check request. Unverified observed addresses stay distinct from the
  standard SDK's nonce-validated callback result. Callback allowance names one
  server identity/IP and one probe/source lifetime, never a personal contact.
  Listener changes recompute the owned candidates; revocation and expiry clear
  current positive evidence. Geographic reach remains unknown.
- Observation publications/routing use the actual installed role. Observation-
  only WAN registration serves self only, never another client's record. Shared
  native callback provenance counters now appear in the root snapshot. The
  private API/CLI/UI support specifically confirmed independent roles and
  withdrawing one while retaining the other. Both languages/themes, consent
  draft/focus, private guest metadata and 512/32 cleanup are covered by the
  extended real browser check (beacon-lighthouse88-browser1.log).
- Production routed lab observation2 failed on C after A's actual success.
  Observation3 added bounded public transition evidence and SDK daemon logs;
  its callback connected but Identify timed out. Observation4's diagnostic-only
  pass used 58,399/59,000 server bytes and is not evidence of a repaired failure.
  A failing-first Contacts-owner regression then showed duplicate registration
  of the same signed self record by the exchange worker and address-check owner.
  Exchanges now share a bounded in-flight/completed entry for the same live
  connection, publication revision and cursor during the existing 15-second
  refresh interval. New revisions, source withdrawal, closed connections and
  expired entries cannot borrow it; request and byte quotas remain unchanged.
- Changed source 11d3a8a50f5ac34e91bba7b458f998ccb1d21572 passed production
  observation5: both clients verified their actual addresses, learned no other
  client record, retained unknown geography and verified the signed withdrawal.
  B restored 32 slots without saving consent; callback completion used 53,834
  shared bytes. Each endpoint exited zero/no OOM; all owned objects were removed.
  The lab uses only owned isolated public-looking prefixes so the production SDK
  filter runs unchanged, not test SDK allowances or external Internet/NAT proof.
- Added exact identity/IP, overlap, WAN pause and revoked callback checks, real
  Contacts ownership with two clients/both transports, duplicate-registration
  rejection and actual changed-listener/publication regression. Fresh combined
  focused native races passed in Links 10.116s, dashboard 1.152s and command
  2.984s (beacon-lighthouse88-focused3.log). Earlier failures and diagnostic runs
  remain retained. No test deadlines, scheduling, counts or limits were weakened.
- At that point, still required: fresh full lint, refreshed browser/screenshots, production
  direct/rendezvous regressions and final-source observation proof, unchanged
  complete candidate gate and ADR-087. The complete milestone/field acceptance
  remained open. That intermediate WIP was uncommitted at fd0ea3b. Preserve the hold
  on PRs, Actions, pushes, tags, releases and publication.
- Further acceptance work kept the failure boundary explicit. Frozen source
  b53b9cf392371904d85df893e3294c6d8930e6c8 failed the unchanged observation6
  burst: callback connected, Identify timed out, and shared usage reached
  58,978/59,000 bytes. Coalescing is a real reduction, not a complete burst fix.
  All endpoint failures/no-OOM inspections were retained; the helper joined and
  removed every owned object. Later scenarios in that serial command did not run.
- Tightened source selection to the exact Identify/request connection rather
  than any outgoing source for that peer ID. Multiple server addresses cannot
  borrow each other's IP or lifetime. Native source/Contacts/changed-publication
  races passed in 4.719s (beacon-lighthouse88-exact-source.log). Cached responses
  now also reject canceled callers. Fresh whole lint is zero issues
  (beacon-lighthouse88-lint6.log).
- Separate observation-paced recovery evidence retains the original burst
  scenario and its failure, the 120-second endpoint deadline and every assertion.
  C is introduced after A's check plus the existing conservative byte window.
  Frozen source 7e18bca58f8b6211fd587f6270355091f0911e44 passed
  beacon-wan88-recovery1: A checked at 1796227064, C at 1796227129, both current
  addresses verified, no directory/private-message leak, unknown geography,
  signed withdrawal and 32-slot restoration. The earlier positive can expire
  before withdrawal; C's fresh positive exercises actual withdrawal. This is
  recovery proof, not a repair or qualification of burst throughput. The SDK's
  two-minute per-observer throttle remains unchanged.
- The same recovery source passed the actual production rendezvous2 and direct2
  regressions. All builders/endpoints/routers exited zero without OOM, were
  inspected and removed; helpers joined and all owned networks were empty before
  removal. No host port, external route, publication or remote action was used.
  Browser2 passed all eight language/theme axe scans;
  one screenshot retained the axe skip-link focus overlay, so screenshot focus
  is being moved to a real role control for a fresh capture. Product CSS was not
  changed to hide that artifact. ADR-087 now records the implementation and
  explicitly open burst/final acceptance, not whole B5 completion.
- Browser3 passed the fresh compiled implementation. The cropped capture could
  still include Chrome's off-viewport fixed skip link when it scrolled a tall
  card. Browser4 instead captures the whole Network page from scroll zero, with
  a real role control focused. Its complete eight-scan/action/config/guest check
  passed, and the 320px Banglish/light image was inspected without that overlay.
  Corrected the Network record-limit copy in both languages to distinguish
  sharing others' records (rendezvous) from serving self only (observation), then
  regenerated embedded UI assets and the labelled demo. The complete candidate
  gate and burst qualification were still open at that point.
- Frozen source 781b863c7e8c554f4a953d0ba5aa9d439d225b54 passed formatting,
  zero-issue lint and completed full races for Commands (355.623s), app
  (397.436s), Events (382.531s), Links (178.436s), book (54.762s), drill
  (16.310s), bundle, identity, invite, i18n and discovery before the owner asked
  for smoke checks only. The still-running full gate was stopped immediately,
  not retried: exit 143/no OOM, 16:06:39Z-16:15:31Z. Its helper joined; terminal
  inspection is beacon-lighthouse88-gate1-final.json. The exact container and
  verified empty owned network were removed. This is not a complete gate pass.
- The Run/API/CLI/UI implementation is retained as a local main checkpoint with
  ADR-087 and its focused smoke evidence. Burst-budget qualification, native
  whole-suite stability and full B5/field acceptance remain open. The temporary
  packet-trace helper was prepared but not run; no new extensive diagnostic lab
  is authorized under the current smoke-only policy. No PR, push, Actions, tag,
  release, publication or remote configuration change was made.

### 89: Address Check Candidate Scheduling (smoke checked)

- Previous goal turn committed the observation implementation locally on main as
  a1d663c. The whole milestone and burst/pressure qualification remain open.
- Inspection of the pinned SDK confirms that one call chooses the first usable
  requested address and throttles that observer for two minutes. Native listener
  enumeration provided no stable protocol preference, and the former worker
  discarded fallback progress between calls.
- Candidates now have deterministic QUIC-first order, deduplication and the same
  four-address cap, retaining a TCP candidate when available. A Run-owned plan
  advances after a failed admitted callback, preserves a successful address and
  resets for a replacement connection or changed candidate set. No-peer/throttle
  results do not advance it. Revoked/canceled source work cannot update it. The
  SDK still owns the protocol, nonce and throttle; no extra request or dial is
  introduced, and source, resource, traffic and destination limits are unchanged.
- Minimal smoke only: scheduler preference/fallback/cap/reset cases and the real
  automatic standard AutoNAT client on TCP and QUIC passed. Structured output
  confirms both protocol cases ran, not skipped: 0.14s TCP, 0.16s QUIC, 0.35s
  package total (beacon-observation89-smoke.jsonl). No full gate, broad race run,
  browser matrix or packet-trace fixture was launched. Burst qualification and
  physical/NAT/field acceptance remain unverified. Local main only; no remote
  action, PR, push, Actions, tag, release or publication.

### 90: Session-Enabled Circuit Relay Serving (smoke checked)

- Previous implementation checkpoint is local main c93cd40. Read the pinned
  circuit-relay v2 server, resource, ACL, proxy, reservation and metric APIs.
  The actual SDK opens STOP only with WithNoDial, and its proxy workers outlive
  the synchronous HOP handler. Those lifetimes are handled separately.
- Run now installs the standard relay server only for captured, specifically
  confirmed relay permission. Ordinary Runs install no HOP handler. A readiness
  flag controls publication/admission; old native hosts cannot borrow a new
  session grant. Relay, observation and rendezvous can be enabled/withdrawn
  independently, with canonical three-role publications and the shared profile.
- The server adds no listener or dialer. Existing native connections, current
  path policy and the exact epoch gate reservations and forwarding. STOP opens
  only on existing authorized connections; stream I/O rechecks policy. Owned
  proxy streams survive the short control context but reset on withdrawal, and
  shutdown retires them before releasing the main host/resource manager.
- Explicit SDK limits are 512 reservations, 8/IP, SDK 32/ASN, one-hour expiry,
  four circuits/peer, two minutes and 128 KiB per direction per circuit, with
  2 KiB buffers. Existing shared streams/requests/memory/socket-byte/destination
  limits are unchanged. Aggregate private snapshots report installed readiness,
  reservation/circuit counts, SDK payload counters and limits, not message
  delivery or geography. SDK ASN lookup is local embedded data, not an online
  service. Non-directory roles still serve only self over WAN.
- Native forwarding smoke passed after the final cleanup changes in 0.195s
  (beacon-relay90-native-final.log): real maintained clients, signed reservation
  voucher and limits, an actual limited relayed connection, payload round trip,
  no contact/private receive, withdrawal reset without a timeout false-positive,
  and refusal to borrow a later epoch. This is TCP/loopback evidence only.
- Actual three-role CLI/root smoke passed in 0.923s; API consent validation in
  0.048s; session consent smoke in 0.030s (beacon-relay90-actions-smoke.log).
  Unsupported-role cases now use still-unimplemented roles instead of relay;
  signature, duplicate/aliased field and consent assertions remain intact.
- Added the relay section and live limits to the lazy Network card, both
  catalogs and CLI help; regenerated UI/demo assets. The dedicated single-flow
  lighthouse.smoke.browser.cjs passed fresh consent, service activation, stated
  limits, 320px layout, stop/32-slot restoration and unchanged saved config
  (beacon-relay90-ui-smoke.log). Its English/dark image was inspected.
- ADR-088 records the scope. No full gate, broad race/fuzz run, browser matrix
  or external lab was launched. Automatic Beacon client relay reservation/
  routing, signed circuit-address routing, hole punching, WAN/QUIC forwarding
  qualification and full B5 remain open. The address-check burst-budget issue
  also remains open. Local commits directly to main; no PR, push, Actions, tag,
  release, publication or remote configuration change.

### 91: Guarded Relay Reservations and Signed Circuit Routing (smoke checked)

- Previous local main checkpoint is 22109d6. Kept the default relay transport
  disabled and explicitly installed the maintained SDK client with the existing
  native upgrader, Noise/Yamux, resource manager, connection gater and budgets.
- Relays must be independently introduced over an existing authorized direct
  connection. Actual key/peer ID and exact numeric endpoint must match a current
  signed relay-role record. One worker checks four new candidates per tick; it
  never dials a relay or scans the whole record directory. Approved relay seeds
  can obtain the signed self-record through existing guarded record exchange.
- Added one owned standard voucher reservation, bounded renewal/retry/expiry,
  exact existing-connection HOP streams and signed publication of its actual
  reserved route within the unchanged four-address cap. Remote returned
  addresses grant no additional route. Source withdrawal retires the route.
- Circuit startup requires the destination's exact consumed durable receipt,
  its current signed address, a separately authorized relay and shared native
  limits. No second physical WAN destination is charged for a logical circuit.
  Incoming STOP additionally needs this node's live own reservation. Noise
  authenticates the final peer; current accepted-contact/public-serving source
  permission is separately bound. Public serving never grants private reception.
- Both source lifetimes remain revocable through native cleanup. Preserved SDK
  limited-connection statistics and enabled existing NoDial application streams
  to use authorized limited circuits. Circuits require WAN policy even when
  the relay's first hop is nearby; relay proximity does not prove topology.
- Added passive aggregate relay_client status, independently of serving roles,
  and updated both help catalogs and the generated demo. No saved choice or
  new external endpoint was added. ADR-089 records the source/lifetime model.
- Focused native client+server smokes passed together in 2.519s (CGO disabled,
  no race/full gate): real Beacon clients automatically reserve, use an actual
  limited TCP circuit for Beacon payload/ACK, reject an unintroduced relay and
  close after relay or destination record replacement. Shutdown joins native
  owners. The original server interoperability smoke remains included.
- The actual three-role root API/CLI consent/independent-withdrawal smoke passed
  in 0.715s with the new client installed. Asset/demo generation succeeded and
  git diff --check is clean. No browser run or broader gate was necessary.
- WAN/QUIC forwarding, real-time renewal, NAT/hole punching, router mapping,
  mailbox, client status presentation, direct-to-circuit fallback qualification,
  observation burst-budget repair and field/release acceptance remain open.
  Earlier whole-milestone and gate checkboxes remain unchanged. Minimal smoke
  policy applies; no PR, push, Actions, tag, release, publication or remote
  configuration change.

### 92: Keep Circuit Fallback Inside Signed Admission (smoke checked)

- Previous local main checkpoint is d0fe581. Found that a multihomed signed
  record could schedule its known circuit after seven direct attempts, outside
  the existing ten-second receipt/operation window. Extended timeouts were not
  needed; the candidate schedule now reserves a bounded fallback position.
- Main host and observation child rank against their actual interface policy.
  LAN and direct IPv6 candidates precede wider IPv4; QUIC precedes TCP within
  scope. Preserve the first circuit before truncating to eight candidates, with
  at most two direct attempts before it. If both LAN and wider IPv6 exist, give
  each a pre-circuit slot. Other direct candidates remain available afterward.
- Existing sequential spacing and all source, DNS, socket, byte and per-peer
  caps remain in force. A known circuit is scheduled by 6.002 seconds, leaving
  its unchanged three-second dial bound inside ten-second signed admission.
- Focused CGO-disabled native checks passed in 9.594s: guarded client source
  lifetimes plus three genuinely stalled Noise endpoints, actual limited-circuit
  Beacon payload/ACK, no third direct attempt before fallback, withdrawal and
  joined cleanup. The small ranking check also retains a circuit beyond the
  multihomed input cap and preserves LAN/IPv6 priority. ADR-090 records scope.
- Full NAT/transport matrix, symmetric-NAT field ratio, hole punching, mapping,
  mailbox and other remaining milestone requirements are still open. No full
  gate, race/fuzz run, browser matrix, external lab or remote action was used.

### 93: Guarded Standard Direct Connection Upgrades (smoke checked)

- Previous local main checkpoint is 9312a04. Added an owned maintained SDK
  DCUtR service on the existing host/Identify service, with no new listener,
  resolver, discovery, crypto or independently authorized connection path.
- One bounded owner dispatches upgrades over existing inbound limited circuits
  after Identify and durable retry admission. Suppressed the SDK's immediate
  notification workers and arbitrary peerstore direct-dial shortcut. Initial
  cooldown covers the first retry's maximum jitter; later wakes never move
  persisted retries forward. A receiver separately obtains its own due receipt.
  Optimization may wait for backoff while ordinary relay delivery continues.
- Local addresses must be both currently owned and currently signed. Remote
  SDK observations are intersected with the authenticated peer's latest exact
  signed record. At most the preferred QUIC/TCP candidates receive the existing
  source authorization; all native connection, byte, dial, request, identity and
  durable WAN-destination guards still apply. No unsigned observation grants I/O.
- Source/circuit/record/policy cancellation stops control and dial work at the
  existing ten-second setup boundary. Operation registrations remain owned until
  SDK callers return, preventing old callbacks borrowing/releasing a new attempt.
  Graceful stream close retains its setup watch until native completion. Joined
  shutdown resets streams before closing the SDK. Direct handoff retains its
  independent signed-record lifetime.
- Application streams prefer a direct connection within the requested family,
  retaining NoDial/no cross-family substitution. The normal Beacon greeting/ACK
  remains distinct from SDK native success. Added private aggregate
  connection_upgrades status and regenerated both help catalogs/demo; public
  serving permission remains an independent session choice.
- Native QUIC interoperability smoke passed in 2.190s: real guarded node,
  maintained SDK peer and Beacon relay; actual limited circuit to DCUtR/direct
  QUIC transition, application payload/ACK, zero packets to an unsigned offered
  endpoint, DNS candidate rejection, genuine persisted retry refusal and joined
  cleanup. Fixture-only private-candidate/initial-delay seams do not bypass the
  production source, native socket or encrypted retry boundary. ADR-091 records
  what this proves and what remains unqualified.
- Companion direct-upgrade/guarded-relay checks passed together in 11.733s,
  including source withdrawal and genuinely stalled direct sockets. Actual root
  three-role API/CLI smoke passed in 0.763s. Asset/demo generation succeeded.
- TCP source-port reuse and real NAT behavior, production cooldown timing,
  router mapping, mailbox, observation burst-budget repair, browser status
  presentation and field/release acceptance remain open. No full gate, broad
  race/fuzz/browser run, external lab or remote operation was performed.

### 94: Guarded TCP Listening-Port Reuse and Direct Upgrades (smoke checked)

- Previous local main checkpoint is 77f9355. Found the guarded plain TCP dialer
  bypassed SDK listening-port reuse. The Run now supplies only its current
  native ListenAddresses as the source of reusable local TCP endpoints. Remote
  records, observations and the peerstore grant no local port authority.
- Reused the pinned kernel routing reader and socket Control helper. Wider
  source IPs must match a current owned listener; there is no DNS lookup, probe,
  route change or new socket listener. No-listen observation callbacks retain
  normal source selection. Disabled/unavailable reuse keeps the ordinary path.
- Preserve *net.TCPConn for SDK keepalive/linger setup before upgrade. Keep
  existing resource/source admission, current policy and source checks, byte
  allowance and target identity exact. Only pre-connect bind/control failure
  can fall back to an ephemeral port; refused/timed-out/connect-stage failures
  cannot cause a second hidden WAN attempt. ADR-092 records the boundary.
- Initial TCP DCUtR smoke exposed Windows connectex address-in-use while the
  other side actually completed the matching incoming connection. Retained
  beacon-punch94-tcp-debug.log in the local temporary workspace. The adapter
  now awaits the authenticated direct result within the existing deadline,
  without a redial, timeout increase or reduced relay fallback.
- Focused CGO-disabled source-port/socket-option and TCP+QUIC DCUtR smokes passed
  together in 4.528s. The real guarded TCP WAN consent/traffic/policy smoke passed
  in 0.466s, including an assertion that its actual local endpoint equals the
  owned signed listening endpoint. Missing consent still refuses admission;
  withdrawal retires WAN while retaining LAN. No extensive testing was added.
- Promoted existing go-netroute/go-reuseport v0.4.0 to direct use, with no new
  module/version node, go.sum change, crypto patch or root Go-floor change.
- Router mapping consent, mailbox, observation burst-budget repair, real NAT
  ratios/IPv6/platform field qualification, status presentation and remaining
  handover work stay open. No full gate, race/fuzz/browser matrix, external lab,
  public endpoint, router change, PR, push, Actions, tag or release was used.

### 95: Session-Controlled Router Mapping and Operator Controls (smoke checked)

- Previous local main checkpoint is 926ef6b. Added independent in-memory router
  permission and bounded UPnP/NAT-PMP backends. Fresh sessions remain off;
  explicit confirmation, live native transport and wider-network policy are
  required. No saved exposure choice, serving role or higher capacity grant.
- The native Run owns at most four finite 60-second entries for current concrete
  IPv4 TCP/QUIC listeners. Shorter router expiry is honored. Renewals and
  publication stop on policy/session withdrawal. Old grants cannot borrow later
  confirmation. Cleanup removes only this owner's entries, joins native work
  and closes former listeners before replacement. No permanent entry fallback.
- Kernel route/interface facts constrain the numeric local gateway. Bounded
  standard SSDP, NAT-PMP and generated SDK SOAP clients share connection
  accounting. HTTP cannot follow a foreign host, proxy or redirect. Parsing,
  response counts and operation lifetimes are bounded. ADR-093 records details.
- Root/API/CLI expose private no-store status and nonce-bound exact-confirmation
  start/stop. The separate lazy Network card starts with unchecked consent and
  distinguishes router acknowledgement from outside reachability. English and
  bn-Latn copy, checked-in assets and the labelled demo were regenerated locally.
- Controlled loopback maintained-client NAT-PMP/UPnP wire smokes passed in
  0.053s. Native owner lifecycle passed in 0.127s, including in-flight renewal
  cancellation on policy pause. Actual root/CLI passed in 0.425s and
  strict mutation consent in 0.035s. Existing independent lighthouse roles passed
  in 0.710s. One English/dark 320px browser flow passed with a simulated gateway;
  the active card was visually inspected. No actual user router was changed.
- Real device/SSDP interoperability, IPv6/platform and field/external reachability
  remain unqualified. Mailbox, observation burst-budget repair and full B5/U1/
  handover remain open. No full gate, broad race/fuzz/browser matrix, external
  lab, PR, push, Actions, tag or release was used.

### 96: Reduce Address-Check Callback Setup Traffic (smoke checked)

- Previous local main checkpoint is d3db59f. Re-read the retained observation6
  failure: second callback Identify timed out with 58,978/59,000 shared bytes.
  A fresh unchanged native Contacts two-client flow used 57,973 bytes. Preserved
  that original routed failure; no paced recovery is treated as a repair.
- Replaced the callback's generic BasicHost with the pinned SDK's minimal
  BlankHost/Swarm. Only the main app host runs Identify. The no-listen child
  needs a genuine authenticated dial and the standard callback protocol, not
  separate protocol/address discovery on each short-lived connection.
- Native Noise/Yamux TCP and TLS/QUIC, exact current signed-source admission,
  captured session lifetime, shared connection/resource/byte accounting and
  existing retries/throttle remain intact. The callback's standard multistream
  negotiation is watched by both SDK and source-request contexts. Child network,
  transports, QUIC manager and peerstore have explicit failure/close ownership.
  The borrowed main resource manager stays usable. ADR-094 records the boundary.
- Existing focused native standard TCP/QUIC signed/unsigned callbacks, old-host
  refusal and real Contacts two-client checks passed together in 0.840s. Added
  no-listener/no-Identify assertions; preserved every existing budget, scenario,
  deadline and provenance assertion. Final two-client observer usage was 50,393
  bytes, versus the one baseline's 57,973. Individual native observations do not
  qualify the earlier routed failure or external wire behavior.
- Promoted already-pinned quic-go v0.64.1 to direct use for native key types.
  Its Go 1.26.0 floor matches the unchanged root; no version/checksum node was
  added. No protocol/crypto fork or timing/traffic limit increase was made.
- Mailbox and remaining B5/U1/handover work continue. Routed burst, actual NAT,
  router/SSDP/platform and field proof stay open. No extensive check, external
  lab/endpoint, PR, push, Actions, tag or release was used.

### 97: Durable Encrypted Mailbox Storage Boundary (smoke checked)

- Previous local main checkpoint is 263e6bf. Started the remaining mailbox work
  from its required storage/acknowledgement contract. Events now owns a separate
  mailbox table inside the existing installation-bound encrypted message store;
  no listener, public role, saved exposure choice or new database/key is added.
- Bounded SDK-signed recipient gift wraps retain ciphertext only. Stored records
  are additionally NIP-44-encrypted to this installation. Canonical event IDs,
  signatures, recipient/framing, encrypted indexed fields and original signed
  acceptance are verified before readiness/retrieval. Existing message storage
  and all current delivery claims remain independent.
- Implemented the 50,000,000-byte recipient maximum, a shared 50,000,000-byte
  mailbox pool and 10,000-envelope limit under the original SQLite/page/request
  ceilings. Transactional admission refuses rather than evicts. Named SDK-signed
  acceptances escape only after FULL-sync commit, and duplicate offers return
  the same proof/expiry. No quota limit, SDK crypto or store ceiling was weakened.
- At-most-14-day retention honors earlier NIP-40 expiration. Startup and the
  existing Events loop remove expired rows; fetches hide them even before disk
  cleanup. Recipient-bound pages retain stable IDs, four-entry/64-KiB bounds and
  explicit separate deletion after consumption. ADR-095 records the boundary.
- TestMailboxStoresOnlyCiphertext and TestMailboxExpiryAndInvalidPacketSmoke
  passed together in 1.231s, using genuine encrypted payloads and durable stores:
  restart, unchanged duplicate promise, recipient isolation, wrong owner refusal,
  encrypted bytes, signed/oversized/expired invalid packets, earlier expiry and
  real recipient consumption/receipt delivery. Storage acceptance alone leaves
  the sender Queued. Full-capacity/hostile-load and network proof remain open.
- Guarded mailbox transport, source/policy/session lifecycle, client recovery,
  private named In-mailbox evidence and role/API/CLI/UI integration remain the
  next work. The mailbox role still refuses activation. No full gate, extensive
  testing, public relay call, lab, PR, push, Actions, tag or release was used.

### 98: Session-Enabled Mailbox Serving and Explicit RPCs (smoke checked)

- Previous local main checkpoint is 5825e98. Connected Events' real encrypted
  mailbox backend to a separately confirmed lighthouse role and the captured
  native Run. Store/page/delete streams share existing connection, request,
  memory and encrypted byte ownership. No new socket, service or crypto stack.
- Strict operation fields refuse duplicate/mixed/unknown requests. A secured
  remote key supplies fetch/delete recipients; caller-selected recipients never
  reach storage. Old captured grants cannot borrow a later confirmation. Stop
  closes access while original retained ciphertext/expiry survives in Events.
- Added explicit RPCs for current signed mailboxes over matching existing
  authenticated connections, with exact wider signed/approved source contexts,
  standard multistream negotiation and no fallback dial. Events still must
  verify/store named commitments before a future In-mailbox claim. Pages cap at
  36 KiB/four entries within the original 64 KiB frame and continue by cursor.
- Actual mailbox readiness joins the sorted four-role publication/status. The
  root/API/CLI and lazy Network card offer specific fresh consent, retention and
  shared storage limits, independent role withdrawal and honest development
  status for automatic mailbox delivery/recovery. Both languages, assets and
  labelled demo were updated. ADR-096 records the protocol/ownership boundary.
- Focused real native TCP/QUIC mailbox store, recipient-only fetch/consume/delete,
  forged-recipient refusal, old-epoch isolation and shared byte smoke passed in
  0.846s. Earlier QUIC startup/readiness/join failure remains recorded and
  unqualified; later diagnostic passes are not its repair. No original startup,
  cancellation, retry or traffic limit was increased.
- Exact consent smokes passed; actual root/CLI four-role lifecycle passed in
  0.832s. One English/dark 320px real browser flow passed with no overflow/page
  errors, fresh consent, actual readiness, stop/32-slot restoration and unchanged
  config. Its active card was inspected. No extensive test matrix was added.
- Next: automatic Events-owned mailbox sending/recovery, durable private named
  acceptance state, mailbox-only/cautious routing and relayed clients. Native
  startup, routed burst/NAT, full-capacity/hostile input and field/platform proof
  remain open. No public relay call, new lab, PR, push, Actions, tag or release.

### 99: Named Mailbox Sending and Durable Sender Evidence (smoke checked)

- Previous local main checkpoint is 6ffa9a1. The runtime now offers a Beacon
  mailbox lane using at most four introduced, currently connected mailboxes.
  Selection is bounded by the native connection ceiling and does not dial.
  RPCs recheck signed role/address/secured identity and live source admission.
  Exact selected mailbox, recipient and packet-ID bindings are verified before
  the runtime returns a signed storage commitment. ADR-097 records the boundary.
- Events independently checks the actual encrypted envelope and signed proof,
  keeps at most four private encrypted mailbox facts, and projects In mailbox
  only during their live retention. Canonical queued status preserves retry,
  queue limits and offline export. A held copy suppresses repeated stores on its
  lane while other paths keep trying. Expiry restores Queued presentation;
  recipient-commit evidence supersedes storage, including late-result merges.
- Private API/CLI and the lazy message view expose the named key and retention
  deadline without inventing recipient confirmation/first path. English and
  Banglish catalogs, generated assets and labelled demo were updated. One real
  English/dark 320px mailbox delivery was rendered and inspected without page
  errors or overflow; session controls left saved configuration unchanged.
- Two focused Events smokes passed in 0.342s: actual storage/retry suppression,
  expiry/restart, real recipient proof and late merge, and invalid recipient
  commitment rejection. The real two-app native/CLI/browser smoke passed for an
  offline recipient and qualified named retention. Catalog parity was checked.
- Next: Events-owned recipient recovery and receipt returns, cautious/mailbox-
  only native routing, circuit clients and remaining B2/B5 acceptance. Existing
  WAN gating remains fail-closed; native startup and external/field/platform
  qualification remain open. No extensive tests, external lab, PR, push,
  Actions, tag, release or publication.

### 100: Automatic Mailbox Recovery and Durable Receipt Returns (smoke checked)

- Previous local main checkpoint is 7e44b3f. Events now owns a joined,
  invocation-bound recovery worker for at most four introduced, already
  connected mailboxes. Per-source 20-second fetch/delete scheduling and
  two-second operation contexts preserve all existing shared request, byte,
  connection and retry limits. Source policy and authority are rechecked at I/O.
- Whole pages are bounded and verified against the exact secured mailbox,
  recipient and signed outer packet before consumption/cursor adoption. Local
  message/control and canonical receipt commit before an exact deletion is
  queued. Busy local admission, bad proof and failed remote deletion retain the
  mailbox copy. Page continuation wraps to revisit deferred/lower IDs; a crash
  re-fetches through the existing idempotent durable receive boundary.
- Canonical receipt outboxes retain at most four signed mailbox facts across
  their return lanes, within the original encrypted record bound. Live retention
  suppresses duplicate stores while the receipt stays pending for authenticated
  consumption. Restart preserves evidence; original replay invalidates prior
  suppression, and late results cannot revive consumed/superseded work.
- Native selection now accepts a secured incoming LAN mailbox connection with
  its ephemeral source port and current signed role. Exact wider endpoint/source
  authority remains required. Outgoing mailbox RPCs now reserve their own current
  shared exchange request allowance before frame spending; they no longer borrow
  an introduction's stale window. ADR-098 records both transport corrections.
- Two focused Events smokes passed in 0.297s for commit-before-delete, bad-source
  and busy-recipient nondeletion, failed deletion, automatic recovery, retained
  receipt restart/suppression and terminal retirement. Catalog parity passed in
  0.025s. English/Banglish operator copy and the labelled demo were regenerated.
- Production three-app smoke passed in 124.34s: offline In-mailbox state,
  explicit signed mailbox-arrival proof, authenticated receipt retirement and
  retained copies falling from two to zero, with unchanged configuration.
  The original fixture incorrectly ran the recipient before offline retention;
  later cleanup exposed stale client request allowance. The earlier 85-second
  cleanup expectation did not complete; this smoke allows multiple unchanged
  shared quota windows and does not claim that timing bound repaired. Ordinary
  LAN paths can coexist; it is not isolated cautious or cross-NAT acceptance.
- Next: cautious/mailbox-only native permission routing and circuit mailbox
  clients, then remaining B2/B5 field/platform acceptance. Earlier native startup
  timing failures remain unqualified. No broad matrix, external lab, PR, push,
  Actions, tag, release or publication.

### 101: Mailbox-Only and Cautious Native Source Permissions (smoke checked)

- Previous local main checkpoint is 57a30b1. Native Links now runs with a
  separate Beacon mailbox permission while direct private paths are disabled.
  Signed/approved mailbox roles are checked before reserving a dial attempt,
  then exact source/key/address, current policy and existing resource/byte
  ownership are rechecked at native I/O. Other contacts cannot borrow it.
- TCP/QUIC packet admission and revocable LAN/WAN source lifetimes distinguish
  mailbox access from ordinary WAN. Incoming mailbox IP admission is checked
  again by secured identity; public ingress needs this Run's explicit mailbox
  role. Personal send/receive stay disabled. Policy withdrawal retires disallowed
  connections while preserving still-authorized mailbox paths. Directory,
  observation and relay protocols retain their ordinary policy boundaries.
- Cautious mode starts no automatic mDNS/signed/legacy UDP discovery and queued
  discoveries cannot dial. Record exchange can supply the signed self record
  without enabling directory access. Mailbox WAN permission is a separate private
  status field; the lazy Network card no longer reports it as blocked merely
  because private Internet delivery is off. API/README, English/Banglish copy,
  generated assets/demo and ADR-099 are current.
- Focused TCP smoke passed (subtest 0.29s, package 0.351s), including mailbox
  store/fetch/recipient commit/delete, private-send rejection, contact rejection
  before native dialing, live permission withdrawal and connection retirement,
  old server-epoch withdrawal and shared byte bounds. Isolated QUIC passed
  (subtest 0.53s, package 0.581s) before the added client-withdrawal assertion.
  The preceding combined run passed TCP but QUIC missed existing five-second
  readiness and cancellation-join bounds. Its isolated pass is not that failure's
  repair; native combined startup/qualification stays open.
- A real three-app cautious flow passed in 186.40s: offline In mailbox,
  automatic recovery, signed recipient/terminal confirmation, pending returns
  retired and retained copies reaching zero. Only beacon-mailbox was selected;
  neither client connected to its contact or used discovery/explicit raw dials.
  This local native proof does not establish NAT/outage/regional field acceptance.
- One real English/dark 320px cautious mailbox-role browser flow passed and its
  active card was inspected: private WAN off, mailbox WAN on, fresh role consent,
  actual readiness, stop/32-slot restoration, unchanged config and no overflow/
  page errors. Brand lint had no errors and seven existing uppercase-key
  construction warnings. Catalog parity passed in 0.035s.
- Next: typed relay infrastructure permission for mailbox-only circuit clients,
  exact mailbox authority over limited connections and remaining B2/B5 acceptance.
  Original resource, byte, signature, retry and timing limits remain intact. No
  full gate, broad matrix, external lab, PR, push, Actions, tag, release or
  publication was used.

### 102: Forwarded Mailboxes and Early Startup Notification Ownership (smoke checked)

- Previous local main checkpoint is 3d0aaf5. Mailbox-only permission now admits
  separately introduced Relay infrastructure; circuit destinations still require
  their own current Mailbox role and secured end key. Embedded forwarding
  addresses cannot introduce the relay. Public roles and private-message
  permission remain separate; role-only incoming authority is no longer treated
  as personal reception permission in ordinary WAN mode.
- Existing direct relay connections can be outgoing or independently authorized
  incoming connections, with canonical signed listener address separate from an
  ephemeral source port. Reservations/circuits retain both source lifetimes.
  Mailbox selection includes limited circuits, prefers direct connections and
  rechecks current mailbox record/approval, end identity, signed canonical hop
  and live relay authority. RPCs use that exact connection, NoDial and explicit
  limited-connection permission; a forwarding node never supplies mailbox proof.
- Native TCP forwarding smoke passed in 1.33s (package 1.374s): ordinary paths off,
  genuine incoming relay hop, limited mailbox only, relay identity exclusion,
  no implicit relay introduction or contact-circuit dialing, no private delivery,
  signed packet-bound retention, authenticated fetch, actual recipient receipt,
  commit/delete, source withdrawal and shared encrypted-byte bounds. The fixture
  holds an independently signed introduction newer than initial publication;
  initial startup/reservation failures are not erased or unchanged retries
  counted as their repair. Reconnect/renewal and field qualification remain open.
- Captured a concrete native startup deadlock: the record address subscription
  filled before its publication consumer started, while /p2p-circuit Listen and
  the SDK address manager waited synchronously on each other. An immediately
  started, joined, panic-contained drain now coalesces a bounded hint for later
  publication. SDK subscription capacity remains one and all original timing
  limits remain unchanged. Temporary stack logging was removed. ADR-100 records
  the cause, ownership and qualification limits.
- Real SDK event-bus reproduction passed in 0.05s. After the causative change,
  combined mailbox-only TCP/QUIC smoke passed (TCP 0.35s, QUIC 6.56s; package with
  reproduction 7.030s), including unchanged readiness/join assertions. This fixes
  the captured failure mode; it does not qualify the original full native gate
  or unrelated folder-burst/default-scheduling timing failures.
- Catalog parity passed in 0.024s. English/Banglish operator copy, generated demo
  catalogs, API/README and one inspected English/dark 320px cautious mailbox-role
  browser flow are current. Fresh consent, actual readiness, stop/32-slot
  restoration, unchanged config and no overflow/page errors passed. No new Home
  asset, service, crypto implementation or dependency was introduced.
- Next: remaining spoken invitation formats and B2/B5 integration/acceptance,
  followed by the full handover ladder. Shared connection, retry, signature,
  byte and relay circuit limits are intact. No full gate, broad matrix, external
  lab, public relay, PR, push, Actions, tag, release or publication was used.

### 103: Three Spoken Words Through an Introduced Lighthouse (smoke checked)

- Added the maintained pure-Go OPAQUE RFC-9807 library, pinned at v0.18.0, with
  version/floor/license and transitive-module review in ADR-101. Sender-local
  registration, library transcript/key confirmation and standard HKDF/AES-GCM
  protect the existing signed invitation. A wrong word reveals no invitation
  through the exchange. No cryptographic primitive is implemented in Beacon.
- Three uniformly random vocabulary words use one public slot and 22 secret
  bits. Offers expire after at most two minutes, permit one attempt including
  failure, and remain in the current native Run only. The same introduced,
  currently signed/connected rendezvous key is selected on both devices; no
  endpoint default, extra dial, role grant or persistence is added.
- The captured lighthouse forwards four bounded opaque frames, with four rooms
  globally/one per offering peer, the original paired request deadline, native
  resource scopes and shared traffic limits. One joined pending read detects
  cancellation immediately and becomes the KE2 read after pairing. Queued
  joiners racing with owner closure are retired. Client work retains the exact
  record lease and server work the current role epoch.
- The first browser smoke exposed automatic directory refreshes consuming every
  request slot. Background record exchange now leaves one shared slot per peer
  and four globally for explicit actions. Original 4/16 request, byte, connection
  and physical-budget ceilings remain unchanged. Bounded streams reserve a new
  minute before spending; resuming cannot reset an existing minute's bytes.
- Private operator/CSRF/origin-protected list/offer/join/cancel API, strict bounded
  duplicate/alias/unknown-field rejection, local CLI commands and lazy People
  controls are wired to the actual owners. English/Banglish help, README and
  generated assets/demo catalogs are current. Acceptance remains unverified
  until the separate human safety-number comparison.
- Focused PAKE smoke covers correct/wrong words, different lighthouse, expiry
  and replay refusal (package 0.355s). Actual WAN-class TCP three-host smoke
  covers wrong-word failure, exact signed transfer through the lighthouse, no
  direct inviter/joiner socket or trust side effect, joined cancellation and
  room retirement; window/fairness smokes retain ceilings (Links 0.413s).
- Actual three-app CLI/API acceptance and guest-boundary smoke passed (0.777s),
  strict mutation smoke 0.048s and catalog parity 0.032s. One real three-app
  English/dark 320px People flow passed with no overflow/page errors and an
  inspected screenshot. The earlier fixture-only invalid listener setup was
  corrected; browser quota refusal led to the concrete background scheduling
  change above. Neither is counted as an unchanged successful retry.
- The dependency graph has 29 direct entries including main; tidy promotes
  already-pinned/imported fx and x/crypto without upgrading any existing
  version. New modules have Go floors at or below root 1.26.0 and MIT/BSD licenses.
  The word resource's original MIT license is retained. Brand lint still flags
  the pre-existing contact status glyph and rounded-control token declarations;
  the current Beacon product design is retained.
- This is scoped B5 implementation evidence, not full native/field/milestone
  acceptance. No full gate, broad race/fuzz/browser matrix, external NAT/capacity/
  phone lab, PR, remote push, Actions, tag, release or publication was used.
  Remaining guest joining, peer sites, saved copies/shelves, safety/squares and
  platform/release work remain open under the original full handover goal.

### 104: Host-Held Phone Keys and Guest Session Boundary (smoke checked foundation)

- Added the Events-owned phone identity/session store as B3 foundation (ADR-102).
  Eight pending 256-bit join capabilities are single-use, expire in ten minutes,
  and belong only to the current Run. They are not persisted or restored.
  A successful claim atomically commits a distinct host-held guest key and
  session before consuming the invitation; racing claims produce one identity.
- Guest key/name records and session CSRF/binding records use existing SDK
  NIP-44 host-self encryption in the existing SQLite owner. Session credentials
  are stored only as hashes. Public JSON excludes raw credentials and signing
  keys. Thirty-day sessions and joined keys survive reopen; unused QR authority
  does not. Retained key/session bounds are 32/64, with no eviction of live keys.
- Session lookup authenticates both encrypted rows and their public/digest/expiry
  indexes, rejects identity substitution and expired sessions, and resolves the
  actual signing identity only inside Events. Own-session CSRF, logout and
  operator revocation are separate capabilities. Revocation retains keys for
  future message ownership; key-forgetting/retention integration remains open.
- Startup includes both new tables in owner-proof checks and authenticates their
  bounded records, orphan/duplicate bindings and creation ordering. The existing
  database page/operation limits remain. Identity.FromSecret reuses the original
  scalar checks and SDK constructors for host-held keys; file loading shares it.
- All dashboard API mutations now require the real loopback operator capability
  before UI/hosting dispatch, covering older controls and future routes. A valid
  phone credential and public dashboard CSRF cannot authorize a mutation. Local
  operator origin/CSRF controls still work. PIN policy and site-app URLs are
  unchanged. No new HTTP/QR/phone UI surface is advertised by this checkpoint.
- Events session/expiry/quota smoke passed (0.156s): distinct identities,
  concurrent claim, encryption/recovery, cross-phone CSRF denial, JSON secrecy,
  tampered index rejection, session expiry, reopen, pending-token invalidation,
  independent revocation and bounded/cancelled invitation work. Actual Runtime
  guest/desktop capability smoke passed (0.094s), including a valid guest and
  paired local operator. Existing key reload/malformed smoke passed (0.080s),
  catalog parity 0.032s, and actual spoken three-app CLI/API smoke 0.777s.
- B3 remains unfinished. Next: LAN QR/Join HTTP and cookie/PIN integration,
  plain host-readability disclosure, identity-scoped messages/receipts/queues,
  Reachable now and the actual phone flow. Do not substitute the desktop key or
  disable peer-author checks. No guest browser claim, new dependency/service/
  listener/worker/crypto, full gate, broad matrix, external lab, PR, push,
  Actions, tag, release, publication or completed milestone flag is added.

### 105: LAN Phone QR and Browser Session Interface (smoke checked; B3 incomplete)

- Wired the host-held phone store into the actual UI owner, with a private
  operator/CSRF/origin-protected QR action in People and `people phone-invite`.
  QR URLs use the actual listener/preferred owned interface and a fragment-held
  ten-minute single-use capability. No request-supplied/default host, new dial
  or listener is used. Loopback-only/missing LAN authority refuses creation.
- Added the numeric-listener/on-link phone namespace, rejecting host aliases,
  wrong ports, off-link sources and proxy headers. Join requires same-origin
  strict bounded UTF-8 JSON and derives the signing identity on the host. The
  browser receives only its own metadata/CSRF and an HTTP-only, Strict cookie;
  no signing key or raw session credential appears in JSON. Server observation
  time governs session-expiry display. Duplicate cookies are refused.
- Explicit phone QR/session authority is separate from the PIN and operator.
  Existing ordinary routes retain the PIN gate; joining creates no PIN cookie.
  Guest dashboard mutations hit the outer 403 operator denial, while session
  logout needs its own CSRF and revokes only that credential. Phone work stays
  inside the existing cancellable/joined UI request owner and Events store.
- Sixteen phone requests and five-second request/socket deadlines bound work;
  a joined context callback interrupts slow unauthenticated body reads. Partial
  body deadlines also bound the server's final drain. No native/shared peer
  connection, request or byte ceiling was widened; full I7 remains unqualified.
- Added the supplied phone Join layout with existing Beacon tokens/assets,
  English/Banglish disclosure before joining, name, own-session projection and
  Leave. Fragment clearing, own-origin assets and no worker/install prompt need
  no secure browser context. The general brand linter's square-radius rule
  conflicts with the established Beacon token/supplied design; that one mismatch
  is recorded, not represented as a clean lint or a product retheme.
- Actual PIN-enabled command-root HTTP smoke passed (latest package 0.337s):
  real CLI QR, distinct identity, replay/foreign-origin/acting-identity refusal,
  cookie/JSON boundary, preserved PIN, guest 403, own CSRF and logout. Actual LAN
  authority and four-service slow-body/UI-stop smoke passed in 0.689s, with real
  HTTP 100 Continue proving the blocked read before cancellation. Other services
  kept running. Catalog parity passed in 0.033s.
- One actual owner-to-phone browser smoke independently decoded the PNG QR with
  zxing-cpp and followed it in a separate 390x844 English/dark browser. Disclosure,
  join, cookie privacy, reload, logout, no page errors/overflow/external requests,
  no operator header and no service worker/manifest passed. Its screenshot was
  inspected. Generated lazy assets and labelled demo catalogs are current.
- Phone messaging, hosted routing, receipts/queues, Reachable now and GP-3's
  send-to-host flow remain unfinished. No B3/landing feature flag is promoted.
  Keep the phone's own identity; do not send as the desktop or weaken secured
  peer-author checks. No full gate, broad matrix, physical/external lab, new
  dependency/service/worker loop/crypto, PR, push, Actions, tag or publication.

### 106: Phone-Owned Messages and Local GP-3 (smoke checked)

- Added per-owner phone message/control records to the existing Events store,
  using each phone's actual SDK signer and encryption key. No desktop-key
  substitution, separate database, service or independent retry loop. Shared
  message/queued/control caps, startup validation, pre-callback offer evidence,
  exact signed receipt/terminal consumption and bounded joined retry apply.
- Added an internal computer commit lane for held identities, with honest
  "On this computer" labels. It authorizes no socket or public forwarding lane;
  native secured peer-author checks remain unchanged. Missing remote routes
  remain queued without exhausting retries. Freed shared capacity wakes recovery.
- Scoped Phone People/Messages APIs select only the cookie's identity and
  enforce exact Origin, strict field names and own CSRF on sends. Maximum escaped
  JSON fits without changing the 4,096-byte content bound. Session revocation is
  rechecked in the actual send transaction. Root private contacts remain private.
- Added actual phone Reachable now/Chat/Profile, desktop private Joined phones
  message action, localized computer evidence and scoped bundled phone fonts.
  Regenerated lazy assets/demo; landing feature stays unshipped.
- Real Events round-trip/isolation/receipt/retirement/reopen/offline smoke passed
  in 0.207s. Actual PIN-enabled HTTP send/host-read and authorization smoke passed.
  Real owner-QR/independent ZXing/390x844 dark GP-3 browser flow passed, including
  desktop sees/replies and phone receives, reload/logout, bundled font and no
  external requests, worker, manifest, operator header or horizontal overflow.
  Chat/Join screenshots were visually inspected. Slow-body scoped UI cancellation
  passed in 0.606s; catalog parity in 0.043s. ADR-104 records scope and evidence.
- Authenticated remote hosted routing, network contact presentation, phone
  offline export/recovery integration and full B3/network acceptance remain open.
  No full gate, broad tests, push, Actions, tag, release or publication was run.

### 107: Authenticated Native Hosted Phone Routing (smoke checked)

- Added the separate hosted-events protocol over existing admitted private
  connections. The phone signs its host binding with the pinned SDK; SDK
  seal/rumor author and recipient checks remain exact. The direct native stream
  still rejects foreign authors. No new identity substitution, service, network
  host, dependency, address grant, dial, connection or budget bypass is added.
- Added bounded encrypted, authenticated, transactional host-binding persistence
  and startup verification. Current claims authorize host routing; expired
  claims are only inert ciphertext hints on independently admitted connections.
  Fresh signed replies renew them after offline periods. Originals and receipts
  require their exact signed confirmation/consumption proofs; a historical
  host's bare ACK cannot retire original or control work.
- Phone Reachable now includes fresh public connected peers and own
  conversations, retaining private host contact names. Per-connection/family
  freshness, signed binding expiry and conservative server/monotonic time govern
  positive labels. Failed refreshes clear remote path evidence.
- Focused encrypted Events binding/expiry/restart/replay/control smoke passed in
  0.197s. Two real composed native runtimes passed phone-to-remote-host, desktop
  reply and cross-host phone-to-phone delivery/isolation with shared admission
  and unchanged direct author denial (0.788s). The actual two-app, independent-QR,
  390x844 dark browser flow passed local GP-3 and remote desktop send/receive,
  own phone author, signed Delivered/Beacon evidence, private-name withholding,
  reload/logout and existing no-worker/install/external/operator/overflow checks.
  Screenshot inspected. Actual phone HTTP smoke passed in 0.515s; real slow-body
  UI cancellation in 0.600s. ADR-105 records the precise development scope.
- Phone WSS retained recovery, mailbox fetch/delegation and encrypted bundle
  export/import still require implementation. WAN/circuit/NAT/maximum-capacity
  and field acceptance are unqualified. Full B3/network/release and later
  milestones remain open; no full gate, broad tests or external publication ran.

### 108: Phone-Owned Encrypted Offline Transfer (smoke checked)

- Extended the existing Events snapshot/import to queued originals and both
  control classes for held phones, using the same shared limits and bounded
  signature/preflight workers. SDK-authenticated ownership selects each inbox;
  terminal/receipt/original priority and per-archive transactional progress apply
  across actors. No key/session import, separate store/worker or identity swap.
- Phone recipients now retain their own SDK-signed passive USB-consumption
  proofs. Export/apply handles desktop and phone proofs; retirement verifies the
  exact owner/packet/recipient/message/lane and commits across actors atomically.
  The public delivery projection labels first Bundle confirmation as USB.
- Added encrypted-only archive version 4 with transient public phone/host
  assertions, no names/keys/session credentials and no saved-copy cache writes.
  Both the phone signature and verified archive host signer must authenticate;
  canonical bounded metadata is checked before route mutation. Equal replay and
  older claims are no-ops; expired claims remain non-dialing hints only.
  Root-owned jobs include this metadata with selected work and report truthful
  committed phone-binding counts. Versions 1-3 retain their contracts.
- Actual four-service root jobs completed an isolated five-encrypted-file
  exchange with desktop/phone/phone-to-phone messages, USB receipts, complete
  control retirement, an Events restart and cached replay without duplicates or
  rearmed work (10.343s). Private profile/session data never serialized; metadata
  stayed out of caches and actual jobs learned endorsed return bindings.
  Focused wrong-signer/tamper/idempotent metadata smoke passed in 0.132s; raw
  refusal/transient-cache metadata smoke in 0.060s. Native remote phone smoke
  remains passing (0.498s); catalog parity passed (0.028s). ADR-106 records scope.
- Phone WSS/mailbox recovery, peer sites, saved copies/shelves, browser import
  and broader B3/B7/network/field/release acceptance remain open. No full gate,
  broad tests, dependency change, push, Actions, tag or publication was run.

### 109: Guarded Phone Mailbox Recovery (smoke checked)

- Added a separate hosted-mailbox protocol with canonical bounded page/delete
  requests. Each phone's current SDK-signed authorization must name the exact
  secured requesting host; expired routing hints grant no read/delete rights.
  Legacy mailbox requests retain their desktop-only recipient boundary. Whole
  authorization and cleanup batches validate before SQL mutation; deletes bind
  each event to its actual recipient and commit atomically.
- Phone groups share the existing four Events-owned mailbox source clocks,
  20-second interval and two-second operation bound. At most eight signed claims
  fit the unchanged per-frame record limit and spend the existing directional
  record quotas. At most four bounded cursors cover all held phones; only one
  page of committed cleanup IDs/owners is retained. No per-phone network worker,
  new source capacity, shortened poll window or extra dial was added.
- Production path selection reads authenticated SDK support on current signed
  mailbox connections. Hosted-capable sources carry phone originals and return
  controls, including cautious/mailbox-only operation. Whole pages authenticate
  before consumption; held keys commit their own messages/receipts before any
  deletion. Failed cleanup retains exact ownership. Terminal return work can
  retire on its exact verified mailbox retention proof; ordinary receipts still
  require recipient-signed consumption. The no-connection copy describes direct
  reach without denying possible mailbox delivery.
- Focused core smoke passed (0.275s), covering nine-phone group rotation,
  wrong-secured-host refusal, atomic foreign-recipient cleanup refusal,
  invalid-page refusal, commit-before-delete, cleanup retry, actual signed
  receipt/terminal consumption and desktop inbox isolation. Existing desktop
  recovery smoke passed (0.181s); catalog key/argument parity passed (0.040s).
- One actual three-application HTTP/native cautious-mode phone-to-phone smoke
  passed (61.265s): disconnected recipient's named In mailbox commitment,
  recipient phone commit, signed Delivered/Beacon-mailbox receipt, separate
  desktop inboxes and no ordinary contact dialing. It used the unchanged
  production request window/recovery clocks. Initial fixture JSON used `to`
  instead of the documented strict `recipient` field and was refused; correcting
  that test input required no product relaxation. ADR-107 records this scope.
- Phone WSS recovery, peer sites, saved copies/shelves, browser import and
  broader B3/B7/network/field/release acceptance remain open. Only focused smoke
  checks ran; no full gate, broad matrix, dependency change, push, Actions, tag,
  release or publication occurred.

### 110: Phone Delivery and Recovery Through Owned WSS Sources (smoke checked)

- Shared the existing approved Internet manager with held-phone codecs. A source
  retains its one connection, sole reader, bounded live/history payload queues,
  query owner and existing policy/source/traffic/retry limits. One filter covers
  only the desktop and authenticated held keys. A local membership generation
  lets the existing history worker update the same subscription after Join,
  invalidate older reconciliation evidence and recover the updated retained set.
- Added SDK-authenticated held-recipient Internet consumption, atomically
  committing the phone's own message/control with its exact source checkpoint.
  Busy admission retains the existing bounded discovery journal and priority
  semantics. Encrypted journal owner bindings and startup `(owner,message ID)`
  anchors preserve phone identity; legacy desktop records remain readable.
  Unknown recipients and retired invocation owners cannot create progress.
- Phone returns now share authenticated parent-source hints and the same bounded
  fallback owner. Only the guarded WSS manager can produce a private matching-OK
  fact for terminal retirement. Public acceptance cannot deliver an original,
  create mailbox retention or retire an ordinary receipt. No extra phone client,
  source slot, database, worker, endpoint, dependency or limit was introduced.
- The new core smoke first reproduced the phone-recipient rejection, then proved
  phone-owned consumption, per-source checkpoints, unknown-recipient refusal,
  restart/replay deduplication, stale-owner refusal and desktop inbox isolation.
  Existing desktop journal and terminal-source smoke checks also passed (0.257s
  combined). Phone checkpoint/mailbox regression smoke passed together (0.320s).
- The actual TLS/WSS phone smoke passed with joining after an established
  connection, Queued after public OK while the recipient was offline, retained
  original recovery after restart, recipient-signed Delivered/Internet, complete
  receipt/terminal retirement and one source connection per host. Both completed
  stores reopened with exact source-bound original/control checkpoints and no
  rearmed work. The focused desktop WSS exchange passed alongside it (0.426s
  combined). Final phone WSS smoke passed after the immediate membership-fact
  invalidation check (0.261s); real PIN-scoped phone HTTP Join/message smoke passed
  (0.826s). ADR-108 records scope; broad Internet/phone qualification stays open.
- Peer sites, saved copies/shelves, browser import, safety/squares and later
  handover work remain unfinished. Only focused smoke checks ran; no full gate,
  broad matrix, field check, push, Actions, tag, release or publication occurred.

### 111: Authenticated Peer HTTP and Session Site Grants (smoke checked foundation)

- Added ordinary HTTP/1.1 over `/beacon/http/1.1` on existing admitted private
  connections, with secured-key/family/source/policy revalidation and existing
  two-second request, stream, byte and SDK memory owners. Mailbox-only grants
  cannot negotiate this private protocol. No new address, dial or connection
  authority was added. HTTP headers/request/response are bounded to 8/64/256 KiB;
  wire metadata/trailers are bounded and oversized replies fail closed.
- Both boundaries strip cookies, credentials, hop/forwarded metadata and Beacon
  capabilities, refuse service-worker requests and fix sandbox/no-sniff/no-store
  response policy. Page markup stays unchanged. Private context distinguishes
  peer sites from local subpath rendering: command proxies skip base injection
  and prefix redirects; PHP script/document paths use the site's own root.
- Wired the real application publisher through a saved-contact-only, single-row
  authenticated book lookup. A separate Sites handler dispatches only captured
  session grants, never the shared dashboard/API/router. Default LAN/local sites
  remain refused. Grants bind slug/path/kind/configured visibility, retire on
  changed mounts/stop/shutdown and cancel serving/final response writes. Private
  bounded catalog pages carry no filesystem/command/environment/petname data.
- Added operator-only private grant reads and strict Origin/CSRF-protected
  mutations, plus actual `sites shared`, `sites share SLUG --confirm peers` and
  `sites unshare SLUG`. These change invocation memory only, never site folders.
  English/Banglish help and diagnostics retain catalog parity.
- Wire privacy/bounds/worker/markup/canceled-grant smoke passed (0.026s). Actual
  two-application native serving/contact/consent/catalog/API-isolation/revocation
  smoke passed after final guards (0.393s). Real main/CLI grant smoke and that app
  smoke passed together (0.791s); command markup smoke passed (0.048s); catalog
  key/argument parity passed (0.025s). An initial new test expected 403 for a
  reserved dashboard path; the deliberately separate namespace returns 404.
  Correcting the new assertion required no product policy relaxation.
- ADR-109 records the foundation. Local per-site gateway ports, launcher pages,
  fresh remote Reachable now presentation, path selection/fallback and complete
  B6/S5 acceptance remain unfinished. Then continue saved copies/shelves,
  browser import, safety/squares and the rest of the full handover. No full gate,
  broad matrix, dependency change, push, Actions, tag, release or publication ran.

### 112: Peer-site Browser Gateways and Fresh Home Entries (smoke checked)

- Added Sites-owned per-host/site loopback origins on distinct 7400–7999 ports,
  sharing the command-site reservation table. Exact metadata lookup plus an actual
  HEAD response precede advertising a URL. ReverseProxy retains unchanged peer
  markup, bounded secured transport, fixed sandbox and credential/worker refusal.
  Shutdown cancels and joins gateway/API/maintenance operations and releases all
  listeners; unexpected server failure reaches the existing Sites restart owner.
- Added localized owned launchers naming the full host key, live/offline state
  and a root link. Local Beacon fonts/themes/Beam stay separate from sandboxed
  peer documents. Actual responses expire within 60 seconds, and losing the
  admitted private path removes positive labels immediately. Automatic checks
  reuse the existing cached OS activity allowance without another monitor owner.
- Wired operator-only catalog/open/remote APIs, real remote-list/remote-open CLI,
  lazy Sites contact browsing and explicit share/stop controls. Home reloads find
  existing gateways through a private status hint. Browser monotonic expiry and
  failed-read clearing prevent stale live labels. Offered metadata is not live
  evidence. First-load excess was fixed by moving controls/copy into lazy Sites;
  unchanged 100 KB checks passed at 99,615 bytes en and 99,992 bytes bn.
- Actual native application and real main/CLI smokes passed together (1.209s),
  including two distinct ports, unchanged content, worker refusal, offline state,
  listener cleanup and a CLI-opened actual launcher. Catalog parity passed
  (0.033s). One actual-main browser smoke passed UI share/browse/open, sandbox
  storage refusal, fresh Home reload, revocation and no external/capability
  forwarding. Inspected the 390px dark launcher with loaded fonts and wrapped
  host key. A driver assumption toggled an already-open menu closed; reading its
  expanded state repaired the focused driver without relaxing product checks.
- ADR-110 records this checkpoint. Path selection/fallback, saved copies/shelves,
  browser import, safety/squares and complete B6/S5 remain open. Generated demo
  resources stay explicitly labelled sample data. Only focused smoke checks ran;
  no full gate, broad matrix, dependency change, push, Actions, tag, release or
  publication occurred.

### 113: Measured Native Site Paths and Safe Fallback (smoke checked)

- Replaced fixed family order in the real site transport with Links-owned
  connection selection. Current authenticated observations and private policy
  admit at most one candidate per route/transport class, eight total. Bounded
  actual secured protocol responses choose the quickest response without sending
  duplicate HTTP headers/bodies. Losing streams and comparison work join before
  the winner serves a request. Cache lifetime is at most 60 seconds and ends on
  changed candidates, failure, policy withdrawal or owner shutdown.
- Added route/transport ordered fallback only for body-free GET/HEAD. Ambiguous
  form requests are never replayed. Bounded failed-route cooldowns reuse the
  existing first retry delay/jitter. No source, address, dial, connection, stream,
  payload or byte allowance was added. Wider unknown topology stays Internet;
  no broader Beacon classification is invented by this checkpoint.
- Inspection found native HTTP still used the LAN ten-second deadline despite
  earlier ADR prose claiming two seconds. Both HTTP boundaries now explicitly
  use the existing two-second operation policy. Selection/fallback has a
  four-second outer bound; local browser writes allow six seconds to return it.
  Unrelated protocol and native socket policies remain unchanged.
- One focused actual TCP/QUIC smoke passed quickest protocol response, fresh
  reuse, failed-route cooldown, GET fallback, no POST replay and immediate policy
  withdrawal (0.400s). Actual gateway/application and real main/CLI smokes passed
  with the selector (1.210s). ADR-111 records the distinction between response
  time and unqualified throughput/wider-network behavior.
- Continue saved copies/shelves, browser import, safety/squares and the full
  handover. Broad NAT/relay/path-loss/GP-8 and B5/B6/S5 acceptance remain open.
  Only focused smoke checks ran; no full gate, broad matrix, dependency change,
  push, Actions, tag, release or publication occurred.

### 114: Browser Encrypted Bundle Import (smoke checked)

- Added browser-selected encrypted file import to the existing root-owned single
  bundle job. Start takes size/passphrase, never a filesystem path or filename.
  Sequential 24 KiB decoded uploads fit the unchanged 40 KiB strict mutation
  boundary. All requests retain operator, current UI CSRF and Origin checks;
  archive, read, encrypted-work and resource limits remain unchanged.
- One worker owns exclusive private rooted writes, exact offset acknowledgments,
  current progress and five-minute idle retirement. Refresh recovers status and
  cancel controls. Interruption requires cancellation/reselection, without a false
  resume claim. Cancel/failure/shutdown join I/O and remove temporary ciphertext.
  Only the existing authenticated age/signed-archive importer then applies
  Events, Contacts and phone/proof content, preserving idempotency and counts.
- Added English/Banglish import form, file/passphrase validation, upload progress,
  cancellation and input clearing in the lazy Offline files module. No secret
  browser persistence, initial Home payload or remote request was added. Generated
  demo remains labelled sample data; no feature milestone was promoted.
- Focused owner smoke passed bounds/order/progress, partial cancellation, joined
  workspace cleanup and late-chunk refusal (0.390s); catalog parity passed
  (0.148s). Actual-main Chromium smoke imported six queued messages from 66,291
  encrypted bytes, then re-imported without duplicates using six total bounded
  chunk requests. Sender messages stayed Queued until a receipt is returned.
  Operator refusal, CSRF, input clearing, local storage and no-external-request
  checks passed. Inspected the dark 320px form without horizontal overflow.
  Fixture isolation now waits for active restrictive policy rather than treating
  a saved-setting 204 response as completed reload.
- ADR-112 records the scope. Saved copies/shelves, safety/squares and full B7/
  later acceptance remain unfinished. Only focused smoke checks ran; no full
  gate, broad matrix, dependency change, push, Actions, tag, release or publication
  occurred.

### 115: Signed Static-site Publisher (smoke checked foundation)

- Added a separate canonical signed saved-site manifest with full-file/chunk
  BLAKE3, exact host/slug binding, sorted portable paths, static rendering flags
  and signed as-of time. The existing ZIP/SHA-256 archive format is unchanged.
  Promoted already-pinned BLAKE3 v1.4.1 to direct use: MIT, Go 1.22, unchanged
  checksum/module version and unchanged product Go floor.
- The actual Sites owner now admits one asynchronous static capture builder
  under an exact current site grant. It reads regular source bytes through a
  root, excludes hidden/local configuration data, refuses symlinks, detects
  changed reads and writes bounded private content-addressed chunks. Original
  offline file/path/size ceilings remain; completed publications share 128 MiB,
  including manifests, plus one bounded staging capture and at most 256 jobs.
- Added secured-only capture/status/manifest-part/chunk endpoints through the
  existing contact/native HTTP boundary. They expose no filesystem paths or new
  dashboard routes. Every chunk is rehashed before serving. Grant revocation
  cancels serving/final writes; shutdown joins capture readers/workers and removes
  private workspaces. Cleanup failures reach the existing Sites owner.
- Focused snapshot smoke passed exact bytes, multi-chunk/full-file hashes,
  metadata exclusion, signer/site binding, altered/duplicate manifest refusal,
  stored-chunk tampering and joined cleanup (0.114s). Actual two-application
  native smoke passed publication, signed manifest/chunk transfer, unshared-site
  refusal and revocation (1.628s). No broad matrix or full gate ran.
- ADR-113 records the foundation. Recipient SQLite/resumable storage, Keep a copy,
  offline launcher/gateway fallback, shelves, safety/squares and full GP-6/B7
  remain unfinished. Generated demo catalogs remain sample data. No push,
  Actions, tag, release or publication occurred.

### 116: Encrypted Resumable Saved-site Storage Core (smoke checked)

- Added bounded pure-Go SQLite state for authenticated saved-site manifests and
  content-addressed chunks. Existing SDK self-encryption protects manifest/site
  choices, completion state and binary bytes, with domain/digest binding and an
  owner proof. Public hashes/sizes are indexes. No new cryptographic primitive,
  key derivation or dependency was introduced.
- Begin/verified chunk writes survive restart. Missing refuses corrupted data
  instead of repairing it; Finish rechecks every chunk and whole-file hash before
  atomically publishing the encrypted completion fact. Copy/range reads verify
  data, and Forget preserves chunks referenced by other resumable/complete copies.
  Private roots, cancellation/joined close, row-selection bounds, capacities and
  fixed SQLite file limits constrain local work. Nothing executes source code.
- Changed native chunks/manifest parts to 16 KiB: a former 128 KiB chunk exceeded
  the existing entire 59,000-byte socket minute allowance. Site/file/manifest and
  all HTTP/time/traffic ceilings remain fixed. WAN funding/retry/throughput
  acceptance is still open; no broad path claim follows from the smaller unit.
- Focused store smoke passed restart/resume, incomplete-copy refusal, complete
  binary reads, SQLite/WAL encryption, wrong-key refusal, shared-chunk preservation,
  corruption refusal and explicit deletion (0.134s). Snapshot/store focused checks
  passed together (0.166s); actual native application publication passed with the
  new chunk size (0.859s). ADR-114 records scope and remaining work.
- This is still a core integration checkpoint. Root Keep jobs, resumable manifest
  acquisition, actual recipient downloads, controls and labelled offline gateways
  remain next, followed by shelves/safety/squares and full GP-6/B7/later acceptance.
  Only focused smoke checks ran; no full gate, broad matrix, push, Actions, tag,
  release or publication occurred.

### 117: Keep Jobs and Labelled Offline Browsing (smoke checked)

- Connected the real signed publisher, native transfer and encrypted SQLite
  recipient store with a Root-owned Keep job. It persists partial manifest bytes,
  authenticates the expected host/slug before trusting metadata, fetches only
  missing signed chunks and verifies complete files before advertising a copy.
  Constructors/default startup create no unused cache or network work.
- Added private operator API and lazy English/Banglish Keep/progress/cancel/
  explicit resume/open/remove controls, plus matching sites CLI commands. A
  current job retries transport failures on the existing jittered policy ladder;
  cancel interrupts I/O/backoff while retaining committed bytes. Restart preserves
  progress and requires an explicit Continue. Root close joins workers/readers
  before SQLite close; directory and original resource limits remain intact.
- Sites now serves immutable verified copies through separate loopback origins
  and owned launchers marked Saved copy, as of with the signed date/full host key.
  Normal open falls back when live proof is unavailable; live read failures may
  redirect to the labelled launcher rather than silently changing live content.
  Saved GET/HEAD retains fixed sandbox/worker/credential policy; forms are refused.
  Removal/replacement cancels/closes/joins the old gateway and returns its port.
  A post-listener cache check prevents late forgotten origins from publishing.
- Saved entries are excluded from network maintenance so they cannot starve live
  freshness. Home reload discovers ready copies through the existing private lazy
  hint. Deliberate native HTTP can renew old reach evidence on a still-admitted
  secured socket, with exact source/policy checks and original time/traffic limits.
- Actual application/CLI smoke passed save, restart with host stopped, separate
  active live/copy origins, labelled saved HTML, read-only forms, waiting-job
  cancellation and Forget closing the origin (1.447s). Store resume/encryption/
  corruption smoke passed (0.207s), native path smoke with old display evidence
  passed (0.288s), and catalog key/argument parity passed (0.043s). Browser smoke
  passed Keep, host shutdown fallback, viewer restart, saved Home/open/removal,
  sandbox storage refusal, zero outside requests/operator forwarding; the saved
  launcher was inspected at 390px. ADR-115 records behavior and scope.
- This is implementation evidence, not full B5/B6/S5/B7 or WAN/field acceptance.
  Shelves, Safety/Squares, hardening and release/publication remain unfinished.
  Only focused smoke checks ran; no full gate, broad matrix, push, Actions, tag,
  release or publication occurred. No milestone/release criterion is promoted.

### 118: Signed Installer Shelves and Join Downloads (smoke checked)

- Added an inert signed installer tar format using the existing SDK identity and
  canonical kind-30079 domain manifest. It retains the original release checksum
  text and exact artifact/platform/architecture/size, SHA-256 whole-file and chunk
  hashes. Pack verifies every supported installer named for the selected release;
  import requires an explicit expected signer and verifies all bytes before
  publication. Unknown paths, links, extra/truncated/tampered bytes are refused.
- Existing Root bundle jobs now own shelf pack/import/clear, status/cancellation
  and cleanup. Pack stages beside the guarded destination for exclusive moves on
  removable drives; existing files and source/site folders cannot be overwritten.
  The private cache stores one verified selection plus bounded staging, with an
  SDK self-encrypted local approval. Restart revalidates complete bytes. Wrong
  owners/bad selection cannot be silently repaired by import; explicit clear is
  available. Replacement/clear cancels and joins readers before removal.
- Separate installer bounds are 32 files, 128 MiB/file, 512 MiB content, 256 KiB
  manifest and 64 KiB checksum text. Downloads have four slots and one 256 KiB
  chunk buffer each. Original message/site/encrypted archive/network/traffic
  ceilings are unchanged. Constructors and empty default startup add no cache,
  download link or network work, and no fifth service was introduced.
- The LAN Join screen now lists all imported platforms with version, signer,
  SHA-256 and signed file list. Exact LAN/Host/UI ownership remains, with GET/HEAD,
  single ranges, attachment/sandbox/nosniff headers, verified chunk reads and
  cancellable bounded streaming. Phone sessions grant no operator/PIN capability.
  English/Banglish copy and wrapped 390px presentation use the existing resources.
  Matching `bundle shelf pack|import|list|clear` commands use private operator/
  Origin/CSRF APIs. Network's lazy offline panel recognizes shelf job status
  without presenting it as an encrypted message export/import.
- Core smoke passed wrong-signer/tamper refusal, three platforms, restart and
  verified cross-chunk ranges (0.171s). Actual application/CLI smoke passed pack,
  import, restart, private metadata refusal, Join links, exact fixture SHA-256
  bytes and clear revocation (0.766s). Catalog parity passed (0.050s). Browser
  smoke passed current shelf status in Network, Join at 390px, signer/checksum
  controls, download and zero outside requests; the render was inspected.
- ADR-116 records bounds, trust and remaining scope. These inert fixtures are
  not real installers. Release shelf production/signing, actual installations,
  USB/device field proof and full B7/B9 remain open, alongside Safety/Squares,
  other network integration and broader acceptance. No milestone is promoted.
  Only focused smoke checks ran; no full gate, broad matrix, push, Actions, tag,
  release or publication occurred.

### 119: Private First-run Identity Backup and Restore (smoke checked)

- Added SDK NIP-19 recovery codes for the installation's existing scalar, with
  bounded canonical decoding, existing scalar validation, owner-only protected
  file publication and normal permission-checked reload. Equal restore is
  idempotent; different/invalid/competing keys are not replaced. The recovered
  event and libp2p peer identities match exactly. No new crypto/version is added.
- First-run now offers optional script-free backup/restore before Start. Backup
  explicitly creates/loads only the key and reveals its code; config/state,
  autostart and source folders are untouched until normal completion. Restore
  clears the submitted secret from the next page. Initial GET/preferences still
  create no key. English/Banglish copy states that the unencrypted code gives
  its holder the identity and does not recover messages, contacts or phone keys.
- Protected the wizard with an invocation-only random capability path in
  addition to exact Host/Origin and cross-site refusal. Fixed public font/mark
  assets reveal no private path. Code values never enter URLs, hidden fields,
  config/state or owned logs; form and response limits remain. A real browser
  caught the no-referrer header converting form Origin to null; changed its
  policy to same-origin while keeping strict Origin refusal intact (ADR-117).
- Focused identity smoke passed recovery, replay, replacement refusal and bad
  code nonmutation (0.061s). Real first-run capability/backup/restore/completion
  smoke passed (0.113s), existing setup/preferences smoke passed (0.111s), and
  catalog parity passed (0.055s). Browser smoke passed explicit backup, fresh
  restore, both setups, matching event/peer identities, secret clearing, 390px
  layout and no outside request. Its redacted render was inspected.
- This is an identity/first-run checkpoint, not complete Safety. Runtime backup
  controls, quiesced panic wipe, managed-state/source exclusion, provider page,
  Squares and wider acceptance remain open. No milestone is promoted. Only
  focused smoke checks ran; no full gate, broad matrix, push, Actions, tag,
  release or publication occurred.

### 120: Runtime Safety and Quiesced Panic Wipe (smoke checked)

- Added private lazy Safety controls for runtime recovery-code backup, exact
  `WIPE BEACON` confirmation and provider/relay/hosted-phone disclosures. Secrets
  clear on Hide, navigation, language and visibility changes; GET/HEAD never
  disclose them. Operator capability, fresh CSRF and exact Origin remain required.
  English/Banglish resources keep the original initial Home budget unchanged.
- The actual main owner flushes acceptance, refuses other requests, cancels and
  joins services, stores, transfers, saved-site gateways, HTTPS, discovery and
  background owners before deleting known managed paths. Its existing listener
  serves a private memory-only terminal receipt; it exits without recreating
  keys/databases. Failed quiescence prevents deletion and a disconnect cannot
  claim success. A kernel-backed state lock prevents a second main or setup
  mutation from keeping/recreating the same state during shutdown/wipe.
- Deletion is bounded to the bound installation's identity/temporary keys,
  encrypted databases/SQLite sidecars, runtime metadata, local TLS keys/certs and
  managed offline cache. Directory/identity checks and anchored filesystem roots
  reject replacement/symlink widening. Config, source files, unknown files and
  the inert lock remain. On-screen limits state no secure-erasure guarantee for
  storage hardware, memory, browsers, backups, OS trust stores or other peers.
- Added canonical managed-state/source exclusion before startup identity writes,
  optional first-run source selection, reload and Sites publication. Explicit
  registered ancestors/descendants are refused; collection containment requires
  a scanner-excluded child. No fifth service, new dependency or resource-budget
  increase was introduced. The labelled static demo includes the lazy assets.
- Focused core/setup smoke passed deletion/nonmutation, source refusal and lock
  ownership/release. Actual-main smoke passed private metadata, recovery backup,
  second-instance refusal, typed wipe, terminal receipt, real exit and preserved
  config/unrelated data (0.824s). Catalog parity and initial Home budget passed.
  The actual browser smoke passed runtime backup/hiding, provider text, typed
  confirmation, verified deletion/exit, preserved sources and 390px layout with
  no outside requests. ADR-118 records ownership and limitations.
- Cautious-mode presentation, Squares, saved-copy redistribution and wider
  platform/field/release acceptance remain open. No milestone is promoted. Only
  focused smoke checks ran; no full gate, broad matrix, push, Actions, product
  tag, release or publication occurred.

### 121: Live Cautious-delivery Controls (smoke checked)

- Connected Safety's lazy English/Banglish control to the existing enforced
  delivery policy through private operator/Origin/fresh-CSRF mutation. Enabling
  saves cautious, mailbox-only and Beacon mode together. Disabling clears the
  direct-path restriction while retaining Beacon mode. Mode and cautious saves
  share a serialized read/modify/save owner and preserve unrelated settings.
- The real watcher applies the policy and replaces affected transports. Safety
  displays saved and active choices separately, pending application and remaining
  direct connections. Missing/unreadable saved config cannot invent a choice.
  A save acknowledges persistence, not finished shutdown. Existing policy guards
  and incompatible-mode validation remain authoritative; no mailbox means queued.
- Added `network paths --cautious on|off`, mutually exclusive with --mode, and
  localized help. Scoped catalogs/assets and the inert generated demo are current;
  the original Home/resource/traffic ceilings remain unchanged. Old unused Safety
  placeholder copy no longer falsely says the implemented tools are absent.
- Actual-main/CLI smoke passed malformed/duplicate boolean refusal, coherent
  persistence, unchanged profile, active cautious policy with zero direct
  connections, incompatible-mode refusal and Beacon-only restoration (0.856s).
  Existing scoped policy/mode-saver smoke also passed. Actual browser smoke
  passed saved/active on/off, backup/hiding, typed wipe/receipt, real app exit,
  preserved config/source, 390px layout and no outside requests. Catalog parity
  and initial Home budget passed. ADR-119 records the boundary and evidence.
- Squares has no implementation yet and is next, with 3-hop/dedup/per-author rate
  limits, muting, scoped public channels and explicit listing consent still open.
  Saved-copy redistribution and broader network/platform/field/release work remain
  unfinished. No milestone is promoted. Only focused smoke checks ran; no full
  gate, broad matrix, push, Actions, product tag, release or publication occurred.

### 122: Scoped Public Squares Backend (smoke checked)

- Added exact public network/provider/area channel names and SDK-signed posts.
  Explicit joins are session-only. Each forwarding grant binds the original
  post, previous grant, recipient and hop; the secured sender and final recipient
  must match. Three hops are the maximum, and a fourth/shortened chain is refused.
  Named scopes do not assert ISP/location membership or perform outside lookups.
- Events owns the encrypted retained frames/mutes, durable dedup/rate inventory
  and bounded gossip worker in the existing messages.db. Limits are eight scopes,
  200 retained posts, 50/query, 256 mutes/rate authors, 10,000 dedup IDs, seven-day
  retention, five new IDs/author/admission minute, 4096-byte bodies and 32 KiB wire
  exchanges. Existing message/SQLite/network/resource ceilings remain unchanged.
  Duplicates cost no quota; a shorter valid witness improves forwarding without
  adding a post or renewing expiry. Muted authors are filtered before API output.
- The native exchange uses already admitted connections and existing authenticated
  HTTP/stream/traffic guards, with no new dial/listener/service. Explicit interest
  intersection and one exchange/second bound gossip. Membership cancellation joins
  pending work before withdrawal is acknowledged. Events/root shutdown joins the
  worker before database close, including panic wipe. Cautious mode blocks public
  peer traffic through the existing live policy.
- `[messages] squares = true` is the default. Disabling revokes participation;
  re-enabling/restart cannot silently restore it. Other services/private-message
  policy do not depend on this flag. Private operator APIs support explicit join,
  post, read, leave and persistent mute. Local acceptance does not claim public
  delivery. Safety copy distinguishes public posts from encrypted direct messages.
- Focused core smoke passed 3-hop/counter-reset refusal, dedup/shorter-route and
  author quota, mute filtering, encryption, restart and pending-exchange withdrawal
  (2.349s). Two actual mains passed native post delivery, private metadata, exact
  author/body/hop evidence, ordinary HTTP refusal, mute/leave and feature off/on
  revocation (5.608s).
  Actual-main wipe/cautious smoke (1.317s), catalog parity and initial Home budget
  passed. ADR-120 records the bounds and scope.
- Squares dashboard/CLI and per-site public listing consent remain next; this
  backend checkpoint does not complete B8. Saved-copy redistribution and broader
  network/platform/field/release work remain. No milestone is promoted. Only
  focused smoke checks ran; no full gate, broad matrix, push, Actions, product
  tag, release or publication occurred.

### 123: Squares Dashboard and CLI Controls (smoke checked)

- Added lazy Public Squares and Direct messages views inside Messages. Existing
  conversation controls/handlers stay intact, and choosing a conversation returns
  to its direct view. Public copy explains scope-name limits, readable/copied
  posts, temporary participation and local acceptance without delivery proof.
  An exact scope and unchecked public-consent checkbox are required to join.
- The real private API now drives join/leave, scoped posting, author mute/unmute
  and retained posts. Mutations fetch a fresh nonce and retain existing operator/
  Origin boundaries. Responses/epochs are checked; old-scope/known-muted rows
  cannot render. Bodies are text, with pre-request UTF-8 bounds and no automatic
  URL/HTML execution. Polls stop outside the active visible public view.
- Keyed controls preserve scoped drafts, focus/caret and language changes.
  English/Banglish resources reuse Beacon fonts/themes/tokens, keep the original
  initial Home limit and wrap public keys/scopes/body text. The labelled inert
  demo contains the new assets and still grants no operator/mutation capability.
- Added Messages Squares CLI list/join/leave/post/mute/unmute and discoverable
  localized help. Public confirmation, scope/body and option checks precede
  installation lookup; JSON results report real API evidence. No server discovery
  or direct file/config/key mutation is added.
- Actual two-main/CLI smoke passed explicit confirmation, native public post,
  list, uppercase-key mute/unmute, leave and feature revocation; existing area
  help passed in the same focused selection (4.653s). One two-app browser smoke
  passed public consent/reset, scoped drafts, Banglish binding, poll focus/caret,
  native post, literal unsafe markup, server mute, an actual direct message from
  the muted public author and withdrawal/owner exit. Inspected English/dark 390px
  output had no overflow/outside requests. Catalog parity and initial Home budget
  passed. ADR-121 records the boundary and evidence.
- Per-site public listing consent/gateway authority is next. Squares is not
  complete until that work and wider acceptance are satisfied. Saved-copy
  redistribution and the remaining network/platform/field/release work stay open.
  No milestone is promoted. Only focused smoke checks ran; no full gate, broad
  matrix, push, Actions, product tag, release or publication occurred.

### 124: Per-site Public Square Sharing (smoke checked)

- Added explicit per-site/per-scope public sharing and stop controls in Sites,
  signed bounded site listings in Public Squares, and matching private API/CLI
  commands. Joining a scope or sharing with contacts never publishes a site.
  Existing site/config files are not written. The labelled demo was regenerated.
- Root stages a fresh inactive source/scope/nonce grant and activates it only
  after signed admission. Grants expire within seven days and are session-owned;
  source changes/removal, stop, leave, feature disable and service exit revoke
  access. Rejoining cannot resurrect old consent. Separate scope leases preserve
  earlier grants when the user joins an unrelated scope.
- Native public site access checks the secured peer's declared scope, exact
  source grant and live policy without adding contacts, publishing a contact
  catalog or dialing listing URLs. Existing protocol/source/request bounds and
  credential stripping remain. Stream writes retain the operation lease.
- Public site openings resolve an authenticated retained nonmuted post by ID and
  require a real native HEAD. Gateways have separate host/site/scope/nonce origins,
  a scope-labelled launcher, CSP sandbox and owned withdrawal/expiry cleanup.
  They cannot inherit contact authority or fall back to a contact's saved copy.
  Public Keep/redistribution remains a separate unfinished task.
- Final actual-main native smoke passed per-site confirmation, native listing,
  CLI share/open, unchanged sandboxed bytes without contacts, independent joins,
  leave/rejoin refusal, fresh nonce/origin and viewer retirement (9.242s). Existing
  contact sharing/gateways passed with the first public smoke (8.822s). Existing
  Squares service smoke passed (2.360s), catalog parity and initial Home budget
  passed. One actual two-main browser flow passed cancel/confirm, signed listing,
  launcher, sandbox/cookie isolation, stop and 390px layout. Final screenshot was
  inspected with no outside requests/page errors. A final consent-check ordering
  error was corrected and the affected native/browser flows passed again.
- ADR-122 records the authority and evidence. All wider milestone/field/release
  acceptance stays open. Only focused smoke checks ran; no full gate, broad
  matrix, push, Actions, product tag, release or publication occurred.

### 125: Contact Saved-copy Redistribution (smoke checked)

- Added explicit per-copy session sharing and stop controls for complete saved
  copies, with sorted native contact catalogs and immutable copy/nonce transfer
  paths. Keeping local bytes does not publish them. The inert grant table belongs
  to Sites; stop/forget/replacement/invalidation/exit revoke it, and restart does
  not restore consent. Existing native contact/source/traffic bounds remain.
- Downloads now separate the connected keeper from the original signed publisher.
  A root-owned Keep job pins the offer ID/nonce, verifies the original SDK manifest
  and all bytes, preserves signer/as-of evidence and does not add a signer contact.
  Existing encrypted progress/backoff/cancellation remain; a keeper's older copy
  cannot silently delete a newer local copy. Chunk reads require membership in
  the complete authenticated manifest and cannot expose unrelated cached hashes.
- Added matching private API/CLI and lazy English/Banglish Sites controls. Contact
  browsing can show saved offers independently of live offers. Offer metadata is
  labelled unverified until download; verified results keep the existing labelled
  saved origin, as-of launcher and CSP sandbox. Demo assets were regenerated.
- Actual three-main native smoke passed original host offline, explicit consent,
  catalog/transfer through the keeper, CLI, unchanged signer/as-of, no added signer
  contact, saved gateway/launcher, stop, new nonce and restart revocation (2.109s).
  Existing store resume/integrity smoke passed with chunk scope checks (0.204s),
  and existing Keep CLI/gateway smoke passed after refactoring (1.202s). Catalog
  parity and the initial Home budget passed. One actual three-main browser flow
  passed cancel/confirm, native download, saved/as-of opening, script sandbox and
  retained receiver bytes after stop. Final English/dark 390px output was
  inspected with readable title/actions and no overflow/outside requests/errors.
- Screenshot review fixed a saved-card layout squeezed by the added action. An
  empty include-hidden app list now serializes as [] so keepers without local
  folders show the correct empty state. ADR-123 records the boundary and evidence.
- Public-scope Keep/offer/redistribution and automatic saved-provider lookup/
  fallback remain next. Wider full-handover criteria stay open. Only focused
  smoke checks ran; no full gate, broad matrix, push, Actions, product tag, release
  or publication occurred. No full milestone is promoted.

### 126: Public Square Saved Copies (smoke checked)

- Added Keep for public static-site listings through the exact active source/
  scope/nonce grant and existing signed capture/segmented transfer, without
  adding contacts. Public Keep jobs use current scope capabilities and retain
  the listing, provider and original signer separately; leaving/disable/expiry/
  service exit cancels active work and retry waits without resurrecting on rejoin.
- Added separate explicit per-copy public sharing, signed canonical copy offers
  and scoped native downloads from a keeper with the original host offline.
  Original manifests/signers/as-of values are preserved and verified. Staging is
  inactive until signed admission; revocation, fresh nonces and session ownership
  remain. Contact/private catalog authority does not broaden. Both grant types
  share the 256-entry bound and an aggregate manifest-wire byte cap.
- Added matching private API/CLI, public Keep controls and per-copy scope dialogs
  in lazy English/Banglish Sites/Messages modules. Verified results use the
  existing labelled saved origins and CSP sandbox. Demo assets were regenerated.
  Public copy metadata remains a claim until original-manifest verification.
- Fixed the existing CLI's curve-key validation of post IDs; canonical IDs now
  have their own validator, while actual public keys retain SDK curve checks.
  Focused regression covers non-curve IDs for open/Keep. Public copy dates are
  bounded by offer expiry and checked before browser formatting.
- Actual three-main native smoke passed source Keep, no contacts, original host
  offline, explicit copy consent, native offer/download, original signer/as-of,
  independent joins, no resurrection, new nonce and cancellation during retry.
  Final public/ID selection passed (11.362s). Existing contact redistribution,
  catalog parity and complete initial Home budget passed in a focused selection.
  One three-main browser flow passed cancel/confirm, signed offer, Keep through a
  keeper, saved/as-of launcher, original sandboxed page and retained receiver
  copy after stop. Final English/dark 390px screenshot was inspected with no
  overflow/outside request/page error. Concurrent fixture scope names were made
  unique and exact-publisher selection fixed before isolated final smoke runs.
- ADR-124 records authority and evidence. Automatic saved-provider lookup/fallback
  and wider full-handover acceptance remain open. Only focused smoke checks ran;
  no full gate, broad matrix, push, Actions, product tag, release or publication
  occurred. No full milestone is promoted.

### 127: Automatic Saved-site Fallback (smoke checked)

- Open retains the existing live path order and verified local cache, then can
  start an owned automatic Keep job to find an exact signer/slug copy through
  already connected permitted sources. Contact lookup requires accepted keepers;
  public lookup retains the original scope and filters muted providers. Provider
  snapshots are connection-bounded; at most four eligible sources are queried
  per attempt. No new dial/address source, contact, join or publication is added.
- Exact scoped native lookup reads the keeper's current active grant, avoiding
  stale announced nonces. Signed retained offers provide hints; the authenticated
  native source supplies current metadata and the original SDK manifest/bytes
  remain independently verified. Public jobs retain scope cancellation/expiry,
  source selection, encrypted progress, retry/backoff and existing cancellation.
- Open APIs preserve flat proved-origin HTTP 200 responses and use HTTP 202 for
  pending automatic work, with no speculative URL. Browser intent follows only
  its job and opens the saved/as-of launcher after verification; navigation/hidden
  state prevents stale redirects. CLI Open waits within a bounded thirty seconds
  and returns job JSON for longer work. Lazy copy/demo assets were regenerated.
- Invalid full unverified manifest progress is discarded after verification
  failure so another keeper can recover the same signed ID; verified chunks stay.
  Saved launchers identify a saved site and its original publisher, including
  non-contact public copies. Sandbox, as-of and separate-origin behavior remain.
- Actual-main contact/public fallback smoke passed consent refusal, offline host,
  CLI wait/open, exact scope, fresh nonce lookup and verified saved result (9.664s).
  Invalid-manifest/different-keeper recovery passed (0.102s). Existing Keep CLI/
  gateway smoke passed. Catalog parity and complete initial Home budget passed.
  One actual three-main browser flow passed automatic public keeper lookup,
  background verification, automatic saved/as-of launcher and sandboxed page.
  Final English/dark 390px output was inspected with no overflow/outside request/
  page error. ADR-125 records authority, limits and evidence.
- Remaining S5/WebSocket/large-download, network, lighthouse-role, desktop/install,
  field and release requirements remain open. Only focused smoke checks ran;
  no full gate, broad matrix, push, Actions, product tag, release or publication
  occurred. No full milestone is promoted.

### 128: Bounded Site Streams and WebSocket Upgrades (smoke checked)

- The existing native HTTP protocol and ReverseProxy path now stream only after
  the publisher resolves the exact session site grant. Private gateway context
  selects the streaming client; control HTTP retains its original 8/64/256-KiB
  bounds and short operation timer. No new endpoint, dial, address or dependency
  is introduced. Gateway request bodies keep their original short read deadline.
- Central site policy caps downloads at 64 MiB, WebSocket traffic at 64 MiB per
  direction, I/O idle time at thirty seconds and lifetime at five minutes, using
  bounded transfer buffers and the unchanged native resource/traffic owners.
  Response EOF/Close/cancellation releases the native leases; an owned worker
  closes unread responses on cancellation and joins shutdown. Exact source and
  public scope withdrawal remain attached through streaming and tunnel serving.
- Canonical WebSocket upgrades retain credentials/Origin/capability stripping,
  independent challenge verification, unchanged frames, bounded headers and no
  ambiguous upgrade replay. Sandbox, service-worker refusal and separate gateway
  origins remain. Known oversized resources return a bounded 413 before payload,
  without poisoning a healthy route; incomplete chunked transfers remain errors.
- Actual two-main command-site/CLI/gateway smoke passed a delayed five-MiB
  SHA-256-checked download, unchanged form, privacy, size refusal followed by a
  delayed WebSocket echo on the same connection and source-revocation closure.
  Focused wire framing/refusal smoke, existing public-site access and contact/
  public automatic saved-copy fallback passed. ADR-126 records S5's implementation
  and finite contract. Broader S5/B5/B6/path-loss/WAN/platform/field/release
  acceptance remains open. Only focused smoke ran; no full gate, broad matrix,
  push, Actions, product tag, release or publication occurred.

### 129: Desktop And Installer App-icon Wiring (smoke checked)

- Generated desktop ICO/ICNS/PNG/SVG assets from the unchanged canonical Beam
  SVG using existing development tools. Windows amd64/arm64 icon-only COFFs are
  checked in as architecture-qualified Go resource inputs, with zero timestamps
  and no executable code. Plain GUI/tray/CLI zero-CGO builds need no generator
  or runtime asset. Inno Setup selects the same multi-size icon; existing
  shortcut/uninstall-display paths inherit the executable mark.
- Linux DEB/RPM contents now install the non-terminal application-menu entry and
  scalable hicolor icon. macOS archives contain a self-contained Beacon.app;
  a host-side standard-Go post-hook validates the actual Mach-O and adds versioned
  plist/ICNS metadata without changing or duplicating executable bytes. Existing
  artifact names/architectures remain, with separate Linux/macOS build IDs.
- All six generated outputs were byte-for-byte reproducible. Native Windows
  resource smoke passed actual GUI/tray amd64, CLI amd64 and GUI arm64 files at
  seven sizes, opaque canonical pixels and handle cleanup. Every extracted 256px
  preview exactly matches its source ICO. Actual CLI version returned correctly.
  Actual macOS arm64 bundle construction preserved executable SHA-256 and passed
  plist/icon/path checks. Checksum-verified GoReleaser v2.20.3 config check and
  isolated single-target macOS build/post-hook passed, with the nested binary
  artifact path and expected version. Existing package/SBOM/identity smoke passed.
- ADR-127 and contributor instructions record regeneration and acceptance scope.
  Real installer compile/lifecycle, Explorer/shortcut/tray, macOS/Linux desktop,
  signing/release and other platform/field acceptance remain open. Only focused
  artifact smoke ran; no full gate, broad matrix, Actions, push, product tag,
  release, signing, installed trust/startup/firewall or publication occurred.

### 130: Fresh Internet Reach Evidence And Current CLI Ledger (smoke checked)

- Found that all four lighthouse roles, router mapping and spoken invites already
  have implemented session/API/CLI/UI owners. Corrected stale remaining-role/CLI
  organization wording. The actual all-four-role CLI/session smoke still passed
  (0.914s). Full role/WAN/field qualification remains separate.
- Fixed the actual Reach gap: root Network/API/CLI/drill observations now merge
  Links' native evidence with Events' current owned WSS protocol answers. Only
  matching EOSE, validated recipient-bound event, current positive publication OK
  or the existing successful SDK Ping/Pong records an answer. Bare connection,
  sent subscription, unrelated reply or local metadata read does not.
- Existing four-client/source/policy/epoch ownership and all connection/traffic/
  retry limits remain. Evidence expires after sixty seconds or earlier known
  owner/source expiry; current denial, retirement, close and stop remove it.
  Merge preserves each owner's original covered answers and validity instead of
  renewing timestamps or borrowing another owner's coverage. Endpoint evidence
  remains private and under the original 512-byte target bound.
- Actual signed-book/guarded TLS/WSS/SDK/Events smoke passed independent source
  close and policy withdrawal, silent/unrelated reply refusal, positive matching
  response, non-renewing reads and real socket cleanup (0.237s). Reducer expiry/
  fallback/no-resurrection smoke passed (0.042s); existing Reach CLI read passed.
  Catalog parity and complete initial Home budget passed. Removed obsolete site/
  file-unavailability copy and regenerated the labelled demo. ADR-128 records
  evidence and the still-open actual-main WSS/browser/WAN-loss qualification.
- Native trusted topology and Country/provider/filtered observation integration,
  S7/GP-8/NAT/field/platform and full release acceptance remain open. Only focused
  smoke ran; no full gate, broad matrix, Actions, push, tag, release, publication
  or remote configuration change occurred. No milestone/shipped ID is promoted.

### 131: Approved Native Lighthouse Reach Topology (smoke checked)

- Added signed seed manifest v3: per-entry own-network/domestic/abroad assertions
  are bound to one to eight signed audience prefixes and an introduced observer
  in the same list. No IP geolocation guess, external lookup, user reach setting
  or new dial authority. Existing v1/v2 canonical signatures and all wire/list/
  entry/address/lifetime limits remain.
- The existing seed worker now caches bounded opaque verified authorities before
  connected-peer skips. Native Reach reads current actual per-connection Beacon
  answers, exact live introduced Identify observation, current source/policy,
  matching audience/secured endpoints and the same local source IP. TCP may
  sustain its observation with fresh answers on that same immutable socket;
  QUIC requires fresh Identify. Conflicts and unknown wider topology stay unknown.
  Direct LAN stays LAN; a circuit cannot borrow its relay's first-hop LAN label.
  Snapshot reads do no store, DNS, network or signature work and do not renew
  answer ages. Validity includes observer age and source expiry/revocation.
- Actual TCP/Noise/Identify/Beacon smoke produced Country only, My ISP only and
  abroad-lighthouse Internet, with exact evidence, one approved dial, non-renewing
  reads and synchronous policy/source withdrawal. Final Links smoke, including
  the existing transport-only/stale-answer boundary, passed (0.671s). Signed-book
  audience/signature/endpoint/forgery/expiry/revocation and v1/v2 compatibility
  smoke passed (0.134s).
- Private review/saved-list UI now exposes all signed audience and scope claims
  before consent in English/Banglish. One actual app/API/CLI/store 320 px browser
  flow passed (2.537s). Catalog parity and complete initial Home budget passed;
  compact assets and the labelled demo are current. ADR-129 records the contract.
- Actual failed-attempt evidence for filtered reach, full country/provider/WAN/
  GP-5/GP-8/NAT/field/platform and release acceptance remain open. No full gate,
  broad matrix, Actions, push, product tag, signing, release, publication or remote
  configuration change occurred. The full goal stays active; no shipped ID or
  milestone is promoted.

### 132: Native Filtered Reach From Actual Admitted Attempts (smoke checked)

- Connected existing guarded TCP/QUIC completion outcomes to native reach.
  Recognized TCP connect failures and QUIC errors/timeouts after actual native
  packet writes can supply negative evidence. Missing paths, bind/control,
  cancellation, policy/source/admission/resource/budget denial and locally shaped
  QUIC attempts cannot. Native Windows refusals use Winsock constants; Linux/
  other platform errno handling remains separate.
- Book-verified admissions now carry an opaque exact-source observation handle.
  A completed failure can survive its short dial cleanup while remaining bound
  to original record/seed epoch and admitted expiry. Changed/disabled sources,
  book shutdown and expiry remove it. The existing Run gater bounds recent
  failures at 2,048 exact target/endpoints and sixty seconds. No new probe,
  worker, timer, dial, default, retry or traffic allowance was added.
- Reach includes failures only alongside a current authenticated domestic
  TCP-443 answer for the same key/IP, with matching approved topology, observer,
  source and policy. Live alternate answers cannot be erased by a later failure
  on another port. The existing reducer still needs both real failed classes for
  every answering domestic TCP-443 lighthouse. Validity preserves all original
  answer/failure/source/observer bounds; reads never renew evidence.
- Actual native signed-book/scheduler/QUIC timeout/TCP refusal/TCP-443 Noise/
  Identify/Beacon smoke reached filtered, with exactly three admitted dials and
  three outcomes; approval withdrawal removed failures. It passed without skips
  in 5.18s. Focused source/admission exclusion and existing real UDP shaping/LAN
  smoke passed (final selected Links checks 5.320s). Book source identity/expiry/
  cleanup/record-replacement smoke passed (0.075s). The affected Links package
  cross-compiled for Linux amd64; broader Linux runtime proof is separate.
- ADR-130 records the ownership and evidence. Actual-main WSS/browser/WAN-loss,
  full GP-5/GP-8/NAT/field/platform/S7/default/release acceptance remain open.
  Only focused checks ran; no full gate, broad matrix, Actions, push, tag, signing,
  release, publication or remote configuration change occurred. The full goal
  and standing holds remain; no milestone or shipped ID is promoted.

### 133: Actual Main WSS Loss And Beacon Fallback (smoke checked)

- Added one focused two-main scenario through the real serve command, supervisor,
  signed seed review/approval API, contact invite/CLI, guarded WSS/SDK, native
  delivery, encrypted stores, private API and existing reach merge. The first
  message gains authenticated Internet and Beacon receipts but appears once in
  chat. The relay carries the private message/receipt/terminal exchange and sees
  no plaintext body. Closing it removes Internet reach; the next message arrives
  over Beacon with automatic mode unchanged and no active Internet connections.
- A temporary checked Go build overlay supplies only the existing local/TLS-root
  fixture fields to that selected build. Production constructor/source, product
  environment/configuration, trust stores and all other guards are unchanged.
  The script verifies and removes its owned temporary overlay after the test
  process joins. No fixture bypass is added to a shipped build.
- One 320 px English browser attaches to that same scenario and observes actual
  confirmed Internet followed by This network only after relay loss/delivery.
  No browser route/API mocks. Initial native smoke passed (0.411s); final combined
  native/browser smoke including compilation passed (6.625s). ADR-131 records
  evidence and the normal non-overlay command Reach read smoke.
- This covers local software integration, with both paths available initially;
  different-network Internet-only GP-8, physical WAN cuts/NAT/relay permutations,
  S7/public defaults/retention and field/platform/release acceptance remain open.
  Also confirmed a real implementation gap: all off-link native sockets still
  receive the Internet delivery family. Trusted domestic/provider Beacon family
  and policy handling need integration; positive reach labels alone do not fix it.
- Only focused checks ran. No full gate, broad matrix, Actions, push, tag, signing,
  release, publication or remote configuration change occurred. Full goal and
  standing holds remain; no milestone/shipped ID is promoted.

### 134: Established Native Beacon Delivery Families (smoke checked)

- Established authenticated outgoing domestic/provider connections now consume
  approved audience-bound topology as Beacon delivery paths. A bounded atomic
  view comes from the existing seed/Identify owners and actual secured source;
  it checks current identity, exact remote/local endpoints, observer lifetime,
  source epoch, curator expiry/conflicts and freshness. Unknown/abroad/stale
  topology retains Internet rules. No new dial authority, worker, timer or probe.
- Session/packet permission, private send/reception, peer evidence, hosted-message
  and HTTP path selection use the current family. Actual LAN evidence stays LAN;
  wider Beacon is distinct. Original answer ages and reception consent remain.
  Physical off-link resource/byte/destination budgets remain unchanged; the drill
  separately counts logical Internet sockets while preserving retirement ownership.
- Fixed main's delivery watcher restarting Links/Contacts and discarding live
  authority. It now wakes existing Events/Links owners; the seed router has its
  own bounded policy notification, independent of the record router. Native role/
  mapping lifetime rules and persistent retry admission remain. Lazy path copy
  names the Beacon network accurately; catalogs and the demo are current.
- Real TCP/QUIC private-payload smoke retained an established domestic Beacon
  path with Internet disabled, refused the Internet lane, added no dial, kept
  physical accounting, retained Country reach and retired on approval withdrawal
  (0.333s standalone). Final selected native scope/delivery, actual-main watcher
  no-restart and catalog smokes passed (0.790s/0.856s/0.031s). Existing mailbox-only
  native plus changed delivery smoke passed (7.207s). ADR-132 records the scope.
- New-connection/reconnect/cold-bootstrap, inbound ephemeral-port and circuit
  topology integration remain implementation work; this does not finish B5.
  Full GP-5/GP-8/NAT/field/S7/default/platform/installer/release acceptance also
  remains. No full gate, broad matrix, Actions, push, tag, signing, release,
  publication or remote configuration change; full goal and holds stay intact.

### 135: New Native Beacon Connections And Persisted Reconnects (smoke checked)

- Newly introduced outgoing domestic/provider TCP and QUIC connections can now
  use Beacon permission while Internet delivery is disabled, using a current
  independent introduced observer and exact audience-bound signed topology.
  The original signed record/seed receipt, one-use admission, peer/destination
  quotas, handshake limits and persisted retry scheduler still own each attempt.
- Pending dials bind the observer's actual source IP and original freshness/list
  expiry deadline. Observer/source/list withdrawal cancels the connection phase;
  authenticated handoff retires those pending watches and uses the existing live
  established-source policy. TCP fallback preserves that IP; QUIC refuses wildcard
  or wrong-interface sockets before admission and raw writes. Metadata supplies
  its sealed approval epoch for cancellation, without granting a dial itself.
- The actual-network smoke first failed at secured admission; the gater now
  recognizes the independently admitted pending source for that expected peer.
  The final scenario opens new TCP/QUIC sockets after disabling Internet, delivers
  private payloads only through Beacon, refuses a wrong-source UDP write, reconnects
  a dropped TCP peer through the original 24-36 second persisted retry, cancels a
  pending route when its actual observer closes and joins source cleanup after
  list withdrawal. No clock, receipt, retry due time or transport result is faked.
- Selected Links smokes passed (27.327s); exact signed topology/approval epoch
  revocation passed (0.077s). The two existing source-cancellation/rate-credit and
  post-introduction policy checks passed (0.096s). ADR-133 records the boundaries.
  No broad gate, race/fuzz matrix, Actions, push, tag or publication was run.
- Cold bootstrap without a live observer, incoming ephemeral-port identity/source
  binding and circuit topology remain implementation work. This does not finish
  B5 or the full handover; broader GP-5/GP-8/NAT/S7/default/platform/install/field
  and release requirements remain open under the existing holds.

### 136: Incoming Native Beacon Connections (smoke checked)

- Incoming TCP/QUIC sockets can now use Beacon permission with Internet delivery
  disabled. Ephemeral source ports are classified by a sealed metadata helper
  binding the exact curator-introduced public key, peer ID and numeric IP. A
  current independently verified subject record, explicit session reception
  consent, live observer/audience and matching actual local IP remain mandatory.
  Exact outgoing endpoint/one-use dial authority is unchanged.
- The existing record router installs eligible incoming source epochs even in
  Beacon-only mode; stored records or a shared IP alone cannot grant reception.
  Pre-identity TCP/QUIC traffic is restricted to eligible signed IPs and the
  observed local interface; the secured gater checks the actual peer again.
  Accepted native sources keep current consent, record epoch and topology checks
  on private traffic and socket I/O. Physical off-link accounting is unchanged.
  Fresh Identify and changed approval epochs coalesce a wake to the existing
  record router, avoiding a minute's wait without adding workers or retries.
- Real stream, HTTP, record/role and peer-evidence consumers now pass their actual
  local endpoint into policy. Incoming source lookup requires both socket ends;
  a different UDP socket cannot borrow an accepted QUIC source. Live family and
  logical Internet counts consume the same authenticated incoming evidence.
- Actual TCP/QUIC smoke accepts a new incoming connection with Internet disabled,
  receives and replies privately, refuses the Internet lane and another local
  socket, preserves exact outgoing dial counts and retires on session withdrawal.
  The curator and subject listening ports deliberately differ from the incoming
  source port. Signed metadata checks reject another public key, peer ID or IP
  and invalidate incoming claims on approval withdrawal. The first selected run
  passed (0.573s Links / 0.104s book). Final focused incoming/established delivery,
  existing WAN consent/byte guards, LAN-only lease and metadata checks passed
  through the actual record-router refresh path (4.319s / 0.073s). ADR-134 records
  scope. No broad test gate ran.
- Cold bootstrap without a live observer and circuit destination topology remain
  implementation work, with the full GP-5/GP-8/NAT/S7/default/platform/install/
  field/release scope and existing external-action holds intact.

### 137: Beacon-Only Cold Observation Bootstrap (smoke checked)

- A configured Beacon-only client can now obtain its first observation without
  previously enabling Internet delivery. Only the exact original approved v3
  domestic/provider observation entry can supply a control-only attempt. The
  SDK-secured target, original one-use seed receipt, approval epoch, destination/
  handshake/byte quotas and persisted retry still own it. An unset wider-policy
  callback remains LAN-only; subject signatures or arbitrary role claims cannot
  substitute for explicit seed approval.
- The connection phase has one original ten-second-or-earlier-list-expiry window.
  Actual current Identify/audience/local-socket proof is required before Beacon
  application use. Until then, peer readiness, private traffic, record exchange,
  role selection and mailbox requests remain unavailable. Approval withdrawal or
  expiry cancels native ownership. Successful qualification stops the short watch
  and uses the existing continuously checked source; no clock or retry is reset.
- Provider-internal Identify addresses now require their exact approved observer
  and signed audience prefix under production policy. Trusted Identify also feeds
  the existing owned-listening-socket candidate publication and wakes its existing
  owner. Candidates do not claim AutoNAT reachability or create router mappings.
  This fixes the actual initial smoke failure where the self record had only a
  loopback address after cold observation. QUIC checks the actual owned socket IP.
- Actual TCP/QUIC cold startup with Internet permission always false now reaches
  Country and delivers privately through Beacon; cautious startup obtains control
  evidence while refusing direct private delivery. A mismatched audience stays
  control-only even with cached subject-signed role claims, supplies no positive
  application evidence and joins on approval withdrawal. The cold tests use the
  production private-address policy, without the earlier fixture exception.
  Focused cold/incoming/established/source/metadata smokes passed (1.267s Links /
  0.069s book); final cold/LAN-only/no-introduction checks passed (0.776s).
  Existing ordinary and mailbox-only native smokes passed (7.855s). ADR-135 records
  scope. No broad gate, matrix, Actions, push, release or publication occurred.
- Circuit destination topology, native role/callback integration across Beacon
  policy, broader GP-5/GP-8/NAT/default/S7/platform/install/field and release work
  remain part of the full goal. No milestone or shipped ID is promoted.

### 138: Trusted Circuit Destination Topology (smoke checked)

- Relay clients can reserve independently admitted Beacon relay transports with
  Internet delivery disabled. The relay retains its current SDK-secured socket,
  subject-signed role/source epoch and original physical budget. A destination's
  signed circuit address still cannot introduce that relay or cause another hop.
- Sealed topology now classifies an exact destination public key, peer ID and
  full signed circuit route against the current introduced observer/audience.
  Both the physical relay path and destination must qualify for Beacon; a nearby
  or domestic relay supplies no scope to an unlisted destination. Wider relay
  sources also bind the observer's actual local IP. Original one-use destination
  receipts, persisted retries and independently cancelable sources remain.
- Incoming circuits retain the destination's current signed canonical route
  through the independently reserved relay, then bind actual Noise identity and
  current session reception consent. Only the bounded handshake is allowed before
  that binding. Current destination policy guards native reads/writes, private
  delivery, replies and HTTP. Policy is rechecked after native I/O and before
  committing a received private payload. Mailbox-only permission stays separate.
- Actual integration exposed two gaps: the SDK produced a peer-ID-only address
  when no permitted endpoint existed, causing invalid self publication; and
  family-selected limited streams omitted the SDK's limited-connection flag.
  Empty publication now remains empty, and admitted message/HTTP circuit stream
  selection preserves the flag without granting a new route or dial.
- Reach retains circuit transport distinctly and uses the exact destination's
  signed topology for actual fresh answers, rather than the relay's port/scope.
  Lazy Network validation accepts this evidence; bundled assets and demo are
  regenerated. The original Home budget is unchanged.
- The actual three-peer smoke cold-starts both clients with Internet always
  disabled, reserves a separately approved relay, imports current signed circuit
  records through the real record router, opens a limited circuit, delivers and
  replies over Beacon, refuses the Internet lane, serves a real HTTP response,
  retains circuit Reach evidence and original source counts, refuses an unlisted
  destination through the same relay and joins after approval withdrawal. Final
  circuit/book/embedded-asset smokes passed (5.329s/0.081s/0.043s). Existing Internet
  destination-withdrawal and encrypted mailbox-only circuit smokes passed (2.643s),
  and no-introduction/current-policy checks passed (0.105s). ADR-136 records scope.
- The relay fixture retains its Internet permission for public roles; Beacon-only
  server/callback policy, wider GP-5/GP-8/NAT/S7/default/platform/install/field and
  release work remain. No full gate, broad matrix, Actions, push, tag, signing,
  release, publication or remote config change occurred; the full goal stays open.

### 139: Beacon-Only Public Role Control And AutoNAT Callbacks (smoke checked)

- Explicit current public roles now admit their owned off-link TCP/QUIC control
  sockets with Internet delivery disabled. Accepted control sources retain the
  actual secured identity/socket and public permission context; role handlers,
  source checks and original shared resource/byte limits remain mandatory.
  Private-message/site permission remains separate. Rendezvous serving honours
  its explicit directory grant; observation/relay/mailbox-only roles still serve
  only their own signed record through the record-exchange boundary.
  Explicit standalone roles also retain native byte guards when no ordinary WAN
  callback is configured. Serving a public control socket cannot independently
  authorize using an unknown wider peer as a Beacon relay.
- Beacon-only and cautious clients can run the maintained AutoNAT client through
  a current trusted observer. The callback binds that observer's original signed
  endpoint, actual peer ID/IP, current probe context and observed local interface.
  Callback sources cannot supply ordinary private or record/directory permission.
  Only the exact signed same-IP address and original one-use persisted receipt
  can reach the separate listener-free callback host. Role/probe/source withdrawal
  retains actual cleanup ownership. No DNS, discovery or arbitrary callback dial.
- Provider-internal candidates use the SDK's private-address option under these
  guards; the unsigned protobuf cannot widen the signed candidate set. A probe
  waits for actual self publication and current family proof. Snapshot reads do
  not start work or renew results. The original ten-second operation and two-minute
  SDK throttle remain. No quota, deadline or result was replaced to obtain a pass.
- The first callback smoke exposed SDK event ordering: its Identify subscriber
  could query the policy-filtered peer store before Beacon classification and
  permanently miss an introduced server. Protocol eligibility now reflects the
  independently admitted observation-role source; actual probes still require
  current family proof. No synthetic protocol/transport result is emitted.
- Actual TCP/QUIC/cautious callbacks verify with Internet always disabled on both
  client and server, charge the original signed destination budget, refuse private
  reception and join each owner's cleanup. Role withdrawal proves server-local
  teardown; client approval withdrawal proves client-local teardown and stale
  evidence removal. A peer cannot assume immediate QUIC close delivery after the
  server stops serving. All-three-node Beacon-only relay/message/HTTP smoke and
  actual Beacon-only rendezvous directory serving also pass. Final focused role/
  callback/circuit/directory/source checks passed (9.336s). Existing native mailbox
  and mailbox-only smokes passed (7.819s); unsigned callback and old-permission
  refusal checks passed (0.263s). The standalone Beacon-only directory and source
  refusal smoke passed (0.288s); the final relay-use guard plus those directory/
  source checks passed (5.538s). ADR-137 records scope. No broad gate/matrix ran.
- Continue personal-source handoff from existing public-control connections,
  Beacon hole-punch/direct-upgrade policy and remaining message/network/platform/
  install/field/release requirements. Different-network NAT/GP-5/GP-8 and S7/default
  qualification remain open. No Actions, push, tag, signing, release, publication
  or remote config change; no milestone or shipped ID is promoted.

### 140: Personal Handoff From Existing Public Control Connections (smoke checked)

- The existing record-router owner can attach one independently authorized
  personal record epoch to an actual accepted TCP/QUIC public-control socket.
  Exact secured identity/current signed IP, actual local interface, live human
  consent and independent current delivery-family proof remain mandatory. A
  public role or stored record alone cannot manufacture private permission.
- The source's personal epoch is attached once and cannot be replaced while
  old work is alive. Record replacement or consent withdrawal cancels that
  connection's source and joins actual native cleanup under the existing budget
  owners. An enabled public role cannot keep handed-off private transport alive.
  Publication also checks current ingress to cover accept/refresh ordering.
- Private message, hosted-event and HTTP operations retain the source and its
  original personal epoch, canceling application work as well as blocked stream
  I/O. Retained site response ownership includes that cancellation until close.
  No new dial, receipt, worker, permission map or authority renewal is added.
- Actual control-first TCP/QUIC smokes keep the accepting server Internet-off
  from startup, refuse pre-consent and record-only private reception, reuse the
  exact original socket, exchange Beacon messages/replies and private HTTP, and
  refuse a different local interface. Active private work cancels on consent
  withdrawal or real signed-record replacement with the public role still live.
  Those cases, original incoming TCP/QUIC, site-path selection and no-introduction
  checks passed in 1.185s. ADR-138 records scope. Only focused smoke checks ran.
- Continue Beacon direct upgrades/hole punching, remaining network/NAT/GP-5/GP-8/
  S7/default, desktop/install, field and release requirements. No Actions, push,
  tag, signing, release, publication or remote config change; the full goal stays
  open and no milestone or shipped ID is promoted.

### 141: Beacon-Only Standard Direct Upgrades (smoke checked)

- Standard DCUtR coordination can use an independently admitted Beacon circuit
  with Internet disabled. It requires current private send/reception permission
  on that actual limited connection. Mailbox/cautious permission alone refuses
  before direct admission; a public relay role grants no destination scope.
- Remote candidates retain the exact current subject signature and identity-aware
  introduced-route policy. Provider-internal candidates additionally require
  independently approved exact direct-endpoint topology. Local offers intersect
  current signed self publication, actual owned addresses and trusted observation
  candidates. Neither relay geography nor a protobuf supplies direct authority.
- Original Beacon candidate proofs retain observer/list epochs, expiry and local
  IP through the existing native dial owner. Withdrawal cancels coordination;
  later approval cannot rescue old setup. Filtering and SDK Connect recheck that
  proof. Authenticated direct source ownership remains independent of completed
  coordination, with unchanged handshake/byte/connection/destination/retry limits.
- Two actual Beacon clients plus a separate observer/relay keep Internet disabled
  on all three. TCP/QUIC smokes exchange circuit messages/replies and HTTP, upgrade
  through the real SDK, retain Beacon classification, carry private traffic after
  circuit closure, retain durable retry and retire on topology withdrawal. No
  private-address test policy or shortened scheduler wait is used. The fixture
  deliberately starts with the signed circuit subset because a local fixture has
  no NAT to force an earlier direct failure; this does not prove NAT traversal.
- QUIC upgrade passed (43.504s). Final TCP upgrade plus the existing circuit smoke
  passed (49.613s), including the normal initial retry wait. Existing standard TCP
  interoperability, unsigned/DNS candidate refusal, cautious refusal and source
  introduction checks passed (2.231s). ADR-139 records scope. Runtime deadlines,
  persisted retries and quotas are unchanged; no broad gate/matrix ran.
- Continue different-network failover/NAT/GP-5/GP-8/S7/default, desktop/install,
  field and release requirements. No Actions, push, tag, signing, release,
  publication or remote config change; no milestone or shipped ID is promoted.

### 142: Main Internet-Only Exchange And Off-Link Beacon Recovery (smoke checked)

- Added a selected actual-application sequence beyond iteration 133's initially
  available WSS+LAN paths. Both clients approve the exact signed v3 WSS/native
  sources before the outage, exchange an Internet-only message/reply with private
  device evidence and no native shortcut, then become Off-grid when the WSS relay
  closes. A new message remains Queued while the lighthouse app is still absent.
- A third actual command-owned runtime starts and explicitly enables observation,
  relay and rendezvous through the CLI, waiting for each real permission generation
  to become active. Existing source/store/dial owners and original durable retries
  recover the approved off-link path. Both clients report Country only, the same
  queued event becomes Delivered via Beacon, and recipient history is deduplicated.
  Client config bytes and automatic mode stay unchanged; no Internet-family peer,
  WSS connection, LAN discovery or explicit-LAN introduction supplies recovery.
- The script's `-OffLink` mode uses temporary, anchor-checked Go overlays for
  isolated TLS roots and existing private listener/discovery fixture fields only.
  Actual non-loopback sockets have no on-link prefix or discovery shortcut. No
  product backend, delivery callback, store, source, receipt or reach result is
  replaced. Normal constructors/API/configuration/trust are unchanged; overlay
  files are removed after the selected test process joins.
- An incomplete circuit-only fixture correctly left separately advertised direct
  endpoints in the Internet family. Its signed list now names the exact owned
  direct endpoints too. The observation window includes unchanged first/second
  per-peer retries; no stored retry, jitter or native operation deadline is reset
  or shortened. Final off-link smoke passed (26.014s); existing WSS/LAN smoke with
  the normal native constructor passed (0.445s). ADR-140 records scope. No broad
  gate, browser matrix or stress/race/fuzz testing ran.
- This is local application integration on one physical host, not physical WAN
  cuts, NAT/SIM/operator traversal, S7 retention/default approval or full GP-5/GP-8
  acceptance. Continue desktop/install, wider network/field and release work. No
  Actions, push, tag, signing, release, publication or remote config change; the
  full goal remains active and no milestone or shipped ID is promoted.

### 143: Native Windows Per-User Installer Lifecycle (smoke checked)

- Per-user uninstall now uses the same administrative-mode check as firewall
  installation; it does not attempt to delete a rule that installation never
  owned. Administrative rule creation/removal remains configured. Beacon's
  independent AppId is unchanged and differs from the actual Dropserve baseline.
- Built current zero-CGO Windows amd64 GUI/tray and CLI binaries and compiled the
  actual Inno Setup installer as an unsigned local development artifact. The
  native current-user smoke installs into a path containing spaces, launches the
  installed CLI, verifies health, creates its real startup task and silently
  uninstalls, joining the server and removing installed/owned files and the task.
- The smoke refuses existing Beacon processes, data, registrations, shortcuts or
  task before mutation, resolves/checks known-folder targets and compares per-user
  firewall state before/after. It preserves a user Apps marker and foreign
  Dropserve directory canary hash. Cleanup removes only its marker/empty user
  folders and verifies the absolute owned temporary boundary/prefix.
- Final native smoke passed (6.576s); the existing uninstaller ownership check
  passed (0.024s). Post-run reads found no remaining Beacon process, installation
  registration, startup task, shortcut group or owned default data/fixture Apps
  folder. ADR-141 records scope. No full gate, browser or OS matrix ran.
- Default Beacon-owned data removal remains intentional. The Dropserve canary is
  a foreign-files fixture, not an actual running legacy installation. The current
  session is not elevated, so administrative/private-LAN firewall acceptance was
  not invoked. Actual legacy coexistence, Windows desktop interaction, macOS/Linux
  native lifecycle, broader network/field, S7/default and release requirements
  remain open. No Actions, push, tag, signing, release, publication or remote
  config change; the full goal stays active and no milestone is promoted.

### 144: Actual Native Dropserve Installation Coexistence (smoke checked)

- Built the unmodified inherited Dropserve baseline `1c1e433` in an owned temporary
  Git archive with read-only module selection, plus its original Inno installer.
  No earlier checkout/history or source was edited. Both products are actual
  installed CLI/GUI binaries, using unsigned local development installers.
- The selected native smoke refuses any existing product owner before mutation,
  validates product metadata and installs into separate temporary paths with
  spaces. Actual installed servers use their own normal default state/config
  folders, distinct recorded HTTP ports and independent per-user startup tasks.
  Loopback binds and disabled discovery keep the fixture local.
- Beacon installs and silently uninstalls while the original Dropserve server
  keeps running. Its exact process ID, health, installed file/shortcut hashes,
  loaded config, existing data/site files, startup XML, uninstall registration
  and firewall query remain unchanged. Beacon's own resources retire separately.
- Both disposable installations then join explicit cleanup. Success is emitted
  only after teardown; user site cleanup removes only its file and empty folders,
  and recursive deletion verifies the absolute owned temporary boundary/prefix.
  Final native flow passed (10.983s), including distinct default-state owners.
  Post-run reads found no remaining product process, task, registration, shortcut,
  default data or fixture user Apps folder. ADR-142 records scope. No broad gate
  or OS/browser matrix ran.
- Administrative/all-user coexistence, private-LAN firewall and prior OS trust
  certificate behavior, GUI/tray interaction, macOS/Linux, S7/default approval,
  wider network/field and release requirements remain open. No Actions, push, tag,
  signing, release, trust installation, publication or remote config change; the
  full goal remains active and no milestone is promoted.

### 145: Encrypted Resumable Message Attachment Foundation (smoke checked)

- The requirement audit found message attachments absent; saved-site BLAKE3
  storage did not fulfill handover 6.6. Events now owns optional bounded file
  references in actual SDK-sealed rumors and separate encrypted manifest/chunk
  tables in its existing database. Attachment-only messages may have an empty
  body. Root and held-phone receive paths preserve authenticated references.
- Explicit desktop staging/send verifies local files. Native file serving grants
  only the stored outgoing message's exact authenticated recipient, independently
  of site/contact membership or hash knowledge. Explicit fetch uses existing
  fastest admitted native HTTP/libp2p paths and live policy/source budgets without
  a dial, listener or site-stream exception. Verified chunks commit independently
  and resume after restart; complete reads also verify whole-file BLAKE3.
- Limits are four files/message, 8 MiB/file, 16 KiB chunks, 64 manifests and a
  shared 32 MiB decoded chunk pool. SDK self-encryption binds stored manifests
  and chunks to distinct domains/digests. One manual file operation runs at a time;
  no transaction crosses network I/O and existing Events wipe owns all new data.
- Selected Events smoke passed (0.192s), including interruption/restart/resume,
  corruption and wrong-recipient refusal, exact binary content and closed-store
  plaintext checks. Two actual root-owned native Events/Links/contact runtimes
  exchanged metadata and file bytes through the real root dispatcher (0.319s).
  Catalog parity passed (0.027s) and diff whitespace checked. ADR-143 records scope;
  no broad gate, race/stress run or browser matrix ran.
- Attachment UI/CLI, progress/cancellation, staging cleanup/quota recovery,
  independent phone file authorization and offline attachment bytes remain open.
  WSS/mailbox/offline reference delivery is not file delivery. This foundation
  does not complete B2 or any milestone. Other full handover requirements and
  publication holds persist; no Actions/push/tag/signing/release/remote mutation.

### 146: Operator Attachment UI, CLI And Owned File Jobs (smoke checked)

- Connected desktop chat to explicit bounded file upload/send, attachment-only
  messages, authenticated filenames/sizes, Get file, progress, stop and browser
  download. File status remains separate from chat receipt evidence. All status
  reads and mutations require the loopback operator capability; mutations also
  require the current UI nonce/origin. Filenames are text, never interpreted HTML.
- Events owns one joined background transfer job with a fifteen-minute deadline.
  The admission request can end independently. Explicit cancellation preserves
  committed chunks; resume reports real verified progress and whole-file proof.
  The author's own local file is verified without a network dial.
- Confirmed cleanup cancels the owner's job and removes only their file tables,
  including unsent staging, while preserving chat and sealed references. Job
  admission is held out during cleanup, and stale ready state is removed. The
  UI explains that sent files may no longer be available after their copy clears.
- Added `messages files status|send|receive|read|stop|clear`. Source files are read
  by stable regular handles without changes or sending paths. Read returns JSON
  with verified filename, digest and base64 bytes; CLI output opens no site or
  destination path. Existing scoped loopback/no-proxy/no-redirect controls remain.
- Focused owned-job cancellation/request-lifetime/resume/cleanup smoke passed
  (0.175s); actual area-dispatcher/two-main file CLI smoke passed (0.490s). The
  selected real-main browser flow passed, including native file-only messaging,
  exact browser and external CLI bytes/name, unauthenticated read refusal, 320 px
  layout and confirmed quota recovery preserving chat and the sender copy. The
  rendered frame was inspected. Its first run caught the no-current-job UI case;
  the absent-ID comparison was fixed and the same assertions then passed.
- Existing focused primitive/runtime checks passed (0.286s/0.424s); catalog parity
  passed (0.030s). Generated assets/demo are current. ADR-144 records exact scope.
  No full gate, race/stress/fuzz or platform/browser/language/theme matrix ran.
- Held-phone file authorization/UI and encrypted offline attachment bytes remain
  open, as do other full handover requirements. WSS/mailbox/reference delivery
  does not prove file availability. No milestone is promoted. No Actions, push,
  tag, signing, release, publication or remote config change; full goal active.

### 147: Phone Attachments With Native Recipient Proof (smoke checked)

- Phone file actions now select the real session's held key, phone-message rows
  and encrypted chunk namespace. Desktop/other-phone staging, inbox and job
  authority remain separate. Local copies and signed historical host hints
  retain current native source/policy budgets and never introduce a new dial.
- Hosted recipients sign a bounded SDK application event for the exact object,
  method and secured requesting host. The server checks the message's actual
  recipient and short freshness window. A bare host cannot stand in for a phone;
  non-file dispatch removes the proof before Sites or other application handlers.
- Session scopes serialize registration/revocation and bind file jobs plus HTTP
  input/output leases through expiry, logout and shutdown. The cancellation smoke
  found an ordering race between scope callbacks; final job state now checks the
  authoritative scope directly. Busy file operations fail promptly rather than
  occupying request slots indefinitely. Both senders hold file verification
  through message commit against concurrent cleanup.
- The phone UI/API now supports file-only upload/send, receive progress, stop,
  explicit save and confirmed own-file cleanup while preserving chat. Authenticated
  file I/O is bounded to twenty seconds; ordinary/unauthenticated API work retains
  five seconds. The disclosure includes hosted files. Existing components/tokens
  remain, and transport implementation IDs no longer become person names.
- Focused identity/session/native-proof smoke passed after the race fix (0.297s).
  Real root-owned native desktop, phone-to-computer and phone-to-phone file paths
  passed (0.751s). The actual-main browser flow passed with exact upload/reply/save
  bytes, Unicode names, cross-guest refusal, confirmed quota recovery, logout and
  both the PIN and desktop-operator denial boundaries. The initial PIN-layer 401
  led to a stronger two-layer denial check. The 320 px Night/English frame was
  inspected; catalog parity passed (0.030s). ADR-145 records exact evidence/scope.
- Offline attachment bytes and operator cleanup of expired guests' file quota
  remain open, alongside other full handover requirements. WSS/mailbox reference
  delivery is not file availability. No milestone is promoted. No broad gate,
  race/stress/fuzz or platform/browser/theme/language matrix; no Actions, push,
  tag, release signing, release, publication or remote config change. Full goal active.

## Decisions Made This Build

- Revision 1.2 is authoritative. Earlier product architecture decisions and
  milestones do not prescribe this app. Keep factual reuse and attribution.
- The first ADR-015 draft is withdrawn and replaced. Only legacy manifest
  reading remains a compatibility requirement.
- No GitHub Actions. Use local native/cross-target lint, race tests, security
  tools, browsers, installer tooling or local VMs where available.
- Latest owner direction is minimal smoke checks only. It supersedes the earlier
  exhaustive verification loop for new work; keep unverified acceptance explicit.
- Linux validation containers use a reaping init; keep strict PID disappearance
  checks (ADR-030). Owner requests local commits directly to main without PRs;
  the hold on Actions, pushes, product tags, releases and publication continues.
- First-run and dashboard share scoped catalogs/resources; saved installation
  defaults allow per-browser overrides, and date output uses Latin Intl locales
  until a supported Banglish vocabulary exists (ADR-032).
- Commands use a saved language default with an explicit prefix override;
  structured diagnostics retain their causes until translated at the user
  boundary, while JSON/protocol/user data remain intact (ADR-033).
- The tray uses the canonical mark plus state shapes and localized words;
  stopped state wins over old sharing data, and completed setup hands off its
  language while retaining explicit command overrides (ADR-034).
- Doctor captures read-only one-app facts before rendering; sites remain optional,
  service lifecycle does not establish reach, and credential reads cannot create
  an identity (ADR-035).
- Stored/published warning copy retains catalog keys and raw arguments until
  rendering; legacy/unknown descriptors keep their fallback and language changes
  do not rewrite state (ADR-036).
- HTTPS/discovery retain owned diagnostic bindings and error groups; trust facts
  require current readable evidence, and controls consume machine state rather
  than translated message text (ADR-037).
- Runtime/PHP failures retain causes through background work and status adapters;
  descriptions/errors render on owned UI collections, and integrity evidence
  wraps without truncation at 320px (ADR-038).
- Fresh LAN introductions own and supersede stale discovery; arriving authenticated
  connections end pending dials without adding event retries or raising limits
  (ADR-040).
- Introduced TCP/QUIC connections retain their current book/source lifetime;
  committed source changes revoke them without extending retry or expiry windows
  while waiting for store admission (ADR-084).
- Direct WAN TCP/QUIC shares destination, byte and ordinary connection admission
  with WSS, binds incoming exposure to a current-session action and authentic
  source, and retains actual delivery-family evidence (ADR-085).
- The existing Links owner offers specifically confirmed session rendezvous;
  actual native ownership holds the 512-slot profile through joined cleanup,
  while signed directory knowledge never grants private reception (ADR-086).
- File/inspection causes retain owned language bindings through one live Notice
  carrier; serialized warnings keep their fallback without storing error graphs
  or changing files during presentation (ADR-039).
- Service errors and cached detection explanations render at their language
  boundary; command status pages escape diagnostics, and unchanged sharing rows
  retain keyboard focus during refresh (ADR-041).
- Owned transport/message/bundle/SQLite/static failures retain language bindings;
  relay protocol defaults stay stable, and generated-page links preserve literal
  filenames and accessible contrast (ADR-042).

- PIN/PHP pages select language without protected asset exceptions; startup and
  platform failures preserve bindings, and cancelled port acquisition avoids a
  bind while keeping its cause (ADR-043).

- LAN transport attempts retain per-peer ownership through backend cleanup, so
  cancelled workers cannot overlap their replacements or spend waiting credits;
  existing hard caps stay intact (ADR-044).

- Message policy and Network facts share family selection; saved preference,
  active policy, transport capability and arrival evidence stay distinct, and
  policy reload is independent of Sites reconfiguration (ADR-045).

- Reach consumes fresh authorized owner answers and latest attempt outcomes;
  current capture is authenticated LAN only, unavailable monitoring is Unknown,
  and cached UI confirmation expires without public-host probes (ADR-046).

- Signed peer records bind both existing key identities; encrypted transactional
  rows retain expiry high-water marks without granting dial/human trust (ADR-047).

- QR acceptance is a private local contact choice; comparison is a separate human
  step, and UI nonces belong to an invocation rather than a render (ADR-048).

- SMS compacts the same complete signature into one GSM7 message; checksum and
  offline acceptance confer neither human trust nor a working route (ADR-049).

- Signed record routes consume exact-source leases and durable per-peer retry
  receipts; current LAN policy and human verification remain separate (ADR-050).

- Self publication retains a durable issue high-water; bounded authenticated
  exchange shares signed events without importing local human trust (ADR-051).

- Curator seed approvals remain distinct from subject records and human trust;
  exact revocable leases share durable retry history and the LAN policy (ADR-052).

- Private seed workflows preserve raw signed input, exact reviewed consent and
  SDK signing, with one owned lazy UI poll and independent human trust (ADR-053).

- Message lanes commit claims before concurrent offers, distinguish forwarding
  acceptance from device arrival, and retain bounded private evidence (ADR-054).

- Recipient receipts use the existing SDK and identity, require exact original
  bindings and commit before return, and merge private confirmations separately
  from callback history (ADR-055); ADR-056 extends their initial return ownership.

- Canonical receipt returns commit atomically with incoming messages, survive
  restart in a bounded encrypted outbox, and use the existing admitted paths;
  generation/invocation leases and actual sender consumption govern completion
  (ADR-056). ADR-062 adds signed consumption proof; historical replay remains open.

- Version-two seed manifests introduce signed WSS addresses through the existing
  private approval registry, with unchanged version-one signatures and resource
  ceilings. Revocable source context is not a dial permit or running Internet
  capability (ADR-057).

- WAN retry/destination history is durable and origin-bound, with exact one-use
  full-URL/IP permits and conservative 20/60/200 rolling admission. Actual LAN
  resource scopes share 32-total/four-Internet accounting. No WAN transport is
  enabled until the real resolver/client consumes these guards (ADR-058).

- DNS/TLS sockets consume exact source/retry authority and shared capacity at
  actual I/O, with independent operation/connection lifetimes. Native paths that
  cannot guarantee offline verification/configuration fail closed (ADR-059).

- Windows TLS uses mandatory cache-only native chain/SSL policy plus Go hostname
  and signature checks; DNS configuration is read locally and all queries remain
  guarded sockets. Trust stores are unchanged and macOS remains closed (ADR-060).

- Events owns bounded WSS loops around existing SDK protocol/crypto and the
  concrete source/policy dialer. Public OK is acceptance only; no runtime
  capability, retention or receipt-return completion is inferred (ADR-061).

- Forwarded receipt evidence and a cached terminal reply commit together; only
  authenticated sender consumption retires ordinary returns. Terminal replay
  ownership does not replace historical reconciliation or retention (ADR-062).

- Verified WSS streams may wait on the unchanged shared byte budget while their
  actual sockets retain capacity. Changed deadlines/cancellation interrupt waits;
  started message bodies have bounded completion time (ADR-063).

- SDK retained-set reconciliation fetches exact IDs; encrypted per-source
  checkpoints commit with message/control state and survive interrupted recovery.
  Declared-set completion is distinct from retention/runtime qualification (ADR-064).

- Verified discovery is distinct from consumption and repeat reply work; control-
  first admission can recover through full ordinary receipt queues. Startup joins
  bounded signature workers before commit/readiness, retaining all checks (ADR-065).

- Events owns optional direct Internet source scheduling, bounded publication and
  post-commit broadcast admission wakes. Actual installed/connected capability is
  separate from default-list approval, mailbox retention and device delivery;
  durable retry and exact invocation/source leases survive restarts (ADR-066).

- One Events-owned OS monitor supplies fresh, read-only power/input facts for
  keepalives. Unknown/stale state pauses maintenance; native query work cannot
  grant path/source authority, and stop joins its bounded probes (ADR-067).

- Fund bounded request/reply exchanges before network deadlines start, using
  transferred bytes from the existing shared allowance. Unused funding returns,
  pending native I/O never expires early, and byte admission is separate from
  path availability and authenticated delivery evidence (ADR-068).

- Recovery reads authenticated catalog pages with an upper-ID fence and exact
  store-invocation binding, releasing all SQL/request leases between operations.
  Failed prefixes cannot establish reconciled membership (ADR-069).

- Composer/API/CLI and Events share the existing decoded UTF-8 body bound.
  JSON/packet framing retain their independent limits; rejected oversized
  drafts stay intact and cannot start a send request (ADR-070).

- Shared funding protects pending handshakes and bounded oldest-first progress
  with limited small-work bypasses. Same-Run original acceptance pacing, exact
  checkpoint invalidation and native credit wakes preserve control progress;
  public OK remains distinct from device delivery and retention (ADR-071).

- Startup authenticates each bounded journal record once and checks canonical
  associations against authenticated message IDs from its own transaction;
  every signature still finishes before commit/readiness (ADR-072).

- Startup envelope associations and parsed recipient keys are bounded by the
  transaction's existing store ceiling. Genuine full-store functional tests
  retain complete verification; their new owner budget is distinct from
  existing five-second readiness assertions and product deadlines (ADR-073).

- Passphrase bundles use the maintained age SDK with a fixed bounded policy,
  one operation owner and full-stream authentication before cache publication.
  Native exclusive file moves preserve nonreplacement without requiring a hard
  link where supported. The application/CLI workflow remains required (ADR-074).

- Offline export reads all three bounded Events queues in one invocation-owned
  transaction, retaining pending work and authenticating every selected packet
  and canonical return binding. The 200-item forwarding query remains separate
  from the complete snapshot (ADR-075).

- Offline contact transfers preserve learned/saved distinctions and local
  preferences; only signed records and saved choices cross. Encrypted version-2
  archive imports keep verified claims transient until the Links-owned atomic
  merge; cache hits never establish application completion (ADR-076).

- Offline message commits checkpoint terminal-first consumption in Events;
  immutable recipient-signed passive proofs retire exact terminal packets
  without an ACK queue loop. Encrypted version 3 keeps proof metadata transient
  and earlier formats readable, within original resource limits (ADR-077).

## Open Human Work

- No question blocks current U1 work. Eventual release secrets, relay-list
  approval, Banglish read-aloud, lighthouse deployment and field proofs stay
  human-owned under section 13; none is claimed complete.

## Dependencies

- 29 direct module-graph entries including main; versions, floors and licenses are
  recorded in ADR-019 to ADR-021, ADR-028 and ADR-074. ADR-028 originally promoted the
  existing x/net module for development DOM checks; ADR-059 now uses its pinned
  DNS message codec at the owned transport boundary, without a module/version
  change. The root Go floor remains 1.26.0; local checks
  use Go 1.27.4. ADR-021 and ADR-023 document two maintained upstream source
  replacements, including source hashes and unchanged cryptography.
  ADR-061 promotes the already-pinned coder/websocket v1.8.13 (Go 1.19, ISC)
  to direct use, without adding or changing a module/version node.
  ADR-074 adds age v1.3.2 (Go 1.25.0, BSD-3-Clause) and indirect hpke v0.4.0
  (Go 1.24.0, BSD-3-Clause) for passphrase-encrypted bundle files, retaining
  existing root requirements and the Go 1.26.0 floor.
  ADR-092 promotes the already-pinned go-netroute/go-reuseport v0.4.0 helpers
  to direct use for native TCP source-port selection. Their Go 1.24/1.20 floors
  remain below the root floor; no module/version or checksum node is added.
  ADR-093 promotes the already-pinned goupnp v1.3.1 (Go 1.14, BSD-3-Clause) and
  go-nat-pmp v1.1.0 (Go 1.21, Apache-2.0) for bounded local gateway control,
  without adding a module/version or checksum node.
### 148: Recipient-Private Offline Attachment Bytes (smoke checked)

- Events snapshots queued originals and their owners' complete files in one SQL
  snapshot under existing ownership gates. Missing/cleared files keep their sealed
  message references and produce an explicit UI count; corrupt storage fails.
- One fresh random SDK NIP-44 content key and transfer ID per selected manifest
  protects bounded manifest/chunk objects. Each actual root/held-phone author
  grants its intended recipient a key through SDK NIP-17/NIP-59 gift wrapping.
  An initial direct key-box draft exposed author metadata; review replaced it
  before commit. Couriers see neither file contents, names, hashes nor authors.
- Encrypted signed archive v5 adds SHA256-addressed opaque file cache entries;
  v1–4 remain readable. Existing archive/store quotas and additional bounded file
  payload/key counts apply. No custom cipher, dependency, SDK fork or network dial.
- Root jobs apply authenticated original messages before file grants. Each grant
  must match an extant message's actual author/recipient and exact attachment.
  Verified chunks commit separately; cache hits reapply files independently of
  message checkpoints. Job readiness waits for file application. Chat receipts
  retain their original message-only meaning. English/Banglish counts explain
  included, saved and unavailable files; generated assets/demo were refreshed.
- Final application smoke passed (12.806s): phone/root author deduplication,
  exact recipient phone bytes, passphrase-aware courier denial, concealed author,
  return receipts/restart and cached replay restoring deliberately cleared files
  without duplicate messages/proofs. Owner privacy/resume smoke passed (0.516s),
  archive encryption/cache smoke passed (0.087s), catalog parity passed (0.049s).
  Dashboard source syntax checked; final dashboard serving (0.045s), CLI nonce
  (0.098s) and catalog parity (0.046s) smokes passed. ADR-146 records resource and
  evidence limits.
- Expired-guest host-operator quota recovery, first-run read-only Dropserve import
  and other handover acceptance remain open. Full milestones stay unchecked.
  Focused smoke policy only; no broad gate, Actions, push, tags, product signing,
  release, publication, field tests or remote configuration changes.

  ADR-094 promotes already-pinned quic-go v0.64.1 (Go 1.26.0, MIT) for native
  callback-host key types, without changing a version or checksum node.

### 149: Host-Operator Phone File Quota Recovery (smoke checked)

- The root Events owner can explicitly clear one actual held phone's encrypted
  manifests/chunks without a current phone cookie. Expired/revoked sessions no
  longer strand shared quota. Held identities, session rows, messages and sealed
  references remain. Root/unknown identity substitution and phone-codec operator
  calls are refused. Existing own-file cleanup shares the same bounded helper.
- Cleanup cancels only the selected owner's running receive, waits at most two
  seconds for the file gate and refuses to cancel another owner's job. Root
  status includes bounded per-phone file/content-byte and unexpired-session
  facts. Phone status omits that owner projection and reveals no other job/files.
- Existing lazy People phone cards now show storage/session facts and require a
  checkbox naming the selected phone. Current-session absence does not block
  operator cleanup. Empty/unavailable storage has explicit copy. The API keeps
  operator/origin/CSRF and confirmation boundaries; a phone plus site PIN is not
  operator authority. CLI `messages files clear --phone KEY --confirm remove-files`
  uses the same API; default clear still selects only the desktop's own files.
- Final owner/session/job smoke passed (0.425s), catalog parity passed (0.035s),
  syntax checked and lazy dashboard/demo assets regenerated. The actual-main
  browser/CLI smoke passed on final binaries, including revoked-phone UI cleanup,
  false-confirmation and phone/PIN denial, exact root/other-phone preservation,
  active-phone CLI cleanup without session loss, native phone file round-trip
  and joined shutdown. The final 320px Night/English card image was inspected.
  An unnecessary loopback PIN-login step was corrected after a 405, and initial
  post-cleanup wording was made explicit before final rebuild/smokes. ADR-147
  records the evidence and limits. No broad gate or acceptance promotion.
- First-run read-only Dropserve import and other handover requirements remain
  open. No Actions, push, tags, product signing, release, publication, physical
  field tests or remote configuration changes. Full goal stays active.

### 150: Read-Only First-Run Folder and Settings Import (smoke checked)

- Setup now offers optional review of a detected earlier local server config or
  an explicitly selected absolute path. The compatibility reader follows the
  earlier project's actual typed schema/defaults, bounds regular-file input to
  256 KiB and 128 folder references, and never writes/copies/executes sources.
- The invocation owns one immutable review plan, random token and file digest.
  All import choices start unchecked. Start refuses changed source settings,
  stale tokens or invalid folder selections before managed writes. Missing or
  relative folders cannot be selected. The PIN hash never enters rendered/hidden
  form fields. Existing private-route/Origin/Host/body guards remain in force.
- Individual collections/sites and appearance, runtime/default site, discovery,
  PIN, release-check and listener/app-port preferences are explicitly selectable.
  Unchecked ports retain separate defaults; Beacon keeps its own product/local
  name, identity/state/certificates/startup. Setup language/profile and autostart
  remain explicit. Selected sources are config references, not file copies.
- Resolved source/output checks run before state ownership creates files. Managed
  state cannot overlap prior trees; config cannot be written inside one. A config
  file sharing a higher parent remains allowed. Final config also passes ordinary
  state/source validation. Imported folders reach the read-only scanner and the
  existing desktop folder action without adding a service or listener.
- Final import smoke passed (0.122s), including source-change and collision
  refusals, actual scanner and source byte/mtime/site-entry preservation. Existing
  focused setup/recovery/Origin/Host group passed (0.245s); catalog parity passed
  (0.041s); command setup-to-desktop handoff passed (0.070s). The no-script browser
  smoke passed with automatic default-path detection, persistent draft selections,
  missing-folder/PIN boundaries, actual saved preferences/scanner and joined
  cleanup. The 320px Day/English review was inspected; labels/alignment improved.
  ADR-148 records exact evidence, the checked-attribute assertion correction and
  output-boundary corrections, including existing Beacon source checks before
  lock creation. Earlier checkout remains unchanged.
- Full U1/B0–B9 acceptance still requires its outstanding evidence. No broad
  gate, platform/browser matrix, native installation rerun, physical field test,
  Actions, push, product tags/signing, release, publication or remote config.

### 151: Full-Scope Audit and Product-Copy Boundaries (smoke checked)

- `docs/handover-audit.md` indexes all invariants, golden paths, spikes,
  architecture/interface/landing/distribution requirements and each ladder
  bullet. It records bounded evidence, missing code and external acceptance
  separately; no broad milestone or full-goal completion is asserted.
- Observed missing software includes macOS default public-relay WSS/DNS/trust
  support and four exact required invariant test entry points. Existing policy,
  state and multipath fragments are not substitute completion claims. S7 defaults,
  retention/approval, NAT/SIM/platform/default-scheduling and publication/release
  proof remain open. Apple's offline/local OS controls were researched as a
  candidate adapter basis; no unsupported verifier or endpoint was enabled.
- A focused product-copy check failed on compatibility input identifiers,
  snapshot duplication, active documentation and installer fixtures. The input
  directory now has one private constant; the check permits only exact private
  input constant declarations and tightens the old manifest exception. Snapshot
  filtering reuses full-fold manifest classification. Active copy uses Beacon
  terminology; the actual coexistence harness moved to test-data scope without
  changing its OS/process/health/file assertions. The separate generic canary
  name is neutral. ADR-142's path/link is updated; no product code area is hidden.
- SECURITY.md now states implemented development owners and honest scope,
  including phone LAN HTTP and host-held data, forward-secrecy limits, file
  availability and absent release qualification. Local landing SVG/ICO links and
  files were rechecked; live verification still waits for publication.
- Focused copy/docs checks passed (0.635s), import (0.203s), manifest diagnostics
  (0.052s) and signed capture (0.084s). Both installer scripts parsed without
  execution. ADR-149 records exact repairs and evidence. No full gate, unchanged
  native timing retry, broad matrix or installation rerun; no milestone promoted.
- No Actions, push, PR, tags, product signing, release, publication or remote
  configuration changes. Full handover goal stays active.

- Read-only GitHub metadata in iteration 151 confirms remote main is still
  `4c52a11` and the release collection is empty. Pages is reported present;
  source configuration and live content were not verified. The bounded record
  is `docs/measurements/handover-remote-2026-12-04.json`; local implementation
  commits remain separate from that remote state.

### 152: macOS Guarded WSS, Local DNS and Managed Trust Inputs (smoke checked)

- Implemented Darwin's missing public-relay adapter using local `scutil --dns`
  configuration and offline `security verify-cert` SSL/native trust. The
  mandatory callback binds to the actual attempt context; bounded child commands
  run without inherited proxy/PATH/DYLD configuration and join before cleanup.
  Native verification must succeed before its selected chain receives a second
  Go name/time/server-auth/signature/constraints check. No network-capable native
  pool, endpoint/default, dependency, background owner or trust installation.
- Split-DNS parsing preserves longest-domain/order selection, numeric server
  validation and link-local zones. Search suffixes are not appended; selected
  private/mDNS/invalid settings never silently use an unrelated default. Actual
  DNS and TLS sockets retain the existing provenance/lease and shared budgets.
- Root composition supplies source-disjoint locked managed state. Public DER
  attempts are private, count/byte bounded, directory-identity checked and
  cleaned through owned root handles; crash cleanup accepts only exact owned
  names. Quiesced wipe includes `.beacon-internet`. Constructors still do no I/O.
  Existing Windows verifier flags/callback and Linux file-pool behavior remain.
- Focused Windows owner/WSS/native-WSS/wipe smokes passed; Linux's three selected
  owner/process smokes passed (0.129s), in the existing offline/read-only mounted
  image. Actual root identity/composition smoke passed (0.058s). Darwin arm64
  Internet tests and actual main cross-built. ADR-150 describes precise controls,
  evidence and remaining limits; the full audit now distinguishes implemented
  adapter software from pending native Mac acceptance.
- A real-Mac native smoke is supplied but not run here. No broad gate, timing
  retry, platform/browser/installer matrix, physical field run, remote mutation,
  push, PR, Actions, product signing/tag, release or publication. All full-goal
  acceptance and standing holds remain; no milestone promoted to complete.

### 153: Honest Stored Delivery Labels and Named Multipath Contract (smoke checked)

- Added `TestShownStateMatchesStoredState`: eight actual encrypted messages,
  forty deterministic randomized/interleaved evidence transitions, real mailbox
  commits and recipient receipts, late callback merging and store reopen.
  SQL retry indexes and decrypted state must match independent expectations.
  Sixty snapshots execute both complete source and shipped chat modules with
  real catalogs in a small persistent DOM shim; no network/browser/fuzz loop.
- The new check failed on a real expiry bug: a cached mailbox message could show
  Queued with its old delivery path. The render-cache key also omitted freshness.
  Both source and shipped UI now re-evaluate live retention on render and clear
  expired/invalid mailbox paths. Unchanged cached responses cannot preserve stale
  mailbox labels/disclosures. No new runtime dependency or product endpoint.
- Existing concurrent encrypted dual delivery/deduplication/first-path assertions
  now live in exact `TestMultipathDeliversOnce`, with stronger one-offer/per-path
  history and first-arrival preservation checks. No assertion-free wrapper or
  weakened existing policy/receipt assertion. The corrected focused pair passed
  (0.575s); final Events/policy group passed (0.821s), name/product-copy checks
  (0.310s) and embedded UI budget (0.035s). ADR-151 records controls, failure,
  evidence and limitations. Current next-work text now follows the full audit
  instead of retaining obsolete missing-software claims; history is preserved.
- Name inventory now guards twelve implemented contracts. The remaining exact
  traffic-budget and host-literal contracts are still missing, with full broader
  I11/I12/native/field acceptance unclaimed. Fixed update and optional-runtime
  download host URLs require explicit reconciliation in that source audit.
  CONTRIBUTING now reflects the owner's smoke-only policy and test-only Node use.
- No broad gate, unchanged timing retry, browser/platform/installer matrix,
  physical field run, push, PR, Actions, product signing/tag, release, publication
  or remote configuration. Full U1/B0–B9 goal and standing holds remain active.

### 154: Traffic Contract and Native TCP Kernel-Keepalive Boundary (smoke checked)

- Added substantive `TestTrafficBudgetHolds` assertions at real routing,
  exchange, encrypted destination/retry, SDK capacity and raw-TCP boundaries.
  Oversized 5,000-record sources/JSON fail before routing/import, with the
  handover's 500-entry warm-book cap unchanged. Repeated exchange pressure stays
  inside peer/global quotas. Actual signed-source ledger enforces 20/60/200,
  reach-change/reopen preservation, 24-hour release and persisted retry jitter.
  Actual native signed-peer retry also advances through all four steps, refuses
  early duplicate reservations and retains its due time through book reopen.
- The new contract exposed a real bypass: native TCP kernel keepalives could
  remain enabled after the SDK handoff, outside Read/Write byte accounting.
  Guard construction now disables them on incoming/outgoing WAN sockets and
  fails/cleans up if that option fails. Compatibility setters cannot re-enable
  them; the Windows period fallback can enable keepalive and is not forwarded.
  No protocol, source authority, service, dependency, endpoint or larger limit.
- Shared real SDK 32/512 scopes and four-WSS sublimit, 59,000 funded native bytes
  and refusal of the next byte, joined option-error cleanup, signed five-second
  broadcast admission and retry/application-keepalive jitter have bounded proof.
  The existing native-option fixture now uses a real signed/reserved/registered
  source instead of a stale nil-lease partial session; its assertions remain.
- Corrected selected contract/native-option/byte smokes passed (1.274s), name/
  product-copy checks (0.472s), and one actual TCP seed scheduler/handshake/source
  revocation smoke (0.246s). ADR-152 and the full audit distinguish owner/payload
  evidence from physical whole-wire idle/native battery/NAT/field acceptance.
  Thirteen implemented named entry points are guarded; host-literal is absent.
  Final added peer-retry/four-WSS assertions passed with the contract (1.328s);
  the last name/product-copy group passed (0.363s).
- No broad gate, unchanged timing retry, stress/fuzz/platform/browser/installer
  matrix, physical field run, push, PR, Actions, product signing/tag, release,
  publication or remote configuration. Full goal and standing holds stay active.

### 155: Public Relay Optional-History Compatibility (smoke checked)

- Fresh-key read-only probes exposed a real public compatibility failure: NOS
  answered EOSE then `ERROR: bad msg: negentropy disabled`; Beacon retired its
  otherwise usable private subscription when optional history sync timed out.
  Explicit disabled-capability responses now preserve live private delivery.
  Generic blocked/auth/invalid/incomplete history failures retain their checks.
- Complete-history proof stays false. Known deferred IDs may use existing exact
  recipient-bound queries; no truncated page or live EOSE becomes retained-set
  evidence. The existing live-only subscription cannot recover unknown older
  messages on these relays. No new default, limit, service or runtime dependency.
- The bounded explicit-input development probe uses fresh private locked state,
  reviewed runtime seeds and the actual guarded transport/shared budgets. Its
  history store has no delivery backend and cannot publish automatic receipts.
  Reader/store/socket owners join before lock release. Committed observations
  omit local state paths/keys; no public application EVENT was published.
- NOS, Primal and Damus readers stayed live and reported optional sync disabled
  in 1.3–1.6 seconds, with zero connection/pending-byte reservations after join.
  Metadata supplied no retention duration; 0xchat failed local DNS resolution.
  ADR-153 and measurement JSON preserve exact results and qualification limits.
  New-key publish/readback/retention, three to five approved defaults and signed
  shipment remain unfinished. The host-literal inventory records current fixed
  update/runtime sources; no exception or passing source contract is claimed.
- Focused explicit-refusal, actual TLS private delivery/commit, existing negative
  history and parser smokes passed (0.090s/0.622s/0.061s). Existing supported
  history disconnect/store restart passed separately (0.187s). No broad gate,
  unchanged timing retry, stress/fuzz/platform/field matrix, push, PR, Actions,
  product signing/tag, release, publication or remote configuration. Full goal
  and standing holds remain active; commits stay local on main.

### 156: Signed Download-Source Authority and Review (smoke checked)

- Added resource-only signed seed version 4. It binds purpose, HTTPS source,
  exact redirects, finite bytes and either runtime/version/platform/SHA-256 or
  Beacon update-metadata/release-prefix authority. Versions 1–3 cannot acquire
  resource authority; resource lists introduce no peers, relays or reach claims.
  Existing SDK signatures, canonical encoding, bounds, encrypted storage, exact
  digest approval, rollback and revocable list epochs are reused unchanged.
- Added sealed resource routes/current-approval leases. Editing inspection
  fields cannot widen authority; disable/expiry/restart preserve source limits.
  Approval itself starts no public I/O, update check or installation. Shared
  transport admission is still required by the future resource request owner.
- Existing operator sign/review/import/export/disable API supports resources.
  Lazy source/shipped review modules show every artifact/source binding as text;
  English/Banglish approval copy includes sources and separate download actions.
  No default source, larger network budget, dependency or host-rule exception.
- Focused real SDK/store authority and purpose-boundary plus existing legacy/WSS
  compatibility smokes passed (0.173s); catalog checks passed (0.041s). A real
  command-owned operator API smoke passed (0.281s). Node DOM smoke passed for both
  source/shipped modules. ADR-154 and
  the host-literal inventory distinguish implemented authority from unfinished
  guarded downloads. The fixed update/runtime URLs and named I8 source contract
  are still pending; no full goal or broader acceptance claim is made.
- No broad gate, timing retry, stress/fuzz/browser/platform/field matrix, push,
  PR, Actions, product signing/tag, release, publication or remote configuration.
  Continue the full handover with focused smokes and local-main commits only.

### 157: Guarded Resource HTTP and Finite Active Transfer Ownership (smoke checked)

- Bound exact signed resource URLs to the existing source/DNS/destination/retry
  owners. HTTPS records share the encrypted retry/WAN ledger and current source
  epochs. Contacts forwards scope-owned resource operations; no store operation
  slot is held for the response lifetime. WSS still rejects HTTPS resources.
- Added a one-request resource client using the existing numeric DNS/TLS guards,
  offline native trust, shared capacity and exact reviewed redirects. Same-origin
  redirects reuse one admitted HTTP/1.1 socket; other origins require their own
  immutable permits. Credentials/framing headers, redirects outside the list,
  declared/streaming oversize and compressed bodies fail. Source/body cancellation
  joins raw I/O and releases counters; no public fallback, proxy or dependency.
- Explicit signed runtime requests have finite active byte capabilities in the
  same traffic owner: body cap plus bounded protocol overhead, four active owners,
  1 GiB signed body cap and existing 2 KiB chunks. The handover's idle cap stays
  unchanged; ordinary/active bytes and pending ownership are reported separately.
  Closed/exhausted capabilities cannot borrow idle allowance. No default source
  or automatic install is introduced; root caller migration is still pending.
- Actual TLS smoke delivered 138,000 exact bytes through a reviewed redirect;
  a second smoke proved disable interrupts an incomplete body and joins owners
  (0.126s). Refusal/size/header smokes passed (final 0.207s); finite policy and
  existing WSS/socket/source smokes passed (0.028s/0.212s/0.096s). Real command-owned
  operator review/import/export/disable passed after facade changes (0.322s).
  ADR-155 records limits and the pending root/Network/host-contract work.
- Fixed update/runtime HTTP paths remain until caller migration. No full gate,
  race/fuzz/stress/browser/platform/field matrix, timing retry, push, PR, Actions,
  product signing/tag, release, publication or remote configuration. The complete
  handover remains active; commit locally to main with focused smokes only.

### 158: Reviewed Update/Runtime Root Callers and Registration Ownership (smoke checked)

- Removed the fixed update API/release host and all three runtime artifact URLs.
  Both libraries require an explicit injected HTTP owner; the real root selects
  reviewed version-4 resources and uses the shared guarded adapter. Runtime
  name/version/OS/architecture/SHA-256 must match the pinned pack exactly; update
  metadata stays under its approved release prefix and fetches no assets.
- Added two bounded root action epochs. Policy/drill refresh revokes both;
  update disable revokes only update actions. Runtime source ownership survives
  transport body close through hash checking, context-aware unpacking and fresh
  pre-registration checks. Failure removes staging and only empty registration
  parents. Existing installed/start/remove actions need no network source.
- Contacts emits a separate one-item readiness/update-source hint, consumed by
  the already opt-in monitor. Newly approved sources need not wait 24 hours;
  import does not enable updates or create an install. Network receives actual
  shared ordinary/active payload/reservations and finite download limits; its
  lazy source/shipped module and English/Banglish copy display those facts.
- Focused component, pinned-manifest, missing-executable and tamper smokes passed
  (0.048s/0.068s). Actual root selection/policy plus existing opt-in and add-on
  lifecycle smokes passed (0.116s/0.089s); readiness/import assertions and catalogs
  passed afterward (0.116s/0.030s). Final pre-rename source revocation/empty-parent
  cleanup and the source-ready monitor smoke passed (0.046s/0.047s).
- Composed local TLS + real installer verified and atomically registered the
  pinned ZIP/executable while preserving the outer source lease (0.097s).
  Composed TLS metadata read made one request, returned the approved notice,
  fetched no assets and released ordinary/socket ownership (0.099s). Selected
  catalog, embedded-budget and copy checks passed (0.108s/0.049s/0.329s).
  ADR-156/source guide/inventory distinguish this migration from unfinished I8.
- Final integration fixes short HTTPS accounting to ordinary auxiliary capacity,
  leaving the four long-lived relay slots unchanged. The composed install now
  proves success with all four relay scopes held and preserves/retires their
  exact counts; it and existing 32-total/four-WSS assertions passed (0.099s/0.024s).
- No broad gate, stress/fuzz/race/browser/platform/field matrix, unchanged timing
  retry, public download, push, PR, Actions, product signing/tag, release,
  publication or remote configuration. Full goal and holds remain active.

### 159: Shipped-Source Host-Literal Contract (smoke checked)

- Implemented the actual `TestNoHostLiteralsOutsideSeedLists`, traversing reachable
  product and replaced-SDK Go packages, supported platform source selections,
  real embeds including hidden `all:` inputs, maintained/compiled dashboard and
  public website sources. SDK proof verification is mandatory for signed seed
  data; narrow local/non-network roles grant no public destination permission.
- Source inspection exposed a fixed UDP LAN route probe. Replaced it with the
  existing native route-table dependency, with no IP probe target or new module.
  Removed optional SDK relay software-documentation metadata. Guide URLs now
  live in a checked pure safe-anchor factory; release anchors carry the same
  `noopener noreferrer` policy. Regenerated affected assets and the local demo.
- Named/source-boundary/graph/embed/actual-signed-data and invariant-name smokes
  passed together (1.449s); source/compiled manual-guide DOM smoke passed. Earlier
  focused adapter-filtering and demo-currency checks passed (0.035s/0.050s).
  Selected shipped-copy and dashboard size/catalog checks passed (0.463s/0.044s).
  All fourteen specified invariant entry points now exist substantively; full
  native/field/whole-wire acceptance remains wider than these bounded scopes.
- ADR-157 and the host-literal inventory record exact roles and limits. This is
  a source regression guard, not arbitrary data-flow or physical egress proof.
  No full gate, broad matrix, timing retry, PR, push, Actions, product signing,
  tag, release, publication or remote configuration. Full goal remains active.

### 160: Finite Active Direct-Native Site Transfers (smoke checked)

- Found that active WAN site bytes still consumed ordinary 59,000-byte minute
  credit, preventing large downloads from finishing within the existing lifetime.
  Added finite source-bound site owners to the same TrafficBudget; original
  grants, 64-MiB payload/tunnel limits, deadlines and connection caps stay intact.
  Both raw native TCP boundaries and guarded UDP/GSO/batch paths participate.
- Current site operations share at most 256 MiB of raw traffic each on their
  exact encrypted multiplexed connection. No unrelated socket may borrow it;
  exhaustion cannot fall back to idle bytes. Closed pending I/O keeps ownership
  until actual settlement, separately from the four runtime-download slots.
- Publisher half-closes a finished response and retains its grant/source owner
  until the reader closes or existing deadlines/cancellation fire, covering the
  SDK's queued native output. Network now displays validated aggregate/site/
  runtime facts and site limits with English/Banglish copy; demo is current.
- Real signed off-link TCP/QUIC 608-KiB download, source-grant revocation and
  joined-ownership smoke passed (0.436s). Exact-source wake/isolation and native
  pending/resource-slot checks passed (0.071s/0.048s). Existing socket/path/
  runtime checks had passed after integration (0.299s/0.031s). Actual two-main
  five-MiB/form/WebSocket/revocation and root source/Network checks passed (5.647s).
  Source/compiled Network validation and selected source/name/copy/catalog/demo/
  dashboard checks passed (2.012s/0.120s/0.079s/0.053s).
- ADR-158 reconciles the exact S5 spike question. Broader B6 circuit/native/
  field qualification and active circuit/file/chunk byte ownership remain open.
  No broad gate, matrix, unchanged timing retry, remote write or publication.

### 161: Finite Direct-Native Attachment and Saved-Site Objects (smoke checked)

- Added local exact-size FileContext and publisher EnableFile after the existing
  stored-recipient/hosted-proof or current site/copy grant checks. Attachments
  and saved-site/copy chunks now use finite active native credit; controls stay
  ordinary. Request cloning preserves the local ceiling. File mode refuses
  mutation/upgrade and independently caps both publication and receipt.
- Each object has its selected byte ceiling (at most 256 KiB), 30-second lifetime,
  original header deadline and raw cap of four times the object plus 64 KiB.
  Sites/files share bounded native admission; runtime slots and idle credit stay
  unchanged. Captured producing stores and Sites invocations remain held through
  native queued output and response cleanup. Network/demo show validated facts.
- Real signed off-link TCP + encrypted Events stores fetched and verified a
  256-KiB attachment with distinct chunks, refused a hostile larger object,
  joined store withdrawal with Body held and retired native ownership (0.493s).
  Exact finite object/pending check passed (0.024s). Existing encrypted resume/
  tamper, native framing and hosted-phone/native attachment smokes passed
  (0.198s/0.032s/0.522s). Earlier site/file integration passed (1.008s).
- Contact-copy smoke exposed and then passed after fixing premature Sites lease
  release (1.506s). Public-Square copy and root source/Network facts passed
  (13.465s); invalid-manifest recovery passed (0.123s). Source/compiled Network
  validation and selected source/name/copy/catalog/demo/dashboard checks passed
  (1.496s/0.048s/0.059s/0.042s). ADR-159 records the exact evidence and limits.
- Larger relay circuits still have the existing 128-KiB-per-direction/two-minute
  limit and ordinary raw credit. No broad gate/matrix, unchanged timing retry,
  remote write or publication. Full U1/B0–B9 goal and owner holds remain active.

### 162: Finite Active Guarded Circuits (smoke checked)

- Standard SDK circuits now advertise 128 MiB per direction, retaining two-minute
  lifetime, four circuits per peer, 2-KiB buffers and existing reservation/stream/
  request/connection caps. Specific current-session relay consent is still needed.
  Policy and live Network/lighthouse output expose the limits in both languages.
- Accepted SDK forwarding activates exact physical-source owners only after both
  successful handshakes; reservations/controls remain ordinary. Owners are finite,
  source/consent/deadline-bound and cannot borrow idle credit after exhaustion.
  Endpoint site/file operations fund their actual carrier and retain the original
  destination circuit epoch, so destination withdrawal cancels held old work.
- Real three-node off-link TCP circuit carried a 5,760,000-byte site response,
  192-KiB file and WebSocket echo with no direct fallback. Counters prove both
  forwarding endpoints/ordinary bounds, destination replacement retires the held
  operation while its carrier stays live, and role/shutdown joins all ownership
  (1.885s). Fixture fixes use actual published authority and actual-time receipts,
  rather than retrying unchanged failures. ADR-160 records scope and SDK boundary.
- Existing standard forwarding/voucher and guarded source-withdrawal/fallback
  smokes passed (9.799s); finite relay exhaustion/pending settlement and root
  Network facts passed (0.044s/0.122s). Source/compiled Network validation and
  selected source/name/copy/catalog/demo/dashboard checks passed
  (1.602s/0.049s/0.069s/0.062s). Local demo is regenerated.
- These are local software observations, not a QUIC-circuit/NAT/platform/field or
  physical whole-wire acceptance record. No broad gate/matrix, unchanged timing
  retry, remote write or publication. Full handover and owner holds remain active.

## Iteration 163 — Disposable public-relay acceptance and retention observations

- Added a separate bounded `scripts/relayretention` development CLI. Publish
  requires new state and uses two probe-owned disposable SDK identities; recheck
  cannot publish an EVENT, create fresh source approvals or bypass durable retry.
  Protected identities stay local. Public reports contain event/rumor IDs, body
  hashes and timestamps, with no keys or plaintext. `relayreview` stays read-only.
- All actual public I/O uses the existing guarded DNS/offline TLS/WSS source,
  connection and raw-traffic owners. Each of at most five explicit candidates has
  a 15-second bound; one socket is active at a time. Exact recipient-bound readback
  verifies outer signature, SDK seal/rumor decryption, sender and expected hash.
- NOS, Damus and Primal accepted one gift wrap each. Fresh later connections
  authenticated/decrypted the exact NOS and Primal events at a latest recorded
  age of 107 seconds. Damus first had a guarded connection failure; a later
  completed exact query returned no event. Acceptance is not retention. The
  public publication/readback reports retain those different outcomes (ADR-161).
- The two selected SDK protocol/input/state smokes passed in 0.070s. Publication
  used 27,282 guarded socket bytes and the later revisit 25,563; all observed
  runs joined with zero connections/pending bytes/waiting exchanges. These are
  not physical whole-wire measurements or end-to-end Events recovery evidence.
- Longer retention, a suitable third candidate, bounded recovery of unknown older
  events on history-disabled relays, a qualified proposal and §13 approval remain
  open. No default endpoint changed. Only disposable research test events were
  sent; no product release/push/publication or remote configuration changed.

## Iteration 164 — Real public offline recovery and current-source snapshot proof

- Added `relayretention -mode recover`: existing disposable identities/approvals,
  a fresh encrypted Events store for each observation, and the real product WSS/
  NIP-77 recovery client. No delivery backend is present. Success requires complete
  reconciliation plus the exact source event and expected authenticated/decrypted
  stored message. Recheck/recovery cannot approve candidates or publish an EVENT.
- Actual Bitcoiner.social and Ditto observations recovered their unknown offline
  events into fresh stores, with complete retained-set exchanges and a latest
  conservative age of 314 seconds. NOS/Primal original events were retrievable at
  1,187 seconds. Damus remains unqualified; all failures remain recorded (ADR-162).
- The first Ditto recovery cutoff was too short for shared ordinary-byte admission.
  Corrected research recovery permits one bounded window wait (90-second candidate
  lifetime), recording the wait explicitly. Ditto then completed after about 59.6
  seconds with actual waiting observed. Product response/attempt deadlines and the
  59,000-byte limit are unchanged; no budget resets or active credits were added.
  The final 12,677-byte counter is current-window usage, not cumulative run usage.
  All readers/stores joined with zero connection/pending/waiting/active owners.
- A selected actual-TLS smoke exposed stale completed-history status between
  signed-source disable and asynchronous lease cancellation. Route approval now
  has a no-I/O original-epoch/expiry check; transport currentness and Reconciled
  consult it. The source disable immediately clears status without new authority.
- Selected research input/state and encrypted-message/source verification smokes
  passed (0.113s), and actual guarded-TLS restart/revocation/current-source smokes
  passed (0.474s). No broad gate/matrix or unchanged timing retry was run.
  The shared transport's guarded-resource/reviewed-redirect smoke passed (0.096s).
- `docs/s7-relay-proposal.md` prepares Bitcoiner, Ditto and NOS as three concrete
  candidates, with explicit recovery and retention limits. Longer observations,
  §13 approval and actual SDK-signed editable default shipment remain unfinished.
  No installed default, product signing/release/push or remote configuration changed.

## Iteration 165 — Current unsigned review artifacts and installer payload SPDX

- Assembled actual source-94cad4d review binaries for all eight release targets,
  six archives, four Linux packages and the real unsigned Windows amd64 installer.
  Go build information proves zero CGO/target/revision, and the native CLI version
  smoke passed. All twenty initial checksums and the two added installer/BOM files
  were verified in a 22-file local review ledger (ADR-163). No installation ran.
- The first Linux arm64 build exposed missing standard-library files in the local
  SDK. An isolated, checksum-verified complete Go 1.27.4 SDK of the same version
  fixed that environment problem; real snapshot packaging succeeded in 1m34s.
  Existing SDK, application/module sources and the independent native scheduling
  acceptance blocker remain unchanged. No unchanged build retry was performed.
- The workflow's installer-only Syft command produced no embedded Go dependency
  inventory. Added a bounded exact-payload producer that requires every embedded
  module from both actual Beacon executables, includes installer/README/license,
  strips owned staging paths and binds exactly five inputs to real SHA-1/SHA-256
  digests. The actual repaired installer BOM has 283 packages. Workflow wiring now
  uses it before existing final checksums/signatures. No product signing ran.
- Selected BOM and workflow signing-inventory smokes passed (0.020s/0.033s), along
  with actual producer/file-hash checks. No broad gate or native platform matrix.
  Original archive/package SBOM file-digest/coverage limitations are explicit;
  normalize those remaining final-release documents before full integrity claims.
- Existing Bitcoiner/Ditto events were retrievable at 3,144/3,143 seconds without
  republishing; the 18,848-byte revisit joined all owners. The default proposal is
  ready for owner review with measured limits, not an installed signed list.
- Unsigned local review data does not close signed artifacts, attestations,
  shelves, native/field acceptance or held publication. Full handover stays active.

## Iteration 166 — Actual archive/package SPDX and release workflow wiring

- Shared the exact-input module/file checks in a development-only releasebom
  package; the installer still selects exactly five inputs. Added artifactbom for
  actual ZIP/tar/Debian/RPM payloads. Libarchive only lists/streams selected members
  to stdout; the producer alone writes validated paths in fresh bounded staging.
  Traversal, links, special/unknown/duplicate entries and missing binaries fail.
- All ten source-94cad4d archive/package documents now bind real container/payload
  bytes and embedded Go module names, with actual SHA-1/SHA-256 and no owned private
  paths. Debian/RPM package counts grew from two to 138/137 for amd64/arm64.
  Independent inspection verified twelve executable SHA-256 bindings and the
  combined 22-file local review ledger (ADR-164/public measurement).
- Both GoReleaser SBOM profiles and the Windows signed-archive finalizer now use
  the same producer after their final byte streams exist. Linux CI provisions
  libarchive; Windows uses system tar.exe. Installer staging restores rerun-safe
  canonical replacement while the producer retains exclusive new output creation.
- The real maintained-config snapshot using the new producer succeeded in 1m4s:
  six archives, four Linux packages, ten SPDX documents and twenty verified
  checksums. Its review version is 0.0.0-review.fc7556d; the worktree contained these
  tooling changes and is recorded honestly. No remote workflow or signing ran.
- Focused reader/installer smokes passed (0.141s/0.023s), with the real shared
  installer still producing 283 packages/five hashed inputs; finalizer/checksum-rerun
  (0.782s), final inventory/public refusal (1.606s), and existing configuration/
  signing-inventory checks (0.059s). All prior assertions remain. No broad gate,
  matrix, stress/fuzz or unchanged timing retry. Runtime limits/dependencies unchanged.
- Signed distribution, attestations, shelves, native/field requirements and held
  publication remain unfinished. The full U1/B0–B9 goal stays active.

## Iteration 167 — Compiled relay defaults and reviewed owner edits

- ADR-165 implements a bounded compiled public document with pinned SDK proofs,
  internet-only authority and three-to-five endpoint profile. The trusted root
  supplies it to ContactsService.Run; construction and review grant no authority.
  The actual document remains empty pending §13 approval of the existing proposal.
- First startup preserves existing internet lists, including disabled/expired
  owner choices. Newer matching publisher revisions preserve disabled state and
  issuance high-water; a full store is not displaced. Expired/future included
  material stays visible/exportable/editable without preventing local startup.
- Network now prepares owner-signed endpoint replacements, displays full signature
  and exact endpoints/dates, and requires explicit confirmation. Activation binds
  the source digest and commits source disable/replacement import atomically,
  revoking previous epochs immediately. Repeated owner edits retain one identity,
  and shared endpoint retries survive editing. The eight-list/32-entry/30-day
  bounds and normal transport admission remain unchanged.
- Focused proof/startup/replacement smokes passed (0.167s; retained-backoff follow-up
  0.105s), real ContactsService expired-default lifecycle (0.121s), actual operator
  API/CSRF/confirmation flow (0.364s), locale parity (0.039s), source/shipped renderer
  and shipped-source literal contract (1.118s). Generated module/demo are current.
  No broad gate, stress/fuzz or browser/platform matrix ran.
- No actual default curator key or signed default data, public probe, push,
  Actions, product signing/tag/release or publication. S7, native/field acceptance,
  held distribution and the full U1/B0–B9 handover remain unfinished.

## Iteration 168 — Local compiled seed-data preparation

- ADR-165's follow-up adds scripts/defaultseeds: a local-only SDK producer for an
  exact reviewed unsigned manifest and dedicated private curator key. New key
  creation is explicit; existing key/public-output paths are preserved. The
  producer verifies the complete pinned document before exclusive synced output.
- A concrete unsigned draft records the three proposed endpoints and public
  manifest profile. Its dates must be refreshed for actual approved signing.
  It is review material, not app input or approved authority.
- The focused disposable-key producer smoke passed (0.056s). No actual project
  curator key or proposed-endpoint signature was created. §13 approval is pending;
  the compiled document stays empty and all distribution/publication holds remain.

## Iteration 169 — Command-port ownership through shutdown

- ADR-166 independently reproduces command-port release before process Close and
  worker joins. Claims now remain held until those existing operations finish,
  so a competing manager/gateway cannot acquire the retiring owner's reservation
  during shutdown. Allocation, native controls and stop bounds are unchanged.
- The new barrier/competing-allocator smoke failed before repair and passed after
  it (0.042s). The existing actual Windows persistent-port restart test passed
  once after the change (1.623s), with original assertions/deadlines intact.
- A temporary Windows child experiment rejected a counter-only join: after
  parent reap and inferred zero ActiveProcesses, the child process handle still
  reported WAIT_TIMEOUT. A diagnostic follow-up directly captured two member IDs
  before/zero after, but changed observation timing. The candidate was removed;
  no speculative delay or timeout increase remains. Public measurements retain
  these limits. Complete descendant joining and broader native scheduling remain
  open in BLOCKED-U1-native-package-parallel.md.
- Focused checks only; no full gate, broad race/fuzz/stress or platform matrix.
  §13 relay approval, actual signed default data, field acceptance and held
  distribution/publication remain unfinished. Full U1/B0–B9 goal stays active.

## Iteration 170 — Targeted original-event retention after two hours

- Development-only relayretention now selects one exact endpoint from the
  existing identity-bound research state. Unknown/unaccepted selectors are
  refused before source-store opening; publication cannot use the selector.
  Filtering never reindexes samples or creates/refreshes approvals. The focused
  invalid-selector/publication-boundary smoke passed (0.081s).
- One bounded original-event revisit of each proposed relay authenticated exact
  readback at 8,060 seconds (Bitcoiner), 8,081 (Ditto) and 8,730 (NOS). No new
  messages or identities were created. Each appended one observation, preserved
  all unselected histories, and joined connections/pending/active transfers to
  zero. Socket bytes were 9,765/9,041/9,524 under unchanged ordinary caps.
- Public measurements and the concrete proposal retain exact times/IDs, older
  observations and future-retention limits. These later readbacks do not enlarge
  ADR-162's separate unknown-ID recovery proof or give NOS complete history.
  §13 approval remains pending; compiled defaults stay empty and publication
  holds remain. Full U1/B0–B9 acceptance is still unfinished.

## Iteration 171 — Path-scoped Windows installer cleanup

- ADR-167 replaces global taskkill image-name selectors with the installed CLI's
  fixed maintenance stop. It derives its own native image directory, accepts no
  target arguments and reads no app config/state. It excludes its own process,
  verifies sibling executable paths and binds termination/wait to held handles.
  Unknown/inaccessible foreign processes never authorize a name-based fallback.
- Install/uninstall firewall deletion now includes the exact installed program
  path as well as the Beacon rule name. Read-only native netsh help verified the
  parameter. No actual firewall or other user OS configuration was changed.
- A real Windows component smoke stopped an owned temporary Beacon process,
  preserved another same-named process in a different directory and let its own
  helper exit successfully (0.517s). Existing installer data-preservation checks
  now also reject unscoped process/firewall cleanup; scripts/literal checks passed
  (1.159s), locale parity (0.044s). No full gate or broad matrix ran.
- Actual compiled installer review follows. Administrative/all-user installation,
  complete descendant joining, broader native/field acceptance, §13 default relay
  approval and held signing/publication remain unfinished. Full goal stays active.

## Iteration 172 — Current unsigned distribution review

- The maintained local snapshot built from clean application source fd20de4 as
  0.0.0-review.fd20de4, including the latest relay controls, shutdown ownership
  and installer helper. It produced eight zero-CGO binaries, six archives, four
  Linux packages and ten actual-input SPDX documents in 118.84s.
- Independent inspection verified all eight embedded VCS revisions were fd20de4
  and unmodified, their declared OS/architecture/CGO, all twenty archive/package
  and SPDX checksums, twelve packaged executable bindings and the embedded module
  names in each matching document. The native Windows CLI version smoke matched.
- Real Inno compilation with the actual GUI/CLI payloads succeeded in 30.54s;
  the unsigned installer is 25,891,607 bytes. The real packaged maintenance entry
  passed. Installer SPDX has 283 packages/five exact hashed inputs matching the
  reviewed payloads. The combined twenty-two-file ledger verifies successfully.
- Public measurement release-review-current-2026-12-04.json records source,
  names/sizes/hashes and limits. Local outputs are bin/review-fd20de4-current.
  Pre-build test hooks, signing, publication and announcement were skipped. No
  installer execution, OS policy change, signing step, attestation, tag or remote
  workflow. No broad gate or platform/native matrix ran.
- These are unsigned review artifacts, with explicit empty compiled relay data
  pending §13 approval. They do not establish current loaded RSS, whole-wire/
  battery, native/field acceptance or signed release/shelf/publication. Full
  U1/B0–B9 completion remains unproved and the goal stays active.

## Iteration 173 — Current runtime and relay-edit smokes

- One 10.94s Windows LAN startup observation ran the actual fd20de4 reviewed CLI,
  with fifty owned static fixtures and all four services / real stores available
  without restart. It served 145 requests, preserved all site bytes and measured
  peak/final working set 55,951,360 bytes (53.36 MiB), under the default GC
  environment. The executable hash matches the current unsigned review.
  The five-minute result remains null; this is not a soak, leak, idle-wire,
  battery or graceful Windows shutdown proof (ADR-029 follow-up).
- One actual English desktop browser flow verified the shipped relay-edit module:
  separate curator signature, visible local owner signature and exact addresses,
  preparation without approval, typing clearing consent, confirmed import and
  atomic previous-source disable/new-source enable. Actual store and UI agreed;
  no browser error or outside page request, fixture join exit zero. The served
  module hash matches the checked-in minified asset (ADR-165 follow-up).
- The new focused runner preserves the existing browser matrix/assertions and
  executes one context only. Public runtime-smokes-2026-12-04.json records raw
  memory samples, source/artifact/module bindings and explicit scope limits.
  No product code, GC limit, timeout or existing assertion changed. The compiled
  relay document remains empty pending §13 approval; broader acceptance and held
  distribution/publication remain unfinished. Full handover goal stays active.

## Iteration 174 — Approved SDK-signed relay defaults

- On 2026-12-04 the owner approved Bitcoiner, Ditto and NOS as defaults, including
  SDK seed-data signing, direct local main commits and smoke-only validation.
- Generated the real pinned public document using the existing strict SDK
  producer and a dedicated protected curator identity outside the repository.
  The document is compiled in internal/links/defaultseeds/internet.json; its
  signer, exact dates and SHA-256 are in docs/s7-relay-proposal.md. It expires
  2027-01-03 06:55:35 UTC; the existing 30-day bound is unchanged.
- The actual-root smoke verifies fresh installation of all three endpoints and
  persistence of an explicit disable across restart. Isolated application
  fixtures disable the actual compiled list through the real encrypted book
  before startup; production has no new override. Existing custom-list assertions
  also check that this disabled baseline is preserved.
- SDK-data/root/owner-edit and source-literal smokes pass. One actual shipped
  browser-module edit smoke passes with the real command-owned API/store, exact
  review/consent, local replacement signing and both fixture roots joined.
  No browser matrix, soak, full gate or public relay probe was run.
- Earlier fd20de4 unsigned review artifacts predate these defaults. Product
  signing, push, Actions, tags, releases, publication and remote configuration
  remain held; public release metadata stays empty. Native/field/human acceptance
  in docs/owner-handover-inputs.md remains open. No broad milestone is completed.

## Iteration 175 — Unsigned artifacts with approved defaults

- Built clean source 50fcbc20aad59b9c3456eef3bfc53e10673d5f75 through the
  maintained GoReleaser configuration, using a local output directory and skipped
  before/publish/sign/announce stages. The eight zero-CGO binaries, six archives
  and four Linux packages completed in 78.44 seconds at parallelism two.
- Verified clean VCS/target build metadata, all twenty GoReleaser checksums,
  ten SPDX documents and twelve packaged executable bindings. All eight binaries
  contain the exact SDK-signed approved public document, SHA-256
  caafab07ba001f36f917d992aa1fd377c3e6e861c5fd2af1951c257b57703a4a.
- Compiled the unsigned Windows installer from those exact reviewed payloads
  in 29.12 seconds; 25,894,774 bytes, SHA-256
  bbb8574145608c3fb2cd9140d1e096240d81bcbefb7efb51ae2bd1b6acbccb65.
  Native CLI version and no-target maintenance entry smokes pass. The installer
  was not executed. Its SPDX matches all five exact inputs and payload modules;
  the combined twenty-two-file checksum ledger and eleven SPDX documents verify.
- Local outputs are bin/review-50fcbc2-current/. Public evidence is
  docs/measurements/release-review-approved-defaults-2026-12-04.json. Earlier
  fd20de4 artifacts remain historical and do not contain these relay defaults.
  No product signing, attestation, push, Actions, tag, publication, installation
  or remote configuration was performed. No additional test matrix or full gate
  ran. Wider native/field/human and held release acceptance remain open.

## Iteration 176 — Published signed development preview

- The owner authorized finishing release/publication with testing and acceptance
  deferred. Published v0.1.0-preview.4 from clean source
  7fd53b4efc7dff4c06381c76a4bae22e1053328e through the tag-only Actions workflow.
  All five jobs succeeded. The 53 assets include six archives, four Linux
  packages, the self-signed Windows installer, eleven SPDX documents, twenty-six
  Sigstore bundles, provenance and an SDK-signed shelf of all eleven downloads.
- Configured the existing project self-signed Windows certificate and a separate
  SDK shelf publisher in encrypted GitHub secrets. No key/password was committed
  or printed. Certificate thumbprint is
  82BBBA49C806E8FB4288B6C178D1F79E6FF18F59; SDK shelf publisher is
  36cc26fb4e8d70a61b8974310b8ad27cec8100c769b340d4e27d15b1d9a638fa.
- Corrected actual GitHub draft behavior: resolve draft REST records by ID and
  permit their opaque URLs only in output-free artifact preflight. Published
  metadata still requires canonical tag URLs. Actual downloaded draft artifacts
  pass the corrected preflight. Prior failed/abandoned drafts were never public.
- The workflow wrote metadata in ccd047cfed79e7f0d0ea263b23f86f27d44f0b3a,
  requested Pages and verified exact public download/metadata bytes. Pages now
  uses main /docs. docs/measurements/release-publication-2026-12-04.json records
  the actual run and inventory.
- Landing sources now use real desktop/phone captures in both languages/themes,
  without fabricated peers or delivery states. The application UI source is
  unchanged between capture source ce45e71 and release source 7fd53b4. Preview
  labels distinguish included code from deferred acceptance; the static demo
  remains explicitly sample data. Pages built landing commit 8c2cc84; seventeen
  live files match their exact committed bytes, including the three landing pages,
  demo, metadata, SVG/ICO favicons, CSS/JS and eight screenshots. The public SDK
  shelf summary confirms its publisher and all eleven downloads. The receipt is
  docs/measurements/publication-2026-12-04.json. Abandoned private drafts/tags
  were removed; v0.1.0-preview.4 is the sole published release.
- No full gate, native installer lifecycle, fresh-machine, soak, fuzz, platform
  or browser acceptance matrix ran. CI, nightly fuzz, memory soak and accessibility
  workflows remain manually disabled while acceptance is deferred. Native/field,
  human language and broad U1/B0–B9 acceptance remain open, with known limits intact.

## Next Target

The requested signed preview release and metadata publication are complete.
Preserve the approved relay document, owner choices and published artifact hashes.
Testing and acceptance are explicitly deferred by the owner; do not restart full
gates, field checks or extensive workflows. Remaining acceptance and reviewable
material are recorded in docs/owner-handover-inputs.md.

Continue the full U1/B0-B9 revision-1.2 handover. The authoritative requirement
inventory is docs/handover-audit.md; bounded implementation, missing software and
external acceptance remain distinct. No broad milestone is complete.

1. Preserve the substantive TestNoHostLiteralsOutsideSeedLists contract and its
   narrow source-role boundaries. Keep traffic's whole-wire idle, native application
   keepalive/battery and physical/field evidence limits explicit; iteration 154's
   5,000-record pressure proves bounded input/admission, not 5,000 admitted rows.
   Iterations 156–158 now provide reviewed resource sources, guarded HTTP and
   actual update/runtime caller migration, with policy/registration ownership and
   live Network counts. Iteration 159 adds shipped-Go/embedded-asset inspection
   and fixes a route-probe finding. Do not exempt entire code areas or obscure
   host strings. Approval alone admits no download.
2. Continue ADR-161/162's resumable S7 retention evidence without regenerating test
   identities or republishing events. Bitcoiner/Ditto have actual unknown-ID
   encrypted-store recovery; NOS/Primal have later exact readback. The three-relay
   approved document is docs/s7-relay-proposal.md. Preserve existing-event history,
   ADR-165's default-list/owner-edit implementation and the actual approved
   SDK-signed source document. Keep history-disabled-source limitations explicit;
   the published preview carries the approved document. ADR-126/158 implement the exact S5 spike and direct-native
   site bulk behavior; iteration 161 adds attachment/snapshot/copy object credit
   and producing invocation ownership; iteration 162 adds finite guarded circuit
   forwarding and endpoint carrier ownership. Preserve ordinary/idle caps, source
   admission, relay consent/cancellation and standard SDK wire behavior. Keep
   broader native/field evidence separate from the completed bounded software.
3. Preserve the outstanding native/platform/field requirements: real Mac offline
   trust execution, Windows default-scheduling blocker exit evidence, desktop/
   administrative trust and lifecycle scope, complete NAT/route/ISP/SIM and
   different-network GP-5/GP-8 acceptance, and broader fresh reach/site/interface
   evidence. Cross-builds and local-topology smokes cannot establish those results.
4. Keep human lighthouses/first signed seed, two-SIM results and Banglish read-aloud
   tracked under the full handover. Release secrets and main /docs configuration
   are resolved for the published preview. Testing/acceptance remain deferred.
5. ADR-163/164 now provide concrete unsigned review material and actual-input
   installer/archive/package SPDX for the observed profiles. Preserve final-byte
   binding when signing changes files. ADR-167 completes the owner-authorized
   signed preview, installer shelf and verified metadata publication. Keep the
   published hashes and pending acceptance explicit. Commit directly to main
   without a PR; do not rerun the completed release merely to consume goal turns.

Use focused smoke checks only. Preserve existing assertions and known failures;
do not restart gates, stress/fuzz/browser/platform matrices or unchanged timing
retries. Recent phone identities, private attachment/offline bytes, selected-phone
cleanup, prior-settings import, macOS adapter and stored delivery-label software
are implemented with bounded evidence in their checkpoints; their broader
qualification must be assessed from the inventory rather than obsolete targets.
The active goal remains the complete handover, including all open acceptance.
