# U1 Native Default-Scheduling Gate Stability

Date: 2026-11-25. Status: open acceptance limitation, not whole-goal completion.

Scoped update, 2026-12-04: iteration 169/ADR-166 independently reproduced early
command-port reservation release during Manager.Close and moved release after
process-close calls and worker joins. The focused ownership smoke and existing
native persistent-port restart check passed with unchanged existing assertions.
This is not evidence that all earlier timing failures had that cause. A separate
native experiment rejected an empty job counter as sufficient proof of child
completion: one child-handle wait still reported WAIT_TIMEOUT after the candidate
wait returned. No counter-only wait, arbitrary delay or larger timeout was
retained. Complete native descendant joining and default scheduling stay open.

Scoped update, 2026-12-03: iteration 102 traced and fixed a separate Links startup
deadlock involving an undrained address-event subscription and synchronous
circuit-listener setup (ADR-100). A deterministic SDK event-bus reproduction and
focused combined TCP/QUIC mailbox smoke passed with unchanged timing bounds.
This is not evidence that the folder-burst/default-scheduling failures below are
resolved. Full native acceptance stays open under the owner's smoke-only policy.

Three default-scheduled full-gate validation attempts failed intermittently on
Windows, despite independent focused tests and one traced package run passing.
Do not accept a cached run or an unchanged retry as proof this is resolved.

## Evidence

1. The first failure had no completed folder-burst snapshot and a command that
   did not reach its second run. The then-pending UI entrypoint was moved out
   of the checkout; the baseline was clean at `13d8a57` before diagnosis.
2. The single traced native server suite passed in 22.292s, with zero shared-TEMP
   watches. This excluded neither scheduling delays nor slow publication.
3. After notification hardening, the unchanged three-second burst check failed
   with all 20 apps and one rebuild already published. Diagnostics showed one
   reconciliation still active, no native/reconciliation error, and no pending
   debounce. The test did not observe the existing 600ms stable window before
   its deadline; late publication versus delayed observation is not separated.
4. After cancellation-order fixes, the unchanged restart check failed with a
   starting page and `ManagerBusy:true`. Notification work was not running and
   its last duration was 8.9867ms. The manager was busy closing/starting/checking
   the replacement; exact child/OS timing is not yet established.

Operation diagnostics now report that work and bounded logs without waiting for
the manager lock. Watcher reports retain event/debounce/reconciliation facts and
errors. Neither test's assertions, timeout, or intra-package parallelism changed.

## Serialized Package Comparison

The full native `make check` passed with process-local `GOFLAGS=-p=1`, using
serialized Go package execution. This retains full lint, race instrumentation,
every test and its internal parallelism/deadline, version injection, all zero-CGO
targets, tray build and shipped-file checks. No source gate or CI flags changed.

That passing comparison did not prove that package scheduling caused the earlier
failures. A later run with the same GOFLAGS also failed SSE, rename, debounce
and slow-command timing checks (server package 194.548s). Serialization alone
is not a reliable workaround. Do not present it as unqualified acceptance or
mark U1/B0 complete because of it.

## Isolated Linux Validation

The restored UI service passed the unchanged full gate in a local Linux Docker
container with Go 1.27.4, Node 24, Python 3.11, PHP 8.2 and golangci-lint 2.15.0.
The container had four CPUs, 6 GiB memory, an executable temporary filesystem,
no network access, no published ports and no writable host-source mount. The
source was copied in; Git executable modes were restored inside that copy.
No Go test scheduling flags, assertions or deadlines were changed for this run.

Initial container setup was corrected rather than changing tests: Debian needed
the `python` alias, `--init` was needed to reap orphaned command fixtures, and
Windows-to-container copy had changed a tracked HTML file from 644 to 755,
causing the existing executable detector to classify it as a command. Restoring
the Git index modes fixed that reproducible transfer artifact. The corrected
gate passed, including server race tests in 10.280s and all three zero-CGO builds.

This is valid Linux evidence and a practical local development path. It is not
Windows acceptance and does not establish the cause of native host timing drift.
The native default-scheduling criterion remains open.

## Independently Verified Hardening

- A deterministic test failed before repair because a blocked change callback
  blocked the restart caller. Notifications now use one owned coalescing worker.
- Shutdown cancels work before waiting on startup locks/watchers, joins startup,
  monitor and notification workers, and preserves callback failures for owners.
- Failed constructors roll back acquired resources. These behaviors have direct
  race-detector proofs and are not asserted to explain both intermittent tests.

## Exit Evidence Still Needed

