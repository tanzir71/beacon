# ADR-060: Offline Windows TLS Verification and DNS Configuration

Date: 2026-11-26. Status: native Windows transport primitives implemented.
Extends ADR-059's guarded socket boundary. The default macOS path remains closed;
Internet delivery is still unsupported/not running in the app until its actual
Events/Nostr owner and qualified receipt protocol exist.

## Mandatory Offline Verification

Windows' default Go certificate verifier may retrieve missing issuers or trust
data outside the policy dialer. Replace that verifier only, retaining Go TLS 1.3,
ordinary HTTP/1.1 ALPN, the signed hostname, socket/source ownership and budgets.
No constructor loads trust, starts a worker, resolves a name or opens a socket.

The Windows TLS configuration always installs a VerifyConnection callback. It
uses the existing x/sys bindings to CertGetCertificateChain with cache-only URL
retrieval, disabled automatic root updates, disabled AIA and cache-only revocation
retrieval. CertVerifyCertificateChainPolicy applies the normal SSL server policy
with no ignore flags. Require zero chain trust errors and zero policy status;
request server-auth EKU, and use Go's strict SAN/IP hostname verification too.
Missing offline issuer/trust information fails closed. This does not promise a
fresh online revocation result; no OCSP/CRL download exception is introduced.

Go's InsecureSkipVerify field disables its network-capable default verifier on
this one configuration, while the mandatory callback performs full verification
instead. It is not an option to skip authentication. No exported option, config
field, environment variable or retry can remove the callback or ignore its error.
Session caching remains disabled. Explicit fixture root pools retain Go's ordinary
offline verifier; that hook is unexported and never adds host trust.

Microsoft documents the separate flags and SSL policy behavior:

- https://learn.microsoft.com/en-us/windows/win32/api/wincrypt/nf-wincrypt-certgetcertificatechain
- https://learn.microsoft.com/en-us/windows/win32/api/wincrypt/nf-wincrypt-certverifycertificatechainpolicy

Import only presented certificates into a temporary in-memory store, without
installing roots or modifying user/machine stores. Bound peer and selected chains
to 16 certificates and 64 KiB aggregate DER. Copy the OS-selected chain before
freeing native contexts and recheck its pairwise signatures with Go x509, including
its protection against invalid ECDSA curve parameters. Refuse unknown critical
extensions, invalid pointers/counts and a selected chain that changes the leaf.
Every store/context/chain handle has an owned cleanup path, including failures.
No cryptographic construction or algorithm implementation is added.

The local G402 exception documents why replacing the default verifier is required.
G103 annotations audit only the synchronous Windows ABI pointers and bounded
OS-owned arrays/DER copies. They do not disable a linter globally or waive trust,
hostname, purpose, expiry, signature or network admission checks.

## Local DNS Configuration

GetAdaptersAddresses supplies numeric configured DNS addresses from up adapters
with a gateway, in the OS-provided order, consistent with Go's Windows selection.
Read at most a 64 KiB adapter buffer with three bounded configuration calls and
128 adapter/DNS nodes per list. Deduplicate mapped IPv4 aliases, preserve the
interface scope of link-local IPv6 DNS, and refuse deprecated site-local default
placeholders, unspecified and multicast addresses. Select at most three servers.
No configured server means no implicit fallback destination.

This API reads local interface state; it does not query DNS. Every later UDP/TCP
DNS socket still passes through ADR-059's exact-host source, durable retry/rolling
destination, connection and payload admission. Never substitute the Windows name
query API or Go's IP address sorter, since their sockets would bypass that owner.
Signed literal endpoint IPs do not need DNS configuration at all.

The OS API and its adapter/DNS fields are documented here:
https://learn.microsoft.com/en-us/windows/win32/api/iphlpapi/nf-iphlpapi-getadaptersaddresses

Linux retains the same bounded file-backed resolver configuration and offline
certificate verification. No dependency, module version, default endpoint or
application capability is added. The central policy contains all new bounds.

## Verification

Regressions failed first on the missing native verifier/factory/adapter consumer.
Native Windows race tests use unique ephemeral roots and exclusive in-memory
chain engines, with no OS trust or registry writes. They prove valid chains work
and reject wrong hostname, expired/future time, wrong EKU, unknown roots, missing
intermediates, altered signatures and unknown critical extensions. A real local
HTTP server in AIA/OCSP/CRL extensions sees zero requests. Actual guarded WSS
completes a native-verified echo, while the unchanged production callback refuses
an untrusted wire chain before HTTP and releases its real shared socket slot.

Native adapter enumeration and synthetic empty/down/no-gateway/duplicate/mapped/
invalid/placeholder/scoped data exercise configuration bounds without DNS queries.
No live network configuration is required when the OS legitimately has no DNS.
The preexisting guarded DNS/TLS, fifth-connection, source/policy revocation,
redirect and cleanup tests remain unchanged.

Native races passed transport 6.313s, Windows-specific cases 1.744s, book 12.244s
and command 27.835s (policy also passed); native scoped lint reports zero issues.
Actual native DNS enumeration returned two configured numeric servers without
lookup. No frontend/catalog or module/version changed.

The complete isolated Linux gate passed at source tree
`efd725562e3927f9dbd83aa476828d3f33959623`: format, zero lint issues, unchanged
default race scheduling (transport 5.226s, policy 1.047s, book 14.637s, Links
94.501s, command 19.528s), version injection, all three zero-CGO builds, tray and
shipped scan. Only STATE/this evidence changed afterward. All handles reached
terminal results; both owned baseline/final containers were inspected stopped
at exit 0/no OOM and removed with their internal network. Cache/log/source
artifacts remain. No unchanged suite retry or weakened check obtained green.
The separate native whole-suite timing blocker and unticked milestones remain.
No PR, Actions, push, tag, release, publication or remote configuration change.

Still required: macOS offline native verification/configuration and native-host
proof; exact-URL Nostr client wiring and current-attempt success hook; bounded
SDK frames/readers/keepalive/battery and joined lifecycle; qualified receipt
completion/replay, retention/default approval and full B2/I6/I7 evidence.
