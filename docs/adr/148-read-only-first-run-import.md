# ADR-148: Read-Only First-Run Folder and Settings Import

Status: first-run import has focused native, no-script browser and actual scanner
evidence. Full handover acceptance remains open.
Date: 2026-12-04
Scope: handover 0.2/7.2, U1/B0/B6; continues ADR-147's remaining software work.

## Review earlier settings without adopting another app's identity

The earlier project's actual `internal/config/config.go` defines a per-user
`Dropserve/config.toml`, collection roots, registered sites and shared hosting
preferences. Its defaults include the user's `Dropserve/Apps` collection when
that setting is omitted. Beacon now has a bounded compatibility reader for that
schema and those defaults; it does not import the old module, state or process.
The earlier checkout was read only and remains clean.

On first run only, a regular existing default settings file is suggested in an
optional details section. The user can select a different absolute settings
path. Discovery inspects only candidate metadata; file contents are read after
the explicit Review action. No JavaScript, upload, service or new listener is
needed. Existing installations return from first-run detection before discovery.
Interface copy uses Beacon terminology; a displayed existing filesystem path is
raw source data, not a product name or a renamed installation.

The reader opens one regular, non-symlink leaf through an owned parent handle,
limits it to 256 KiB and verifies the entry/handle identity, size and timestamp
around reading. Strict typed TOML rejects unknown schema fields. At most 128
folder references and 4096 bytes per path are admitted. Folders are inspected
only for existence/type; unavailable or relative entries cannot be selected.
No tree is copied, created, edited or executed during review/import.

## A server-owned snapshot and explicit choices

Review creates one immutable invocation-owned plan. An opaque random token and
canonical checkbox indexes identify it in the no-script form. Neither settings
records nor a PIN hash are serialized into hidden fields. Source file SHA256 is
checked again on Start; changed/missing sources require a fresh review before
any identity, configuration, state or lock output is created.

Every import checkbox starts unchecked. The operator may select individual
collection/site references and these settings groups:

- Appearance: the saved theme, explicitly taking precedence over the setup theme.
- Runtime/default-site preferences: PHP selection, lazy-start mode and pinned site.
- Discovery preferences: mDNS and installed-Tailscale integration switches.
- Site PIN configuration: enabled state and its existing local hash, never shown.
- Release-check preference: an explicit optional metadata check, never installation.
- Listener/app ports and bind address: an independent explicit selection, with a
  warning about fixed ports conflicting with an earlier running server.

Unchecked ports retain Beacon's separate defaults. Product title and local
network name are never imported. Beacon creates/retains its own identity, state,
certificates and startup registration. The normal display-name/language choices
remain authoritative, and autostart still requires its separate existing choice.
No earlier process, startup task, release setting or installation file is changed.

Selected folders become references in Beacon's own collection/registered-site
configuration. Existing references are deduplicated; the first selected folder
also reaches the existing desktop folder action through the setup result.
Actual site discovery uses the ordinary read-only scanner after saving. Source
manifests and site files remain under their original owner and format rules.

## Preserve source and setup boundaries

Existing invocation-private setup routes, exact Origin/Host checks, same-origin
forms, no-store responses and 16 KiB form bounds also guard Review. All fields are
strictly named; duplicate singleton fields, duplicate/noncanonical folder indexes,
unknown/out-of-range selections and stale plan tokens are refused. Preference
and identity-recovery actions preserve reviewed choices without applying them.
Unchecking every import item permits ordinary setup without importing anything.

Before managed writes, resolved output paths are checked against the source
settings directory and every absolute earlier site reference. Managed state
cannot contain or sit inside one of those trees. The config directory cannot sit
inside a source tree; an independent config file may share a higher parent, since
atomic config saving owns one file and sibling temporary entries. The ordinary
state/source validation also checks both a pre-existing Beacon config before
ownership-lock creation and the final resulting configuration. No hidden
managed-state exception can cause setup to write inside an imported collection.

## Focused evidence

- Final `TestPreviousSettingsImportSmoke` passed (0.122s): real setup HTTP owner,
  no default selections or PIN disclosure, changed-source refusal before writes,
  successful re-review, exact selected collections/sites/preferences, separate
  unchecked ports and product identifiers, actual scanner discovery, unchanged
  source bytes/timestamp/site entries, explicit port-copy support and source/output
  collision refusal. An independent config sharing a higher parent remains valid;
  existing Beacon source configuration cannot cause a lock to be created inside
  a site even when no import selection is used.
- The final focused first-run group passed (0.245s), including existing identity-first,
  recovery and Origin/Host/body guards. Catalog parity passed (0.041s), and the
  actual command's setup-to-desktop folder handoff smoke passed (0.070s).
- The no-JavaScript browser flow passed after rebuilding the final review UI:
  automatic default-path detection in an isolated prior installation, explicit
  review/selection, disabled missing folder, hidden PIN hash, retained checkbox
  draft across theme changes, chosen appearance/runtime/discovery with separate
  listener/PIN/update defaults, completed identity/config/state and actual scanner
  output. Original settings bytes and mtime remained unchanged; fixture shutdown
  joined. The inspected 320px Day/English frame had no horizontal overflow.

The first native assertion matched the word "unchecked" in explanatory copy;
it was corrected to inspect actual checked input attributes. Inspection also
led to explicit lazy-start/default-site labels and top-aligned long folder rows.
The output-boundary corrections have final native and rebuilt browser smoke proof
above, including the pre-existing-config check before ownership-lock creation.

No full gate, broad race/fuzz/stress run, OS/browser matrix, native installation
rerun, field test, Actions, push, tags, product signing, release, publication or
remote configuration change. This does not promote full milestone acceptance.
