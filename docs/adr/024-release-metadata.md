# ADR-024: Release Metadata And Download Choices

Status: accepted for the B0 landing reader, 2026-11-25. Artifact production,
workflow publication and actual release availability remain separate proofs.

Handover section 9.3 requires a same-origin docs/releases.json file, GitHub
Release assets, visible checksums, a platform-specific primary action and a
phone share action. An absent release must never produce invented binary links.
The owner's configured Pages source is main /; retain that project layout.

The checked-in metadata is JSON null until an actual release is available.
The static/no-JavaScript page starts with disabled Coming soon download controls
and no artifact links. The browser reads docs/releases.json relative to its
project root, with credentials omitted, no Referer, no cache and no redirects.
The request/body read has a 3-second deadline and a 128 KiB byte limit. There is
no view-time GitHub API call, artifact probe or alternate metadata endpoint.

A populated file has this shape; values below describe the schema, not a release:

```text
version: nonempty release version/tag string, up to 64 ASCII letters/digits/._+-
date: real calendar date, YYYY-MM-DD
assets: 1..32 entries, each with:
  os: windows | linux | darwin
  arch: amd64 | arm64
  kind: installer | archive | deb | rpm
  url: absolute HTTPS URL for this repository's versioned GitHub Release asset
  size: positive, safe-integer byte count
  sha256: exactly 64 hexadecimal characters
```

Each URL belongs to the repository supplied by the existing landing generator.
Its tag matches version with an optional v prefix. Credentials, query/fragment,
another origin/repository, latest aliases, duplicate addresses, invalid platform
labels and mismatched package extensions are rejected. Artifact names support
the existing underscore archive/package names and hyphenated Windows setup name;
the filename's OS/architecture must match its fields. Windows installers use
.exe, Windows archives .zip, Unix archives .tar.gz, and Linux packages .deb/.rpm.
The whole manifest is validated before adding any link. Bad metadata cannot
partially advertise a release. Reader errors show unavailable information;
empty/missing metadata keeps the Coming soon fallback.

The primary desktop action names the detected OS and goes to its download
options. Every artifact row names its architecture/package, byte count and full
SHA-256; all other platforms remain available alongside it. Do not infer a
binary architecture from browser platform strings, which can conceal the actual
CPU. Missing platform builds keep their primary action disabled. On phones the
primary action shares the computer link with Web Share or clipboard fallback;
an Android browser is never assigned the Linux installer action.

Checksums are published facts, not browser verification of release signatures.
The release producer must hash actual artifacts and verify their availability
before publishing this file. That producer and workflow wiring are not completed
by this reader change. The product file contains no test/sample release. Browser
fixtures intercept metadata/artifact URLs; one downloaded fixture is hashed with
Node's standard SHA-256 implementation and compared with the displayed checksum.
No custom cryptography is implemented, and no artifact is published by tests.
