# ADR-154: Purpose-Bound Signed Download Sources

Date: 2026-12-04. Status: source format, approval authority and review interface
implemented with focused smokes. Download-owner migration and I8 remain open.
Scope: U1/B1/B2/B8 and the no-host-literal requirement in handover §11.2.

## Reuse signed introductions with a distinct purpose

The existing update checker and optional runtime catalogue contain fixed HTTPS
destinations. An unsigned configuration file or a broad source-check exception
would leave the written rule unmet. Existing peer/WSS introductions also must
not implicitly authorize an executable download. Version 4 therefore adds a
resource-only manifest to the existing signed seed system. It cannot contain
peer entries, WSS endpoints or reach assertions; versions 1–3 reject resources.
Omitted fields preserve older canonical signed encodings.

Each resource binds a purpose, name, exact HTTPS URL, maximum downloaded bytes
and up to three exact redirect URLs. A runtime resource additionally binds
version, OS, architecture and a lowercase 32-byte SHA-256 checksum. It cannot
claim release-link authority. An update resource is Beacon metadata only, has
the existing 64 KiB response ceiling and binds a non-root HTTPS release-link
prefix. It cannot carry runtime identity or checksum fields. Resource identities
and redirect URLs are sorted and unique before signing, using cloned slices.
URL validation shares the existing bounded canonical grammar and refuses
credentials, query secrets, fragments, percent aliases and ambiguous paths.

The unchanged SDK event construction signs all fields; no cryptography or
runtime dependency is added. Existing 32 KiB bundle, 32-entry, eight-list,
eight-signer and 30-day lifetime bounds still apply. Runtime resources have a
separate finite 1 GiB artifact ceiling; that does not enlarge any network budget.
Lists remain private in the encrypted address book and require exact reviewed
digest approval. Existing rollback protection and list identity are retained.

`ResourceSeedRoutes` exposes inspection copies backed by sealed canonical data
and current approval epochs. Authorization rechecks every resource field, SDK
proof, expiry, digest and current local approval. Disabling, replacing or closing
the source cancels its lease. Reading/importing these sources does not change
update settings, install a runtime or perform public I/O. This is source
authority only; the downloader must still acquire shared transport permission.

## Review before trust

The existing operator API/CLI can sign, review, import, export and disable these
lists. Both the source and shipped lazy review module display purpose, runtime
version/platform, exact source/redirect URLs, checksum, release-link prefix and
byte ceiling as text. No reviewed destination becomes a navigation link. English
and Banglish confirmation copy now includes download sources and explains that
the download action is separate. The same signer evidence, expiry and explicit
unchecked approval apply. No source is silently imported or shipped as a default.

## Focused evidence and remaining work

`TestResourceSeedAuthoritySmoke` verifies real SDK signatures, altered-checksum
failure, exact digest approval, private persistent storage, sealed metadata,
source-disable lease cancellation, restart and expiry. It confirms resources
produce no peer/WSS routes. `TestResourceSeedPurposeBoundarySmoke` rejects
cross-version/purpose confusion, invalid URLs, missing digests/limits and
duplicates. These and the existing version-1/WSS authority smokes passed in
0.173s. The selected catalog/argument checks passed in 0.041s.

`TestResourceSeedOperatorReviewSmoke` runs a real command-owned application and
exercises operator signing, review, unconfirmed-import refusal, exact approval,
export of the same signed digest and disable (0.281s). The Node DOM smoke in
`scripts/smoke/resource-seeds.cjs` executes both complete source and shipped
modules, renders every security-relevant binding and checks malformed/mixed
reviews and existing relay review compatibility. It uses no browser or sockets.

Fixed update/runtime destinations still need migration to guarded resource
requests with shared DNS/TLS, connection/destination/retry and byte ownership.
Redirects, response size, body reads and source revocation must remain bound to
the reviewed artifact; installation must still verify its pinned checksum and
preserve atomic staging. That implementation and the substantive
`TestNoHostLiteralsOutsideSeedLists` contract remain next. No host-rule exception,
approved default source, shipped feature or full-handover completion is claimed.
Only focused smokes were run; standing remote/publication holds remain active.
