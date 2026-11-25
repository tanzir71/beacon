# ADR-025: Tag Planning And Publication Order

Status: accepted for local workflow implementation, 2026-11-25. No permission
to execute a workflow, push, create a product tag or publish a release is implied.

Section 10 requires milestone prereleases for their milestone tags; section 12
requires a tag-only release workflow. The existing v-only workflow could not
build b0-complete. Every builder must use the same version, and draft URLs must
not appear on the public landing page.

`scripts/releaseplan` validates a tag and emits one JSON build plan:

- u1-complete builds 0.0.1-u1, Windows numeric version 0.0.1.0.
- bN-complete, N=0..9, builds 0.(N+1).0-bN with the corresponding four-part
  Windows numeric version. These are always prereleases.
- v-prefixed semantic tags retain their semantic version. Major-zero and
  prerelease versions are prereleases; stable versions starting at 1 are full
  releases. Numeric components fit the Windows installer's 16-bit fields.

These mappings are build identifiers, not claims that a milestone is complete.
The tag remains the real GitHub release tag and is recorded in its landing
metadata. Malformed tags, leading zeroes, newlines and versions that cannot be
represented consistently are refused before any artifact upload.

The release workflow first runs the full gate on Windows and Linux, then
produces this shared plan.
Semantic tags use GoReleaser's normal validated packaging path with
[publishing disabled](https://www.goreleaser.com/getting-started/quick-start/).
Milestones use its documented
[snapshot packaging mode](https://goreleaser.com/customization/publish/snapshots/)
with the explicit planned version; artifacts are uploaded to a draft for the
actual milestone tag. Snapshot mode does not replace the full gate. Windows
builds and Inno Setup consume the exact same plan. No synthetic product tag is
created to satisfy GoReleaser.

Releases are serialized so one release cannot overwrite another's shared
checksums or metadata. The final publication path must keep uploads/signatures
ahead of promotion, prove anonymous asset access, use the strict metadata
producer, commit the exact generated file and verify its published bytes.
An empty draft alone is not a completed publication.

[GitHub documents](https://docs.github.com/en/actions/concepts/security/github_token)
that GITHUB_TOKEN pushes do not automatically cause a Pages build. Therefore
metadata publication must explicitly request a Pages build and verify the
metadata commit and live JSON, using the existing main / Pages source.
The [Pages build API](https://docs.github.com/en/rest/pages/pages#request-a-github-pages-build)
supports an explicit request with Pages write permission. This neither changes
the publishing source nor authorizes running it during the current hold.

ADR-028 supersedes the source-path assumption above: the current helper requires
main /docs and reads releases.json at the published site root. No remote source
was changed under the publication hold.

## Publication helper and final workflow job

`scripts/releasepublish` implements the final sequence using compiled
scripts/releases and scripts/releaseplan helpers, Git, the authenticated gh CLI
and an independent anonymous HTTPS client. It requires the runner's repository,
server, tag, source SHA and temporary directory. A clean tagged checkout and
HTTPS origin must identify that same repository. The repository must be public,
and its existing public Pages source must be main /.

The helper downloads the draft artifacts with authentication and runs the
offline producer's output-free preflight before promoting the release. The
planned prerelease/latest flags are explicit. It re-reads the public record,
hashes anonymous artifact downloads, re-reads the record again to detect asset
replacement and compares the two complete generated documents. Anonymous
requests have no token, cookie or Referer; redirects remain HTTPS and are limited
to three, response sizes are bounded and requests have deadlines.

Only these verified bytes may replace docs/releases.json in a temporary main
worktree. The helper commits that one file and compares the exact Git blob before
an ordinary push; it never force-pushes. Reruns of the current release skip an
identical committed document, including when CRLF checkout normalization initially
reports a worktree change. Replacing another release requires proof that the new
publication timestamp is later, preventing an older tag retry from reverting
newer landing metadata. Missing or malformed existing metadata fails closed.

After pushing, the helper explicitly requests a Pages build, waits at most five
minutes for the exact metadata commit to report built, then anonymously downloads
and byte-compares the live JSON. A stale build, failed build, stale public file,
bad digest, unexpected source, incomplete promotion or rejected push is a failed
publication. The source checkout remains intact and owned temporary worktrees
are removed even on failure. Command diagnostics omit stdout/arguments so runner
credentials are not echoed.

GitHub release promotion and a Git/Pages update are separate transactions. If
anonymous proof or metadata publication fails after promotion, the release can
already be public. The previous metadata is preserved until the verified push;
the job must fail and must not describe the whole publication as successful.
If Pages fails after the push, the metadata commit remains for a verified rerun.
No silent rollback or invented successful result bridges these boundaries.

Tests compile both real helpers, commit/push through disposable local Git
repositories and use fake GitHub API/download boundaries. They cover successful
publication, replacement, identical reruns, a real non-fast-forward rejection,
bad draft/anonymous bytes, intervening asset replacement, older-release retries,
source validation, failed/mismatched Pages builds and stale public JSON. Separate
TLS-server tests exercise anonymous headers, redirect restrictions, response
bounds and cancellation. These are offline proofs, not evidence of a real GitHub
release or Pages publication.

The final publish job depends on Windows finalization and the shared validated
plan. It builds both local helpers under RUNNER_TEMP, retaining a clean source
checkout, and invokes releasepublish with contents and Pages write permissions.
Failed builders, signing, installer checks or provenance steps prevent that job
from starting. This is local workflow implementation, not permission to run it
or proof of a real GitHub/Pages publication. Installer shelves and all milestone
acceptance proofs remain separate unfinished work.

## Draft creation, guards and reruns

`scripts/releasedraft` uses the GitHub CLI's documented
[paginated, slurped REST output](https://cli.github.com/manual/gh_api) to inspect
every release page. A successful complete list must prove the tag absent before
--create can create a draft with explicit prerelease, not-latest and verify-tag
options. Creation is rechecked. An existing matching draft is reused, preserving
notes and allowing artifact replacement on a draft rerun. A public release,
missing/duplicate/unknown state, malformed or oversized listing, authentication
error or network error is a failure; none becomes an invented absence.

The archive job creates/proves that draft before packaging. GoReleaser never
uploads release assets itself; both semantic and milestone artifacts use the
same explicit guarded upload. Another guard runs immediately before the Sigstore
bundle upload. The shared plan controls prerelease state, including major-zero
semantic versions, so GoReleaser defaults cannot silently change it. Windows
already checks draft state before processing and its final replacement upload.
The workflow remains serialized. Guards are read-before-write checks; GitHub
does not provide an atomic draft-only asset-upload operation.

Unit tests exercise all pages, creation postconditions, draft reruns, public and
unknown states, bad input, output bounds and command failures. An isolated
integration fixture executes the actual Bash workflow bodies with real compiled
Go helpers and GoReleaser packaging; GitHub and signing commands are replaced by
fixtures. It proves guarded creation/upload order, complete file arguments,
draft rerun behavior and refusal after publication/API failure. These fixtures
perform no real GitHub or Sigstore mutation.

## Final Windows archive bytes

`scripts/releasewindows` verifies every original checksums.txt entry against a
regular downloaded file, including both Windows ZIPs and their original SBOMs.
It accepts only the expected wrapper directory, beacon.exe, beacon-cli.exe,
LICENSE and README.md. Duplicate paths, traversal, symlinks, extra executables,
missing files and oversized entries fail before signing. The signer receives
four absolute EXE paths in a bounded JSON manifest, with its password inherited
from SIGNING_PASSWORD. The existing signtool/project-certificate verification
remains the cryptographic signing boundary; no replacement signing algorithm is
implemented.

Both GUI and CLI executables in both architectures are signed before repacking.
The original archive names, layout and document bytes are retained, and signer
sidecars are omitted. Syft regenerates each ZIP's SPDX document after repacking,
with file metadata enabled and update checks disabled. New ZIP/SBOM hashes
replace their original checksum rows. An isolated output directory is promoted
only when all these steps succeed; original downloads and existing final output
are never overwritten on failure.

The Windows workflow consumes the signed amd64 archive's exact EXE bytes for
Inno Setup, rather than independently rebuilding installer inputs. After the
installer checks, its new EXE/SBOM rows replace any previous rows in the final
checksum map, so draft reruns cannot append duplicates. The two ZIPs, their two
regenerated SBOMs, installer, installer SBOM and final checksum file receive
fresh Sigstore bundles and provenance. Only that final checksum file is uploaded.
Windows processing and the final replacement upload both require an existing
draft; a published or unknown release state fails closed.

Offline tests exercise extraction, signing inputs, signed-byte propagation,
unchanged documents, actual workflow checksum/signature/upload blocks and public
release refusal. The workflow block tests replace external tools with fixtures;
they prove invocation/inventory and failure behavior, not signing validity.
The separate isolated packaging check uses actual GoReleaser 2.20.3 archives
and Syft 1.51.1: both regenerated SPDX documents contain the modified hashes for
all four fixture EXEs, all twenty checksum entries match, and installer source
matches its ZIP. A fixture signer appends an explicit test marker. No certificate
or trust store is accessed, and no real Authenticode/Sigstore proof is claimed.
