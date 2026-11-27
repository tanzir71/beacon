# ADR-079: Private Offline Job Operator API

Date: 2026-11-27. Status: implemented; isolated whole gate passed; native timing qualification open.

## HTTP Ownership

The root requires its exact OS-local loopback operator capability for every
`/_beacon/api/bundle` route, including GET/HEAD, malformed IDs and unknown paths.
Neither the private job metadata nor encrypted file reads become a guest API.
No-store headers accompany these responses. Existing common request and owner
resource ceilings remain.

POST `/export`, `/import` and `/cancel` run through the current UI invocation's
same-origin/fresh-CSRF boundary. The existing bounded strict decoder rejects
unknown, duplicate and case-alias fields. Passphrases appear only in request
bodies; the standard archive validator retains exact accepted bytes and bounds.
Export selects messages/address-book claims explicitly. Import names one bounded
absolute local archive path. These local paths are not browser file-picker or
upload support. Successful admission/cancellation returns 202 and the job ID.

The application continues to own the actual worker after the admitting request
returns. GET `/jobs/<id>` renders bounded current status and an optional localized
diagnostic. GET `/jobs/<id>/chunk?offset=<n>&size=<n>` returns independent encrypted
byte copies of at most 1 MiB and the completed file size; duplicate/malformed
query fields and invalid ranges fail before reading. Both read routes stay with
the application root while UI is stopped or replaced. Mutations remain unavailable
without a live UI invocation; an older invocation's nonce cannot admit new work.
Canceling is not a joined terminal state: the one work slot stays Busy until the
owner returns. Unknown/replaced IDs retain their existing denial boundary.

The four services remain equal. UI validates mutation requests, Events and Links
own their data operations, and the root owns the joined job/read lifecycle.
There is no fifth service, detached request worker, new queue or raised limit.

## Source and State Separation

State-backed production commands enable jobs with their actual Events/Contacts
owners and a private `.beacon-offline` child of the state directory. Constructor
and unused-runtime semantics remain. Source configuration is checked before
listener/state/identity setup, not after a refused configuration has already
written files. Each job still checks the current configured source policy before
creating/removing workspace state, even while Sites is stopped.

An AppsRoots entry is a collection of immediate source children, not itself a
site. The guard uses the scanner's actual excluded-name rules and checks the
potential child containing the private directory, including missing children.
The hidden private child of a collection root is excluded by those same rules.
Explicit registered sources and collections inside private state are checked in
both ancestor directions. Existing ancestors are resolved to reject aliases;
relative configured paths use the scanner's current-working-directory semantics.
The guard performs no recursive scan and creates no paths.

Runtime configuration application rejects a source overlap before changing Sites.
The production callback keeps using the retained configuration after a refused
edit. This does not rewrite a user's rejected config file or protect against an
owner externally moving/replacing trusted filesystem trees during a write. The
existing trusted-parent/private-permission and descriptor-relative file contracts
remain. No unsafe directory permissions are repaired in place.

## Evidence and Remaining Work

Fresh whole isolated baseline passed at 42fcec4. The first production API check
failed on the absent private route boundary. A missing source-validation API
also failed before implementation. An initial test compile error was a fixture
correction, not a product regression.

A real refusal test then exposed late startup validation: identity.key and
network.json appeared inside the site's folder before startup returned failure
(case 0.04s). Moving validation ahead of setup makes the original source-only
assertion pass under native race in 1.220s (case 0.03s).

The real two-production-node API checks passed native race in 86.132s (two-node
case 76.85s, private API case 7.79s). With LAN stopped and relay lists empty, a
genuine queued message traversed encrypted export chunks and a copied fixture USB
file into the recipient. Writing alone did not fabricate delivery. Cached replay
was idempotent, input files stayed unchanged, and subsequent actual receipt,
terminal and passive proof files produced device confirmation with the bundle
path and zero queued packets in both final complete snapshots.

Native UI replacement/source-policy checks passed in 6.731s (5.37s/0.03s).
They retain root reads while UI is stopped, reject foreign origins and retired
nonces, and refuse a configuration exposing private state. Controlled HTTP
cancellation passed native race in 1.419s (case 0.27s), retaining canceling and
409 Busy until join; this callback gate is lifecycle proof, not fake crypto.
Native lint initially flagged two public test passphrases; only those fixture
constants received explanatory exclusions. A controlled test request now uses
its test context as required by lint. Final native lint has zero issues.

Complete isolated gate passed at source tree
eb9174aedb601d0eaed6dabe901cbd238bf1597e: formatting, zero lint issues, default
race suite (command 163.928s, application 418.387s, bundle 175.844s, Events
419.011s, i18n 2.531s, Links 116.998s, scanner 1.133s, Sites/server 18.182s,
UI 1.719s, dashboard 2.687s, scripts 3.442s, demo 1.314s, landing 1.389s),
version injection, Windows/Linux/macOS zero-CGO builds, tray and shipped scan.
Unchanged transport/book/policy and other packages reused passing Go results;
this does not claim fresh concurrent execution or repair native/fairness timing
qualification. The original four-CPU/six-GiB fixture, default scheduling, all
existing assertions/deadlines and product ceilings remain unchanged.

Baseline/final fixtures were inspected stopped at exit 0 without OOM and removed
with their verified-empty internal network. All owned handles are terminal.
Logs/source archives/modules/tools/shared caches remain under beacon-bundle80-*.
Only STATE and this evidence changed after the validated source snapshot.

CLI export/import, bounded stdin passphrases off argv, exclusive destination
publication outside sites, actual CLI proof and browser file selection/upload
remain next. Sessions without a persistent state directory currently leave
bundle jobs disabled. Saved copies, shelves, drill, physical/field qualification,
native timing qualification and broader handover criteria remain open. No CLI
or milestone flag, SDK/default/limit change, PR, Actions, push, tag, release,
publication or remote configuration action is included.
