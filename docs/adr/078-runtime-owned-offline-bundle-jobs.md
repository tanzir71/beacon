# ADR-078: Runtime-Owned Offline Bundle Jobs

Date: 2026-11-27. Status: implemented; isolated whole gate passed; native timing qualification open.

## Ownership and Admission

Passphrase work is synchronous inside the standard age implementation and may
not stop in the middle of its KDF. A local HTTP request retains its existing
five-second bound; it cannot own a complete encrypted transfer. The application
Runtime now owns export/import jobs under its own context, independently of an
admitting request and of each individual service invocation. Constructors store
options only. Starting an unused runtime creates no file or job worker.

Exactly one job or encrypted result read is admitted at a time. There is no
pending-job queue and only one current status. New work replaces the previous
job ID; unknown/replaced IDs cannot access old private results. Status reads do
not consume the work slot. Cancel requests set canceling and signal the job's
context, but retain admission until work actually returns and cleanup finishes.

Root completion cancels its context, joins the four-service supervisor, joins
all admitted job/read work and cleans owned export staging before publishing
the root's done barrier. Close joins that same barrier. A failed job is recorded
as a job failure; it does not fail a service or add a fifth service. Panics in
job work produce a generic localized diagnostic without retaining the panic
value. The existing supervisor still owns only Sites, Links, Events and UI.

## Owner Operations and Truthful Progress

Export selects messages and/or address-book claims explicitly. Events supplies
its complete private queue and passive terminal proofs; Links supplies its
private signed-record/contact selection. These bytes feed the existing signed
passphrase-encrypted archive implementation. Exporting a file never establishes
device delivery. The manifest identity, SDKs, KDF work and archive caps remain.

Import verifies/decrypts the full archive, including on a cache hit. It applies
nonempty terminal-proof metadata before message import, merges the address book,
imports nonempty event packets and applies proofs again. The first pass releases
completion capacity; the second handles the exact packet rearmed by a replay.
Empty owner selections do not call an unused service. A book-only operation can
run with Events unavailable.

Archive AlreadyImported describes cache publication only. Owner application is
not skipped because that flag is true. Events' durable checkpoint and Links'
atomic merge retain their own idempotency. Status records committed component
counts as each owner returns, including a prefix retained after another owner
fails. Overall completion is separate from an absent component's zero values.

Status contains no passphrase, input request, private name/book or message body.
It retains a diagnostic privately for translation when presented, so changing
language does not rewrite job history. Accepted Go strings are not promised
secure erasure. No secret is placed in a command line, URL or product log here.

## Private Workspaces and Result Reads

The caller supplies a dedicated absolute application-state directory with an
existing trusted parent and a bounded source-folder callback. Both ancestor
directions and resolved aliases are checked before creating/removing staging.
Missing descendants are resolved through their existing ancestors without
creating anything. The caller's configuration adapters must keep this managed
state tree disjoint from source configuration for the whole root lifetime.
Operator/configuration integration must enforce that contract before enabling
these jobs in the production command.

The bundle package reuses its existing Unix owner/mode checks and Windows
protected current-user DACL. Unsafe existing directories and symlink parents
are refused rather than changed. An unpredictable owner-only child holds each
job's temporary work. The previous completed export may coexist with current
work until the latter joins; at most two managed export workspaces exist in
one runtime. Each retains the original archive ceiling. Verified import cache
uses its existing separate private layout and survives normal root shutdown.

Result chunks contain at most 1 MiB, within the original archive ceiling. They
are independent byte copies, not file handles held by a caller. Reads share job
admission and join root cancellation; a replacement job cannot delete a result
under an admitted reader. The file must remain regular and retain the completed
export's size. Child reads use the already-opened private parent descriptor,
refusing a replaced pathname's symlink escape. Removal targets only the exact
owned child through that descriptor. A policy refusal preserves files and
closes the handle rather than deleting a newly configured source tree.

Job status itself is not durable across process replacement. Retrying the
original file still consumes the owners' durable progress/cache semantics.
Normal shutdown cleans only this root's owned transient staging; this iteration
does not claim crash cleanup, exported-file retention across process replacement,
or a sweep of foreign directories.

## Evidence and Scope

Fresh full isolated baseline passed at f1e0738. The first new test failed on
missing runtime APIs/options. Real service owners and genuine SDK/age files
then passed native owner-flow races in 55.019s (case 53.80s): signed saved contact
and queued message transfer, Events stopped after cache publication, truthful
committed contact progress, cached retry after Events restart, complete duplicate
nonmutation and return/proof files retiring all pending work. Source-local human
trust/names remain local; actual recipient content/USB arrival and sender device
confirmation are checked. File writing alone leaves the sender queued.

A controlled owner callback tests admission/cancellation/join without claiming
cryptographic acceptance. That native race check passed in 1.276s. Native source
and alias refusals preserve a real registered folder byte-for-byte. Panic
containment keeps all four services running and later book-only work succeeds.
Bounded chunks and replaced job IDs retain their private-result boundary.

