# Beacon local API

**Development contract:** the app owns one HTTP entry point and independently
supervises sites, links, events and the interface. `/` opens Reachable now;
`/_beacon/` keeps the interface available when a site is pinned to `/`.
These routes describe implemented development behavior, not a completed release.
Complete Internet/network qualification and peer-site WebSocket/large-download
acceptance remain unfinished. LAN phone Join, local messaging, native connected-host routing and
owned WSS/mailbox phone recovery have focused smoke evidence.

The dashboard uses this API, and local tools may use it as an integration surface. It is available beneath `/_beacon/` on every active Beacon HTTP or HTTPS listener.

## Peer-site publication controls

These development endpoints require the loopback operator capability on every
method. POST also requires the exact Origin, current UI CSRF and strict bounded
JSON. PIN/phone credentials cannot grant peer publication.

| Method | Path | Contract |
|---|---|---|
| `GET`, `HEAD` | `/_beacon/api/sites/peers` | `{sites:[{slug,name,type}]}` for current session grants, without local paths. |
| `POST` | `/_beacon/api/sites/peers/share` | `{slug,confirmed:true}`; captures one current site for this Sites invocation. |
| `POST` | `/_beacon/api/sites/peers/stop` | `{slug}`; revokes that grant and its in-flight serving authority. |
| `GET`, `HEAD` | `/_beacon/api/sites/peers/remote` | `{sites,observed_at}`; opened gateways with current local evidence, without network I/O. |
| `POST` | `/_beacon/api/sites/peers/catalog` | `{peer,after}`; one secured offered-site page, with an empty cursor for the first page. |
| `POST` | `/_beacon/api/sites/peers/open` | `{peer,slug}`; live response proof and a per-site loopback origin, or an explicitly labelled verified saved copy when live proof is unavailable. |
| `GET`, `HEAD` | `/_beacon/api/sites/peers/saved` | `{available,sites,pending,job?}`; cached local metadata/progress without network I/O. |
| `POST` | `/_beacon/api/sites/peers/keep` | `{peer,slug}`; 202 root-owned `KeepJob` for one saved contact's shared static site. |
| `POST` | `/_beacon/api/sites/peers/cancel` | `{id:JOB_ID}`; 202 after cancellation requested; downloaded progress remains. |
| `POST` | `/_beacon/api/sites/peers/forget` | `{id:COPY_ID}`; removes one retained manifest and unreferenced chunks, closes its origin; 202 `{id}`. |
| `POST` | `/_beacon/api/sites/peers/discard` | `{peer,slug}`; removes the pair's unverified partial manifest; 202 `{id:""}`. |
| `POST` | `/_beacon/api/sites/peers/open-copy` | `{peer,slug}`; revalidates complete bytes and opens the latest retained signed snapshot through its own labelled launcher. |

Default LAN/local visibility alone never serves a peer. Grants capture the path,
kind and configured visibility without changing site files; changed mounts and
Sites shutdown retire them. The separate secured `/beacon/http/1.1` handler also
requires the publisher's explicit saved-contact choice and current transport
admission. It never dispatches to the shared dashboard/operator router.

Secured stream `GET /_beacon/sites?after=<slug>` returns `{sites,next?}` with at
most 32 sorted entries. `?site=<slug>` instead selects one exact grant without
crawling preceding pages. This is offered metadata, not a ready browser origin or
live-site assertion. Other peer requests dispatch only that exact granted mount.
Headers/request/response bounds are 8/64/256 KiB; credentials, cookies and hop
metadata are stripped, service workers are refused and the sandbox is fixed.
Opened gateways return `{peer,slug,name,type,gateway_url,launcher_url,observed_at,
expires_at,live,saved?,saved_id?,saved_at?}`. Saved evidence uses the signed as-of
Unix time and immutable snapshot ID, separately from live evidence. URLs use
numeric `127.0.0.1` on distinct ports in 7400–7999;
the launcher is `/_beacon/launch` and the peer site lives at `/`. These origins
receive no dashboard/operator credentials. Their lifecycle belongs to Sites;
shutdown closes all listeners and joins outstanding operations. Live evidence
expires within 60 seconds and also requires a current admitted private path.
Automatic checks use the existing cached OS activity allowance. Home reloads can
discover existing gateways through the operator-only `X-Beacon-Peer-Sites: 1`
status hint, then load the private Sites module lazily. Default Home adds no
remote-site catalogue or font downloads.

