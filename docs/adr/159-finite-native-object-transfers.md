# ADR-159: Finite Native Attachment and Saved-Site Object Transfers

Date: 2026-12-04. Status: direct-native object transfers implemented with focused
policy, store, native and application smokes. Scope: U1/B1/B2/B6/B7/B8. Larger
relay-circuit transfers, native/platform/field acceptance and release remain open.

## Authorize an exact object operation

Attachment chunks and saved-site manifest/chunk reads still used the ordinary
59,000-byte minute allowance after ADR-158 fixed active live-site traffic. A
multi-part transfer could therefore stall despite every part being authorized.
These readers now carry a private local FileContext with their expected response
ceiling. It is not serialized or inferred from a request header. Only GET/HEAD
with no body or upgrade can use it; capture/status/listing controls remain ordinary.

The publisher calls EnableFile only after its existing authority checks. Events
requires the stored outgoing message's exact recipient or the hosted recipient's
object/host-bound SDK proof, then finds the exact manifest or chunk. Site capture
and saved-copy publishers retain the current session grant and, where applicable,
the original Square/private request epoch. Their controls create no file owner.
No route, dial, endpoint, protocol, permission, dependency or service is added.

Each response retains its actual object size; the receiver independently caps
it to the requested size. The transport ceiling is 256 KiB per object, with a
30-second lifetime and the original short header deadline. Attachments and site
chunks retain their existing 16-KiB partitioning; attachment manifests keep their
40-KiB bound. The native raw allowance is four times the selected object ceiling
plus 64 KiB for framing/control/acknowledgements/retransmission, rather than the
much larger site allowance. It is finite, cannot renew with time and cannot use
idle bytes after exhaustion. File mode cannot admit a WebSocket or mutation.

Sites and files share the same bounded native owner pool and exact physical
source. Runtime-download admission retains its separate four slots. Raw accounting
still covers all encrypted multiplexed bytes on that source while an owner lives;
it does not attribute ciphertext to individual streams or grant another socket.
Closed pending I/O stays counted until actual settlement. Network receives file
counts/limits alongside site/runtime facts and validates the aggregate and shared
ceiling. English/Banglish copy and the generated local demo are updated.

## Keep the producing invocation through wire completion

Events now transfers its captured store lease to the native response's terminal
cleanup, preserving recipient/source authority through queued output and reader
completion. Withdrawing the store cancels the response and joins that lease even
  if the caller holds Body open. Existing encrypted storage, SDK event crypto,
BLAKE3 validation, per-chunk commit, cancellation and restart/resume remain intact.

The saved-copy application smoke exposed an existing callback-only Sites lease:
the application canceled its derived request context as soon as PeerSiteHTTP
returned. Streaming object responses need that context afterward. The real app
now retains its exact Sites invocation and chains existing response cleanup until
transport Close; release is idempotent. This preserves service/Square/grant epochs
without attaching the locally canceled helper context to the response. The local
file ceiling is also preserved through request.Clone into the native response
reader; a hostile larger declared length cannot lose that ceiling.

## Focused evidence and limits

- The actual off-link TCP smoke uses signed records, the production secured
  transport, SDK-sealed reference, real encrypted Events stores and 256 KiB of
  distinct attachment chunks. It verifies the complete file, active/ordinary
  accounting, an oversized authenticated publisher response, store withdrawal
  while Body is held, and joined native ownership. File markers also refuse
  mutations/upgrades, including a mixed site/file marker (0.493s for the final
  native check; earlier combined site/file checks passed in 1.008s).
- The exact finite object-cap/pending-settlement check passed (0.024s). Existing
  encrypted attachment interruption/tamper/restart, native framing and actual
  hosted-phone/native attachment smokes passed (0.198s/0.032s/0.522s).
- Invalid saved-manifest recovery passed (0.123s). The contact-copy application
  smoke first failed with the premature Sites context release; after that fix it
  passed (1.506s). Public-Square saved-copy and real root reviewed-source/Network
  facts smokes passed together (13.465s). No unchanged timing retry was used.
- Source/compiled Network validation accepts file/site/runtime counts and rejects
  bad sums, shared-pool overflow and missing facts. Selected host/name/copy,
  catalog parity, generated-demo and dashboard size/catalog checks passed
  (1.496s/0.048s/0.059s/0.042s).

The native attachment observation is local off-link software evidence, not an
operator/ISP/device result. Relay forwarding still advertises 128 KiB per
direction and two minutes, and its physical source uses ordinary credit. This
change does not qualify larger site/file transfers through a circuit. Whole-wire
idle, current native/platform/field and full U1/B0–B9 acceptance remain open.
No full gate, race/fuzz/stress/browser/platform matrix, public download, PR, push,
Actions, product signing/tag, release, publication or remote configuration was
performed. Commit locally to main; the full goal and existing holds remain active.

Follow-up: ADR-160 adds finite accepted-forwarding owners and active endpoint
carrier ownership with larger standard circuit limits. Its local native circuit
smoke does not establish broad NAT/platform/field qualification.
