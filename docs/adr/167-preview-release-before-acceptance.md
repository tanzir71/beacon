# ADR-167: Owner-authorized preview release before acceptance

Date: 2026-12-04. The owner requested: "finish release and publication work,
testing and acceptance we'll do later". This lifts the previous holds on the
necessary source push, tag, Actions, project signing, Pages configuration and
publication. Local main commits and no PR remain the workflow.

Publish `v0.1.0-preview.4` as a prerelease, without milestone-complete tags or a
stable 1.0 claim. The tag-only workflow retains its normal checks for other tags;
this exact preview skips the full gate/lint and installer lifecycle/fresh-machine
acceptance. Existing assertions are unchanged. The release notes disclose the
deferred scope. Integrity, SDK signing, Authenticode, Sigstore, provenance,
checksum/metadata binding and anonymous publication proof remain necessary to
create the requested release.

The maintained setup script creates the project's self-signed Windows signing
identity and stores its PFX/password as encrypted GitHub Actions secrets. A
separate protected SDK shelf publisher is retained outside the repository; its
secret is also stored in GitHub, with only its public key published. No private
key or secret value is committed or printed. Self-signing does not provide public
CA trust or remove SmartScreen warnings.

`scripts/installershelf` uses the runtime's existing strict SDK shelf packer on
the final signed Windows ZIPs/installer and unchanged Linux/macOS artifacts.
It does not execute installers. The shelf binds the final release checksum text,
all eleven supported payloads and their chunk hashes. It is published alongside
its public SDK summary, separate checksum, Sigstore bundles and provenance.
The runtime now recognizes the actual hyphenated Inno installer name as well as
the existing archive naming profile; version matching and bounds remain strict.

The existing Pages source is changed from main `/` to main `/docs`, as required
by the generated landing/demo tree and publication helper. Publication must prove
the actual public download metadata and live bytes. Deferred acceptance remains
open after publication and is not converted into a passing result.

## Published result

The successful tag-only workflow published v0.1.0-preview.4 from source 7fd53b4.
It produced 53 assets, eleven SPDX documents, twenty-six Sigstore bundles and
the 222,468,096-byte SDK-signed shelf of all eleven platform downloads. Windows
signing and all publication integrity steps passed; acceptance steps were skipped
as requested. The workflow committed verified metadata in ccd047c and proved its
live main /docs bytes. The actual run and inventory are in
[the release record](../measurements/release-publication-2026-12-04.json).

The real GitHub draft boundary required two corrections: resolve REST records by
their draft-aware ID, and allow opaque draft URL aliases only for output-free
preflight. The same actual downloaded draft artifacts pass that preflight.
Published records still require canonical tag URLs. Future test fixtures retain
all prior refusal assertions and cover the newly observed draft form; no full
test suite was run for this release.
