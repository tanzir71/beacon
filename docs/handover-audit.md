# Handover implementation and acceptance audit

Date: 2026-12-04. Baseline: `99b202a`, followed by consistency repairs and the
iteration-152 macOS adapter, iteration-153/154 delivery/traffic contracts and
iteration-155 public-relay compatibility repair and iteration-156 signed resource
authority/review, iteration-157 guarded resource HTTP and iteration-158 root
update/runtime migration, iteration-159 shipped-source host-literal contract and
iteration-160 finite direct-native site transfers, iteration-161 object transfers
and iteration-162 guarded circuit bulk transfers, followed by iteration-163
disposable public-relay acceptance and retention observations, and iteration-164
actual public offline recovery/current-source proof and draft relay proposal,
then iteration-165 current unsigned artifacts/repaired installer payload SPDX and
iteration-166 actual archive/package SPDX and producer integration, followed by
iteration-167 compiled default handling and reviewed owner-signed relay editing.
Iteration 168 adds an unsigned proposed manifest and local-only SDK producer;
actual default signing and §13 approval remain pending.
Iteration 169 repairs command-port ownership during shutdown and records a
separate unresolved native child-completion limitation (ADR-166).
Iteration 170 adds exact-endpoint research selection and authenticated original
event readback after 8,060/8,081/8,730 seconds on the three proposed relays.
Iteration 171 scopes installer process termination and firewall deletion to the
installation's executable paths, with a real native process-isolation smoke.
Iteration 172 rebuilds current unsigned distribution artifacts from clean source
fd20de4, with verified binary/source/module bindings and a real compiled installer.
Iteration 173 records a short current packaged-runtime Windows working-set smoke
and one actual shipped-module browser owner-edit flow, with their scope limits.
Scope: the full revision 1.2 handover, including revisions, invariants,
golden paths, architecture, spikes, interface, landing, ladder and distribution.

This inventory does **not** certify completion. `B` means implementation with
bounded recorded evidence; `P` means an owner/artifact exists but the specified
scope still needs proof; `M` means an observed missing or contradictory item;
`E` means external/human/publication acceptance remains. None means a milestone
is complete. A directory or test name is a locator, not a passing command.

The owner's smoke-only direction supersedes running extensive gates, matrices,
fuzz/soak loops or unchanged timing retries during ongoing work. It does not
convert known failures or absent field/release evidence into successful results.
The local-main/no-PR workflow remains. On 2026-12-04 the owner authorized release
and publication while deferring testing/acceptance. The preview is published;
the full gate, installer lifecycle and field acceptance are not promoted to green.

## Findings that change the next work

1. **B/P — macOS public-relay WSS now has a guarded adapter.**
   Iteration 152 adds local `scutil --dns` configuration discovery with split-DNS
   selection, existing owned numeric DNS sockets, and offline native SSL trust
   through a bounded/joined `security verify-cert` process. Public DER staging
   lives in source-disjoint managed state and participates in quiesced wipe.
   `offlineSystemRoots` still refuses network-capable native verification. The
   actual root wires the state option; constructors do no I/O. Focused portable
   owner smokes and an arm64 cross-build do not prove native macOS execution.
   The dedicated Mac smoke and full native acceptance remain pending; see ADR-150.
2. **B/P — delivery, traffic and shipped-source host-literal contracts exist.**
   Iteration 153 adds `TestShownStateMatchesStoredState`: forty deterministically
   randomized transitions across eight encrypted messages, real mailbox commits
   and recipient receipts, restart and sixty source/shipped-renderer snapshots.
   It caught and fixed stale mailbox path/label caching. Existing real multipath
   delivery/deduplication assertions now belong to `TestMultipathDeliversOnce`,
   with stronger per-path detail/first-arrival checks. The inventory guards these
   and other existing contracts without assertion-free wrappers. Iteration 154's
   `TestTrafficBudgetHolds` checks 5,000-record/source and hostile JSON pressure,
   persisted 20/60/200 destination admission and retry, shared SDK 32/512 plus
   WSS-four capacity, native raw byte accounting, signed broadcast and jitter.
   It exposed/fixed unmetered kernel TCP keepalive at the raw WAN handoff.
   Whole-wire idle overhead,
   full native application keepalive/battery behavior and adversarial field
   acceptance remain unproved. Iteration 156/ADR-154 adds
   purpose-bound signed resource-only lists, private approval/revocable authority
   and source/shipped operator review. Iteration 157/ADR-155 adds actual resource
   HTTP on shared guarded DNS/TLS/destination/retry/connection owners, exact
   redirects/body bounds and joined source cancellation. Explicit signed runtime
   requests have finite active transfer ownership, separate from the unchanged
   ordinary/idle cap. Iteration 158/ADR-156 migrates the actual root callers,
   removes all four fixed autonomous download targets and their default clients,
   binds policy/source ownership through verification/registration, and adds live
   Network counts/limits. Iteration 159/ADR-157 adds the substantive named
   `TestNoHostLiteralsOutsideSeedLists`: reachable Go/replaced SDK source,
   platform-selected files, embeds and maintained/shipped/public assets. Actual
   SDK proofs classify seed data; narrow local/non-network roles grant no public
   authority. It exposed and removed a fixed UDP route probe; guide links use a
   checked DOM-only factory. Source and rejection smokes passed. This is not a
   general data-flow or physical egress proof. Full I11 reach/site and I12
   different-network acceptance remain wider than these delivery smokes.
