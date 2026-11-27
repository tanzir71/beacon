# ADR-074: Passphrase-Encrypted Offline Bundles

Date: 2026-11-27. Status: encrypted-archive prerequisite implemented and verified.

## Required Workflow and Ownership

B7 requires a passphrase-encrypted USB bundle carrying queued messages and
address-book records. ADR-022 supplies a signed archive primitive, with no
passphrase envelope or application workflow. This change supplies the encryption
prerequisite. Runtime snapshots, recipient consumption/returns, contact merging,
operator API/CLI and physical USB acceptance remain separate required work.

The bundle package still cannot import Events, Links, UI or the application.
It receives explicit immutable content and an installation signing capability.
It does not scan source folders, export keys, dial peers, install sites or grant
trust to a manifest signer. The application still has four equal services.

## API and Layering

```go
func ValidatePassphrase(passphrase string) error
func ExportEncrypted(ctx context.Context, destination string,
    id *identity.Identity, content Content, passphrase string) error
func ImportEncrypted(ctx context.Context, archivePath, cacheRoot,
    passphrase string) (Result, error)
```

The existing signed ZIP format, manifest identity, payload validation and raw
Export/Import APIs remain. Encrypted export sends the ZIP writer directly into
the age writer, so the destination filesystem never receives a plaintext ZIP.
Only a completed encrypted file is published. The destination parent retains
Export's caller-owned, existing, outside-source-folder contract.

Encrypted import authenticates the complete age stream, including its final
chunk, before the shared signed-ZIP verifier can create cache directories or
publish payloads. A valid ZIP prefix cannot authorize early publication. Both
layers must succeed: knowing the passphrase cannot replace the SDK signature
and signed content hashes. Cached payloads retain Import's private-root ownership
and idempotent verification rules. Imported events remain NIP-59 ciphertext;
recipient application and delivery confirmation are not performed here.

## Passphrase and Resource Policy

Accepted passphrases are valid UTF-8, nonblank, at least 12 Unicode code points
and at most 1024 bytes. Valid bytes are preserved exactly, including spaces.
The validator and public bounds are shared with future command/API adapters.
No passphrase or installation secret is written to an archive or diagnostic.
Go/library memory copies are not a secure-erasure guarantee.

Use age's standard scrypt work factor 18, with one scrypt recipient and no other
recipient types. The identity policy rejects other work settings before the KDF;
it also sets the SDK's maximum work factor. This bounds one KDF's work memory
to 256 MiB. Input cannot select a larger cost or invoke plugins/key lookup.

One process-wide admission slot covers each entire encrypted operation, including
KDF, stream I/O, verification and publication. Waiting callers own no files or
background workers and can cancel. Started SDK KDF work is synchronous and cannot
be interrupted internally; cancellation joins that bounded step before returning,
retaining the slot and handles until all owned work finishes. Context checks
prevent subsequent output/publication. No immediate-cancellation claim is made.

The original 160 MiB input/output archive, 128 MiB verified-content, 32 MiB file,
4096-file, 2 MiB manifest and 1 MiB event bounds remain. The writer counts encrypted
output too; decryption and ZIP buffers are bounded. No original network, packet,
service or traffic deadline/resource ceiling is increased.

## Exclusive Publication on USB Filesystems

Encrypted files use native exclusive rename rather than requiring a hard link:
Windows uses the existing no-replace MoveFileEx path; Linux uses RENAME_NOREPLACE;
macOS uses RENAME_EXCL. Existing files/directories and source-equals-destination
are refused. The platform operation must also exclude a racing winner atomically.
Where a native Unix exclusive rename is unavailable, only the original exclusive
hard-link operation is an allowed fallback; never a replacing rename.

Raw Export retains its previous hard-link contract. File bytes are synced before
publication. This does not promise directory-entry durability after power loss,
successful cleanup when filesystem removal itself fails, or universal filesystem
support. Native Windows and isolated Linux checks plus all-target compilation
do not replace physical FAT/exFAT/macOS acceptance.

## Dependency Decision

