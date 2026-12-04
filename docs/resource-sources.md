# Reviewed Download Sources

Beacon uses signed source lists for optional runtime downloads and update
metadata. A source list does not install a runtime. Update metadata is requested
only while update checks are enabled and the Internet path is permitted.

In Network, import a publisher's signed list, review every signer and source,
then confirm trust in that exact list. Runtime sources must match the pinned
runtime name, version, OS, architecture and SHA-256. A signature identifies a
signing key; decide separately whether you trust that publisher. You can disable
or export the list in the same panel. Disabling an in-progress source cancels
the request and prevents an incomplete runtime from being registered.

Publishers use the existing identity and seed commands:

```text
beacon network seeds sign MANIFEST_FILE --state PATH
beacon network seeds review BUNDLE_FILE --state PATH
beacon network seeds import BUNDLE_FILE --confirm DIGEST --state PATH
beacon network seeds disable LIST_KEY --state PATH
```

Signing outputs the signed JSON bundle; save that output as `BUNDLE_FILE`.
Signing does not import or approve it. Review returns the exact digest used by
the import command. Renewed or edited content needs a new signature and a new
review. Existing list identity and issuance rollback protection still apply.

The unsigned version-4 manifest has this form. The example addresses are
placeholders; replace them with reviewed HTTPS sources. Set `issued_at` to the
current Unix time and `expires_at` to a later time within 30 days before signing.

```json
{
  "version": 4,
  "id": "reviewed-downloads",
  "name": "Reviewed download sources",
  "issued_at": 0,
  "expires_at": 0,
  "entries": [],
  "resources": [
    {
      "purpose": "runtime",
      "name": "php",
      "version": "8.3.33",
      "os": "windows",
      "arch": "amd64",
      "url": "https://downloads.example/php.zip",
      "sha256": "534399107056313246f424adbbb7937337e40fbbf6aa7bc26287ba9cfd2e4a2a",
      "max_bytes": 67108864
    },
    {
      "purpose": "updates",
      "name": "beacon",
      "url": "https://updates.example/latest",
      "release_prefix": "https://releases.example/project/tag/",
      "max_bytes": 65536
    }
  ]
}
```

Use the pinned runtime version/platform/digest for the Beacon build being
prepared. `max_bytes` is a positive reviewed body-size ceiling, at most 1 GiB
for a runtime and 64 KiB for metadata. An optional `redirects` array may contain
up to three exact alternate HTTPS URLs for that same resource. Credentials,
query strings, fragments and ambiguous paths are refused. A source URL or
redirect does not authorize other paths on that host. Prefer the stable final
artifact URL when a publisher supplies one.

Update metadata contains `tag_name` and `html_url`. The version must be semantic;
the link must name one release under the signed `release_prefix`. Extra asset
metadata does not cause asset downloads or installation. Store readiness and
approved update-source edits notify the already enabled update monitor; source
changes never enable update checking themselves.

Network shows active download counts, minute payload/reservations, the separate
background allowance and finite request limits. Runtime staging stays below
Beacon's managed state, with SHA-256 verification and source checks before
atomic registration. Already installed runtimes can start and be removed
without downloading or consulting a current source list.

This source mechanism does not approve or ship the public message-relay default
list. That separate handover S7 decision still needs measured evidence and the
owner's approval.
