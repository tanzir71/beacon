# ADR-136: Trusted Circuit Destination Topology

Status: current signed circuit destination integration implemented; broader
server-role/callback, NAT/platform/field and release work remain open.
Date: 2026-12-03
Scope: B2/B5/B6, I5/I6/I7/I8/I11/I12; continues ADR-135.

## Admit relay transport and destination independently

The relay client previously required Internet permission even for an already
admitted Beacon relay. Circuit family selection also treated every destination
as Internet. A local or domestic first hop cannot establish the end peer's scope.

An existing relay connection can now support reservations under Beacon policy.
Its source still needs the current actual SDK-secured socket, independently
verified subject-signed relay role, source epoch and permitted physical path.
Incoming reciprocal sockets use their actual local/remote endpoints rather than
borrowing the advertised listener's port. The destination cannot introduce a relay,
resolve another endpoint or cause a hidden first-hop dial.

Sealed approved metadata separately classifies the destination's exact public
key, peer ID and complete numeric circuit route, bound to the existing live
introduced observer and its signed audience. Both relay transport and destination
must qualify for a Beacon family. Wider relay sockets must match the observer's
actual local IP. A LAN relay remains an independent Beacon transport; it supplies
no destination scope itself. Unknown, conflicting, expired or unbound destination
metadata retains conservative Internet rules.

Current subject signatures/opaque seed receipts still own the destination attempt,
with exact one-use address admission, persistent backoff and original limits. The
physical relay's destination quota remains separate from the logical circuit's
source/connection/handshake scopes. No budget is moved or released early.

## Bind incoming circuits before application use

The existing incoming cache retains current signed circuit routes only alongside
session reception consent and a source epoch. Before Noise identifies an incoming
peer, a separately introduced/reserved Beacon relay may carry only the existing
bounded handshake. Secured admission then binds the actual end peer to its exact
signed canonical route through that relay and approved destination topology.
An ephemeral first-hop source port cannot manufacture a different destination.

Circuit byte checks, private send/reception, family-selected streams, HTTP,
snapshots and retirement use that current destination policy. Native reads/writes
recheck after I/O; private reception checks again after reading the frame and
before invoking its receiver. Existing mailbox-only authority cannot enable
ordinary private traffic. Independent relay and destination source withdrawal
still cancel and join actual cleanup.

## Preserve endpoint and limited-stream contracts

The first actual smoke stopped both clients during publication. With no permitted
endpoint yet, the SDK's address conversion produced a peer-ID-only address, which
cannot form a valid peer record. The application now returns an empty address set
until an actual endpoint is available. It does not invent a fallback address.

The next smoke established the circuit but family-selected delivery could not
open a limited stream. Explicit Beacon/Internet and automatic HTTP path selection
now preserve the SDK's limited-connection context flag on that already admitted
connection. This does not create a route, resolve or grant a new destination.

Actual circuit answers now retain `circuit` transport in Reach. Destination scope
comes from its own signed canonical route and secured identity, with the current
observer/audience/local-network bound. The relay's TCP 443 port is never treated
as a direct TCP 443 answer by the destination. The reducer and lazy Network client
accept this distinct evidence; generated Network assets and demo are current.

## Focused evidence and remaining scope

`TestTrustedBeaconCircuitDestinationSmoke` runs three actual peers. Both clients
start with Internet permission always false and cold-bootstrap through an approved
observation/relay lighthouse. Curator signatures/approval, subject-signed relay
roles, live Identify, reservations, current self publication and the record router
are real. The fixture withholds automatic destination selection only; the tested
manual destination receipt and all transport/source policy remain production code.

It opens a limited circuit using the current signed destination, delivers a private
payload and reply over Beacon, refuses the Internet lane, serves a real HTTP GET
response through automatic path selection, checks destination-scoped circuit Reach
evidence and original source counts, refuses another signed but unlisted destination
through the same relay, then joins cleanup after actual approval withdrawal. It
does not substitute a direct connection, edit retry times or fake transport results.

The signed metadata smoke independently rejects another destination key/peer ID,
hop port, direct route or audience and invalidates scope on approval withdrawal.
Final circuit/book/embedded-asset checks passed in 5.329s/0.081s/0.043s. Existing
Internet destination-withdrawal and encrypted mailbox-only circuit smokes passed
in 2.643s; no-introduction/current-policy checks passed in 0.105s. Assets rebuilt,
Network JavaScript syntax checked and demo regenerated. No broad gate/matrix ran.

The public relay fixture retains Internet permission for its server roles. This
does not qualify Beacon-only public server/callback policy, different-network NAT
types, physical route cuts, complete site grants/GP-6 or field behavior. Remaining
GP-5/GP-8/S7/defaults, desktop/install and release requirements remain in the full
goal. No milestone/shipped ID is promoted. No Actions, push, tag, signing, release,
publication or remote configuration change occurred.
