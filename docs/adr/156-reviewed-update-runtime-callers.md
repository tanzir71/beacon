# ADR-156: Root-Owned Reviewed Update and Runtime Downloads

Date: 2026-12-04. Status: root callers migrated with focused component, real
store/policy and composed local TLS smokes. The named I8 source contract and
broader platform/field/release acceptance remain open. Scope: U1/B1/B2/B8.

## Remove fixed autonomous download destinations

The update checker now requires an injected client, metadata URL and release
prefix. Its built-in API constant, fixed release hostname and default HTTP
client are removed. It reads at most 64 KiB of complete JSON, validates semantic
versions, confines release links to the approved prefix and fetches no assets.
The optional runtime manifest retains the existing pinned versions, SHA-256,
format and executable paths; all three fixed artifact URLs are removed.

The actual root injects `runtimeDownloadSource` into the add-on manager and
`checkReviewedUpdate` into the opt-in update monitor. One deterministic enabled,
SDK-verified source is selected; failure never crawls or tries unrelated hosts.
A runtime must match name/version/OS/architecture/SHA-256 exactly. Metadata uses
only the `updates`/`beacon` purpose and its signed release prefix. Missing or
conflicting pinned identities produce no network request or installation files.

Both callers use the guarded resource adapter and the SAME root-owned address
book, connection counters, traffic owner and offline TLS workspace as the
existing Internet client. No new service, dependency, resolver, proxy, source
default, network budget or automatic installation is added.

Short HTTPS requests use ordinary auxiliary capacity rather than the four-slot
long-lived relay sublimit. Four admitted WSS scopes therefore cannot starve an
explicit install; the shared ordinary cap and four-relay sublimit stay unchanged.

## Own permission through the whole action

Two bounded root policy epochs distinguish runtime and update actions. Source
leases also belong to the current Contacts store invocation. Policy refresh or
drill changes revoke both action epochs; disabling update checks revokes only
update actions. Root cleanup closes all epochs. A final current-policy/store/
source check prevents a stale metadata result from being published.

The runtime source holds an OUTER approval lease through checksum verification,
unpacking and atomic registration. Closing the guarded response body retires
its transport child without ending the installation's source lease. Context
checks interrupt archive reads/copies, and fresh source checks run after download,
after unpacking and before rename. Failure deletes private staging and only
empty registration parents. Source cleanup and manager operation joining occur
on every terminal path. Already installed/start/remove actions need no download.

The store publishes a separate one-item hint on readiness and reviewed update
source changes. The existing monitor consumes it through its enabled check;
this avoids losing startup or newly approved source availability until the
24-hour timer. The hint grants no source/dial authority and steals no Events
or peer-routing notifications. No per-source poller or worker is added.

## Live interface and focused evidence

Network now receives the actual shared traffic snapshot and resource limits.
Its source/shipped lazy module separates ordinary background payload from finite
active downloads and hides missing facts. English/Banglish copy includes the
limits and source prerequisites. [Reviewed Download Sources](../resource-sources.md)
documents the existing signing/review workflow and an unsigned placeholder
manifest; it is not an installed or approved default.

- Update-source/prefix/no-implicit-client, semantic ordering and rejected-link
  component checks passed (0.048s). Pinned manifest, missing executable and
  tampered archive checks passed (0.068s).
- Real root/Contacts selection verifies missing sources, immutable pinned bytes,
  separate update disable, policy refresh, source disable, no selection-time
  I/O and live transfer facts. Existing opt-in monitor and add-on lifecycle
  smokes passed with it (0.116s/0.089s). Readiness/import hint assertions were
  added to the same bounded root smoke and checked afterward.
- Revocation immediately before atomic registration refuses the verified
  runtime and removes staging/empty parents. A monitor smoke proves a newly
  ready source can replace a failed initial check without waiting a day; both
  passed (0.046s/0.047s).
- A real local guarded TLS source composes with the actual installer: a stored
  ZIP larger than the ordinary minute allowance is downloaded, hash checked,
  unpacked and registered with the exact expected executable bytes; its outer
  source survives body close, then all ownership retires (0.097s). The final
  composed smoke also succeeds with all four relay scopes admitted, releases
  only its own sockets and then retires all shared scopes; it and the existing
  unchanged ordinary/WSS-capacity assertions passed (0.099s/0.024s).
- A separate real guarded TLS metadata request returns the expected approved
  release notice, makes one request, fetches no listed assets, uses ordinary
  accounting and releases all sockets/pending bytes (0.099s).
- Selected catalog/argument, embedded-size and product-copy checks passed
  (0.108s/0.049s/0.329s). No broad gate, stress/fuzz/race/browser/platform matrix,
  unchanged timing retry, public download or remote mutation was performed.

The four fixed autonomous download targets and default-client bypasses are
removed. The remaining `TestNoHostLiteralsOutsideSeedLists` still needs actual
shipped-Go/embedded-asset inspection with narrow classifications for legitimate
local/non-network identifiers. These smokes do not certify whole-wire idle,
Mac native execution, NAT/field results, signed distribution or the full handover.
Local-main/no-PR and remote/publication holds remain in force.
