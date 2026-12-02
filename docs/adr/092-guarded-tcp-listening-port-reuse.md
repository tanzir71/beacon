# ADR-092: Preserve Guarded TCP Listening-Port Reuse

Date: 2026-12-03. Status: implemented with native Windows TCP/QUIC direct-upgrade
smokes and actual guarded TCP source-port/permission proof. External NAT ratios,
IPv6 and native Linux/macOS qualification remain open.

The guarded TCP dialer previously created a plain net.Dialer. This preserved
native keepalive/linger methods and source admission, but bypassed the maintained
transport's listening-port reuse. TCP observations could therefore describe an
ephemeral port rather than the listening socket used for direct coordination.

The Run now supplies an atomic reference to its native network as the sole local
listening-port source. The dialer reads current ListenAddresses, accepts only
concrete numeric TCP endpoints in the correct family and distinguishes loopback
from wider paths. A remote record, peerstore advertisement, observed address or
received port cannot populate this source. No extra listener or saved state is
introduced. The no-listen observation child has no such source and keeps its
normal callback dialing behavior.

For wider paths, the already-pinned go-netroute kernel routing-table reader
selects the preferred local IP. Only an actual current listener on that address
can supply a source port. This reader performs no DNS lookup, probe connection
or route change. Unsupported or unmatched routing facts fall back to normal
source selection. Loopback uses a current same-family loopback listener.

The dialer applies the pinned go-reuseport Control helper through net.Dialer,
respecting the SDK's reuse availability/environment switch. It continues to
return the native *net.TCPConn, so the SDK can set keepalive and linger before
its normal upgrader takes over. No reflection, unsafe socket extraction, new
transport fork or replacement socket-option implementation is needed. The two
existing v0.4.0 dependencies become direct requirements; no module/version node
or go.sum entry changes, and their Go 1.20/1.24 floors fit the root Go 1.26 floor.

Signature/source admission and the shared native resource scope still precede
socket creation. Current path policy and the exact source session are checked
again for the helper's dial. Only a pre-connect bind or socket-control failure
may fall back to an ephemeral local port, using the same destination, context
and permission. A connect refusal, timeout or connect-stage address-in-use error
cannot trigger a hidden second WAN attempt. Actual protocol bytes still pass
through the existing guarded transport and shared allowance.

The TCP interoperability smoke exposed a Windows simultaneous-connect race.
An incoming connection can complete while the matching outgoing connect reports
connectex address-in-use. A new dial would be wrong: the correct four-tuple is
already being accepted. The direct-upgrade adapter now registers a bounded
connection notice before its existing connect call and waits for an authenticated,
currently allowed direct connection within that same SDK deadline. It performs
no additional dial and does not extend the operation. A failure without an
authenticated incoming result leaves the existing relay usable.

Focused native proof uses the actual Run's listening endpoint and exchanges bytes
over an outgoing native TCP socket bound to it. Both standard TCP and QUIC DCUtR
smokes transition from an actual limited circuit to direct application delivery
and ACK, reject unsigned offered addresses, preserve the actual encrypted retry
and join native owners. The TCP WAN smoke additionally confirms that the actual
outgoing local endpoint equals its owned signed listening endpoint, that missing
session permission refuses the connection, that traffic remains accounted, and
that WAN withdrawal preserves a separate LAN connection.

The first failing TCP trace is retained in the local temporary
beacon-punch94-tcp-debug.log; the repaired focused checks pass. No full gate,
race/fuzz or browser matrix, external NAT lab, router configuration, remote
publication, push, PR, tag or release is performed. These are controlled native
interoperability/source-port facts, not a completed hardware NAT or B5 matrix.
