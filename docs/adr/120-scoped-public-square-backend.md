# ADR-120: Scoped Public Square Backend

Date: 2026-12-03. Status: protocol, Events store/worker, private operator API and
native peer transport implemented with focused smoke checks. Dashboard/CLI
presentation, public site listings and complete B8 acceptance remain unfinished.

`[messages] squares = true` is the default feature flag. Valid configuration
changes to false revoke session joins and cancel/join pending public exchanges.
Enabling again does not restore participation. Constructors add no I/O, and an
empty default session sends no Squares requests. Disabling Squares does not
restart Links or change private-message delivery policy. There is no new service,
listener, external host, dependency version or cryptographic primitive.

Each post is an existing SDK-signed Nostr event with an exact domain and scope.
Scopes are canonical named public channels: `network:<name>`, `provider:<name>`
or `area:<name>`, with 1–48 lowercase ASCII letters/numbers/hyphens in the name.
Names select an exact channel; they are not proof of network, ISP or geographic
membership. No outside lookup or automatic geographic claim is introduced.
Joining requires explicit public confirmation for this Events invocation. Joins
are memory-only and never silently restored after restart. Incoming posts require
the exact local join; advertisements intersect both participants' chosen scopes.
The current delivery policy blocks public peer traffic during cautious mode.

An unsigned hop count would let a forwarding peer restart the counter. Instead,
each forwarding edge adds an SDK-signed grant binding the original post ID,
previous grant ID, next recipient and exact hop number. The first signer must be
the author; every following signer must be the prior recipient. The final signer
must match the secured native sender, and its recipient must be this installation.
At most three grants are admitted, and repeated identities/shortened/reordered
chains fail. A fourth forward is refused before transport. This bounds admission
of this signed post; it cannot prevent someone copying public text into their
own newly authored post. Existing SDK CheckID and signature verification cover
every event. Canonical bounded JSON rejects extra/duplicate/aliased wire fields.

Events owns the work and tables in the existing messages.db. Post bodies and
forwarding witnesses, plus persistent mute values, use its existing SDK NIP-44
self encryption. Indexed public IDs, hashed scope/author references and bounded
retention/rate metadata remain separate. The existing owner proof covers the new
tables; startup validates retained frames/mutes, bindings and inventory bounds.
The original SQLite page ceiling and all private-message limits remain intact.
Panic wipe already removes this database and its sidecars after Events joins.

Limits are eight joined scopes, 200 retained posts, 50 posts/query, 256 muted
authors, 256 active rate authors and 10,000 dedup tombstones. Public bodies retain
the existing 4096-byte UTF-8 ceiling. A wire exchange is at most 32 KiB with one
frame; retention/dedup lasts at most seven days from the signed creation time.
Admission allows five new post IDs per author per local 60-second admission
window across all scopes. Duplicate IDs cost no author quota and do not appear
twice. A genuinely shorter authenticated forwarding witness improves reach
without renewing the post/expiry/admission or adding another visible post.
Full admission inventories fail closed; expired entries are pruned. Mutes filter
both the query and the authenticated author before a post can reach presentation,
and persist across restart. Muting hides an author; it does not recall public text
from another participant or claim to prevent other peers forwarding it.

The worker shares existing admitted connections, stream/request/memory/traffic
owners. It never dials. It advertises explicit interests, sends to matching peers,
uses fair rotation, tracks at most the current four peers and retained post IDs,
and performs at most one exchange per second with bounded timeouts/backoff.
Leaving/changing participation cancels the old membership lease and joins its
pending operation before acknowledging the change. Root shutdown joins this
worker before closing the database. There is no background public relay client.

The private operator/Origin/fresh-CSRF API supports metadata, explicit join,
leave, post and mute/unmute. GET/HEAD metadata stays private. A post's HTTP 202
acknowledges local admission, not distribution. Only Links' existing authenticated
HTTP stream mounts the peer exchange, separately from contact/site access. It
binds the sender to the secured key and strips ordinary credentials through the
unchanged peer HTTP layer. Ordinary LAN/browser HTTP cannot invoke this handler.
Peer acknowledgements name the exact admitted/deduplicated post ID; unrelated
responses do not retire outgoing work. Stored posts remain public to participants
despite local at-rest encryption; Safety copy distinguishes them from direct
messages.

Focused core smoke passed three signed hops, fourth-hop and truncated-chain
refusal, canonical encode/decode, replay dedup, a shorter valid route, per-author
quota, server-side mute, encrypted file contents, restart with no restored join,
persistent muting and cancel/join on withdrawal (2.349s). Actual two-main smoke
passed private metadata, explicit joins, real native stream delivery, exact post/
author/body/one-hop evidence, muting/leave, ordinary HTTP refusal and flag off/on
revocation (5.608s). The boundary fixture first expected 404; the existing local
router correctly refuses that POST with 405, so the assertion now checks its
actual method boundary without changing the product guard.
Existing actual-main wipe/cautious smoke passed with the new worker (1.317s);
catalog parity and initial Home budget passed. No browser claim is made for a
Squares interface that is not implemented yet. No full gate, broad matrix, push,
Actions, product tag, release or publication ran. Continue Squares presentation,
per-site public-listing consent, saved-copy redistribution and the full handover.
