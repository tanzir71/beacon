# ADR-103: LAN Phone QR and HTTP Session Interface

Date: 2026-12-03. Status: join/session interface implemented; B3 remains unfinished.

The host-held identities/session store from ADR-102 now has a real LAN HTTP
interface, owner-created QR and plain phone Join screen. This is additional B3
implementation, not completion of GP-3: phone-owned messaging, Reachable now and
the complete host-sees-message flow remain required. The joined screen currently
reports messages unavailable; it does not send as the desktop identity or use a
fake backend. The landing `phone-join` feature remains unshipped.

## Actual owner and LAN authority

People has a phone-join QR action; `beacon people phone-invite` uses the same
private `POST /_beacon/api/contacts/phone-invite` operation. The existing loopback
operator, origin, CSRF and strict empty-JSON checks apply. GET/HEAD cannot issue
an invitation. The signed-contact QR/SMS and spoken flows remain separate.

The address comes from the actual main listener's port/bind and the current
preferred LAN interface. A loopback-only listener or missing usable interface
refuses QR creation before issuing a token. No request-supplied host, external
default, DNS lookup, interface scan by dial or additional listener is used.
The QR carries `http://OWN-LAN-IP:PORT/_beacon/phone/#join=TOKEN`. The existing
maintained QR encoder is unchanged. The Events-owned ten-minute, one-use token
is in the fragment, not the ordinary request URL or a query parameter.

All phone requests, including static assets, require a numeric owned listener
authority and a loopback or on-link source for that interface. Address checks
use current up, non-loopback/non-point-to-point interface prefixes. Host aliases,
wrong ports, off-link callers and forwarded/proxy header claims are rejected.
This is direct socket/interface authority, not a claim that an owner-controlled
header-stripping tunnel is distinguishable from its local process.

The phone handler belongs to the existing UI request scope; Events still owns
keys/session persistence. UI cancellation cancels and joins admitted phone work.
There is no fifth supervisor service, new worker loop or network transport.
Phone requests have a sixteen-request admission cap and five-second context/
socket deadlines. A context-bound, joined cancellation callback interrupts slow
body reads. A partial/cancelled body's read deadline remains through net/http's
final drain. JSON bodies are limited to 4 KiB and reject invalid UTF-8, duplicate,
aliased, unknown or trailing fields before backend work. Existing native/shared
peer quotas and byte budgets are unchanged; this is not full I7 qualification.

## Guest and PIN boundaries

The public phone namespace is `/_beacon/phone/`, with only Join, Session and
Logout APIs at present. Join requires the exact same-origin JSON request and a
current, single-use Events capability. No caller can choose a `from`, guest public
key or signing identity. Session lookup derives identity solely from its opaque
credential. Responses expose only that phone's profile, expiry, CSRF value and
server observation time, never its raw session credential or signing key.

The raw credential is set in a host-only, HTTP-only, SameSite=Strict cookie with
path `/`, thirty-day store-matched expiry and Secure on an actual TLS request.
The documented HTTP LAN origin therefore works without inventing a secure
context. The cookie is recognized as a guest credential for denying dashboard
mutations, not as an operator or PIN credential. Duplicate guest cookies are
refused. Logout requires that session's CSRF token, revokes it in Events and
removes the cookie. A failed CSRF mutation leaves the session intact.

A specific phone QR/session grants only the phone namespace and does not require
sharing the network PIN. The existing PIN gate still protects ordinary routes;
joining sets no `beacon_session` PIN cookie. A guest dashboard mutation goes
directly to the existing outer operator denial and returns 403 rather than a PIN
prompt. This routing can only add a denial; it cannot authorize an action.
An ordinary PIN login does not produce a phone or operator capability.

No store/key operation is performed by a service worker or installed browser
app. The phone page uses bundled resources and same-origin fetch only. Its
script clears the token fragment immediately and keeps the pending token only
in its current closure, without local/session storage. Headers set no-store,
no-referrer, nosniff, same-origin resource policy and a self-only CSP with no
inline executable script, frame or external font. Expiry presentation uses the
server's observation time rather than trusting the phone's wall clock.

## Screen and evidence

The screen follows the supplied `handover/design/phone-join.png` layout and
existing Beacon resources: filled beam mark, current palette/font/control
tokens, name, primary Start action and host-readability disclosure visible before
joining. English and Banglish copy explain that the key/messages stay on this
computer and that its operator can read them. The joined projection shows its
own name/key and Leave action. It claims no working message path or reach level.
The general Tanziro linter reports its square-radius rule for the existing Beacon
rounded-control token; the supplied Beacon design/current product theme take
precedence. A clean general brand-lint claim is not made.

- One actual command-owned application with PIN enabled created its QR through
  the local CLI, joined a distinct identity, refused replay/foreign origin/
  caller-selected acting identity, kept the cookie credential out of JSON,
  refused guest dashboard mutation, retained PIN protection for ordinary routes,
  enforced session CSRF and revoked logout. Latest package run: 0.337s.
- Actual interface/port/on-link/proxy rejection and a real four-service UI
  cancellation smoke passed together in 0.689s. The latter uses a native HTTP
  `100 Continue` response as proof that its slow body read is live before stopping
  UI; Events and Sites remain running. No guessed in-flight state establishes it.
- Catalog parity passed in 0.033s. Checked-in lazy assets and labelled static
  demo catalogs were regenerated. No fake phone mutation endpoint is supplied
  by the static demo.
- One actual owner browser created a QR; independent zxing-cpp decoded its PNG;
  a separate 390x844 dark phone browser followed that decoded LAN URL. Disclosure,
  join, own identity, HTTP-only/Strict cookie, reload and logout passed with no
  page errors, external requests, operator header on phone requests, manifest or
  service-worker registration. The inspected screenshot is the local temporary
  artifact `beacon-phone105-390.png`.

Per the owner, only focused smoke checks were run. There is no phone send/receipt/
queue, Reachable now, browser matrix, physical-device, external-network or full
gate proof in this checkpoint. B3 and the wider handover remain open. No PR,
remote push, Actions run, tag, release, publication, dependency or Go-floor change
is part of this work.
