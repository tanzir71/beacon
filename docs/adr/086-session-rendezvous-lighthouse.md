# ADR-086: Session-Enabled Rendezvous Lighthouse

Date: 2026-12-02. Status: scoped native/browser/production and complete isolated gate proof.

The existing Links owner can offer a signed-record rendezvous directory after a
specific local action in the current app session. This implements one lighthouse
role. Observation, AutoNAT, hole punching, router mapping, relay and mailbox
services remain unavailable; the role is not evidence of public reachability.

`lighthouse.Session` owns an immutable permission epoch and a coalesced wake.
Construction performs no I/O or worker startup. Enable requires the exact
`rendezvous` role plus confirmation. Stop and Close revoke that exact context;
later Enable cannot revive an earlier native scope. No permission is written to
configuration or restored in a new app. The existing Links worker joins the old
host before installing another epoch, while Contacts and Events retain their
independent lifetimes. There is no additional supervisor service.

The actual Run owns a 512-connection resource profile until host, SDK scopes and
native cleanup have joined. All connection kinds share that pool; WSS retains
its four-slot ceiling. Revocation immediately restores ordinary admission above
32 even while the old owner is draining; the snapshot reports the still-held
profile until cleanup finishes. The SDK peer/observation registries accommodate
the selected profile. The original 64 streams, 16 requests, per-peer limits,
32 MiB resource memory, destination ledger, startup and byte budgets remain.
This is resource-scope proof, not qualification of 512 simultaneous live clients.

Explicit permission admits previously unknown wider-network clients through the
maintained TCP/QUIC identity handshake and existing pre-authentication guards.
TCP pending reads and QUIC packets remain in the shared traffic allowance.
Incoming directory contexts belong to the captured permission epoch. Revocation
closes old native connections and pending work rather than merely hiding a UI.
Ordinary operation cannot acquire this profile or serve a WAN directory.

The role-aware publisher signs the actual listener addresses and implemented
role using the existing record format and signer. Its encrypted issue-time
high-water remains monotonic across address/role changes and reopen. Ordinary
publication withdraws a former role. Current-record reads immediately reject a
revoked epoch's old claim. The root shares the exact live role publication in QR
invites, rather than generating a competing ordinary record. A successful local
publication proves readiness to serve; it does not prove a remote peer can reach
the listener or establish geographic scope.

Clients exchange records over WAN only with a current, authentic rendezvous
introduction from a subject-signed record or an explicitly approved seed. Only a
currently enabled server answers WAN directory requests. The existing signed
record validation, frame/page/store bounds, per-peer/global exchange quotas and
source revocation continue to apply. Local names and human comparison flags are
never exchanged, and registration does not create a saved human contact.

Directory permission is separate from personal-message permission. A public
client may perform the existing empty control probe and signed-record exchange,
but cannot deliver a personal payload merely because the directory admitted its
connection. Real routed integration exposed reciprocal ordinary connections after
Stop: records learned during registration remain valid routing introductions.
A new regression then proved that an automatically opened signed-record socket
could incorrectly grant private reception in the reverse direction. Receive now
checks the current contact/Send choice even on outgoing record sockets; the
existing explicit seed-approval authority remains. The original send-side source
authority is preserved. Payload denial occurs before body allocation/read or the
Events callback. The same authenticated socket works after a valid session choice.

The private loopback API exposes actual session/Run facts through GET/HEAD and
strict start/stop mutations. All methods require the existing operator boundary;
mutations also retain origin/CSRF checks and strict bounded JSON. Unsupported
roles, missing consent, duplicate/aliased fields and public metadata requests are
refused. CLI commands use that actual owner, a pinned local API and bounded
requests. Accepted mutation state is distinct from active native readiness.

The Network card loads only when needed, explains the signed keys/addresses it
shares, and requires a fresh specific checkbox action. It shows requested,
active, WAN-blocked and draining states without optimistic service claims.
English/Banglish copy, both themes and 320px layouts have actual browser/CLI and
axe evidence. Guest views fetch no private role facts. Polling retains draft and
keyboard focus; outages hide previous live facts. The labelled static demo adds
the scoped assets but implements no fake lighthouse mutation/backend.

The production lab uses three actual command roots on distinct private /24s.
Clients have routes only to the server subnet, and preflight verifies there is
no client-to-client route. A registers first; C accepts only B's unchanged exact
role invitation, then imports A's record through B. Native tests independently
verify the exact learned subject/signature over both TCP and QUIC. The production
server creates no contact and receives no attempted personal message. Stop
restores the 32-slot profile and publishes a role withdrawal verified by both
clients with the real acceptance command. Ordinary authorized connections may
reconnect afterward; their presence alone is not a directory or device ACK.

The first lab stop assertion incorrectly required all WAN connections to remain
zero after cleanup. It was replaced with joined profile restoration and signed
role withdrawal, retaining exact old-socket retirement in native tests. A second
fixture error compared the entire People response to an empty contact array;
it now checks the actual `contacts` field. Both failures and terminal inspection
remain recorded, without treating an unchanged retry as a repair.

Focused native races prove anonymous pending-handshake admission, revocation
without cancelling Run, byte-ticket settlement, preservation of other WSS owners,
old-epoch refusal, actual SDK 512-slot/64-stream/32MiB limits, and private receive
denial then current-choice success. The original approved-seed and signed WAN
delivery tests also pass. Both production routed scenarios pass: rendezvous
discovery/withdrawal and ordinary encrypted delivery plus drill recovery.
Their containers exited 0 without OOM, were inspected and removed, and helpers
joined. Only exact owned namespaces/routes/volumes were changed; no host ports
or external default routes were available. Evidence names are in STATE.

Frozen source `a87260d4dfce6ea754a19c358b6418190bf87479` passed the complete
unchanged isolated gate: formatting, zero lint issues, default races, version
injection, Windows/Linux/macOS zero-CGO builds, tray and shipped scan. The
four-CPU/six-GiB reaping container ran 13:55:39Z-14:09:30Z, exited 0 without OOM,
was inspected and removed; its verified-empty internal network was removed and
the helper joined. Internet tests took 446.951s, command 278.409s, app 312.348s,
Events 300.758s, Links 140.710s and dashboard 2.629s. Counts, deadlines and default
scheduling were unchanged. Only STATE and this ADR changed after source freeze.

No milestone criterion, native whole-suite stability, hostile 5,000-record qualification, NAT/relay/mailbox,
hardware/field test, public deployment or release is claimed complete. The hold
on PRs, Actions, pushes, tags, releases and publication remains in force.