3. **B/P/E — S7 has public acceptance/readback evidence and approved signed defaults.**
   Iteration 155/ADR-153 records fresh-key, read-only public observations. NOS,
   Primal and Damus establish private subscriptions but explicitly disable
   optional retained-set reconciliation. That refusal formerly retired usable
   connections; the repaired client preserves live private delivery while keeping
   complete-history proof false. A real local TLS gift-wrap/commit smoke and an
   existing supported-history restart smoke passed. Iteration 163/ADR-161 adds
   a bounded resumable probe: NOS, Primal and Damus accepted one probe-owned
   disposable gift wrap each. Independent connections authenticated/decrypted
   NOS/Primal events later remained retrievable at 1,187 seconds; Damus returned
   an empty exact query and had guarded connection failures. Iteration 164/ADR-162
   records actual unknown-ID recovery into fresh encrypted Events stores on
   Bitcoiner and Ditto at a latest conservative age of 314 seconds. A draft
   Bitcoiner/Ditto/NOS proposal exists; iteration 165's later exact readbacks
   succeeded at 3,144/3,143 seconds. The owner approved Bitcoiner/Ditto/NOS and
   SDK seed-data signing on 2026-12-04;
   history-disabled sources still cannot prove unknown older-set recovery.
   These remain bounded research observations, not future-retention guarantees.
   Iteration 167/ADR-165 implements compiled SDK-proof validation, owner-choice
   preservation, visible expiry and confirmed owner-signed relay editing. The
   approved three-endpoint SDK document now replaces the development placeholder
   in source, with its dedicated public curator pin and real 30-day validity.
   A fresh-root smoke verifies import and disable preservation across restart;
   one browser edit smoke passes. Distribution, native/field acceptance and
   longer retention are separate; see the approved proposal and iteration 174.
4. **P/E — the NAT/route/field and platform scope is wider than current smokes.**
   `scripts/lab/README.md` explicitly distinguishes routed-subnet experiments
   from the requested NAT matrix. ADR-139/140 record local native upgrades and
   off-link recovery, not physical operator/ISP/SIM results. The recorded Windows
   default-scheduling timing blocker remains open; historical isolated Linux
   gate results cannot close it.
5. **B/P/E — preview release/publication completed; acceptance is deferred.**
   Source 7fd53b4 was tagged v0.1.0-preview.4 and published by the successful
   tag-only workflow. Its 53 assets include eleven SPDX documents, twenty-six
   Sigstore bundles, self-signed Windows payloads/setup, provenance and the
   SDK-signed shelf of all eleven final platform downloads. The workflow wrote
   exact metadata to main in ccd047c and proved its live Pages bytes. Pages now
   uses main /docs. The [release record](measurements/release-publication-2026-12-04.json)
   preserves this evidence; the earlier remote record remains historical.
   Real application captures and preview feature labels replace the mock hero.
   The [live receipt](measurements/publication-2026-12-04.json) confirms seventeen
   exact public files, including favicon formats, demo and all eight screenshots.
   Broad native/field and milestone acceptance remain open.
