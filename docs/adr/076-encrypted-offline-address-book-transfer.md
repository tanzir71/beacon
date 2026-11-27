# ADR-076: Encrypted Offline Address-Book Transfer

Date: 2026-11-27. Status: implemented and verified.

## Owner and Merge Semantics

B7 requires address-book merging on an isolated node, including idempotent
re-import. Links' ContactsService now exposes ExportOffline and MergeOffline,
using its existing invocation, bounded request admission, cancellation and join.
The address-book owner supplies the serialization and transactional merge;
bundle does not import Links, authenticate peer-record semantics or grant trust.
No fifth service, constructor I/O or network operation is introduced.

The closed version-1 book payload contains canonical signed peer records and
one saved-contact boolean per identity, ordered by public key. All retained
records are included, rather than a UI or network-exchange page. Learned records
remain learned; source saved choices can create unnamed, unverified contacts
after the operator's explicit import. Existing local saved choices, petnames,
human comparison times, newer records, seed approvals and dial preferences are
preserved. Private source names/comparisons, seed lists and local retry state
are not exported. This is not an identity/key backup.

Each record uses the existing SDK signature, key binding and closed peer-record
validator. Equal issue times retain its existing deterministic event-ID tie
break. A transfer cannot replace the receiving installation's self identity.
An entire incoming batch validates before any change; one SQL transaction
rolls back every record/contact change on capacity, authentication, cancellation
or storage failure. Counts describe committed changes only. Exact re-import
does not rewrite encrypted rows or wake routing. Committed changes wake the
existing Links routing owner, without asserting availability or dialing.

Offline transport can arrive after the signed route claims expire. Authentic
expired records remain identity/contact history, with current expiry visible
through existing contact DTOs. Future records beyond the existing skew fail.
Records/routing admission still withhold expired routes; ExchangePage callers
keep their existing current-validity check. Ordinary live Import/Accept retain
their expiry refusal. No remote contact choice establishes human verification.

The original 500-record, 16 KiB-per-record, private cipher-row and SQLite limits
remain. MaxOfflineBytes is 8,257,024 bytes, derived from those record ceilings
plus bounded JSON framing. The decoder bounds array allocation and individual
records before SDK verification, then checks canonical framing to reject
duplicate/unknown fields, null arrays, reordered/duplicate identities and
ambiguous encodings. There is no input-selected record-count allocation.

## Archive Format and Private Persistence

Content.AddressBook selects an explicit owner-produced opaque payload. Its
presence selects signed archive version 2 and domain beacon/offline-bundle/v2,
with the reserved nonempty address-book.json entry. Version 1 exports and raw
APIs retain their original format when no book is selected. Unknown versions,
crossed domains, version-1 book entries and version-2 manifests without the
required book entry fail closed. Old version-1 readers reject the new format.
The original archive, file, total, manifest and entry-count bounds still apply.

Contact transfers require ExportEncrypted/ImportEncrypted. Raw export refuses
the selected book before creating a file, and raw import refuses a version-2
archive before cache publication. The age layer authenticates the entire file
before the existing signed manifest and all payload hashes are verified.

Verified book bytes are returned in memory as Result.AddressBook. They are
never written to the saved-copy cache, including staging; the cache retains
only the signed manifest/hash and normal inert sites/ciphertext events. A
book-only transfer has a nonempty manifest-only cache directory. Duplicate
imports reauthenticate and return the book again; AlreadyImported describes
the archive cache and cannot authorize skipping a merge. Unexpected book files
in an existing cache are rejected. The owner persists merged claims and local
metadata using its existing SDK self-encryption, rather than leaving plaintext
signed address records in a secondary cache. No secure-memory-erasure claim.

## Evidence

The fresh full isolated baseline passed at 1319dd3. Corrected initial tests
failed on missing owner APIs and the bundle payload field. Native initial new
tests passed: address book 53.585s (all 500 distinct genuine SDK identities and
records: 48.63s), encrypted bundle 35.274s, actual Links owner 26.546s. The owner
test caches an archive while Links is unavailable, starts the owner, imports the
same cached file and commits the previously unapplied merge. Duplicate merge
changes no rows or routing wake; restart preserves unverified contact state.

Native full bundle/book/i18n race regressions passed in 140.250s, 84.167s and
16.128s. New and original version/path/signature/ACL/publication checks remain.
Version-2 adversarial and original signed-manifest tests passed in a 1.987s
bundle run; book rollback/authentication tests passed in 2.634s. After bounding
the streaming parser, native book boundary tests passed in 3.030s. A test-only
path-based WalkDir read was replaced with an os.Root read; final native lint
reports zero issues. The final native zero-CGO owner transfer passed in 2.298s.

Tests preserve local names/comparison times and newer records, distinguish
learned/saved/self identities, refuse invalid signatures, retain expired history
without live routes, reject malformed/future/over-capacity batches atomically,
and prove stable snapshots, private state, duplicate row nonmutation and restart.
Encryption/privacy tests refuse raw transfers, return data on cached re-import,
keep decrypted claims off disk and discard the transient result after later
archive corruption. The format extension uses the existing SDK; no dependency,
schema, cryptographic construction or original deadline/ceiling changes.

The final full isolated gate passed at source tree
32d7503d8a9da0d73ddaf5792471ef3a17a6f28c: format, zero lint issues, default
race suite (command 22.490s, app 3.991s, bundle 141.197s, Events 362.246s,
Links 116.336s, book 58.630s, transport 488.382s, server 13.359s, dashboard
2.345s), version injection, Windows/Linux/macOS zero-CGO builds, optional tray
and shipped-file scan. This includes the final bounded parser and full-500 case.
Whole gates ran sequentially. Original four-CPU/six-GiB resources, default
package concurrency and original package/operation deadlines remain. The checked
module capsule from iteration 75 was preloaded without external networking or
a host source mount. The native whole-suite blocker stays open.

Baseline and final containers were inspected stopped at exit 0 without OOM,
then removed with their empty internal network. All owned handles terminated.
Logs, archives, module/toolchain and shared build caches remain under the
beacon-bundle77-* artifact names. Only STATE/ADR evidence differs from the
validated source snapshot. No new physical USB or macOS runtime proof is claimed.

## Remaining Acceptance

This completes signed contact transfer/merge through the real owner and encrypted
archive. Application orchestration, message consumption with truthful bundle
arrival/device confirmation, durable application replay handling and the local
operator API/CLI keeping passphrases off argv remain required. Archive caching
alone is not application completion. Saved-copy serving, installer shelves,
drill, physical USB/macOS/field checks and the broader ladder remain open.
No milestone flag, PR, Actions, push, tag, release, publication or remote
configuration change is part of this iteration.
