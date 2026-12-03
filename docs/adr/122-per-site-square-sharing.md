# ADR-122: Per-site Public Square Grants and Gateways

Date: 2026-12-03. Status: implemented with focused native/browser smoke checks.
Full B8 acceptance and the remaining handover are still open.

Joining a public scope does not publish a site. Sites now has a Public Square
sharing dialog for each site, with a joined-scope selector and an explicit
confirmation naming that site and scope. Active grants can be stopped separately.
English/Banglish copy explains public copying and the session/seven-day limit.
The manifest and site files are never written; contact publication is separate.

The root stages an inactive grant for the exact source path, kind, visibility,
scope and fresh random nonce. It activates only after Events admits the signed
listing. Failure rolls back that nonce without reviving a previous grant. A
re-share retires the old nonce. Leaving the scope, disabling Squares, restarting
the owning service, removing/changing the source, stopping sharing or expiration
revokes the grant. Already received public announcements/copies cannot be recalled.

The announcement is canonical bounded metadata in an ordinary SDK-signed public
post. It uses the existing seven-day retention, three-hop proofs, deduplication,
author quota and encrypted local store. The authenticated post author identifies
the host; no body-supplied URL or address is dialled. DTOs expose the validated
listing separately so the public view renders a site name and an explicit Open
button, rather than encoded JSON or an automatically followed link. Own listings
lead back to Sites. Muted or expired retained listings cannot authorize an open.

Events owns a persistent lease for each joined scope in addition to its gossip
revision lease. Joining another scope preserves an existing site's scope lease;
leaving cancels that exact lease and joins its admitted operations. Disabling the
feature cancels all such leases. Rejoining creates a new lease and does not
restore an earlier source grant. Internal Access capabilities never travel in
JSON/headers and recheck the live service, policy and membership on each operation.

The secured native HTTP dispatcher admits a distinct scoped site path only when
both peers currently declare interest in that scope. A deliberate open first
advertises current interests over an existing secured private connection. It
never adds a contact, dials a listing URL, opens a peer contact catalog or mounts
the native handler on ordinary browser/LAN HTTP. The native response retains its
operation lease through the actual stream write and watches source revocation.

The existing Sites gateway manager owns a separate loopback origin for each
host/site/scope/nonce under the unchanged shared port/request/entry bounds. An
actual native HEAD response is required before advertising a Live launcher.
Browser requests and probes recheck scope/policy; leaving the viewer's scope or
listing expiry retires the origin and its owned work. The launcher labels its
public scope. Credential stripping, worker refusal and CSP sandbox protection
remain; peer page bytes are not rewritten. Public entries cannot fall back to a
contact's saved copy. Keep remains unavailable for them until public saved-copy
redistribution has its own explicit authority and implementation.

The private operator API exposes share/list/stop and open-by-post-ID through the
existing strict JSON, fresh CSRF and exact-Origin guards. CLI commands use those
same live controls: `sites square-share SLUG SCOPE --confirm public`, `square-stop
SLUG SCOPE`, `square-shared`, and `messages squares open-site POST-ID`. Arguments
are validated before installation lookup. Output is JSON; opens do not discover
servers or edit configuration. Lazy modules/catalogs and the labelled static demo
were regenerated; no initial Home payload was added.

Focused actual-main smoke passed required per-site confirmation, native signed
listing delivery, CLI share/open, unchanged sandboxed site bytes with no contacts,
another-scope join, host leave/rejoin refusal, a fresh nonce/origin on re-share,
viewer origin retirement and no automatic resurrection (final run 9.242s).
The existing contact publication/gateway smoke passed alongside the first public
native check (8.822s). The existing Squares service smoke passed (2.360s), catalog
parity and the original initial Home budget passed. A single actual two-main
browser flow passed cancel/confirm, listing display, launcher, script execution
inside the sandbox with cookie access blocked, source stop and 390px layout;
the final screenshot was inspected and there were no outside requests/page errors.
Final smoke caught a consent check placed before decoding; it was moved after
the strict decoder and the affected native/browser flows passed again.

Only focused smoke checks ran. No full gate, broad matrix, push, Actions, product
tag, release or publication occurred. Saved-copy redistribution, wider S5/network
qualification, desktop/install acceptance and the rest of the full handover remain
open; no milestone is promoted complete by this checkpoint.