The native site transport compares bounded secured protocol responses on current
private connections before sending the HTTP request. A fresh choice lasts at most
60 seconds and is invalidated by a changed candidate set, failure or withdrawn
policy. Body-free GET/HEAD can fall back in route/transport order; mutations are
never replayed after an ambiguous exchange. Each native HTTP attempt is bounded
to the existing two-second operation policy; selection plus fallback has a
four-second outer bound. No connection or dial authority is added.

Broader WAN/path-loss behavior, WebSocket/large-download qualification and full
B6/S5 acceptance remain open. See ADR-109 through ADR-111 and ADR-115.

## Secured saved-site publication

These paths exist only inside `/beacon/http/1.1`, behind the secured saved-contact
and exact current per-site grant. They are never mounted on the dashboard router.
The native exchange's original 8/64/256 KiB and two-second bounds still apply.

| Method | Secured path | Result |
|---|---|---|
| `POST` | `/_beacon/snapshots/{slug}` | Empty body; 202 capture `{job,state}` for this current shared static site. |
| `GET`, `HEAD` | `/_beacon/snapshots/{slug}/{job}` | `running`, `ready` or `failed`; ready adds signed event `id`, `manifest_bytes` and `content_bytes`. Errors disclose no paths or panic data. |
| `GET`, `HEAD` | `/_beacon/snapshots/{slug}/{job}/manifest?offset=N&size=N` | At most 16 KiB of the canonical signed manifest; `X-Beacon-Snapshot-ID` and `X-Beacon-Snapshot-Bytes` bind the complete artifact. |
| `GET`, `HEAD` | `/_beacon/snapshots/{slug}/{job}/chunk?hash=HEX` | One BLAKE3 chunk named by that exact signed manifest; at most 16 KiB. Stored bytes are rehashed before serving. |

One joined builder runs at a time. Completed captures total at most 128 MiB,
including manifests, with one additional bounded staging capture. Files retain
the offline archive's 32 MiB/4,095-file/portable-path limits. A canonical Nostr
kind-30078 event in `beacon/saved-site/v1` binds slug, name, static rendering flags,
sorted paths, sizes, full-file and chunk BLAKE3 hashes and the signed as-of date.
Receivers must verify the expected transport host and slug before trusting bytes.

Captures are read-only static bytes, with no command/PHP execution, hidden files,
local site manifests or symlinks. They remain immutable inside the current grant;
stop/re-share starts a new grant/version. Revocation, changed mounts and shutdown
cancel serving and join private workspace removal. The recipient Keep job now
resumes encrypted manifest parts and verified chunks in SQLite. Job phases are
`capture`, `manifest`, `files`, `verifying` and `waiting`; states are `running`,
`waiting`, `canceling`, `completed`, `canceled` or `failed`. `done`/`total` count
the current phase's actual unique transfer bytes. Capture metadata cannot mark a
copy complete; the expected host/slug signature and all file hashes must verify.
One root job runs at a time. Current-session transport loss waits on the existing
policy retry ladder; a restart preserves progress but requires explicit Continue.

Live and saved origins remain distinct in one Sites invocation. A live gateway's
failed body-free read may redirect to the owned saved-copy launcher; it never
silently substitutes saved markup under a live origin. Saved gateways allow only
GET/HEAD, retain the fixed sandbox/worker/credential policy and bound reads to
the unchanged response ceiling. Copy removal retires and joins its gateway.
See ADR-113 through ADR-115. Shelves and full B7 acceptance remain open.

## Phone guest endpoints

Join also lists verified local installer shelves when one has been explicitly
imported. `GET/HEAD /_beacon/phone/installers/{shelf_id}/{filename}` serves only
that selected signed file list's flat names, or `manifest.json`. These requests
use the same LAN/Host and UI invocation boundary, but need no phone session or
operator capability. Files are attachments with `X-Beacon-SHA256`, an ETag, fixed
no-store/nosniff/sandbox headers, and verified chunk reads. Single byte ranges
are supported; unknown IDs, names, query strings and cleared shelves are refused.
Downloads have four slots, a ten-minute total bound and five-second write
deadlines; existing phone API bounds are unchanged. See ADR-116.

The private operator API adds `GET/HEAD /_beacon/api/bundle/shelf` for cached
`{id?,signer?,release?,files}` metadata, and POST to `/shelf-pack` with
`{source,checksums,version,destination}`, `/shelf-import` with
`{archive_path,signer}` or `/shelf-clear` with `{}`. Mutations require the existing
exact Origin/current UI CSRF and strict bounded JSON, returning 202 `{id:JOB_ID}`.
Existing bundle job status/cancel applies; operations are `shelf-pack`,
`shelf-import` and `shelf-clear`, and result `installers` counts committed files.
`max_shelf_archive_bytes` is separate from the unchanged encrypted archive bound.
No shelf operation grants a guest an operator credential or installs an artifact.


