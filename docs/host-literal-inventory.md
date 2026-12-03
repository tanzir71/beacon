# Host-Literal Contract: Current Implementation Boundary

Date: 2026-12-04. The handover §11.2 permits host/IP literals only in tests,
signed seed lists and the landing lookup constant. No update/runtime exception
has been approved. The remaining named contract is
`TestNoHostLiteralsOutsideSeedLists`.

Two existing product owners need an implementation decision under that rule:

| Owner | Current behavior | Required source treatment under the written rule |
|---|---|---|
| `internal/platform/updatecheck/updatecheck.go` | Fixed GitHub latest-release API; safe release-link validation; update checks default off and run only when enabled | A verified, purpose-bound, editable update source must supply the endpoint and permitted release-link origin. |
| `internal/sites/runtimes/manifest.go` and installer | Explicit optional PHP, MariaDB and PostgreSQL downloads use fixed HTTPS URLs and pinned SHA-256 bytes | A verified, purpose-bound resource catalogue must bind runtime/version/platform, endpoint and expected digest before the explicit install action. |

Versions 1–3 introduce WSS endpoints and native peers. Iteration 156 adds a
separate version-4 resource list with reviewed, purpose-bound HTTPS URLs,
runtime/platform/version/SHA-256 bindings, finite byte limits and exact redirect
destinations. It reuses the SDK signatures, encrypted approval, rollback checks
and revocable source epochs; old lists cannot gain resource authority. The
operator review panel and existing sign/review/import/export/disable API support
this format. Iteration 157 adds an actual resource HTTP adapter using the same
guarded DNS/TLS, destination/retry ledger, connection counters and source leases.
It enforces exact reviewed redirects, body size and joined cancellation; explicit
runtime requests receive finite active byte ownership while ordinary traffic
retains its cap. Update/runtime root callers have not yet been migrated to it.

The resource format alone grants no socket or public download permission. Moving URLs into
unsigned JSON, constructing hostnames from fragments, or exempting either whole
package would not implement the specified boundary. A signed resource format
must distinguish its purpose from peer/relay introductions, preserve review
before import, remain editable, and reject expired or mismatched resources.
Redirect destinations also need explicit authority; existing default HTTP
redirect behavior does not establish that authority.

The source contract must inspect shipped Go and embedded product assets and
recognize network destinations without turning non-network identifiers into
new dialing permissions. Local listening addresses, the synthetic peer HTTP
origin, schema/namespace strings and user-opened documentation links need
explicit, narrow classification. Tests, research-only input documents and the
one permitted landing lookup constant must retain their actual boundaries;
no blanket application-directory exception is acceptable.

The next implementation must connect those reviewed sources and the guarded
adapter to the update/runtime actions, bind root policy cancellation, keep
source ownership through verification/registration, surface active counters and
limits in Network, and then add the actual host-literal source contract. Fixed
URLs remain in both existing owners until that migration; source/adapter support
does not close I8 by itself.

The strict rule is the current implementation target. The alternative put to
the owner is a narrow explicit exception for opt-in update and runtime download
actions. Silence does not approve that alternative, and neither an exception
nor a passing host-literal contract is claimed by this inventory. Endpoint
defaults, approved signing authority and publication are separate decisions.
