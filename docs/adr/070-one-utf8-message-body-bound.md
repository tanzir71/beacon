# ADR-070: One UTF-8 Message Body Bound

Date: 2026-11-26. Status: input boundaries aligned; native and actual application
browser flow verified. Full milestone acceptance remains open.

The existing encrypted message owner accepts at most 4096 UTF-8 bytes. The
composer, API and CLI instead advertised/enforced 32 KiB, letting users submit
text which the actual owner refused. The CLI also silently replaced invalid
UTF-8 through JSON encoding. Native regressions reproduced API 202 responses and
successful CLI submissions for 4097-byte ASCII, three-byte and four-byte text.

The shared delivery contract now owns the existing 4096-byte constant. Events
retains its exported alias, while the API and CLI use that same bound. The HTML
renderer supplies the composer ceiling; the lazy chat module counts UTF-8 bytes
using that rendered value. HTML's UTF-16 maxlength alone cannot enforce a UTF-8
byte limit. Oversized drafts remain intact with a localized error, before a
request starts. The CLI rejects oversized/invalid UTF-8 before API discovery.
The API rejects oversized decoded text with 413 before calling its message owner.

The separate 40 KiB JSON request limit remains: escaping can expand an otherwise
bounded body. The original 32 KiB encrypted packet limit, all other admission and
store limits, and nonblank-body requirements remain. A body ceiling does not
override those independent limits. No crypto, schema, dependency or service change.
The installed app and labelled static demo use regenerated assets/catalogs.

## Verification

Story: a user writes a bounded message, submits it through the private API into
the encrypted queue, and sees the exact text received once by a second real app.

| Boundary | Evidence |
| --- | --- |
| Composer | Actual browser: rendered 4096 ceiling, UTF-8 overflow rejected before POST, unchanged draft; both languages/themes, 320px, axe AA and inspected screenshots. |
| Client to API | Real UI submissions return 202 for exact 4096-byte ASCII, three-byte and four-byte text. Direct oversized API requests return 413. |
| CLI to API | Native race tests prove rejected bodies issue zero API requests; a real command submits a 4096-character HTML-escaped body through the unchanged request limit. |
| API to Events | Two actual applications persist four distinct accepted message IDs through the existing encrypted Events owner and SDK/LAN path. |
| Stored response to UI/recipient | Exact body equality in response, rendered conversation and both apps' CLI queries; every accepted ID reaches Delivered and appears once at the recipient. |

Focused native race packages passed (command 1.605s, dashboard 1.254s, Events
23.549s, i18n 1.184s). Unit cases cover exact/overflow ASCII, three-/four-byte
Unicode, JSON-escaped decoded text, invalid CLI UTF-8, and callback/request
noninvocation on rejection. The final real application/browser check passed in
8.915s, with both fixture owners stopped/joined. Scoped native lint reports zero
issues. Home still loads no chat module before visiting Messages.

Fresh complete isolated baseline passed at a1a35af. The final complete isolated
gate passed at source tree caf17c39247d8bcb93c0122d332a0f59e9ca0062: format,
zero lint issues, default race packages (command 22.778s, app 5.825s, bundle
14.210s, Events 122.393s, i18n 2.793s, Links 91.386s, book 14.063s,
transport 314.690s, server 18.708s, dashboard 2.837s, scripts/demo 1.329s),
version injection, Windows/Linux/macOS zero-CGO builds, tray and shipped scan.
Only STATE and this evidence changed afterward. Whole gates stayed sequential
with default package scheduling, original four-CPU/six-GiB fixtures, limits,
assertions and deadlines. Both exact baseline/final containers exited 0 without
OOM and were inspected/removed with their sole internal network. All owned
native/build/browser/gate/cleanup runs terminated; artifacts use beacon-body71-*.

This establishes the input-size correction, not full B2, sustained network
fairness or native whole-suite acceptance. The separate S7 approval, host/wire
and release evidence remains open. No PR, Actions, push, tag, release,
publication or remote configuration change is included.
