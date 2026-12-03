# ADR-130: Native Filtered Reach From Actual Attempts

Status: implemented; focused native smoke checked, wider B5 acceptance open.
Date: 2026-12-03
Scope: B5, I6/I7/I11; handover section 6.8; extends ADR-129.

## Completed outcomes from existing transport owners

ADR-129 connected positive native lighthouse answers. The reducer already
required actual recent QUIC and non-443 TCP failures for every domestic
lighthouse answering only on TCP 443. Missing alternatives, a transport
handshake, local refusal or a preference cannot establish that condition.

The existing guarded TCP dialer now records recognized native connect failures
after source/destination/connection admission. Bind and socket-control failures
are excluded. Noise/identity/protocol failures are not treated as TCP connect
failures. The existing QUIC transport records recognized network errors/timeouts
only after the packet guard confirms native bytes were written. The guard tracks
any locally shaped outgoing or incoming datagram during that attempt, including
segmented writes; such an attempt cannot supply negative reach evidence. Packet
funding, loss semantics, shared accounting and native I/O ordering are unchanged.

Recognized failures are network timeouts, refusal, reset and network/host
unreachable errors. Windows uses the actual Winsock error constants; Go's
portable application errno constants do not match a native refused connect on
that platform. No error-string matching is used. Cancellation, policy refusal,
missing source/admission, resource/budget denial and outer introduction expiry
cannot create a network observation. A genuine per-address SDK timeout can be
recorded while its original introduction and source remain alive. The existing
three-second candidate timeout, ten-second introduction window, address ranker,
retry history and fallback behavior are retained.

## Source lifetime and bounded storage

After a book-verified exact-address admission, its existing source lease carries
an opaque `DialObservationAuthority`. This retains only that admission's exact
public key, endpoint, original source epoch and admitted expiry. It grants no
socket or retry permission. Completed failure evidence may survive the short
attempt's cleanup, but cannot survive record replacement, seed approval changes,
disable, source-book shutdown or source expiry. Reading it performs no store,
signature, DNS or network work. Source cancellation remains independent of the
already-existing ownership of socket cleanup.

Each Run's existing gater holds at most 2,048 recent exact-target/endpoint
failures (8 lists x 32 entries x 8 addresses). This adds no timer, worker, probe,
callback registration, destination, default endpoint, hidden retry or traffic
allowance. Each failure carries its actual completion time. Stale/future or
revoked observations are pruned; a full cache drops new evidence conservatively.
Reading never renews it. A stopped native owner still reports no coverage.

## Native classification

Reach consumes failures only alongside a currently live, fresh, authenticated
domestic TCP-443 answer for that same secured key and remote IP. The failed
endpoint must independently match current approved audience-bound topology,
observer/source authority and policy. Its validity includes the original
failure age, admission expiry, curator expiry and observer age.

A failure on one port cannot erase a still-live answer on another port in the
same transport class. Other current domestic TCP/QUIC answers therefore prevent
the filtered label. The existing reducer still requires both failed classes
for every answering domestic TCP-443 lighthouse; one failed alternative or an
unattempted path is insufficient. Internet/unknown wider positive evidence
continues to take precedence. The label describes observed paths and does not
attribute the cause to an ISP, firewall or remote operator.

The existing root merge and private API/CLI/Network/drill readers consume this
native snapshot without additional wiring or UI controls. No frontend asset
or initial Home budget changed.

## Focused evidence and remaining work

`TestFilteredReachRequiresActualIntroducedFailuresAndTCP443Answer` uses the real
signed approval store, native guarded transports and production scheduler/ranker.
An owned silent UDP socket is the target of native QUIC writes until the unchanged
SDK timeout; an independently checked closed TCP port refuses the next connect;
the real lighthouse then answers over TCP 443 with Noise, Identify and Beacon.
The snapshot contains exactly the three actual outcomes and exactly three
approved-seed dials. Reads preserve validity and withdrawing the list removes
the failures. No event, answer, failed timestamp or reducer input is substituted.
The fixture requires its own isolated local TCP 443 listener and closed test
port; unavailable ports skip rather than use a different port as fake TCP 443.
The native Windows run passed without skips in 5.18s.

The focused admission/source check refuses missing native I/O, local shaping,
cancellation, budget errors and policy withdrawal, preserves a completed fact
through short dial cleanup, and removes it on approval withdrawal. The book
source check proves exact identity/endpoint, absence of forged context authority,
expiry, cleanup independence and revocation on record replacement. The existing
real UDP shaping/accounting/LAN-usability smoke also passed. Final selected
Links checks passed in 5.320s; the book check passed in 0.075s. The changed Links
package also cross-compiled for Linux amd64; this is not Linux runtime evidence.

Main-application WSS/browser/WAN-loss integration, full GP-5/GP-8/NAT, multiple
interfaces and field qualification, curated defaults/S7, installer/platform and
release acceptance remain open. Only focused smoke checks and the one affected
platform compile ran. No full gate, broad matrix, Actions, push, tag, signing,
release, publication or remote configuration change occurred. No milestone or
shipped ID is promoted; the full handover goal stays active.
