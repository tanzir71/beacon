# ADR-028: Static Dashboard Demo And Evidence-Based Feature Labels

Status: accepted for B1 implementation, 2026-11-25. No milestone or publication
completion is implied. This supersedes ADR-025's main / Pages-source assumption;
its historical test evidence is unchanged.

## Static preview

Handover 9.6 requires docs/demo to run the embedded dashboard with fixture JSON,
clearly labelled as sample data and without outside requests. scripts/demo now
generates that tree. The JavaScript, font, mark and license are exact copies of
the checked-in assets. CSS differs only by rebasing its bundled font URL. The
generated entrypoint rebases resource links, adds the notice/mock/style and a
same-origin CSP, and routes the status/help links into the existing Network view.
The binary embeds none of the demo code or fixtures; its 99,818-byte core budget
is unchanged. Generation checks detect stale assets and unexpected demo files,
without silently removing files or rewriting stale outputs in check mode.

The adapter reads one same-origin JSON fixture using native fetch. All dashboard
API calls are then answered in memory. EventSource is a local inert EventTarget;
there is no streaming connection, worker or service worker. Unknown/outside
fetches and all host mutations are refused. The only accepted mutation appends
a bounded sample message with Queued state to the tab's memory; it never claims
an acknowledgement for a newly typed sample. Reload clears it. The reset control,
persistent notice and document title distinguish this from a running connection.
The notice follows the app's English/Banglish choice.

Sample sites open a same-origin labelled static example. Backend QR actions are
disabled; outside links/windows and API navigations cannot trigger a real action.
No operator capability is generated, and an operator fragment is discarded before
the application can consume it. The adapter never forwards requests/headers to a
real API. No production callback, peer store or message service is mocked in the
separate actual-application integration tests.

The standalone browser server serves only generated static files, with no API
handler. Tests cover sample message safety/reset, local sample sites, refused
folder/HTTPS actions, disabled QR, both static project bases, and zero real API
or outside requests/service workers. All six app areas pass axe AA and 320/1440px
overflow checks in both languages/themes; screenshots were inspected. The first
auditor injection was refused by the real CSP. The test now serves its auditor
from the same origin instead of weakening the policy. Static HTML validation
applies to the landing pages and standalone sample site; the dashboard's hydrated
compiled markup is checked in the browser, as in the existing app suite. Full
interface localization and static fallback completion remain B1 work.
The actual /docs landing link is also followed into the demo and its sample
conversation, rather than checking isolated entrypoints alone.

## Feature honesty

docs/status.json contains the ten fixed handover feature IDs and an explicit
shipped list. The current list is empty: implementation evidence is not a shipped
milestone. The strict reader rejects unsupported/unknown/duplicate states,
missing arrays, extra fields, trailing JSON and oversized inputs.

The generator annotates the delivery statement, four off-grid cards and four
feature cards with their IDs and a localized Coming label unless shipped. The
Go gate parses the generated DOM and rejects unknown features or unlabelled
unshipped visible blocks. Empty/hidden/template/inline-hidden labels do not count.
The browser also checks computed visibility in both themes/languages; a CSS-hidden
label cannot satisfy that check. The implementation table now records messaging
as in progress, while internet delivery, phones and the off-grid flows stay planned.
No public release metadata or shipping flag is fabricated.

The DOM checker imports the existing pinned golang.org/x/net/html package.
x/net v0.62.0 (BSD-3-Clause) moves from indirect to direct solely for development
checks. There is no new module/version or application linkage; the graph now has
18 direct modules. The existing cryptographic/source-replacement decisions stand.

## Publication tree and boundaries

The audit found root landing files while CI validated the absent docs/index.html.
One generator now prepares the complete main /docs tree: Banglish default,
English/Banglish alternatives, bundled assets/licenses, i18n copies and .nojekyll.
Root entrypoints remain generated alongside it during the publication hold. Each
uses its own same-origin metadata/demo paths; canonical URLs and locale/privacy
rules are shared. The largest measured initial landing load is 87,307 bytes,
including font and metadata, below the unchanged 150 KiB cap.

The future publisher now requires a proved main /docs source before any external
mutation and checks live releases.json at that source's root. A prior failing
fixture accepted the old root source; the added guard rejects it with no promotion
or metadata push. Real local Git/publication fixtures retain their conflict,
anonymous-byte, stale-commit and failure-order checks. No remote setting changed.

The initial full gate caught two path-analysis findings; generation and fixture
copies now use os.Root-confined writes. A later gate caught the earlier test's
absolute ban on docs/index.html, introduced when the prior hosting page was
removed. That conflicts with the required new /docs site. The test now requires
current-product markers and rejects old hosting content while retaining the old
screenshot-directory ban. Its exclusion of superseded product content stands;
the newly required publication path is no longer mistaken for the old product.

CI definitions now validate the three /docs landing pages/sample site and run the
existing language/download suite plus the static demo with pinned browser tools.
They were edited and checked locally only. No Action, push, tag, release, Pages
configuration change or publication ran. The live-demo criterion stays open until
the owner permits publication and the actual Pages URL is checked. S4 measurements,
full localization, remaining CLI/backends and later milestones remain unfinished.
