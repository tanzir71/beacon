# ADR-082: Expiring Internet-Path Practice Drill

Date: 2026-11-27. Status: scoped native/browser and isolated whole-gate proof;
native whole-suite stability and wider milestone acceptance remain open.

U1 requires network drill as a real command; B7 requires the drill to refuse
the dials it advertises, end itself and report what remained reachable. The
first profile temporarily pauses the Internet message-delivery family. Beacon
paths retain their current permission. This is a session practice restriction,
not an OS-wide internet outage, a saved delivery mode or a lighthouse feature.

One controller belongs to the app root, outside the four supervised services.
Its constructor performs no I/O, owner callbacks or background work. It admits
one detached operation, with explicit stop and joined root shutdown. A practice
duration is five to 600 seconds; Network will offer useful minute choices and
the CLI/API share the same bounds. None of the existing traffic, payload,
connection, store or gate limits changes.

The controller owns an immutable monotonic deadline read by the shared delivery
policy and guarded Internet transport. Admission ceases to be restricted at that
deadline even if final report work is delayed. The overlay can only remove the
Internet family: saved automatic/internet/beacon/cautious/mailbox preferences
remain authoritative, including edits during the drill. Existing Events source
refresh/cancellation joins retiring clients; an operation cannot report running
before their active count reaches zero. No new endpoint or probe is introduced.

Reports read existing reach owners. A bounded in-drill frame must contain a
positive observation, and that target/source/scope/transport must still have a
fresh positive end observation. An answer first observed after expiry cannot
become proof of availability during the pause. Timestamps and actual coverage
remain visible; missing WAN observation owners remain missing. The controller
keeps only the current report in memory. Each snapshot/answer list is bounded
by four times the existing 256-peer ceiling; no history accumulates across
samples or operations. Caller copies cannot change its retained evidence.

The fresh complete isolated baseline passed at b00c8b9. New tests first failed
on the absent policy/controller. The first report implementation then failed a
functional regression by counting an answer first observed after expiry; that
case drives the in-drill evidence frame. Native policy/controller race checks
passed (1.053s/11.185s). Private API tests first failed on the absent binding,
then passed (1.181s), including UI replacement, fresh nonce and root join.

The actual production app first lacked the controller, then exposed stale false
pause data through an omitted JSON flag. Policy snapshots now include explicit
true/false. The real file/watcher test passed in 1.597s, preserving configuration
bytes on start and retaining settings edited during the drill after stop. CLI
start/status/stop and invalid-input checks passed in 1.499s after the initial
missing command/option failure. Admission keeps its 202/fresh-nonce contract.

Actual signed-source TLS/WSS owner integration passed in 27.186s: clients joined
before running was reported, connection permits were released, new guarded
clients were refused without changing durable retry, and real WSS work resumed
at its original due time after automatic expiry. Fixture-only local roots do
not establish public relay/ISP acceptance. Two actual production nodes committed
a LAN message during an eight-second pause and retained its target's confirmed
response in the automatic report (9.885s). Scope/coverage remain honest.

The lazy browser-asset test first failed at the absent route. Separate assets
and English/Banglish catalogs are implemented; initial full dashboard/catalog
native races passed in 2.198s/2.374s. The actual two-app browser/CLI flow passed
explicit start/stop, refresh recovery, automatic expiry, real recipient LAN
delivery/report and byte-unchanged configuration. Guest viewers make no private
drill reads. Controlled read responses separately prove stale positive countdowns
expire visibly and failed reads clear facts; those are UI protocol proofs.

Both languages/themes passed four axe AA/2.2 scans at 320px without overflow or
duration/focus loss; screenshots were inspected. Review added the actual completed
duration so the report cannot be confused with the next selected duration. The
revised actual-browser flow and four scans passed again. Final targeted native
delivery/controller/API races passed in 1.043s/16.085s/1.194s, including held final
report work after expiry and sanitized panic cleanup with selected error copy.
The policy expires independently while that callback still owns admission.

