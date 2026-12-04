# ADR-165: Compiled Relay Defaults and Reviewed Owner Edits

Date: 2026-12-04. Status: default-loading and owner-edit software implemented;
actual publisher data awaits handover §13 approval. Scope: U1/B2/S7. The app still
contains an explicit empty development document. This is not S7 completion.

## Startup defaults and owner choices

The application root supplies the compiled `internal/links/defaultseeds/internet.json`
document to the existing ContactsService lifecycle. Construction performs no I/O.
Run verifies a bounded version-one envelope, its pinned publisher signer set and
every existing SDK seed proof before exposing the book. The actual bundle must be
an internet-only version-two list, have the stable ID `beacon-default-internet`,
and introduce three to five canonical WSS addresses. It cannot introduce peer
roles, reach claims, update sources or runtime downloads. The shipped-host scanner
recognizes this exact asset only after the same verifier accepts it.

A valid compiled list can initialize an empty internet-source configuration.
Existing internet lists suppress a new publisher introduction, including when
the owner disabled them or they expired. Resource/lighthouse lists alone do not
prevent bootstrap, but the existing eight-list storage bound still applies.
Startup never displaces a record to make room. A newer revision of an already
installed publisher list preserves its enabled/disabled choice; equal/older
issuance does not replace its high-water. An accepted newer revision records the
actual local acceptance time, which keeps the encrypted approval verifiable.

Expired/future compiled material is not installed and creates no routes. Local
contacts and LAN startup continue. Network shows that included public material
as uninstalled, with verified signers and its actual dates, so it can still be
exported or explicitly replaced. An included row is not an approval. The current
empty placeholder supplies no row, endpoint or authority. There is no file,
environment or remote override in the application root for compiled defaults.

## Editable means a reviewed new signature

An operator can edit an internet-only list's addresses in Network. Preparation
uses the installation's existing SDK signer and grants no authority. It creates
an owner-signed replacement valid for at most the existing 30-day lifetime, shows
its exact addresses/signature/dates, and requires the ordinary explicit review
confirmation. It does not attribute edited content to the original curator.
Expired internet-only material can be renewed through this same explicit action.

The first curator-to-owner edit derives a stable local list ID from the source
identity; subsequent edits of that owner list retain its identity and issuance
high-water. The current second must advance before changing that same identity's
manifest. There are no fabricated future issuance times. Non-internet lists and
invalid proofs cannot enter this edit path.

Preparation and activation bind the source key and exact source digest. Activation
also verifies the replacement's sole installation signer and expected list ID,
name and profile. One book transaction disables a stored previous source and
imports the reviewed replacement. A stale source or invalid replacement leaves
both approvals unchanged. Existing source epochs are revoked synchronously after
commit, and transport still must pass its normal policy, DNS, connection, byte and
retry admission. Endpoint retry history is not deleted by editing or renewal.
Disabled curator records continue to count toward the eight-list bound; edits
cannot evade that bound. The initial fork needs a free slot.

All new operator mutations use the existing capability/origin/CSRF and bounded,
strict JSON boundary. EN and Banglish controls use existing Beacon styles. The
editable source and shipped minified module were regenerated together, as was
the local demo. The unchanged publication hold still applies.

## Focused verification and remaining acceptance

- Startup/proof/disabled-choice and atomic replacement smokes: 0.167s. The
  replacement smoke additionally verified retained endpoint backoff (0.105s).
- Real ContactsService expired-default preparation/import and shutdown: 0.121s.
- Actual command-owned operator API edit/reviewed replacement, CSRF denial and
  refusal without confirmation: 0.364s.
- EN/Banglish key/argument parity: 0.039s. Source and shipped signed-source
  render smoke passed. The shipped-source host-literal check passed (1.118s).

These are focused local checks. No browser/platform matrix, full gate, stress or
fuzz run occurred. Real public operator retention evidence remains ADR-161/162;
no public event was sent by these checks. No actual default issuer key was
created or used. The explicit empty document is retained pending approval of the
[concrete three-relay proposal](../s7-relay-proposal.md). Actual approved SDK-signed
data, final native/field acceptance and held distribution/publication are still
required. No broad milestone or full handover completion is claimed.

## Follow-up: preparing the approved document

Iteration 168 adds the development-only `scripts/defaultseeds` producer and an
unsigned, concrete proposed manifest. The producer accepts a reviewed unsigned
manifest and a dedicated trusted-local curator key, requires an explicit flag to
create a new key, uses the existing strict SDK parser/signer, verifies the entire
pinned envelope with the application reader, and writes a new public document
exclusively. It cannot overwrite existing key/output files. It performs no network
I/O or release action. Actual project-default signing still awaits approval.
The focused disposable-key producer smoke passed (0.056s); no real curator key or
proposed-endpoint signature was created by that test.

## Follow-up: one actual browser edit, iteration 173

A single English desktop browser context exercised the shipped minified module
against the actual command-owned private API/store. An imported source was signed
by a different test installation. The editor displayed the current installation's
replacement signature and exact addresses, left storage unchanged during
preparation, cleared consent when the edited addresses changed, and activated
only after explicit confirmation. The final store and visible card agreed that
the previous source was disabled and the owner replacement enabled. No browser
JavaScript error or outside page request occurred, and both owned application
fixtures joined with exit zero. The served module's SHA-256 matches the current
checked-in module. [The evidence](../measurements/runtime-smokes-2026-12-04.json)
records that hash and the single-context scope. The focused reusable runner is
`scripts/smoke/seed-edit.cjs`; it uses the existing contacts browser fixture and
explicit fixture/CLI/Playwright paths, without running the older browser matrix.
This verifies editing controls; it does not approve or install publisher defaults.

## Follow-up: owner-approved publisher data, iteration 174

On 2026-12-04 the owner explicitly approved Bitcoiner, Ditto and NOS as defaults,
including SDK signing of the seed list. The strict local producer generated the
actual document with a dedicated protected curator identity outside the repository
and verified it with the application's compiled reader. Only the public pinned
envelope was installed in `internal/links/defaultseeds/internet.json`. The
[approved proposal](../s7-relay-proposal.md) records the exact signer, issuance,
expiry and public-document hash. The 30-day bound and owner-choice rules remain.

A focused real-root smoke confirms fresh installation of all three endpoints and
preserves a disable through shutdown/restart. Existing isolated root fixtures now
make that explicit disable in the real encrypted book before launch, without any
production authority override. API/CLI and single-context browser edit smokes
retain the custom-list assertions and check that the compiled disabled baseline
is untouched. The browser fixture joins with exit zero. No public relay probe,
full gate, browser matrix or soak was run. Product signing and publication holds
remain separate; this source-data approval does not establish product shipment
or the full handover's native/field acceptance.
