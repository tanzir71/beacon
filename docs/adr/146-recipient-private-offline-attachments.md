# ADR-146: Recipient-Private Offline Attachments

Status: encrypted offline file bytes have focused owner/archive/application smoke
evidence. Host-operator recovery of expired guests' quota and full handover
acceptance remain open.
Date: 2026-12-04
Scope: handover 6.6/6.10, B2/B3/B7; continues ADR-145.

## One snapshot, actual message owners

Events now snapshots available file bytes in the same invocation-bound SQL
transaction as the exact selected queued desktop and held-phone originals. The
file gate excludes concurrent cleanup. Row cursors close before file queries;
the existing joined signature verifier finishes before export returns anything.
No acknowledgement, retry schedule, pending queue or message state is changed.

Only a source owner's complete, BLAKE3-verified file can supply bytes. Cleared or
incomplete local files leave their sealed message references in the archive and
increment an explicit missing-file count. The UI explains that those bytes must
be obtained from the sender later. Corrupt storage fails the snapshot rather than
being presented as an ordinary missing file.

## A courier passphrase does not reveal file contents or authors

The outer age passphrase still protects the signed archive. File contents need
an independent recipient boundary: a passphrase-aware courier or another archive
recipient must not be able to read an unrelated file or learn its sealed author.

Each selected distinct canonical attachment manifest gets a fresh random 32-byte
key and random transfer ID. The pinned SDK's NIP-44 encrypts its manifest and each
bounded chunk with domain/type/transfer/hash binding. The same ciphertext copy
can serve several selected messages/recipients. No filename or plaintext content
digest appears outside those encrypted objects and existing sealed rumors.

For each granting message, the actual desktop or held-phone signer uses the
existing SDK NIP-17/NIP-59 recipient wrapping path for a domain-specific key
grant. Its sealed content binds transfer ID, original message ID, attachment ID
and content key. Only the outer ephemeral signer and recipient are exposed, as
with existing queued packets. An initial direct key-box draft exposed the author
in archive metadata; review replaced it with these SDK gift wraps before commit.
No cipher primitive, SDK patch, dependency, listener or dial permission is added.

The owner opens key wraps only for its own root or actual held-phone identities.
The authenticated rumor author and recipient must match an extant original
message, and that message must grant the exact attachment. Filenames and all
canonical manifest/chunk/whole-file BLAKE3 checks retain their original authority.
Unrelated recipients' data stays opaque. Missing/deleted messages grant no bytes.
Key wraps are private archive metadata, never queued as chat or delivery evidence.

## Bounded archives and resumable owner application

Signed archive version 5 admits content-addressed `attachments/<SHA256>.json`
entries only inside encrypted import/export. Versions 1–4 remain supported.
Opaque ciphertext may live in the verified saved-copy cache, allowing retries and
forwarding without caching a plaintext file or content key. Address books, private
control proofs and phone bindings still stay out of that cache.

The existing 8 MiB/file, four files/message, shared 64-manifest/32 MiB decoded
store quotas remain. Additional input bounds are 64 opaque files, 24 MiB per
encoded file, 80 MiB encoded file data and at most queued-message-count times
four key wraps. Existing 32 MiB entry, 128 MiB content, 160 MiB archive and 4096
entry ceilings still apply. Over-limit work fails rather than silently dropping
files. Overlapping files can hit the encoded archive limit before store quota.

Application jobs import original messages before applying file grants. Each
verified chunk commits independently under the same Events/file ownership gates
as live receives. Failure/cancellation preserves the verified prefix; rerunning
the archive is content-addressed and idempotent. A cached archive always reapplies
file work independently of completed message checkpoints, so it can restore a
recipient's deliberately cleared local file. The whole job becomes ready only
after file application succeeds. A chat receipt continues to prove the message,
not attachment availability. No network access occurs during offline application.

## Focused evidence

- `TestPhoneEncryptedBundleRoundTripSmoke` passed after the final wrapping change
  (12.806s): actual application jobs, root/phone-author file deduplication, exact
  recipient phone bytes/name, courier denial, concealed author metadata, return
  receipts, owner restart and cached replay restoring a cleared file without
  duplicating messages or proofs.
- `TestOfflineAttachmentPrivacyAndResumeSmoke` passed (0.516s): two recipients'
  distinct files, corrupt addressed chunk rejection, retained verified prefix,
  successful retry, per-recipient storage, idempotency, transfer-ID relabelling
  refusal and explicit missing-source counts without losing queued messages.
- `TestAttachmentEncryptionAndCacheSmoke` passed (0.087s): raw export/import
  refusal and repeated opaque-cache retrieval. Existing attachment owner
  smoke and hosted metadata smoke also passed in the initial focused run.
- Catalog key/argument parity passed (0.049s). Dashboard source passed Node syntax
  checking; checked-in dashboard/demo assets were regenerated.
- The final dashboard module/catalog serving smoke passed (0.045s), CLI bundle
  nonce smoke passed (0.098s), and catalog parity passed again (0.046s). These
  checks compiled the actual command wiring without a broad application suite.

No broad gate, race/stress/fuzz run, browser/platform matrix, field test, Actions,
push, product tag/signing, release, publication or remote configuration change.
All full handover milestones remain subject to their outstanding requirements.
