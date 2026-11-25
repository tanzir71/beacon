# ADR-033: Command Language And Structured Diagnostics

Status: accepted, 2026-11-26. Advances U1/B1 localization; remaining runtime copy,
native acceptance and release/publication requirements remain open.

## Command language

Use the installation's saved `people.language` for command help and diagnostics,
falling back to English for an old installation or unreadable configuration.
Reading this optional preference never initializes configuration, state or an
identity. Commands that need configuration still report their normal validation
errors. No system locale, environment variable or new dependency is required.

An explicit `--lang en|bn-Latn` before the command overrides the saved preference;
`bn` is accepted as the catalog shorthand. Both split and equals syntax work.
Missing, unsupported and duplicate language choices return usage status 2 before
the command runs. Parsing stops at the command, so a message body equal to
`--lang=en` remains message content. Command/option names and argument grammar
are stable. Existing command exit statuses, including flag help, are preserved.

Writers carry immutable language metadata for one invocation and delegate Write
without changing bytes. Catalog-aware print operations select copy explicitly;
there is no mutable process-wide locale or output search-and-replace. JSON field
names, enum values, IDs, keys, paths, raw logs and user text remain data. Version
and health protocol output remain stable. Standard-library flag parser errors
and OS/subprocess diagnostics retain their original details; application-owned
flag descriptions, usage, validation and error context use the catalog.
The tray's doctor subprocess receives that explicit language too; report data
still has the remaining diagnostic scope described below.

169 `cli.` keys cover formatted command copy and structured command/controller
errors. They share the central English/Banglish tables, with printf verb/order
checks in addition to existing key and numbered-argument parity checks. Scoped
dashboard catalogs continue to exclude this copy; initial asset limits are
unchanged. The primary English usage binding remains available for existing
CLI-shape checks, sourced from that same table.

## Diagnostic boundaries

`i18n.Errorf` retains its catalog key, arguments and the original formatted error
chain. Error() renders English for existing logs and comparisons; Unwrap keeps
`errors.Is`/`errors.As` traversal. At user boundaries, `Format`, numbered `Text`
arguments and `ErrorText` render structured diagnostic arguments in the selected
language. Raw imported errors remain their original diagnostic text. Arguments
are formatted once, preserving percent signs, markup-looking content and other
scripts without interpreting them as another template or format string.

The dashboard previously concatenated Error() after a translated prefix. Those
operation-error boundaries now select the request language for the structured
detail too. A real controller/API regression first demonstrated the English
detail; it now checks a complete Banglish HTTPS port-validation response and
confirms that rejected input creates no TLS files. Existing origin, CSRF,
authorization, input bounds and status codes are retained.

Local command HTTP requests carry the selected Accept-Language only to the
recorded loopback authority. The language transport clones requests, rejects
another scheme/authority, keeps the proxy disabled and preserves redirect refusal.
It composes with the existing operator credential transport; both wrappers
forward CloseIdleConnections to the actual connection owner. Manual message
submission uses the same transport, Origin and live CSRF token.

## Evidence and remaining scope

The first regressions failed on English-only help and the absent language option.
Tests cover saved defaults/override, read-only parsing failures, flag help, command
copy keys, unchanged JSON/user data, a body containing a language-looking option,
selected request language, transport containment and nested error causes. Prior
CLI, authorization, CSRF, redirect and response-limit assertions remain intact.
Native affected-package race tests pass; final binary and full gate results are
recorded with iteration 34 in STATE.md.

This does not finish all interface copy. Tray labels/tooltips, stored status
warning strings, doctor report fields and remaining platform/runtime/discovery
diagnostics still require catalog bindings or structured representations. Human
Banglish read-aloud approval remains open. No milestone is closed, and no shipped
feature ID, release metadata, Action, PR, push, tag, signing or publication changes.
