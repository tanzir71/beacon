# ADR-069: Bounded Encrypted Recovery Catalog Pages

Date: 2026-11-26. Status: paged recovery catalog implemented; controlled maximum
catalog and local operation fairness verified. Wider network fairness remains open.

## Problem

Recovery read every encrypted catalog row in one SQL transaction under a single
two-second operation context. The allowed 10,000-row journal therefore failed
before reconciliation could start. The native regression returned a deadline
error after 6,462 rows. The fixture used actual self encryption and all 256 allowed
source records, without a slow database shim or changed deadline.

The store owns one SQL connection. A long catalog transaction also prevents
other approved sources and ordinary message work from using that connection.
Increasing the operation timeout or connection count would hide that contention.

## Decision

The internal recovery reader first authenticates the bounded source directory,
checks the global 10,000-row ceiling, and captures the exact source identifier,
current maximum ID and count. It then reads at most 128 rows per operation. Every
directory/page operation receives the existing two-second context inside the
caller's owned query lifetime. Cancellation and store shutdown still end the
reader. No send, response, frame-body or existing test deadline is increased.

Each page authenticates ciphertext, source/ID binding and metadata before advancing
the cursor. The initial page includes malformed empty IDs so they cannot hide
below an artificial exclusive lower bound. A failure discards the entire accumulated
result; no successful prefix can seed a reconciled set. Ordering and the cumulative
row ceiling are checked before advancing. The public committed-only inventory
API keeps its existing behavior.

A cursor holds only bounded local facts. It retains no SQL transaction, rows,
connection, request slot, worker or network resource between calls. Each page
reacquires the exact original Events invocation. Even a finished cursor rejects
a replacement Run with the same identity, database and persisted source ID.

The upper-ID fence prevents continual insertion from extending an enumeration.
This is an authenticated bounded enumeration, not a transaction-wide point-in-time
snapshot: later pages observe committed changes; new IDs below the fence may be
included, while IDs above it wait for a later enumeration. Legitimate checkpoint
IDs/timestamps are immutable. Missing newly known facts may be fetched again through
idempotent reconciliation; they grant no unverified membership. The existing live
deferral epoch still prevents declaring reconciliation complete across newly
deferred work. No transaction is held over protocol or byte-admission waiting.

## Evidence and Limits

After the regression failed, native race tests passed in 14.339s. A maximum catalog
loaded all 10,000 encrypted rows and authenticated all 256 source records in 2.358s
across short operations. Three additional distinct-source readers ran alongside
the populated source; a real Send committed inside its unchanged two-second
operation context. These three other sources were empty, respecting the global
10,000-row ceiling rather than inventing four full catalogs.

The fixture seeds synthetic outer IDs bound to a real committed message anchor.
It establishes encrypted journal capacity and local contention behavior, not
10,000 genuine network deliveries. Every returned ID, timestamp and deferred flag
is checked. Separate tests cover corruption on the first and second pages,
discarding prefixes, global over-capacity rows at another source, cancellation
without cursor advancement, no retained SQL/request lease, fenced growth and an
actual stop/restart rejecting the old cursor. Scoped native lint reports zero
issues.

Fresh complete isolated baseline passed at c2ac8ec. The final complete isolated
gate passed at source tree 97a2f2952dcf5753bc5dead980140e8e46645c16: format,
zero lint issues, default race packages (command 27.841s, Events 149.421s,
i18n 2.734s, Links 96.118s, transport 360.680s, server 31.133s, dashboard
4.493s, scripts 3.930s; unchanged packages cached), version injection,
Windows/Linux/macOS zero-CGO builds, tray and shipped scan. Only STATE and this
evidence document changed afterward. Whole gates stayed sequential with default
package scheduling and original four-CPU/six-GiB fixtures, limits, assertions and
deadlines. Both exact baseline/final containers exited 0 without OOM and were
inspected/removed with their sole internal network. Recorded native/gate/cleanup
runs reached terminal results; retained artifacts use beacon-catalog70-*.

Sustained four-source/competing-peer wire fairness, maximum-store startup costs,
pre-upgrade pressure, native host/wire qualification, S7 retention/default approval,
the native whole-suite timing blocker and full B2/I6/I7 remain open. No schema,
dependency, SDK, cryptographic construction, endpoint default, service count or
resource ceiling changes. This work contains no PR, Actions, push, tag, release,
publication or remote configuration change.