6. **Repaired — copy checks and security documentation had drifted.** The focused
   product-copy check failed on new compatibility literals, a duplicated snapshot
   manifest name, active ADR branding and installer smoke fixtures. Input names
   are now centralized; the exact-constant exception is narrower than the former
   whole-file filename exception. The coexistence-only script lives in existing
   test-data scope, not product output. Active copy is Beacon-owned; original
   input identifiers remain permitted only as reviewed read-only compatibility.
   SECURITY.md now describes implemented development owners and their limits,
   including hosted-phone HTTP, without claiming release/field qualification.

## Invariants: explicit named contracts

| ID | Required proof | Current evidence and limit |
|---|---|---|
| I1 | Folder reachable in under 2 seconds, no manifest/restart | B/P: `TestDropFolderBecomesReachable`, Sites watcher/server; Windows timing blocker prevents broad native acceptance. |
| I2 | No writes/deletes/creation in a site tree | B: `TestAppFolderIsReadOnlyToUs`, scanner/static tests; ADR-118 state separation and ADR-148 import/source preservation. New preconfigured-source guard precedes lock creation. |
| I3 | Every advertised interface address responds | B/P: `TestAdvertisedURLsAllRespond`; gateway/launcher and freshness owners, ADR-110/115/125. Full platform/field scope remains. |
| I4 | Broken site cannot break another | B/P: `TestOneBrokenAppDoesNotAffectOthers`; actual native default-scheduling criterion remains open. |
| I5 | Session-specific consent for beyond-LAN exposure/trust | B: sharing/HTTPS/router/lighthouse/Square consent owners and smokes; administrative/trust/OS interaction acceptance still open. |
| I6 | Every WAN dial has introduction/user provenance | B/P: `TestNoDialWithoutIntroduction`, `TestRecordSchedulerHasProvenanceAcross10000Ticks`, address-book/internet guards; actual wire/field scope remains. |
| I7 | Every traffic limit under adversarial input | B/P: iteration 154 named contract covers 5,000-record/source and hostile exchange input bounds, persisted destination/retry, shared SDK/byte caps and broadcast/jitter. Kernel TCP keepalive bypass fixed. The 500-entry warm-book cap remains; no 5,000 admitted-row or whole-wire/native battery/field claim is made. |
| I8 | Every Beacon behavior with internet absent; no hidden hosts | B/P: `TestWorksWithInternetPathAbsent`, drill/runtime and blocked-source tests; substantive `TestNoHostLiteralsOutsideSeedLists` source guard and rejection smokes at iteration 159. All-behavior/platform and physical egress scope remain unproven. |
| I9 | Any of four services may fail independently | B: `TestServiceFailureIsContained` and actual supervisor/runtime owners. Recent features do not create another service. |
| I10 | Relays/mailboxes/store never retain private plaintext | B/P: SDK NIP-17/44/59, `TestMailboxStoresOnlyCiphertext`, encrypted owner stores and recipient-private offline files. Hosted-phone plain HTTP is a disclosed architecture limitation; do not call it independent phone end-to-end encryption. |
| I11 | Shown states/reach/URLs require true fresh stored facts | B/P: named randomized encrypted-store/source-and-shipped label contract added at iteration 153; stale mailbox caching repaired. Existing reach/gateway freshness fragments remain distinct from broad native/end-to-end acceptance. |
| I12 | All available allowed paths offered; second copy shown once | B/P: named real encrypted multipath/dedup/first-and-all-path contract reconciled at iteration 153; existing policy filtering and ADR-140 actual-main recovery remain bounded evidence. Full GP-8 scope stays open. |

## Golden paths

| ID | Required end-to-end result | Current evidence and remaining scope |
|---|---|---|
| GP-1 | Install → name/identity → Reachable now | B/P: first-run/desktop/installer owners, ADR-117/141/142/148; broader native OS and signed distribution pending. |
| GP-2 | Two Wi-Fi computers find each other <5s and message | B/P: signed LAN discovery and actual-command messaging smokes; simulated/local topology is not physical cross-device coverage. |
| GP-3 | QR → phone name → browser message seen by host | B: ADR-102–108 and actual-command phone/file smokes; required physical-device/390×844 acceptance is not promoted by one 320px file smoke. |
| GP-4 | SMS-sized code → contact | B: signed SMS introductions/address book and CLI/API flow; human safety-number verification remains a deliberate separate action. |
| GP-5 | Cut international routes → Country only → NAT mailbox states | P/E: reach, topology, mailbox and route-loss pieces exist; no complete requested NAT/route/SIM acceptance record. |
| GP-6 | Contact live site → host offline → labelled saved copy | B/P: ADR-110/115/123/125 native/browser evidence; S5/platform/field scope still bounded. |
| GP-7 | Hotspot/USB to isolated node → own installer handed on | B/P/E: encrypted bundle jobs/CLI, shelves and phone links exist; physical hotspot/USB/new-computer signed-installer acceptance absent. |
| GP-8 | Different networks, no lighthouse, Internet delivery then automatic Beacon fallback | B/P/E: ADR-140 actual-main WSS/native loss/recovery; local software topology does not prove different-network/ISP field behavior. |

