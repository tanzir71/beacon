# ADR-095: Durable Encrypted Mailbox Storage

Date: 2026-12-03. Status: storage/acceptance boundary implemented with focused
native smokes. Guarded mailbox serving/client recovery, session role controls,
sender In-mailbox evidence and complete B2/B5 integration remain unfinished.
The public mailbox role is still unsupported and off.

The handover requires ciphertext-only mailboxes, 50 MB per recipient, 14-day
expiry and a named mailbox fact before the UI may say In mailbox. Ordinary
transport acceptance cannot supply that fact. Events now owns the persistence
boundary inside its existing installation-bound, pure-Go SQLite invocation.
No network listener, public handler, independent service or saved permission is
introduced. Subsequent transport handlers must bind requests to their captured
session/policy context and derive fetch/delete recipients from authenticated
connections; these local storage methods do not establish remote authority.

Only bounded SDK-signed NIP-59 gift wraps with one canonical recipient are
accepted. Public envelope IDs/signatures and NIP-44 v2 framing are checked; the
mailbox never decrypts/authenticates the recipient's inner seal or rumor. Framing
checks reject bare signed plaintext, unsupported versions and malformed base64;
they cannot establish a ciphertext's MAC without the recipient key. Actual
cryptography remains in the pinned Nostr/NIP-44/NIP-59 SDK.

The recipient maximum is 50,000,000 canonical envelope bytes, with an additional
50,000,000-byte shared mailbox pool and 10,000-envelope ceiling. These are
maximums, not reserved capacity promises. The existing 32 KiB packet limit,
128 MiB SQLite page ceiling, local request slots and primary message bounds are
unchanged. Full capacity refuses new storage without evicting retained entries.
Count/recipient/global admission, encrypted insertion and duplicate handling
share one transaction; no acknowledgement escapes before FULL-sync commit.

Rows contain SDK NIP-44-to-self encrypted envelope/commitment records. Routing
indexes retain event ID, recipient, size and expiry; private message bodies are
never decrypted or copied into mailbox records. The existing installation owner
proof covers adoption of mailbox tables as well. Startup authenticates every
bounded row, packet signature, signed acceptance, indexed-field binding and
aggregate quota before readiness, using the existing bounded verifier. A wrong
installation key fails closed. There is no new key, database file or crypto fork.

Each acceptance names the mailbox key, exact envelope ID, recipient, original
acceptance time and expiry. Its application-specific Nostr event proof binds
those fields through deterministic d/e/p/expiration tags and the mailbox's
existing SDK signer. The d identifier includes the envelope ID. Proofs are
private Beacon commit artifacts, not general NIP-78 relay publications, device
receipts or evidence of external reach. Duplicate offers return the original
proof/deadline rather than extending a promise. Signing/encryption/insertion or
commit failure cannot return a usable acceptance.

Retention is at most 14 days from initial acceptance; a valid earlier NIP-40
expiration is honored. Malformed/duplicate/past expiration is refused. Expiry
is rechecked before commit and during page construction. Expired rows are not
offered, even while physical cleanup waits. Indexed cleanup runs in the existing
Events loop on a one-minute schedule, with a two-second operation bound; a
timed-out attempt can retry after five seconds. Startup/new storage also prune
expired rows. Expiration is not a promise of secure media erasure.
These semantics follow [NIP-40](https://github.com/nostr-protocol/nips/blob/master/40.md).
Framing follows the version/minimum-size requirements in
[NIP-44](https://github.com/nostr-protocol/nips/blob/master/44.md); no MAC/decryption
implementation is duplicated here.

Recipient pages use stable envelope-ID cursors, at most four entries and the
existing 64 KiB exchange frame bound. A fetch does not delete anything. Exact
recipient/ID deletion is separate and intended only after durable recipient
consumption. Mailbox records are separate from private Messages, WrappedEvents
and the sender's existing delivery state. Only the existing recipient-signed
receipt can mark Delivered; named storage acceptance alone leaves Queued until
the future private In-mailbox evidence integration is implemented.

Focused CGO-disabled Windows evidence: TestMailboxStoresOnlyCiphertext and
TestMailboxExpiryAndInvalidPacketSmoke passed together in 1.231s. They exercise
genuine sender/recipient gift wraps and the real Events-owned database: signed
named acknowledgement, stable duplicate proof/expiry, recipient isolation,
encrypted on-disk bytes, unchanged queued state, restart retention, exact owner
key refusal, foreign-delete refusal, recipient consume/receipt delivery, final
retirement, signed plaintext/oversized/malformed/expired rejection and actual
shorter-expiry passage. This is not full-capacity/hostile-load or network proof.

No mailbox role is advertised/enabled, no private-message status is invented and
no UI/browser asset changes are needed for this backend checkpoint. No public
relay calls, default-list approval, routed/NAT lab, full gate, broad tests,
PR, push, Actions, tag or release was used. Native transport/session/client/UI
integration, sustained quota/recovery behavior, S7 and the full handover remain.
