# ADR-073: Bounded Startup Envelope Index and Genuine Capacity Proof

Date: 2026-11-27. Status: implemented and verified for this genuine capacity case.

## Scope and Startup Ownership

The earlier 10,000-row journal fixture has one genuine canonical anchor. It
cannot qualify a maximum message/envelope store. The new fixture creates 10,000
distinct genuine SDK rumors, seals and ephemeral gift wraps, with real identity
encryption for messages, sources and journal entries. Four setup workers and a
four-result channel bound preparation. It bulk-seeds short incoming messages,
256 historical sources and 10,000 matching checkpoints; it does not claim 10,000
network deliveries or every maximum-body/count combination.

Startup loads the existing envelope ID-to-rumor index once in its transaction,
with the original 10,000-entry ceiling. It also reuses parsed recipient public
keys by exact string within that transaction, bounded by the message count.
Missing envelopes use one prepared insertion statement and the same shared cap.
A pre-existing envelope cannot bind a different rumor. The ordinary receive path
retains its synchronous verification and SQL admission.

Both paths use the same stored-envelope validator: packet size, parse, kind,
canonical outer ID, recipient and signature requirements are retained. No
signature result is cached. The original four-worker/four-queue verifier still
checks every message/control signature and joins before commit/readiness.
Canonical record authentication, encrypted journal/source authentication,
interrupted-attempt recovery and all resource ceilings remain.

## Correcting the New Test's Scope

An initial experiment incorrectly applied the existing small-store five-second
helper to this new 10,000-distinct-signature case. Both indexed and backfill cases
missed that proposed bound natively and in the four-CPU isolated Linux fixture.
The first native run failed in 192.377s including preparation; after index/key
reuse, a profiled run still failed in 180.624s. Linux also failed in 149.860s.
These unsuccessful experiments and the CPU profile are retained.

The handover does not prescribe five-second authentication of a maximum store.
The original five-second helpers and their existing assertions remain intact.
The new maximum-store functional test instead has a one-minute test-owner bound
per authentication attempt and the existing five-second stop/join bound. This
does not configure an application, packet, traffic, socket or protocol timeout.
It is explicitly not evidence of five-second full-capacity startup. Actual startup
latency remains a separate measured qualification item.

## Capacity and Failure Evidence

The test starts the genuine full store with an existing index, then deletes that
index and requires complete transactional backfill. In both cases a genuine
duplicate remains acceptable, an additional genuine message is refused, and
message/envelope/journal/source counts stay exactly 10,000/10,000/10,000/256.
The fixture enforces the original database page ceiling and checks the resulting
file fits 128 MiB without known message bodies or source URLs in plaintext.
Sampled SDK envelopes unwrap to their exact canonical messages.

Finally the last inserted message's signature is corrupted and the index cleared.
Run must return ErrStore before its owner context expires, grant no readiness,
and roll back every tentative envelope backfill. Separate native regressions
reject a matching preloaded index with a bad signature, an index rebound to a
different rumor and an authenticated message whose recipient no longer matches
the packet. Cancellation and journal association coverage remain.

Fresh complete isolated baseline passed at 88b8e4e. The native race functional run
passed in 243.553s (test 242.30s), with readiness measured at 39.3026757s indexed
and 50.6329245s for backfill. The final uninstrumented native zero-CGO run passed
in 64.180s (test 64.01s), measuring 18.2205203s and 18.6747731s respectively.
These are controlled short-body observations, not a universal latency guarantee.
Native binding/inventory/verifier regressions passed in 8.088s. Final Events lint
reported zero issues.

The final complete isolated Linux gate passed at source tree
a4d30345f5339412f81b87db7d0dcdc4d29f97fb: format, zero lint issues, default
race packages (command 31.991s, Events 470.921s, i18n 5.447s, Links 104.666s,
transport 552.433s, server 39.026s, dashboard 4.517s), version injection,
Windows/Linux/macOS zero-CGO builds, optional tray and shipped-file scan.
Only STATE and this evidence changed afterward. Whole gates ran sequentially,
with default package concurrency and the original four-CPU/six-GiB fixtures,
ten-minute package timeout and existing assertions.

The final metadata transfer used a TAR of the same complete Git directory;
tracked modes were restored as before. Linux tar ignored Windows/BSD file flags,
without changing source contents. No writable host source mount or external
network access was added. The baseline/final fixtures exited 0; the diagnostic scope
exited 1 for the documented five-second experiment. All three were inspected
without OOM and removed with their empty internal network. All owned handles
terminated; logs, archives, profiles, toolchains and shared caches are retained.
Current artifact names use beacon-capacity74-*.

## Remaining Acceptance

The native whole-suite timing blocker remains open. Full maximum-load/hostile
multi-source behavior, pre-upgrade pressure, native host/wire measurement,
S7 human approval/retention and the rest of B2/I6/I7 remain unqualified.
No milestone flag or shipped feature ID changes. SDKs, crypto, dependencies,
schema, service count, defaults and original resource/protocol limits remain.
Local main only; no PR, Actions, push, tag, release, publication or remote change.
