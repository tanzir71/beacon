# Security Policy

Report vulnerabilities privately to tanzir71@gmail.com or the repository's
private security advisory form. Include version, OS, reproduction steps and
impact. Do not publish an unpatched vulnerability in a public issue.

## Scope And Current Status

Blackout Beacon is one app for people, messages and sites, under pre-1.0
development. Current development builds implement encrypted messaging and local
storage, mailbox receipt evidence, hosted phone identities/files, guarded network
paths, identity recovery and quiesced panic wipe. Focused native/browser smoke
evidence and its limits are recorded in the ADRs and `STATE.md`; broader platform,
physical-network and release acceptance remains unfinished. Forward-secret
sessions are not implemented. The app is not a public hosting
platform, account service, anonymity network or state-adversary concealment tool.

## Message And Device Safety Requirements

Private messages use library-provided NIP-17, NIP-44 and NIP-59 constructions,
with no forward secrecy in this ladder. Relays and mailboxes keep ciphertext
only; local event storage is encrypted at rest. A six-digit PIN controls optional
non-loopback access. A phone's identity key and messages are held on its nearby
computer; the operator of that computer can read them and its stored files.
Join discloses this. Phone browser sessions use ordinary HTTP on the LAN;
local-network observers may read that browser traffic. The hosting computer is
the Nostr encryption endpoint, rather than an independent phone key holder.
Attachment references remain separate from verified file
availability. Offline file bytes and their keys are encrypted for the intended
recipient, independently of an archive passphrase. File cleanup preserves chat
references and can prevent later fetching of a previously sent file.

Key files require owner-only access. Backup and restore must reproduce the
identity. A panic wipe requires typed confirmation and removes keys/database,
while disclosing that secure erasure of SSD pages, backups and other people's
copies cannot be guaranteed. Cautious mode uses Beacon-network mailboxes only,
never direct contact dials or internet relays.

## Network And Metadata Requirements

An internet relay can see the recipient key, sender address and encrypted text.
A provider can see that Beacon runs and the addresses it contacts, not private
message content or which sites are opened through encrypted links. Beacon does
not disguise traffic. Ordinary TLS 1.3 and QUIC are used.

Every beyond-LAN connection needs signed introduction or explicit user action.
There is no address scanning outside the user's subnet, no public DHT and no
relay crawling. Signed editable lists are the only internet endpoint source;
internet paths remain optional and use the same policy budget. At most four
internet relay connections may be held open. Delivery labels require evidence;
mailbox acceptance is not device receipt. Deduplicate multipath events by ID.

Update metadata and explicit runtime installs use reviewed, purpose-bound signed
sources through the same guarded DNS/TLS, connection and destination owners.
Runtime bytes must match the pinned SHA-256. Explicit runtime transfers have
finite active allowances accounted separately from ordinary background traffic;
they do not enlarge the background allowance. Policy/source revocation prevents
stale or incomplete installation registration. Network exposes both counts.

Explicit live-site requests on admitted native connections have finite active
allowances too. The publisher requires the current site grant; the receiver
requires its local gateway action. Each response/tunnel retains its payload and
lifetime limits. Raw encrypted traffic on that exact multiplexed connection
shares the finite allowance while the operation lives, including queued output
until the reader closes. Closing permission prevents new reservations; pending
I/O remains counted until completion. This does not authorize another source,
increase the idle cap, or grant a new route.

Attachment and saved-site object reads use separate, size-bound active owners
after their current recipient/site/copy permission checks. The receiver caps each
response independently; file mode cannot authorize mutations or upgrades. Store
and Sites invocation leases survive queued output until transport cleanup, and
their withdrawal cancels the response. Background discovery, listings and status
controls keep ordinary credit.

Guarded circuits retain standard SDK handshakes, vouchers, byte-limited forwarding
and existing consent/admission. They now allow 128 MiB each way for at most two
minutes. Accepted forwarding endpoints have finite source-bound active allowances;
reservation controls stay ordinary. Active endpoint operations separately retain
the destination circuit and physical carrier epochs. Record/role withdrawal closes
old work; no new dial, peer authority or recipient-commit evidence follows from
forwarding. Whole-wire idle and broad network/platform qualification remain open.

