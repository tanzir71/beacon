# ADR-143: Encrypted Resumable Message Attachment Foundation

Status: backend foundation with focused service/native smoke evidence. Attachment
UI/CLI, held-phone transfer, offline file bytes and full B2 acceptance remain open.
Date: 2026-12-03
Scope: handover section 6.6; implementation audit after ADR-142.

The audit found that resumable BLAKE3 saved-site storage did not implement message
attachments. Events now owns a separate bounded attachment model and encrypted
chunk tables in its existing database. Sites grants and saved-site manifests do
not authorize message files.

## Bind the file to the real private message

An optional attachment reference contains a bounded UTF-8 filename, exact byte
length, whole-file BLAKE3 and the BLAKE3 of its canonical chunk manifest. Each
reference is a canonical `beacon-attachment` rumor tag inside the existing SDK
NIP-17/NIP-59 encrypted and sealed message. No new cryptographic primitive or
dependency is introduced. Malformed/duplicate references and attachment tags on
receipt controls are rejected. An attachment-only message may have an empty
body; existing text messages retain their original body rules and wire layout.

Desktop and held-phone receive paths preserve and compare the authenticated
references. This preserves metadata only: hosted phone file operations still
need their own authenticated owner path and are not implemented by this step.

`StageAttachment` accepts caller-owned bounded bytes and opens no filesystem path
or network listener. Staging is private. `SendAttachments` verifies the complete
local file before binding its references into an explicit outgoing message.
Ordinary chat receipt evidence covers the rumor and never asserts file bytes
arrived or are available.

## Bounded encrypted state and native transfer

The initial limits are four attachments per message, 8 MiB per file, 16 KiB
chunks, 64 stored manifests and a shared 32 MiB decoded chunk pool across all
local identities. A manifest is at most 40 KiB, within the existing SDK payload
limit for self-encrypted state and the native bounded control-response budget.
Manifest and chunk payloads use the existing SDK self-encryption, with distinct
domain/kind/digest bindings. Only owner/digest/size indexes are plaintext. These
limits leave room for messages in the existing bounded Events SQLite store.
Staging is atomic; each downloaded verified chunk commits independently.

Explicit fetching uses the existing measured fastest admitted native HTTP path
and fallback, carried over libp2p streams. There is no new dial, DNS lookup,
listener, worker, transport grant or site streaming exception. Existing source,
session, cautious-delivery, stream, byte and lifetime checks continue to apply.
The endpoint is separate from Sites and checks the real secured peer against the
exact recipient of the stored outgoing message before returning its manifest or
one of that manifest's chunks. Hash knowledge and contact/site membership alone
do not grant a file. Desktop transport identity cannot stand in for a phone.

One manual local file operation is admitted at a time. No SQL transaction is held
over a network request. Interrupted transfers retain verified chunks across
restart. Downloaded manifests, chunk sizes/digests and final whole-file BLAKE3
must all match the authenticated reference. Reads return only complete verified
bytes and never partially usable data. Existing Events shutdown and panic wipe
also own these tables; no extra plaintext temporary directory is created.

## Focused evidence and remaining work

- `TestAttachmentSmoke` passed in the selected Events run (0.192s): actual SDK
  gift wrap/receive, attachment-only content, exact reference preservation,
  different-recipient refusal, interruption, incomplete-file refusal, restart,
  corrupt-chunk rejection, resume without fetching the verified prefix again,
  exact binary content and absence of file/name plaintext in closed databases.
- `TestAttachmentNativeRuntimeSmoke` passed in the selected command package run
  (0.319s): two actual root-owned Events/Links/contact runtimes, an explicit native
  LAN connection, normal message delivery and authenticated chunk transfer through
  the actual root dispatcher and fastest-path callback. No transport callback was
  replaced. This is local runtime integration, not a physical WAN/field claim.
- Matching English/Banglish catalog keys/arguments passed (0.027s).
  `git diff --check` passed. No broad gate, stress, race or browser matrix ran.

This is not a finished attachment feature. Operator and phone upload/download
controls, progress/cancellation, staged-file cleanup/quota recovery, hosted-phone
file authorization and encrypted offline attachment bytes remain to implement.
The backend currently exposes these operations to application code, not through
a new public operator API. Existing WSS/mailbox/offline message paths preserve
sealed references but do not carry file bytes or prove those bytes available.
No milestone is promoted. No Actions, push, tag, signing, release, publication or
remote configuration change occurred; the full goal and holds remain active.
