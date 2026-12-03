# ADR-113: Signed Static-site Publications

Date: 2026-12-03. Status: publisher implemented with focused smoke checks.
Recipient transfer/storage, Keep a copy and offline gateway fallback remain open.

The existing offline ZIP format and its SHA-256 entries remain unchanged. Native
saved sites use a separate canonical kind-30078 Nostr event with domain
`beacon/saved-site/v1`. It binds the expected host, site slug, display name, index,
SPA/listing flags, sorted portable file paths, exact sizes, full-file BLAKE3 and
128 KiB chunk hashes. Its signed creation date is the eventual copy's as-of date.
Verification checks the exact expected signer/slug, SDK event ID/signature,
canonical wire/content, path/case/file-directory consistency and existing bounds.
Duplicate/unknown/alias JSON cannot normalize into accepted signed metadata.

`lukechampine.com/blake3` v1.4.1 was already pinned transitively. It is now a direct
requirement without a version/checksum change. Local module metadata confirms
Go 1.22 and its MIT license, below the product's unchanged Go 1.26 floor. No new
module or custom hash/signature construction is introduced.

A saved contact's explicit request starts one Sites-owned asynchronous capture
under an exact current publication grant. Empty defaults and LAN-only sites stay
refused. A joined worker reads regular static files through an opened source root
and writes exclusive content-addressed chunks into an existing private bundle
workspace. It never executes site code or writes source files. Hidden files,
Beacon/legacy site manifests and symlinks are excluded/refused. Source identity,
size and modification checks reject changed reads. Directory enumeration, file
counts and bytes are bounded; file reads remain one chunk at a time.

The original offline limits remain 4,095 files, 32 MiB per file and 128 MiB
including signed metadata. Manifest wire is at most 2 MiB, transported in bounded
parts under the existing native HTTP response limit. Completed publisher captures
share a 128 MiB total ceiling, with one extra staging capture and at most 256
current jobs. A current grant pins one immutable version; revocation/re-share
creates a new grant rather than silently replacing a transfer's bytes.

The secured HTTP namespace returns bounded job progress, manifest parts and only
chunks named by that exact manifest. Each stored chunk is length checked and
rehashed before serving. Grant cancellation owns final response writes as well as
serving. Stop, mount retirement and Sites shutdown cancel capture/serving and join
readers before removing private temporary storage. Cleanup failures reach the
existing Sites failure owner. Remote errors reveal no source/workspace paths.
No dashboard route, operator capability, dial or discovery authority is added.

Focused snapshot smoke proves multi-chunk/full-file BLAKE3, exact source bytes,
hidden/config exclusion, signed host/site binding, altered/duplicate-manifest
refusal, stored-chunk tamper refusal and joined cleanup (0.114s). The existing
two-application native smoke now also proves actual asynchronous capture,
secured signed manifest/chunk transfer, unshared-site refusal and revocation
(1.628s). Catalog parity passed before the final cleanup diagnostic; regenerated
demo catalogs keep this namespace separate from initial Home.

This is the publisher foundation, not completed saved-copy delivery. Next add
SQLite-owned resumable recipient transfers, verified publication, Keep a copy and
truthful offline launcher/gateway behavior. Installer shelves, full GP-6/B7,
broader resource/field qualification and the remaining handover stay open. No
full gate, broad matrix, push, Actions, tag, release or publication ran.
