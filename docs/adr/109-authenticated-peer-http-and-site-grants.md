# ADR-109: Authenticated Peer HTTP and Session Site Grants

Date: 2026-12-03. Status: production protocol/publisher foundation implemented
with focused smoke checks. Per-site local gateway ports, launchers, fresh remote
site presentation, path selection and full B6/S5 acceptance remain unfinished.

## The secured HTTP boundary

Links now carries ordinary HTTP/1.1 on `/beacon/http/1.1`. One bounded exchange
uses an already admitted private connection in the requested Beacon/Internet
family. It never learns an address or dials. The source, secured key, family,
current policy and invocation must still agree before and after I/O. A
mailbox-only connection cannot authorize even private HTTP negotiation.

The existing native request/stream/connection and byte owners remain in charge.
Each exchange retains the existing two-second operation bound and joins its
cancellation/reset work. SDK memory reservations bound wire processing. Added
HTTP limits are 8 KiB headers, 64 KiB request bodies and 256 KiB response bodies;
wire metadata/trailers are separately bounded. Oversized/malformed responses
fail before returning a successful response. Upgrades and unbounded streaming
are not supported by this bounded exchange contract.

Both boundaries strip Cookie, Set-Cookie, Authorization, proxy/hop credentials,
forwarded metadata and Beacon capabilities. Connection-named fields cannot
smuggle them. Service-worker requests are refused. Responses enforce
`Content-Security-Policy: sandbox allow-scripts allow-forms`, no-sniff and
no-store. External/scheme-relative Location and Refresh navigation headers are
removed. Page markup is not injected or rewritten.

## Contact and site authority remain separate

The application publisher accepts only a secured identity whose explicit saved
contact choice and signed record authenticate in the local encrypted book.
Discovery, peer exchange, an introduced connection and a human-comparison label
cannot replace that choice. A single-row lookup avoids enumerating private
petnames on every HTTP request. Transport admission remains independently live.

Sites has a distinct internal publisher handler, separate from the app's public
HTTP router. It can dispatch only a captured granted site mount; the dashboard,
local operator API and arbitrary filesystem paths are never dispatched there.
A default LAN/local site is refused until an explicit per-site confirmation.

Grants stay in the current Sites invocation, keyed by slug and captured path,
kind and configured visibility. They do not change a site's folder or manifest.
Reconciliation retires grants whose identity/visibility changes; stop and Sites
shutdown cancel them. In-flight serving and final wire writes retain that exact
grant context. Recreating the Sites owner starts with no grants. Sharing one
site grants nothing to another site or square.

`GET /_beacon/sites?after=<slug>` on the secured stream returns a sorted page of
at most 32 granted `{slug,name,type}` entries. It includes no paths, commands,
environment variables or local contact names. This is offered-site metadata,
not proof that a browser gateway is ready or a remote site is live.

## Operator controls and existing site handlers

Private `/_beacon/api/sites/peers` reads the current grants. `/share` takes strict
`{slug,confirmed:true}` JSON; `/stop` takes `{slug}`. All methods require the
loopback operator capability, and mutations retain exact Origin, fresh UI CSRF
and strict duplicate/alias/unknown-field validation. Phone/PIN credentials alone
grant no authority. Real commands are `sites shared`, `sites share SLUG --confirm
peers` and `sites unshare SLUG`; all change only invocation memory.

The site boundary attaches a private context marker. Command-site proxies then
preserve the original HTML and root redirects instead of injecting the local
subpath base element. PHP script/document prefixes also use the site's root.
An incoming header cannot set this marker or change ordinary local behavior.

## Focused evidence and next work

One wire smoke covers credential stripping, unchanged markup, fixed sandbox,
worker/header/body refusal and canceled-grant write refusal. Two real application
supervisors prove authenticated connection versus saved contact, LAN refusal,
explicit per-site confirmation, actual native HTML/catalog transfer, absence of
private paths/petnames, separate dashboard namespace, operator-only metadata and
revocation. Actual main/CLI smoke proves empty defaults, missing-confirmation
refusal, sharing and stopping. A command-markup smoke preserves the original
document under the private context marker. Catalog parity also passes.

No full gate, broad transport/browser/race/fuzz/field matrix or release proof is
claimed. Next wire the per-site 7400-7999 loopback gateways using ReverseProxy,
launcher pages and truthful fresh Reachable now entries, then path/fallback and
saved-copy integration. No peer-site UI/landing feature is promoted by this
protocol checkpoint; the full handover and B6 remain open.