## Architecture and cross-cutting requirements

| Handover section | Owner/artifact | Status and open scope |
|---|---|---|
| Revisions 1.1/1.2, 0.1, 1–3 | `cmd/beacon`, `internal/app`, README/ADRs/history | B: unified product and reused-code separation; no Python sidecar, DHT, telemetry or concealment claim. Full ladder acceptance remains open. |
| 0.2 defaults | config, seed approval, Squares, language owners | B/P/E: Squares/config defaults and the owner-approved SDK-signed three-relay document ship in the preview; operational lighthouses remain human-supplied. |
| 6.1 | app supervisor and root runtime | B: four equal invocation-owned services, common identity/config/state/HTTP ownership and backoff/containment. |
| 6.2 | `internal/identity`, first run, hosted owners | B: one installation key, protected storage, QR/safety-number verification and SDK recovery; phone identities are separately held keys. |
| 6.3 | LAN, address book, signed records/seeds, exchange, lighthouse, invite owners | B/P/E: signed/name-private broadcast, legacy read-only listener, 6h/expiry publication, authenticated bounded exchange, optional private-subnet scanner and four lighthouse roles exist; physical/default-seed acceptance pending. |
| 6.4 | native links, provenance/policy, router owner | B/P: LAN/IPv6/QUIC/TCP-Noise/relay/AutoNAT/DCUtR paths and explicit mapping; ADR-160 carries large site/file/WebSocket traffic through a guarded native TCP circuit with source/destination cancellation. Requested NAT/native/field scope remains open. |
| 6.5 | `internal/links/policy`, transport credit, activity owner, Network view | B/P: 20/60/hour, 200/day, 32/512 connections, jitter/retries, signed broadcast and shared byte guards have scoped tests. Whole-wire idle and adversarial-system budgets remain unproven. |
| 6.6 | Events SDK/store/relay/reconciliation/receipts/mailbox/files | B/P: pure-Go encrypted SQLite, signed SDK events, negentropy, message/device evidence, 50 MiB/14-day mailbox policy and resumable BLAKE3 file chunks; ADR-159 adds exact-size direct-native file allowance and store-epoch ownership. S7/native macOS WSS/full I10–I12 acceptance pending. Optional Read is not claimed. |
| 6.7 | native HTTP, Sites gateways, saved/distribution owners | B/P: distinct ports, credential stripping, sandbox, worker/size guards, launchers, visibility consent, signed BLAKE3 copies and redistribution; ADR-126/158 implement the S5 spike, ADR-159 bounded objects/producing epochs, and ADR-160 larger guarded TCP circuit transfers. Broader NAT/native/platform/field scope remains open. |
| 6.8 | evidence-based reach and root topology | B/P: all labels and exact current facts, no public ping target; real ISP/country/filtered-route acceptance pending. |
| 6.9 | Safety, access/PIN, delivery policy, identity, wipe owner | B/P: backup, typed/quiesced managed deletion, cautious mailbox policy and disclosures. OS trust/administrative and field scope pending. |
| 6.10 | Events phone keys/sessions, LAN phone UI/API | B: one-use 10-minute invitations, own identity/CSRF, no worker/install prompt, host disclosure, text/files/offline operations; plain HTTP is explicitly limited. |
| 6.11 | config/state, Events/address book/transfer SQLite | B: atomic local config/preferences, managed encrypted stores, ADR-018; no migration to an unrelated store or another product's data. |
| 6.12 | delivery policy, multipath, measured native selector, shelves | B/P: automatic/internet/beacon/cautious filtering and runtime fallback, path details, four WSS cap and blocked-path tests; macOS adapter implemented at iteration 152, native Mac and full different-network proof pending. |
| 7.1 | go.mod/go.sum and dependency ADRs | B/P: pinned pure-Go stack and documented SDK fixes; no new dependency in this audit. Cross-builds are not native execution proof. |
| 7.2 | own skeleton/history, manifest compatibility, first-run import | B: local import now implemented with source/hash/output boundaries; prior repositories remain untouched. |
| 7.3 | source layout and area/global command dispatch | B: required areas and commands are present; no second product shell. |
| 8.1–8.3 | shared resources, lazy UI/catalogs, references/demo | B/P/E: bundled OFL fonts/tokens/Beam, words/shapes, themes, initial-load cap and scoped accessibility/browser evidence; whole current screen/keyboard/theme/language acceptance and Banglish read-aloud not certified here. |
| 11 | gate/scripts/STATE/ADRs/main history | B/P/E: main commits and the preview tag are pushed without PR; source constraints remain. Testing/acceptance are deferred and milestone-complete tags are not asserted. |
| 12 | tag-only workflow, release tooling, shelves, ADR-163/164/167 | B/P/E: public preview has signed/attested artifacts, eleven exact-input SPDX documents, checksums, workflow-produced metadata and an SDK-signed eleven-installer shelf; native/field acceptance remains deferred. |
| 13 | human input | E: default relay signing, release secrets and main /docs publication are resolved; initial different-network lighthouses/seed, two-SIM results, Banglish review and native/field acceptance remain. |

