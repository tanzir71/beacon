# ADR-140: Main Application Internet-Only Exchange And Off-Link Recovery

Status: focused application integration smoke checked. Physical different-network
NAT, GP-5/GP-8 field, platform, defaults and release acceptance remain open.
Date: 2026-12-03
Scope: B2/B5, I5/I6/I7/I8/I10/I11/I12; continues ADR-139 and ADR-131.

## Exercise the previously missing application sequence

ADR-131 proved two actual serve-command runtimes with both WSS and LAN available
before the first message. It did not establish Internet-only initial delivery or
recovery when an off-link Beacon source becomes available later.

The new selected smoke uses three actual command-owned application runtimes.
Both clients review and approve the exact same curator-signed v3 list through
their operator APIs before the outage. It contains the isolated WSS endpoint,
the future observation/directory/relay server and exact direct/circuit topology
for the clients. The lighthouse application is not initially running.

The two clients exchange an encrypted message and reply over the real WSS
runtime. Each sender obtains authenticated Internet arrival evidence. Neither
has a current authenticated native peer or Beacon arrival receipt; the relay
does not contain either private body in plaintext. No LAN introduction is used.

Closing the WSS relay and its owned upgraded sockets produces Off-grid on both
clients. A new message is stored as Queued. Only then does the third application
start and explicitly enable its observation, relay and rendezvous roles through
the normal CLI. Each subsequent action waits for the previous permission
generation to become an actual active role; a draining transport cannot accept
the next enable action. This is infrastructure availability, not a client policy
or source-approval change.

The existing native owners, original signed introductions, real encrypted books
and durable retries discover the approved path. Both clients report Country only
and the same queued message receives Beacon device-delivery evidence. Recipient
history contains exactly the original message, its reply and that queued message.
Both client configurations remain byte-identical, mode remains automatic, no
Internet-family connection remains, and LAN discovery/explicit-LAN counters stay
zero. The existing snapshot field `LANPeers` counts the Beacon family, including
these authenticated off-link connections; it is not proof of a physical LAN.

## Isolate topology without adding a product exception

`scripts/smoke/wss-fallback.ps1 -OffLink` adds a second temporary Go overlay to
ADR-131's isolated TLS trust fixture. The native constructor overlay supplies
only existing package-private listener/discovery fixture fields. Each identity
gets one actual non-loopback IPv4 listener. The existing test-listener path
removes on-link prefixes, mDNS is disabled and datagrams have isolated listeners
with no broadcast targets. Native source, policy, signature, observation,
protocol, admission and lifecycle implementations are unchanged.

Listener addresses are allocated by actual owned sockets before constructing
the signed list and handed to the matching identity on startup. No application
delivery callback, store, receipt, clock, reach result, retry ledger or source
owner is replaced. The normal constructors do not read the fixture environment;
no production API/configuration exception or OS trust-store change is added.
The script checks both constructor anchors and removes its owned overlay files
after the selected test process joins. Browser mode remains the separate existing
LAN scenario.

## Evidence and limits

An earlier fixture listed only circuit topology while the subjects also
advertised direct endpoints. Those direct sockets correctly remained Internet
family and prevented an unjustified Country-only result. The approved fixture
now includes the exact actual direct endpoints as well. It does not infer scope
from the nearby relay or a self-claimed network bucket.

The fixture also observes the production first and second peer retry steps;
an earlier attempt against offline infrastructure can advance that per-computer
ledger. Its observation window is derived from the unchanged retry policy. It
does not shorten retry jitter, extend a native operation or reset stored state.

The final off-link scenario passed in 26.014s. The existing main WSS/LAN fallback
scenario passed in 0.445s using the normal native constructor. `git diff --check`
passed; the checked-in native and Internet constructors are unchanged. Only these
focused smokes ran, with no browser matrix, broad gate, stress, race or fuzz run.

This proves local software composition under an isolated off-link topology. The
three runtimes still share one physical host; no physical international-route
cut, NAT matrix, SIM/operator traversal, public relay retention or full GP-5/GP-8
acceptance is claimed. Desktop/install, S7/default approval, field and release
requirements remain in the full goal. No Actions, push, tag, signing, release,
publication or remote configuration change occurred.
