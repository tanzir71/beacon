# ADR-133: New Native Beacon Connections And Persisted Reconnects

Status: outgoing connections with a live trusted observer implemented; cold
bootstrap, inbound and circuit topology integration remain open.
Date: 2026-12-03
Scope: B2/B5/B6, I5/I6/I7/I11; handover section 6.12; continues ADR-132.

## Admit a new socket with independent source authority

ADR-132 retained already authenticated domestic/provider Beacon paths when
Internet delivery was disabled. A new socket still failed the conservative
off-link admission checks, so an ordinary dropped connection could not reconnect.

New outgoing admission can now select Beacon permission from the same sealed,
current audience-bound topology and independently introduced live observer.
This only selects delivery policy. The target still needs its exact current
SDK-verified signed record or opaque approved seed receipt, expected secured peer,
one-use address reservation and source epoch. Existing shared dial/connection,
destination, handshake and byte limits remain unchanged. The seed worker carries
the verified subject key through its prefilter and existing persisted scheduler.
No default endpoint, probe, discovery worker or retry loop is added.

## Own the connection phase and its local network

A pending native route captures the observer's actual local IP, original
freshness deadline, matched curator expiries and independently cancelable observer,
observer-source and approval epochs. At most eight list dependencies are retained.
The opaque metadata exposes only its current approval context; it does not grant
I/O or broaden an introduced endpoint. Each policy check still reevaluates the
live exact target, audience, observer, conflicts and delivery permission.

TCP binds that local IP. An existing source-port reuse fallback may change the
port after a pre-connect bind/control failure, but preserves the required IP.
The maintained QUIC SDK prefers the owned unicast listener for its selected source
IP; the packet guard refuses a wildcard or other interface's UDP socket before
source/destination admission and every raw write. The actual authenticated
connection's local endpoint is checked again before handoff. No socket may borrow
topology established through another local interface.

Observer/source/approval withdrawal cancels the pending SDK operation. The
original freshness deadline cannot be extended by an answer during that attempt.
After successful authenticated handoff, the short dependency watches are stopped
and their context is canceled; the existing live established-source policy then
owns the connection. The old deadline cannot silently expire an otherwise current
established source. Cleanup retains endpoint ownership until native retirement.

## Focused smoke evidence and remaining scope

`TestBeaconOnlyNewTCPQUICAndPersistedReconnectSmoke` uses actual native peers,
SDK-secured connections, curator-signed approved v3 entries and real Identify/
Beacon observations. Its fixture initially exposes only the observer; ordinary
targets become visible after Internet permission is disabled. It verifies new TCP
and QUIC private delivery through Beacon, Internet-lane refusal, exact admitted
dial counts, wrong-interface UDP refusal and no logical Internet connections.

It then closes the actual TCP peer and waits for the original persisted 24-36
second retry before delivering again. It neither replaces the clock nor edits
stored due times, receipts, transport outcomes or the scheduler. Closing the
actual observer cancels a bound pending route; disabling the real approved list
retires all remaining native sources. The first integration run exposed secured
gater refusal of an admitted pending source; that boundary was fixed before the
passing run. The final selected Links smoke passed in 27.327s; signed metadata/
approval epoch revocation passed in 0.077s. Existing source-cancellation/rate-credit
and post-introduction policy checks passed in 0.096s. No extensive test gate ran.

This does not bootstrap a Beacon-only client without a current observer, qualify
dual-stack/NAT/field behavior, classify an inbound ephemeral source port or confer
a relay peer's scope on its circuit destination. Incoming fixture peers retain
their independently imported sender records and Internet permission. Those
implementation gaps, broader GP-5/GP-8/S7/defaults, desktop/install and release
requirements remain part of the full goal. No milestone or shipped ID is promoted.
No Actions, push, tag, signing, release, publication or remote config occurred.