## Spikes and landing

| Item | Evidence locator | Status |
|---|---|---|
| S1 shared identity | ADR-019, identity/native link owner | B: SDK secp256k1 installation identity; no new cryptographic construction. |
| S2 embedded zero-CGO relay | ADR-018/021 and encrypted store | B/P: native/isolated evidence exists; current macOS native scope is not inferred from cross-builds. |
| S3 negentropy | ADR-021 and Events reconciliation | B/P: bounded SDK/stream spike and later production paths; complete partition/current-platform scope not recertified here. |
| S4 size/RSS | ADR-029, historical deltas, current artifact sizes and `runtime-smokes-2026-12-04.json` | B/P: historical full-profile evidence plus a 10.94s current Windows LAN startup smoke (53.36 MiB peak/final). Current five-minute/native-platform aggregate scope remains unproved. |
| S5 ReverseProxy/WebSocket/large downloads | gateway/native HTTP owners, ADR-126/158/160 | B: real two-main delayed five-MiB download/form/WebSocket through both proxies/native stream, direct off-link TCP/QUIC byte/grant smokes, and three-node TCP circuit site/file/WebSocket/source-withdrawal smoke. Full B6 NAT/native/field qualification remains separate. |
| S6 lookup | ADR-016 and landing language sources | B/P: browser-origin CORS evidence remains historical; the current main /docs publication is independently byte-verified. |
| S7 default public relays and retention | ADR-057/066/153/161/162/163/165; actual NIP-77 store recovery, original-event readbacks at 8,060/8,081/8,730 seconds, approved public document, compiled loader and real browser owner-edit flow | B/P/E: owner-approved SDK-signed Bitcoiner/Ditto/NOS defaults ship in the preview, bootstrap in the actual root and preserve disable on restart; bounded retention and wider native/field acceptance remain distinct. |
| 9.1 order/copy/languages | scripts/landing, docs/index/en, authoritative companion copy | B: recorded generated-page/copy checks; no feature promoted in this audit. |
| 9.2 precedence/privacy/lookup | landing generator/JS, ADR-016 | B/P: query/storage/country/fallback and no-lookup cases have recorded browser tests; live origin/publication scope remains separate. |
| 9.3 OS/phone downloads/checksums | release generator and live same-origin metadata | B/P/E: workflow verified public bytes and SHA-256 for eleven platform downloads; native installation acceptance remains deferred. |
| 9.4 truthful features | docs/status.json, landing status validator | B/P/E: included preview capabilities are listed with an explicit acceptance-pending notice; no broad milestone completion is advertised. |
| 9.5 budget/themes/fonts/privacy/screenshots | landing resources, real captures and historical checks | B/P/E: real desktop/phone captures use unchanged application UI source; both languages/themes and SVG/ICO assets are included. Historical budget/AA checks remain distinct from deferred acceptance. |
| 9.6 labelled same-origin demo | scripts/demo and docs/demo | B/P/E: generated sample-data demo is included in main /docs publication; broader acceptance remains deferred. |

## Milestone criteria index

Numbers below follow each bullet in handover section 10, preserving its scope.

