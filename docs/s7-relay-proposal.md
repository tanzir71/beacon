# Approved Public Relay Defaults

Date: 2026-12-04. The owner approved Bitcoiner, Ditto and NOS as the default relays,
including SDK signing of the seed list. The signed document is now compiled in
source and the published v0.1.0-preview.4 artifacts. Testing/acceptance remain
deferred; retention limits below are unchanged.

The approved list contains Bitcoiner.social, Ditto and NOS. Each accepted
a probe-owned disposable NIP-17/NIP-59 event and returned that exact event on a
later independent connection. Bitcoiner and Ditto also recovered unknown event
IDs into fresh encrypted Events stores using the existing product NIP-77 client.
NOS supplies a separately observed live/retained-event path, with complete-history
unavailability kept explicit. No service purchase or operator account was needed
for these observed test events. Operator independence and long-term availability
are not established by these observations.

| Exact candidate | Latest observed retrievability age | Fresh encrypted-store recovery | Guaranteed future retention |
| --- | --- | --- | --- |
| `wss://nostr.bitcoiner.social` | At least 8,060 seconds | Expected unknown event discovered, fetched, authenticated and committed; retained-set exchange complete | Unknown |
| `wss://relay.ditto.pub` | At least 8,081 seconds | Same real product recovery; shared byte-admission wait observed | Unknown |
| `wss://nos.lol` | At least 8,730 seconds | Complete-history explicitly disabled; live delivery/known-ID retrieval only | Unknown |

These ages are conservative lower bounds at the start of each successful revisit,
measured from positive publication OKs. They do not prove uninterrupted retention
or a future duration. No day-scale retention measurement exists yet. Keep the
existing disposable keys and events, revisit at longer ages while other work
continues, and record negative queries and unavailable connections separately.
The [later observation history](measurements/s7-compatible-retention-later-2026-12-04.json)
preserves the longer exact readbacks, earlier complete-store recoveries and initial
cutoff failure. The handover sets no minimum day-scale measurement; these
observations support review of the concrete list with its actual limits.
The [targeted longer-age observations](measurements/s7-targeted-retention-2026-12-04.json)
reused the original disposable identities/events and authenticated exact readback
after more than two hours. Each run selected only one existing endpoint, appended
one observation, preserved every unselected sample history and joined all
connections/transfers. No source approval was refreshed and no new message was
published. These later exact-ID checks do not repeat or enlarge the earlier
unknown-ID recovery evidence.
The public [Bitcoiner operator page](https://nostr.bitcoiner.social/) advertises
NIP-77 and backups; neither claim is treated as a guaranteed retention duration.
The [NOS operator page](https://nos.lol/) likewise does not establish one. Ditto's
website was unavailable to the web research tool; actual guarded WSS observations
are the evidence used here, not a fabricated operator retention policy.

The explicit machine-readable [candidate document](measurements/s7-proposed-candidates-2026-12-04.json)
is development research input. The app does not read it as defaults.
[ADR-165](adr/165-compiled-relay-defaults-and-owner-edits.md) now implements the
compiled publisher document, startup preservation of owner choices, visible
expiry and reviewed owner-signed address editing. The actual public
[compiled document](../internal/links/defaultseeds/internet.json) was generated
with the strict SDK producer and verified by the application's compiled reader.
Its dedicated curator is separate from research and installation identities;
the private key is retained outside the repository.

- Publisher: `ff67ec8787a977bf1fcfa5da3bcc39b6ab4d688d34861cf5ba0a184df0ac3f64`.
- Issued: 2026-12-04 06:55:35 UTC; expires: 2027-01-03 06:55:35 UTC.
- Public document SHA-256: `caafab07ba001f36f917d992aa1fd377c3e6e861c5fd2af1951c257b57703a4a`.

Existing seed validity remains limited to 30 days; an owner can explicitly renew
an expired internet-only list using the edit controls. Fresh installations import
this verified list. Existing internet-list choices, including disabled ones,
remain authoritative; startup does not replace them with a fresh enabled choice.
The [unsigned manifest draft](measurements/s7-default-manifest-draft-2026-12-04.json)
shows the exact public profile and addresses; its dates must be refreshed for
actual signing. The [local producer](../scripts/defaultseeds/README.md) prepares
and re-verifies the pinned SDK-signed document using a dedicated private curator
key. The draft remains historical review material; it is not runtime authority.
The approved signed output explicitly replaced the compiled asset. No research
signer, candidate JSON or unsigned manifest supplies installed authority.

The [clean-source unsigned review artifacts](measurements/release-review-approved-defaults-2026-12-04.json)
from 50fcbc2 contain the exact public document in all eight binaries. The Windows
installer uses those same reviewed payloads. These older unsigned local artifacts
remain historical. The later
[published preview](https://github.com/tanzir71/beacon/releases/tag/v0.1.0-preview.4)
includes this same SDK-signed document; see the
[publication record](measurements/release-publication-2026-12-04.json).

## Compatibility and alternatives

Actual root publication fans out to available clients. A complete-history
capability on one source does not confer it on another; recovering a message
requires that a compatible source actually accepted and still retains its copy.
The two observed NIP-77 sources provide recovery options without claiming that
NOS can recover an unknown older set. No limit-one/limited timestamp query is
substituted for complete retained-set proof. Inference from the
[NIP-01 filter model](https://github.com/nostr-protocol/nips/blob/master/01.md): a
limited timestamp page cannot prove full retrieval when more events share its
boundary timestamp than fit in that page. The existing SDK NIP-77 path remains
responsible for complete set reconciliation.

Primal is a retained-event alternative: its original test event remained
retrievable at 1,187 seconds, but complete-history reconciliation was explicitly
disabled. Damus accepted a test event, then had an empty exact query and guarded
connection failures; it is not proposed. A fresh-key empty-set exchange succeeded
for Bitcoiner and Ditto. Nostr.net's empty exchange failed despite advertised
support; Snort and Noswhere did not complete within the bounded reader probe.
No further compatibility or storage claims are inferred for those candidates.

See [ADR-162](adr/162-public-offline-recovery-and-relay-proposal.md) for the
real recovery owner, byte-admission diagnosis, immediate source-revocation fix,
selected smokes and complete public evidence links. The approved compiled seed
data and its SDK signature were installed locally first. The subsequent
owner-authorized preview separately completed release signing and publication;
the research measurements themselves do not prove native/field acceptance.
