# ADR-126: S5 Site Streaming and WebSocket Upgrades

Date: 2026-12-03. Status: implemented with focused native/application smoke.
Full B5/B6, WAN/path-loss, OS/field and release acceptance remain unfinished.

The S5 implementation uses the existing `/beacon/http/1.1` stream and
`httputil.ReverseProxy` at both the loopback gateway and command-site publisher.
It adds no protocol endpoint, dial, address source, dependency or permission.
The original secured peer key, current native source/family policy, accepted
contact or exact joined public scope, and explicit per-site session grant still
govern admission. See the [Go ReverseProxy contract](https://pkg.go.dev/net/http/httputil#ReverseProxy)
and the repository's pinned Go source for its HTTP/1.1 upgrade handling.

## Control and site transfer ownership

Control exchanges keep their existing 8 KiB header, 64 KiB request, 256 KiB
buffered response and two-second operation limits. The receiver starts with
that short admission timer. Only the trusted publisher, after resolving an exact
current site grant, can enable a streaming response. No incoming header can do
so. Catalogs, events, snapshot preparation and copy metadata do not enable it.

Gateway page requests and liveness probes carry the private SiteContext marker
locally so the client can return a streaming response body instead of buffering
the whole resource. This marker is never serialized. The receiver independently
requires the actual grant. Request headers/bodies remain bounded before serving;
the gateway completes its at-most-64-KiB request under the original short read
deadline before extending the download or upgrade lifetime. Form bytes are
forwarded unchanged and an ambiguous mutation is never replayed.

`policy.SiteHTTP()` defines finite admitted-site limits: 64 MiB response payload,
64 MiB WebSocket traffic per direction, 32 KiB transfer buffers, thirty-second
per-direction native I/O idle deadlines and a five-minute absolute lifetime.
Headers retain the 8 KiB bound, including a publisher's hijacked upgrade header.
The native SDK still owns stream memory reservations and the unchanged stream,
request, connection and traffic ceilings. No whole resource is buffered merely
to serve a large file. Browser socket deadlines reflect the same finite lifetime.

Known oversized Content-Length is refused before source body bytes with a bounded
HTTP 413. It does not mark the healthy connection as a failed path. Unknown-length
responses use HTTP chunked framing; a size/read/source failure omits successful
completion framing rather than making a truncated body look complete. The client
independently caps hostile native responses. Ordinary response framing and
Range/Content-Length behavior remain the standard HTTP path.

The selected native request slot, memory reservation, cancellation watcher and
service lease live until response EOF, Close or cancellation. An owned bounded
worker also closes a response on lifetime/service cancellation, even if its caller
forgets to read or close it. Shutdown joins that worker. Source grant revocation
and the public operation's original scope lease stay attached through serving
and final wire completion. Source or scope withdrawal closes an active tunnel.

## WebSocket boundary

Only a body-free RFC 6455 GET upgrade with a valid sixteen-byte challenge and
version 13 is eligible. Arbitrary upgrades and CONNECT remain refused. The
credential stripping boundary preserves only canonical Connection/Upgrade
semantics for WebSocket. Cookie, Authorization, proxy/forwarded metadata, Origin
and Beacon operator/CSRF credentials remain stripped in both directions.

The native response checks the matching RFC challenge response before exposing
an `io.ReadWriteCloser` to ReverseProxy. SHA-1 here is the RFC's handshake formula,
not event signing, content integrity or a password primitive. Buffered bytes
after the handshake are retained, and subsequent frames remain unchanged.
Upgrade attempts are not replayed after an ambiguous exchange. The sandbox,
service-worker refusal, no-store, no-sniff and external-redirect protections
remain; a verified upgrade can renew the existing live-site evidence.

## Focused evidence and remaining work

An actual two-main flow starts a real Node command site, shares it explicitly,
opens it through the operator CLI and loopback gateway, downloads five MiB with
SHA-256 equality despite a source delay beyond the old two-second limit, and
preserves a form body. It proves request/response credential stripping, a bounded
413 followed by a working WebSocket on the same healthy connection, a delayed
masked-frame echo through both proxies and native secured transport, and closure
of that tunnel when the source site grant is revoked. Both application owners
stop cleanly. No transport or crypto substitute is used.

A focused wire smoke proves unchanged larger-than-control-buffer chunked bytes,
privacy, successful framing versus truncated-body failure, forged upgrade
refusal, hostile declared-size refusal, arbitrary upgrade refusal and preservation
of the original control response cap. Existing actual-main public-site access and
contact/public automatic saved-copy fallback smoke also passed during this change.

These checks establish this implementation scope. They do not qualify every
TCP/QUIC/WAN/relay/NAT combination, path loss during a download, browser/OS matrix,
long-lived load, full S5/B6 acceptance or the full handover. Only focused smoke
ran; no full gate, race/fuzz/stress matrix, push, Actions, product tag, signing,
release or publication occurred. The owner holds and the full goal remain.

Follow-up, 2026-12-04: ADR-158 records direct off-link native TCP/QUIC finite
active allowances, queued-output ownership and revocation evidence, plus a fresh
focused two-main smoke. The exact S5 spike question is implemented; its scope
must not be expanded to imply every B6 circuit, network or native platform is
qualified. Those broader acceptance requirements remain in the handover audit.
