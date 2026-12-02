# ADR-097: Named Mailbox Sender Evidence

Date: 2026-12-03. Status: introduced, connected mailbox sending and durable
sender evidence implemented; focused smoke checks only. Recipient recovery,
mailbox-only/cautious native routing and relayed mailbox clients remain open.

The application now offers a Beacon mailbox lane when an introduced mailbox is
already connected. Links inspects at most the existing 512-connection ceiling,
deduplicates secured Nostr identities and returns at most four current signed
mailbox targets. Selection reads local records; it creates no connection or
peerstore discovery. Each RPC repeats exact signed-role, address, identity and
live source admission. Existing policy, request, memory and byte budgets apply.
Limited circuit connections are still refused. Wider native transport still
requires the existing WAN permission: this does not implement cautious mode or
Beacon-only WAN mailbox permission.

The runtime tries those bounded targets within Events' existing two-second
offer context. An acceptance must verify against the actual selected mailbox
key, recipient, submitted outer event ID and current retention time. Events
independently validates the signed packet and acceptance before retaining its
own private fact. Bare transport acceptance is insufficient. No new crypto,
remote endpoint, service or persistence owner is added.

Mailbox facts live in the existing self-encrypted sender message. At most four
facts are kept, sorted and deduplicated by logical lane/mailbox key, retaining
the later expiry. Startup/read validation checks historical signatures and
field bindings; current time affects presentation rather than invalidating an
otherwise authentic expired private record. The verified packet-to-commit
binding is established before insertion; the local encryption authenticates
its subsequent association with that sender message.

Canonical status stays Queued until the existing recipient-commit proof makes
it Delivered. Queue admission, offline export and retry ownership therefore
continue while a mailbox holds a copy. A live signed commitment projects
In mailbox, its path, mailbox key and deadline in the private API/CLI. Expiry
projects Queued again. A live commitment suppresses repeat offers on that same
mailbox lane, while other lanes remain eligible; late results merge evidence
without downgrading an existing recipient receipt. A mailbox commitment never
creates a first device path, device confirmation time or recipient receipt.

The lazy message view displays the named mailbox and expiry in English and
Banglish using existing layout/theme resources. It shows no delivered checkmark
for storage and hides stale or superseded mailbox presentation. The labelled
demo and generated assets/catalogs are current.

Focused evidence: Events smoke covers actual signed storage, queued retry/
offline ownership, suppression of duplicate stores, expiry, restart, actual
recipient receipt supersession, late-result merge and recipient-mismatch
rejection. One real two-app native/CLI/browser flow sends to an offline key
through a specifically enabled, signed and introduced mailbox and inspects the
English/dark 320px display, private qualified fields, absence of recipient proof,
unchanged configuration and no overflow/page errors. No extensive matrix,
external relay, new lab or publication was used.

Automatic recovery must fetch only from introduced authorized mailboxes, pass
each packet through Events' durable receive/receipt boundary, and delete only
after successful local commit. Receipt return routing and bounded mailbox
polling/continuation, source revocation, cautious/native routing, circuit
clients, native startup qualification and full B2/B5 field acceptance are still
required. The earlier native startup failure remains unqualified.