The LAN-only `/_beacon/phone/` page and its bundled assets bypass the network PIN
only within this namespace. Join uses a single-use, ten-minute fragment token;
the host holds the new signing key. The opaque HTTP-only SameSite=Strict
`beacon_phone` cookie selects the acting phone. No `from`, `owner` or guest-key
field can select another identity. No-store responses include no session secret.

| Method | Path beneath `/_beacon/phone/api/` | Result |
|---|---|---|
| `POST` | `join` | Strict `{token,name}` JSON; returns its public identity, expiry, CSRF token and server observation time; sets the guest cookie. |
| `GET`, `HEAD` | `session` | The cookie's own public session projection. |
| `GET`, `HEAD` | `people` | Host, this phone's own conversation peers and fresh public authenticated connections. `on_computer` means its key is held here, not that its browser is online. Remote `path`/`observed_at`/`expires_at` are per-family evidence, at most 60 seconds old and capped by any signed host binding's expiry. Top-level `observed_at` supports conservative clock-independent expiry. Private host contacts/names are not exposed. |
| `GET`, `HEAD` | `messages?peer=<public-key>` | This phone's newest 200 conversation messages, in chronological order, with actual stored delivery evidence. |
| `POST` | `messages` | Strict `{recipient,body}` JSON; signs and durably queues as the cookie's phone. Returns 201 with the queued message. Body: at most 4,096 UTF-8 bytes; request: at most 40 KiB to accommodate JSON escaping. |
| `POST` | `logout` | Strict `{}` JSON; revokes the cookie's session and removes the cookie. Retains the identity and messages. |

Every POST requires the exact LAN origin. Messages and Logout also require the
session's `X-Beacon-Phone-CSRF`. Join/Logout JSON remains bounded to 4 KiB. All
requests retain the UI's admission/cancellation scope. Guest dashboard mutations
return 403; joining grants neither operator nor PIN authority. `computer` path
evidence identifies local commits between held identities and authorizes no
network I/O. Native hosted identity routing uses the separate secured
`/beacon/hosted-events/1.0.0` protocol, phone-signed expiring host bindings and SDK
recipient receipts. It opens no new connection or dial; historical bindings are
only ciphertext hints for already admitted hosts. Introduced hosted-capable
mailboxes also carry phone originals and signed return controls under the
existing delivery policy. The phone's `in_mailbox` status requires that exact
mailbox's signed retention proof; `delivered` still requires the recipient's
signed receipt. Approved Events-owned WSS sources also carry phone packets,
using one bounded held-recipient filter per existing connection. Joining refreshes
that subscription; retained-set recovery, source journals and return controls
keep each phone's identity across restart. Public OK alone leaves the message
Queued. No extra per-phone clients or endpoints are added. See ADR-105, ADR-107
and ADR-108 for the scope and limits.

The operator's existing encrypted bundle message selection includes all held
phones' queued originals and pending SDK controls alongside desktop work. Import
authenticates for every held recipient and preserves per-identity conversations
and terminal/receipt/original priority. Version-4 `hosted-identities.json` is
encrypted transient metadata: the phone signs its host binding, and that host
must sign the verified archive. Keys, names, cookies and CSRF values are absent;
bindings/proofs never enter the saved-copy cache. Job result `phone_bindings`
reports committed changed bindings, including a prefix before a later stage
fails. Equal replay does not change a route or rearm consumed work. USB-confirmed
messages expose `first_path:"bundle"` and the USB presentation path. See ADR-106.

## Private encrypted offline files

All bundle endpoints require the local loopback operator capability. Mutations
also require the current UI invocation's CSRF, exact Origin and strict JSON
within the unchanged 40 KiB mutation limit. The root owns the single transfer job
across UI replacement and request disconnects. No passphrase, message body,
contact content or private workspace path appears in job status.

