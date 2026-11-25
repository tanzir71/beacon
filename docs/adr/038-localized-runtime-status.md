# ADR-038: Localized Runtime Status

Status: accepted, 2026-11-26. Advances U1/B1 interface acceptance. Other owned
inspection/configuration diagnostics and milestone/field proofs remain open.
The live WarningErrors carrier is superseded by ErrorNotice in ADR-039.

## Decision

Keep optional-runtime descriptions and diagnostic bindings until the user's
language boundary. Add 85 `runtime.` entries: 79 existing error formats, four
descriptions and two retained error contexts. Replace the old ephemeral
`notice.addonsUnavailable` string template with a structured preparation error;
the shared catalogs now contain 815 matching keys per language. These namespaced
entries remain outside the initial dashboard catalog.

The add-on manager stores terminal errors rather than their English Error()
strings. Its status retains the existing English Description/Message fallbacks,
a description key and the diagnostic cause. The production command-to-UI adapter
preserves those bindings with all runtime facts. At the dashboard API boundary,
copy the provider's status collection before rendering Description and Message.
Internal description/diagnostic metadata is excluded from JSON. Legacy callbacks
without bindings keep their original strings. Names, brands, versions, connection
strings, availability, installation/running/busy flags and progress remain data.

Live preparation failures use WarningErrors so their nested runtime diagnostics
survive UI publication and preference republication. Clone the containing error
collections; rendering does not mutate shared snapshots or rewrite state. The
existing status warning string-array API remains intact.

Use existing `i18n.Errorf` for installer, database, PHP settings/process and
validation diagnostics. Preserve exact English defaults, printf arguments and
wrapped causes. Multi-process close results use `i18n.Join`. At the final PHP
session boundary, the wrapper passed to gofast resolves owned errors for the
request language and preserves Unwrap; foreign PHP/protocol output and the
fatal-output classifier remain untouched. gofast's own generic HTTP/log wording
remains library output.

The existing lazy UI refreshes descriptions/errors when language changes. On
mobile, close the drawer to access global preferences and reopen it; on desktop,
the open drawer can refresh in place. Long integrity diagnostics wrap without
truncating checksum evidence. The extra CSS stays within the unchanged strict
initial resource/complete-first-load budgets. No download, archive, executable,
process, timeout, path-containment, confirmation or removal semantics change.

## Evidence

- A new real asynchronous manager/download/API fixture failed first because a
  busy Banglish status still described PHP in English. It now alternates languages
  across busy and terminal states through the production adapter and real HTTP.
  The original availability/state/version values remain unchanged, only one
  owned download occurs, hashes remain visible, raw downloaded contents stay out
  of the API, and the rejected staging payload is removed before terminal status.
- Nested preparation errors retain their causes and selected copy. Handler and
  UI republication tests mutate the caller's collections without changing later
  output. Shared/legacy add-on slices remain unchanged after rendering, and JSON
  contains neither internal field. Percent signs, braces and other scripts remain
  raw data.
- PHP boundary tests alternate languages, preserve concrete error causes through
  Is/As and leave external diagnostics unchanged. Existing runtime/PHP tests
  continue to cover integrity rejection, archive/path safety, explicit lifecycle,
  app-file preservation, process cleanup and existing timeouts.
- The browser fixture checks mobile close/change/reopen and desktop live refresh,
  selected descriptions/terminal diagnostics and absence of extra mutations.
  A 64-character checksum exposed actual horizontal overflow at 320px; the
  assertion failed before `overflow-wrap:anywhere` corrected it. All prior
  shell/domain/registration, keyboard, theme/language and axe assertions remain.
  CSS and the labelled demo are generated from the same checked-in source.
- Full native lint reports 0 issues; affected native race packages pass. The full
  isolated Linux gate exits 0: lint, complete race suite, version injection,
  Windows/Linux/macOS zero-CGO builds, optional tray and shipped-file scan. No
  limit, assertion, deadline or scheduling setting changed. The mobile screenshot
  was inspected with the complete checksum visible across wrapped lines.

## Limits

The download/API evidence uses an owned local integrity fixture. These tests do
not establish a new production database/PHP installation, OS integration or field
acceptance. Pinned packs, hashes, URLs, dependency versions and process arguments
are unchanged. Human Banglish read-aloud and native whole-suite timing acceptance
remain outstanding. No release, publication, Actions run, push or tag.