| Criterion | Required result | Current status / evidence boundary |
|---|---|---|
| U1.1 | Four equal services | B — supervisor/runtime and containment tests. |
| U1.2 | Name/key first, optional folder, no hosting-first setup | B — first-run and ADR-117/148. |
| U1.3 | One canonical config/state/port | B — config schema/root runtime. |
| U1.4 | Reachable now/Home/Sites, no launchpad | B — shell/Home sources, ADR-027. |
| U1.5 | Area/global CLI | B — main/area dispatch and focused command smokes. |
| U1.6 | Behavior-only move commit; green before/after | P — historical STATE/Git evidence; not re-proven by current smokes. |
| U1.7 | Beacon-owned identifiers/copy | B — focused audit check repaired; exact read-only input constants remain distinct from output. |
| U1.8 | Current/legacy manifests honored, neither written | B — app manifest owners and source-preservation checks. |
| U1.9 | Four independent panic failures | B — named I9 test and supervisor. |
| U1.10 | I1–I5 unchanged and passing | P — source checks retained; native timing blocker not closed. |
| U1.11 | Historical docs, ADR-015, revision record | B — history/handover tests and STATE. |
| B0.1 | Full clean-checkout gate including zero-CGO targets | P — isolated Linux historical passes; current/native unqualified acceptance absent. |
| B0.2 | Product/install IDs and actual prior-install preservation | B/P — ADR-141/142 native per-user proof; all-user/admin/trust scope pending. |
| B0.3 | Landing key parity/current generated pages | B — generator/parity records. |
| B0.4 | HTML/150KB/resources | B — local checks recorded; no new broad run. |
| B0.5 | Browser lookup/precedence/privacy | B — stubbed/no-request cases recorded. |
| B0.6 | Both locales/themes AA and 320px | B/P — historical matrix; whole current product not inferred from it. |
| B0.7 | Empty-release links are not dead | B — null metadata/Coming behavior retained. |
| B0.8 | ADR-015/016/017 | B — artifacts present. |
| B0.9 | Manual live Pages 200 | P/E — workflow proves live main /docs metadata; manual acceptance remains deferred. |
| B1.1 | S1/S4, footprint deltas | B/P — ADR-019/029; latest loaded footprint needs qualification. |
| B1.2 | Owner-only unique/restart-stable key | B — identity tests and actual first-run owners. |
| B1.3 | Simulated LAN discovery <5s | B/P — LAN tests/records, not physical all-platform proof. |
| B1.4 | Signed/name-private/tamper-dropped broadcast | B — LAN datagrams and ADR-026. |
| B1.5 | Read-only legacy discovery/listing | B — listener and API legacy flag; no legacy sends. |
| B1.6 | 60s empty-list zero WAN dials and no hidden hosts | B/P — historical idle checks and iteration-159 shipped-source host-literal contract; whole current wire scope pending. |
| B1.7 | I9 includes Links | B — supervisor integration. |
| B1.8 | Every string en/bn-Latn | B/P/E — catalog parity/scoped UI checks; human review/current full surface pending. |
| B1.9 | Network group and live demo | B/P/E — Home and labelled static demo are published; field/manual acceptance remains deferred. |
| B2.1 | S2/S3 ADRs | B/P — ADR-021, exact qualification limits above. |
| B2.2 | LAN queued/delivered/offline return <5s | B/P — actual runtime/delivery tests; whole requested scope remains bounded. |
| B2.3 | Two-way partition converges stores | B/P — SDK/reconciliation and runtime records; current full scope unaccepted. |
| B2.4 | Third-party/store ciphertext only | B/P — mailbox/native/store and offline-file proof; hosted-phone HTTP limitation remains explicit. |
| B2.5 | Wrong key cannot open DB | B — Events encrypted identity proof/checks. |
| B2.6 | Randomized shown/stored state equality | B/P — iteration 153 named delivery contract checks sixty stored/source-and-shipped-renderer snapshots; broader native interface acceptance pending. |
| B2.7 | Lazy chat / 100KB core | B — scoped module/complete initial-load checks. |
| B2.8 | Browser chat/state/AA | B/P — scoped browser records, no whole current matrix claim. |
| B2.9 | S7 and shipped signed editable defaults | B/P/E — the public preview includes compiled proof/choice/expiry handling, owner editing and the approved SDK-signed three-relay document; wider native/field acceptance remains unproved. |
| B2.10 | No-LAN WSS Internet receipt | B/P — actual/stub WSS records; macOS adapter now exists, native execution pending. |
| B2.11 | Both-path offers, once-only chat, all path details | B/P — iteration 153 named contract retains real encrypted dual offers, once-only presentation and all/first path evidence; full different-network acceptance pending. |
| B2.12 | Every other B2 behavior with relay blocked | B/P — blocked-path/drill/recovery checks; universal/current-platform scope not proven. |
| B2.13 | Three modes and no relay in beacon mode | B — delivery/provenance/source guards and runtime smokes. |
| B2.14 | At most 4 relay connections, no learned endpoints | B/P — shared connection/signed-list implementation; whole hostile wire qualification pending. |
| B2.15 | Delivery card/message path presentation | B — lazy Network/Chat owners and scoped browser evidence. |
| B3.1 | Single-use 10-minute QR | B — phone invitation/session tests. |
| B3.2 | Own identity and every dashboard mutation refused | B/P — API/cookie/CSRF/native file smokes; universal API surface proof not inferred from one denial. |
| B3.3 | Host storage/read disclosure | B — Join copy, ADR-145, actual browser. |
| B3.4 | No service worker | B — phone shell/plain HTTP design and refusal guards. |
| B3.5 | 390×844 join/name/Home/send | B/P — recorded phone flows; recent 320px file proof is additional, not a replacement. |
| B4.1 | SMS ≤160 GSM-7, single-error detection, expiry | B — signed SMS codec and ADR-049. |
| B4.2 | Bad/expired records never dial | B — address-book/provenance checks. |
| B4.3 | 10,000 tagged scheduler ticks | B/P — named scheduler source exists; not re-executed in this audit. |
| B4.4 | Durable book and once/backoff stale attempt | B — store/scheduler owners and recorded tests. |
| B4.5 | Authenticated/quota peer exchange | B/P — record exchange, shared budgets; hostile-system qualification pending. |
| B4.6 | Verified seed imports and visible signers | B — seed review/approval owner and ADR-052/053/057. |
| B4.7 | QR contacts become verified only after safety number | B/P — contact/verification controls and recorded flow; physical verification is user action. |
| B5.1 | Full named NAT matrix/direct ratio/≤15s symmetric relay | P/E — routed lab explicitly excludes this scope. |
| B5.2 | 5,000 hostile records, every traffic limit | B/P — iteration 154 named I7 proves bounded owner/admission behavior under oversized input; whole physical idle-wire/native battery/field scope remains open. Warm book stays within §6.3's 500-entry cap. |
| B5.3 | No bootstrap/DHT/hidden hosts | B/P — explicit transport configuration and substantive shipped-source host-literal contract/rejection checks (iterations 159/171). Whole physical egress and native/field scope remain separate. |
| B5.4 | Fastest sites/files, ordered fallback and GP-8 | B/P — measured selector/native files and ADR-140; different-network scope open. |
| B5.5 | Every reach label/no fixed ping host | B/P — evidence reducer/topology; no live ISP proof. |
| B5.6 | Filtered routes → Country only within one interval | P/E — local fixtures/role evidence are not the complete requested lab result. |
| B5.7 | Session roles/mapping consent and relay/mailbox bounds | B — four role/router/policy owners, ADR-086–093/137. |
| B5.8 | Cautious mode never directly dials contacts | B/P — policy/source guards and ADR-119; whole field scope not inferred. |
| B5.9 | NAT mailbox queued → named mailbox → delivered | P/E — authenticated receipt/mailbox software exists; complete NAT scenario absent. |
| B5.10 | Spoken PAKE via lighthouse/wrong-word privacy | B/P — maintained OPAQUE construction/role/CLI sources; broader network proof pending. |
| B5.11 | Two-SIM operator test | E — human result absent. |
| B6.1 | S5 ADR/full scope | B/P — exact spike implemented in ADR-126/158; current direct-native bulk behavior smoke checked. Full B6 circuit/native/field qualification remains open. |
| B6.2 | Distinct ports/credential/CSP/worker/response bounds | B/P — gateway/native HTTP checks; large/native platform scope pending. |
| B6.3 | LAN refusal and per-session peers/Square consent | B — current grant/visibility owners and ADR-122/124. |
| B6.4 | Fresh ≤60s Home or labelled saved copies | B — current evidence/launcher/saved-provider owners. |
| B6.5 | Actual site appears/opens/offlines in one interval | B/P — actual-root/browser evidence; field/platform scope pending. |
| B7.1 | Tampered manifest/chunk refused, as-of label mandatory | B — snapshots, encrypted saved store, launchers; ADR-114/115/125. |
| B7.2 | Own platform installers match release SHA, Join links | B/P/E — published SDK-signed shelf binds all eleven final platform downloads; real native/phone installation acceptance remains deferred. |
| B7.3 | Encrypted USB message/book merge, repeat no changes | B/P — owner jobs/CLI/application records, plus recipient-private files; physical USB scope pending. |
| B7.4 | Drill enforces stated duration/dials, auto ends/report | B/P — drill/policy/runtime owners and recorded smokes; wider field scope pending. |
| B7.5 | Full GP-7 | P/E — release shelf exists; physical installation and transport acceptance remain absent. |
| B8.1 | Typed wipe, no key/DB, honest limits | B/P — ADR-118 actual-main/browser managed deletion, not secure-erasure/OS-global cleanup. |
| B8.2 | First-run code restores same identity | B — ADR-117 recovery; later setup changes retain focused recovery smoke. |
| B8.3 | Square ≤3 hops/dedup/rate/mute | B/P — ADR-120/121 scoped backend/UI; whole network/platform scope bounded. |
| B8.4 | Safety/provider page both languages | B/E — lazy Safety and catalog parity; human Banglish review pending. |
| B9.1 | Four parsers fuzzed 60s each | P — some historical parser fuzz records exist; complete exact/current record not established; new broad runs excluded by owner policy. |
| B9.2 | Vulnerability/static analysis, soak, idle/RSS budgets | B/P — historical gate records plus current short Windows working-set observation; current aggregate vulnerability/soak/whole-wire/native memory acceptance remains unproved. |
| B9.3 | Signed release, metadata workflow, installer shelves | B/P/E — v0.1.0-preview.4 publishes signed/attested artifacts, exact-input SPDX, checksums, verified metadata and SDK-signed installer shelf; acceptance remains deferred. |
| B9.4 | Real matching screenshots and truthful feature blocks | B/P/E — real preview screenshots replace mock data; capability labels explicitly retain pending acceptance. |

