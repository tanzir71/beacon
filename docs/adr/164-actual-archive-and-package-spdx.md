# ADR-164: Bind Archive and Package SPDX to Actual Payloads

Current-source follow-up, 2026-12-04 / iteration 172: the maintained local snapshot
was rebuilt from clean application source `fd20de4328b83a712cda947f26e5e5c13f1ba028`
as `0.0.0-review.fd20de4`, including ADR-165 relay controls, ADR-166 shutdown
reservation ownership and ADR-167 installer cleanup. The final snapshot took
118.84 seconds and produced eight zero-CGO binaries, six archives, four Linux
packages and ten actual-input SPDX documents. Independent reads verified all
twenty checksum entries, twelve packaged executable hashes, every executable's
embedded dependency names in its document, and all eight clean VCS revisions /
OS / architecture / CGO settings. The Windows CLI version smoke matched exactly.

The real unsigned Inno installer compiled from these actual Windows payloads in
30.54 seconds (25,891,607 bytes); the actual packaged maintenance entry also
passed. Its document contains 283 packages and five exact hashed inputs, with
both executable hashes matching the reviewed archive binaries. The combined
local ledger has twenty-two verified entries and eleven SPDX documents. The
[current public measurement](../measurements/release-review-current-2026-12-04.json)
records all hashes, build/source facts and explicit limits. Local output is
`bin/review-fd20de4-current/`; it is not published. The earlier 6b748b3 local
snapshot preceded the installer correction and is not the current review.

Signing/publication/announcement and pre-build test hooks were skipped. No
installer was executed, and no signing step, OS policy change, attestation,
tag, workflow execution or remote publication occurred. Other-target builds do
not establish native execution. The compiled relay document remains the empty
development placeholder pending §13 approval. Neither artifact sizes nor these
focused checks establish RSS, battery/physical-wire, native/field or full handover
acceptance.

Date: 2026-12-04. Status: shared producer, release integration and local artifact
checks implemented. Signing, attestation, release shelves, publication and broader
native/field requirements remain open. Scope: U1/B0/B9, focused smokes only.

## Result and reason

All ten existing review archives/packages now have SPDX documents containing
their actual payload files, embedded Go module inventories and real file hashes.
The original Debian/RPM documents contained two package/source metadata records;
the actual-payload documents contain 138 packages for amd64 and 137 for arm64.
Windows archives retain both executables' inventories; macOS documents include
their real application bundle resources. Placeholder file digests and private
collector paths are removed, rather than inferred from a valid SPDX header.

The [public measurement](../measurements/release-bom-review-2026-12-04.json)
records each original/new package count, file count, container SHA-256, document
SHA-256 and independently checked packaged executable bindings. It covers ten
normalized documents, twelve executable bindings and the combined 22-file review
ledger with ADR-163's installer/document. Application payloads remain exactly the
source-94cad4d bytes recorded in the preceding review.

A separate real GoReleaser v2.20.3 snapshot exercised the maintained configuration
with the new producer on PATH. It assembled six archives, four Linux packages,
ten complete SPDX documents and twenty verified checksums in 1m4s. The macOS
post-build hooks ran normally. This integration snapshot uses
`0.0.0-review.fc7556d`; its worktree contained the producer changes, which the
measurement explicitly records. The local output is `bin/review-fc7556d-bom/`.
No clean-source, signing, attestation or public-release claim is made from it.

## One shared development-only model

`scripts/internal/releasebom` now owns the installer producer's existing bounded
copy/hash, embedded-module checks, SPDX normalization, collector lifetime and
exclusive output publication. `installerbom` retains its exact five-input profile.
The shared layer adds known parent-directory handling for nested real payloads;
it never turns unknown files into trusted inputs. Every selected file receives
actual SHA-1 and SHA-256 values, and every required embedded module name must be
present. Unsupported complete-package verification-code claims remain rejected.
No shipped application service imports this development package.

