# ADR-118: Local Safety Controls and Quiesced Panic Wipe

Date: 2026-12-03. Status: implemented with focused smoke checks. This does not
complete B8, Squares, native OS acceptance or field/release qualification.

Safety is a lazy dashboard area with private runtime identity backup, typed panic
wipe and plain-language provider/relay/hosted-phone disclosures. Backup uses
ADR-117's existing SDK recovery code. It requires the local operator capability,
fresh invocation CSRF and exact Origin; GET/HEAD never disclose the secret. Code
fields clear on Hide, language/navigation/visibility changes and before a wipe.
English and Banglish copy reuse Beacon's resources and themes. Safety assets and
catalogs load separately, retaining the original 100,000-byte initial Home limit.

Wipe requires the exact text `WIPE BEACON` through the same private mutation
boundary. One in-memory invocation moves from ready to stopping, wiping and a
verified completed/failed receipt. The accepted response is flushed before the
root receives cancellation. Once accepted, the existing HTTP listener refuses
ordinary requests; only private memory-only Safety status remains available.
It never reopens removed files, restarts a service or claims completion merely
because a connection disappeared. A successful terminal GET permits shutdown;
HEAD does not consume the receipt, and a bounded grace period handles absent
readers. There is no fifth service or additional listener.

The main owner joins the four services, Root bundle/saved-copy jobs and gateways,
HTTPS, discovery, peer transports/stores and its background workers before
deletion. Quiescence failure stops deletion and produces a failed receipt. The
per-state-directory kernel lock is acquired before main listeners, identity or
database creation and held through every shutdown defer and the terminal receipt.
First-run acquires the same lock only for explicit backup/restore/Start mutations;
initial GET/preferences remain free of identity, config and state writes. This
prevents a second cooperating Beacon process from keeping the same store live or
recreating a key while the first wipes. Windows uses nonblocking LockFileEx;
Linux/macOS use nonblocking flock through the already-pinned x/sys dependency.
Descriptor close/crash releases ownership. The inert `.beacon-owner.lock` file
remains; config/state outputs cannot replace its reserved path. Other platforms
fail closed until a lock implementation exists.

Deletion uses a registry of managed paths under the bound state directory, never
recursive removal of the whole configured folder. It includes the installation
key and its protected temporary files; contacts/messages databases and SQLite
sidecars; runtime/index/network/funnel JSON and backups; local TLS key/certificate
files and their temporary files; and the managed `.beacon-offline` subtree, which
contains encrypted archives, saved-site cache, shelves and staging. Directory
identity is rechecked before and after opening an os.Root. A separately checked
CA root prevents following a replaced intermediate directory. Nonregular files,
symlinked managed directories, changed identity and unexpected filesystem errors
fail rather than widening deletion. Temporary-file discovery is bounded to 4096
entries. Absence is verified after removal; partial failures are never completed.

Managed state must also stay disjoint from served site sources. Startup checks
run before identity creation, first-run validates the optional selected source,
and config reload and Sites publication validate the same canonical paths.
Registered sources cannot contain or live under state. Collection ancestors are
allowed only when the first containing child is excluded by the scanner. Path
resolution follows existing ancestors without creating them and respects Windows
case-insensitive containment. Existing bundle-specific protections remain.

Site files, config (including names, settings and PIN configuration), the inert
lock and unknown files remain. This is application-level deletion, with no claim
of secure erasure from SSDs, RAM, browser storage, backups, OS trust stores or
other peers. Hosted phone keys/messages live in the removed encrypted store, not
in a phone's independent browser. Provider copy qualifies encrypted peer links,
ordinary LAN HTTP, hosted-computer access, relay recipient/address metadata and
the protocol's lack of forward secrecy.

Focused smoke checks exercised exact confirmation, failed-quiescence nonmutation,
known-file/temporary-key/cache removal, unrelated-file preservation, state/source
refusal, lock refusal/release and first-run mutation refusal while owned. Actual
main smoke verified private metadata, recoverable runtime backup, second-instance
refusal, the terminal receipt, real main exit and no key/database recreation.
The actual browser smoke exercised lazy Safety, provider copy, secret hiding,
typed confirmation, the completed receipt and preserved source/config data at
390px with no outside requests. Catalog parity and the unchanged initial Home
budget passed. No full gate, race/fuzz/stress matrix, push, Actions, product tag,
release or publication ran. Cautious-mode presentation, Squares and the remaining
handover work stay open.
