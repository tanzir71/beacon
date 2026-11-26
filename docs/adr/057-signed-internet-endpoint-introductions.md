# ADR-057: Signed Internet Endpoint Introductions

Date: 2026-11-26. Status: signed format, encrypted approval, revocable source
authority and private API/CLI/interface integration implemented. No Internet
client/dial/backend, default endpoint, S7 retention result or B2 completion is
claimed. This is the source contract required before outbound WSS can be added.

## Format and Compatibility

Extend the existing seed envelope and curator approval store instead of creating
a second trust registry or cryptographic construction. Manifest version 1 keeps
its exact canonical content: the new optional internet_endpoints field is absent,
so all existing signatures retain their meaning. A regression verifies an event
signed over the original explicit version-one structure. Version 1 cannot carry
endpoint authority; older clients refuse version 2 rather than silently using it.

Version 2 adds sorted unique internet_endpoints and permits entries=[] for an
endpoint-only list. At least one Internet endpoint is required in version 2;
mixed lists may also introduce the existing computer entries. The combined
computer/endpoint count retains the original 32-introduction ceiling. Keep the
32 KiB envelope, eight complete signers, eight stored lists and 30-day maximum
lifetime. Empty built-in lists remain empty. No default is proposed or approved.

Use the existing SDK detached Nostr proofs, envelope domain, canonical manifest
encoding, issuance/skew/expiry checks, signer-set list identity and exact whole-
bundle review digest. Changing any endpoint invalidates every signer's proof.
All signers remain visible on invalid-signature/expired/future reviews. Import
requires every proof, current validity and explicit approval of that exact digest.
Issuance high-water/equivocation checks and revocation remain the same. No
recipient identity, contact trust, comparison, service or reach is inferred.

## URL Contract

Each endpoint is a bounded public WSS URL, at most 2048 ASCII bytes. Normalize
host case, default port, root slash, numeric ports and mapped IP spelling when
creating a list, before signing it; sort a private copy and refuse duplicates
after normalization. Received signed manifests must already be canonical. Never
rewrite signed bytes during review to rescue an invalid signature.

Refuse plaintext WS/HTTP, credentials, all query/fragment forms including empty
delimiters, whitespace/control/non-ASCII characters, backslashes, invalid ports,
malformed DNS labels, scoped/unspecified/multicast addresses, unbracketed IPv6,
percent escapes and ambiguous dot/repeated-slash paths. DNS names use ASCII
labels (international names must be punycode); meaningful non-root paths and
trailing slashes are preserved. Credentials/query-based authentication is outside
this public-list format. No DNS lookup or network I/O occurs during parsing, signing, review,
approval, export or source validation. Literal loopback/private declarations may
be reviewed, but declaration does not authorize transport: the later policy
dialer must independently classify/admit every actual resolved destination.

## Storage and Revocable Source Authority

Reuse the existing owner-verified SDK self-encrypted seed rows, local enable
state, approval time, rollback history and per-list cancellation epochs. Public
export retains all signed endpoint data/proofs and omits local approval state.
Restart verifies stored approvals with the existing identity before exposing
currently valid enabled introductions. Endpoint rows cannot become libp2p
computer targets; SeedRoutes still contains only actual computer entries.

InternetSeedRoutes returns bounded inspection copies and opaque source evidence
for enabled fully verified current lists. AuthorizeInternetSeedRoute checks the
exact URL, private original URL/wire evidence, complete proofs, digest/list key,
expiry, current enabled row and exact live approval epoch. A changed exported
URL cannot switch even to another endpoint in the same list. A returned context
is bounded by remaining validity and canceled on disable, replacement, book
close or caller cancellation. Re-enabling a list cannot revive an old epoch.
ContactsService exposes the same checks without tying the returned lease to a
short-lived store operation; store shutdown still revokes it.

