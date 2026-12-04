# Published Preview and Remaining Acceptance

Reviewed 2026-12-04 after publication of v0.1.0-preview.4. The objective remains
the complete revision-1.2 U1/B0–B9 handover. This register identifies known
external dependencies; it does not certify that the full handover is complete.
The requirement/evidence boundaries remain in [the audit](handover-audit.md).

## Approved and implemented: the default relay document

The owner explicitly approved the exact list below and local SDK seed-data signing
using a dedicated curator identity on 2026-12-04:

- `wss://nostr.bitcoiner.social`
- `wss://relay.ditto.pub`
- `wss://nos.lol`

The [proposal](s7-relay-proposal.md) records observed retention floors of
8,060 / 8,081 / 8,730 seconds, their original events and actual limits. Future
retention is unknown. Bitcoiner/Ditto have separate real unknown-ID recovery
evidence; NOS does not supply complete retained-set recovery.

Compiled proof verification, owner-choice preservation, expiry handling and
reviewed owner-signed editing are implemented. The compiled document now contains
the actual SDK-signed bundle and dedicated public curator pin. The private key
remains outside the repository. Issuance, expiry and the public document hash are
in [the approved proposal](s7-relay-proposal.md). A fresh-root smoke installs the
three endpoints and preserves an explicit disable across restart. This approval
was followed by explicit authorization to finish release/publication while
deferring testing and acceptance. The clean-source 50fcbc2
unsigned artifacts now include this exact document in all eight binaries;
earlier fd20de4 artifacts predate it.

## Human and environment inputs

| Required input | Why it remains open | Review/procedure |
| --- | --- | --- |
| Two or three different-network lighthouses, including a home public address, and the first signed seed | Explicit human duty in handover §13; local fixture identities are not an operational deployment | Network seed/role controls and the full audit |
| Per-operator two-SIM and different-network NAT/route results | Explicit human duty; local routed topology does not prove ISP/carrier behavior | [Lab scope](../scripts/lab/README.md), GP-5/GP-8 and B5 in the audit |
| A real Mac or actual native offline TLS/DNS result | Current environment is Windows; cross-built macOS binaries do not prove native trust behavior | [ADR-150](adr/150-macos-offline-wss-and-dns.md) |
| Banglish read-aloud corrections | Handover §13 requires a human language review; catalog parity is already checked | Current EN/Banglish app and landing copy |

Release setup is complete for the preview: project self-signed Authenticode and
SDK shelf publisher secrets are configured, main and the release tag are pushed,
and Actions published the signed artifacts and verified download metadata.
Pages now uses main `/docs`. The
[public preview](https://github.com/tanzir71/beacon/releases/tag/v0.1.0-preview.4)
contains 53 assets, eleven SPDX documents and twenty-six Sigstore bundles;
its SDK-signed shelf holds all eleven final platform downloads. CI, nightly fuzz,
memory soak and accessibility workflows remain manually disabled while testing
and acceptance are deferred. The release workflow retains its normal checks for
other tags; only this preview has the explicit acceptance exception.

No further full gate, soak, fuzz, stress or platform/browser matrix is planned
under the current smoke-only instruction. Known timing failures and wider
unverified acceptance remain recorded instead of being promoted to passing.
The Windows scheduling/descendant-join limits remain in
[the native blocker](../BLOCKED-U1-native-package-parallel.md).

## Concrete material already available

- Published preview source is 7fd53b4; the successful release workflow wrote
  exact download metadata to main in ccd047c and verified its live Pages bytes.
  [Release evidence](measurements/release-publication-2026-12-04.json) records
  the actual run and artifact inventory. These are publication proofs, not
  native installation or field acceptance.

- Clean application source 50fcbc2: eight zero-CGO binaries, six archives, four
  Linux packages, one compiled unsigned Windows installer and eleven exact-input
  SPDX documents. The combined twenty-two-file checksum ledger was verified.
  All eight binaries contain the exact approved signed default document. Local
  outputs are `bin/review-50fcbc2-current/`; nothing was published or installed.
- [Earlier fd20de4 runtime smokes](measurements/runtime-smokes-2026-12-04.json):
  actual reviewed Windows binary, four healthy services / real stores, a short 53.36 MiB
  peak/final working-set observation, and one real shipped-module owner-edit
  browser flow. The five-minute result remains unverified. The
  [approved-data smoke record](measurements/approved-defaults-smoke-2026-12-04.json)
  separately verifies current source bootstrap, restart choice, API/CLI and one
  actual browser edit flow.
- The landing has real desktop/phone captures in English/Banglish and both
  themes. Preview feature labels distinguish included code from pending
  acceptance. The generated demo remains explicitly sample data.
- [Live publication receipt](measurements/publication-2026-12-04.json): all
  seventeen checked public files match committed bytes, including landing pages,
  the demo, metadata, both favicon formats and all eight screenshots. The public
  shelf summary confirms the expected SDK publisher and all eleven installers.
- `docs/releases.json` contains the workflow-produced preview metadata, and
  `docs/status.json` identifies the capabilities included in the preview.

Repository issue searches found no open or closed issues supplying additional
field results at this review. Absence of issues is not completion evidence.