The stack names no passphrase file-encryption implementation. Add maintained
[age v1.3.2](https://github.com/FiloSottile/age/releases/tag/v1.3.2), using its
[documented Encrypt/Decrypt and scrypt APIs](https://pkg.go.dev/filippo.io/age@v1.3.2).
Do not implement a cipher, KDF, nonce scheme or encrypted container ourselves.

- filippo.io/age v1.3.2: Go 1.25.0 floor, BSD-3-Clause;
  [pinned module](https://github.com/FiloSottile/age/blob/v1.3.2/go.mod) and
  [license](https://github.com/FiloSottile/age/blob/v1.3.2/LICENSE) reviewed.
- Its new indirect filippo.io/hpke v0.4.0: Go 1.24.0 floor, BSD-3-Clause;
  [module](https://github.com/FiloSottile/hpke/blob/v0.4.0/go.mod) and
  [license](https://github.com/FiloSottile/hpke/blob/v0.4.0/LICENSE) reviewed.
- Upstream test metadata adds CCTV age vectors and x/term v0.48.0 checksums,
  and selects go-internal v1.16.0 instead of v1.14.1. Their inspected Go floors
  remain within the project's 1.26.0 floor. They are not new product APIs.

There are now 20 direct graph entries including main. Existing root dependency
requirements and the Go floor are unchanged. The current module proxy/release
metadata, module checksums and licenses were checked before completing the pin.
No SDK crypto source was modified. Module verification passed; govulncheck
v1.10.0 on Go 1.27.4 reported no vulnerabilities for the bundle source, using
the database updated 2026-11-24 15:56 UTC.

## Evidence

Fresh complete isolated baseline passed at 4d80fa5. The first tests failed on
missing encrypted APIs; exclusive publication tests likewise first failed on
the missing publication helper. Native full bundle/i18n races passed in
107.333s/4.557s. Standard age reader/writer interoperability, stable provenance,
exact ciphertext recovery, duplicate import and nonreplacement are checked.

The adversarial fixture contains a complete valid signed ZIP inside the first
age chunk. Damaged or truncated final authentication tags still create no cache.
Wrong passphrases, plaintext ZIPs, excessive work settings, tampered signed inner
content, invalid passphrase bounds and oversized inputs are refused. Policy copy
retains Banglish. Cancelled/waiting work touches no files; active cancellation
removes staging and releases admission only after SDK work joins (observed 8.409s
under race instrumentation after the final pre-KDF context guard).

Native publication regressions passed in 1.706s and the direct eight-writer race
in a 1.206s package run, with exactly one complete winner. Final native lint
reported zero issues. The final zero-CGO native encrypted round trip passed in
11.491s. All original raw archive/path/ACL/publication tests remain.

The first final-validation shell was lost during a tool-runtime replacement;
authoritative inspection found no surviving shell or final container. Completed
tests and staged source were retained. Recovery resumed archive preparation
rather than rerunning those completed checks.

The final whole isolated Linux gate passed at source tree
ccf2be06f3037f3889b96aca6ec1a7df2f3d44bb: format, zero lint issues, default
race packages (command 24.903s, app 5.671s, bundle 168.560s, Events 318.376s,
i18n 3.517s, Links 95.576s, address book 18.449s, transport 497.960s,
server 23.167s, dashboard 3.101s), version injection, Windows/Linux/macOS
zero-CGO builds, optional tray and shipped-file scan. Normal cache use remains.
Whole gates ran sequentially, with default package concurrency, four CPUs/six
GiB and the original package/operation deadlines. Checked module-cache archives
were preloaded; the container had no external networking or host source mount.
The validated source differs from the final commit only in STATE/ADR evidence.

Baseline and final containers were inspected stopped at exit 0 without OOM,
then removed with their empty internal network. All owned validation handles
reached terminal results; the interrupted handle was authoritatively missing
with no surviving original shell/container. Logs, source/Git/module archives,
toolchains and shared build cache remain. Artifact names use beacon-bundle75-*.
Future isolated baselines must preload the same new module-cache archive (or
an equivalently verified cache) because the base validation image is unchanged.

No milestone/feature ID is marked complete. This prerequisite is not the full
USB application workflow. No PR, Actions, push, tag, release, publication or
remote configuration change is part of this iteration.
