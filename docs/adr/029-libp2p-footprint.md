# ADR-029: S4 Footprint Of The Integrated LAN Application

Status: accepted for the S4 spike, 2026-11-25. Retain go-libp2p v0.52.0 with
authenticated QUIC v1 and TCP/Noise/Yamux. B1 and B9 acceptance remain open.

Current-source startup follow-up, 2026-12-04 / iteration 173: one short native
Windows LAN observation used the actual clean-source fd20de4 packaged CLI from
the current unsigned review. Its SHA-256 matched the reviewed executable. All
four services and the real Links/Events stores were available without restart;
all fifty owned static site fixtures remained unchanged. Over 10.94 measured
seconds / 145 requests, working set ranged from 51,462,144 to 55,951,360 bytes
(peak/final 53.36 MiB), with the default GC environment. No memory-limit or GC
override was supplied. The [raw samples and scope](../measurements/runtime-smokes-2026-12-04.json)
retain `five_minute_floor_satisfied: null`. This is a startup smoke under the
owner's current policy, not a new five-minute M11 acceptance result, leak/soak,
battery, idle-wire or other-platform measurement. The Windows observer terminated
its owned child after observation; it is not graceful-shutdown evidence.

## Decision and measured scope

The measured cost is workable for the current standalone app: current stripped
binaries are 32.80–34.53 MiB, and the Linux five-minute, fifty-site run finishes
at 41.84 MiB reported RSS, below the retained 60 MiB final-RSS floor. This evidence
supports keeping the existing transport library and standard cryptography.
Re-evaluate after peer/message load and later hardening measurements.

The exact binary hashes, source/module hashes, environments and every recorded
resident sample are in [the S4 record](../measurements/s4-2026-11-25.json).
Source commits: current application 95c3cb1; historical foreground CLI 4c52a11.
The latter serves Sites directly: its application runtime skeleton had not yet
been integrated into that command. Its original four-service readiness
expectation failed; source inspection established the mismatch. The historical
profile now checks its actual Sites API, while current profiles retain all four
service, identity, discovery and real Events-store checks. Historical records
explicitly leave service/store proof unset.

Both sources were built with the current go.mod/go.sum and replacement-module
manifests, holding dependency versions constant. The old source imports neither
libp2p transport. The size delta therefore covers the combined runtime, identity,
messaging, network and interface integration. It does not isolate one library.
The comparison is a controlled source rebuild, not a historical released asset.

## Binary size and portability

Toolchain: Go 1.27.4 windows/amd64, Node 24.22.2. Both builds use CGO_ENABLED=0,
-trimpath, -buildvcs=false, -s -w, an identical 0.0.0-s4 version and their source
commit. GUI variants add the production tray tag and windowsgui link setting.
The repository's Go floor remains 1.26.0. No new module or version was added.

| Target / variant | Historical MiB | Current MiB | Increase MiB |
|---|---:|---:|---:|
| Linux amd64 foreground | 16.36 | 33.73 | 17.37 |
| Windows amd64 foreground | 16.79 | 34.37 | 17.58 |
| Windows amd64 GUI/tray | 16.95 | 34.53 | 17.58 |
| macOS arm64 foreground | 16.00 | 32.80 | 16.80 |

The builder inspects dependencies per target and checks each actual binary's
embedded GOOS/GOARCH/CGO_ENABLED settings. All eight comparison binaries passed.
A follow-up inspection correction from host-only to per-target dependencies
retained every binary hash; no memory run used a different executable afterward.
The regular whole gate independently cross-builds all packages for its three
zero-CGO targets. These are scoped comparisons, not all release architecture sizes.

The build closure includes libp2p's default transport packages such as WebRTC,
WebSocket and WebTransport. Production config explicitly removes default
transports and installs only TCP and QUIC. A dependency's presence in the build
closure is separate from its activation. The record preserves that closure;
no claim of pruning all unused transport code is made.

## Resident memory

