# ADR-096: Session-Enabled Mailbox Transport

Date: 2026-12-03. Status: guarded serving, explicit client RPCs and role controls
implemented with focused native/browser smokes. Automatic delivery/recovery,
private In-mailbox evidence, mailbox-only/cautious path integration, relayed
mailbox client connections and full B2/B5 acceptance remain unfinished.

Mailbox is now a separately confirmed lighthouse role. It shares the existing
in-memory session, joined transport-generation restart and 512/32 capacity
ownership. It never restores permission from disk or grants rendezvous,
observation, relay or personal-message permission. The root installs the actual
Events store as a backend; accepting the role requires local Events readiness.
No independent store, listener, crypto implementation or service is introduced.

The native /beacon/mailbox/1.0.0 handler is installed only for that Run's captured
mailbox grant and a configured backend/record owner. An atomic readiness binding
prevents constructor/native-callback races. Published roles and private status
include mailbox only when this exact handler/backend/grant is available. A
failed Events owner makes mailbox unavailable while other native roles retain
their independent permission. A later session confirmation cannot revive the
former native owner. Role stop closes access; retained ciphertext keeps its
original expiry rather than being silently discarded.

Requests carry version 1 and one operation: store, page or delete. Duplicate,
unknown and mixed operation fields are refused before persistence. There is no
recipient field: retrieval/deletion use the Nostr key derived from the native
authenticated remote public key. Only a bounded NIP-59 packet can be stored;
Events performs the signature/ciphertext/expiry validation and durable commit
from ADR-095. A fetch is not deletion or recipient delivery. Responses contain
the named signed acceptance, a bounded ciphertext page, or deletion completion.
Internal store errors reset the stream without exposing SQL/private diagnostics.

Every handler needs current role/policy/connection admission, the existing
bounded request slot and shared per-peer/global exchange request/byte quotas.
Frame memory belongs to the native stream resource scope. The existing guarded
TCP/QUIC sockets continue counting encrypted payload against the root 59,000-byte
allowance. Handler/request contexts are bounded to ten seconds and follow both
Run and captured grant cancellation. Cleanup stops the stream watch before
canceling its own context; admitted work joins with the existing native owner.

Explicit StoreInMailbox/FetchMailbox/RemoveFromMailbox RPCs use a current verified
subject-signed mailbox record and an already authenticated matching connection.
They open no socket or hidden fallback dial. Wider connections retain their
exact native signed-record or approved-seed source, mailbox role, identity and
source context; signed-record leases must match the current record revision.
Standard multistream selection is watched by both caller and source lifetime.
No logical storage acceptance or socket success becomes a recipient ACK. The
caller in Events must verify the returned named commitment before storing user
evidence; automatic message-lane integration is not yet installed.

Pages now cap serialized data at 36 KiB, at most four envelopes, within the
original 64 KiB exchange frame bound. This leaves room for response framing and
avoids a pair of maximum packets producing an oversized frame. Cursor-based
continuation retains all unreturned entries. The 32 KiB individual event limit,
50 MB recipient/shared pool, 10,000-envelope cap and original transport limits
remain unchanged.

The existing private operator API and CLI now accept specifically confirmed
mailbox start/stop, including alongside the three other roles. Signed local
publication and verified provenance preserve the fourth sorted role. The lazy
Network card uses existing tokens/controls with English/bn-Latn copy, fresh
unchecked consent, original retention/shared limits and a clear statement that
automatic sending/recovery is still in development. It does not show a message
as In mailbox. Checked-in assets and the labelled static demo are regenerated.

Focused native evidence:

- TestMailboxNativeSessionSmoke: actual native guarded TCP and QUIC connections,
  real Events databases and subject-signed records; encrypted store/commit proof,
  sender cannot retrieve another recipient's entries, authenticated recipient
  fetch/consume/delete, forged recipient-field refusal, old native epoch cannot
  borrow new consent, and actual shared socket-byte bounds. Final pass: 0.846s.
- The initial combined diagnostic had a QUIC server startup exceed the original
  five-second readiness bound and fail cancellation join. An isolated QUIC pass
  and instrumented combined pass followed; no causative repair was established.
  Keep that failure/native startup qualification open. No startup/join bound was
  increased. The revoked-RPC check now supplies a shorter caller deadline rather
  than waiting the full unchanged production ten-second request bound.
- Existing exact-consent session/API/CLI smokes passed. Unsupported-role cases
  now use an actually unsupported role; mailbox still needs its own confirmation.
- TestLighthouseCommandControlsActualRolesSeparatelyInOneAppSession now starts
  all four real roles, withdraws mailbox while retaining the others, then stops
  the rest and confirms unchanged config; passed in 0.832s.
- mailbox.smoke.browser.cjs: one English/dark 320px real root flow passed, fresh
  consent, actual store readiness, declared limits, stop/32-slot restoration,
  unchanged config and no page errors/overflow. Active role screenshot inspected.
  Brand lint: zero errors, seven JavaScript-key capitalization heuristic warnings.

This is a serving/RPC checkpoint, not complete mailbox message delivery or
qualification of the earlier startup failure. No full gate, race/fuzz/browser
matrix, public relay call, new lab, PR, push, Actions, tag or release was used.
The complete handover and field/platform requirements remain active.
