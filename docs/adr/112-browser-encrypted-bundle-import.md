# ADR-112: Browser Encrypted Bundle Import

Date: 2026-12-03. Status: implemented with focused owner and actual-main browser
smoke checks. Saved-copy/shelf serving and full B7 remain unfinished.

Network's lazy Offline files module now accepts a browser-selected encrypted
Beacon file and its exact passphrase. It starts an import under the existing root
job owner, then sends sequential bounded bytes. The browser supplies no filesystem
path or temporary filename. Passphrases and selections are not persisted in
browser storage; the form clears them after admission/completion. English and
Banglish copy remains outside initial Home assets.

Start and chunk APIs use the same operator, current UI CSRF, Origin and strict
JSON boundaries as existing mutations. A chunk is at most 24 KiB decoded, leaving
base64 and metadata below the unchanged 40 KiB mutation limit. Archive bounds
remain 160 MiB, read chunks 1 MiB and age work factors unchanged. Invalid sizes,
offsets, IDs, duplicate/unknown JSON fields and parallel writers cannot expand
those bounds. Acknowledgments identify the job and exact next written offset.

The root's existing single job owns a private workspace and exclusive rooted
`incoming.age` file. One joined worker serializes writes; incoming slices are
copied before transfer of ownership. No request owns the worker lifetime. Status
recovers total/written bytes and cancellation after a UI refresh. An interrupted
upload can be canceled and restarted; it does not pretend to resume a missing
browser selection. Five minutes without valid progress retires abandoned work.
Cancellation, failure and root shutdown join I/O before workspace cleanup.

All bytes must arrive before the existing authenticated age and signed ZIP
importer runs. This is the same Events/Contacts/phone/proof application path as
CLI import, with committed-prefix error counts and idempotent replay. Uploading
or importing does not mark the sender delivered without an actual returned
recipient receipt. No private identity/contact metadata enters saved-copy cache.

Focused owner smoke passed oversized admission refusal, out-of-order refusal,
progress facts, partial-upload cancellation, joined cleanup and rejection of late
chunks (0.390s). Catalog parity passed (0.148s). One actual-main Chromium smoke
imported a 66,291-byte genuine encrypted archive in three bounded requests,
delivered six genuine queued messages and re-imported through the browser without
duplicates (six chunk requests total). Sender messages remained Queued with no
returned receipt. Operator refusal, fresh CSRF, unchanged per-request bounds,
cleared inputs, no browser secret persistence and no external requests passed.

The fixture waits for the saved restrictive path setting to become active before
queuing messages; a 204 save acknowledgment alone does not prove network policy
reload. The 320px dark form was inspected without horizontal overflow. Generated
demo assets include the lazy form/resources but do not promote a milestone.
No full gate, broad matrix, dependency, push, Actions, tag, release or publication
change ran. Continue saved copies/shelves, safety/squares and the full handover.