## Hosting And Exposure Boundaries

Site folders are read-only to Beacon. Static-file path checks, same-origin/CSRF
validation, PIN sessions and bounded requests remain tested. Hosted app code
runs with the signed-in user's privileges: adding untrusted code is equivalent
to running it, not putting it in a security sandbox.

Exposure past LAN, lighthouse roles, public listings, router mappings and OS
trust installation require explicit, specific consent in the current session.
Creating a local CA must not install it into the OS trust store. Peer-site
gateways must use distinct browser origins, strip credentials, set sandbox
headers, reject service workers and cap responses before they ship.

Only Beacon-owned install/config/state paths and OS registrations may be
removed. An optional import reads earlier settings and folder references but
does not change the source installation or site content.
Windows installer cleanup uses a fixed diagnostics helper that derives its own
installation directory and verifies actual process image paths on held handles;
it never stops all processes sharing a Beacon image name. Firewall rule deletion
also matches the installed executable path. Broader administrative/native
coexistence acceptance remains separate; see ADR-167.

## Distribution

Development-only S7 retention research uses explicitly selected public candidates
and disposable sender/recipient identities owned by the probe. It must retain the
same signed-source, DNS/offline TLS, retry and socket-budget guards. Recheck may
authenticate but cannot publish an EVENT or approve a new endpoint. Never commit
research keys, source books or plaintext. Relay acceptance and observed exact
readback do not establish device delivery, complete offline recovery or guaranteed
retention; see ADR-161. ADR-162's separate recovery mode requires the real product
retained-set exchange plus the exact committed source/message in a fresh encrypted
store, with no delivery backends. It can wait for bounded shared traffic admission
without increasing product I/O deadlines or byte limits. Current snapshot status
checks the original approval epoch immediately after source disable/replacement.
Research results cannot change installed default lists.

Compiled internet defaults require the exact owner-approved public document,
pinned publisher keys and verified SDK seed proofs. The owner-approved Bitcoiner,
Ditto and NOS document is compiled with a dedicated curator pin and a 30-day
lifetime; see docs/s7-relay-proposal.md for its public proof and dates.
Startup preserves disabled and pre-existing owner relay
choices, and expired/future compiled material grants no routes. Network edits
prepare an installation-signed replacement for explicit review; confirmed
activation binds the original source digest and atomically disables the previous
list. Old source epochs are revoked immediately and shared endpoint backoff is
retained. The existing list count, proof, lifetime and transport limits still
apply; see ADR-165.

Release checksums, SBOMs, provenance, Sigstore bundles and Authenticode provide
integrity evidence, not trust in arbitrary hosted code or SmartScreen reputation.
The published development preview defers native/field acceptance; no stable 1.0
completion is certified. Fixes are maintained on main during pre-1.0 development.
Do not claim a signed or externally verified release without the
corresponding artifact and successful verification command.

Installer SPDX generation must inventory the actual selected payload, rather than
only its executable wrapper. The development producer checks both Beacon binaries'
embedded dependency names, binds all five selected inputs to actual SHA-256 (plus
SPDX-compatible SHA-1) values, removes owned private staging paths, refuses unknown
files and emits no placeholder digests. It reads no signing credentials. ADR-163
records the real unsigned review artifacts and the remaining archive/package SBOM
limitations; those previews are not signed or published release evidence.

ADR-164 extends the same input model to actual archive/package payloads. The
libarchive tool may only list or stream selected members to stdout; validated
profile paths and bounded staging own filesystem writes. Container/payload bytes,
embedded module names and final file digests must agree before exclusive SPDX
publication. Windows archive regeneration occurs after signed bytes are repacked.
The observed preview documents now cover those inputs; no runtime authority,
signing credential access or release-publication permission is introduced.
