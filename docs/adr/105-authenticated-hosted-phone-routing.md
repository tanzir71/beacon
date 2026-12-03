# ADR-105: Authenticated Hosted Phone Routing

Date: 2026-12-03. Status: native connected-host phone delivery and browser smoke
implemented. Phone WSS, mailbox and offline integration and broader B3/network
qualification remain unfinished.

## Identity and route authority

ADR-104's phone identity now communicates across admitted native host connections.
The existing direct peer receiver still requires the secured computer key to
match the SDK rumor author. Hosted delivery uses the separate
`/beacon/hosted-events/1.0.0` protocol rather than weakening that boundary.

A held phone signs an SDK Nostr application-data event, kind 30078, with the sole
`d` tag `beacon/hosted-identity/v1`. Its canonical JSON contains version 1, the
host's Nostr public key and a 24-hour expiry bound exactly to the event's issued
time. Claims renew from actual outgoing work, with an hour-stable issue time.
Signature, canonical ID/content/tags, exact phone/secured-host bindings and time
are checked before a phone assertion is accepted. A computer author instead
matches the secured host directly and carries no delegation claim. No display
name, address, discovery authority or independent signing implementation is added.
The existing pinned SDK creates these signatures and NIP-59 packets.

The closed canonical packet envelope contains version, author, recipient, optional
phone claim and the existing SDK payload. Its bound is 40 KiB; the enclosed SDK
packet retains its 32 KiB limit. The receiving host must hold the recipient key.
The SDK still authenticates the enclosed seal/rumor author and exact recipient.
No arbitrary recipient forwarding, plaintext relay or new phone network host is
created. Canonical SDK receipts and terminal proofs traverse the same admitted
host connection. Their message/receipt IDs and generations retain the existing
durable bindings, without an ACK loop.

Original callback success requires a signed receipt for the worker's exact
original and lane. Receipt success requires the signed terminal consumption
proof for its exact control lease. Terminal success requires the recipient's
secured computer key or its current phone-signed host authorization. A bare ACK
from a historical host cannot retire private work. Pending control capacity and
all message/queue limits remain shared with the desktop.

## Durable hints, separate from dial permission

Events stores at most 500 host bindings, encrypted to its installation key and
authenticated against the public/host/expiry SQL indexes on reads and startup.
Newer signed claims replace older ones; conflicting equal-time claims are refused.
Learning a route commits in the same transaction as the authenticated message or
control. No address enters Links' dialer from this table.

An expired signed binding remains a historical ciphertext-routing hint, not a
live route or reach fact. The native adapter may offer encrypted data through an
independently admitted, currently connected historical host; a fresh signed
phone response then renews its binding. It cannot dial that host or turn an old
ACK into original/receipt/completion success. This avoids permanently stranding
replies after an offline period exceeds 24 hours. An incoming expired phone
claim is still refused. When capacity is needed, one oldest expired hint can be
reclaimed; unexpired routes are not silently evicted. Current source/policy
admission remains required at each actual exchange, and a changed host selection
aborts the former attempt.

`ExchangeHostedVia` uses only existing private connections in the requested
Beacon/Internet family. It checks the exact secured host key, joins the existing
Links request scope and retains native memory, stream, deadline, source,
connection and traffic ownership. It cannot grant a mailbox-only/cautious socket,
acquire another connection or make a dial. The handler is advertised only with
the explicit Events backend. Older hosts without it leave phone work queued.
Both hosts must support this development protocol.

## Phone interface

The phone's People response adds only public authenticated peers, separate from
the operator's saved contact names and trust decisions. Freshness is measured per
actual private connection/family, with a 60-second expiry. A newer Beacon answer
cannot refresh Internet evidence. Existing own conversation phone keys can map
through a current signed host binding, with the earlier expiry of the transport
and claim. No stale binding is called reachable. The UI uses server observation
time plus monotonic elapsed/request time, conservatively rounded for expiry;
the phone's wall clock does not grant freshness. Failed refreshes clear remote
path facts. Local held keys still say "On this computer" without claiming that
their browser is online.

The existing phone message POST remains the only sending UI operation. Its cookie
selects the signer, and Origin/own-CSRF/strict fields and revocation checks remain.
The actual browser sends to a connected remote host, whose operator sees the
phone's distinct author and replies through the signed return binding.

## Focused smoke evidence

- `TestHostedPhoneBindingSmoke`: actual encrypted Events stores; wrong secured
  host, modified claim and expired incoming claim refused; SDK original/receipt/
  terminal exchange; a host ACK cannot substitute for signed phone consumption;
  a genuine signed historical claim remains non-live after restart and a fresh
  authenticated replay renews it without another chat row. Latest run: 0.197s.
- `TestRemotePhoneDeliverySmoke`: two real composed Links/Events runtimes and
  admitted native LAN connection; phone to remote desktop, desktop reply, a
  second phone's route introduction and phone-to-phone across hosts. Desktop
  inboxes remain separate. The old direct stream still refuses an unrelated
  SDK author; shared LAN connection accounting stays within the original cap.
  Latest run: 0.788s. This is not WAN, NAT or circuit field qualification.
- The browser fixture runs two actual PIN-enabled command-owned applications,
  exchanges their signed contact introductions through operator APIs and obtains
  the phone QR through People. The independent ZXing-decoded, separate 390x844
  dark phone browser completes local GP-3, selects a fresh connected remote peer,
  sends with signed Delivered/Beacon evidence, and receives a real remote
  desktop reply. The operator's private saved petname stays out of the phone UI.
  Reload/logout, bundled font, no external phone request/worker/manifest/operator
  header and no horizontal overflow remain checked. Chat screenshot inspected.
- Actual phone HTTP/authorization smoke: 0.515s. Actual slow-body UI cancellation:
  0.600s. Existing local phone round-trip/restart/control-retirement smoke passed
  alongside the new binding smoke (0.448s combined).

No dependency was added. Only focused smoke checks were used. Phone WSS
subscriptions/retained recovery, mailbox fetch/delegation and encrypted bundle
export/import of phone-owned work and route claims still require implementation;
no full B3/B2/B5, maximum-capacity, NAT/platform or release claim is made. No full
gate, broad race/fuzz/browser matrix, push, Actions, tag, release or publication
was run. The landing phone feature remains unshipped.
