# ADR-115: Keep Jobs and Offline Site Gateways

Date: 2026-12-03. Status: implemented with focused native/browser smoke checks.

The application Root owns one Keep job and the encrypted recipient store from
ADR-114. It is not a fifth supervised service. Constructors perform no I/O;
startup warms existing local metadata without contacting a peer or creating an
unused cache. The private directory remains outside configured source folders.

Keep requires a saved contact and uses only the existing native HTTP round trip.
It starts the grant-bound static publisher, persists encrypted manifest parts,
authenticates the complete canonical event against the expected host/site, fetches
only missing signed chunks and verifies complete files before publication. A
partial manifest is not a saved copy. Staging records share the 128 MiB logical
store budget, with at most 256 pending sources and 256 retained manifests; no
original site/file/HTTP/socket/traffic limit is raised. Network I/O holds no store
gate. Existing SDK encryption and BLAKE3 verification remain unchanged.

The Root context owns work after the initiating HTTP request returns. Temporary
transport errors use the existing jittered 30-second/2-minute/10-minute/1-hour
retry ladder and recheck the saved contact before another attempt. Cancel stops
I/O or the backoff timer and preserves committed progress. Root close cancels and
joins work before closing SQLite. Restart advertises incomplete local progress
but starts no network work: Continue saving (or CLI keep) is explicit. Only a new
verified complete copy retires the pair's older versions; failed updates preserve
the previous ready copy.

Sites owns distinct loopback origins for live pages and immutable saved versions,
using the existing 7400–7999 pool. Binding requires complete-file proof and a
current Root cache check, including after listener acquisition, so removal cannot
publish a late stale origin. Copies stay pinned to their signed version even
when the host returns. GET/HEAD read bounded verified local bytes; mutations are
refused. The fixed sandbox, service-worker refusal and unchanged peer markup
remain. A live GET/HEAD failure may redirect to the owned copy launcher rather
than changing content inside a live origin. The launcher names the full host key
and says Saved copy, as of with the signed UTC time. No label is injected into
the peer document.

Removing/replacing a copy marks it unavailable, removes its gateway entry,
cancels/closes its HTTP server and joins requests before returning. Root locks
are never held across gateway joins. Saved entries require no network freshness
probe and cannot starve live entries. Home/Sites discovers retained metadata via
the existing private status hint and lazy module, showing only live evidence or
verified complete copies. English/Banglish controls provide Keep, progress,
cancel, explicit resume, open and removal; corresponding area CLI commands use
the same operator/Origin/CSRF routes. Cached metadata GET performs no network I/O.

During integration, a reach-evidence gate was found to forbid deliberate native
requests after 60 seconds even on an existing admitted secured socket. Display
freshness is not source authority. Such sockets may now supply fresh protocol
proof while current source/policy checks, response deadlines, failed-route
cooldown and 60-second measurement caching remain unchanged. No dial is added.

Focused evidence: actual application/CLI save, separate live/copy origins,
restart with the host stopped, labelled offline HTML, read-only forms, waiting
job cancellation and removal closing the port passed (1.447s). Store smoke passed
partial-manifest/chunk restart, encrypted data, verification and corruption
refusal (0.207s). Native path smoke includes expired display evidence plus policy
withdrawal (0.288s). Catalog key/argument parity passed (0.043s). Browser smoke
passed UI Keep, live launcher, host shutdown fallback, viewer restart recovery,
saved Home/open/removal, sandbox storage refusal, no outside requests and no
operator forwarding; the saved launcher was inspected at 390px. These are scoped
proofs, not full B5/B6/S5/B7, WAN throughput or field acceptance. Shelves, Safety,
Squares, broader hardening and release/publication work remain. No full gate,
wide matrix, push, Actions, tag, release or publication ran.
