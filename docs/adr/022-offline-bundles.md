# ADR 022: Signed Offline Bundle Snapshots

Status: Accepted for the isolated bundle primitive; full B7 is not complete.

## Context

B7 requires tamper-evident offline copies and idempotent USB transfers. I2
forbids writes in source site folders. I10 forbids private message plaintext in
transport storage. The bundle package must not import events, links, UI, or the
application, and must not introduce cryptographic implementations or dependencies.

## API

```go
func Export(ctx context.Context, path string, id *identity.Identity, content Content) error
func Import(ctx context.Context, path, cacheRoot string) (Result, error)

type Content struct {
    CiphertextEvents [][]byte
    Sites            []Site
    CreatedAt        time.Time
}
type Site struct {
    Slug  string
    Files map[string][]byte
}
type CachedSite struct {
    Slug      string
    Directory string
    Files     []string
}
type Result struct {
    BundleID         string
    Signer           string
    CreatedAt        time.Time
    Directory        string
    CiphertextEvents [][]byte
    Sites            []CachedSite
    AlreadyImported  bool
}
```

Content is an explicit in-memory selection. Export never opens site folders,
scans a state directory, serializes the identity, or includes configuration. It
reads the caller's slices/maps without modifying them; callers must not mutate
them concurrently. Static bytes are caller-selected public assets, not a backup
of arbitrary directories. Callers must exclude secrets from that explicit
selection; no content classifier can prove arbitrary HTML or assets are public.

CreatedAt is truncated to Unix seconds. Zero chooses the current time. Supplying
the same explicit time, signer, paths, and exact payload bytes reproduces the
same manifest event ID regardless of map/site/event iteration order. The ID is
not a hash of incidental ZIP compression bytes or a promise of identical ZIPs.

Result returns lowercase hexadecimal bundle ID and signer public key, UTC
as-of time, original ciphertext JSON bytes, and absolute cache paths. Files lists
are relative slash-separated names; sites and entries are sorted. Signer proves
provenance, not publisher trust, reachability, or message delivery.

## Format And Verification

A `.beacon` file is a ZIP with only regular files:

```text
manifest.json
events/<outer-Nostr-event-ID>.json
sites/<slug>/<relative-static-file>
```

`manifest.json` is an actual SDK `nostr.Event`, kind 30078, with exactly the tag
`["d","beacon/offline-bundle/v1"]`. `Identity.Signer().SignEvent` signs it. Its
content is JSON of the form:

```json
{"version":1,"entries":[{"path":"sites/guide/index.html","size":123,"sha256":"<64 lowercase hex characters>"}]}
```

Entries are sorted by path. SHA-256 uses the standard library. Both the SDK
event ID and SDK signature must verify before any payload is extracted or cache
directory created. Unknown versions, unknown manifest fields, duplicate JSON
object keys, trailing JSON, unexpected files, missing files, byte-count
mismatches, and hash mismatches fail closed. Manifest size and every payload's
actual decompressed size are bounded. ZIP size headers are not sufficient proof.

Events must have exactly the seven standard Nostr event fields, a valid SDK ID
and signature, kind 1059, exactly one `p` tag containing a lowercase hex recipient
public key, and a bounded canonical base64 NIP-44 v2 envelope. Unknown JSON
fields cannot smuggle a plaintext body alongside a valid event. The package
never decrypts and cannot authenticate the encrypted inner seal or rumor. The
recipient events service must still call `ReceiveWrapped` for inner validation
and transactional message deduplication. A structurally valid outer envelope
does not prove a trusted sender actually encrypted meaningful inner content.

## Bounds And Paths

- 32 MiB maximum decompressed bytes per file.
- 128 MiB maximum total decompressed bytes, including the manifest.
- 160 MiB maximum input archive size before ZIP parsing.
- 4096 maximum files, including the manifest.
- 2 MiB maximum manifest JSON and 1 MiB maximum outer event JSON.
- Paths at most 1024 bytes, components at most 240 bytes, slugs at most 63 bytes.

Only portable printable ASCII relative slash paths are accepted. Absolute,
drive-qualified, backslash, traversal, empty/dot, Windows device names,
alternate-data-stream, trailing-dot/space, symlink, directory, special-file, and
encrypted ZIP entries are rejected. Duplicate case-folded names, differently
cased directory components, and file/directory prefix collisions are rejected.
Slugs contain lowercase ASCII letters, digits, and interior hyphens. ZIP entry
permissions are never restored, and no source execution API exists.

## Publication And Ownership