This is source evidence, not a connection permit. The future transport must
recheck it immediately before actual I/O and after waits, honor cancellation,
and independently apply current delivery policy, DNS/address admission, durable
per-endpoint retries, shared distinct-destination budgets, connection caps and
traffic limits. No resolver/dial or network consumer is added here; the existing
policy/dial ledger/counters and Internet supported/running facts remain unchanged.

## Private Operator Flow

The existing sign/co-sign/review/import/enable/disable/export API and CLI carry
both manifest versions through the real Contacts owner. Review/list DTOs include
optional internet_endpoints. Keep the original loopback operator and exact-Origin
CSRF boundaries on all mutations and private GET/HEAD reads, and raw signed JSON
handling so duplicate keys, aliases and unsafe numeric normalization stay refused.

The lazy Network card is named Connection lists to cover both introduction
types. It displays every signed endpoint as inert code text before consent and
inside saved details, including lists with zero computers. It never turns an
endpoint into a navigation/fetch target. Combined counts, bilingual labels,
signer evidence, keyed focus/disclosures/drafts and fresh CSRF reads retain their
existing ownership. New copy stays in the scoped catalog; initial Home/core/font
budgets are unchanged. The demo receives regenerated lazy assets only. No feature
or milestone status is promoted by saving an introduction.

## Verification and Remaining Work

New tests failed first on the missing format/source APIs. Tests cover legacy
signature compatibility, caller-slice isolation, endpoint-only and mixed lists,
all-proof tamper evidence, invalid/duplicate/canonical-alias URLs, versions and
combined capacity, exact consent, no libp2p-target invention, revocation and
non-revival, encrypted persistence/export/restart, expiry at the authority
boundary and book-close cancellation. A focused regression failed on the empty
fragment before explicit delimiter/bracket checks repaired it. URL canonicalization
fuzzing completed 71,585 executions in ten seconds with two bounded fuzz workers;
the whole gate's default scheduling and all existing assertions remain unchanged.

Real browser/CLI/API checks use two actual application instances, SDK signing and
co-signing, raw signed input, exact review/consent, endpoint-only review, mixed
import, disable/export, private guest refusal, stopped transport, keyed focus/
drafts, both languages/themes at 320px and WCAG 2.2 AA. All observed requests stay
on the local application origin; saved endpoint text causes no connection. Native
affected race/lint and complete isolated gate evidence are recorded in STATE.

Final affected native races passed: book 11.374s, command 21.093s, dashboard
3.392s, i18n 3.574s, with an earlier broader Links race pass of 108.219s. Native
full lint reported zero issues after the character-check style repair. Rebuilt
actual seed browser passed the final address-inclusive consent assertion and
complete operator flow; the existing shell regression also passed. Night English
and Day Banglish screenshots were inspected. Both catalogs contain 1462 matching
keys; new keys remain scoped and existing initial-load budget assertions pass.

The complete isolated Linux gate exited 0 at staged source tree
`57890b8119d0c6280ea19533afacaf8bbdec2d6d`: formatting, zero lint issues, all races
(command 16.809s, app 3.933s, Events 30.354s, i18n 2.128s, Links 79.878s,
book 6.625s, Sites/server 12.701s, dashboard 2.132s), version injection, all three
zero-CGO targets, optional tray and shipped scan. Only STATE/this evidence changed
afterward. All handles reached terminal results; exact owned baseline/final
fixtures were inspected stopped at exit 0/no OOM and removed with their internal
network. Retain cache/log/archive/binary/browser artifacts. No unchanged suite
retry, scheduling/limit change, timeout increase or weaker assertion obtained green.

The native whole-suite timing blocker remains open. No PR, Actions, push, tag,
release, publication or remote configuration change occurred.

Next implementation remains substantial: a bounded owned Nostr WSS client,
policy-enforced resolver/TLS dialing and durable WAN budgets/backoff, four-
connection ownership, SDK reader/keepalive/lifecycle bounds, receipt completion/
replay, retention-qualified mailbox semantics and S7 infrastructure evidence.
Public endpoints must be tested before any default is proposed for human approval.
The owner hold on publication/Actions/pushes/tags/releases remains in force.
