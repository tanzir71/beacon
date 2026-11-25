# ADR-032: Localized First Run And Shared Screen Resources

Status: accepted, 2026-11-26. Advances U1/B1 interface acceptance; no milestone
closure or publication authorization follows from this change.

## Decision

First run uses the same English/Banglish source catalogs, bundled Anek Latin and
JetBrains Mono fonts, flat theme tokens and beam mark as the dashboard. Shared
resources live in `internal/ui/resources`, independently of either screen. Font
and license bytes are unchanged from ADR-031. Dashboard CSS generation prepends
the common theme; its compiled CSS remains byte-identical.

Setup copy has a `setup.` namespace. Scoped table/JSON access returns copies and
strips that prefix; the dashboard receives only the original unprefixed keys.
This prevents unrelated setup copy from inflating its initial inline catalog.
Both the original aggregate asset bound and the complete rendered first-load
bound stay strictly below 100,000 bytes. The aggregate also counts the raw common
stylesheet even though it is already compiled into dashboard CSS.

Setup selects a supported explicit language query before weighted browser
languages. Language/theme buttons POST the current draft to an exact-Origin,
exact-Host loopback handler. They bypass required-field validation, safely retain
the name, optional path and checkbox, and do not validate/read/create a chosen
folder, generate an identity, save preferences or enable autostart. Private
draft values stay out of query strings. The same mutex, 16 KiB body bound and
cross-site rejection protect both form endpoints. All controls work without
JavaScript; setup CSP permits no document scripts or external resources.

Only Start saves a catalog ID in `people.language` and the existing dashboard
theme preference, alongside the required display name. Empty language remains
valid for existing installations; supported stored values are `en`, `bn` and
`bn-Latn`. No CLI flag, new state file or identity migration is required. Identity,
configuration, opt-in autostart and final state retain their existing completion
order and retry behavior. The selected language becomes the installation's
dashboard default; an explicit query or remembered browser choice can override
it. Server-side fallback is localized before JavaScript runs.

The completion page is buffered and flushed before the temporary server closes.
Common and setup CSS remain inline, as before, so completion does not depend on
a fresh stylesheet request racing shutdown. Fonts and the favicon have constant
same-origin resource routes; normal system fallbacks remain available.

## Latin date output

Current Node/Chromium Intl data resolves `bn-Latn` dates to Bengali-script month
names and digits. Tagging the interface alone therefore does not implement the
specified Latin interface. Use an explicit catalog date locale (`en` for English,
`en-GB` for Banglish) and `numberingSystem: 'latn'` for timestamps and site modified
dates. This intentionally uses Latin English month names until a supported
Banglish date vocabulary exists. User names, messages, paths and site content
are never transliterated. Invalid/missing-date fallbacks are unchanged.

## Evidence and limits

The first real HTTP regression failed on English-only setup, the absent font
route and the missing preferences endpoint. Tests now cover scoped copy isolation,
stored language validation/round trips, server defaults/query overrides,
draft escaping and absence of setup side effects. Preference security checks
retain Origin, Host, cross-site and body-size enforcement. Existing first-run
name/folder/autostart/state/retry tests retain their meaning and four actual
setup choices; appearance controls are tested separately.

An opt-in race-built native fixture runs the real setup server, private files and
identity implementation. Playwright changes preferences by keyboard, checks
JavaScript-disabled operation, audits both languages/themes at 320 px, submits
only a name, and opens the actual dashboard handler using the saved configuration.
The test verifies that a remembered English browser choice can override the
installation's Banglish default. Dashboard date regression checks preserve
Bengali-script user data while requiring Latin date output. Exact final results
and size measurements are recorded in iteration 33 of STATE.md.

CLI and underlying OS/runtime diagnostics still need localization. Diagnostic
arguments remain escaped data following a translated setup error prefix. Human
Banglish read-aloud approval, native full-suite timing acceptance and the other
milestone requirements remain open. No dependencies, external requests, PR,
Action, push, tag, release or publication are introduced.
