# ADR-114: Encrypted Resumable Saved-site Store

Date: 2026-12-03. Status: storage core implemented with focused smoke checks.
Application Keep/transfer ownership and offline gateways remain unfinished.

Pure-Go SQLite now owns resumable manifest/chunk state for saved sites. Begin
authenticates the expected host/site's canonical signed manifest before retaining
anything. Each inserted chunk must have the exact signed length and BLAKE3 hash.
Equal admission/insertion preserves verified work. Missing distinguishes absent
bytes from corrupt rows; corruption is refused, never silently repaired by a new
download. Restart retains both incomplete transfers and completed copies.

The installation's already-selected SDK signer self-encrypts manifest records,
copy choices, the completion fact and binary chunk bytes. Domain/type/digest
markers bind each encrypted row; a self-encrypted owner proof rejects a wrong
identity. No new crypto primitive, key derivation or dependency is added. Public
digests and bounded sizes remain SQLite indexes, matching the address-book model.
Private file bytes and site names do not appear in the database or WAL.

Finish rechecks every encrypted chunk and streams each complete file's BLAKE3
before atomically committing the encrypted completion fact. Incomplete transfers
cannot open as copies. Copy revalidates complete bytes; bounded range reads also
authenticate referenced chunks. Forget removes one manifest and only chunks not
referenced by any other complete or incomplete transfer in the same transaction.
No reader executes content, creates source-site files or opens network sockets.

The store uses the existing private-directory/symlink policy. SQLite work is
serialized and joined with its owning context and Close; network work holds no
store gate. Ownership, signed metadata, counts and capacities are checked at open.
SQL limits payload selection before a corrupted oversized field is loaded into
application memory. The logical store is bounded to 128 MiB including manifests,
256 transfers/copies and bounded chunk count. A verified 4 KiB page size and fixed
page count cap the database at 512 MiB; database/auxiliary paths must be bounded
regular files under the protected local root. No constructor silently opens it.

Native saved-site chunks and manifest parts are now 16 KiB. The earlier 128 KiB
chunk exceeded the entire existing 59,000-byte native socket minute allowance;
smaller indivisible verified units can fit without raising that allowance. Site,
file, manifest, HTTP and request/time limits remain unchanged. Full WAN funding/
retry/throughput qualification is still open, not established by changing chunk
size. These remain unreleased development formats.

One focused store smoke proves partial progress surviving close/reopen, refusal
to open an incomplete copy, complete binary-byte recovery after restart, encrypted
SQLite/WAL content, wrong-key refusal, shared-chunk preservation during Forget,
tamper rejection without repair and explicit final deletion (0.134s). Snapshot
capture/verification plus the original store smoke passed together (0.166s);
actual application/native publication still passes with 16 KiB chunks (0.859s).

This core is not yet the requested application flow. Next wire root-owned Keep
jobs, resumable manifest-part acquisition, actual native download/verification,
status/cancel/recovery controls and labelled offline gateway serving. Saved-copy
transfer/serving, shelves, GP-6/B7 and the rest of the handover remain open. Only
focused smoke checks ran; no full gate, broad matrix, push, Actions, tag, release
or publication occurred.