Capture an uncached default-scheduled failure with the new phase/log diagnostics
and fix a demonstrated cause, then verify default scheduling without altering
deadlines or assertions. A reliable native execution environment can also supply
acceptance evidence. GitHub Actions remain prohibited by the owner's instruction.
Independent U1 work may continue with the disclosed local orchestration result;
this acceptance limitation must stay open until evidence closes it.

## Unified Runtime Integration, 2026-11-25

The combined identity/LAN/events/UI checkpoint passed the complete Linux gate,
including three zero-CGO target builds, after two independently demonstrated
concurrency repairs: Windows bundle publication/verification and the upstream
Nostr SDK subscription send/close race. Those source defects have focused native
regression evidence and are separate from this acceptance limitation.

An uncached native comparison overlapped the container's cold cross-compilation.
It failed across CLI, setup, TLS, discovery and site timing checks. This overlap
was an orchestration mistake and is not an isolated Windows measurement. Keep
whole fixture suites sequential even when their network namespaces differ.

After the container stopped, a sequential uncached native suite passed the
new Runtime/CLI, Events, Bundle, identity, first-run, TLS, UI and scripts. It
still failed:

- `TestLANServiceRestartsSameIdentityAndMDNSLifecycle`: readiness did not arrive
  within the unchanged five-second bound (test duration 6.60s).
- `TestSlowCommandAppPublishesAStartingCardWithoutBlockingTheDashboard`:
  dashboard construction took 1.9200383s (package duration 56.835s).

No native root cause is established by those timings. No timeout, assertion,
intra-package parallelism or gate/CI policy was changed. A fresh Linux container
with four CPUs, 6 GiB, an internal-only LAN without WAN/published ports, copied
source and restored Git modes passed the complete gate. An internal LAN is
needed for the real multicast tests; network-none has no supported interface.
This supplies Linux evidence, not Windows acceptance or milestone completion.

Machine-local transcripts are `beacon-integration-native-race.log` (overlapping
comparison), `beacon-integration-native-sequential.log` and
`beacon-integration-linux-gate.log` under the approved temporary `kilo` folder.

## Iteration 42 Native Affected-Package Evidence, 2026-11-26

Full native lint passed. A default-scheduled affected-package race run passed
command, app supervisor, app detection, scanner/indexer/command supervisor,
UI/dashboard/preferences, doctor, i18n and scripts/demo/landing. Server failed
`TestAssignedCommandPortPersistsAcrossBeaconRestart`: first port 7400, replacement
port 7402 (test 2.15s; package 16.130s). Its assertion and scheduling are unchanged.

The port-registry diff changes diagnostic constructors only. The current policy
still prefers a saved port only when it can claim and bind that port; no port
allocation, persistence, listener or process-tree behavior changed in this work.
After the run, 7400-7408 had no listening sockets; a later observation found one
7403 TimeWait socket. Those observations cannot establish ownership/availability
of 7400 at the failure. Contention, transient OS state and child teardown remain
unseparated possibilities. No cause or repair is claimed, and the failed fixture
was not retried unchanged to obtain a green result. This adds native evidence;
it does not close or broaden Linux evidence into Windows acceptance.


## Iteration 49 Native Affected-Package Evidence, 2026-11-26

A default-scheduled affected-package race run passed invite, address-book,
identity, i18n, dashboard, app, links, scripts and demo packages. The command
package failed TestDeliveryModeChangesReachRealWatcherAndTransport: at its
unchanged five-second transition deadline the saved/active mode was beacon and
LAN was allowed but not running (test 18.38s, package 37.579s). The test did not
capture its service lifecycle at that failure; subsequent failure diagnostics
now include that snapshot without changing its assertion/deadline.

No root cause is established by this timing. This iteration adds a locally owned
contact store to Links, but the observed deadline alone cannot separate that
work from existing native lifecycle/interface contention. An earlier focused
mode/application run passed, and the actual serve/CLI Network browser later
passed transport stop/restart and cautious/outage checks. Those are scoped
proofs and do not close default-scheduled native acceptance. The failed affected
suite was not retried unchanged to obtain green.

A separate CLI localization fixture failed because it did not supply the newly
required private contact array. It now supplies that real schema and checks the
original raw discovery/identity data plus literal contact-name data in Banglish.
The client also rejects missing/null arrays. Corrected targeted native command
checks passed (2.684s); this repair does not explain the restart timing failure.
Native component races passed: addressbook 4.037s, identity 4.597s, invite 1.533s,
dashboard 3.169s, i18n 3.555s. The existing blocker and every exit condition remain.
