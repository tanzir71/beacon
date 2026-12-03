# ADR-123: Saved Copies Served by Contacts

Date: 2026-12-03. Status: contact redistribution implemented with focused smoke
checks. Public-scope copies and automatic lookup/fallback remain unfinished.

A keeper can now explicitly share a complete saved copy with its own saved
contacts for the current Sites invocation. Keeping local bytes does not publish
them. Each copy needs its own confirmation; the UI explains that recipients may
retain copies after sharing stops. Reconfirmation generates a new nonce. Stop,
forget, replacement, invalidation and Sites exit revoke the grant. Grants do not
survive restart, while encrypted local copies do.

An inert Distributor belongs to each Sites invocation, using the existing root
saved-store owner through narrow verified-copy, chunk and presence callbacks.
It starts no service, listener, dial, timer or worker. Grants retain only the
original signed manifest bytes and bounded public metadata. The table has at
most the existing 256-entry limit. Local status lists at most those 256 entries;
native catalogs have sorted 32-entry pages. No file path, command, local folder
or petname enters this protocol. A constructor performs no storage/network I/O.

The native `/_beacon/copies` catalog and exact copy/nonce transfer paths are
behind the existing secured-contact boundary. They are not mounted on ordinary
browser/LAN HTTP or admitted by a Square join. The native response watches the
grant's context through its write. Static copy status, segmented manifest reads
and 16 KiB chunk reads reuse the existing publication/download framing and
native source, stream, response, request and connection limits. No new network
client or address source is added.

The transfer provider is distinct from the manifest signer. The root reads a
fresh offer from the chosen accepted contact; the job pins that exact ID and
nonce and reports its provider separately. Download checks the original SDK
signature, manifest ID, signer, slug, metadata, complete file hashes and each
content-addressed chunk. A keeper never re-signs a publisher's bytes. The receiver
does not silently add the original signer as a contact. Existing encrypted
manifest/chunk progress, retry/backoff, one-job admission and cancellation remain.
A downloaded older version cannot silently delete a newer saved version.

ReadChunk requires a complete authenticated manifest and membership of that hash
in that exact copy; another cached chunk is not exposed by knowing its digest.
Malformed/unrelated requested hashes cannot invalidate an otherwise complete
copy. Canceled checks do not mark a copy corrupt. Forget/replacement retires both
its local saved browser origin and its distribution grant.

The private operator API and CLI provide share, stop, local shared status, a
contact's saved catalog and Keep from that contact. All mutations retain strict
JSON, fresh CSRF and exact-Origin checks. Commands validate IDs/options/consent
before installation lookup and use the existing local capability:

```
beacon sites share-copy COPY-ID --confirm peers
beacon sites unshare-copy COPY-ID
beacon sites shared-copies
beacon sites remote-copies --peer KEY [--after COPY-ID]
beacon sites keep-copy COPY-ID --peer KEY
```

The lazy Sites module now browses live offers and saved offers independently,
including when no live sites are offered. Saved offer details are explicitly
claims until download verifies them. A verified result uses the existing separate
saved origin and launcher, labelled Saved copy/as of, with unchanged sandboxed
page bytes and credential/worker protections. Sharing/stop controls appear only
in Sites; keeping remains separate. English/Banglish catalogs and the labelled
static demo were regenerated. Initial Home receives no new script/catalog.

The 390px screenshot review found the additional actions squeezing a saved title
into a narrow grid column; the row now puts its action group below readable
metadata. A real empty installation also exposed an existing nil app-list JSON
response for include_hidden=1. That response is now an empty array, so a keeper
with no local folders shows the empty state rather than a failed local list.

Focused actual three-main smoke passed a host-to-keeper save, host shutdown,
explicit per-copy consent, real native keeper catalog/transfer, original signer
and as-of preservation, no added signer contact, verified saved gateway/launcher,
stop, fresh nonce on re-share and no grant restoration on keeper restart (final
native run 2.109s). The existing store resume/integrity smoke passed with new
chunk membership/verified-read checks (0.204s). Existing Keep CLI/gateway smoke
passed after the downloader separation (1.202s). Catalog parity and the complete
initial Home budget passed.

One actual three-main browser flow, after the original host stopped, passed
cancel/confirm, contact saved offers, native verified Keep, saved/as-of launcher,
the original sandboxed page and stopping redistribution while the receiver kept
its copy. The final English/dark 390px screenshot was inspected; title readability,
empty local-sites state, no horizontal overflow, no outside request/page error
and clean fixture exit were checked. Only focused smoke checks ran. No full gate,
broad matrix, push, Actions, tag, release or publication occurred.

This supplies contact redistribution. Complete the public-scope Keep/offer/
redistribution authority using ADR-122's exact scope leases, then automatic
saved-provider lookup/fallback over admitted paths, plus wider S5/network/field/
platform/release requirements. No full milestone is promoted complete here.
