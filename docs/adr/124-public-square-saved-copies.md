# ADR-124: Public Square Keep and Saved-copy Offers

Date: 2026-12-03. Status: public Keep and redistribution implemented with focused
smoke checks. Automatic saved-provider fallback and wider acceptance remain open.

Public static-site listings now offer Keep a copy. The root resolves an
authenticated retained nonmuted post by ID, acquires its exact joined-scope
capability and starts the existing root-owned encrypted resumable job. Neither a
body-supplied URL nor a contact invitation creates this authority. The original
host and keeper need not be contacts. Only a current explicit site/scope/nonce
grant admits the new native scoped snapshot path; it uses the same capture,
immutable publication, file filters, signing and bounded segmented transfer as
the private snapshot path. Dynamic command/PHP sites cannot be captured this way.

A completed saved copy can separately be offered to one joined public Square.
The keeper confirms the exact copy and scope; keeping locally, joining a scope
or sharing with contacts does not publish it. Staging remains inactive until the
ordinary SDK-signed public announcement is admitted. Failure rolls back only the
new nonce. A re-share retires the previous nonce, and leaving, disabling Squares,
expiry, forgetting/replacement or the owning service's exit revokes the grant.
Rejoining does not restore it. Contact grants remain separate.

The original manifest is not re-signed. A public copy offer contains its original
signer, immutable ID, slug, name, signed as-of time and size, with the keeper's
scope/nonce/expiry. It is canonical bounded metadata in a normal public post, so
the existing author rate, three-hop forwarding, deduplication, muting and encrypted
store apply. Claimed metadata is verified against the original signed manifest
and every chunk/file when kept. Copy dates cannot exceed the offer's expiry;
the renderer also rejects dates it cannot represent. Invalid structured content
remains literal public text, never an automatically followed link.

The existing invocation-owned Distributor now bounds contact and public grants
together at 256 entries and caps retained manifest wire bytes at the existing
saved-site total-byte limit. Native contact catalogs do not expose scoped grants.
An exact public transfer requires the authenticated sender's current declared
scope and the keeper's active copy/scope/nonce grant. The same accepted native
connections, policy, request/stream/response limits and write-owner cancellation
apply. No listener, service, network client, host literal or dial path is added.

Public Keep jobs retain the exact scope capability and listing ID separately
from the transport provider and original signer. They advertise current interests
on an existing secured connection, pin the offered copy ID/nonce and recheck
membership/policy for each attempt. Leaving/feature disable/service exit and
listing expiry cancel work, including retry waits; a cancelled job is not
automatically restarted by rejoining. Already verified local copies remain
available with their original signer/as-of evidence after scope withdrawal.

The Public Squares view renders site/copy offers with explicit Keep controls;
success moves to Sites to show the real job and verified result. Saved copies
have their own per-copy public sharing dialog and stop control. Own offers lead
back to Sites. English/Banglish copy explains scope, seven-day/session limits,
original signatures and the inability to recall received copies. Local saved
origins, as-of launchers, unchanged page bytes, CSP sandbox and credential/worker
guards remain. Lazy modules/catalogs and the labelled demo were regenerated;
the initial Home payload is unchanged.

The operator API retains strict JSON, current CSRF and exact Origin. CLI adds:

```
beacon messages squares keep-site POST-ID
beacon sites square-copy-share COPY-ID SCOPE --confirm public
beacon sites square-copy-stop COPY-ID SCOPE
beacon sites square-copy-shared
```

The smoke exposed an existing open-site CLI bug: post IDs were being validated
as elliptic-curve public keys. Canonical 32-byte hex IDs now have a separate
validator; actual public keys still use the SDK's curve validation. A focused
command regression uses an ID that is not a curve point and reaches the expected
installation lookup for both open and Keep.

Actual three-main native smoke passed public source Keep without contacts,
original host shutdown, explicit per-copy public consent, a native keeper offer
and download, original signer/as-of preservation, no added contacts, independent
scope joins, leave/rejoin refusal, a fresh nonce, local saved opening, and cancel
while waiting after the keeper stops. The final public/ID selection passed in
11.362s. Existing contact redistribution also passed in the earlier focused
selection, together with catalog parity and the original complete Home budget.

One actual three-main browser flow passed public source Keep, separate copy
consent (cancel then confirm), signed copy display, keeping from the keeper with
the host stopped, original signer/as-of launcher, sandboxed original page and
retained receiver bytes after stop. Final English/dark 390px output was inspected
with no horizontal overflow/outside request/page error. The first concurrent
browser/native fixtures used the same public scope and could legitimately receive
each other's offers; their scopes are now unique, the browser selects its exact
publisher and the affected final runs were isolated. No product assertion was
weakened to discard a failure.

Only focused smoke checks ran. No full gate, broad matrix, push, Actions, tag,
release or publication occurred. Continue automatic saved-provider lookup and
fallback over admitted paths, then the remaining S5/network/platform/field/release
requirements. No full milestone is promoted complete by this checkpoint.
