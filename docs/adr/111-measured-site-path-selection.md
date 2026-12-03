# ADR-111: Measured Native Site Paths and Safe Fallback

Date: 2026-12-03. Status: implemented with focused transport/application smoke
checks. Wider topology qualification, saved copies and full B5/B6 remain open.

The application no longer tries fixed Beacon/Internet family order for sites.
Links now owns selection over the actual live secured connections. Candidates
must retain authenticated observations less than 60 seconds old and current
private-source/policy permission. Existing socket and SDK resource owners remain
in charge. There is no address lookup, dial, new connection or authority inferred
from a cached winner.

One representative per route class and transport bounds comparison to eight
streams: LAN, direct Internet, a proven wider Beacon route and circuit, each with
QUIC/TCP. Current wider topology remains conservatively Internet; this change
does not invent a wider Beacon classification. Candidate ordering supplies the
specified LAN/direct-Internet/Beacon/circuit fallback order and QUIC/TCP order.

An uncached comparison measures actual `/beacon/http/1.1` protocol acknowledgments
on those connections. The first admitted response wins; cancellation and all
losing streams join before any HTTP header or body is sent. This measures current
protocol response time, not file throughput. A choice lasts at most 60 seconds
and only while the same admitted candidates remain. The invocation-owned cache
is bounded by existing peer capacity and disappears when Links stops.

After an exchange failure, only body-free GET/HEAD may try another route in the
specified order. A form request, including a body-free POST, is never replayed
after ambiguous I/O. Failed connections retain bounded local cooldowns using the
existing first retry delay/jitter, so the next form does not immediately choose
the same failed route. HTTP statuses still count as actual responses, not
transport failures. Every stream rechecks secured identity and current private
authority before/after I/O; cached selection cannot override a policy change.

Inspection found the HTTP foundation still inherited the LAN ten-second request
constant, despite ADR-109/110 describing two seconds. Native HTTP now explicitly
uses the existing Internet policy's two-second operation value on both ends.
Automatic selection/fallback has a four-second outer owner. The local browser
server has a six-second write ceiling to return a bounded fallback response;
native socket/exchange limits, traffic ceilings and all payload sizes stay fixed.
No unrelated message protocol deadline changes.

One focused smoke uses two actual secured TCP/QUIC sockets for the same key,
controlled protocol acknowledgement delay and the production HTTP handlers. It
proves the quicker response wins, fresh reuse, failed-route cooldown, GET fallback,
no POST replay and immediate refusal after policy withdrawal (0.400s). Actual
two-application gateway and real main/CLI smokes pass with this selector (1.210s).
No full gate or broad matrix ran.

This does not qualify all NATs, wider route classes, relay transitions, throughput,
GP-8 or field networks. Saved copies remain the unfinished final fallback.
WebSocket/large-download S5 acceptance and the rest of the full handover remain
open. No dependency, push, Actions, tag, release or publication change occurred.