## Next work and evidence policy

The iteration-152 macOS guarded WSS/DNS adapter implements the controls below.
Apple documents local certificate
and cached-only revocation options in its [security tool source](https://github.com/apple-oss-distributions/Security/blob/main/SecurityTool/macOS/security.c),
and hostname/server-policy evaluation and PEM chain output in its
[verification implementation](https://github.com/apple-oss-distributions/Security/blob/main/SecurityTool/macOS/verify_cert.c).
Its [scutil manual](https://github.com/apple-oss-distributions/configd/blob/main/scutil.tproj/scutil.8)
distinguishes default and supplemental DNS configurations. Native execution and
no-network proof on a real Mac are still pending. The implementation uses public
DER file inputs and explicit SSL-host policy, local-only issuer lookup and
cached-only revocation, requires successful exit before using the selected PEM
chain, then checks that chain with Go against its OS-selected anchor. It never
uses a URL operand or changes native trust. Its managed certificate namespace is
bounded, source-disjoint, identity-checked and covered by wipe. Longest-domain
resolver selection never falls back from a selected private domain to an unrelated
default. Existing signed-source leases, per-attempt contexts, numeric DNS socket
guards and fixed byte/connection caps remain mandatory. No default relay is added.

Retain the shipped-source contract and outstanding physical whole-wire/
native-keepalive traffic scope,
preserve ADR-161/162's resumable retention evidence and the owner-approved
SDK-signed three-relay document included in the published preview.
Preserve ADR-165's startup choice, expiry and reviewed owner-replacement controls.
Bitcoiner/Ditto have bounded real unknown-ID recovery; preserve history-disabled
source limitations. Retain the exact transfer scopes.
ADR-159 implements direct-native attachment/saved-site producing epochs, and
ADR-160 finite guarded circuit transfers. Broader transfer/native/field acceptance
still needs its actual evidence. ADR-126/158 resolve the exact S5 spike
without claiming every B6 path qualified. Request human items only with concrete
reviewable material. Do not
restart extensive qualification loops, relabel isolated tests as field results,
add endpoints before approval, mark shipped IDs, publish or complete the full goal
from this inventory.
