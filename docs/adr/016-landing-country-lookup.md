# ADR-016: One Country Lookup For Landing Language (S6)

Status: accepted, 2026-11-25. Local implementation; publication remains pending.

Handover section 9.2 requires the default landing document to start in Banglish.
Language selection uses an explicit query, a remembered choice, a country
lookup, then local time zone/browser language. The lookup is optional to page
operation and is the only automatic third-party request the landing page makes.

Use GeoJS's country JSON endpoint, held in the single COUNTRY_LOOKUP constant
in assets/landing.js. Its [country endpoint documentation](https://www.geojs.io/docs/v1/endpoints/country/)
specifies the two-letter `country` property; its [service documentation](https://www.geojs.io/)
states HTTPS and CORS support. Only that country property influences language.
No visitor IP, country result or automatic language inference is persisted.
The service necessarily receives the visitor's source IP for this lookup.

Real-browser evidence on 2026-11-25, using headless Chromium with normal web
security, from the live https://tanzir71.github.io/beacon/ Pages document:

- Pages document returned HTTP 200; window.location.origin was
  https://tanzir71.github.io.
- The cross-origin fetch returned HTTP 200, response type `cors`, readable JSON
  and country `BD`. First probe completed in 404 ms; header capture completed
  in 77 ms. These observations are not a latency guarantee.
- Response Access-Control-Allow-Origin was `*`; request Origin was the actual
  Pages origin. No Cookie or Referer header was sent. No source IP was recorded
  in the evidence output.

The request uses credentials omit, referrerPolicy no-referrer, cache no-store
and redirect error. An AbortController cancels the complete fetch/body read
after 1,500 ms. A failed response, invalid JSON/country, timeout or redirect
uses Asia/Dhaka or Bengali browser language as the Banglish fallback; otherwise
English. No alternative endpoint is tried. Cloudflare's trace candidate is not
selected; the first candidate met the required browser proof and country schema.

An explicit `?lang=bn|en` is remembered as `beacon.lang`; a valid remembered
choice also skips the lookup entirely. Navigation and footer toggles save that
same preference. Automatic selection runs only at the default entry document,
so redirecting to an English document makes no second lookup; direct localized
documents retain their language unless a query or remembered choice overrides
them. Manual choices cancel an in-flight lookup. Storage denial does not break
the query, page controls or local fallback. Both locales disclose the lookup
using the supplied handover footer copy and offer a no-JavaScript language link.

`make landing-browser` exercises the actual generated pages under a project
path, using intercepted country responses and blocking every other outside
request. It covers both country outcomes, query/stored precedence, request
privacy, failure/schema/status/redirect/timeout cases, storage denial and
remembered navigation/footer choices. These regressions make no real lookup.
The separate live probe above establishes the endpoint's browser CORS behavior.
