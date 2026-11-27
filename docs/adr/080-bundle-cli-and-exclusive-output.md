# ADR-080: Bundle CLI and Exclusive Output

Date: 2026-11-27. Status: implemented and verified in the isolated Linux gate; native/field qualification remains open.

## Commands and Secret Input

`beacon bundle export FILE --messages --address-book --passphrase-stdin` and
`beacon bundle import FILE --passphrase-stdin` use the running state-backed
application through its existing protected loopback API. Export requires at
least one explicit selection. `--state PATH` chooses another running local node;
the existing global language option controls both help and response language.
Status/cancel accept an optional exact job ID; omitting it reads current status.

Passphrase input is bounded before validation to at most 1024 UTF-8 bytes, with
the archive's existing minimum/nonempty policy. Accepted bytes are exact: no
space, CR or LF is trimmed. This preserves SDK/archive interoperability for
every accepted input byte sequence. The caller must supply matching protected
stdin data at both ends. No password argument, environment option, shell command
construction, plaintext archive, new crypto, KDF increase or secure-erasure
promise is introduced. Invalid password options report only the option name.

Mutations obtain the current UI invocation nonce for that request, retain its
same-origin boundary and require actual 202 admission. The shared JSON helper
keeps existing seed operations' 200 contract. Each request still has a five-second
deadline. Export/import poll under the command lifetime without imposing a new
whole-transfer deadline on the existing maximum queues. Output is one terminal
JSON status, including retained committed-prefix counts on failure; the admitted
ID is announced separately without secret input.

The application owns the job after the command exits, including interruption.
Current status is therefore exposed as a private root read rather than relying
on a response the command may have lost. Cancel is a distinct explicit mutation;
its returned status can remain canceling until work joins. Root reads keep their
UI-independent lifetime and exact operator capability. Job status remains bounded
to the one current job and is not durable across process replacement.

## Output and Configuration Ownership

An optional absolute destination on export selects external output instead of
retained private staging. The root worker uses the existing standard age writer
and its exclusive atomic publication path, including native file no-replace
support. The destination parent must already exist and remain trusted. Existing
files are refused, no source directory is created, and caller-owned published
files are not removed with the root's private staging. Saved describes actual
publication; it does not establish recipient/device delivery or future retention.
Private exports and bounded encrypted chunks still work without a destination.

The root owns a copy of the initial scanner configuration for output authority.
Admission and source promotion serialize against one bounded guard. A new job
receives Busy immediately while promotion owns the guard; there is no job queue.
Destination validation happens outside the status mutex, then admission is
rechecked before the worker starts. A canonical destination is reserved before
work begins and stays protected through cancellation, all file work and cleanup.
Successful Sites promotion updates the owned source snapshot before releasing
the guard. The original Sites update rolls back its options on failure.

The policy reuses existing ancestor/alias resolution. Registered source trees
and their ancestors/descendants are protected. A collection root is not itself a
site: direct non-HTML output files and excluded children remain distinct from
HTML files or potential site children. Managed private state cannot be selected
as external output. Existing filesystem/trusted-parent contracts remain; this
does not promise safety against the owner externally replacing trusted trees or
native/physical qualification on untested filesystems. The four services, owner
queue/store/payload/socket/traffic limits and default path lists remain.

## Evidence and Remaining Scope

Fresh whole isolated baseline passed at e478fd4. New CLI and destination APIs
first failed on absence. Focused native lifecycle/input/help/cancel races passed
(application 2.011s, command 2.018s). Final destination/promotion/cancel checks
passed in 1.568s/1.208s: active/canceling output cannot become a site, joining
releases that protection, later exports obey the promoted configuration, and a
held promotion returns Busy without queueing a job. Controlled callbacks/UI
fixtures establish lifecycle/protocol facts, not cryptographic acceptance.

Real command subprocess acceptance passed native race in 233.296s (case 227.54s).
Two actual production nodes, with LAN stopped and relay lists empty, exchanged a
queued message and real signed saved contacts through CLI-created encrypted files.
Recipient names/comparison state stayed local, duplicate import was idempotent,
and actual receipt/terminal/passive-proof exchanges retired all queued packets.
Writing a file alone retained Queued status. Exact whitespace in the passphrase
survived, input files stayed unchanged, overwrite was refused, wrong passphrases
reported failed jobs with no applied work, current status recovered the ID, and
the fixture USB directory retained only the published files. These are controlled
file fixtures, not physical USB, mobile, remote-network or human field evidence.