| Method | Path beneath `/_beacon/api/bundle` | Contract |
|---|---|---|
| `GET`, `HEAD` | empty | Availability, enabled message/book owners, current-job presence, archive/read/upload/passphrase limits. |
| `POST` | `/export` | `{messages,address_book,passphrase,destination?}`; accepts an export job. Empty destination keeps the encrypted result in private storage for download. |
| `POST` | `/import` | `{archive_path,passphrase}`; CLI-selected absolute input file, never modified. |
| `POST` | `/upload` | `{size,passphrase}`; starts a browser import job for a nonempty encrypted file up to 160 MiB. No filename/path input. |
| `POST` | `/upload/chunk` | `{id,offset,data}`; base64 data at most 24 KiB decoded, at the exact next offset. Returns 202 `{id,offset}` acknowledging the next written offset. |
| `POST` | `/cancel` | `{id}`; requests cancellation, with terminal state reported only after joined cleanup. |
| `GET`, `HEAD` | `/jobs/current` or `/jobs/{id}` | Root-owned current status; `phase:"uploading"` includes `result.upload_bytes` and `result.uploaded_bytes`. |
| `GET`, `HEAD` | `/jobs/{id}/chunk?offset=N&size=N` | Completed encrypted export data (base64) and exact total; at most 1 MiB per read. |

An upload holds the existing single-job admission. One worker owns the private,
exclusive `incoming.age` file and sequential writes; concurrent chunks are
refused. Upload idle expiry is five minutes. Cancellation, expiry, malformed
input and shutdown join the worker and remove its temporary workspace. Browser
refresh recovers progress/cancel controls; an interrupted upload is restarted by
selecting the file again. Completion of the last upload chunk applies nothing:
the existing age and signed-archive verifier must finish before Events/Contacts
consume content. Archive cache hits still invoke idempotent owners. Import alone
does not fabricate sender receipt confirmation. See ADR-112.

## Read-only endpoints

| Method | Path | Result |
|---|---|---|
| `GET` | `/_beacon/api/services` | The four service lifecycle snapshots. Running is not evidence of remote reachability. |
| `GET`, `HEAD` | `/_beacon/api/network/reach` | No-store reach state, active observation coverage, server observation/expiry times and fresh target/transport outcomes. GET performs no probe; POST is refused. |
| `GET`, `HEAD` | `/_beacon/api/network/paths` | Active message policy, optional valid saved mode, and separate supported/allowed/running/count facts for LAN and internet paths. `dialing` contains the current LAN scope's availability, connected-peer count, enforced limits and aggregate signed-record/LAN-discovery/explicit attempt and unintroduced-refusal counts. Its optional `records` contains current self-publication issue/expiry, exchange/import/refusal counts and per-peer/global frame quotas. No signed contents, private addresses, names or keys. Stopped facts are unavailable. No-store; no reach claim. |
| `GET`, `HEAD` | `/_beacon/api/people` | Public installation identity and fresh authenticated LAN peer facts. An available empty list differs from an unavailable service. Names derived from transport keys are not human verification. |
| `GET`, `HEAD` | `/_beacon/api/contacts` | Operator-only saved contacts, local petnames, human-comparison state, safety numbers, record expiry and separate current LAN reachability. No-store. |
| `GET`, `HEAD` | `/_beacon/api/contacts/phones` | Operator-only retained phone profiles (`phones` array), used by Joined phones. No key/session secrets or online-browser claim. |
| `GET`, `HEAD` | `/_beacon/api/contacts/invite?format=qr` | Operator-only JSON with `format:"qr"`, signed introduction text, Unix expiry and base64 `qr_png`. QR is the default when format is absent. Captures current Beacon listener addresses; performs no dial. No-store. |
| `GET`, `HEAD` | `/_beacon/api/contacts/invite?format=sms` | Operator-only JSON with `format:"sms"`, signed introduction `text`, Unix `expires_at` and `characters` (at most 160 single-septet GSM7 characters), without a PNG. Contains one current direct IP listener endpoint; no lookup service or dial. Unknown formats return 400. No-store. |
| `GET`, `HEAD` | `/_beacon/api/messages?peer=<public-key>` | Bounded stored conversation, including canonical event ID, body, timestamp, status and evidenced path. Requires operator authorization below. |
| `GET` | `/_beacon/api/apps` | Visible app index. Add `?include_hidden=1` to include hidden cards. |
| `GET` | `/_beacon/api/apps/{slug}` | One app with detection details and warnings. |
| `GET` | `/_beacon/api/search?q=…` | Ranked, visible app matches. |
| `GET` | `/_beacon/api/urls` | Only currently verified listener, LAN, mDNS, and Tailscale addresses. |
| `GET` | `/_beacon/api/status` | Version, uptime, ports, discovery/sharing state, warnings, update notice, and CSRF token. |
| `GET` | `/_beacon/api/logs/{slug}` | Command-app snapshot as JSON; request `Accept: text/event-stream` for live `logs` events. |
| `GET` | `/_beacon/api/events` | Server-sent `apps-changed` events. |
| `GET` | `/_beacon/api/qr?url=…` | Local PNG QR code for an HTTP(S) URL. |
| `GET` | `/_beacon/api/databases/{slug}?file=…` | Read-only SQLite tables and the first 100 rows for a database discovered in that app. |
| `GET` | `/_beacon/api/addons` | Optional PHP, MariaDB, and PostgreSQL installation/process status. |
| `GET` | `/_beacon/api/https/root.pem` | The local root certificate, after one has been generated. |
| `GET` | `/_beacon/healthz` | Plain `ok` while the server is ready. |

