# ADR-084: Live Source Lifetimes For Introduced Connections

Date: 2026-12-02. Status: scoped native and complete isolated gate proof.
Wider-network transport and lighthouse roles remain unfinished.

The handover requires signed introductions and enforced traffic policy beyond
the LAN. Before enabling that transport, an introduction must remain bound to
its current local source throughout the connection's lifetime. A persisted retry
receipt and a valid old signature alone cannot establish that authority.

The complete isolated baseline at local main 6bab2e6 passed on 2026-11-28 with
default scheduling, four CPUs/six GiB, original deadlines and the full gate.
The new real TCP and QUIC regression then reproduced connections surviving their
source book's closure. An initial receiver fixture rejected its test payload;
after giving the receiver an accepting receive callback, both transports
failed specifically on source retirement. That fixture error is not the red
source-lifetime evidence.

Each granted retry now carries its opaque owning book and shared address-claim
bits. Immediately before a signed-record or approved-seed backend dial, the book
rechecks the persisted attempt, current authentic source, expiry and exact
identity-bearing address. Copies cannot reuse a claimed address. This recheck
does not grant WAN access, consume a WAN destination budget or replace the
existing connection, address-scope, retry and dial-rate boundaries.

Signed records have per-record cancellation epochs, created only by source
admission and bounded by the existing 500-record book. A committed replacement
revokes its previous epoch, including replacement through offline merge. Exact
replays, older records and failed transactions do not revoke current authority.
Approved seeds retain their independently revocable list epochs; historical
seed-origin retry metadata cannot relabel a subject-signed receipt.

OpenFor binds the book to its owning Contacts Run before publication. Cancellation
therefore revokes sources before pending operations join. Standalone Open keeps
its existing explicit Close ownership. A short store operation's context does
not become the connection lifetime, and reopening cannot revive an old receipt.

The transport binds each resulting authenticated connection to its source lease.
Source retirement closes the actual connection and prevents new streams. Local
Close and CloseWithError unregister the watch, preserve the original error code
and result, and join concurrent backend retirement. Existing connection resource
ownership remains held until that cleanup completes. There is one bounded
cancellation callback per admitted connection, with no polling worker.

A further regression reproduced book-lock waits extending both the ten-second
attempt window and source expiry. Admission now accounts for monotonic time
spent waiting and verifying; the source deadline starts at operation entry.
The existing 10,000-tick routing test initially mixed its advanced scheduler clock
with real-time source checks (one backend call for six reserved attempts). All
source checks now share that fixture's clock. Production still uses time.Now,
and the original count, expiry, provenance, restart and backoff assertions remain.

The revised native race suites passed: Links 123.383s and address book 70.934s.
Real TCP and QUIC checks cover book closure, direct and offline record refresh,
seed withdrawal and owner cancellation, with a successful post-introduction
payload before revocation. Store tests cover independent operation/lifetime
contexts, copied claims, stale/unconsumed/reopened receipts, expiry, replay and
older-record preservation, and cancellation while the book lock is held.
Controlled connection cleanup covers concurrent revocation/Close and preserved
CloseWithError codes. Full native lint has zero issues after fixing two
context-argument ordering diagnostics without exclusions.

The frozen verification source dc4caf0e849090c9fdc16bca493ab28d9a19bd7b passed
the complete isolated gate: format, zero lint issues, default races (command
264.239s, application 272.693s, Events 265.344s, Links 112.836s, book 81.106s,
Internet 435.443s), injection, three zero-CGO targets, tray and shipped scan.
Unchanged packages reused passing Go cache. Original scheduling, counts,
deadlines and four-CPU/six-GiB limits stayed unchanged. The reaping fixture ran
07:00:48Z-07:12:55Z, exited 0 without OOM, was inspected/removed and its helper
joined. The empty sole internal network was removed. The verification snapshot
had no unstaged changes; only STATE and this ADR changed afterward. Artifacts
and shared cache remain.

No library, cryptography, protocol, default exposure, service count or resource
ceiling changes. Native whole-suite stability, guarded WAN budgets/byte
accounting, path classification, session consent, lighthouse services and their
CLI remain open; no milestone criterion is ticked here.
