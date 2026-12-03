# ADR-134: Incoming Native Beacon Connections

Status: incoming TCP/QUIC integration implemented with a live trusted observer;
cold bootstrap and circuit destination topology remain open.
Date: 2026-12-03
Scope: B2/B5/B6, I5/I6/I7/I11; handover section 6.12; continues ADR-133.

## Bind incoming identity and source independently

An incoming socket normally has a temporary source port, so it cannot match the
curator's advertised listening endpoint. Retaining the outgoing-only exact-port
classifier left a Beacon-only receiver unable to accept a known domestic peer.

Sealed approved metadata now offers a separate incoming classifier. It requires
the exact introduced public key and peer ID, a numeric IP actually present in
that same signed entry, and the existing introduced observer and observed
audience. It performs no store/network I/O and cannot issue a dial receipt or
authorize a new listening port. The exact outgoing classifier is unchanged.

Before using that metadata, the existing record router independently verifies
the subject's current signed record, derives its exact peer ID and numeric source
IPs and requires current-session personal reception consent. Only an eligible
ordinary-family policy or the existing separate mailbox/relay permission can
acquire the current record source epoch. Stored records alone cannot open a
wider listener. The bounded cache remains owned by the existing router.
Fresh Identify and changed approval epochs coalesce a notification to that
router, so new eligibility need not wait for its one-minute idle refresh. This
adds no worker or retry and cannot bypass persisted attempt admission.

TCP and QUIC accept pre-identity traffic only for an eligible signed source IP.
Beacon permission additionally requires the actual local interface to match the
live observer. After Noise/TLS, the secured gater independently checks the actual
peer ID, source and local endpoints. Sharing a NAT/IP cannot supply another peer's
identity or private reception consent. Existing handshake/connection and byte
limits still own all off-link I/O.

## Preserve the actual accepted socket through policy

An accepted ordinary source retains its admitted record epoch and actual secured
connection. Incoming family classification binds the exact peer, remote IP,
local endpoint, live observer, curator epochs and current session consent.
Unknown or stale wider scope retains conservative Internet policy. Restricted
infrastructure roles still cannot confer personal-message reception.

Socket byte/packet checks and private access use that current source. Incoming
source lookup requires both local and remote endpoints; actual stream, HTTP,
record/role and peer-evidence consumers now pass their local endpoint to policy.
QUIC also compares the UDP socket's source IP with the accepted native connection
before allowing packets through that source. Wildcard/other-interface sockets
cannot borrow it. Logical family/count reporting uses the same current evidence;
physical resource accounting and cleanup ownership remain unchanged.

## Focused evidence and remaining work

`TestIncomingDomesticBeaconTCPQUICSmoke` uses actual TCP and QUIC peers, signed
approved v3 metadata, SDK security, a live introduced observer, an independently
imported subject record, the actual record-router refresh and explicit session
reception consent. Its seed fixture
exposes only the observer, so the receiver cannot initiate a target connection.
The target's curator and subject listening ports deliberately differ from the
actual incoming source port. The receiver disables Internet before that socket
opens, receives a private payload and replies over Beacon. Its Internet lane and
another local endpoint are refused, no target dial is added, the logical Internet
count is zero, and withdrawing session consent retires the actual incoming peer.
The QUIC case also refuses a raw write from another bound UDP socket.

The signed metadata smoke rejects a different public key, peer ID or IP and
invalidates the incoming claim on approval withdrawal. The first selected
incoming/metadata run passed in 0.573s/0.104s. The final focused incoming and
established delivery, existing WAN consent/byte guards, LAN-only lease and signed
metadata checks passed in 4.319s/0.073s. No full gate or broad matrix ran.

The sending fixture retains its Internet permission; this step qualifies the
receiving Beacon-only path, not different-network/NAT/dual-stack behavior. Cold
startup without a trusted observer, relayed destination topology, broader
GP-5/GP-8/S7/defaults, desktop/install, field and release requirements remain in
the full goal. No milestone or shipped ID is promoted. No Actions, push, tag,
signing, release, publication or remote configuration change occurred.
