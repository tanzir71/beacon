# ADR-055: Authenticated Recipient Receipts

Date: 2026-11-26. Status: recipient protocol boundary and private evidence
implemented; production forwarding clients and receipt-return integration remain
open. This advances B2 without claiming a running Internet or mailbox backend.
ADR-056 subsequently adds durable return ownership and the admitted return worker;
this document retains the original receipt format and its initial implementation.

## Contract

A forwarding service accepting ciphertext cannot establish device arrival.
Events now exposes ReceiveVia for an adapter that knows the actual arrival lane.
The adapter remains responsible for current policy, source admission, connection
and traffic budgets. Events authenticates the SDK gift wrap, seal, original author
and recipient, prepares a return control packet, commits the original message,
then returns the packet. Failure to commit returns no receipt. Duplicate arrivals
regenerate a receipt while retaining one canonical conversation event.

Use existing SDK NIP-17 preparation and NIP-59/NIP-44 signing/encryption with the
same installation identity. No primitive, key, library, service, listener, public
endpoint or outbound I/O is added. The inner kind-14 rumor carries the exact tags
`d=beacon/receipt/v1`, `e=<original rumor ID>`, `p=<original sender>` in that order.
Its content is canonical JSON with exactly version=1, message_id and arrival.
Require lowercase 64-digit original IDs, one of the four existing logical lanes,
the exact tag shape and canonical body encoding (maximum 256 bytes). Reject
duplicate fields, unknown fields, aliases, extra tags and unknown versions.
Reserved receipt markers are control events, never interpreted from user text.

On import, the already verified seal author must be the original message's
recipient, and the original must be a locally authored outgoing event addressed
to that identity. Secure direct transport additionally binds its authenticated
sender as before. Unknown original IDs, unrelated authors/recipients and malformed
bindings cannot mutate state. Consume successful receipts without inserting chat
or gift-wrap inventory rows and without generating another receipt.

This is an internal Beacon control format, not a claim that ordinary NIP-17
clients implement it. Existing Receive and ReceiveWrapped message imports retain
their prior behavior; only explicit ReceiveVia returns a control packet. The
production direct Beacon RPC still acknowledges its recipient commit directly.

## Persistence and Concurrency

Add optional confirmed_at and receipts to the existing self-encrypted message
record. Each receipt retains the first verified signed-rumor ID and local
observation time per logical lane, sorted and capped at four. These are locally
authenticated delivery facts; the raw cryptographic packet is not a separately
exportable proof archive. Replays cannot grow state or replace first arrival.
Queued or failed outgoing messages can become Delivered after an authenticated
receipt. Already delivered messages preserve their earlier confirmation; legacy
messages with no observation timestamp retain their existing first path.

Receipt confirmation does not invent a delivery offer or change callback outcome
counters. A receipt-only lane can therefore confirm an externally forwarded
queued message with no local offer history. Keep forwarding acceptance and later
recipient confirmation as separate facts. Store at most four receipt references
alongside the original bounded recent attempt history; the worst possible body,
counters, times and receipt references fit the unchanged encrypted record bound.

A short invocation-owned mutex serializes receipt updates and callback
read/merge/write sections. Never hold it across network waits. Every callback
save reloads durable receipt evidence and merges the earliest known confirmation,
preventing a late accepted/failed result from reverting Delivered or erasing a
receipt. SQLite retains its existing single connection, durable transaction,
request slots, store/body/payload/queue limits and cancellation ownership.

Initial implementation, superseded by ADR-056 for return ownership: no durable
receipt outbox was added in this step. The caller owned returning the
packet through an admitted path. Lost replies are regenerated when the still
unconfirmed sender reoffers its original event to this boundary. Upstream
services may suppress duplicate publications, so original publication retries
alone do not guarantee another recipient callback. A production client must
retain/retry returned receipts and recover them across restart (for example,
through a bounded durable outbox or deliberate replay of stored recipient events)
before Internet capability can be advertised. This boundary does not establish
mailbox storage, retention, read status or reach.

## Private Presentation and Verification

Map observation time and bounded receipt references into the existing private
message API/CLI DTO. Lazy message details show recipient confirmation separately
from callback history, including receipt-only messages. Both languages use human
lane labels and a check mark plus words; details remain keyed through polling
and language changes. The initial core catalog and Home assets remain unchanged.
No public people/network fields or feature/milestone status is promoted.

Tests first failed on the absent receipt boundary/evidence. Core races cover a
receipt committing while its original forwarding callback remains in flight,
late acceptance preserving Delivered/history, direct and forwarded receipt
imports, restart persistence, duplicate regeneration, no control-event chat or
acknowledgement loop, failed transaction withholding a receipt, unrelated
authors/recipients/IDs, canonical control parsing, bounded replay and unchanged
worst-case cipher size. The real two-application private API test retains its
LAN/offline recovery assertions and adds signed receipt evidence without
replacing the earlier actual LAN confirmation. Browser rendering fixtures
exercise receipt-only and acceptance-plus-receipt messages in both languages
and themes at 320px with accessibility checks; controlled fixtures do not prove
a real Internet client. Final native races passed (Events 51.060s, command
26.791s, dashboard 4.943s, i18n 5.501s), and native lint reported zero issues.
The rebuilt real-delivery browser and full shell passed. Screenshot review
strengthened the shell matrix to select/assert actual product themes, since a
remembered Night preference overrides an emulated system Day preference. Both
languages/themes at 320px passed WCAG 2.2 AA and inspected current screenshots.

The complete isolated Linux gate exited 0 at staged source tree
`935012b0420fe736f05be40fb2c638baea545011`: format, zero lint issues, every race
package (command 28.840s, app 7.342s, Events 51.657s, i18n 3.454s, Links
89.884s, Sites/server 26.512s, dashboard 4.275s), version injection, all three
zero-CGO targets, optional tray and shipped scan. Only STATE/ADR evidence text
changed afterward. Terminal fixture cleanup is recorded in STATE; no unchanged
whole-suite retry, scheduling change, deadline increase or weakened assertion
obtained green.

S7, signed Internet endpoint lists/client, admitted receipt returns, named
mailbox quota/expiry, production reconciliation, WAN budgets and later
milestones remain unfinished. The native whole-suite timing blocker and the
owner's hold on publication/Actions/pushes/tags/releases remain open.
