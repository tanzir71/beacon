# ADR-026: Signed LAN Announcements And Read-Only Legacy Discovery

Status: accepted for B1 implementation, 2026-11-25. No milestone or field-test
completion is implied.

Handover 6.3 requires mDNS plus signed UDP broadcast, with no display name in
plaintext and at most one broadcast per five seconds. It also requires a
read-only listener for the prototype discovery format on UDP 50504 for one
release. The initial LAN transport supplied mDNS and authenticated streams;
this decision adds both missing datagram paths to the same Links lifetime.

## Modern announcement

IPv4 announcements target UDP 50505. The frame is BEACON3|DISCOVER| followed by
the existing library's serialized signed
[libp2p peer-record envelope](https://github.com/libp2p/go-libp2p/blob/v0.52.0/core/record/envelope.go).
The installation key seals a PeerRecord containing its peer ID, direct listener
addresses and Unix-nanosecond sequence. No custom signature or cryptographic
construction is introduced. There is no display name, profile or message body.
This short-lived LAN hint is not the later persistent B4 peer-record schema.

Broadcast destinations are derived only from current up, broadcast-capable
IPv4 interfaces. Loopback, point-to-point-sized prefixes and IPv6 are excluded
from production targets; IPv6 discovery continues through mDNS. At most eight
distinct subnet broadcasts are retained. A single announcement rotates through
them every five seconds, globally per Service, rather than multiplying the rate
by the interface count. The send clock survives a supervised Links restart.
This secondary-interface rotation does not promise a sub-five-second UDP-only
discovery bound on every multihomed topology; mDNS remains enabled normally.

Each transmission binds a temporary UDP socket to one actual listener IP and
advertises only that IP's addresses. This prevents route/source selection from
invalidating a record when several local addresses share a subnet. The policy
owner checks source and destination against its interface snapshot before I/O,
and the service's broadcast admission happens before opening the sender. Its
one-second write deadline and service cancellation bound and join the sender.
There is no DNS lookup, external probe or public host/address literal.

Receivers accept at most 1,200 bytes, four addresses, a 30-second-old sequence
and five seconds of future clock skew. They verify the standard envelope, the
signer's peer ID/key type, canonical record payload, direct on-link transports
and exact packet-source IP binding. Zero ports, duplicates, DNS/relay/WAN paths,
wrong identities, tampering and old/replayed sequences are refused. Valid hints
enter the existing bounded discovery queue and policy-controlled TCP/QUIC dialer.
Only the existing authenticated stream handshake can create reachable peer
evidence or a Nostr messaging identity.

## Legacy observation

UDP 50504 accepts only the bounded BEACON2|DISCOVER|id|name|port format from an
on-link source. IDs, UTF-8 names, control characters and canonical nonzero ports
are checked. Beacon never emits that format, replies to it or dials its port.
Names and identifiers in these unsigned observations carry no authentication.

At most 64 legacy observations and 256 signed-hint sequence entries are held in
memory, with two-minute freshness. Input admission across both listeners is
64 packets per second. A full queue/cache drops new input; it never grows an
unbounded worker or address set. Legacy observations are separate from modern
authenticated peers, marked legacy in the people API, scoped by source/id and
assigned no messaging key, libp2p peer ID or reachable=true claim. Both languages
explain their unsigned status and disable their Message button.

## Lifetime and proof

Both discovery ports use UDP address reuse so broadcasts can reach multiple
installations on one host. This option is never applied to HTTP or peer-stream
listeners. Binding failure is explicit Links failure, not an empty successful
discovery snapshot. Readers, the rotating sender and cancellation callbacks are
owned/joined by Links; unexpected worker errors or panics return to its supervisor.
Shutdown clears presence and closes both listeners. Windows WSAEMSGSIZE and the
Unix equivalent mean a dropped oversized datagram, not a service failure.

Native socket tests cover tampering, identity/source/time mismatch, replay,
input/cache bounds, no plaintext display name, read-only legacy reception,
source selection, shared loopback broadcast, restart/failure cleanup and a real
legacy packet reaching the people HTTP API. The Windows oversized-packet test
failed first by stopping Links, then passed with truncation handled as input.
The UI browser suite checks unsigned labels, disabled messaging, locale changes,
themes, accessibility and 320 px wrapping, retaining existing operator and
message/hosting checks. Generated assets remain below the unchanged 100 KB cap.

The opt-in TestDefaultSignedBroadcastAcrossLANNodes uses two isolated LAN
containers with mDNS disabled and default listeners/broadcast destinations.
Their shared fixture volume contains expected public identities and readiness
barriers, never connection addresses or introduction calls. It requires
reciprocal authenticated discovery within five seconds and acknowledged signed
event payloads. It is transport/discovery evidence, not encrypted-message,
Internet, NAT-matrix, all-platform field or whole-B1 completion evidence.

No new direct dependency was added. The existing x/sys Windows error constant
identifies truncation; signing remains in the pinned libp2p library.
