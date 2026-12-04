# Local compiled seed-data producer

This development tool performs SDK seed-data signing and local output only. It
does not enable sources, run probes, push, sign product binaries or publish a
release. Use it for the concrete S7 document only after the handover §13 owner
approval. Product/release/publication holds remain separate.

The unsigned manifest must contain the exact approved addresses, version 2,
`beacon-default-internet` ID, an empty `entries` array and no reach/resources.
Set `issued_at` to the actual current Unix second, with `expires_at` no later
than 30 days afterward. The checked-in draft is review material; refresh its dates
when preparing approved data. The producer uses the existing strict SDK seed
parser, then verifies the full pinned compiled envelope through the same reader
as the app.

Use a dedicated curator identity in trusted private local storage outside this
repository. Never reuse a disposable relay-probe key, test identity or app
installation key. `-new-key` explicitly creates a new protected identity and
refuses an existing key path. Omit it for later renewals using that same curator.
No key value is printed or included in the output; only its public signing key
is pinned in the public document.

From the repository root, with reviewed local paths substituted:

```powershell
go run ./scripts/defaultseeds -manifest <reviewed-manifest.json> -key <private-curator.key> -new-key -output <new-public-document.json>
```

The output must be a new path and is created exclusively, verified and synced.
Review its public signer, exact endpoints and actual expiry before replacing
`internal/links/defaultseeds/internet.json` with these bytes. Never put a key file
in that package. A focused loader/startup smoke is required for the actual data;
creating a signed output by itself does not establish shipment or S7 completion.
Keep the dedicated key for subsequent authorized renewals. Existing installations
preserve their list choices and issuance high-water.
