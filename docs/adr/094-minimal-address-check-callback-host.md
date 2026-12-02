# ADR-094: Minimal Standard Address-Check Callback Host

Date: 2026-12-03. Status: implemented with focused native smoke evidence.
The original routed observation6 burst failure remains unqualified.

The retained observation6 log shows the second callback connection completing
its transport handshake, then failing Identify with 58,978 of the shared 59,000
bytes consumed. Raising the allowance or spacing test clients by a full window
would not repair that overhead. A fresh native two-client Contacts flow on the
current baseline similarly consumed 57,973 bytes, leaving little headroom.

AutoNAT v2 requires a separate authenticated dialer host so a callback cannot
reuse its request connection. It does not require a second Identify service.
The former generic libp2p BasicHost started Identify and protocol/address updates
on each short-lived callback, in addition to the main host's existing Identify.

The callback owner now constructs the pinned SDK's Swarm and BlankHost directly.
There is no listener, Identify service, address manager, relay, ping, discovery
or automatic reachability service on this child. The main app host and its
Identify service are unchanged. Native Noise/Yamux TCP and native TLS/QUIC v1
remain standard SDK implementations with the same guarded transports. The
native QUIC manager uses standard key types with cryptographically random reset
and token keys; no TLS, QUIC or crypto implementation/configuration is forked.

The child retains its independent bounded peerstore and borrows the main native
resource manager. Connection and actual encrypted payload accounting still use
the root budgets. Current subject-signed IP/port, authenticated requester,
captured observation grant, path policy, one-use durable reservation and source
lifetime remain mandatory. Only one admitted request owns callback authority.
The shared 59,000-byte/61-second limit, startup capacity, retry policy, request
deadline and SDK two-minute per-observer throttle are unchanged.

The adapter opens only the existing callback connection, negotiates the exact
standard AutoNAT dial-back protocol through the maintained multistream library,
and sets the native protocol resource scope. A joined cancellation watch bounds
negotiation and subsequent stream work by both the SDK call and actual owning
request. Stop that watch before canceling its context on close/reset so cleanup
cannot inject a late reset after graceful close. Only actual callback read-back
bytes qualify server-side retry success. Nonce verification and result parsing
remain in the unmodified AutoNAT SDK.

Construction failure closes newly created network/transports and the owned QUIC
manager. Successful Close is idempotent, closes the minimal host/network, joins
native transport cleanup, closes the QUIC manager and then retires the child
peerstore. The main resource manager remains independently owned and usable.

Promoted the existing quic-go v0.64.1 dependency to direct use for native key
types (MIT, Go 1.26.0). No version/module node or go.sum change; the root Go
1.26.0 requirement is unchanged.

Focused CGO-disabled Windows evidence:

- The unchanged native Contacts two-client flow first used 52,122 bytes after
  the replacement and 50,393 on the final source, versus 57,973 before it. These
  are individual native observations, not a statistical performance guarantee,
  external wire measurement or replay of the original routed failure.
- Existing real standard SDK TCP and QUIC signed callbacks still succeed;
  unsigned ports are refused. Added assertions that the callback host owns no
  listeners and has no Identify/Identify-push handler. Existing provenance,
  destination ledger, shared byte bounds and continued main-host usability
  assertions are preserved.
- Existing old-native-host/later-permission refusal still passes.
- These three focused tests passed together in 0.840s. No test deadline,
  concurrency, scenario count, assertion or budget was weakened.

This removes unnecessary callback setup traffic. Keep routed burst, NAT ratios,
platform/field proof, mailbox and full handover acceptance open. No full gate,
race/fuzz run, browser matrix, new routed/container lab, external endpoint,
PR, push, Actions, tag or release was used.
