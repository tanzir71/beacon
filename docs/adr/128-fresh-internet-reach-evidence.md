# ADR-128: Reach From Current Internet Protocol Answers

Date: 2026-12-03. Status: implemented with focused TLS/WSS and reducer smoke.
Native lighthouse topology, wider B2/B5/GP-8 and full handover acceptance remain open.

The current implementation already exposes separately confirmed rendezvous,
observation, relay and mailbox roles, router mapping and spoken invitations.
The remaining-role wording in Next Target was stale. Inspection instead found a
real integration gap: the application Reach callback read only Links' native
observations. An answering approved Internet service could coexist with an
Off-grid label. The existing six-state reducer already understood Internet
evidence, but Events did not supply its owned responses.

## Actual answers, existing owners

Each existing WSS session now records the local completion time of a matching
private/fetch EOSE, a validated recipient-bound signed event, a positive OK for a
current pending publication, or successful completion of its existing SDK Ping.
The latter already waits for its matching Pong; there is no new ping, probe,
timer or worker. A TLS/WSS upgrade or a locally sent subscription alone cannot
create an answer. Unrelated subscriptions, notices, unsolicited OKs and invalid
events do not create evidence. Authentication-required closure clears it.

`Events.InternetReachSnapshot` reads the existing at-most-four owned clients,
their current source leases/policy, ready/retiring state and recorded answers.
It performs no database, DNS, resolver or network operation. Construction or a
stopped/unsupported owner provides no coverage. A live owner can report coverage
without positive evidence. Denied, expired, retiring, canceled or stopped sources
cannot provide an Internet answer. Repeated reads never change its timestamp.

An answer has the existing sixty-second freshness limit. Snapshot validity also
respects the owner's known deadline and signed source expiry. Idle/battery
suppression continues to pause the existing keepalive; reading the Network screen
does not defeat it to keep a positive label alive. A source closing or being
withdrawn removes its current evidence. No change is made to retention, message
receipt, recipient delivery or public-relay qualification semantics.

The private evidence names the canonical approved endpoint, with TCP 443 versus
the actual non-default TCP port class. A signed URL longer than the original
512-byte evidence-target ceiling uses its host and complete SHA-256 URL identity
instead of an ambiguous truncated address. The full endpoint remains visible in
the private signed-list view. No endpoint is added to a public status response,
default list or contact record, and no geographic inference is made from it.

## Merge and application wiring

The root's existing Network/API/CLI/drill callback now reads both independently
owned snapshots and calls `reach.Merge`. That helper consumes each owner's
original covered evidence, never its label. It rejects expired owner snapshots,
preserves original answer ages and the earliest validity bound, and prevents a
retired owner from borrowing another owner's coverage to resurrect an answer.
When Internet evidence disappears, classification uses the remaining current
native observations. Unknown native topology stays unknown.

Existing UI wire values, translations, API privacy and lazy loading are retained.
The obsolete statement that site/file connections are unavailable was removed
from both language catalogs, and the labelled demo was regenerated. No Home
asset, UI control or default endpoint was added. Source approval, shared byte/
connection/request ceilings, retries, pause and cancellation ownership remain.

## Focused evidence

One TLS/WSS smoke uses the actual signed approval book, guarded transport, SDK
reader and Events runtime. It proves that a silent upgraded connection plus an
unrelated EOSE/notice supplies no Internet evidence, while the matching private
subscription response does. Repeated snapshot reads preserve its timestamp.
Separate source-close and policy-withdrawal cases retire the evidence, join real
sockets and leave no new dial. A stopped owner returns unknown/no coverage.
The final two-case package smoke passed in 0.237s.

A short reducer smoke advances only its explicit observation clock, proving
Internet-to-LAN fallback at expiry, no polling renewal, label independence and
no cross-owner resurrection (0.042s). Existing Reach CLI/read behavior passed.
The actual all-four-role CLI/session smoke also passed (0.914s), confirming the
remaining-role ledger correction. Catalog parity and the unchanged complete
initial Home budget passed. These checks used no public endpoint or fixed host.

The new positive Internet state has not yet been qualified through an actual-main
WSS/browser/WAN-loss scenario. Native domestic/abroad/provider metadata and its
current observation owner still require implementation; reduced fixture states
alone do not prove Country only, My ISP only or filtered detection. S7 human
approval/retention, full GP-8/NAT/field/platform and release requirements remain.
No full gate, broad race/fuzz/browser matrix, Actions, push, tag, release,
publication or remote configuration change occurred. The full goal stays active.
