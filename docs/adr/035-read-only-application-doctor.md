# ADR-035: Read-Only Application Doctor

Status: accepted, 2026-11-26. Advances U1/B1 application acceptance; remaining
runtime copy, native timing, field proofs and publication are still open.

## Decision

Doctor reports one application: configuration, display name, identity-file
presence, the four service lifecycles, optional sites, runtime dependencies,
platform integrations and recent error logs. An installation with a name/key and
no sites is valid. No configured folder is an ordinary informational condition;
an explicitly configured unreadable folder or missing required runtime still
fails. A configured profile whose identity file is missing/empty/nonregular also
fails. Identity-file metadata is not a cryptographic or permission audit, and
the report says so rather than claiming the key has been validated.

Capture facts once, then render the same report in either language. Private
report text values retain a catalog key and arguments until Write; raw values
remain data. 75 `doctor.` entries cover labels, state words, explanations and
owned error context. Numbered arguments preserve paths, names, percent signs,
braces, other scripts and external command/log output. Write defaults to English
for existing callers; the command passes its selected saved/explicit language.
RequiredFailure is independent of rendering language.

The command fetches `/_beacon/api/services` from
the recorded loopback root through the existing local API client. It does not
discover ports or start a server. HTTP has a three-second deadline, redirects
and proxies remain disabled, and the existing credential-read and response
limits remain. A single probe supplies all four service rows. Missing, disabled,
unknown or unavailable states are warnings. A running lifecycle is explicitly
not proof of readiness, message delivery or network reach. The last recorded
diagnostic remains raw data, with translated context around it.

Credential reads now use `identity.Load`, a read-only entry to the existing key
validation path. This prevents a missing-key race from reaching Open's creation
behavior. Load never creates directories, repairs or replaces keys; no key
format, cryptographic construction or library changes. Existing startup and
first-run callers retain Open's initialize-if-absent contract.

## Preserved boundaries

Doctor creates no configuration, state, identity, site or log files and does not
install/enable/disable anything. Existing platform probes remain read-only:
query OS registrations/firewall rules, inspect runtime commands, test a local
mDNS bind and read logs. Per-command diagnostic deadlines, 1 MiB log reads,
newest-20 filtering and 500-byte command summaries are retained. Existing stored
warning strings, scanner diagnostics and OS output are not translated by
matching English text; their structured localization remains separate work.

The report's earlier hosting labels now say Sites. Tests retain every support
check and the missing-configured-folder failure, with the actual one-app labels.
English `[OK]`/`[WARN]`/`[FAIL]` remain; Banglish uses bracketed state words too.
Both languages retain raw diagnostic evidence. No command grammar, networking
policy, service lifecycle or release metadata changes.

## Evidence

The first new regression failed because the earlier doctor required an Apps
folder on a complete identity-only installation. Tests now cover no sites,
registered-only sites, configured missing folders, missing identity without
repair, and rendering a single captured report in both languages without
repeating probes. Root-scoped snapshots compare file bytes, modes, timestamps
and inventory; private-key contents must never appear in the report.

A real four-service application fixture is queried through the production local
client. Stopping Links appears independently of running Events, and the actual
command renderer reports all four facts in Banglish. Separate tests refuse
redirects beyond the recorded root and reject missing encrypted-credential keys
before making another HTTP request. Existing authentication/response-limit
checks and identity persistence tests remain.

An opt-in race-built command test launches a real zero-CGO command binary in both
languages against owned configuration/state/key fixtures, using production
read-only platform probes. The fixed sibling binary is selected from the test
executable's directory; environment data only opts in and never names an
executable. It checks exit status, optional-site semantics, application labels,
identity facts, raw profile data, unchanged files and absence of new directories.
Native checks and final full-gate results are recorded in iteration 36 of STATE.md.

No new direct module, remote connection host, Action, PR, push, tag, release,
trust/autostart/firewall change or publication. Human Banglish read-aloud and the
remaining milestone acceptance criteria are not claimed complete.