`scripts/artifactbom` selects a strict profile from the planned version/platform
and archive name. It accepts only the existing Windows ZIP, Linux/macOS gzip-tar,
and Linux Debian/RPM release formats. Expected binaries, README/license, macOS
plist/icon and Linux desktop/icon files come from the actual container. Executable
build information must identify Beacon, zero CGO and the declared OS/architecture.
The original container is also a separately hashed SPDX file subject. Debian
container members are bound independently before its installed payload is read.

Libarchive provides the existing format parser. Windows uses its system `tar.exe`;
the Linux archive workflow installs `libarchive-tools` and uses `bsdtar`. The tool
lists plain/verbose inventories, rejects nonportable/traversing names, duplicate
portable paths, links, special entries and unexpected payload files/directories.
It reads each selected file with `-xOf ... -- MEMBER` to stdout. The archive tool
never extracts to a filesystem directory. Only the producer writes validated
relative paths under its fresh owned stage. This avoids giving container names
filesystem authority and avoids introducing another application archive parser.

Limits remain development-only: 128 MiB per source/member, 256 MiB total installed
payload, 64 listed members and 32 MiB output document. Tool logs are bounded and
the CLI has a two-minute owner lifetime. Existing source/output directories are
preserved; output must be new and is linked exclusively after a synced complete
write. Shutdown joins tools before deleting only the newly owned direct staging
child. No application transfer, archive, byte or connection limit changed.

Example with the pinned collector and libarchive reader available locally:

```text
go run ./scripts/artifactbom --artifact ARTIFACT --output NEW_SPDX_FILE --version PLANNED_VERSION --syft SYFT_EXECUTABLE
```

The optional `--archive-tool` selects the local libarchive executable. It is a
trusted development-tool path, not an application setting or network endpoint.

## Connect each final byte stream to its producer

Both GoReleaser archive/package SBOM entries invoke `beacon-artifactbom`. The
archive job builds it from the selected source before packaging and puts it on
PATH alongside pinned Syft. The Windows job builds the same producer before
archive finalization. `releasewindows` invokes it only after signed executables
have been repacked, then retains its existing final checksum and atomic artifact
publication behavior. The signing fixture still verifies both architectures,
post-sign archive bytes and unchanged non-Windows checksums; it does not substitute
mock signatures for product signing evidence.

The installer workflow now generates into a fresh staged SPDX path, validates it,
then replaces the canonical draft output. This preserves the producer's refusal
to overwrite and restores the workflow's existing rerun-safe checksum contract.
The checksum/upload fixture replaces only external tools with explicit argument
checks. Its actual workflow bodies still assert fifteen final files/seven bundles
and refuse uploads to an already-public release. No remote job was executed.

## Focused evidence

Selected traversal/link reader and existing installer normalization smokes passed
in 0.141s/0.023s. The actual shared installer producer also retained 283 packages
and its five hashed inputs. The signed-byte finalizer/checksum-rerun selection passed in
0.782s; the final-inventory/public-release-refusal fixture passed in 1.606s. Existing
configuration/signing inventory checks passed in 0.059s. The maintained config
also passed the real pinned GoReleaser check before successful local snapshot
packaging. No full gate, fuzz/stress loop or native platform matrix ran.

The ten source-94cad4d documents were separately inspected for actual container
bindings, both nonplaceholder digest algorithms on every file, absence of private
staging paths, and executable hashes equal to the actual corresponding build
outputs. The new configuration's twenty file checksums and ten generated SPDX
headers/digest inventories also verified. Local measurements are Windows-hosted;
Linux CI setup is implemented but has not been executed remotely under the hold.

This closes ADR-163's concrete archive/package SBOM gap for the observed profiles.
It does not establish product signing, provenance/Sigstore, installed release
shelves, native administrative/platform lifecycle, whole-wire idle, field routing
or publication requirements. No default relay, release metadata or shipped ledger
changed. The full handover remains active and commits remain local on main.
