# Host-Literal Contract: Current Implementation Boundary

Date: 2026-12-04. The handover §11.2 permits host/IP literals only in tests,
signed seed lists and the landing lookup constant. No update/runtime exception
has been approved. Iteration 159 implements
`TestNoHostLiteralsOutsideSeedLists` with actual shipped-source inspection.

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

The source contract traverses the product's reachable Go packages, including
both replaced SDK modules and platform-selected source for the supported release
targets. It follows actual `go:embed` patterns, including hidden `all:` inputs,
and checks maintained dashboard source, compiled assets and the public website
inputs. Build-profile selection is static inspection, not a platform test matrix.
Tests and unimported research tools are outside the shipped graph, rather than
excluded by an entire application/SDK directory rule.

| Literal role | Inspection boundary |
|---|---|
| Signed seed data | Actual SDK proof verification; filename or directory alone grants no exemption. |
| Landing country lookup | One exact `COUNTRY_LOOKUP` declaration in each identical source/deployed mirror; only the country lookup and relative release-metadata fetch inputs are recognized. |
| Loopback/unspecified and network prefixes | Local address or prefix data; not public destination authority. |
| OS identifiers, XML/SVG namespaces, certificate SAN | Exact values in their actual file/function or markup role; moving a value into a known request/dial/resolver argument loses its inert classification. |
| Files/catalog keys | Non-network values only; literals and same-file constant references in known network sinks are checked again. |
| Private peer HTTP origin | Exact synthetic authority in the stream-backed square exchange; no DNS transport. |
| LAN SSDP | Exact discovery multicast in its existing consented, interface-scoped, TTL-one owner. |
| Help/release links | Explicit safe anchors; four guide URLs live in a checked DOM-only factory, with no fetch/dial side effects. |
| Font licenses | Embedded inert legal text preserves required publisher/license notices. |

The check found and removed a fixed UDP route-selection probe. LAN selection now
uses the already depended-on native routing library and opens no IP probe socket.
The optional SDK relay software-documentation URL is also removed. Dashboard
manual links now consistently carry `noopener noreferrer`; the local demo is
regenerated from current shipped assets.

The named contract plus moved/escaped/numeric targets, graph/embed and actual
signed-data rejection smokes passed (1.449s together with the invariant-name
check). The source/compiled guide DOM smoke passed. See ADR-157 for the scope and
ADR-156 for source/cancellation/installation evidence; `docs/resource-sources.md`
documents review. This is a source guard, not a general static data-flow proof,
whole-wire measurement or native/field acceptance. Endpoint defaults, approved
signing authority and publication remain separate decisions.