Native lint initially required exported-error comments; full native lint is now
zero issues. Final complete dashboard/catalog/demo races passed in
3.300s/3.921s/1.709s. The regenerated static demo passed both languages/themes,
320/1440px, all six areas, axe AA, both static bases and zero API/outside requests/
service workers. Private forms stay hidden and the actual scoped catalogs load.
All recorded native/browser handles are joined. At that point the changed-source
whole gate and final fixture cleanup remained pending.
A section-8.1 review replaced the technical term peer with computer in the report
copy in both languages. Revised native dashboard/catalog/demo races passed in
2.405s/2.593s/1.547s. The actual browser/CLI/LAN/report flow and four 320px axe
scans passed again; revised screenshots were inspected. This changed copy is
separate from the first full-gate snapshot; its gate and repair evidence follows.
No complete fire-drill/milestone acceptance or publication is claimed.

The first whole gate passed at source tree
6fd1753ddd67e3e361055f91b87685033e1ca352, including transport races in 498.307s
and all builds/scans. The final-copy tree c9dc2e36eeb0891fdadd87aff080b4f8e0340dbf
failed the existing four-source fairness workload at its unchanged owner deadline:
four sources remained ready, four of eight messages were delivered and four
recipient returns remained. Both terminal containers were inspected and removed;
the failure log is retained. Diagnostic counts were collected before a targeted
repair; no limit or deadline changes
or unchanged retries are accepted as a repair.

The diagnostic-only native run passed in 185.080s and is not a repair claim.
A separate actual TLS/WSS test failed on a receipt being published to an unrelated
approved source despite an authenticated active parent route. Controls now prefer
the exact committed parent sources from the existing encrypted journal. The read
binds the Events invocation and original/receipt parent; wrong bindings fail closed.
Legacy unclassified journals remain valid and fall back. There is no schema change,
new source authority, control-OK cache or relaxation of device confirmation.
Original publications still fan out normally.

Missing/inactive hints use normal fan-out. Failed preferred attempts permit fan-out
on retry; at most twice the existing 256-item control-queue ceiling of private
packet hashes is retained per Run, and exhaustion disables hints. Actual fallback
passed with the preferred endpoint kept connected but silent for receipt responses
(6.108s), including the unchanged response timeout and both connections remaining
ready. An initial shared-backend fixture accidentally supplied a second arrival
hint; suppressing that secondary live duplicate made the test exercise the intended
failure rather than ordinary fan-out. Parent/restart/legacy/wrong-parent/terminal
checks passed in 2.222s. The preferred-return regression passed after its initial
functional failure. The unchanged four-source/eight-message workload then completed
originals, receipts and terminals in 123.550s (package 124.707s). The whole revised
gate evidence follows; no unchanged green retry substitutes for that repair.

A bounded local hint-read deadline now leaves the claimed control queued for
its normal retry instead of failing Events; corruption remains a service error.
Review superseded tree 88dcefc38c5afad12682832932f25dc2fba61b26 during tests,
after format and zero lint. Its intentionally stopped container exited 143
without OOM, was inspected/removed and its helper joined. It is not gate evidence.
Revised native parent/terminal and actual preferred/fallback races passed in
1.659s/6.466s.

The final complete isolated gate passed at source tree
7aabe49dbe64e8bba97a2de1ca3f17e8b7022258: format, zero lint issues, default race
(command 356.860s, application 401.182s, Events 395.111s, Links 132.786s,
Internet 460.137s, dashboard 3.176s, demo 1.366s), version injection, three
zero-CGO targets, optional tray and shipped-file scan. Unchanged delivery/drill/
bundle/book/identity and other packages reused passing Go cache. No full-gate
scheduling, test count, deadline or original resource/traffic limit changed.
The four-CPU/six-GiB final fixture ran 14:28:28Z-14:39:52Z, exited 0 without OOM,
was inspected/removed and its helper joined. The empty sole internal network was
inspected/removed. All owned handles are joined; artifacts/cache remain. Only
STATE and this ADR changed after the accepted tree. Native whole-suite stability,
wider WAN/role/field qualification, full B7 acceptance and publication remain open.
