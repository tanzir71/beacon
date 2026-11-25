# ADR-044: LAN Dial Reservation Ownership

Status: accepted, 2026-11-26. Gate repair during U1/B1 acceptance.

## Problem

The fresh iteration 45 Linux baseline failed in the unchanged
TestTwoApplicationsDeliverEncryptedMessagesAndRecoverOffline. Its initial
introduction failed on all four current TCP/QUIC addresses with "cannot reserve
outbound connection: resource limit exceeded" (test 0.51s; package 6.884s).
This was a real baseline failure, so feature work was deferred under section 11.

A diagnostic run with resource-manager/swarm logging passed thirty applications
without reproducing that rejection. It is diagnostic evidence, not a repair or
an unchanged retry used to erase the failed baseline. The original log alone
does not identify which resource scope rejected the reservations.

The pinned library's activeDial can return when its caller is cancelled, cancel
its dial worker and retire the request without joining the backend transport.
The backend may still be releasing its connection reservation when a new worker
starts. Introduction ownership ends at the caller boundary; address ranking
only spaces candidates inside a worker, so neither covers this cleanup overlap.
A controlled regression using the real resource manager failed first: a new
QUIC attempt entered while the same peer's cancelled TCP attempt still owned
its reservation.

## Decision

Share per-peer backend dial ownership between the TCP and QUIC wrappers. Keep
ownership until the actual Dial/DialWithUpdates invocation returns. A waiting
replacement uses its original context, checks cancellation and consumes no
actual transport dial credit until it can enter. Remove ownership records when
the attempt exits. Other peers retain independent progress.

Keep the existing 32-total / 2-per-peer connection caps, 64-total stream cap,
request and address bounds, eight actual dials per second, TCP update forwarding,
LAN-only policy, DNS refusal, original contexts/deadlines and event retry/ACK
semantics. This adds no retry, socket, timer worker, cryptography, dependency,
public endpoint or new transport. Shutdown still cancels and joins its work.

## Evidence

- The controlled regression is red on the preceding implementation. It now
  verifies same-peer cleanup admission across TCP/QUIC, another peer's progress,
  the waiting caller's deadline, zero dial credits for that wait, release after
  retirement and removal of ownership records. It uses real resource scopes.
- Fresh isolated focused races passed twenty repetitions of six existing/new
  tests (120 results): actual two-app encrypted delivery/offline recovery,
  ordinary mDNS introduction/restart, stale discovery cancellation, authenticated
  incoming-connection use, controlled dial retirement and hard connection caps.
  These runs use normal package concurrency and no verbose library debug setting.
- Full affected native races passed: command 10.890s and links 65.611s. Full
  native lint reports zero issues. This is scoped evidence, not native whole-suite
  acceptance. No previous deadline, assertion or limit changed.
- The complete isolated Linux gate exited 0: lint zero issues; all races
  (command 11.985s, links 66.412s, unchanged packages use the normal Go cache),
  version injection, three zero-CGO builds, optional tray and shipped-file scan.
  Source tree: 7b46403565ad5fbf1f3dc5deb616b90091c9e8e9. Only evidence text changed
  afterward. STATE records terminal handles, fixture cleanup and native limits.

The native whole-suite timing blocker and the full CLI/service integration and
later milestones remain open. No PR, Actions, push, tag, release, publication,
remote configuration or installed OS setting is changed.
