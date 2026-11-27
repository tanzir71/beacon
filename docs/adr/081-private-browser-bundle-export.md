# ADR-081: Private Browser Bundle Export

Date: 2026-11-27. Status: scoped native/browser proof; full gate pending.

The Network area gains an offline-file form backed by the existing root-owned
bundle jobs. It explicitly selects queued originals/receipt controls and/or
saved contacts, uses a private passphrase, recovers the current operation after
refresh, requests cancellation and downloads a completed encrypted result.
Browser upload/import is a separate remaining step. The four-service boundary,
single-job admission, root join and delivery/receipt rules remain intact.

GET/HEAD /_beacon/api/bundle is a root-owned read behind the same exact loopback
operator capability as every bundle path. It reports configured owner support,
root availability/current-job presence and the original shared constants:
160 MiB archive, 1 MiB chunk, minimum 12 Unicode runes and maximum 1024 UTF-8
passphrase bytes. These are existing bounds, not new limits. The read performs
no owner operation or filesystem access, remains usable while UI is stopped and
cannot admit a job. GET/HEAD are no-store/nosniff, unexpected queries fail, and
mutations still require the current UI nonce and same origin.

The controls, styles and copy load only with Network. Initial Home assets remain
91,545 bytes under the unchanged 100,000-byte limit. DOM nodes are retained across
polling/localization so focus and input survive. Unsupported/ephemeral owners
remain unavailable; unprivileged viewers see guidance and make no private bundle
reads. Configured support does not promise an owner's subsequent success.

Passphrase validation uses the reported rune/byte bounds, preserves accepted
spaces and clears the field after an admission attempt. A password field accepts
single-line input; multiline paste is refused visibly rather than trimmed. The
CLI continues to support exact multiline stdin. No password is saved in browser
storage, a URL or argv. Refresh reads the root's current job instead of retaining
a job ID in storage. UI replacement does not become the job owner.

Download reads use the shared chunk bound and require exact offsets, requested
byte lengths and one fixed total within the archive bound. An inconsistent or
incomplete result produces no file. Only complete encrypted bytes become a Blob;
the object URL is revoked after the browser starts downloading. The copy says
Download started because a script cannot attest that the user saved the file.
External CLI destination publication is distinguished from private downloadable
results. Neither writing nor downloading a file marks a message delivered.

New capability/asset tests first failed at the missing API/module. Protected,
read-only, UI-independent lifecycle and owner-limit checks passed native race;
Home separation and budget tests passed. Real production-app/browser export
followed by actual CLI import produced a 3,561-byte age file and one genuine
recipient message. The source remained Queued before/after download and recipient
import without its returned receipt. Exact spaces survived, input was unchanged,
the known message was absent from ciphertext, and refresh recovered the job.

Controlled browser responses separately prove canceling persists until the
reported joined state, malformed totals produce no download, and two bounded
chunks reconstruct exact bytes. These are UI protocol fixtures, not cryptographic
or worker-cancellation acceptance. Existing Go root/owner proofs remain. Complete
native dashboard/catalog race packages passed in 2.365s/2.457s. Both languages,
both themes and 320px passed four axe AA/2.2 scans, with inspected screenshots,
no overflow and preserved focus/input. Old-locale error details are discarded
on language changes; the revised browser regression passed.

The fresh whole isolated baseline passed at 5ea5d91. Native browser-source lint
reported zero issues. The changed-source full gate at
3df9b3b29423793208ec00ac62ccd1a127794e2d passed format/lint but timed out
application/Events at the unchanged ten-minute package limit (601.914s/600.283s).
Command and bundle passed in 590.755s/334.543s. Application was exporting genuine
terminal proofs; Events was constructing the maximum encrypted catalog fixture.
The active stacks do not establish the complete cause. No build or full-gate
acceptance follows from that run.
The generated demo also failed its stale-output check. Its generator now copies
the lazy bundle module/styles/catalogs, and the sample adapter allows those
local catalogs. Static-browser coverage serves the actual lazy Network assets
and requires visible guidance with private forms hidden. Internet transport
passed in 535.734s. The failed container exited 1 without OOM, was inspected
and removed; the log/state/cache/module artifacts are retained.

The retained iteration-81 capacity profile includes 41.50 sampled CPU seconds
in NIP-44 conversation-key creation. Its btcec two-result private-key wrapper
derives a public key that this caller discards. Direct use of the same pinned
secp256k1 private-key constructor preserves the exact type (btcec aliases it),
validation and peer parsing. The original manual ECDH x-coordinate sequence now
delegates to that pinned library's GenerateSharedSecret helper; HKDF is unchanged.
No new cryptographic construction is introduced. Reference/interoperability/
concurrency/invalid-key checks passed before the delegation in native race
(2.709s). An initial 100-operation comparison measured constructor/manual ECDH
at 5.156ms versus the library-helper reference at 2.706ms, so it did not
demonstrate a throughput improvement. After helper delegation, native identity,
receipt/wrap/cache/binding and generated-demo race checks passed in
1.826s/4.845s/1.995s. A 1,000-operation paired native race sample measured the
two-result-constructor/library-helper reference at 1.269ms versus revised SDK
0.938ms, approximately 26% less in that scoped comparison. This is not full-gate
causation or a general speed guarantee. The revised static browser demo passed
all six areas, both languages/themes, 320/1440px and axe AA, with both static
bases, sample reset/site behavior and zero API/outside requests/service workers.
Both bundle catalogs loaded; private forms stayed hidden.

The revised whole gate at 54ec88a75cf4bf0714d56b5e99c6fa5bf19da61b passed
format/lint but command/application/Events exceeded the original ten-minute
package deadline (602.151s/601.085s/600.518s); bundle passed in 372.518s.
The active work was CLI exchange, maximum exchange and genuine full-store
backfill respectively. The SDK change does not repair or explain these timeouts.

That run also caught the existing worker-panic/book-only fixture's next export
returning Busy after a failed status. Finalization unlocked status before
releasing the source-admission gate. The gate is now released while still
holding the status mutex: a reader cannot observe terminal state before that
job's own admission release. Active/canceling work and source promotions retain
their existing protection and joining. The original failure plus a bounded
512-admission completed/failed/canceled regression passed native race in 8.028s.
The loop alone also passed before repair (1.192s), so it supplements the actual
full-gate failure and is not claimed as deterministic reproduction. Final
root/HTTP cancellation, destination protection and nonqueuing source-promotion
regressions passed separately in native race (1.602s), with their original
blocked-worker/join assertions.

The final complete isolated gate passed at source tree
35ea7f92bb9022caa7457414551618bc7ef3fd38: format, zero lint issues, default
race (command 286.474s, application 305.072s, Events 301.632s, dashboard
2.434s, demo 1.192s), version injection, three zero-CGO targets, optional tray
and shipped scan. Unchanged bundle, identity, Links and Internet transport used
passing Go cache. This is the actual default command result, not fresh concurrent
execution of all large packages or a repair claim for the recorded timeouts.
Baseline, both failed candidates and final fixtures were inspected/removed;
the final exited 0 without OOM. The internal network was removed after checking
it had no attachments. Logs/snapshots/tooling/shared cache remain. All recorded
native/browser/gate/cleanup handles are joined; only STATE/this ADR changed
after the validated source.
The gate failure is retained; this is a source change, not an unchanged retry.
No original assertions, deadlines,
default package schedule, four-CPU/six-GiB resources, crypto, SDK version,
dependency, path list or protocol/store/socket/traffic bound changed. Native
whole-suite stability, physical/OS/human-language proof and the wider handover
remain open. Local main only; no PR, Actions, push, tag, release or publication.
