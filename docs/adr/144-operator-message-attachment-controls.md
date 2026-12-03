# ADR-144: Operator Message Attachment Controls

Status: desktop operator UI/API/CLI and Events-owned transfer jobs have focused
smoke evidence. Held-phone file operations and offline file bytes remain open.
Date: 2026-12-04
Scope: handover 6.6/B2; continues ADR-143. No milestone acceptance is promoted.

ADR-143 provided attachment references, encrypted chunk storage and authenticated
native transfer. This step connects those owners to actual operator actions.

## Explicit operator actions and honest file state

Chat now accepts up to four selected files, with or without text. Uploads use
bounded raw bytes on the loopback operator API; source paths never leave the
browser or CLI. The existing SDK-sealed message carries the authenticated file
references. Selected files remain with their conversation draft on failure, and
an upload can be stopped before submitting the message. Already staged files
remain private until an explicit send grants a recipient access.

Each message displays its filenames, sizes and a Get file action. File fetching
and saving are separate from chat delivery evidence. Failed or stopped transfers
keep verified chunks for another attempt. File controls show progress and offer
explicit cancellation. Browser saving returns only the complete locally verified
file, with the authenticated filename, forced download disposition, no-store,
nosniff and a restrictive sandbox policy. Filenames are plain text in the UI.

File status GET/HEAD and every mutation require the root's loopback operator
capability. Mutations additionally retain the current UI nonce and same-origin
check. Phone cookies grant no desktop authority. Uploads and local file responses
share one bounded UI I/O slot, an 8 MiB body limit and native HTTP read/write
deadlines. Small control mutations use the existing strict field decoder.

Confirmed storage cleanup cancels the owner's transfer and removes only that
identity's stored manifests/chunks. It preserves messages/references and warns
that sent files may cease to be available. It also clears stale ready-job state.
This recovers the bounded content quota, including orphaned staging after a
stopped upload or failed send. A protected clearing interval refuses new transfer
job admission. SQLite can reuse its freed pages; this is content quota recovery,
not a claim to securely erase bytes or shrink the database file.

## Events owns transfer lifetime

One background file job belongs to the current Events invocation. Admission
checks the real stored message and exact attachment. The initiating request ends
without cancelling admitted work. Explicit stop, Events shutdown, source/policy
withdrawal or a fifteen-minute job deadline end the appropriate work. Shutdown
joins the admitted worker; no independent daemon or listener is created.

Progress counts verified committed content bytes, including cached chunks found
while resuming. Completion still verifies the whole file. A job cannot turn a
chat receipt into file availability. Fetching an author's own outgoing file uses
the existing complete local copy and does not dial itself. Native transfers keep
ADR-143's fastest current admitted path selection, fallback and source budgets.

## CLI

`beacon messages files` provides status, send, receive, read, stop and confirmed
clear operations. Send reads up to four explicitly selected regular files with
stable handle/size/time checks and never changes their sources. Local paths are
not sent to the application. Receive admits a resumable job and returns its ID;
status reports its actual state. Read returns JSON with the authenticated name,
size, whole-file BLAKE3 and base64 data, so output stays text on every platform.
The client verifies the received bytes against the server's verified digest.
All calls retain the existing scoped loopback operator transport, nonce/origin,
no-proxy and no-redirect controls. This CLI opens no output path or site folder.

## Focused evidence

- `TestAttachmentJobLifetimeSmoke` passed (0.175s): ending the admission request
  did not stop work; a controlled pending chunk exposed real committed progress;
  explicit cancellation retained verified bytes; another job resumed to exact
  completion; cleanup reclaimed quota and removed ready state while keeping chat.
- `TestAttachmentCLISmoke` passed (0.490s): the actual area dispatcher against two
  command-owned applications uploaded an unchanged Unicode/space-named binary
  source, sent a file-only message, received it natively, returned exact base64
  bytes and required confirmation before reclaiming storage.
- `attachments.smoke.browser.cjs` passed with rebuilt command/test executables:
  two actual command-owned applications and their production callbacks, browser
  file-only upload/send, unauthenticated status refusal, native receive job,
  exact binary bytes/Unicode filename through both browser download and external
  CLI read, 320 px layout and confirmed cleanup preserving the chat and sender
  copy. The rendered Night/English 320 px screenshot was inspected.
- That browser flow first exposed an absent-job comparison bug. The UI now
  requires both the pending request and returned job before comparing their IDs;
  the same flow then passed. Assertions and product source guards were retained.
- Existing attachment primitive/runtime focused smokes passed (0.286s/0.424s).
  Updated catalog parity passed (0.030s). Assets and static demo were regenerated.
  No full gate, race/stress/fuzz run or OS/theme/language/browser matrix ran.

## Remaining scope

Held phones preserve sealed references but do not yet stage/fetch/save files or
prove their own file authority through a host. Encrypted offline bundles,
mailboxes and WSS carry message references without attachment bytes. Those file
paths and remaining full handover requirements stay open. This local evidence
does not establish physical WAN/NAT/field or native platform release acceptance.
No Actions, push, tag, signing, release, publication or remote configuration
change occurred. Work remains local on main under the existing holds.
