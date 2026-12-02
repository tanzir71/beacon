# ADR-102: Host-Held Phone Identities and Session Boundaries

Date: 2026-12-03. Status: backend foundation implemented; B3 remains unfinished.

The handover requires each joined phone to have its own identity, held by the
host, and forbids guest authority over dashboard mutations. The existing Events
owner now provides the key/session foundation. This checkpoint does not expose
a phone HTTP interface, generate a join QR, claim GP-3, or mark phone joining
shipped. The Join screen, host-readability disclosure, cookie/PIN integration,
Reachable now, per-identity messaging and actual phone browser flow remain work.

## Authority and storage

Only a specific operator action may issue an invitation. The Events Run keeps
at most eight hashes of pending 256-bit random capabilities. They are single-use
and expire after ten minutes. The raw capability is returned only to its creator
and is excluded from ordinary JSON projection. Pending invitations are not
persisted, so a restarted Run cannot restore unused join authority.

A successful claim creates a fresh SDK-backed identity distinct from the host
and other joined phones. Its scalar, local name and identity metadata are
NIP-44 self-encrypted to the host identity in the existing Events database.
Session CSRF material and authenticated session bindings use separately typed,
host-encrypted records. Session credentials are stored only as SHA-256 hashes;
the fresh raw credential is returned only at join and excluded from ordinary
JSON. Future HTTP integration must put it in an HTTP-only session cookie, not
deliver a signing key to browser JavaScript.

The claim's guest key and session commit in one FULL-synchronous SQLite
transaction. The invitation is consumed only after commit. Concurrent claims
serialize at the current Run's bounded invitation set, so one can succeed;
failed validation or a rolled-back transaction cannot consume the invitation
or leave an orphan key. Expired sessions are pruned during successful join work.
Retained keys are capped at 32; stored sessions at 64. No live identity is evicted
to make room, and revoking sessions deliberately retains the host-held key.
Key-forgetting/retention controls must be designed with the future message owner.

Authenticated session and guest records bind their clear SQLite indexes back to
encrypted digest/public-key/expiry values. Moving a session to another indexed
guest cannot select that guest's key. The key's scalar, canonical spelling and
derived public key are checked through the same identity import as the main
installation key. Authentication also checks expiry and rejects a clock before
session creation. Session mutation authorization additionally requires that
session's constant-time-compared CSRF secret.

Every future phone operation must resolve its credential inside the actual
Events-owned operation. The public identity projection is not an authorization
object that a caller may pass back to select an acting identity. The internal
lookup returns its key only inside Events; no public method exports a scalar or
signing capability. Ordinary phone metadata cannot become operator authority.

The existing Events owner-proof initialization includes both new tables when
refusing unowned pre-existing data. Startup authenticates the bounded guest and
session rows, checks limits, duplicate/orphan bindings and creation-time ordering.
The existing database page bound and operation slots remain unchanged. There is
no new supervisor service, listener, worker, runtime dependency or cryptographic
primitive. `identity.FromSecret` uses the existing strict scalar validation and
maintained SDK constructors; file loading now calls that same constructor.

Joined sessions currently last thirty days, matching the existing PIN session's
duration. They and their host-held identities survive a restart under the same
host key. A phone can revoke its own session with its session CSRF credential;
the operator capability can revoke all sessions for a guest. Neither operation
changes another phone's access or grants network permission. These Go APIs must
not be exposed under an arbitrary caller-supplied guest public key.

## Dashboard boundary

The application's outer dispatcher now requires the actual loopback operator
capability for every non-GET/HEAD request in `/_beacon/api`, before routing to
any UI or hosting backend. This covers older hosting controls and future API
paths as well as the already-protected message/network/contact routes. A public
dashboard CSRF token, a guest cookie, or the guest's raw credential supplied as
the operator header is insufficient. The paired local operator retains its
existing origin/CSRF-protected controls. The PIN gate remains unchanged.

Future guest mutations need a separate phone API namespace with their own
session/CSRF/origin checks and identity-scoped callbacks. They must never fall
through to these operator APIs. Site applications' own URLs are outside this
dashboard boundary and retain their existing behavior.

## Next integration, without identity substitution

The phone screen must say before joining that messages and keys are held on
this computer and that its owner can read the messages. It must work over a
plain-HTTP LAN origin, without a service worker or install prompt. The QR should
carry its one-use token in a fragment so ordinary request URLs/referrers do not
publish it. LAN URL selection, the existing PIN policy and cookie boundaries
still need implementation and focused proof.

Message creation, reads, receipts and queues must belong to the phone's own
identity. Do not send a phone's text as the desktop identity to make GP-3 appear
to pass. Existing native receive checks bind packet authors to secured peers;
hosted identity routing needs an explicit authenticated model rather than
disabling that check. Shared network/resource ownership must remain intact.
Phone-to-host chat alone must not redefine the complete phone/network objective.
The full handover goal, including B2/B5, peer sites, offline shelves, safety and
release/platform work, remains unchanged.

## Focused evidence

- `TestPhoneSessionStoreSmoke`: two distinct phone identities, concurrent
  single-use claims, host key recovery, encrypted rows, own-session CSRF,
  credential JSON exclusion, index substitution refusal, session expiry,
  durable reopen, unused-token Run revocation and independent logout/revocation.
- `TestPhoneInviteExpiryAndBoundsSmoke`: expired invitation refusal, bounded
  pending invitations and cancelled-operation refusal. Latest combined Events
  package run: 0.156s.
- `TestPhoneGuestDashboardBoundarySmoke`: the actual four-service Runtime with
  its actual Events owner produces a valid guest session. Representative old,
  current and future dashboard paths reject POST/PUT/PATCH/DELETE from that
  guest despite a valid dashboard CSRF token; the real local operator can still
  invoke its origin/CSRF-protected rescan control. Latest package run: 0.094s.
- Existing installation-key persist/reload and malformed-scalar smoke passed
  after constructor extraction (package 0.080s); catalog parity 0.032s.
- The actual three-application spoken CLI/API smoke still passes with the new
  schema and global operator gate (package 0.777s).

Only focused smoke checks were run, per the owner. No new phone browser/UI
claim, full gate, race/fuzz/matrix, external lab, PR, remote push, Actions, tag,
release or publication is included. No B3 milestone flag or landing feature ID
is promoted by this foundation.