Status and site-detail warnings remain arrays of strings. Owned scan/runtime
notices render in the selected interface language; legacy or unknown descriptors
keep their original message. CLI status warnings retain their machine-readable
codes and may include optional `copy` metadata. Consumers should use codes rather
than parsing human-readable messages. Language selection does not rewrite state.

Local HTTPS `warning` and advertised-URL `message` text also use the selected
language. Tailscale URL entries include optional raw backend `state`; use
`state == "NotInstalled"` for the missing-client action, regardless of message
text. A failed trust-status read produces a warning without a verified positive
trust claim, including when a previously used root file has disappeared. Status
reads do not change certificates, trust or listeners.

Add-on `description` and `message` text also use the selected language. Runtime
names, versions, connection strings, state flags and progress retain their raw
values. Internal language/error bindings are not JSON fields; legacy provider
strings remain unchanged. Reading in another language does not queue an action.

Owned configuration/state/identity and nested site-inspection diagnostics retain
their causes until presentation. Public warnings stay strings; internal error
graphs are not JSON fields. Rendering never repairs or rewrites rejected files.

Service `LastError` and owned app `detection` explanations also use the selected
language. Service state/counters, app kind/runtime and user data retain their raw
values. Private error/copy bindings are excluded from these responses. Detection
bindings survive the optional internal cache metadata; older cache/provider
entries without descriptors keep their original fallback. Reads do not restart
services, rewrite the cache or change a site's files.

Owned transport/message/bundle and SQLite diagnostics retain language bindings
through the same presentation boundary. SQLite driver details remain raw; a
browse failure retains 422 and does not repair the source database. Local relay
HTTP refusals localize owned text, while NIP-01/NIP-11 protocol output keeps its
existing default form. Generated static directory/not-found pages select the
request language without translating filenames or ordinary file content.

## Mutations

| Method | Path | JSON body |
|---|---|---|
| `POST` | `/_beacon/api/sites` | `{"path":"<absolute existing folder>"}`. Operator-only reference registration; does not upload, create or modify site files. Returns 204 after configuration/reconciliation. |
| `POST` | `/_beacon/api/messages` | `{"recipient":"<64-character public key>","body":"text"}`. Operator-only encrypted queue insertion; returns 202 and the stored queued message. Decoded text is limited to 4096 UTF-8 bytes; an oversized body returns 413 before queue insertion. The separate 40 KiB JSON request limit accommodates escaped valid text. |
| `POST` | `/_beacon/api/contacts/accept` | `{"invite":"beacon:invite:v1:…","petname":"optional local name"}` or the complete `BS1:…` SMS code in the same field. Operator-only atomic acceptance as an unverified contact; verifies the signature and 24-hour expiry locally, then returns 204. |
| `POST` | `/_beacon/api/contacts/verify` | `{"public_key":"<64-character public key>","safety_number":"<full grouped number>","confirmed":true}`. Operator-only explicit comparison; returns 204 after persistence. |
| `POST` | `/_beacon/api/apps/{slug}/restart` | `{}` |
| `POST` | `/_beacon/api/apps/{slug}/settings` | `{"pinned":true}` and/or `{"hidden":true}` |
| `POST` | `/_beacon/api/rescan` | `{}` |
| `POST` | `/_beacon/api/open-folder` | `{}` for the Apps root or `{"slug":"notes"}` |
| `POST` | `/_beacon/api/addons/{name}` | `{"action":"install"}`; actions are `install`, `remove`, `start`, or `stop`. |
| `POST` | `/_beacon/api/https` | `{"enabled":true}` |
| `POST` | `/_beacon/api/trust` | `{"installed":true}` |
| `POST` | `/_beacon/api/network-change/dismiss` | `{}` |
| `POST` | `/_beacon/api/sharing/tailscale` | `{"enabled":true}` |
| `POST` | `/_beacon/api/sharing/funnel/{slug}` | To start: `{"enabled":true,"confirmation":"<exact slug>"}`. To stop: `{"enabled":false}`. |

