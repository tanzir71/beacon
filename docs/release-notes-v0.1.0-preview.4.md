# Blackout Beacon 0.1.0-preview.4

This is a development preview. The owner requested release and publication now,
with testing and acceptance deferred. It does not certify U1/B0–B9 completion,
native platform acceptance, carrier/NAT behavior, physical battery/traffic budgets
or the outstanding human field checks.

The preview includes the current four-service application: people and identity,
private messages, optional internet delivery, phone joining, signed introductions,
lighthouses, peer sites, saved copies, offline bundles, installer shelves, Safety
and squares. The SDK-signed Bitcoiner/Ditto/NOS default document is included;
existing owner list choices are preserved. This document expires on
2027-01-03 at 06:55:35 UTC. Owners can review and edit their relay lists.

Downloads include Windows amd64/arm64 ZIPs, Linux amd64/arm64 archives and packages,
macOS amd64/arm64 app archives, and a Windows amd64 installer. SHA-256 checksums,
SPDX SBOMs, GitHub provenance attestations and Sigstore bundles accompany them.
Windows executables and the installer use the project's self-signed Authenticode
certificate; this does not establish public CA trust or SmartScreen reputation.
The certificate thumbprint is `82BBBA49C806E8FB4288B6C178D1F79E6FF18F59`
(`CN=Beacon Open Source Project`). It is distinct from the SDK shelf publisher.
Check the checksum before installing. Windows may show an unknown-publisher or
SmartScreen warning; proceed only if you trust this preview and its provenance.
The macOS app archives are not Apple-notarized; native macOS acceptance is pending.

The `beacon_0.1.0-preview.4_installers.beacon-shelf` asset contains the exact final
platform installers for offline redistribution. Its SDK publisher public key is
`36cc26fb4e8d70a61b8974310b8ad27cec8100c769b340d4e27d15b1d9a638fa`.
Review that key explicitly when importing a shelf; the shelf signature does not
replace platform signing or independent release checksum verification.

Existing focused local smokes are recorded in the repository. This release skips
the full gate, broad platform/browser tests, installer lifecycle and fresh-machine
acceptance for this preview only. Artifact integrity and signing checks remain
part of publication.