All cases create fifty temporary static sites and a separate state/config tree,
wait for actual readiness, warm up for five seconds and issue paced HTTP reads.
Current cases verify the public identity/discovery snapshot and an actual Events
conversation API through the production CLI. All four services must stay running
with one start and zero failures. The observer checks the input files unchanged
at the end, stops its own process and removes only its owned temporary tree.
No forced GC, GOGC, GOMEMLIMIT or GOMAXPROCS override is used.

Linux runs in an internal-only, unpublished Docker network with four CPUs and
6 GiB memory. Windows uses native default scheduling. Each case is sequential;
the client/observer and short CLI helpers are outside the observed server RSS.
Optional Tailscale probing and update checks are disabled in both comparisons.
LAN mode initializes the production discovery/transport host with no connected
remote peer. Loopback mode retains the current identity/store/UI but disables LAN
through the production listener policy. Differences include local discovery and
HTTP-binding behavior as well as transport allocation.

| Platform / case | Duration | First-minute median MiB | Sampled maximum MiB | Final MiB |
|---|---:|---:|---:|---:|
| Linux historical Sites CLI | 60 s | 19.56 | 20.09 | 19.57 |
| Linux current loopback | 60 s | 36.05 | 36.30 | 36.16 |
| Linux current LAN | 300 s | 41.27 | 42.15 | 41.84 |
| Windows historical Sites CLI | 60 s | 28.96 | 29.59 | 29.36 |
| Windows current loopback | 60 s | 36.38 | 36.73 | 36.73 |
| Windows current LAN | 60 s | 44.39 | 45.12 | 45.12 |

Observed first-minute LAN median increases: 21.72 MiB over the historical CLI and
5.22 MiB over current loopback on Linux; 15.42 / 8.01 MiB respectively on Windows.
These are one-run observations. The Windows sampling/probe overhead varies the
number of completed paced requests (504–1,475); this is not a throughput study.

Linux reads the owned child's VmRSS counter. The [kernel documents its resident
parts and approximate accounting](https://docs.kernel.org/filesystems/proc.html).
Windows obtains a fresh Process object for
[WorkingSet64, in bytes and including shared/private resident pages](https://learn.microsoft.com/en-us/dotnet/api/system.diagnostics.process.workingset64).
These are OS resident counters rather than precise private-heap measurements;
peaks between one-second samples are unobserved.

The full Linux case completed 26,037 requests in 300.06 s with unchanged sites,
healthy services and a joined SIGINT/exit-0 shutdown. Its final reported value is
43,868,160 bytes, below 62,914,560 bytes. The existing Sites-only five-minute
check and limit stay intact. A separate full-app workflow now checks the same
final-RSS limit; short or historical/loopback profiles cannot claim that acceptance.
Workflow definitions were edited locally; no Action was run.

Windows observations end with owned-process termination. [Node 24 documents that
Windows signals terminate forcefully](https://nodejs.org/download/release/v24.22.2/docs/api/child_process.html#subprocesskillsignal).
They provide neither five-minute Windows acceptance nor graceful shutdown proof.
macOS residency, GUI/tray runtime overhead, peer/message load, whole-app WAN
silence, partition soak and adversarial capacity remain separate work.

## Reproduction and boundaries

Use make footprint-build and make footprint-test, then scripts/footprint/measure.cjs
with an absolute built executable, the declared profile and duration. The README
has the native command. The builder uses a private source archive and the current
dependency graph; it changes no checkout, reference or remote. It verifies temporary
cleanup containment. Measurement parsing rejects absent/zero/overflow data; failure
tests prove an exited child is joined and its fixture removed.

During setup Docker Desktop stopped before the container build began. Its missing
API and stopped Desktop state were verified. After restoring Desktop, the original
owned idle container was confirmed exited 137 before being resumed. The native
build matrix supplied the Linux binaries too. No live measurement was replaced on
an observation timeout. No host install, trust/firewall change, tag, push, signing,
release or external publication occurred. The shipped-feature list remains empty.
