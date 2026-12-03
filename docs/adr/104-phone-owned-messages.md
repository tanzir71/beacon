# ADR-104: Phone-Owned Messages in the Events Store

Date: 2026-12-03. Status: local phone messaging and GP-3 smoke implemented;
authenticated remote hosted routing and broader B3/network acceptance remain open.

## Ownership and persistence

Each joined phone signs its own NIP-59 rumors/seals with its retained SDK key.
The desktop identity is never substituted. The same Events database now holds
`phone_messages`, keyed by owner and message ID; each message and its two control
outboxes are encrypted to that owner's key. SDK-encrypted outer packets remain
ciphertext. Host-held keys retain the disclosure in ADR-102/103: the operator can
read phone messages. This adds no database, supervisor service or independent
phone worker. Codec objects reuse Events' SDK implementation and bounded signature
cache. The existing Run serially retries phone terminal proofs, receipts and
originals, with joined, panic-contained offers and two-second attempt bounds.

The 10,000 message-row and 256 queued-original limits now apply across desktop
and phone rows. Both 256-pending control limits are also shared. Phone commits
that free those limits wake the existing recovery admission owner. Startup
authenticates owner/index/record/control bindings and recovers interrupted path
offers; no transaction or phone write lock spans a delivery callback. Original
offers are recorded before callbacks. Receipt/completion generations prevent
late results from resurrecting consumed work. A missing path keeps a message
queued without exhausting its failure budget.

## Local recipient confirmation

An internal `computer` lane commits between identities whose keys this Events
owner holds, including the desktop. It reuses SDK recipient/author validation,
the existing receipt format and exact terminal consumption proofs. A phone's
Delivered status requires the recipient-signed receipt; callback acceptance
alone does not produce it. Receipt replay reuses the canonical packet, and
terminal controls produce no further controls. Shared state is reread after
callbacks so late callbacks preserve received proof.

The interface labels this lane "On this computer" rather than asserting an
Internet or Beacon socket. Delivery-mode/cautious restrictions govern external
I/O; an in-process commit opens no connection. Public forwarding APIs and external
path selectors cannot select the computer lane. Native ReceivePeerVia retains
its exact secured author and Beacon/Internet checks. A receipt claiming computer
arrival must be authored by an identity actually held here.

The PhonePaths hook has no production remote provider yet. Unknown remote
recipients stay queued. Actual authenticated hosted-author routing, transport
admission/return/recovery, phone network contacts and offline export integration
remain required; this checkpoint does not claim those features or complete B3.

## Interface and authority

Phone APIs derive their acting owner exclusively from the cookie session. New
People/Messages reads expose the host and that phone's own conversations. A
host's private address book is not copied into a guest response. Held conversation
keys can be named without claiming their browser is online. Message POST requires
the exact Origin and own session CSRF; strict JSON rejects caller-selected
from/owner fields. The content limit remains 4,096 UTF-8 bytes; only the message
request permits 40 KiB for JSON escaping. Join/Logout retain their 4 KiB limit.
Revocation is rechecked inside the actual send transaction after preparation.

Reachable now, Chat and Your phone use real APIs, same-origin bundled resources,
no browser chat storage and no service worker. The desktop's private People view
has a separate Joined phones list and Message action. It does not manufacture
address-book entries or expose the phone list through the public People route.
Both message views localize the computer lane. The existing PIN/operator boundary
continues to deny guest dashboard mutations. The shared theme's font URLs are
mapped into the scoped phone asset namespace, so PIN-protected dashboard font
routes are not needed. Screenshot inspection used the supplied phone Chat render
and existing Beacon tokens. The general Tanziro linter reports three square-radius
conflicts with these required Beacon control/bubble tokens; no clean generic
brand-lint claim is made.

## Focused evidence only

- `TestPhoneMessagesRoundTripSmoke`: actual Events Run and encrypted SQLite,
  distinct phone author, own-CSRF binding, phone-to-host, host reply, phone-to-phone
  isolation, signed computer-lane receipt, fully retired control work, queued
  unknown recipient and reopened conversations. Latest run: 0.207s.
- `TestPhoneJoinApplicationSmoke`: actual PIN-enabled app and operator CLI QR,
  phone send, host read and 4,096-byte JSON-escaped message; caller-selected author
  and foreign CSRF refused; existing replay/Origin/cookie/PIN/logout checks remain.
  Latest package run: 0.573s.
- Browser driver: actual owner UI QR independently decoded with ZXing; separate
  390x844 dark phone browser joins, opens Reachable now, sends with Delivered
  evidence; desktop Joined phones opens that conversation, sees and replies;
  phone receives, resumes after reload and logs out. No worker, install manifest,
  external phone request, operator header or horizontal overflow. Bundled Anek
  font loaded. Join and Chat screenshots were opened and inspected.
- Existing real slow-body UI cancellation smoke: 0.606s. Catalog key/argument
  parity: 0.043s. Generated demo assets remain current (0.072s).

Only focused smoke checks were run under the owner's policy. No full gate,
race/fuzz/browser matrix, NAT/physical-field qualification, push, Actions,
tag, release or publication occurred. The landing phone feature remains unshipped.
