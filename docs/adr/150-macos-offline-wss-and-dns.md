# ADR-150: macOS Offline WSS Trust and Owned DNS

Date: 2026-12-04. Status: implemented with focused owner smokes and an arm64
cross-build; native macOS execution and full platform acceptance remain pending.
Scope: B2/B5, I2/I6/I8/I9 and the iteration-151 observed adapter gap.

The previous default public-relay WSS implementation supported Windows and Linux
only. macOS now has an adapter without enabling the network-capable native Go
certificate-pool path. This introduces no endpoint/default, dependency, service,
background loop, trust installation or new socket authority.

## Native trust under the existing attempt

The root passes its source-disjoint, kernel-locked state directory to the
transport. Options cannot change roots, executables or DNS/network targets.
Construction and Supported perform no filesystem or process work. The Darwin
TLS callback is mandatory and rebound to the actual attempt context before the
handshake; cancellation is not left to crypto/tls to interrupt a custom callback.
Windows keeps its existing cache-only callback, including the isolated test
engine hook; Linux keeps its file-backed offline Go verifier.

After a guarded TLS socket supplies a bounded peer chain, the callback checks its
hostname and stages only public DER files in `.beacon-internet/.verify-<random>`.
It invokes `/usr/bin/security verify-cert -q -L -R offline -p ssl -n HOST -P`,
with one `-c` per certificate. It never passes a URL operand, alternative anchor,
keychain override or expiry override. The fixed OS command runs without inherited
PATH/proxy/DYLD configuration. Existing two-second operation and ten-second
attempt limits apply. Output is capped at twice the existing 64 KiB DER ceiling;
the process group is canceled and the command joined before cleanup/operation
release. Failed commands cannot supply trust through their printed PEM output.

Only after native success does a second Go check require the exported chain's
leaf to equal the TLS leaf and validate name, expiry, server-auth usage,
signatures and constraints against its OS-selected anchor. Certificate count,
total DER size and unhandled critical extensions remain bounded. No native
SystemCertPool is exposed. Offline revocation cannot establish fresh revocation
status when no cached status is available; no fresh-status guarantee is claimed.

The managed state/child identities are checked, Unix staging is private, and
concurrent verification is capped at the existing four Internet connections.
Crash cleanup accepts only exact owned random-directory and numeric DER names,
with bounded enumeration; it never recursively removes unknown input. Replaced
directories fail closed. Normal completion/error/cancellation removes an attempt.
Quiesced panic wipe also removes the managed namespace after all owners join.
No certificate staging uses OS temp or a hosted source tree.

## Local DNS configuration, owned numeric sockets

`/usr/sbin/scutil --dns` reads local configuration within the existing one-second
DNS-operation and 64 KiB configuration bounds. Beacon does not give that utility
a hostname and does not call an OS/network-capable hostname resolver. The parser
selects the longest matching supplemental domain, then configured order, before
the existing numeric-server validator. Search suffixes are never appended;
scoped query configurations are not substituted for unbound queries. Link-local
servers retain their zone or use the OS interface index. A selected mDNS,
custom-port, missing or invalid resolver fails rather than leaking the query to
an unrelated default. No public fallback resolver is added.

Actual A/AAAA UDP/TCP sockets still use the existing signed-source lease,
per-attempt reservation, current policy, shared connection/traffic guards and
response validation. Discovery of local resolver settings grants no dial itself.

## Focused evidence and limits

- Windows: selected-chain/staging/cancellation and replacement preservation,
  Darwin configuration selection, existing actual guarded WSS and native Windows
  WSS, plus managed wipe smokes. The Windows certificate fixture moved unchanged
  into a shared test-only file; its existing assertions remain intact.
- Linux: three selected Internet-package owner smokes, including actual helper
  output/environment bounds and deadline cancellation. The existing local image
  ran with networking disabled and the current checkout mounted read-only.
- Root composition: `TestPeerRuntimeKeepsOneInstallationIdentity` passed (0.058s).
- Pure-Go Darwin arm64 Internet test binary and actual `cmd/beacon` binary built.
  Cross-builds are not native execution. `TestDarwinOfflineNativeTrustSmoke` is
  supplied for a real Mac: its positive native call uses a test-only explicit
  ephemeral anchor without trust-store writes; the production factory must reject
  that same untrusted WSS chain and make no issuer/OCSP/CRL fixture request.

The dedicated native Mac smoke has not run here. Physical network/NAT/SIM,
broader platform qualification, required invariant contracts, S7 defaults and
release/publication acceptance stay open. No broad gate, unchanged timing retry,
installer/browser matrix, push, Actions, product signing/tag, release or remote
configuration change was performed. This does not complete the full handover.

## Primary implementation references

Apple's [security command options](https://github.com/apple-oss-distributions/Security/blob/main/SecurityTool/macOS/security.c),
[verification implementation](https://github.com/apple-oss-distributions/Security/blob/main/SecurityTool/macOS/verify_cert.c),
[revocation flags and selected-chain output](https://github.com/apple-oss-distributions/Security/blob/main/SecurityTool/macOS/trusted_cert_utils.c)
and [scutil manual](https://github.com/apple-oss-distributions/configd/blob/main/scutil.tproj/scutil.8)
define the native command contracts. Documentation and source review are not
substitutes for the pending native Mac smoke.