Export requires an existing trusted destination parent outside source site
folders. A temporary file and hard-link publication prevent replacing an
existing destination. Unsupported hard-link filesystems fail rather than using
an overwrite fallback.

Import requires a dedicated caller-owned private cache root, preferably a new
`filepath.Join(stateDir, "offline-cache")`, with an existing trusted parent.
The package creates an absent root but does not chmod or repair an existing
unsafe root. Existing roots must be owner-only: Unix current UID and no group
or other permission bits; Windows protected current-process-user-only DACL with
an inheritable full-access grant. Windows creation and inspection use native
security APIs through standard-library syscall; no shell or ACL utility runs.
Cache ancestors and existing bundle contents cannot redirect through symlinks;
existing-cache file reads are additionally confined with standard-library os.Root.
The caller must exclusively own the cache namespace and its ancestor paths;
hostile concurrent same-account filesystem mutation is outside this contract.

All archive contents are verified in bounded memory before filesystem changes.
Only `cacheRoot/bundles/<verified-ID>` is published, using a random private
staging directory under `bundles` and atomic directory rename after closing and
syncing all files. Unix files are 0600 and directories 0700; Windows files
inherit the owner-only directory ACL. Normal cancellation/error paths remove
staging contents. Filesystem removal failures, process crashes, and power loss
cannot be made impossible; there is no directory-entry durability guarantee or
startup garbage collector in this primitive.

Previously published bundles are never overwritten. Duplicate imports reread
and compare the existing files, reject modified/incomplete/unexpected contents,
return the same paths, and set AlreadyImported without rewriting payloads.
Concurrent valid first imports publish one completed nonempty directory; losing
importers verify the winner. A preexisting empty or corrupt directory is refused,
not adopted or repaired. The private cache is not a user site folder, and no
site registration/configuration is written.

Windows publication uses `MoveFileEx` without replacement, including for an
empty destination, and handles extended drive/UNC paths. Windows can temporarily
hold DELETE handles during concurrent failed moves; these conflict with
`os.OpenRoot` during winner verification. Deterministic native tests reproduce
both held staging handles and this exact published-directory sharing violation.
Staging moves retry only access/sharing errors while the destination is absent;
opening a published root retries only sharing violations. Both waits honor
cancellation and stop after 500 ms. Existing destinations still require the
complete permission, path and byte verification; ACL/content failures do not
become successful duplicate imports. Publication errors retain the verification
failure as well as the failed move for diagnosis. Unix publication and confined
reads retain their standard-library implementation without these waits.

## Verification

Tests were written before implementation and initially failed to compile on the
missing API. Focused native Windows tests cover stable signed proof, ciphertext
round-trip, eight-way first publication, duplicate import inode/mtime stability,
tampered manifest/file, correctly re-signed invalid semantics, unknown versions,
bad event signature/ID/kind/plaintext/recipient, ZIP traversal/symlink/duplicates,
Windows portable paths, file/directory casing collisions, zip bombs with forged
central-directory sizes, independent actual-byte read limits, file/count/total/
archive bounds, changed existing cache, source file/directory invariance, canceled
contexts before work, after import staging bytes, and before export publication,
destination no-overwrite, and inherited-DACL rejection.
Every decompressed archive entry is checked for a known private-message phrase.

Final native focused race suite passed on Go 1.27.4 with the existing llvm-mingw
compiler (10.870 seconds). Native Go 1.26.0 focused tests passed (3.819 seconds).
Go vet passed and the configured golangci-lint 2.15.0 run reported zero issues;
no lint rules or project configuration were changed.
Linux amd64 and macOS arm64 test binaries crosscompiled with Go 1.26.0 and CGO
disabled; they were not executed here. Unix permission assertions are therefore
crosscompiled coverage, not native Unix runtime evidence. No full fixture gate,
browser scenario, or full B7 acceptance is claimed.

## Integration Still Required

The parent application owns event queue export via WrappedEvents and ingestion
via ReceiveWrapped, explicit site snapshot selection, cache lookup persistence,
saved-copy browser routes and origin isolation, and mandatory honest "saved
copy, as of" labels. Repeated imports return ciphertext again so an interrupted
queue handoff can be retried; message ingestion must itself be idempotent.

This format is signed, not passphrase-encrypted. Ciphertext messages remain
encrypted, but static files and manifest provenance are readable by anyone
holding the archive. B7's passphrase-encrypted USB wrapper, address-book merge,
installer shelf/checksums, fire-drill enforcement/reporting, and end-to-end
offline workflow are separate work. The module does not claim to implement
those features or promote cached HTML to executable/trusted application content.