Lint findings were corrected without global exclusions, including fixture error
matching/imports/parameter and mandatory finalization expressed as an owned
guard join. An ineffective local-reference assignment was removed without an
erasure claim. A test-only os.Root.ReadDir typo was corrected; it was not a
product regression. Full catalog checking found the new CLI strings in the
library namespace. The keys moved to cli.bundle*; no verifier was weakened.
Catalog/current-demo checks then passed in 0.531s/0.142s. Final native lint has
zero issues.

The first whole isolated gate at source
3b95a7ecf145ee8805636be9d15fd8e3d789c577 failed. Command/application/bundle
passed in 429.522s/570.562s/195.352s. Events missed the original five-second
full-queue restart (case 149.04s) and both original one-minute genuine full-store
authentication bounds (indexed 60.10s/backfill 60.06s), with SQLITE_BUSY during
cleanup; package 493.063s. The WSS delivery test returned sql.ErrTxDone at
shutdown (case 0.51s; transport 512.857s). HTTP/TLS rotation observed the old leaf
(case 0.05s; package 0.476s). Formatting/lint passed; cross-builds were not
reached. The stopped fixture exited 1 without OOM. No failed result is acceptance.

The WSS shutdown path now matches its existing owner-cancellation handling when
Receive returns after cancellation. A deterministic real-guard/SDK regression
first failed with sql.ErrTxDone, while its live-store-failure and operation-only
timeout cases passed. After the three-line fix all three pass; real two-store
delivery and the unchanged malformed/binary/oversize/overflow/auth cases also
pass (native race package 20.786s). An operation's own canceled context does not
hide an error while the owner remains live.

The TLS fixture closed an unread response before CloseIdleConnections. The local
Go transport implementation can return from Close before its drain completes,
and a subsequent request can make the draining connection reusable again.
Diagnostic traces did not reproduce the failure in 50 native or 100 Linux
iterations, so those passes do not establish its cause or repair. The fixture
now reaches EOF before closing and explicitly requires a fresh connection for
the unchanged leaf-rotation assertion (native race 1.622s). Production authority
and TLS serving logic are unchanged.

The scoped original-source startup diagnostic passed (Events 440.652s; full-queue
case 214.94s, genuine maximum-store indexed/backfill 37.19s/37.74s). This is not
full-suite acceptance or an unchanged retry to claim repair. Its profiles were
mistakenly written into the fixture's ephemeral /tmp and disappeared at stop;
the preserved test binary/logs remain. A capacity-only diagnostic now writes
profiles into the durable container workspace. That original-source diagnostic
passed in 206.748s, with indexed/backfill readiness at 31.46s/38.26s. Its preserved
CPU profile attributes 109.14 sampled CPU seconds to SDK signature checks over
the three full-store starts, versus 35.54 seconds to the initialize caller
(including SQL/backfill); message decryption accounts for roughly 3.9 seconds.
The samples include race-instrumentation overhead and fixture setup; these are
diagnostic attribution, not a general latency guarantee.

The Service now retains bounded positive SDK signature facts across its Runs.
Each key uses the SDK-recomputed canonical event ID, public key and full signature;
an untrusted claimed ID alone never selects a cached result. New/mutated/evicted
packets still invoke the same panic-contained SDK verification. No invalid result
is cached, no cryptographic construction changes, and no plaintext or durable
trust is retained. A fixed FIFO bound of MaxMessages+3*MaxQueued covers a full
message store and ordinary queues, with lazy allocation; overflow evicts a fact
and only causes re-verification. Duplicate concurrent misses may verify twice
outside the mutex rather than queueing native work. Kind/recipient/ID/record and
control association checks still run on every path, and all bounded workers join
before commit/readiness/export. This supersedes the earlier implementation's
absence of signature memoization described in ADR-073; it does not qualify cold
full-store startup under competing package load. The first maximum-store start
still has no signature facts for its 10,000 genuine distinct packets.

