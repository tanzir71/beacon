# ADR-072: Authenticate the Bounded Startup Catalog Once

Date: 2026-11-26. Status: implemented and verified for the bounded journal case.

## Problem

A maximum encrypted Internet journal (10,000 rows and 256 sources) failed the
existing five-second Events readiness helper. Each row was decrypted twice and
most rows performed a separate SQL probe for its canonical message association.
The test fixture contains one genuine committed message and synthetic journal
metadata IDs, with real identity encryption throughout. It does not establish
10,000 genuine messages or network deliveries.

## Decision

Startup retains a bounded set of message IDs authenticated in its own transaction.
At most the existing 10,000 message rows can enter that set. Catalog validation
authenticates each encrypted record once, including marker, source/index/ID,
canonical ID shape, timestamp, class and deferred/retry constraints. Association
checks use that transaction's authenticated set.

Consumed messages, retry work and control records still require an existing
canonical message. Only an unconsumed deferred ordinary message may lack it.
Source authentication, total row limits and the original startup transaction
remain. Every envelope/control signature must still finish through the original
four-worker/four-queue verifier before commit and readiness. Constructors perform
no I/O. No crypto, dependency, schema, service, deadline or resource limit changed.

## Evidence

The fresh complete isolated Linux baseline passed at af46f27. The new native
race regression first failed the unchanged five-second readiness check. With the
optimization, its log reports readiness in 1.9688544s and the test passes. It then
corrupts the final inserted journal row after deleting the envelope index and
requires ErrStore before a separate five-second context expires, no readiness,
and rollback of tentative index backfill.

A native scoped race run passed in 2.940s, including association cases, wrong-owner/
orphan-source rejection, source capacity rollback, source-specific receipt replay,
invalid startup signatures and verifier cancellation. The association cases reject
missing-message references for consumed originals, retry originals and deferred
receipts while preserving unconsumed-message recovery. Native Events lint reports
zero issues.

The complete isolated Linux gate passed at source tree
6575f9f42d6b7600f70e7c47fe6eb71a6c3389d9: format, zero lint issues, default
race suite (command 17.744s, Events 94.180s, i18n 3.297s, Links 83.284s,
transport 537.650s, server 10.770s, dashboard 2.048s), version injection,
Windows/Linux/macOS zero-CGO builds, optional tray and shipped-file scan.
Unchanged package cache use remains normal. Both whole gates ran sequentially
in the original four-CPU/six-GiB internal-network fixtures, with default package
scheduling, the original ten-minute package timeout and unchanged assertions.
Only STATE and this evidence changed after the validated source archive.

Both baseline/final containers were inspected stopped at exit 0 without OOM;
their sole internal network had no active endpoints. They were removed together
with that network. Native regressions/lint, the gate and cleanup all reached
terminal results. Logs and archives use the beacon-startup73 artifact prefix;
toolchains and shared caches are retained. No PR, Actions, push, tag, release,
publication or remote configuration change is included.

## Limits

This fixes and qualifies the bounded encrypted journal startup case with one
canonical anchor. Genuine maximum-message/envelope startup, hostile and maximum-
load fairness, remaining pre-upgrade pressure, native host/wire behavior, S7 human
approval and retention qualification remain open. The native whole-suite timing
blocker is unchanged. No milestone is completed or shipped feature ID enabled.
