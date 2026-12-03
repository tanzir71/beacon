# ADR-137: Beacon-Only Public Role Control And AutoNAT Callbacks

Status: role-control and trusted callback integration implemented; personal-source
handoff, direct upgrades, broader NAT/platform/field and release work remain open.
Date: 2026-12-03
Scope: B2/B5/B6, I5/I6/I7/I8/I11; continues ADR-136.

## Let explicit roles serve their control protocols

Role readiness already allowed Beacon delivery, but incoming off-link admission
still required ordinary Internet permission. A Beacon-only lighthouse could not
serve an unknown client's observation, directory or relay control request.

Actual accepted TCP/QUIC control sources now retain the secured identity, socket,
current public-role context and existing physical resource/byte ownership. The
current session grant and implemented role readiness are checked on transport
and protocol use. This supplies control permission, not personal-message/site
permission, contact status or geographic evidence about an incoming client.
Role-specific handlers still gate each operation; stopping a role retires its
owned sources. No saved role setting can manufacture this session grant.

Explicit standalone roles retain the same native byte guards even without an
ordinary WAN permission callback. Serving an unknown public-control peer does
not independently authorize client-side use of that peer as a Beacon relay;
that use still requires its own current delivery-family or mailbox permission.

The SDK relay access controller supplies no local endpoint. Its bounded lookup
can identify an actual accepted control socket, but cannot supply private-family
or geographic authority. Ordinary private and circuit destination checks stay
independent. Rendezvous record sharing now follows its actual explicit directory
grant; non-directory roles remain limited to their signed self record.

## Bind a callback to the current trusted observation

The AutoNAT client can now use a currently admitted Beacon observer with Internet
delivery disabled, including in cautious mode. It waits for actual signed self
publication and current family proof. Callback permission binds the requested
observer's original endpoint, actual secured peer ID/IP, current source/probe
context and observed local interface. It cannot borrow another interface or add
that observer to the personal incoming map. Callback connections cannot supply
private-message/site or application record/directory permission.

The observation server's separate SDK host has no listener and only the callback
protocol. Its dial authority follows this Run's explicit observation grant and
one admitted request, independently of ordinary message delivery settings. The
exact current subject signature, same actual requester IP, selected signed
address, original persisted one-use receipt and shared destination/handshake/byte
limits remain mandatory. An unsigned protobuf or a new grant cannot widen an old
request/host's authority.

Provider-internal candidates use the maintained SDK's private-address option.
The public handler is installed only for the explicit observation role, and its
guard restricts the SDK to that exact signed same-IP candidate set. No range scan,
resolver, default endpoint or general private-address dial permission is added.
The original ten-second operation and two-minute server throttle remain unchanged.
Snapshot reads neither probe nor renew results; unavailable source/family proof
cannot retain positive callback evidence.

## Preserve SDK event ordering and owner boundaries

The first real TCP callback passed, while QUIC and cautious mode reported no SDK
servers. The SDK's Identify subscriber could run before the application's audience
classification subscriber. Filtering the peer store on that later classification
hid the already admitted observation role; no later protocol change repaired the
SDK's server set. The peer-store adapter now exposes the independently admitted
observation-role source. The probe owner separately requires live delivery-family
proof before requesting. No SDK internals, signatures, protocol facts or transport
results are changed or synthesized.

Each endpoint owns its own teardown. Server role withdrawal proves server-local
permission withdrawal and joined resource retirement. A remote QUIC peer may not receive
the final close after serving stops, so it cannot assume that remote action has
already retired its local socket. The smoke separately withdraws the client's
approval to prove client-local retirement and stale-evidence removal. Recent
answer timestamps are preserved rather than renewed by reads or role assumptions.

## Focused evidence and full scope

`TestBeaconOnlyObservationCallbackSmoke` uses actual TCP, QUIC and cautious
clients, SDK AutoNAT, curator signatures/approval, current subject publication,
signed callback receipts and the production provider-internal address policy.
Internet permission is always false on both ends. Each verifies the owned
address, charges the original callback destination, refuses personal reception,
joins callback cleanup and separately verifies role/approval withdrawal.

The actual three-peer circuit fixture now also disables Internet on the relay;
both clients still cold-bootstrap, reserve it, exchange private payloads/replies
and HTTP, while direct personal traffic to the public operator remains refused.
The rendezvous smoke adds an actual Beacon-only server and verifies third-party
signed record discovery, no contact/private permission and grant retirement.

Final focused callback/circuit/directory/source checks passed in 9.336s. Existing
native mailbox and mailbox-only smokes passed in 7.819s. The existing unsigned
callback and old-permission refusal checks passed in 0.263s. The standalone
Beacon-only directory and source refusal smoke passed in 0.288s. The final
relay-use guard plus those directory/source checks passed in 5.538s. Only focused
smoke checks ran; no broad gate, stress/race/fuzz matrix or deadline relaxation.

Personal-source handoff from existing public-control sockets, Beacon direct
upgrades/hole punching, different-network NAT/GP-5/GP-8/S7/default qualification,
desktop/install, field and release work remain in the full goal. No milestone or
shipped ID is promoted. No Actions, push, tag, signing, release, publication or
remote configuration change occurred.
