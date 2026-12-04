# Host-Literal Contract: Current Implementation Boundary

Date: 2026-12-04. The handover §11.2 permits host/IP literals only in tests,
signed seed lists and the landing lookup constant. No update/runtime exception
has been approved. The remaining named contract is
`TestNoHostLiteralsOutsideSeedLists`.

The two previously fixed autonomous download owners are now migrated:

| Owner | Current behavior | Required source treatment under the written rule |
|---|---|---|
| `internal/platform/updatecheck/updatecheck.go` | No built-in endpoint or default client; the root supplies a reviewed metadata source and approved release prefix while checks are enabled | Guarded source, policy and final-result revalidation; no assets are fetched. |
| `internal/sites/runtimes/manifest.go` and installer | Pinned PHP/MariaDB/PostgreSQL metadata has no URLs; explicit install resolves an exact reviewed artifact and uses the guarded client | Name/version/platform/SHA-256 must match; source ownership survives body close through atomic registration. |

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
retains its cap. Iteration 158 migrates the actual root callers, adds separate
revocable action epochs, holds runtime source authority through registration
and surfaces active/background counts and limits in Network. The former fixed
URLs, fixed release hostname and default-client bypasses are removed.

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

The remaining implementation is the substantive shipped-source/embedded-asset
contract and its narrow local/non-network classifications. The completed caller
migration does not prove that every other literal or actual egress path meets I8.
See ADR-156 for the actual source/cancellation/installation smoke evidence and
`docs/resource-sources.md` for the review workflow.

The written rule was followed without an update/runtime exception or obfuscated
host strings. No passing host-literal contract is claimed yet. Endpoint defaults,
approved signing authority and publication remain separate decisions.
