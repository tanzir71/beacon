# ADR-125: Automatic Saved-provider Lookup and Opening

Date: 2026-12-03. Status: implemented with focused native/browser smoke checks.
Wider S5/transport/platform/field/release acceptance remains unfinished.

A deliberate Open still tries the original host through the existing ordered
native path selector, then a verified local saved copy. If neither succeeds,
the root can start a single owned Keep job to find and verify a matching copy on
already connected, currently permitted native paths. It never dials an address
from an offer, adds a contact, joins a Square, publishes a copy or advertises a
speculative gateway URL. Constructors and provider enumeration perform no I/O.

The provider callback reads the existing private connection/policy snapshot,
bounded by the ordinary connection ceiling. Discovery queries at most four
eligible providers per attempt. Contact lookup requires the keeper to be an
accepted contact and asks only for the exact original signer/slug. Its native
catalog returns the latest currently shared matching copy. Unknown/non-contact
neighbors do not consume the contact-query allowance. Existing stream, request,
connection, response, retry and encrypted storage bounds remain.

Public opening first resolves the original authenticated retained nonmuted site
post and exact joined scope. A bounded scan of that scope's retained signed copy
offers supplies provider hints. Other currently connected peers may be checked
within the same four-provider allowance. A new exact scoped native lookup asks
the authenticated keeper for its current grant, excluding muted providers and
other scopes. It reveals no general public catalog. This avoids selecting an old
revoked nonce merely because an announcement remains in local history or ties
another offer's timestamp. The keeper's table is active only after its signed
announcement is admitted; the original manifest and all bytes are still verified
independently under their original signer before use.

The automatic job retains the requested signer/slug, public scope/lifetime where
applicable, selected provider and exact copy ID/nonce. It tries eligible returned
copies, preserves verified progress, uses the existing backoff for transient
unavailability and remains cancellable through the existing job control. Public
scope withdrawal/disable/expiry still cancels its context and joins admitted
operations. No-copy/invalid outcomes remain unavailable, not Live. Received
complete copies keep their independent local rights and as-of evidence.

Unverified manifest progress needed one recovery correction: if full manifest
verification fails, those invalid unverified bytes are discarded without deleting
verified chunks. Otherwise a bad keeper could poison later resumption for the
same claimed signed ID. A later keeper must still supply a valid original SDK
signature and manifest; malformed bytes are never promoted as a ready copy.

The operator Open endpoints return their existing flat site DTO with HTTP 200
only for a proved live/saved origin, or an automatic job DTO with HTTP 202. Strict
JSON, exact Origin and fresh CSRF remain. Browser code follows only its own
current job, shows search/download/cancel state and opens the labelled saved
launcher after verification. Navigation away invalidates pending redirects;
hidden tabs do not redirect. The public view hands off to lazy Sites progress.
No persistent tab intent or background browser polling is added.

The existing CLI Open commands understand the same response shapes. They wait
within a bounded thirty-second command context, validate the resulting loopback
launcher and open it only when proved. Longer work returns explicit job JSON
without a gateway URL; it remains visible/cancellable through existing controls.
Other commands retain their prior request limits. English/Banglish copy and the
labelled static demo were regenerated; the original initial Home budget remains.

Saved launchers now say A saved site and Original publisher. Calling an offline
public cache entry a contact's site was inaccurate when no contacts were added.
Saved/as-of status, immutable separate origins, unchanged page bytes, CSP sandbox,
credential stripping and worker refusal remain.

Focused actual-main smoke passed refusal before contact copy consent, automatic
contact discovery with the host stopped, bounded CLI wait/launcher opening,
public refusal of a copy offered only in a different joined scope, public current
grant lookup after re-share and local saved fallback (9.664s). A focused encrypted
store/protocol check passed invalid-manifest refusal followed by successful
download of that same signed ID through a different keeper (0.102s). Existing
Keep CLI/gateway smoke, catalog parity and complete initial Home budget passed.

One actual three-main browser flow opened the original public site listing with
its host stopped and no local copy, found the keeper's fresh same-scope grant,
downloaded/verified in owned work, automatically reached a saved/as-of launcher
with the original publisher and opened the sandboxed original page. Final
English/dark 390px output was inspected with no horizontal overflow, outside
request or page error. Only focused smoke checks ran; no full gate, broad matrix,
push, Actions, product tag, release or publication occurred.

This completes the scoped implementation checkpoint, not full B5/B6/B7/B8 or
the handover. Continue remaining site transport behavior/qualification, including
WebSocket and large-download requirements, lighthouse roles, desktop/install,
field and release acceptance. All existing owner holds remain.