`POST /_beacon/api/network/paths` accepts exactly `{"mode":"automatic"}`, `internet`,
or `beacon`, with the same bounded JSON/origin/CSRF rules. It also requires the
loopback operator capability below. A 204 acknowledges saving the preference;
read `policy.mode` to observe application. Optional `saved_mode` identifies the
currently valid saved preference independently; an unreadable/invalid edit does
not erase active evidence. Policy application and Links restart are independent
of Sites reconfiguration. Conflicting cautious settings return 409 without a
write. No path is made available by changing this preference. Both current
internet capability and running state remain false.

Every mutation requires both:

1. `X-Beacon-CSRF: <csrf_token>` using the current token returned by `GET /_beacon/api/status`.
2. An `Origin` whose scheme and authority exactly match the Beacon request URL.

When PIN lock is enabled, a non-loopback client must first authenticate at `/_beacon/login`; the API then also requires its signed session cookie. The local `beacon` CLI obtains the current token and sends the matching origin automatically.

PIN, PHP-needed and stream-refusal presentation selects a supported `lang` query
before `Accept-Language`. The PIN form retains its selected language on submission;
its 4 KiB form bound, digest check, safe return path and signed 30-day cookie are
unchanged. Successful event names, JSON payloads and SSE frames remain wire data.
Generated PHP-needed pages return the same representation metadata and no body
for HEAD. An already-cancelled HTTP port acquisition returns cancellation before
attempting a bind; the active-context fallback ladder is unchanged.

## Operator authorization and message evidence

Message access, site registration and delivery-setting changes additionally require a loopback connection
and the process-specific `X-Beacon-Operator` capability. Public status responses
never contain it. The OS launcher supplies it in a URL fragment that the shell
removes before making requests; the CLI decrypts its local state credential with
the installation identity. A loopback proxy or a LAN browser does not become the
operator merely by reaching the listener. A network PIN is not a phone guest
credential; phone access uses the scoped QR/session flow described above.

`queued` means the encrypted outgoing event has committed locally. `delivered`
requires an authenticated recipient acknowledgment after recipient persistence;
a successful socket write, export or relay acceptance does not qualify. Forwarded
ciphertext imports do not assert a delivery path. Duplicate gift wraps of one
canonical rumor produce one conversation item. Responses use `Cache-Control:
no-store`; unavailable service operations fail explicitly instead of returning
fabricated messages or delivery evidence.

The events service also mounts `/_beacon/relay` on the shared HTTP server for
local NIP-01 WebSocket clients. It requires loopback remote/Host addresses and an
absent or matching Origin, and accepts only valid recipient-addressed gift wraps.
It is bounded, persists before positive OK and closes its sockets when Events
stops. It is not a public internet relay, mailbox, guest API or internet path.
See ADR-021 and ADR-023 for the maintained upstream concurrency fixes.

Responses are intentionally local-machine APIs, not a versioned public cloud contract. Clients should ignore fields they do not recognize.


## Reach evidence

State is one of `unknown`, `internet`, `country`, `isp`, `lan`, `off_grid`, or
`filtered`. Unknown is a lack of supported classification/monitoring, not an
outage claim. The six measured states follow handover section 6.8; a filtered
country result requires fresh failed QUIC and non-443 TCP attempts for every
answering domestic TCP-443-only lighthouse. Missing protocol data is insufficient.

Coverage reports active LAN/contact/lighthouse/internet observation owners.
Evidence is the latest authorized target/transport outcome within 60 seconds;
new failures replace old answers immediately. Future timestamps beyond five
seconds are ignored. Data is sorted/copied, does not establish person trust,
and contains no private key. The current live producer covers authenticated LAN
Beacon answers only, requiring a currently connected peer. It excludes bare
connections, addresses and unsigned legacy announcements. Other source types
are classifier inputs for future authorized owners, not implemented probes.

Observed/valid-until times let clients retire cached signals. The UI uses
monotonic elapsed request time and drops confirmation on expiry or an API outage.
No API read opens a socket to a target, guesses geography from IP, or contacts a
well-known public host. See ADR-046 for classification, negative evidence and
scope limits. Internet/lighthouse measurements and the B5 lab remain unfinished.