New exact-fact/mutation/eviction/concurrency tests first failed on the missing
cache implementation, then passed with existing corruption/binding/cancellation
tests in native race (4.064s). The first revised gate at
be7ba35abd832dd09b8490257f9f1e4cbeb0202a stopped at two SA4000 warnings about
deliberately repeated test calls. Explicit result variables now ensure both
calls execute and retain the same assertions. That stopped fixture exited 1
without OOM; race/cross-builds were not reached. Revised startup evidence,
changed-source whole gate and final cleanup remain pending. No original test assertion/count/deadline, package
schedule, four-CPU/six-GiB fixture or product ceiling is being weakened.

The next whole gate at 9798b9ea687c38108bb33c64287fbf904aa4f4fc passed
format/lint but timed out command/application/Events at the unchanged ten-minute
package limit (600.810s/601.819s/600.496s). Command had reached ContactInvites
after the CLI exchange; application was signing genuine terminal controls and
Events was backfilling rows. Those packages remain unqualified. Transport passed
in 564.267s and HTTP/TLS in 1.453s, including the earlier repairs. No cross-build
acceptance came from this failed run. The fixture exited 1 without OOM and was
inspected/removed, retaining its log/state. Memory-limit events and approximately
151 MiB swap were sampled; they do not establish a cause.

The existing pinned SDK KeySigner recreated its library private/public-key
representation on every event. Its original signing body is now extracted into
NewEventSigner, retaining an immutable library key capability for that KeySigner
lifetime. It calls the exact same schnorr.Sign with the same FastSign option,
canonical SetID and signature serialization. Ordinary Event.Sign uses that body
once; NIP-59 ephemeral keys remain fresh. KeySigner copies retain a shared
immutable capability and their existing comparability. Factory paths still use
the same key/identity/cipher semantics, and password-callback encrypted signers
are unchanged. The optional libsecp256k1 helper delegates to its unchanged backend;
that optional configuration is not newly qualified. This is a local SDK wrapper
extraction, not a new primitive, signing algorithm, dependency or version.

A public fixture captured from original SDK output supplies exact ID/public-key/
signature bytes. The new test first failed on the missing helper, then preserved
those bytes, nil-tag normalization, independent BIP-340 verification and concurrent
use. Native race benchmark (100 operations per case) measured 1.032ms for direct
Event.Sign and 0.823ms for retained KeySigner: roughly 20% in this scoped sample,
not a general performance guarantee. Native identity and receipt/wrap/cache/
binding/corruption regressions passed in 1.766s/17.120s. The changed-source whole
gate result and fixture cleanup are recorded below.

The final full isolated gate passed at source tree
690800b4a339563bc7eda2a2bf5c61ae773bea85: format, zero lint issues, default
race suite (command 417.201s, application 465.010s, bundle 181.700s, Events
458.067s, identity 6.117s, Links 173.480s, address book 81.603s, transport
480.947s, HTTP/TLS 1.187s, Sites/server 17.847s, UI 1.865s, dashboard 3.765s,
scripts 3.826s, demo 1.440s, landing 1.618s), version injection, zero-CGO
Windows/Linux/macOS builds, optional tray and shipped-file scan. Other unchanged
packages reused passing Go results. This is current-source Linux evidence with
the earlier failures retained, not universal startup/timing/native qualification.
Original assertions/counts/deadlines, default package scheduling and four-CPU/
six-GiB resources remained intact. No crypto primitive, version, dependency,
protocol/store/payload/socket/traffic ceiling or default path list changed.

All iteration-81 fixtures were inspected stopped without OOM and removed; the
final fixture exited 0 and every owned tool/process handle joined. The internal
network was verified empty and removed. Logs, source/Git/module archives, test
binaries, durable CPU/memory profiles, tools and shared caches remain under
beacon-bundle81-* names. Only STATE and this ADR evidence changed after the
validated source; the checkpoint is committed locally on main.

Browser file controls and ephemeral-session jobs still require integration.
Saved-copy serving/labels, installer shelves, drill, remaining network commands,
native timing/OS acceptance and physical field proof remain. No whole-CLI or
milestone completion, SDK-version/dependency/default/ceiling change, PR, Actions, push,
tag, release, publication or remote configuration action is claimed.
