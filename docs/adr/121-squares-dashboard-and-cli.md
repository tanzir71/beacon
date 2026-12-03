# ADR-121: Squares Controls in Messages and the CLI

Date: 2026-12-03. Status: dashboard/CLI implemented with focused native/browser
smoke checks. Per-site public listing consent and complete B8 remain unfinished.

Messages now has separate Direct messages and Public Squares views. The existing
private conversation elements and handlers are moved, never cloned/replaced;
choosing a conversation explicitly returns to the direct view. Public controls
use a lazy module, stylesheet and English/Banglish catalog loaded from the same
installation. There is no new rail area, service, listener or outside resource.
The original 100,000-byte complete initial Home budget remains enforced.

The public view states that participants can read/copy/forward posts, that named
scopes do not verify provider/location, and that closing the view does not leave.
Scope joining requires the user's exact name and an unchecked public-consent
checkbox. The checkbox resets after success; a tab switch, metadata response or
page reload never joins anything. The UI lists current session joins and provides
explicit Leave. Leaving withdraws membership through ADR-120's cancel/join owner,
discards that scope's unsent local draft and cannot claim to recall peer copies.

The public composer is bound to one selected joined scope, with the existing
4096-byte UTF-8 body bound checked before a request. Acknowledgement is labelled
local acceptance/forwarding intent, never confirmed delivery. Current delivery
policy and eligible peer counts are shown separately; a blocked public path
disables posting. Drafts are held only in the tab for currently joined scopes.
Switching scopes or language preserves the correct draft, and unchanged polls
preserve focus/caret. Old-scope posts cannot be rendered under a new heading.

Metadata and posts come from the private operator API. Every mutation fetches
the current UI CSRF nonce and uses the existing exact-Origin/operator boundary;
mutations are not retried. Polls are bounded, cancel on view/navigation/language/
visibility changes and do not run in the background direct view. Response shape,
scope, IDs, sizes, rates and counts are checked before presentation. Failed reads
drop stale post data and recover without keeping an obsolete read-error status.
Signed post content is rendered as text, never markup or an automatic URL.

Public author muting uses the real persistent server list. A successful mute
immediately removes that author's rows, and the renderer also filters the current
mute set; unmuting reads retained posts afresh. The mute list is manageable without
changing private conversation behavior. Bounded keyed row/scope/mute maps preserve
existing controls rather than replacing focused inputs on every refresh. The
supplied Beacon fonts/themes/tokens remain, with wrapping keys/scopes/body text
and visible selected-view state. No scripts are injected into a peer's page.

`beacon messages squares [list [SCOPE]]`, `join SCOPE --confirm public`, `leave
SCOPE`, `post SCOPE --body TEXT` and `mute|unmute HEX` use the same live API. Help
is available directly and through Messages area help. Scope/body/confirmation/
option validation precedes installation lookup. Author hex is normalized for
canonical matching. The command reads only the selected local state/identity to
obtain its existing capability; it does not edit site/config/key files, discover
servers, bypass consent or invent distribution success. Output remains JSON.

The static labelled demo carries the new lazy assets/catalogs. Its adapter still
removes operator capabilities, so public controls remain unavailable and cannot
send a real mutation. No fixture is substituted into the production backend.

The actual two-main/CLI smoke passed required confirmation, join, post, list,
native peer delivery, uppercase-key mute, hidden posts, unmute, leave and flag
revocation; existing area help ran in the same focused selection (4.653s). One
actual two-app browser flow passed separate views, explicit consent/reset,
scope-specific drafts, Banglish bindings, focus/caret across refresh, a native
public post, literal unsafe markup with no executed/injected image, server mute,
a private message from the muted public author, scope withdrawal and clean owner
exit. English/dark 390px output was inspected with no horizontal overflow or
outside request. Catalog parity and the original initial Home budget passed.
No full gate, broad matrix, push, Actions, product tag, release or publication ran.
Continue explicit per-site Square listing grants/gateways, saved-copy
redistribution and the remaining full handover; this does not promote B8 complete.