Private contacts remain available when transport policy disables LAN delivery.
All contacts routes require the same OS-local operator capability and loopback
boundary as messages; they disclose no names or comparison state to the public
people endpoint. Accept/verify also require the existing exact-origin and fresh
CSRF checks. Unknown fields, trailing JSON and bodies over 40 KiB are refused.
Malformed/expired invites and wrong safety comparisons return 400, capacity
returns 409, and unavailable/corrupt storage returns 503. An absent owner is 503.

The contacts response is `{"contacts":[...]}`. Each row contains `public_key`,
`peer_id`, `name`, `verified`, `verified_at`, `expires_at`, `record_expired`,
`safety_number` and `reachable`. Verification is an identity comparison, not an
address freshness or connectivity assertion. Records can expire while a saved
verified person remains in the list. Reachable requires current authenticated
LAN evidence; imports create no dial. Reaccepting a fresh record for the same key
preserves prior comparison state. A new public key starts unverified.


The UI invocation owns an opaque random CSRF nonce. Publishing changed site/config
snapshots preserves that nonce so a legitimate read/POST pair cannot race a
render. Restarting the UI invocation creates a new nonce and rejects the old
one. Clients should still read current status before mutations; no mutation is
retried automatically. Exact-origin and operator checks apply independently.

## Private message path evidence

Message responses may additionally contain `first_path` and `paths`. `path`
remains the first confirmed family (`beacon` or `internet`); old messages may
lack the additional fields. These fields remain under the existing private
messages operator/loopback boundary, not the public people/network snapshots.

Each path has `kind`, latest `status`, cumulative `offers`, `started_at`, optional
`finished_at`, `outcomes` and `recent`. Times in this evidence are Unix
milliseconds; the message's `created_at` remains Unix seconds. Logical kinds are
`beacon`, `internet`, `beacon-mailbox` and `internet-mailbox`; at most four exist.
Outcomes count `delivered`, `accepted`, `failed`, `unavailable` and `interrupted`.
`recent` retains at most sixteen `{offer,status,started_at,finished_at}` records
per path, while the counters preserve totals. In-progress attempts use
`attempting` and have no invented completion time. Reopening marks an interrupted
pending offer as `interrupted`, without fabricating acknowledgement or erasing
its reserved due time. Counts represent callback offers, not physical sockets.

Only a recipient-persistence acknowledgement sets Delivered. `accepted` means
forwarding acceptance, without recipient or mailbox-retention proof. First
confirmation can become visible while another offered path is still attempting;
later outcomes update the details. All available allowed logical lanes are
offered together under the same policy. Production wiring supplies direct Beacon,
approved Internet and introduced Beacon mailbox paths. Internet defaults remain
empty; an allowed path does not imply an endpoint or a retained copy. See ADR-054
and ADR-097 through ADR-099.

`status:"in_mailbox"` is a live projection of a verified, named signed storage
commitment. `mailbox` is its public key and `mailbox_expires_at` its signed Unix
seconds deadline; `path` records the family. Canonical work stays queued for
retry/offline ownership until recipient confirmation. Retention alone creates no
`first_path`, `confirmed_at` or device receipt. Expiry restores Queued presentation.
Raw retention proofs are private Events records and are not exported here.

`confirmed_at` optionally records the first local confirmation time in Unix
milliseconds. `receipts` contains at most four sorted `{kind,id,received_at}`
references to authenticated recipient-signed control rumors. Receipt IDs are
private audit references; raw signed packets are not exported by this API.
These confirmations are separate from callback counters/history. A message can
have receipt evidence without a locally recorded offer, and an earlier forwarding
attempt may remain `accepted` after a later recipient receipt establishes
Delivered. Replays preserve the first receipt per lane and the first confirmed
delivery. Existing messages can lack observation times and receipt fields. The
recipient boundary generates/consumes receipts and commits a bounded encrypted
return outbox with each explicit forwarded arrival. Events retries returns
through existing admitted paths and retains them until actual sender consumption;
ordinary forwarding acceptance does not retire pending work. The production
Internet completion/replay client remains required. The internal queue/lease
methods add no HTTP route or public discovery metadata. See ADR-055 and ADR-056.

## Private lighthouse roles

`GET/HEAD /_beacon/api/network/lighthouse` reads current session choices and actual
installed services. `POST` to `/start` takes `{role,confirmed:true}` and `/stop`
takes `{role}` or `{}` to stop all roles. Supported roles are `mailbox`,
`observation`, `relay` and `rendezvous`. Each start requires its own exact role and
fresh session confirmation; it never saves permission. These endpoints use the
same local operator, Origin/CSRF, strict object parsing and no-store boundaries as
the private lists below.

