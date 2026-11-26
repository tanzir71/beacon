# ADR-053: Private Seed Operator Workflows

Date: 2026-11-26. Status: operator API/CLI and lazy review/import/enable/export
interface implemented; initial curator deployments, spoken formats, wider
transport and full B4/B5 acceptance remain open.

## Concrete Approval

Expose ADR-052 through the existing Links ContactsService owner and one HTTP/UI
runtime. All seed methods under /_beacon/api/network/seeds, including GET/HEAD,
require the existing OS-local operator capability and loopback boundary. Keep
forwarding-header refusals. No-store applies before capability denial and on
successful metadata. POST retains exact Origin/current UI nonce checks and the
unchanged 40 KiB outer request limit. No new listener, service or credential.

List and export return private approval summaries or distributable signed bytes.
Review is pure and reports every signer, full key, independent verified flag,
dates, entries and exact digest. It writes nothing. Import requires explicit
confirmed true, every proof/current validity and that exact review digest. The
store remains the authority for high-water, enabled state and rollback. Enabled
must be an explicit boolean; null/missing does not disable a list by accident.

Outer objects reject duplicate, unknown and case-alias fields. Nested bundles
and unsigned manifests retain the bounded strict ADR-052 parser. Send signed
input as a raw JSON value inside the envelope: parsing/re-encoding it in a
browser would discard duplicate keys and round large integers before the
authoritative verifier saw them. Browser and CLI preserve that raw structure;
the bundle is not an escaped JSON string that could exceed the request limit.

Signing and co-signing are explicit operator commands. The existing installation
SDK signs a strictly parsed unsigned manifest or adds a proof only to a fully
valid current bundle. No private key is exported and signing never imports or
approves its result. These short bounded operations use the existing local store
scope even while transport is stopped. The first real curators/addresses are
human choices under section 13; no default curator or endpoint is invented.

## CLI and Interface

Network seeds supports list, review FILE, import FILE --confirm DIGEST, enable
KEY, disable KEY, export KEY, sign MANIFEST_FILE and cosign BUNDLE_FILE. Reuse
the area parser so state/options can precede or follow the command. Keys/digests
are canonical full lowercase hex. Files must be regular bounded JSON; allow one
terminal newline outside the 32 KiB JSON bound for compact CLI exports. The CLI
uses only persisted validated loopback state with no proxy/redirect, acquires
the current nonce for each mutation, and never retries a mutation. Output is
compact JSON. Error causes retain the selected language and upstream raw data.

The Network module lazily loads seed controls, CSS and scoped catalogs; no
initial Home script/style/catalog bytes are added. A file input or text draft
leads to complete signer/date/address/claimed-service review. The operator must
check that they trust those signers for these introductions before import is
enabled. Any edit invalidates the exact review/checkbox, and pending review
results cannot approve a newer draft. Bad proofs/time refuse import while
preserving evidence; extreme dates outside the display range do not hide the
signers. Names/keys/claims use textContent, never HTML.

One owned timer polls approved lists only while Network is visible. External
notifications synchronize language/visibility without duplicating polls. Keyed
cards preserve focused controls, disclosure state and drafts; mutation requests
are independent of refresh cancellation. Saved lists expose enable/disable and
signed export, including expired lists. Export excludes local approval/retry/
contact fields. Guest screens show a local-operator explanation, not metadata.
UI service labels use plain language, and list claims never imply a running
lighthouse, human verification, reach or message-delivery evidence.

Both languages have matching scoped strings. Network adds the actual approved-
seed source counter and uses computer wording for its existing admission copy.
Neutral seed controls preserve Network's existing single amber primary action;
touch targets, wrapping, keyboard and both themes retain the original rules.
Static fixtures/demo carry the new lazy assets/catalogs, while the demo continues
to refuse private/live seed operations. No landing feature/status is promoted.

## Evidence and Remaining Work

Failing real-application tests first required guest seed denial and actual CLI
commands. The initial browser proof failed at the absent import control. Native
scoped races cover real SDK co-signatures, complete mixed-proof review, exact
consent, CSRF/guest/outer-object/size refusals, disabled state, local operation
with transport stopped, CLI store use and strict unsigned signing.

The actual two-app race-built browser proof passed SDK co-signatures, import,
disable/export, stale and ambiguous input refusal, private API/CLI state,
stopped transport, keyed focus/drafts, both languages/themes, 320px and axe AA.
Product CSP correctly refused an initial inline axe injection; the harness now
uses test initialization without relaxing that policy. Native lint's three
style findings were corrected and scoped lint reports zero issues.

Final current-source seed, existing Network and full shell/domain/registration
browser regressions passed; fresh Night/Day English/Banglish screenshots were
inspected. Native scoped races passed command 3.266s, addressbook 3.823s, i18n
1.135s and dashboard 1.149s. The real approval/service-restart test passed 2.538s.
Both catalogs have 1442 keys; original core/first-load budget assertions pass.

The final whole isolated Linux gate passed at staged source tree
`2357a67a0636107a7daf5b015fd0e1677495948e`: format, zero lint issues, all race
packages (command 18.981s, app 4.588s, Events 31.895s, Links 84.434s,
addressbook 8.446s, server 17.260s, dashboard 2.540s), version injection, all
three zero-CGO targets, optional tray and shipped scan. Only STATE/ADR evidence
changed afterward. All current handles reached terminal results. The exact
owned baseline/final stopped containers and internal network were inspected and
removed; cache, logs, archives, binaries and browser artifacts remain.

The Windows whole-suite timing blocker remains open. No source limit,
deadline, package scheduling, network policy or assertion is weakened; no PR,
push, tag, Actions run, release, publication or remote config change.
