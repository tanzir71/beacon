# ADR-149: Handover Audit and Read-Only Copy Boundaries

Date: 2026-12-04. Status: requirement inventory and focused consistency repairs;
no full-goal or milestone acceptance is asserted.
Scope: full revision 1.2 handover, U1/B0/B9.

`docs/handover-audit.md` now indexes all twelve invariants, eight golden paths,
seven spikes, architecture/interface/landing/distribution requirements and every
section-10 milestone bullet. It distinguishes bounded recorded implementation,
unproven scope, observed missing software and external acceptance. Existing
uncertain or historical results are not silently treated as current complete
proof. The owner's smoke-only policy remains authoritative for current work.

## Concrete remaining implementation work

The current default public-relay WSS transport admits only Windows and Linux.
macOS has no guarded default resolver/trust adapter; its native root verifier
is deliberately refused to avoid unbudgeted issuer/revocation network fetches.
Cross-building a Mac binary is not implementation or runtime proof of that path.
Apple's local/cached-only security-tool options and local DNS configuration APIs
were researched as a possible adapter basis. No unsupported native verifier or
default endpoint was enabled. The audit links the primary sources and records
the unresolved input/process/DNS ownership requirements for implementation.

The exact required I7, I8 host-literal, I11 and I12 test entry-point names are
absent across repository test sources. Existing policy/state/multipath tests do
not automatically close those named contracts. S7 still lacks retention-qualified
defaults and approval. NAT/SIM/physical, broader platform/default-scheduling and
signed release/Pages evidence remain outside the proved scope. The current
empty shipped feature list and null release metadata remain unchanged. Read-only
GitHub requests found remote main still at `4c52a11` and an empty release
collection. Repository metadata reports Pages present; its source configuration
and live content were not verified. The bounded public metadata record is
`docs/measurements/handover-remote-2026-12-04.json`. No remote state was changed.

## Repair a demonstrated focused check failure

`TestShippedProductCopyUsesBeaconIdentifiers` failed on the newly required
read-only input directories, a duplicate snapshot control filename, active
documentation branding and installer smoke fixtures. Repairs preserve the
distinction between source input identifiers and Beacon-owned output:

- Consolidate the earlier installation directory into one private
  `previousProductDirectory` constant; remove unused earlier product/local-name
  defaults because those fields are never imported into Beacon.
- Admit only that exact private constant declaration in the product-copy check.
  The pre-existing manifest-name exception is also restricted to its exact
  private constant declaration, rather than any matching literal in that file.
  No entire product file, code area or output category is newly excluded.
  Existing import smoke checks enforce Beacon-owned labels/config identifiers
  and original-source nonmutation. Raw user source paths retain their meaning.
- Snapshot capture now uses the app owner's manifest classifier with full
  `EqualFold` behavior, preserving the earlier case-alias exclusion while
  avoiding a duplicated compatibility literal in another package.
- Rename the active coexistence ADR and use neutral prior-server terminology
  in active documentation. The native coexistence-only PowerShell fixture moves
  to the already-recognized `scripts/smoke/testdata/` scope; it is not a product
  script or release-archive input. Its product metadata, process, health, task,
  registration, firewall and filesystem assertions remain intact. The updated
  ADR gives its current executable path.
- The separate installer smoke's generic foreign-directory canary uses a
  neutral fixture name. Its preservation checks remain; the actual prior-product
  coexistence fixture still checks the real installation identifiers.

SECURITY.md no longer says implemented development owners are unimplemented.
It states the bounded evidence/current release status, lack of forward secrecy,
hosted-computer key/file access, plain-HTTP phone traffic and independent file
availability. These are current architecture facts, not a broad security or
platform certification.

## Focused evidence

After repairs, selected checks passed:

- product-copy and app-documentation checks: 0.635s;
- real read-only first-run import: 0.203s;
- compatibility manifest diagnostics: 0.052s;
- signed saved-site capture smoke: 0.084s.

Both installer smoke scripts parsed successfully without executing installation,
uninstallation, trust, firewall or startup actions. Existing native installer
evidence is retained with its original scope; no installation was rerun here.
Both landing pages were inspected for SVG/ICO favicon references and the actual
local files exist, including the root ICO fallback. Live favicon/cache behavior
still waits for permitted publication. The current audit does not close the
known Windows default-scheduling blocker or run a broad gate.

No Actions, push, PR, product tag/signing, release, publication or remote config
change. Main remains the local commit target. Next work is the macOS guarded
WSS/DNS adapter, followed by meaningful invariant-contract reconciliation and S7.
