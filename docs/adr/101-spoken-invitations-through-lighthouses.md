# ADR-101: Three Spoken Words Through an Introduced Lighthouse

Date: 2026-12-03. Status: implemented; focused native, command-root and browser smoke evidence.

The B5 spoken invitation is a live two-device PAKE exchange through an explicitly
enabled rendezvous lighthouse. Both devices select the same already connected,
currently subject-signed rendezvous identity. There is no built-in server, DNS
lookup, new dial, separate supervisor service or automatic role permission.
Mailbox/relay permission alone does not authorize this operation. This first
implementation selects direct secured connections; circuit-only rendezvous
selection and external network qualification remain open.

## PAKE choice and framing

Use `github.com/bytemare/opaque v0.18.0`, release commit
`b85ab30b461163e64aa0f50dbfb6f744454c783e`, implementing RFC 9807. The upstream
[README](https://github.com/bytemare/opaque/tree/v0.18.0) identifies its maintainer
as an RFC author and explicitly says the implementation is not independently
audited. The alternative experimental `filippo.io/cpace` weekend implementation
does not meet the maintained-library requirement. Beacon does not implement or
modify a PAKE primitive.

Use the library's default Ristretto255/SHA-512 suite. The library's Argon2id
options are fixed at three passes, 16 MiB and one lane. This is a short-lived,
random invitation rather than a persistent human password. One process-wide
gate bounds password-stretching work to one such allocation, including concurrent
sender registration and receiver confirmation. Network input cannot select the
suite, KSF or parameters. This does not claim a measured whole-app memory bound.

Registration happens entirely on the inviting device with a new OPRF seed,
ephemeral server key and unique random credential ID. No verifier or server key
is stored on the lighthouse. The OPAQUE context binds the protocol version,
selected lighthouse key and public slot; distinct inviter/joiner identities are
also bound by the maintained library. KE3 must verify before the signed record
is sealed. Standard-library HKDF-SHA-256 derives the application AES-256-GCM key
from the established session secret. `NewGCMWithRandomNonce` supplies the nonce;
the context is also the associated data. Receivers authenticate and verify the
existing signed record, including expiry, before passing it to normal acceptance.
Session material is cleared where exposed by the library; Go does not guarantee
that every transient copy is zeroized.

The 2048-word BIP-39 English vocabulary is a spelling aid only. Three words are
chosen independently and uniformly with crypto/rand. The first word is a public
rendezvous slot; the other two provide 22 secret bits. No hash of those words is
published as a locator. Each offer permits exactly one online attempt, including
a wrong word or malformed transcript, and lasts at most two minutes or the
signed record's earlier expiry. Low-entropy words are never used as a standalone
encryption key. A wrong word or wrong lighthouse context returns no invitation.
Knowing the phrase is not human identity verification.

`/beacon/spoken-invite/1.0.0` forwards exactly KE1, KE2, KE3 and the encrypted
signed invitation. Its initial strict request contains only version, offer/join
and the public word. The lighthouse can see endpoint identities, timing, frame
lengths and that word. This is not metadata anonymity. Existing signed directory
records remain public independently of this new exchange; the PAKE does not make
that directory secret.

## Ownership and limits

The captured rendezvous Run owns at most four rooms, with at most one per secured
offering peer. Each device owns at most one pending outgoing offer. Initial
requests and paired exchanges retain the five-second request deadline; only the
bounded human wait can last two minutes. Each frame is at most 8 KiB, checked
before allocation, and uses the native resource scope and shared byte ledger.
The original 16 in-flight request slots, connection profiles, physical network
budgets and 4-per-peer/16-global requests per minute remain ceilings.

The first browser smoke found background record exchange consuming the entire
control request allowance before a person could create an invitation. Automatic
directory refresh now uses at most three of the shared per-peer requests and
twelve globally. One per peer/four globally remain available for explicit
actions. Other control traffic still shares the original total; no new allowance
or independent token pool exists. A long-lived spoken stream must reserve the
current minute before spending after its original window expires. Resuming does
not replenish spent bytes within an existing window.

Both client operations retain the exact current signed-record lease, even over
LAN sockets. The selected connection's secure peer key must match that record;
wider-network sources must retain the existing typed source authority. Source
withdrawal, Run cancellation and the offer deadline stop pending streams. Server
contexts also retain the captured role epoch. A stopped/closed owner is detected
by a bounded, joined read that becomes the KE2 read if a joiner arrives. This
retires its room immediately. A joiner racing with owner closure is signalled
before room removal. New workers are bounded, joined and panic-contained.

The private API lists eligible connected lighthouse keys and exposes offer,
join and cancel mutations. The existing operator, origin and CSRF boundaries
apply, as do bounded JSON and duplicate/alias/unknown-field rejection. GET/HEAD
cannot create an offer. CLI `people spoken list|offer|join|cancel` uses that API
with the existing five-second root/redirect boundary. A completed offer request
transfers lifetime to the Run; closing the CLI does not abandon the invitation.
Accepting uses the existing contact owner, local petname, session choice and
separate human safety-number comparison. No phrase or pending offer is persisted.

People uses the existing lazy controls/tokens, with English/Banglish copy,
explicit lighthouse loading/selection, create, join, copy and stop actions. Drafts
survive polling; a failed join does not claim acceptance. Generated words expire
locally, and a successful join clears its entered words. The static demo remains
labelled and provides no fake PAKE server.

## Dependency review

The new direct module's Go floor is 1.26 and license MIT. New indirect nodes:

| Module | Version | Go floor | License |
|---|---|---|---|
| bytemare/ecc | v0.9.0 | 1.24.2 | MIT |
| bytemare/hash | v0.6.2 | 1.26 | MIT |
| bytemare/hash2curve | v0.5.4 | 1.24.2 | MIT |
| bytemare/ksf | v0.5.0 | 1.26 | MIT |
| bytemare/secp256k1 | v0.3.0 | 1.22.2 | MIT |
| gtank/ristretto255 | v0.2.0 | 1.23 | BSD-3-Clause |
| filippo.io/edwards25519 | v1.2.0 | 1.24.0 | BSD-3-Clause |
| filippo.io/nistec | v0.0.4 | 1.24.0 | BSD-3-Clause |

The downloaded modules' go.mod/LICENSE files and absence of import C were
inspected, and the focused application was compiled with CGO_ENABLED=0. The
root floor remains 1.26.0. `go mod tidy` also classifies already-pinned and
already-imported fx v1.24.0 and x/crypto v0.59.0 as direct; no existing version
changes. The direct module graph contains 29 entries including main.

The word list is extracted unchanged from go-bip39 v1.1.0's English resource,
without adding that module. Its retained MIT license is in
`internal/invite/wordlist/LICENSE`. English text SHA-256:
`2f5eed53a4727b4bf8880d8f3f199efc90e58503646d9ff8eff3a2ed3b24dbda`.

## Focused evidence and limits

- The PAKE smoke covers the exact signed record, wrong word, different lighthouse,
  expiry and one-use refusal; latest package run 0.355s.
- One actual WAN-class TCP three-host smoke covers wrong-word failure, correct
  transfer, no direct inviter/joiner connection, no saved/human trust side effect,
  joined cancellation and immediate room retirement. Window/fairness smokes keep
  the original ceilings. Latest combined Links package run 0.413s.
- The real three-application CLI/private-API smoke accepts an unverified named
  contact and rejects guest access to all four new paths; latest package 0.777s.
  Strict mutation checks passed in 0.048s; catalog parity passed in 0.032s.
- One actual three-application English/dark browser smoke at 320px completed
  PAKE acceptance in People, showed the unverified contact, cleared entered words
  and had no page errors or horizontal overflow. The screenshot was inspected:
  local temporary artifact `beacon-spoken103-320.png`. Initial browser refusal
  exposed the background quota issue above; the subsequent run followed that
  concrete scheduling change, not a widened quota or unchanged retry.
- Brand lint reports existing contact-status glyph and rounded-control token
  rules from the pre-existing Beacon component. This change retains that product
  design; it does not claim a clean brand lint or retheme unrelated controls.

These are smoke checks, per the owner's current instruction. No full gate,
race/fuzz/browser matrix, external lighthouse/NAT/capacity/phone/field lab or
release qualification was run. Broader B5, other handover milestones and the
original native/default-scheduling qualification remain open. No PR, remote
push, Actions run, tag, release or publication is part of this checkpoint.
