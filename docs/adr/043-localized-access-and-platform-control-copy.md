# ADR-043: Localized Access and Platform Control Copy

Status: accepted, 2026-11-26. Advances U1/B1 presentation; milestone and native
whole-suite acceptance remain open.

## Decision

Retain structured errors in access configuration, OS startup registration,
launch/update checks, system-memory inspection, first-run completion, filesystem
watching and HTTP port selection. Move 58 existing error formats to `platform.`
without changing their default English formatting, wrapped causes or foreign OS
output. Keep joined failures structured. Nested startup action labels use Notice
bindings, so their owning error can select a language without rerunning an OS
probe. OS unit/task identifiers, arguments and execution policies remain intact.
The systemd description becomes the app name, Blackout Beacon.

Add 93 matching keys, giving 1256 per locale: platform errors/metadata, startup
action labels, access-screen copy and human HTTP refusals/PHP guidance. All remain
outside the original dashboard catalog and its unchanged initial-byte budgets.
Extend source-binding and printf-parity guards to the tagged platform producers.

The PIN screen uses request language, retains it in its form action and renders
with contextual HTML escaping. It shares the canonical bundled day/night palette,
keyboard focus and a 320px layout. Standalone PIN/PHP pages inline that theme
without font faces: locked pages make no asset requests and require no access
policy exception. Keep the PIN hash/key construction, constant-time check,
loopback/health bypass, 4 KiB body cap, safe redirect, cookie bytes, flags and
30-day lifetime unchanged. Rejected PINs never set a session cookie.

Human stream/log refusals and empty PHP-pool guidance select request language;
successful SSE names/frames, JSON, state and counters remain machine data. The
PHP-needed page has localized content/language metadata, viewport and empty HEAD
behavior. Status codes, method rules, 64 MB body limit, stream caps and deadlines
retain their meaning.

A pre-cancelled HTTP acquisition must not bind a port. Check cancellation before
each candidate; retain the cancelled cause in the grouped diagnostic. Go's
ListenConfig can otherwise bind a numeric IP despite an already-cancelled context.
An active context retains the existing preferred/fallback ladder unchanged.

## Evidence

- PIN, startup verification, port and stream/PHP regressions were red first.
  The cancelled numeric-IP probe unexpectedly bound port 80; the revised
  regression requires zero attempts and closes any unexpected listener.
- Alternating language renders retain the same fixed-clock signed cookie and
  literal percent/braces return path. Rejections set no cookie. Startup
  verification retains nested causes/raw data and executes its probe once.
- Scoped native races passed for i18n, access, autostart, first-run, updatecheck,
  watcher, ports, PHP, resources and landing. Launch/system-memory compile on the
  native target. Targeted server body-limit, SSE/log caps, PHP/reconcile and
  close/cancellation tests passed in 3.168s. Native lint reports zero issues.
- The opt-in race-built real PIN fixture passed both languages and system themes
  at 320px: wrong-PIN refusal, correct-PIN redirect, protected app, HttpOnly/Strict
  30-day cookie, no external/asset requests and axe AA on both refusal states.
  The test-only wrapper supplies a non-loopback address; production bypass is
  unchanged. Browser execution neither enables OS startup nor writes app state.
- Actual Go-rendered status/static/PHP pages passed both languages/themes, 320px,
  inert escaped data, language/landmark checks and axe AA on stable pages. Prior
  status/static assertions and the starting page's real refresh remain intact.
  Inspected PIN/PHP screenshots remain in the owned control44 browser artifacts.
- Corrected full isolated Linux gate exited 0: lint zero issues; complete races
  (command 15.573s, app 5.742s, events 36.903s, links 65.162s, server 14.148s),
  version injection, three zero-CGO builds, optional tray and shipped scan.
  Validated source tree: f34082c1ef3950c5734b87e324a0507f83a314f3. Only evidence
  text changed afterward. A prior candidate was deliberately stopped after review
  caught an edit-script encoding error; all 1163 existing values per locale were
  restored and checked against HEAD before this corrected run. The obsolete
  candidate is not counted as passing; fixture cleanup and native limits are
  recorded in STATE.md.

No PR, Actions, push, tag, release, publication, remote configuration or installed
OS startup/trust setting is changed. Native whole-suite timing acceptance and
human Banglish read-aloud remain open; local/container evidence does not replace
field, installer, signing or later milestone proofs.
