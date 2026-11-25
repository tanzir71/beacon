# ADR-039: Localized File and Inspection Diagnostics

Status: accepted, 2026-11-26. Advances U1/B1 error presentation. Supersedes the
separate WarningErrors carrier in ADR-038; other interface/service diagnostics,
native timing and milestone/field acceptance remain open.

## Decision

Configuration loading/validation/watching, runtime-state I/O, identity-file
validation and site inspection retain owned diagnostic keys and wrapped causes.
Add 96 entries (76 `platform.`, 20 `inspection.`), replacing two flat transient
notice contexts. Both catalogs now contain 909 matching keys. English defaults,
printf arguments, raw paths/parser details, validation rules, schema and error
severity remain unchanged. File modes, identity ACL/scalar validation, key
generation/import, nonreplacement and atomic persistence behavior are intact.

Distinguish stored copy descriptors from live error graphs. Existing NewNotice
and Copy remain serializable key/string-argument values with legacy fallback.
ErrorNotice carries an immutable live diagnostic alongside its English fallback.
The cause is private and excluded from serialization; a serialized live notice
can still show its original fallback without exposing error objects or inventing
bindings. Cloning warning collections retains live bindings. Language changes
only render data; they do not rewrite config, state, identity or site files.

Use that one Notice collection for UI warning publication. Runtime preparation
errors now enter it through ErrorNotice, replacing the parallel WarningErrors
option. Existing ownership/cloning and public warning string arrays are retained.
Scanner warnings keep their code, path and English Message, plus a private live
diagnostic for inspection failures. Their Notice view preserves nested bindings.
Error/Unwrap support keeps inspection causes through registration rejection;
ordinary scanning still contains failures and preserves healthy sites.

At request/report/command boundaries, resolve the selected language through the
same existing i18n functions. Persisted port warnings, manifest descriptions and
legacy/unknown notice fallbacks keep their existing behavior. Namespaced copy
does not enter the initial dashboard catalog or resource budget. No dependency,
cryptographic, network, listener, permission or file-operation policy change.

## Evidence

- New regressions failed first on an English nested configuration-validation
  error and an English inner scanner warning in Banglish output. They now pass
  through actual status command and Sites/UI handler paths, preserving percent
  signs, braces and Bengali-script path data.
- Invalid config/state/key fixtures remain byte-identical with no additional
  files. A bad root remains unmodified while the healthy site stays reachable.
  A controlled PHP handler failure retains the real OS permission cause and its
  nested runtime explanation through scan publication and dashboard JSON.
- A missing registration retains `errors.Is(os.ErrNotExist)` through the outer
  registration error. The failed operation creates no site content.
- The existing filesystem watcher test now checks the callback's selected
  diagnostic copy while retaining its malformed-edit rejection, corrected-edit
  publication and shutdown assertions and deadlines. No recovery behavior changed.
- Doctor captures an explicitly configured invalid root, retains its required
  failure and renders the nested warning in both languages without changing
  file inventory, bytes, modes or modification times.
- Live Notice clone/round-trip tests verify selected rendering before storage,
  English fallback after storage and absence of private diagnostic fields.
  Existing runtime preparation/UI republication tests use the unified carrier.
  Source bindings and printf parity cover tagged identity producers too.
- Native affected-package races and full lint passed; the existing complete
  shell/domain/registration browser regression passed. Initial UI resource
  limits and all previous browser assertions remain unchanged.
- Final validation followed the independently committed LAN gate repair
  (`fe379de`, ADR-040). The complete isolated Linux gate passed with lint,
  race tests, version injection, three zero-CGO builds, optional tray and shipped
  scan. Command 11.388s, i18n 1.453s, links 63.351s, doctor 1.263s,
  server 15.259s, dashboard 1.857s, scripts 1.949s and landing 1.299s;
  unchanged tests reused Go's cache. Validated source tree:
  `ff6494328e05086ec656fe5ef00329559b484a7e`.

## Limits

These tests establish owned local file/error and presentation behavior. They do
not establish new OS installation, remote reach, desktop/field acceptance or a
completed milestone. Third-party error details remain data. Human Banglish
read-aloud and the native whole-suite timing blocker remain outstanding.
No publication, release, Actions run, push, tag or remote configuration change.
