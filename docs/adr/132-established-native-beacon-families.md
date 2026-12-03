# ADR-132: Established Native Beacon Delivery Families

Status: established outgoing connection integration implemented; bootstrap,
new-connection, inbound and circuit topology integration remain open.
Date: 2026-12-03
Scope: B2/B5/B6, I5/I6/I7/I11; handover section 6.12; continues ADR-131.

## Real routing gap

The gater treated every off-link native socket as an Internet delivery path,
including connections whose approved, audience-bound lighthouse evidence had
already established domestic/provider scope. Disabling Internet delivery then
stranded that known Beacon connection. Relabelling a peer alone would not fix
stream selection, byte admission, private reception, HTTP ranking or policy
retirement. The main config watcher also restarted Links on delivery changes,
discarding the live source/observer evidence needed to retain such connections.

## One current authority view for established sources

The existing signed-seed worker publishes its at-most-eight opaque authorities
to an immutable atomic policy view. The existing Identify owner publishes its
authenticated introduced observer, exact remote/local endpoints, observed
audience address, source epoch and owner lifetime. Existing authenticated Beacon
answers may sustain that same TCP observer; QUIC still requires fresh Identify.
The sixty-second/future-skew rules, exact curator signatures, source expiry and
revocation remain. No new worker, timer, probe, callback registration, default
endpoint or dial is added.

Only after the actual SDK transport establishes the secured expected peer is
its admitted source associated with that live capable connection. The policy
view requires its secured identity, original exact remote endpoint, current
source, matching local IP and matching current introduced observer in the same
approved audience-bound list. Conflicting claims, abroad, missing/expired
metadata, canceled observer ownership, source withdrawal or endpoint changes
cannot supply a Beacon classification. No record's self-claimed bucket or
unverified address determines geography or permission.

For that established source, domestic/own-network classification selects Beacon
delivery and its permission; other wider classifications retain Internet rules.
Physical LAN sources always keep LAN/Beacon permission independently of metadata.
TCP checks and QUIC packet admission consume the same live source decision.
Ordinary message/site access still needs ordinary-family permission; mailbox-only
sources cannot gain private-message reception from this classification. Existing
explicit seed/contact/Send reception consent and independently cancelable source
leases remain in force. Classification cannot manufacture a new introduction.

Peer snapshots recompute the current family without renewing their original
answer times. Actual LAN evidence retains `authenticated-lan-stream`; a wider
Beacon connection uses `authenticated-beacon-stream`, so a domestic path is not
presented as a LAN link. The People API reports its transport as Beacon. Stream
selection, hosted messages, HTTP path ranking and private reception use the live
family. Reach independently retains domestic/provider scope rather than turning
that wider connection into LAN reach.

All off-link sockets still consume the original physical WAN connection and
byte budgets, including the original 32/512 profiles and destination admission.
No accounting bucket is moved or released early. The drill's Internet count
subtracts only currently authenticated wider Beacon sockets from the physical
count; disallowed/retiring sockets remain owned until native cleanup. Network
path counts use current logical peer families. Its lazy catalog now says Beacon
network rather than This network; LAN reach wording stays unchanged.

## Preserve owners across a setting change

The real config watcher stores the new validated policy and wakes Events and
Links instead of restarting Links/Contacts. Existing owners synchronously check
the policy and retire disallowed traffic. This preserves the approved epochs,
live domestic connection, observer and unrelated session consent. Role/mapping
permission changes retain their existing separate restart/lifetime behavior.

The existing seed router gets its own bounded, coalesced policy wake so the
record router cannot consume its notification. This only wakes the existing
worker; persistent retry/backoff and all admission limits still decide whether
another attempt is allowed. Policy-application diagnostic copy no longer claims
that the action restarts the service. Both catalogs and the demo are current.

## Focused evidence and full scope still open

`TestLiveDomesticConnectionCarriesBeaconWithInternetDisabledSmoke` runs actual
TCP and QUIC peers with signed approved v3 metadata, Identify and source-bound
private reception. After disabling Internet delivery, a private payload arrives
over Beacon, the Internet lane is refused, no new dial occurs, peer evidence is
wider Beacon, reach remains Country, and physical accounting retains the socket.
Withdrawing its approved list removes that lane and joins native cleanup. The
two-case smoke passed (0.333s standalone). Existing positive scope checks also
confirm domestic/provider versus abroad families and complete policy withdrawal.

The actual main watcher smoke changes all three delivery settings and asserts
the supervised Links start count does not change. Together with catalog parity,
the final selected Links/main/catalog checks passed in 0.790s/0.856s/0.031s.
The existing mailbox-only native smoke plus the changed two-transport delivery
smoke also passed (7.207s). Existing LAN answer and filtered-reach smokes passed
during implementation. Only focused smoke checks ran; no broad gate or matrix.

This is an established outgoing connection step, not completion of B5. New
domestic connection admission/reconnect and cold bootstrap still use existing
conservative Internet policy until their own authority/lifetime design is
implemented. Inbound ephemeral-port and circuit topology are also unfinished.
Do not infer incoming authority from a nearby first hop, a matching IP alone or
another socket. Complete those paths while preserving their exact independent
source and local-network binding. Different-network GP-5/GP-8/NAT/field, public
relay/default/S7, desktop/install and release requirements remain part of the
full goal. No shipped ID or milestone is promoted. No Actions, push, tag, signing,
release, publication or remote configuration change occurred.
