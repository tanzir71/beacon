# ADR-036: Localized Stored Warnings

Status: accepted, 2026-11-26. Advances U1/B1 interface acceptance; remaining
platform/discovery diagnostics, native timing and field proofs stay open.

## Decision

Retain a catalog key and raw string arguments until a warning reaches its user's
language boundary. `i18n.Copy` holds that descriptor; `i18n.Notice` pairs it with
an English fallback. The 23 `notice.` entries cover scanner conditions, manifest
warnings, unavailable site handlers, optional add-on preparation and HTTP port
fallbacks. These server-side keys stay outside the dashboard's initial catalog.

Scanner/manifest warnings retain their existing codes, paths and English Message.
The Sites publication and UI snapshots carry notices instead of rendered strings.
Dashboard status and site detail still return arrays of strings, rendered for the
request's selected language. Sites-to-UI publication, indexer snapshot clones and
dashboard handlers clone argument slices and their containing collections.
Changing a browser's language does not rescan, change settings or mutate the
shared publication.

Port selection retains its key/arguments with the chosen real listener. State
stores optional `copy` metadata alongside its existing warning code and English
message; no migration rewrites old files. CLI status renders independently owned
warnings in both its live and stopped paths. Doctor renders captured scanner and
persisted port facts in the same selected language as its report. It repeats no
probes during rendering. Raw external errors, paths, manifest values, percent
signs, braces, markup and other scripts remain data, substituted once.

Only known `notice.` keys with exactly the required number of arguments resolve.
Legacy warnings, unknown/newer keys, unrelated namespaces and incomplete
descriptors use the original Message. A missing descriptor is not inferred from
English text. Existing warning codes, protocol fields and severity/exit decisions
keep their meaning. Persistence is changed only by the existing startup save.

## Evidence

- A new real scanner -> standalone Sites/UI handler regression failed first:
  Banglish status returned the English unknown-manifest-key and missing-root
  warnings. It now checks both status and site detail while alternating languages,
  retaining literal `%{0}` and Bengali-script input.
- A real occupied TCP preference forces the listener fallback. Its saved warning
  passes through CLI status while a real dashboard HTTP server runs and after it
  stops, in English and Banglish. Runtime notices retain selected copy and raw
  detail. Status leaves the state file byte-identical and the fixture joins its
  server before returning.
- Round-trip, fallback and clone tests cover stored descriptors, argument capture,
  malformed/unknown/legacy copy and independent output collections. UI preference
  republication retains original warning arguments after caller mutation.
- The existing read-only doctor fixture now contains a manifest warning and a
  persisted port fallback. Both languages resolve those warnings; its unchanged
  file inventory/bytes/modes/timestamps and once-only probe assertions still pass.
- Producer binding tests check every warning catalog entry and source call's
  argument count in both languages. Existing catalog key/argument parity, initial
  UI budgets and warning API assertions remain unchanged.
- Native affected-package race tests, full native lint and the existing browser
  shell/domain/registration checks pass. The full isolated Linux gate exits 0:
  lint, race tests, version injection, Windows/Linux/macOS zero-CGO builds, tray
  build and shipped-file scan. Existing Windows bundle tests needed only three
  if-chain-to-switch changes for native lint; their original assertions and
  deadlines are retained, and their focused native race tests pass.

## Limits

This does not localize every nested platform/runtime error or discovery endpoint
message. It does not validate user data, translate foreign diagnostics or change
port selection, watcher recovery, security boundaries or service readiness.
The native whole-suite timing blocker and real desktop acceptance remain open.
No release, publication, Actions run, push, tag or remote configuration is part
of this decision.
