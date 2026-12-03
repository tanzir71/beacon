# ADR-145: Hosted Phone Attachments

Status: phone upload/send/receive/save, identity isolation and session-bound file
work have focused native/browser smoke evidence. Offline attachment bytes and
remaining handover acceptance stay open.
Date: 2026-12-04
Scope: handover 6.6/6.10, B2/B3; continues ADR-144.

## Keep the phone principal through the whole file path

File operations resolve the actual credential and CSRF inside Events. A held
phone codec uses only its authenticated key, its own `phone_messages` rows and
its own encrypted chunk/manifest namespace. It borrows the existing invocation,
not the desktop identity, store or network permission. A desktop or another
phone cannot send/read the phone's staged file merely by knowing its digest.

Session file scopes are registered under the same short local boundary as
revocation. Logout, operator revocation, expiry and Events shutdown cancel the
appropriate scope. Background jobs remain independent of their admission HTTP
request while bound to that actual session. Upload and download leases also
retain the Events/session lifetime through bounded HTTP input/output. Native
read/write deadlines interrupt a revoked lease and shutdown joins its owner.

A smoke exposed callback-order dependence when logout cancelled a request before
the job parent's cancellation callback ran. Final classification now checks the
authoritative session scope directly, so that outcome is cancelled, not failed.
Existing text-only phone operations and optional embeddings remain available.

## Native requests prove the actual recipient

The endpoint resolves an outgoing author only as this desktop or an actual held
phone. Its exact sealed message still grants the file to one recipient. A bare
secured host can fetch only files addressed to that host's own identity.

A phone instead signs a small SDK application-specific event with domain
`beacon/file-access/v1`. Its canonical body binds the exact request path/method
and actual secured requesting host. The event public key must be the message's
recipient; age is bounded to 30 seconds with five seconds of future-clock
tolerance. The canonical event/header is bounded before SDK verification.
Replays by the same admitted host can only reread that exact immutable object
within this window. This proof grants no addresses, dial, public-role or Sites
authority. It is an application event format, not a new cryptographic primitive.

Existing signed hosted records provide non-dialing author-host hints. Every
network operation still uses the fastest existing admitted private native path
with its original source/policy/byte/stream limits. Local on-computer copies use
the identical message/recipient authorization path without opening a socket.
All non-file root dispatch drops the proof header before Sites or other handlers.
Sent-file grants are durable message grants; the author's browser need not remain
open for the already-selected recipient to fetch a sent file.

## Phone controls and resource ownership

The LAN-only phone namespace now has upload, file-only messages, separate receive
progress, stop, explicit Save file and confirmed local cleanup. Message delivery
does not assert file availability. Saved data is complete and BLAKE3-verified;
the authenticated filename is forced to a download with no-store/nosniff/sandbox
headers. Cleanup preserves chat/references and removes only this phone's files.
The disclosure now explicitly includes files among data the host keeps and can
read. Default transport identifiers are omitted as person names, allowing the
existing short public-identity fallback. The UI keeps the supplied Beacon tokens.

Only authenticated same-origin LAN file input/output receives a twenty-second
window; unauthenticated/ordinary API work retains five seconds. One bounded UI
file I/O slot and the existing 8 MiB/four-file/64-manifest/shared-32-MiB limits
remain. Waiting file operations fail busy promptly; cleanup refuses another
identity's running job and bounds its own cancellation wait. Status exposes no
other identity's job or filenames. Shared quota/occupancy facts contain no owner
identifiers. Both desktop and phone sends retain the file-operation gate through
verification and message commit, so cleanup cannot remove a file between those
steps. There is no new listener, worker service, dependency or SDK fork.

## Focused evidence

- `TestPhoneAttachmentIdentitySmoke` passed after the cancellation fix (0.297s):
  on-computer copy, phone staging isolation from desktop/other phones, real SDK
  hosted message/claim, object/host-bound file proof, exact binary data, wrong
  recipient/CSRF/job-owner refusal, bare/wrong-host refusal, cleanup, logout's
  pending-job cancellation, download-lease cancellation and revoked-cookie denial.
- Expanded `TestAttachmentNativeRuntimeSmoke` passed (0.751s): real root-owned
  Events/Links runtimes retained desktop transfer and completed native phone-to-
  computer and phone-to-phone files. A bare native host request was refused;
  the correct phone's proof crossed the actual authenticated HTTP stream.
- The real-main phone browser smoke passed with rebuilt executables: file-only
  phone upload, native routing to another computer, exact CLI bytes, a different
  reply file received/saved by the phone with exact bytes/Unicode name, valid
  other-phone denial, confirmed cleanup preserving chat and logout-cookie denial.
  It also proves a phone cookie cannot pass the site PIN gate, and phone plus
  valid site PIN still cannot read desktop file facts. Its initial 401 response
  came from that outer PIN layer; the test was strengthened to check both layers.
- The Night/English 320 px frame was inspected; no horizontal overflow occurred.
  Matching catalog keys/arguments passed (0.030s); generated demo copy is current.
  Existing focused desktop attachment/text-phone checks also passed. No broad
  gate, race/stress/fuzz run or platform/browser/theme/language matrix ran.

Encrypted offline bundles still need attachment bytes/key delivery. WSS/mailbox
message references do not provide native file bytes. Host-operator quota cleanup
for files left by expired guest sessions needs follow-up; current cleanup is
identity/session scoped. Field/NAT/S7/default/platform/release and all other full
handover requirements remain open. No Actions, push, tag, release signing,
release, publication or remote configuration change occurred. Work stays local
on main and the full goal remains active.
