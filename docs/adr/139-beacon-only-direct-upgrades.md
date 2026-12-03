# ADR-139: Beacon-Only Direct Upgrades

Status: implemented with focused TCP/QUIC smoke evidence. Different-network
NAT, field, platform and release acceptance remain open.
Date: 2026-12-03
Scope: B2/B5/B6, I5/I6/I7/I8/I11; continues ADR-138.

The guarded standard DCUtR owner previously required ordinary Internet delivery,
even when its authenticated destination and relay path were currently Beacon.
It also filtered a new direct candidate without the candidate subject's identity,
so it could not use independently curated Beacon direct endpoints.

The owner now requires an existing admitted limited connection with current
private send/reception permission. Either ordinary Beacon or Internet delivery
can enable coordination. Mailbox permission alone cannot enable a direct upgrade;
cautious mode refuses before admission. The existing SDK, scheduler, original
ten-second operation and durable per-computer retry ledger remain in charge.

Remote candidates must be in the current subject-signed record and pass the
identity-aware introduced-route policy. A provider-internal candidate additionally
needs exact currently approved direct-endpoint topology and Beacon permission.
The relay's address or country cannot supply the destination's direct scope.
Local provider-internal offers come only from the current signed self publication,
actual live owned address and independently trusted observation candidates.

Beacon candidate setup retains the original observer/list contexts, expiry and
local IP through the existing native dial proof. Revocation cancels the original
coordination operation; later curator approval cannot rescue it. Candidate
filtering and the SDK Connect adapter recheck the retained proof. An actual
authenticated direct connection still needs its independently owned signed source
and socket admission, and can outlive completed coordination. All connection,
byte, handshake, signature, destination, retry and cleanup limits remain intact.

Focused verification uses two actual Beacon clients and a separate actual
observation/relay server, with Internet disabled on all three. A local fixture
has no NAT to force initial direct failure, so its first introduction selects
only the signed circuit subset. Direct candidates remain the actual owned
listening sockets in the real subject publication and approved curator list.
The fixture neither enables private-address test policy nor shortens the initial
scheduler wait. It checks circuit messages/replies/HTTP, real standard direct
upgrade, destination-family accounting, direct private delivery after closing the
coordination circuit, durable retry and topology withdrawal cleanup.

The first 25-second observation was too short for the production initial retry
wait. Allowing that normal scheduler window proved the QUIC upgrade in 43.504s;
the operation timeout, persisted retry and SDK deadlines were unchanged. Existing
standard TCP interoperability, unsigned/DNS candidate refusal, cautious refusal
and no-introduction checks passed in 2.231s. The final Beacon TCP upgrade and
existing circuit smoke group passed in 49.613s (TCP upgrade 44.20s, including
the production initial wait). No full gate or broad test matrix ran.

These are local service/transport facts, not a claim of physical NAT traversal
or full B5/GP-5/GP-8 acceptance. Different-network failover, S7/default selection,
desktop/install, field and release requirements remain in the full goal. No
Actions, push, tag, signing, release, publication or remote configuration change.
