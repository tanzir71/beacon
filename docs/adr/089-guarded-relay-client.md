# ADR-089: Guarded Circuit Relay Client

Date: 2026-12-02. Status: client reservation and signed circuit routing implemented
with focused TCP smoke evidence. Hole punching, mapping and field qualification
remain open; this does not complete B5.

The existing host keeps the default relay transport disabled. Links explicitly
installs the maintained circuit-relay v2 client with the host's existing Noise,
Yamux, resource manager and connection gater, using the supported Fx injection
hook to retain its upgrader. No replacement cryptography, relay protocol,
bootstrap, public directory scan or independent relay dialer is introduced.

A destination's signed circuit address cannot introduce its relay. A bounded
worker examines at most four new connected candidates each tick. A candidate
must be an already authorized outbound direct native connection whose actual
authenticated key, peer ID and exact numeric TCP/QUIC endpoint match a current
stored signed self-record advertising the relay role. The record owner supplies
a revocable lease; the physical connection and current policy remain required.
An approved relay seed can exchange its signed self-record through the existing
authenticated record protocol. Source discovery wakes the existing record router.

Only one own reservation is maintained. The standard SDK performs HOP reservation
and voucher verification; the adapter also binds the voucher to the intended
relay and local peer. Reservation RPCs use an existing exact physical connection,
never peerstore dialing. Retries are bounded to once per minute per source.
Renewal occurs at three quarters of the current lifetime. Expiration is capped
by the SDK reservation, the signed source lease and one hour. Only the trusted
source's actual endpoint is advertised, never arbitrary returned relay addresses.
One live reserved circuit is prioritized within the existing four-address self
publication cap. Withdrawal removes it from the live address snapshot.

Outgoing circuit startup consumes an exact signed destination/approved-seed
receipt through AuthorizeAddressFor. This preserves the durable target retry,
one address claim and record/approval revocation without charging a second
physical WAN destination. The relay's already admitted native socket retains
its own original budget. The circuit separately uses the existing native
connection/resource scopes, shared dial rate and four startup slots.

Incoming STOP streams require this node's own active reservation and matching
authenticated relay identity and numeric IP. A reciprocal physical connection
may have an ephemeral remote port; this does not authorize another relay or IP.
The normal Noise handshake then authenticates the final remote peer. Admission
requires a current accepted-contact record or the exact public-serving epoch.
Personal-message reception remains a separate contact choice. Circuit-only
records can provide incoming contact authority without mistaking the relay IP
for the contact's direct listening address.

Raw and upgraded circuits retain both source lifetimes through actual native
cleanup. They preserve the SDK's limited-connection statistics. Existing app
streams use AllowLimitedConn together with NoDial, so delivery and ACKs can use
an authorized circuit without hidden replacement dialing. A nearby relay does
not establish the destination's topology: circuits count as Internet paths and
require current WAN policy. Policy withdrawal retires reservations/circuits.

SDK operation contexts are shorter than data connection lifetimes. In
particular, the SDK cancels its HOP stream-opening child context before Noise
upgrade. Our setup watch uses the caller's whole dial context and is detached
only after successful handoff. The independent source watches remain installed.
STOP control and native upgrade each have a bounded ten-second setup lifetime;
the SDK/server's standard circuit limits continue to apply to data forwarding.
Streams and startup slots remain owned until native Close/Reset completes.

The private status/CLI snapshot adds aggregate relay_client availability, own
reservation/expiry and circuit count, independently of public relay-serving
permission. It exposes no relay identity, voucher or geographic reach claim.
Both help catalogs explain the implemented route and remaining features.

The native smoke uses a real Beacon relay plus two Beacon clients. It verifies
unknown-relay refusal, automatic standard reservations, bounded publication,
a forced limited circuit, normal Beacon delivery and recipient ACK, independent
relay/destination record withdrawal, source-bound stream refusal and clean Run
shutdown. The existing server interoperability smoke and one real three-role
API/CLI smoke remain the only additional focused checks. No full gate, race/fuzz
run, browser matrix, Docker lab, push, release or publication is performed.

This evidence is loopback TCP. Numeric QUIC relay-source forwarding, reservation
renewal at real expiry, hostile load, WAN/NAT behavior, hole punching, router
mapping, mailbox, field/release qualification and the earlier observation burst
budget issue are not claimed complete. Exhaustive verification remains skipped
under the owner's smoke-only policy.
