# ADR-138: Personal Handoff From An Existing Public Control Connection

Status: implemented with focused TCP/QUIC and peer-HTTP smoke evidence; wider
network, direct-upgrade, platform, field and release work remains open.
Date: 2026-12-03
Scope: B2/B5/B6, I5/I6/I7/I8/I11; continues ADR-137.

An accepted public-role connection originally retained only its role authority.
Later importing its signed personal record and granting session consent could
not authorize Beacon private traffic over that same secured socket. The record
router could see the existing connection and leave the private path stranded.

The existing record-router owner now hands that actual accepted TCP/QUIC source
one independently authorized personal record epoch. Admission still binds the
secured peer ID/key, current signed subject IP, actual local interface, current
delivery policy and live human choice. Beacon scope comes from the independently
approved curator/observer proof, never from the served public role. Publication
also checks the current ingress snapshot so an accept/refresh race cannot leave
the socket waiting for the next routing interval. No extra dial, destination
receipt, protocol, permission map or worker is introduced.

The personal epoch is attached once using an atomic pointer. It cannot be swapped
for a new grant or signed record while old private work is still alive. Its
withdrawal cancels the socket source; actual native cleanup retains ownership of
the original connection and byte budgets. A public role still being enabled
cannot preserve private transport after handoff permission is lost. Any future
connection must pass admission independently.

Message, hosted-event and peer-HTTP work retain their admitted native source and
original personal epoch in their operation contexts. Withdrawal cancels the
application callback as well as the stream, including a site response retained
after headers. Cleanup unregisters the bounded context callbacks. The current
family/private guards still run on protocol use; reads cannot renew authority.

Focused evidence: `TestIncomingDomesticBeaconTCPQUICSmoke` adds control-first
TCP/QUIC cases. The accepting server has Internet disabled from startup. Both
prove refusal before consent, refusal for a signed record alone, reuse of the
exact original connection, Beacon messages/replies, private HTTP, wrong-interface
refusal and unchanged destination accounting. A blocked private application call
is canceled by consent withdrawal (TCP) or a real stored signed-record replacement
(QUIC), while the public observation role remains enabled. Original incoming
TCP/QUIC, site-path selection and no-introduction checks also pass; the final
focused group passed in 1.185s. No broad gate or test matrix ran.

Beacon hole punching/direct upgrades, different-network NAT/GP-5/GP-8/S7/default
qualification, platform/install, physical field work and release requirements
remain in the full goal. No milestone or shipped ID is promoted. No Actions,
push, tag, signing, release, publication or remote configuration change occurred.
