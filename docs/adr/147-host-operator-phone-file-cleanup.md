# ADR-147: Host-Operator Phone File Cleanup

Status: host-operator UI/API/CLI cleanup has focused owner and actual-command
browser evidence. Full handover acceptance remains open.
Date: 2026-12-04
Scope: handover 6.6/6.10/6.11, B2/B3; continues ADR-146.

## Quota must remain recoverable after a phone session ends

Phone file cleanup previously required that phone's current credential and CSRF.
Logout, operator revocation or the thirty-day expiry correctly removed session
authority, while stored files continued to occupy the shared bounded Events
pool. The host operator could clear only the desktop's own namespace.

Events now provides an explicit root-owner `ClearHostedAttachments` capability
for one selected actual held phone public key. A phone codec cannot invoke this
operator capability, a root key cannot be substituted as a phone, and unknown
identities are refused. No phone cookie is required. The held key, session rows,
messages and authenticated attachment references are preserved; only that
owner's encrypted manifests and chunks are deleted in one transaction.

Root attachment status includes bounded per-phone manifest/content-byte counts
and unexpired session counts. It exposes no filenames, keys, message references
or other owner's job. Phone status omits the entire hosted-owner projection and
keeps only its original own-file and anonymous shared-pool facts. There is no
new worker, network path, listener, dependency or database migration.

## Reuse the existing owner and job boundary

Own-file and operator-selected phone cleanup share one namespace helper. It
blocks new file-job admission, cancels only the selected owner's running receive
and waits at most two seconds for the file gate. Another owner's running job
causes a busy refusal; it is never cancelled to make room. Existing stage/send,
fetch and offline snapshot/import file gates preserve their original ordering.
Errors/cancellation still preserve chat and references, and normal session access
survives successful file cleanup. Removing bytes can prevent intended recipients
from fetching earlier sent files; the operator sees that consequence explicitly.

## One explicit target in the operator UI and CLI

The existing lazy People phone cards now show local storage use and current
session count. The confirmation checkbox names the selected phone, and the
secondary action stays disabled until it is checked. A phone with no current
session remains selectable. Empty storage has its own honest explanation;
unavailable file facts do not disable ordinary People/message operations.
English and Banglish copy use the existing components, fonts and theme tokens.
The added status read occurs only while the operator visits People with phones.

`POST /_beacon/api/attachments/clear-hosted` uses the existing loopback operator,
same-origin and fresh CSRF boundaries, strict fields and explicit confirmation.
A phone cookie, including one accompanied by a valid site PIN session, confers
no operator cleanup authority. CLI status includes the same scoped facts, and
`beacon messages files clear --phone KEY --confirm remove-files` selects that
phone through the identical running-app API. Omitting `--phone` preserves the
existing desktop-own-file action. Ordinary commands refuse the new option.

## Focused evidence

- `TestHostedAttachmentCleanupSmoke` passed on the final code (0.425s): actual
  held identities and SDK-sealed messages, valid expired session metadata,
  expired/revoked quota recovery, private phone projection, root/unknown/phone
  codec refusal, exact other-owner preservation, surviving key/chat references,
  resumable missing-byte evidence, refusal to cancel another owner's real
  receive and cancellation of the selected phone's receive without revocation.
- Final catalog key/argument parity passed (0.035s). Dashboard and smoke source
  syntax checked; checked-in lazy modules and the labelled demo were regenerated.
- The actual-command browser/CLI smoke passed on final rebuilt binaries: two
  real applications, file-only phone send/native receive/reply/save, another
  valid guest's denial, PIN plus phone-cookie operator refusal, false-confirmation
  refusal, logged-out phone cleanup through People, exact desktop/other-phone
  storage preservation and CLI cleanup of one live phone without ending its
  session. The final 320px Night/English phone-card image was inspected with no
  horizontal overflow. Root application fixture shutdown joined successfully.

An initial browser run stopped on an unnecessary site-PIN login for the loopback
operator dashboard (405 rather than the expected LAN-login 303). The smoke was
corrected to use the actual loopback operator entry point; product authentication
was unchanged. An inspected post-cleanup frame also led to explicit empty-file
copy, followed by rebuilding and rerunning the affected focused checks.

No broad gate, race/fuzz/stress run, browser/platform matrix, field test, Actions,
push, product tags/signing, releases, publication or remote configuration change.
Read-only first-run import and remaining full handover requirements stay open.
