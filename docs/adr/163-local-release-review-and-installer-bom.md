# ADR-163: Assemble Current Review Artifacts and Catalog the Installer Payload

Date: 2026-12-04. Status: current unsigned local artifacts assembled; installer
SBOM producer repaired and smoke checked. Product signing, attestations, signed
shelves, publication and broader native/field acceptance remain open.
Scope: U1/B0/B9, with a later existing-event S7 observation.

Follow-up ADR-164 implements actual archive/package payload inventories and file
bindings, integrates the shared producer, and records successful local packaging.
The original limitations/evidence below describe this checkpoint's initial state.

## Concrete local review material

The application source at `94cad4d4129a182f4f54a6ab66995429f3d69a10` produced eight
zero-CGO executables: Linux and macOS amd64/arm64, plus Windows GUI and CLI for both
architectures. Actual Go build information confirms every target, zero-CGO setting,
source revision and clean application source state. The native Windows CLI version
command returned `beacon 0.0.0-review.94cad4d` with that full revision.

The pinned GoReleaser v2.20.3 snapshot assembled six archives, four Linux packages,
ten initial SPDX documents and checksums. Both macOS bundles completed the real
post-build hook. Inno Setup compiled the actual Windows amd64 definition and actual
GUI/CLI payload into an unsigned 25,866,974-byte review installer. Its existing
administrative/per-user-area warning is retained; no new install, trust, firewall,
startup registration or desktop/native acceptance is inferred from compilation.

The local review is under `bin/review-94cad4d-complete-sdk/`. Its `review.json` and
combined `checksums.txt` bind 22 selected public files: eleven artifacts and eleven
SPDX documents. All twenty GoReleaser checksums were independently rehashed, then
the installer and repaired installer SBOM were added to the review ledger. Windows
payloads/installer report NotSigned. Product credentials, signing and attestation
commands were not used. The application binaries predate only this development
SBOM/workflow/documentation change; the report preserves their exact source stamp.
Compiled files remain ignored local review material rather than committed binaries.

The public [review inventory](../measurements/release-review-2026-12-04.json)
contains names, sizes, SHA-256 values and build facts, with no private cache paths.
It is not landing release metadata. Real release checksums and SBOMs must be
regenerated after platform signing changes executable/archive bytes.

## Repair the local SDK without changing the application

The first all-target build failed in Linux arm64 standard-library code with
undefined syscall trap constants. Inspection found that the existing local SDK
lacked `internal/syscall/unix/sysnum_linux_generic.go`; the official
[Go 1.27.4 source](https://github.com/golang/go/blob/go1.27.4/src/internal/syscall/unix/sysnum_linux_generic.go)
contains the required arm64 definitions. A complete SDK of the same version was
downloaded to an isolated tool directory and checked against the
[official Go download metadata](https://go.dev/dl/?mode=json&include=all).
The Windows amd64 SDK archive SHA-256 is
`178ab98950ac69ab25069307dc6ade79f3816e414cce95b4da166a115cde1e7e`.
The original SDK was left intact. The complete SDK's real all-target snapshot
packaging succeeded in 1m34s, with build parallelism two. No source constants,
module versions, target coverage or toolchain version were patched to bypass the
failure. The independent Windows default-scheduling acceptance blocker remains open.

Syft v1.51.1 likewise came from its [pinned upstream release](https://github.com/anchore/syft/releases/tag/v1.51.1),
with its Windows archive checked against upstream checksums:
`5e4bc3e6b6344b4625de0f7aa5351aaa72856d11d78462972de0a101ee2c1c8f`.

## The old installer SBOM described the wrapper

The exact existing workflow command scanned the compiled Inno executable. Its
SPDX document contained two wrapper/source packages and no embedded Go modules.
Creating a valid JSON/SPDX header therefore did not inventory the software being
installed. A payload-directory scan found 283 packages, but also exposed collector
placeholder SHA-1 values and temporary Windows paths in file metadata.

The new development command `scripts/installerbom` selects the exact two Inno
payload executables, repository README/license and compiled installer. It copies
only these five bounded regular files into a fresh owned staging directory. The
executables must be actual zero-CGO Windows amd64 Beacon builds. Their embedded
Go build information supplies the required dependency names; the collected SPDX
must include every one from both executables. A wrapper-only document fails.

The pinned collector scans those inputs with an explicit installer source name
and version. App-update checking is disabled; no enrichment flag is enabled by
the helper. It preserves the package/dependency metadata, removes only its owned
staging prefixes and directory pseudo-file, and emits exactly the five selected
file records with actual SHA-1 and SHA-256 values computed while copying bytes.
SHA-1 exists for SPDX compatibility; SHA-256 accompanies every input. Unknown or
duplicate files/identifiers, omitted modules, oversized documents and unsupported
complete-package file-analysis claims fail closed. The module/build-input record
does not claim a complete extracted Inno installation or silently recompute a
different package verification code.

The output is bounded to 32 MiB and published by an exclusive same-volume link.
Existing output cannot be replaced. Collector output is outside its scanned input
directory; fresh temporary inputs are removed only inside their verified owned
parent. No signing credential is copied or read. The workflow calls this producer
before its existing installer checksum/signature/attestation steps, retaining
the final artifact inventory and publication order.

The real final installer document has 283 packages and five independently checked
SHA-256 input bindings, with no owned temporary paths or placeholder file digests.
The selected wrapper/module/file-boundary smoke passed in 0.020s. The existing
workflow signing-inventory smoke passed in 0.033s. The actual producer, native CLI
version and all-file checksum inspection are the other focused checks. No full
gate, platform execution matrix or unchanged timing retry was run.

## Remaining scope

Original archive/package SBOMs retain collector file-digest/coverage limitations:
archive file records can have placeholder SHA-1 values and Windows temporary
paths; Linux package documents describe container package metadata, while their
matching archive documents carry embedded Go dependency inventories. The repaired
installer producer does not silently upgrade those other documents. Normalize
and validate the remaining final-release SBOM inputs before claiming full release
file-level integrity. Original outer SHA-256 artifact/document checksums do verify.

Unsigned review material does not close signed release, provenance/Sigstore,
installer shelf, native macOS/Linux installation, administrative Windows lifecycle,
physical whole-wire or field requirements. Release metadata and shipped ledgers
remain unchanged, and all publication/remote holds remain active.

While preparing these artifacts, existing Bitcoiner and Ditto test events were
independently retrievable at conservative ages of 3,144 and 3,143 seconds. Their
[later observation history](../measurements/s7-compatible-retention-later-2026-12-04.json)
retains prior failures and complete-store recoveries. The short revisit used
18,848 guarded socket bytes and joined with zero pending/waiting/active owners.
No event was republished. These remain observed points, not future retention
guarantees. The concrete three-relay proposal still needs §13 approval and actual
signed editable default implementation.
