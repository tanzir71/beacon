# ADR-106: Phone-Owned Encrypted Offline Transfer

Date: 2026-12-03. Status: phone/desktop encrypted bundle handover and exact return
proofs implemented with focused smoke evidence. Phone WSS/mailbox recovery,
peer sites, shelves and broader handover acceptance remain unfinished.

## One store, all held recipients

The existing operator-selected message export now snapshots queued phone
originals and both pending phone control classes alongside desktop work. It
uses the same Events invocation, offline-operation slot and SQL snapshot, with
the existing shared message/queued/control ceilings. Phone records and SDK
outer/control signatures authenticate before anything is returned. The existing
bounded signature verifier also verifies phone snapshot packets; no independent
worker, cache, database or per-phone capacity is added.

Offline import loads only keys already held by that Events invocation. Up to
four joined SDK preflight workers authenticate packets for the desktop or a
held phone. Foreign-recipient packets remain opaque, validated and skipped.
Authenticated terminal controls precede receipts, then originals, across all
held identities. The phone consumer reuses preflight results and commits its
data/control change and archive-progress checkpoint in one transaction. Archive
replay skips that committed prefix and cannot rearm consumed returns. A file
cannot select an acting identity, import a key or create a phone session.

An original arriving by USB is stored as that recipient's own conversation, with
the phone's actual author key preserved. The recipient creates the same SDK
receipt format, with Bundle arrival. Receipt consumption creates an exact
terminal packet; terminal consumption retains a passive SDK-signed proof using
the receiving phone's key. These passive proofs produce no new ACK work.
Exports include phone proofs alongside desktop proofs. Applying them checks
the exact terminal packet, owner, recipient signature, message ID and lane before
retiring work. Desktop and phone proof updates share one transaction under both
evidence locks, so a binding failure rolls all tentative updates back. Freed
capacity wakes existing recovery admission.

Delivered messages whose first signed arrival is Bundle now project the USB
path in both desktop and phone views. Stored family/evidence validation retains
its existing meaning; no live Beacon socket is invented by a file transfer.

## Private, signed host bindings

Version 4 of the signed archive adds `hosted-identities.json` under manifest
domain `beacon/offline-bundle/v4`. It is allowed only in encrypted archives and
is transient on import, including cache hits. Versions 1–3 retain their formats
and behavior. Both raw export and raw import refuse version-4 private metadata.
Original per-file/archive/file-count/total bounds remain unchanged.

The metadata owner exports public phone-signed host assertions for held phones
with message history, sorted by public key and bounded to 32 assertions and
65,664 bytes. It serializes no phone name, secret key, cookie or CSRF token.
The root adds this metadata only when the message selection actually contains
packets or passive proofs. Empty message selections do not become identity-only
exports. Known foreign phone routes are not copied into another host's claims.

Import requires the phone's SDK signature AND endorsement by the verified archive
signer named as its host. This supplies the secured-host endorsement otherwise
provided by the native protocol. Every assertion authenticates before a single
route changes. Future claims, ambiguous/noncanonical sets and a different
manifest signer are refused. Local held identities are not remapped. Equal
claims and older claims make no changes; conflicting equal-time claims remain
errors. Expired valid assertions are historical hints only, with no live reach
or dial/connection grant. Native peer admission still owns any actual I/O.

The existing root-owned bundle jobs call these owners through their invocation
boundaries. Message export includes held phones automatically; operator and
guest permissions are unchanged. Import applies authenticated metadata and
reports committed `phone_bindings` count, then the existing proof/book/message
stages. As with existing owner stages, a later failure can leave a truthful
committed prefix for retry. No decrypted host bindings or delivery proofs enter
the saved-copy cache. Public bindings cannot restore a phone's private key.

## Focused evidence

- `TestPhoneEncryptedBundleRoundTripSmoke` runs two actual four-service root
  runtimes without a peer transport. Real root-owned jobs exchange five
  passphrase-encrypted archives carrying phone-to-phone, desktop-to-phone and
  phone-to-desktop ciphertext. SDK receipts confirm the USB path, terminal and
  passive proofs retire every actor's pending work, and an Events restart keeps
  phone sessions, conversations and queued controls intact. Reimporting the
  cached first file duplicates no chat, changes no passive proof and rearms no
  return. Each archive exposes no phone profile/session secret and caches no
  private metadata. The actual import job learns the endorsed return binding.
  Latest run: 10.343s.
- `TestOfflineHostedEndorsementSmoke` refuses another archive signer's endorsement
  and a modified phone assertion, then imports one valid binding and reports no
  change on replay. Metadata creates no chat. Latest run: 0.132s.
- `TestHostedMetadataEncryptionAndCacheSmoke` refuses raw export/import and
  confirms transient metadata is returned on a verified cache hit without being
  persisted. The root smoke above exercises actual age encryption; this focused
  boundary test exercises the shared signed-archive verifier. Latest run: 0.060s.
- Existing native remote phone smoke remains passing (0.498s). Catalog key and
  argument parity passed (0.028s); generated demo assets were rebuilt unchanged.

No dependency or crypto implementation was added. Only focused smoke checks were
run; no full gate, broad race/fuzz/capacity/browser matrix, field test, push,
Actions, tag, release or publication occurred. This does not complete B3/B7 or
the full handover. Phone WSS/mailbox recovery, saved-copy serving, installer
shelves, browser upload/import and other remaining milestones stay open.