Two meaningful negative tests failed before correction: a workspace pathname
alias redirected a completed read (0.706s), and root parent cancellation left
completed export staging (0.960s). Descriptor-relative reads and including job
cleanup in the root's done barrier correct these failures. Final native race
boundaries passed in 9.414s. Final native zero-CGO job checks passed in 8.133s
(owner flow 7.07s), catalog keys/arguments in 0.039s and current-demo verification
in 0.360s. Native lint was zero after documentation and a test file read changed
to os.Root. No global lint exclusion or test deadline was changed.

### First Whole Gate and SDK Preparation Repair

The first whole isolated gate at source
5fce6d99c4410ec07e1bb19e69a04fe119d7bf3d failed. Application reached its
unchanged ten-minute package timeout in the genuine maximum exchange (600.409s).
Events missed its original five-second maximum-snapshot restart (case 266.17s)
and later exhausted its package timeout during genuine full-store authentication
(600.309s). The transport fairness test also exhausted its existing three-minute
context after partial progress (package 510.969s). Bundle/Links/book passed in
288.070s/135.082s/104.234s. The failed container stopped at exit 1 without OOM
and was removed; logs and source survive. No failed result is acceptance.

The application timeout stack was in SDK receipt-completion preparation. The
pinned SDK's NIP-17 PrepareMessage constructs both self and recipient envelopes.
Controls discarded the former; ordinary Send unwrapped it only to obtain local
rumor metadata. Neither envelope was otherwise persisted/published to self: the
canonical local Message already has its own SDK self-encryption.

A small preparation helper now constructs the same NIP-17 rumor fields/tags/ID
with SDK types and GetID, then delegates all sealing, encryption, signing and
ephemeral gift wrapping to SDK NIP-59 GiftWrap for the actual recipient. Send
keeps its local metadata directly; receipts and completions queue that one
recipient packet. The existing genuine capacity fixture already uses this SDK
construction. No cryptographic primitive, signature-result cache, SDK version,
wire layout, nonce/tag rule, authentication check or deadline is changed.

The new test first failed on the missing helper. A counting wrapper delegates
to the real SDK and requires one sender seal-sign/encrypt callback, no local
self-decrypt, canonical independent rumor tags, a valid outer signature and full
recipient SDK authentication. Focused native receipt/offline/interoperation races
passed in 2.415s. The unchanged genuine maximum exchange passed native race in
174.132s (case 172.15s), with restart measured at 2.999s and all genuine-message,
full-queue, mixed-file, privacy, restart and final retirement assertions intact.
This is scoped functional evidence, not a comparison between different host
environments or concurrent full-gate acceptance. The unchanged maximum-snapshot
case and final helper test passed native race in 91.565s (90.37s/0.06s), including
the original five-second restart assertion. Revised native lint has zero issues.
These scoped checks do not repair the failed full gate by themselves.

Focused native four-source fairness failed in 193.767s (case 193.11s), with seven
messages delivered and one return pending near its deadline. Temporary fixture
publication tracing completed in 185.025s (case 183.91s; receiver exchange
182.566s). The observation-only trace was removed. This variance is not a fairness
repair or an unchanged retry accepted as qualification; its timing remains open.
No transport fanout, funding queue, retry, ceiling, assertion or deadline changed.

The revised whole isolated gate passed at source tree
b6afb156c9b7a4f9e5e3e689b05b418c8405c8bf: formatting, zero lint issues,
default race tests (command 22.911s, application 359.286s, Events 375.231s,
i18n 2.262s, Links 106.486s, transport 474.197s, Sites/server 14.663s,
dashboard 2.251s, scripts 2.154s, demo 1.264s, landing 1.315s), version
injection, Windows/Linux/macOS zero-CGO builds, tray and shipped-file scan.
Unchanged bundle/book/policy and other packages reused passing Go cache entries.
This is the actual default gate result, not fresh concurrent execution of every
cached package or native timing qualification. No fairness algorithm changed.

Baseline and revised fixtures were inspected stopped at exit 0 without OOM and
removed with their verified-empty internal network. All owned shell/gate handles
are terminal. Logs, source archives, modules, tools and shared caches remain;
artifacts use beacon-bundle79-*. Only STATE and this evidence changed afterward.
Original four-CPU/six-GiB resources, operation/queue/package-timeout bounds and
default concurrency remain. The native whole-suite timing blocker stays open.

The production command does not yet supply BundleOptions. HTTP/operator API,
fresh UI-invocation CSRF, command/GUI file selection and passphrase input,
configuration-write protection, authenticated chunk download and real two-node
CLI/browser proof are next. Saved-copy serving/labels, shelves, drill, physical
USB/mobile/macOS/field proof and the broader ladder remain. No milestone flag,
PR, Actions, push, product tag, release, publication or remote change is claimed.
