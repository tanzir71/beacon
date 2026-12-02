# ADR-100: Forwarded Mailboxes and Startup Notification Ownership

Date: 2026-12-03. Status: guarded forwarded mailbox clients and one reproduced
native startup deadlock implemented/fixed with focused smoke checks. Whole native
gate stability, broader NAT/capacity/platform and field acceptance remain open.

Mailbox-only permission now admits separately introduced relay infrastructure as
transport authority. The current signed/approved source must claim Relay; an
address embedded in a mailbox's circuit record never introduces that relay.
Existing direct connections, exact source leases, persisted retry admission and
shared connection/handshake/encrypted-byte limits remain required. This grants
neither a mailbox identity nor a private-message path. Native socket sources
record the restricted transport purpose separately from the source's role bits.

Relay reservation and circuit ownership can run while ordinary Internet/private
delivery is disabled. Circuit destination admission additionally requires the
current introduced Mailbox role. The SDK's Noise identity binds the end peer;
the relay cannot assert a replacement mailbox key. Incoming reservations admit
only the existing bounded handshake until secured admission binds a permitted
source or this Run's explicit mailbox-serving grant. Atomic admission flags keep
handshake/data policy checks independent of mutable identity setup. Existing
two-minute/128 KiB relay circuit limits remain unchanged.

A physical incoming relay connection can be used only with its independently
verified current Relay record, secured peer ID, matching IP/transport and live
restricted source context. Its canonical signed listener address is retained
separately from its actual ephemeral source port. HOP/STOP streams still use that
exact physical connection and the current reservation; there is no peerstore
fallback dial. A signed source/approval change, connection close, expiry or owner
shutdown cancels dependent reservations and circuits.

Private reception additionally records whether the incoming authority came from
the existing personal-message choice. A Mailbox/Relay role or infrastructure
connection cannot silently become personal reception permission in ordinary WAN
mode either. Current cautious/private-path checks remain in place. No public role
is enabled, permission saved, new service/socket owner created or crypto added.

Mailbox selection now includes limited connections and prefers direct ones when
both exist. Every selection and RPC checks the mailbox's current signed role,
secured end key, exact record/approved destination authority and a separately
current relay source. The canonical relay hop must appear in the mailbox record.
Requests bind cancellation to the circuit's lifetime and explicitly permit that
known limited connection with NoDial. The forwarding node is never presented as
the retaining mailbox. Store acceptance still passes through the runtime/Events
packet-ID, recipient and named-mailbox verification; fetched data uses the same
durable receive and receipt boundary. Existing private API/CLI/UI fields suffice.

During implementation, unchanged five-second readiness and cancellation-join
bounds failed before circuit setup. A captured stack identified this exact
startup deadlock: prepareRecordExchange subscribed with SDK buffer size one;
prepareRelayClient synchronously added /p2p-circuit; the SDK address manager
blocked emitting another address event while its synchronous Listen callback
waited for address refresh. The publication consumer had not started yet, so
Run could reach neither Ready nor its cancellation cleanup.

The subscription is now drained immediately during preparation by a joined,
panic-contained Links worker. It retains one coalesced address-change hint for
the later publisher, which reads actual latest host addresses only after native
setup. SDK subscription capacity stays one. No readiness, cancellation, retry,
traffic or resource limit was increased. Closing/cancelling owns and joins the
early drain as well as publication. A deterministic real-SDK event-bus smoke
emits four synchronous address changes before publication starts and verifies
both completion and retention of the latest hint. Temporary stack logging was
removed. This fixes the captured failure mode, not all previously unqualified
native/default-scheduling acceptance.

Focused evidence:

- Real native TCP circuit mailbox smoke passed in 1.33s (package 1.374s). Its
  relay and mailbox have separate signed records and session grants. Both
  mailbox clients disable ordinary LAN/WAN permission; one relay connection is
  genuinely incoming. The mailbox exists only as a limited end-to-end circuit
  at the caller. Relay identity exclusion, no implicit relay introduction,
  contact-circuit rejection before native dialing, private-delivery rejection,
  signed retention bound to the submitted outer ID, recipient-scoped fetch,
  actual recipient receipt, commit/delete, relay-source withdrawal and unchanged
  encrypted-byte bounds are exercised. An ordinary-WAN check also proves that
  the incoming relay grant is not personal reception permission.
- The incoming fixture uses a valid independently signed introduction newer than
  its automatic initial publication, avoiding incidental replacement of that
  fixture's exact source lease while background target dialing is suppressed.
  Earlier incoming-reservation and startup attempts failed; no unchanged retry
  is counted as a repair. Broader reconnect/renewal acceptance remains open.
- After the early-drain change, combined existing mailbox-only TCP/QUIC smoke
  passed: TCP 0.35s, QUIC 6.56s; the event-bus reproduction passed in 0.05s
  (combined package 7.030s). Existing per-service timing assertions were intact.
  These are scoped results; the native full-gate limitation remains open.
- Catalog parity passed in 0.024s. One English/dark 320px cautious mailbox-role
  browser smoke passed with fresh consent, actual readiness, stop/32-slot
  restoration, unchanged config and no overflow/page errors. Updated active
  copy was rendered and inspected; generated demo catalogs are current.

No full gate, broad race/fuzz/browser matrix, external lab, public relay, PR,
push, Actions, tag, release or publication ran. Next work includes remaining
spoken invitations and B2/B5 end-state integration/acceptance; guest joining,
peer sites, saved-copy/shelf and later handover milestones are still incomplete.
