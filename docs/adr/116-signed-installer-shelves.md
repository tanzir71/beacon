# ADR-116: Signed Installer Shelves

Date: 2026-12-03. Status: runtime/CLI/Join implemented with focused smoke checks.
Release shelf production is complete in the published preview; real
signed-installer field acceptance remains deferred. See ADR-167 and the
[release record](../measurements/release-publication-2026-12-04.json).

A shelf is an inert tar containing a canonical signed manifest followed by exact
release artifact names. The existing SDK signs kind 30079 with the sole domain
tag `beacon/installer-shelf/v1`. Its content binds format version, release version,
the complete original SHA-256 checksum file, each supported artifact's name,
platform, architecture, size, whole-file SHA-256 and 256 KiB chunk SHA-256 values.
SDK event ID/signature checks and canonical re-encoding reject ambiguous/unknown
manifest fields. Signer approval is an explicit local import parameter, never
inferred from the archive itself. No new crypto library or primitive is added.

Pack reads the checksum file and every supported installer for the exact selected
release, checks their whole-file digests, signs the manifest, then rechecks chunks
and whole files while streaming the archive. Windows zip/exe, Linux tar.gz/deb/rpm
and macOS tar.gz artifacts use the existing release naming convention. Missing
platform artifacts named in the checksums cannot be silently omitted. Names are
flat portable ASCII; tar entries must match the authenticated list/order/size.
Import refuses links, extra entries, missing/truncated/tampered bytes and hidden
trailing nonzero content. Neither operation executes or installs any file.

Installer archives are a separate public-artifact cache, not messages or saved
sites. Bounds are 32 files, 128 MiB per artifact, 512 MiB content, 256 KiB manifest
and 64 KiB checksum text. The archive adds bounded framing only. One selected
shelf and one staging shelf may coexist. Network serving has four slots and one
256 KiB verified chunk buffer per slot. These new release-file bounds do not
change the original event/site/archive/socket/request/traffic limits. The chosen
sizes accommodate several platform installers without loading them into RAM.

The existing Root-owned offline job provides pack/import/clear admission, status,
cancellation and joined shutdown. It stays one of four services. Pack stages
beside the guarded output for same-filesystem exclusive publication on removable
drives. Existing files cannot be replaced, output cannot be inside its source
directory or a configured site, and configuration changes retain destination
protection until work joins. Constructors and empty default startup create no
cache, network work or download link.

Import fully verifies into a protected private directory before atomically
selecting it. The installation's existing SDK self-encryption binds the persisted
directory/manifest/signer choice. Startup revalidates all selected bytes; a bad
selection or wrong owner cannot be repaired implicitly by import. Explicit Clear
can discard the public cache. Replacement/clear cancels and joins readers before
closing/removing the old tree; bounded cleanup removes only owned abandoned
workspaces. Failed verification leaves the selected shelf intact. Read failures
withdraw its metadata, and each streamed chunk is checked before it is written.

Join shows available installers, full filenames/version, signer, SHA-256 values
and signed file list in English/Banglish. Downloads use the existing phone
LAN/Host checks and UI invocation scope, including when no phone session is
joined. Their bounded streaming/range owner has a ten-minute total deadline and
five-second per-write deadlines; ordinary phone API deadlines are unchanged.
They allow GET/HEAD, one range, no external fetch, no inline execution and no
operator/PIN authority. These public artifacts include no identity key, message
or private address book. The shelf signature identifies its publisher; it does
not substitute for release provenance, platform signing or independent checksum
approval. No official release trust is invented.

`beacon bundle shelf pack SOURCE OUTPUT --version VERSION --checksums NAME`,
`import ARCHIVE --signer PUBLIC_KEY`, `list` and `clear` use the local operator
boundary. Pack/import/clear return a job ID; existing bundle status/cancel applies.
The lazy Network offline panel recognizes these operations and displays their
own status without claiming an encrypted message export/import. Phone metadata
and downloads stay separate from the private operator shelf/status API.

Focused core smoke passed wrong-signer/tampered archive refusal, three platforms,
restart and a range crossing chunk boundaries (0.171s). Actual application/CLI
smoke passed pack/import, restart, private metadata refusal, Join links, exact
SHA-256 fixture bytes and clear revocation (0.766s). Catalog parity passed
(0.050s). Browser smoke passed the current shelf job in Network, Join at 390px,
visible signer/checksum controls, a real download and no outside request; the
render was inspected. Fixtures are inert bytes, not real installers. Actual
release shelf packing/signing, every-platform installation, USB/native-device
field proof and full B7/B9 acceptance remain open. No full gate, broad matrix,
push, Actions, tag, release or publication ran.