`roles` are requested grants; `active_roles` are installed/published services.
`mailbox_available` reports the actual captured handler/backend. Ordinary
`wan_allowed` stays separate from `mailbox_wan_allowed`, which includes the
restricted permission for current introduced mailboxes. Cautious mode can keep
the latter true while ordinary/private paths are false. This is permission,
not reach or delivery evidence. Role stop revokes access without deleting live
retained ciphertext. The shared 512/32 connection ceiling remains separately
owned by session roles. See ADR-096 and ADR-099.

Mailbox targets can use an existing direct connection or an authenticated limited
circuit. Forwarding requires an independently introduced relay and the mailbox's
current signed record/key; the relay's identity or acceptance cannot substitute
for mailbox retention or recipient delivery. RPCs create no fallback connection.
Private-message permission stays separate. See ADR-100.

Hosted phone recovery uses the separate `/beacon/mailbox-hosted/1.0.0` protocol,
with canonical version-2 `{version,operation,hosted,after?}` page requests and
`{version,operation,hosted,deletes}` cleanup requests. `hosted` contains current
phone-signed host authorizations (at most eight), bound to the secured requesting
host. `deletes` contains at most four `{recipient,event}` pairs, all validated
before an atomic delete. Claims spend the existing record quota; phone groups
share the same four source clocks, 20-second interval, two-second operation bound
and page/traffic limits. Support is read from the authenticated existing SDK
connection, without probing/dialing. Legacy sources remain desktop-only; no
phone-selected key grants access. See ADR-107.

## Private lighthouse lists

Every method below, including GET/HEAD and unknown subpaths, requires the local
operator capability on loopback. Forwarding headers cannot turn a remote request
into a local operator. Responses use no-store and disclose no list metadata to
guest readers. POST additionally requires the exact Origin and current UI CSRF
nonce, with the unchanged 40 KiB request bound. Duplicate/unknown/case-alias
envelope fields, trailing JSON and non-object envelopes are refused.

| Method | Path below `/_beacon/api/network/seeds` | Body/result |
|---|---|---|
| GET, HEAD | empty | `{lists:[SeedSummary...]}`; includes disabled/expired approvals |
| POST | `/review` | `{bundle:object}` -> independent signer evidence, digest, entries and time validity; no persistence |
| POST | `/import` | `{bundle:object,digest:string,confirmed:true}` -> enabled SeedSummary after exact reviewed approval |
| POST | `/enabled` | `{key:string,enabled:boolean}` -> updated SeedSummary; false must be explicit |
| GET, HEAD | `/export?key=KEY` | Complete signed public bundle, without local approval/retry/contact metadata |
| POST | `/sign` | `{manifest:object}` -> bundle signed by this installation's existing SDK identity |
| POST | `/cosign` | `{bundle:object}` -> same current fully valid bundle with this installation's proof added |

The nested signed JSON stays a raw object, bounded to 32 KiB; clients must not
normalize duplicate keys or round its numbers before sending it. Review reports
each full public key and verified flag, even when another proof or the validity
period fails. Import requires all proofs/current dates and the exact canonical
whole-bundle digest. A valid signature identifies its signer; the operator must
separately choose whether to trust that signer for these introductions.

Signing rejects ambiguous unsigned manifests before SDK use and never imports
its result. Co-signing cannot bless an invalid existing proof. List storage,
signing and review remain available with transport disabled. Enabling authorizes
only the existing current policy; roles and addresses are claims, not running
service or reach evidence. Disabling cancels pending list-based attempts without
erasing independent authentic records, connections or human trust.

Malformed content/approval returns 400, list capacity and rollback return 409,
an oversized request returns 413, and an unavailable store returns 503. A
structurally valid but invalid-signature/expired review returns 200 with `valid`
false and complete signer evidence. Format and persistent authority bounds are
in ADR-052; API/CLI/lazy-interface ownership is in ADR-053.

Manifest version 2 adds optional `internet_endpoints`: canonical public WSS URL
strings covered by every proof and the exact review digest. Version 2 may use
`entries: []` for an endpoint-only list; computer entries plus endpoints retain
the combined 32-introduction limit. Review and list responses include the same
optional endpoint array. Version-one content and signatures remain unchanged.
Signing canonicalizes a private copy; review never repairs signed input. Stored
endpoint approval is revocable source evidence and adds no connection/backend.
Internet supported/running remain false until the qualified client exists. No
new HTTP endpoint, trust grant or public discovery metadata is added. See
[ADR-057](adr/057-signed-internet-endpoint-introductions.md).
