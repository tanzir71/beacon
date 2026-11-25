# ADR-040: LAN Introduction Replacement

Status: accepted, 2026-11-26. Gate repair during U1/B1 acceptance.

## Problem

The iteration 40 final Linux race gate failed in the unchanged normal-mDNS
introduction/restart test. QUIC reported a remote resource-limit closure.
Focused traces reproduced per-peer connection-slot exhaustion and stale dials.
Clearing cached addresses alone does not retire a connection to an old listener,
and an outstanding dial can keep waiting after a valid reciprocal connection
arrives. These are independent of diagnostic translation.

## Decision

Own one introduction per peer within the existing bounded request scope.
Background discovery coalesces while an introduction is active. An explicit
fresh introduction cancels and joins stale background work; concurrent explicit
requests wait within their original contexts. Remove completed ownership records.
Retire connections whose endpoints have been superseded by explicit fresh
addresses before replacing the cached address set.

Observe authenticated connection arrivals while Connect is pending. Stop the
pending dial when that peer connects, then authenticate the Beacon stream using
the existing connection with dialing disabled. This still requires the expected
transport identity, frame validation and reciprocal ACK. An arriving transport
alone cannot report successful introduction or event delivery.

Keep the existing two-connection peer cap, total connection/stream/request caps,
LAN filtering, actual dial budget, protocol and deadlines. Send has no new retry;
durable event retry/deduplication remains its caller's responsibility. No new
dependency, cryptography, public endpoint or outbound path is introduced.

## Evidence

- A controlled same-identity replacement test failed first because the old
  listener answered a fresh introduction. It now requires the replacement to
  authenticate and receive the signed payload, while an unchanged endpoint keeps
  its healthy connection.
- A controlled stalled-dial test failed first while a real reciprocal TCP
  connection was already authenticated. It now completes reciprocal introduction.
- A stalled discovery handshake is cancelled and joined before a fresh explicit
  introduction completes. Its unacknowledged attempt cannot report success.
- Windows focused race tests passed. A fresh isolated Linux race run passed all
  five selected tests twenty times (100 results, 13.539s), including the unchanged
  normal-mDNS restart and hard-cap assertions; no resource-limit block was logged.
  Earlier partial repairs remained red and were not accepted as gate repair.
- A package-private trace hook records peer connection accounting in the existing
  restart test without changing its assertions or five-second bound.
- Full native lint reports 0 issues; the complete native links race package
  passed in 65.099s. A separate repair-only source tree passed the full isolated
  Linux gate: links 63.228s, command 10.044s, dashboard 1.687s; version injection,
  three zero-CGO builds, optional tray and shipped-file scan all passed. Source
  tree: `62a5d82b251f82d6c4ba6dab20ec11b35759bcc4`.

## Limits

The older native whole-suite timing blocker,
field discovery, remote reach and milestone/release acceptance remain open.
No Actions, PR, push, tag, release, publication or remote configuration change.
