# ADR-088: Session-Enabled Circuit Relay Service

Date: 2026-12-02. Status: server forwarding implemented with minimal smoke proof;
automatic client relay routing, hole punching and full B5 acceptance remain open.

Links can offer the maintained libp2p circuit-relay v2 service after a specific
`relay` confirmation in the current app session. It is a third independent
lighthouse choice alongside observation and rendezvous. Role changes revoke the
captured shared native epoch; a former host cannot borrow a later grant. Consent
is never saved. The actual installed service, rather than the requested choice,
controls the signed self publication and active-role snapshot.

The relay runs on the existing guarded host. It adds no listener, resolver,
bootstrap, DHT or independently authorized dialer. Its host adapter permits only
the standard STOP protocol to an already connected destination using WithNoDial.
The ACL checks live session permission, current path policy and an existing
authorized native connection. Public serving permission does not create a human
contact or grant personal-message reception. Non-directory WAN roles continue
to serve only their signed self record, never the client directory.

The SDK uses standard HOP/STOP framing, signed reservation vouchers and normal
end-to-end connection security. No replacement handshake or cryptography is
introduced. Reservations are bounded to 512, eight per IP and the SDK's
32-per-ASN constraint; its ASN helper uses an embedded dataset without network
lookups. Reservations expire after one hour. Each peer has at most four circuits,
and each circuit is limited to two minutes and 128 KiB per direction with 2 KiB
copy buffers. The existing 64-stream, 16-request, eight-stream-per-peer, 32 MiB
resource and shared destination/socket-byte budgets remain stronger outer limits.
The 512-connection profile is still shared with the other connection owners.

The SDK returns from its control handler before its proxy workers finish. Relay
streams therefore retain separate ownership through Close/Reset; their lifetime
belongs to the exact serving epoch, not the short control request context. A
ten-second control timer covers setup only. SDK circuit deadlines cover forwarding.
Read/write guards recheck current policy, and withdrawal resets owned streams.
Shutdown interrupts graceful closes, retires the SDK and joins tracked native
work before the host/resource manager is released. A later consent cannot revive
an old stream or reservation service.

The private API and CLI expose bounded aggregate reservation/circuit counts,
forwarded payload counters and configured limits. Those counters are not wire
bandwidth or recipient-commit evidence. The lazy Network card has its own fresh
relay checkbox and start/stop actions, explains the shared limits and separates
serving other peers from automatic client routing. Both catalogs and the labelled
demo are regenerated. The legacy singular role identifier remains rendezvous;
roles/active_roles remain authoritative. Stopping one choice preserves others.

Minimal native smoke uses two real SDK clients and the Beacon server, verifies
the standard reservation voucher/limits, forces an actual limited circuit and
round-trips an application payload over it. It checks default-off behavior,
missing-consent refusal, signed relay publication, aggregate ownership, no human
contact creation and no private-message callback. Withdrawing permission resets
the open circuit rather than merely timing out a read. A new consent is refused
by the still-running former host. This is loopback/TCP interoperability evidence,
not WAN, QUIC forwarding, NAT or throughput qualification.

One real API/CLI flow enables all three roles and withdraws them independently
without changing configuration. One English/dark 320px browser smoke checks fresh
relay consent, actual activation/limits and stop with 32-slot restoration. The
image was inspected. No broad race run, full gate, accessibility matrix, external
lab or publication was performed under the owner's smoke-only direction. Run
names and remaining work are recorded in STATE.md.
