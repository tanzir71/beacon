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
Semantic tags use GoReleaser's normal release path. Milestones use its documented
[snapshot packaging mode](https://goreleaser.com/customization/publish/snapshots/)
with the explicit planned version; artifacts are uploaded to a draft for the
actual milestone tag. Snapshot mode does not replace the full gate. Windows
builds and Inno Setup consume the exact same plan. No synthetic product tag is
created to satisfy GoReleaser.

Releases are serialized so one release cannot overwrite another's shared
checksums or metadata. The final publication path must keep uploads/signatures
ahead of promotion, prove anonymous asset access, use the strict metadata
producer, commit the exact generated file and verify its published bytes.
Current draft creation is not itself a completed publication implementation.

[GitHub documents](https://docs.github.com/en/actions/concepts/security/github_token)
that GITHUB_TOKEN pushes do not automatically cause a Pages build. Therefore
metadata publication must explicitly request a Pages build and verify the
metadata commit and live JSON, using the existing main / Pages source.
The [Pages build API](https://docs.github.com/en/rest/pages/pages#request-a-github-pages-build)
supports an explicit request with Pages write permission. This neither changes
the publishing source nor authorizes running it during the current hold.
