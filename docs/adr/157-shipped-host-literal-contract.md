# ADR-157: Shipped-Source Host-Literal Contract

Date: 2026-12-04. Status: source guard implemented; focused rejection and DOM
smokes passed. Scope: U1/B0/B1/B8. Full native, physical-wire, field and release
acceptance remains open.

## Inspect actual shipped inputs

`TestNoHostLiteralsOutsideSeedLists` starts at `cmd/beacon` and traverses owned
imports, including both replaced SDK modules. Go build constraints select all
supported release-platform source profiles without compiling or executing a
platform matrix. Actual embed patterns, including `all:` hidden paths, pull in
product assets. Maintained dashboard counterparts and deployed website inputs
are inspected too; canonical/deployed landing JavaScript and the demo sites
module must match their actual shipped sources.

Go literals, concatenations, same-file constant references and numeric IP
constructors are checked. JavaScript/CSS/HTML/JSON inspection includes escaped
schemes, protocol-relative resource URLs and embedded seed data. Actual SDK
proof verification is required to classify signed seed data: neither its name
nor directory confers authority. The landing exception is confined to its exact
country constant, and landing request inputs are checked separately.

Local OS/catalog/file identifiers, schema/namespace values, certificate SAN,
synthetic stream authority, consented LAN SSDP and manual navigation retain
narrow roles. Known request/dial/resolver arguments do not inherit file/catalog/
schema exemptions. No whole product or replacement-module area is exempted.
Required inert font-license notices remain intact. The complete role inventory
is in [Host-Literal Contract](../host-literal-inventory.md).

This is a source regression guard, not general interprocedural data-flow
verification or proof of every possible dynamic destination. Runtime source
leases, guarded DNS/TLS, traffic limits and physical/native acceptance still
have their own responsibilities.

## Fix actual source findings

LAN selection formerly used a UDP dial to a fixed documentation IP to discover
the preferred source address. It now reads the native routing table through the
existing `go-netroute` dependency, as the router owner already does. Windows uses
`GetBestRoute2`, Linux uses local netlink and BSD uses local route sockets; no IP
probe socket or new dependency is introduced. Existing adapter filtering and
fallback behavior remain.

The optional upstream relay Software documentation URL is removed. The four
dashboard guide destinations now belong to a checked pure anchor factory that
sets text, target and `noopener noreferrer`, with no fetch/dial or navigation
side effect before its caller's explicit user action. The static release anchor
uses the same rel policy. Only the affected module/HTML were rebuilt; the local
demo was regenerated to include current shipped modules and catalogs.

## Focused evidence and remaining acceptance

- The named source contract, moved/encoded/numeric target rejection, replaced
  SDK/platform/hidden-embed reachability, actual SDK signed-data/tamper checks
  and invariant-name guard passed together (1.449s). All fourteen specified
  invariant entry-point names now have substantive implementations; their
  individual scopes do not establish full handover acceptance.
- The source and compiled guide DOM smoke checks all four destinations,
  unknown/inherited-name fallback, safe anchor fields and absence of clicks
  before explicit invocation. It passed without a browser or network request.
- Existing adapter filtering and generated-demo currency smokes had passed
  during this change (0.035s/0.050s). Native Mac execution and physical egress
  were not measured.
- Selected shipped-copy and dashboard embedded-size/catalog checks passed
  afterward (0.463s/0.044s); diff whitespace validation passed.

No full gate, race/fuzz/stress/browser/platform matrix, unchanged timing retry,
public download, PR, push, Actions, product signing/tag, release, publication or
remote configuration was performed. The full U1/B0–B9 goal stays active. S7
publish/readback/retention and approved signed defaults, exact S5 scope, native/
field evidence and distribution/publication remain tracked in the audit.
