# ADR-049: Signed SMS Introductions

Date: 2026-11-26. Status: SMS software flow implemented; full B4, carrier/phone
field proof and native whole-suite acceptance remain open.

## Behavior

People and `beacon people invite --format sms` create a code carrying the signed
introduction itself. The existing accept command/form accepts either QR text or
the complete SMS code. Acceptance works with transport stopped, without a token
lookup, server, fetch or dial. Human comparison stays an independent local step
using the complete ADR-048 safety number. Neither a signature nor a successful
SMS decode marks a person verified or establishes a route.

The private invite endpoint accepts `format=qr|sms`; absence still means QR.
SMS responses contain format, text, expiry and character count without a PNG.
The People screen switches representations, shows the count/expiry and copies
the whole code. Operator/loopback, no-store, origin/CSRF, body limits and encrypted
contact ownership are unchanged. No new service, listener or outbound path.

## Compact Frame Preserves the Existing Signature

Reuse ADR-047's existing canonical kind-30078 Nostr event, domain tag and full
64-byte BIP340 signature. Do not introduce a signature scheme, truncated key,
token service or alternate stored record. The producer selects one current
direct IP listener before signing, with empty roles/bucket and exactly 24 hours
of validity. These restrictions make repeated/derivable fields removable.
Packing an already signed event with other fields fails rather than discarding
them. QR continues to carry the full bounded listener set.

The version-1 binary frame is, in order:

| Bytes | Value |
|---|---|
| 1 | Magic/version `1` |
| 1 | Flags: bit 0 IPv6, bit 1 QUIC v1; remaining bits zero |
| 4 | Issued-at Unix seconds, unsigned big endian |
| 33 | Original compressed secp256k1 public key, including parity |
| 4 or 16 | IPv4 or IPv6 address bytes |
| 2 | Nonzero port, unsigned big endian |
| 64 | Complete original Nostr event signature |

IPv4 frames are 109 bytes; IPv6 frames 121. Timestamp values beyond uint32 are
unrepresentable; expiry is issued-at plus 86400 seconds. TCP and QUIC v1 are the
only encodable endpoints. DNS names, relay paths, multiple addresses, roles,
buckets and different lifetimes require QR or another future format.

The receiver uses the selected SDKs to restore the exact compressed-key libp2p
identity, x-only Nostr key, peer-bound endpoint, canonical record JSON, domain
tag and event ID. Existing signature/key-binding/semantic/clock checks run before
the event can be accepted. Both compressed-key parities retain the original
peer ID. This changes no stored event or encryption format and adds no dependency
or cryptographic implementation.

Endpoint selection is bounded by the existing eight-address snapshot. Prefer
global IPv6, global IPv4, private IPv4, other IPv6, then loopback; prefer QUIC
within each rank. This selects a published endpoint, not a reachability claim.
Missing current listeners makes creation unavailable. LAN-only delivery policy
and future WAN/provenance admission remain unchanged.

## Text and Error Detection

The code is `BS1:` followed by radix-100 frame digits, `.`, and six canonical
unpadded base64url characters containing a big-endian CRC32C (Castagnoli).
The radix-100 alphabet in order is ASCII `!` through `~` excluding
`^`, `{`, `}`, backslash, `[`, `~`, `]`, `|`, backtick and apostrophe, followed by
`£¥èéùìòÇØøÅåÉäÄÖ`. Space and ESC are absent. Apostrophe is also absent so a
copied code fits the documented quoted CLI argument.

Every emitted symbol is in the single-septet default alphabet of
[ETSI TS 123 038 v19.0.0, section 6.2.1](https://www.etsi.org/deliver/etsi_ts/123000_123099/123038/19.00.00_60/ts_123038v190000p.pdf).
Even the greatest possible 121-byte number fits with prefix, delimiter and
checksum within 160 septets. No extension-table character, Unicode SMS encoding,
concatenation or external lookup is needed by the codec. Carrier/device text
rewriting, transmission and physical-phone compatibility remain field checks.

Compute the checksum over one-byte digit indexes, not UTF-8: a one-symbol
substitution changes one byte and is detected by CRC32C. A strict prefix,
canonical six-character checksum and unsupported-symbol refusal protect the
other positions. CRC detects accidental edits; it never authenticates content.
A recomputed valid CRC over a corrupted signature still fails SDK verification.
The decoder bounds UTF-8 bytes/runes before work, refuses a leading zero digit,
unknown flags/lengths, invalid points and oversized frames. Bounded integer
conversion cannot expand beyond the input cap; accepted output must be the same
canonical signed event. The usual five-minute future skew and exact expiry
boundary still apply. Codes are introductions that permit safe reacceptance,
distinct from B3's future single-use phone session.

## Verification

Native targeted race tests passed in invite, addressbook, Links, dashboard and
the actual two-app command flow. They cover four IP/transport combinations,
exact restoration of the existing signed event, both key parities, expiry,
unsupported signed fields, every tested single-character substitution,
insertions/deletions, adjacent swaps and corrupted signatures with valid CRCs.
The new SMS parser passed a 60-second two-worker native fuzz run: 365510 inputs,
terminal PASS at 61.239s, with a valid signed seed and canonical round-trip/
signature assertions. Native lint reported zero issues.

The actual two-serve/built-CLI browser proof passed SMS creation through UI and
CLI, QR/SMS switching, independent GSM7/count checks, corruption rejection,
reciprocal acceptance with both transports off, independent UI/CLI safety
confirmation, private guest refusal, no external requests/operator leakage,
literal petnames, 320px layout and axe AA in both languages/themes. No SMS was
sent to a person or carrier by this test.

Original-image QR, real Network and full shell browser regressions also passed;
screenshots were inspected. The final whole isolated Linux gate passed at
`d808a7d30b18ed47919ccb0c9de09acc446d6e58`: lint zero issues; all race packages
(command 18.279s, Links 64.125s, addressbook 2.746s, dashboard 1.949s); version
injection; Windows/Linux/macOS zero-CGO targets; optional tray and shipped scan.
Only STATE/ADR evidence changed afterward. Both baseline/final containers were
inspected stopped at exit 0/no OOM and removed with their internal network; logs,
archives, browser tools and shared cache remain. All current validation handles
reached terminal results. No unchanged retry, weakened assertion/bound, PR,
Actions, push, tag, release, publication or remote/installed-OS change.

Scheduled republication, provenance-tagged dialing/backoff, peer exchange,
seed bundles, spoken invites, lighthouses, phone guests and field/release work
remain open. This iteration establishes no complete milestone or WAN capability.
