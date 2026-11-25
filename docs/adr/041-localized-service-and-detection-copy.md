# ADR-041: Localized Service and Detection Copy

Status: accepted, 2026-11-26. Advances U1/B1 presentation; native whole-suite,
milestone and field acceptance remain open.

## Decision

Application/UI/command-app lifecycle, preferences, port-state and index-cache
errors retain owned catalog bindings and causes until presentation. Add 112 keys:
98 `service.` diagnostic/page entries and 14 `inspection.detect*` explanations.
Both catalogs contain 1021 keys. Existing English defaults, printf verbs/order,
error groups, state facts and lifecycle/permission/network policies are intact.

The supervisor keeps its last diagnostic privately alongside the existing
LastError fallback. Services API requests render a copied snapshot in their
selected language. State/Enabled/Starts/Failures remain machine facts; private
errors are not JSON fields. Language reads cannot restart or change services.

Detection produces a fallback plus a Copy descriptor, carried through scanner,
indexer, publication, list/detail/search and doctor boundaries. Clone argument
collections with the rest of the index metadata. The existing Copy allowlist
additionally accepts the bounded `inspection.detect*` family; printf error/page
keys remain ineligible, and unknown/incomplete descriptors retain their fallback.

The version-1 index cache adds optional `detection_copy` metadata. The public Entry
JSON excludes it. Older caches keep their English detection fallback; older
readers can ignore the optional metadata. Rendering does not rewrite the cache
or site files. Commands, user descriptions, paths and filenames remain data.

Starting, missing-runtime and stopped command-app pages render owned title,
heading and help text in the request language. Escape complete interpolated text,
including the nested diagnostic retained in the stopped page's HTML comment.
An error containing a comment terminator must never create an active element.
Use a mobile viewport, wrapping and system color schemes. Preserve HTTP status,
empty HEAD responses, starting Retry-After and its real one-second refresh.
The separate status pages add nothing to the initial dashboard asset budget.

Sharing-address refreshes retain rows whose complete rendered nodes are unchanged.
This keeps links connected and preserves keyboard focus during repeated reads;
changed addresses, state or translated labels still replace the rows. Construct
fresh rows before comparison, retaining the existing text/URL/control rendering.
No sharing action is performed by a refresh. Regenerate the lazy Sites module
and labelled demo with the existing asset builder.

## Evidence

- Real asynchronous Events failure followed by alternating services API reads
  failed first on English copy. Requests now retain localized diagnostics and
  identical lifecycle counts/state, without mutating the supervisor fallback.
- Outage and actual filesystem detection/publication/cache regressions failed
  first on English responses. List/detail/search retain literal percent/braces,
  Bengali-script filenames and user descriptions; caller argument mutation cannot
  change published copy. Cache/site bytes remain unchanged across language reads.
- Status-page tests failed first on English text and exposed an executable HTML
  comment breakout. Actual Go-rendered browser fixtures confirm visible inert raw
  data and no injected script execution. The initial browser run also reproduced
  a 980px mobile layout; viewport/wrapping corrected it at 320px.
- Both languages/system themes pass the actual status-page browser checks.
  Stable stopped/missing-runtime pages pass axe AA. Starting retains its real
  refresh rather than disabling navigation for the accessibility checker.
  HEAD/status/retry checks run in Go. Inspected light/dark screenshots are kept
  in the owned temporary validation artifacts.
- The full shell browser check exposed a detached sharing link. A new explicit
  unchanged-refresh assertion failed on both link replacement and lost keyboard
  focus before the renderer changed. The complete existing shell/domain/
  registration suite then passed, retaining its previous font, layout, language,
  keyboard/operator and axe assertions. No deadline or assertion was weakened.
- Full native lint reports 0 issues. All affected native race packages except
  server passed. Server's unchanged persisted-port test observed 7402 after
  restart instead of 7400; this is recorded in the existing native acceptance
  blocker, without an unchanged retry or a claim that its cause is established.

- Final isolated Linux whole gate exited 0: lint, complete races (command
  11.964s, app 4.103s, i18n 2.072s, links 64.473s, server 11.958s,
  dashboard 1.996s, scripts 1.805s, demo 1.138s, landing 1.186s), version
  injection, three zero-CGO builds, optional tray and shipped scan. Validated tree:
  `b96943f1a3ddbdb91c453ddd12eec5e1e3482a7d`. No bounds or scheduling changed.

## Limits

Remaining links/events/bundle and other
owned diagnostics, human Banglish read-aloud, desktop/field checks and the broader
handover remain incomplete. No dependency, cryptography or privilege change;
no PR, Actions, push, tag, release, publication or remote configuration change.
