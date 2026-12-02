# ADR-090: Keep Circuit Fallback Inside Signed Admission

Date: 2026-12-03. Status: bounded ranking implemented with native stalled-direct
smoke evidence. Symmetric-NAT/QUIC field qualification and hole punching remain
open.

The initial guarded client could accept a signed record with eight addresses,
but sequential three-second direct attempts could place its circuit beyond the
existing ten-second source admission and application operation window. Simply
increasing the timeout would weaken the existing traffic boundary.

The main host and observation child now use their own interface policy when
ranking. On-link direct addresses come first, followed by direct IPv6, other
direct addresses and circuits, with QUIC ahead of TCP within the same scope.
The best known circuit is retained before truncating the bounded candidate set.
At most two direct attempts precede it; where both LAN and wider IPv6 candidates
exist, one of each precedes the circuit. Remaining candidates stay available
afterward. No candidate gains signature, source, policy or DNS authority from
its rank.

Existing serial spacing is preserved: three seconds plus one millisecond per
candidate. The first known circuit is therefore scheduled no later than 6.002
seconds, leaving its own unchanged three-second timeout inside signed admission.
An early failure still lets the maintained swarm advance immediately. The native
transport's per-peer serial admission, connection caps, source receipts, byte
budget and current path checks remain authoritative. No parallel race, new retry
or wider traffic allowance is added.

The focused native smoke presents a real guarded client with three signed TCP
endpoints that accept connections but never answer Noise, plus a functioning
reserved circuit. It verifies exactly two stalled direct attempts, successful
limited-circuit Beacon delivery and ACK before the admission deadline, source
withdrawal and joined shutdown. A small ranking check proves a circuit survives
an over-capacity multihomed input while LAN and IPv6 retain their places. The
previous guarded client/source and multihomed checks remain included.

This demonstrates bounded application fallback under controlled direct stalls,
not the handover's complete NAT matrix or its direct-versus-relayed field ratio.
Those requirements remain open under the owner's smoke-only verification policy.
