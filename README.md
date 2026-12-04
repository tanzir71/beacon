# Blackout Beacon

[Website](https://tanzir71.github.io/beacon/) · [English](https://tanzir71.github.io/beacon/en/) · [Banglish](https://tanzir71.github.io/beacon/bn/)

Blackout Beacon is one app for messages, people and sites. It runs on a computer
without an account, phone number or required server. It is designed to deliver
over the internet when available, over Beacon's own network when it is not, and
over both when both work, continuing off-grid when neither is available.

The product finds people through introductions rather than address-space scans,
carries end-to-end encrypted messages, turns folders into websites, and lets
contacts open one another's sites. Phones join a nearby computer in a browser
by QR, with no installation. These describe the target product, not a claim
that every feature below is implemented.

## Current Development Status

**Development preview: [v0.1.0-preview.4](https://github.com/tanzir71/beacon/releases/tag/v0.1.0-preview.4).**
Platform archives, Linux packages, a self-signed Windows installer, checksums,
SPDX SBOMs, Sigstore bundles, provenance and an SDK-signed offline installer shelf
are published. The [landing page](https://tanzir71.github.io/beacon/) provides
downloads and their SHA-256 values, real screenshots and a labelled static demo.

The owner deferred testing and acceptance for this preview. Native platform,
carrier/NAT, physical traffic/battery and human field/language acceptance remain
open; no U1/B0–B9 milestone or stable 1.0 completion is certified. Read the
[release notes](docs/release-notes-v0.1.0-preview.4.md) before installing, and see
[STATE.md](STATE.md) for the known limits and verification history.

The application has four equal services: sites, links, events and interface.
Home is Reachable now; a folder becoming a website is one feature, not the
identity of the program. Earlier project records are archived in
[docs/history/](docs/history/) and do not specify this app.

## Build And Check

Repository constant: `REPO_SLUG=tanzir71/beacon`.

Use Go 1.26 or newer, GNU Make, and golangci-lint. Race tests require a supported
host C compiler, but every shipped binary is built with CGO_ENABLED=0.

```console
git clone https://github.com/tanzir71/beacon.git
cd beacon
make check
make build
```

The gate checks formatting, lint, race tests, version injection, zero-CGO
Windows/amd64, Linux/amd64 and macOS/arm64 builds, optional tray and unfinished
shipped text. The portable fallback is go vet if golangci-lint is unavailable;
development acceptance uses the full linter and standalone security checks.
Do not weaken checks to get a passing build.

Desktop packaging uses the same Beam mark as the favicon and tray. Windows
amd64/arm64 builds include checked-in icon resources, and Inno Setup selects the
same multi-size ICO. Linux DEB/RPM packages install the application-menu entry
and scalable icon. The macOS archive configuration contains a self-contained
`Beacon.app`; its executable also supports CLI commands at
`Beacon.app/Contents/MacOS/beacon`. Packaging and OS acceptance remain in progress.
See [desktop icon generation](CONTRIBUTING.md#desktop-icons-and-bundles).

The development entry point is `go run ./cmd/beacon`. First run asks for a
display name; adding a site folder is optional. Setup supports English and
Banglish, with system, light and dark themes. Start saves the selected defaults;
each browser can choose its own dashboard preferences.
Setup also offers optional identity backup/restore. A private local session can
create/show a recovery code before Start, or restore it into a fresh installation.
The code is unencrypted: keep it private, because its holder can use that identity.
It restores the computer's identity, not messages, contacts or hosted phone keys.
Existing keys are never replaced; see
[ADR-117](docs/adr/117-first-run-identity-recovery.md). The runtime Safety panel,
panic wipe and full B8 acceptance remain unfinished.
Commands use the saved setup language. Put `--lang en` or `--lang bn-Latn` before
the command to override it, for example `beacon --lang bn-Latn people --help`.
Command names, JSON fields and message content keep their original form.
Implemented area commands include
`beacon sites add|remove|list|rescan|logs|restart|open|shared|share|unshare|remote-list|remote-open|keep|copies|open-copy|cancel-copy|forget-copy|discard-copy`, `beacon people list|identity|invite|accept|verify|spoken`,
`beacon messages list|send` and `beacon network status|paths|reach`; use each area's `--help`
for its arguments. Global status, doctor and version commands remain available.

The peer-site publisher now has an authenticated HTTP stream and session-only
per-site grants. `beacon sites share SLUG --confirm peers` permits saved contacts
to fetch that site for this Sites session; `sites shared` lists grants and
`sites unshare SLUG` stops one. These commands never modify a site's folder.
Default LAN sites remain refused over peers. Sites now offers saved-contact
browsing and explicit sharing controls. Opening a contact's site binds its own
loopback port in 7400–7999 and opens a launcher showing the host and fresh live
status. Home lists opened sites only while their evidence is current. The same
flow is available through `sites remote-list --peer HEX` and
`sites remote-open SLUG --peer HEX`. Gateway origins strip credentials and enforce
the fixed sandbox; peer page markup stays unchanged. Native sites compare secured
protocol response times on admitted connections, reuse a fresh choice and use
ordered fallback for body-free reads. Form submissions are never replayed.
Broader WAN/path-loss behavior, WebSocket/large-download
qualification and full B6 acceptance remain open. See
[ADR-110](docs/adr/110-peer-site-browser-gateways.md) and
[ADR-111](docs/adr/111-measured-site-path-selection.md).
Shared static sites offer signed BLAKE3 snapshots through that secured connection.
Use **Keep a copy** in Sites or `sites keep SLUG --peer HEX`; `sites copies` shows
progress. The app persists encrypted manifest parts and verified chunks, and
verifies whole files before marking a copy ready. Cancellation preserves progress;
after restarting the app, use **Continue saving** or run `keep` again to resume.
Temporary transport loss uses the existing policy backoff during the current job.
`sites cancel-copy JOB_ID` stops one job; `sites forget-copy COPY_ID` removes a
retained copy, and `sites discard-copy SLUG --peer HEX` removes a partial manifest.
Ready copies appear on Home after a restart. **Open saved copy** or
`sites open-copy SLUG --peer HEX` opens a separate local origin through a launcher
marked **Saved copy, as of** with its signed date. Ordinary open falls back there
when the host is unavailable. Saved copies are read-only; forms cannot send to
the host. Removing one closes its origin. See
[ADR-115](docs/adr/115-keep-jobs-and-offline-site-gateways.md).
Installer shelves have a local runtime workflow described below. Full B7/GP-6
and actual signed-release shelf acceptance remain unfinished.

People supports signed QR/SMS invites and private saved contacts. In the installed
app, open People from the computer's Beacon launcher, create an invite, and
exchange its QR or text with the other person. A standard QR reader can copy the
complete text. The SMS button creates a code of at most 160 single-septet GSM7
characters; copy the whole code unchanged. Both formats carry the signed
introduction and can be accepted without a lookup service or network connection.
Accepting stores an unverified contact. Compare the full safety
number in person on both computers, then confirm separately on each. Names are
local choices. Verification does not establish a working delivery path.
The same flow is available through the running app's local CLI:

```sh
beacon people invite
beacon people invite --format sms
beacon people accept --invite 'beacon:invite:v1:…' --name 'My friend'
beacon people accept --invite 'BS1:…' --name 'My friend'
beacon people list
beacon people verify --peer HEX --safety-number 'FULL GROUPED NUMBER'
```

`invite` defaults to QR and returns JSON with text, expiry and a base64 PNG.
`--format sms` returns format, text, expiry and a character count, without a PNG.
Both expire after 24 hours; a changed character or expired code is refused.
Creating either format requires a current listener address. `list` includes public
LAN observations and private saved contacts as separate fields. Accepted names
and comparison state persist in the encrypted-payload contact store, including
while network delivery is off. Its public-key indexes remain readable locally.
Saved contacts can open a conversation and queue messages without a current
route. Current signed records can reconnect on this LAN without rediscovery;
failed attempts back off for 30 seconds, 2 minutes, 10 minutes, then 1 hour,
with up to 20 percent variation. That schedule survives restarts and address
updates. Network shows the enforced LAN limits and attempt sources.
Optional runtime downloads and update metadata use
[reviewed signed sources](docs/resource-sources.md). Runtime installation stays
an explicit action; update checks remain opt-in. Network shows separate active
download and background counts and their limits.
Authenticated Beacon peers exchange bounded pages of signed public records.
These warm addresses can reconnect; they do not import names or human trust.
The node renews its own record on listener changes and every six hours, preserving
issue-time ordering across restarts. Network shows publication times and quotas.
Broader reach, capacity and WAN field qualification remain unfinished;
phone/carrier delivery remains a field check.

People also offers three spoken words through a connected, introduced rendezvous
lighthouse. Introduce the same lighthouse on both devices with its signed QR
invitation, and enable its rendezvous role in that app session. In People, load
connected lighthouses and choose the same key on both devices. One person creates
three random words; the other enters those words and optionally a local name.
Speak the words privately and keep the inviting app running. Each phrase lasts
two minutes and permits one attempt, including a wrong word. Stop and create a
fresh invitation after failure. The lighthouse forwards opaque PAKE frames and
the encrypted signed invitation; the wrong words reveal no invitation through
this exchange. The resulting contact still needs human safety-number comparison.
Current delivery settings and introduction rules apply; no default server or
extra dial is added. The equivalent local commands are:

```sh
beacon people spoken list
beacon people spoken offer --lighthouse HEX
beacon people spoken join --lighthouse HEX --words 'THREE WORDS' --name 'My friend'
beacon people spoken cancel
```

Creating an offer and accepting it are private, CSRF-protected actions. The
pending phrase belongs to the current Run, survives the short CLI/HTTP request,
and is cancelled on stop, expiry or one attempt. Nothing restores it after a
restart. Acceptance stores an unverified contact and lets that person connect
until you quit, within the selected network policy. Automatic directory refreshes
leave room for explicit actions inside the existing shared traffic allowance.

`beacon doctor` is read-only and supports both languages. It reports identity-file
presence, four service lifecycles, optional sites and platform diagnostics. Having
no site folder is valid; a configured missing folder still fails. Service state
alone does not prove readiness or network reach.
Site logs return a stored JSON snapshot. Restart acknowledges the request;
open uses a recorded ready local address, including a confirmed separate port
when required. Broader handover integration remains unfinished.

Bundle commands use the running state-backed node and its private loopback API:

```text
beacon bundle export transfer.age --messages --address-book --passphrase-stdin
beacon bundle import transfer.age --passphrase-stdin
beacon bundle status
beacon bundle cancel JOB_ID
```

Supply protected passphrase data as standard input for export/import. The input
is at most 1024 UTF-8 bytes and is used exactly, including spaces and newlines;
both sides must provide the same bytes. Passphrases are never command-line or
environment options. Add `--state PATH` to address another running local node,
and use `--lang en|bn-Latn` before `bundle` to select command/error language.
Export selects queued messages and/or address-book claims explicitly. It uses
exclusive file publication, refuses existing files and keeps output outside site
sources and managed private state. The root protects an active output against
source-configuration changes until the worker joins.

Export/import wait for a root-owned job and return one JSON status. Interrupting
the command leaves the job owned by Beacon; `status` without an ID recovers the
current job. `cancel` requests cancellation, while status records when work has
actually joined. Each HTTP call retains its five-second bound. Import cache hits
still invoke the real owners; partial failure counts describe committed work.
From this computer's control link, Network > Offline files can also create an
encrypted export, recover its progress after refresh, cancel it and download the
finished file. It can also receive an encrypted file selected in the browser.
Choose the contents and enter a single-line passphrase; accepted spaces are kept.
Uploads use bounded pieces inside the existing private import job. If interrupted,
cancel that operation and choose the file again; refresh retains its progress.
Downloading leaves messages queued until a returned receipt is
imported. The browser's download notice does not claim the file was saved.

Installer shelves use a separate public signed archive containing release files
and their original SHA-256 checksum text:

```console
beacon bundle shelf pack RELEASE_FOLDER installers.beacon-shelf --version 0.1.0 --checksums checksums.txt
beacon bundle status
beacon bundle shelf import installers.beacon-shelf --signer PUBLIC_KEY
beacon bundle shelf list
beacon bundle shelf clear
```

Use the exact version and checksum filename from your verified release. Pack
signs with this computer's identity and refuses to replace an output or write
inside its source/site folders. Import requires your explicit shelf signer choice
and verifies every file before publishing it. Pack/import/clear return a job ID;
use `bundle status` and `bundle cancel` to follow or stop work. A selected shelf
survives restart and Join offers every included platform locally, with the signer,
checksums and signed file list visible. Clear removes those links and downloads.
No installer is executed. These archives contain no message/key/private book and
need no passphrase. The signer identifies the shelf publisher; release provenance,
platform signing and actual installer acceptance remain separate. No release
shelf or real installer has been published by this development checkpoint; see
[ADR-116](docs/adr/116-signed-installer-shelves.md).

The message selection also carries held phones' queued ciphertext and exact
delivery returns. Import delivers to each held identity's own conversation;
returned signed receipts show the USB path. Encrypted version-4 files include
phone-signed host bindings endorsed by the archive signer, with no phone key,
name or session secret. Those bindings and delivery proofs stay out of the
saved-copy cache. Replaying a file does not rearm consumed work. Public bindings
do not restore phone keys. See
[ADR-106](docs/adr/106-phone-owned-encrypted-offline-transfer.md).

These controls cover encrypted message/contact files and their authenticated
returns. Saved-copy serving, installer shelves and broader
network/physical field qualification remain unfinished; no milestone is claimed.
The bilingual website is a development preview, not a claim that
planned messaging or off-grid features have shipped. `make landing` regenerates
the `/docs` Pages site and current root entrypoints from one template and local
copy dictionaries. The required publication source is `main /docs`, with no
external font or script CDN. The existing remote source has not been changed
under the owner's publication hold.
The landing page starts in Banglish, respects `?lang` and `beacon.lang`, then
uses one country request with a 1.5-second local fallback; the footer explains
that request. S6 evidence is in [ADR-016](docs/adr/016-landing-country-lookup.md).
For its browser regressions, install the test dependencies in
`scripts/accessibility` and Playwright Chromium, then run `make landing-browser`.
`BEACON_PLAYWRIGHT` and `BEACON_CHROMIUM` can select existing test installations.
The same browser target checks release metadata, download links/checksums and
phone sharing; `BEACON_AXE` can select an existing axe-core script. Downloads
remain disabled while `docs/releases.json` is empty. The release workflow must
fill it from real artifacts using [ADR-024](docs/adr/024-release-metadata.md).
The local `go run ./scripts/releases` tool accepts a published release record
and downloaded artifacts, verifies their sizes/digests, and writes a metadata
candidate without making a network or publishing request. Release workflow
wiring is prepared locally; real signing and publication proofs remain open.
Browser download checks also require Go on PATH.

`make demo` prepares [the static browser demo](docs/demo/index.html) from the
checked-in dashboard assets and sample JSON. Serve the repository through any
static HTTP server and open `/docs/demo/`, or serve `docs` and open `/demo/`.
The demo labels its data, keeps typed messages only until reload, refuses host
changes and makes no outside or real API request. It does not prove a running
connection or a released feature. `make demo-browser` checks all six areas in
both languages and themes, including 320 px and axe AA. The same browser test
dependency overrides apply. No Beacon process is needed for this preview.

[docs/status.json](docs/status.json) records the fixed handover feature IDs and
which have shipped. Its shipped list is currently empty. The generator and gate
require a visible Coming label for unshipped advertised features; the browser
checks their actual visibility. Update the ledger with milestone release evidence.


### Message delivery settings

Network shows the active message policy and actual LAN transport state.
`beacon network paths` prints the same facts as JSON. Set the preference with
`beacon network paths --mode automatic`, `--mode internet`, or `--mode beacon`.
Use `--state PATH` for a specific running installation. Changes require the
local operator credential and save the preference; config reload applies it.
The response's `policy.mode` is active, while optional `saved_mode` is the valid
saved preference. Neither a saved setting nor an allowed path proves delivery.

`beacon network reach` reports fresh confirmed answers and observation coverage;
the Network view shows the same reach evidence. Current live observations cover
LAN contacts only. With the default empty internet list, internet-only delivery
keeps messages queued locally. Direct internet delivery can use explicitly
reviewed signed sources. Introduced direct or forwarded mailboxes support signed
retention, automatic retrieval and receipt return. A forwarded address requires
an independently introduced forwarding lighthouse. Cautious mode uses
Beacon/mailbox-only policy, suppresses automatic LAN discovery and keeps private
contact connections off; it rejects a conflicting mode. Approved defaults, wider
reach measurements and remote site/file paths remain unfinished. See
[ADR-100](docs/adr/100-forwarded-mailboxes-and-startup-ownership.md).
Delivery policy can apply while Sites is
stopped. No site files are changed. See
[ADR-045](docs/adr/045-live-message-delivery-path-controls.md).

Reach labels describe this node's fresh contact/service answers, not general
internet access. A stopped observation source is Not measured; a local address,
selected mode or bare connection is not a reach proof. The classifier handles
all handover states, but domestic/abroad/ISP observations require future trusted
contact/lighthouse/internet owners. See
[ADR-046](docs/adr/046-evidence-based-reach.md).

### Practice drill

`beacon network drill start --duration 1m` pauses Beacon's internet message path
temporarily. `beacon network drill status` reads its progress/report, and
`beacon network drill stop` requests an early end. The default is one minute;
the shared bounds are five seconds to ten minutes. Network > Practice a
connection loss provides the same controls through the private control link.

The pause ends automatically if the command or browser is closed. It preserves
saved settings, including edits made during the drill, and enables no other
path. Existing retry and traffic limits still apply after expiry. This pauses
Beacon's internet message family; it does not change the computer's networking.
Reports show before/after reach coverage and fresh peer responses observed while
paused and still confirmed in the final check. Current live coverage is LAN
contacts; absent wider-network measurements are not presented as success.

### Lighthouse lists

Network can review a signed lighthouse-list file, show every signer and claimed
service, and import it after you explicitly trust those signers. Editing the
text clears that approval. Approved lists can be enabled, disabled and exported;
expiry and signature validity remain separate. These introductions do not
verify a person or prove that a listed service is running. Current connections
still use the implemented LAN policy; this does not enable wider delivery.

The local operator CLI uses the same store, including while transport is stopped:

```text
beacon network seeds review list.json
beacon network seeds import list.json --confirm DIGEST
beacon network seeds list
beacon network seeds disable KEY
beacon network seeds enable KEY
beacon network seeds export KEY
beacon network seeds sign manifest.json
beacon network seeds cosign list.json
```

Read every signer in the review before using its exact digest with `--confirm`.
Signing uses this installation's existing identity and does not approve the
result. An unsigned manifest supplies version, list ID/name, issue/expiry times
and entries with the actual bound computer key/ID, addresses, network group and
claimed services; see [ADR-052](docs/adr/052-signed-seed-approvals-and-lan-routing.md)
for the format and bounds. Commands return JSON and accept `--state PATH`.
No curator or endpoint is trusted by default. First real lighthouse deployment
and curator choices remain human work; see
[ADR-053](docs/adr/053-private-seed-operator-workflows.md).

## Safety And Honest Limits

Message details show the first confirmed delivery path and private per-path
attempt history. They retain cumulative outcomes and the latest sixteen attempts
per logical path. Acceptance for forwarding keeps a message Queued; Delivered
requires acknowledgement after the recipient stores it. The current app wires
the Beacon path. The multipath dispatcher does not itself install Internet
delivery, prove mailbox storage or enable wider network access. See
[ADR-054](docs/adr/054-multipath-message-evidence.md).

Recipient-signed receipts can now confirm forwarded arrivals through the internal
Events boundary. Private message details preserve that confirmation separately
from earlier forwarding attempts. A bounded encrypted outbox now preserves
receipts across restart and returns them through the existing admitted Beacon
paths. Forwarding acceptance cannot erase pending receipt work. The production
Internet client remains unfinished; see
[ADR-055](docs/adr/055-authenticated-recipient-receipts.md) and
[ADR-056](docs/adr/056-durable-recipient-receipt-returns.md).

Connection lists can now include signed WSS message addresses as well as
computer introductions. Review shows every address and signer before exact
approval. Saved addresses remain inert introductions; the Internet client and
its policy/budget/completion checks are still required. See
[ADR-057](docs/adr/057-signed-internet-endpoint-introductions.md).

The local WAN admission ledger now preserves retry delays and rolling
destination limits across restart and list changes. LAN resource scopes also
share the ordinary connection cap reserved for future Internet connections.
The resolver/WSS client is still required; these guards alone open no WAN path.
See [ADR-058](docs/adr/058-durable-wan-admission-and-shared-connections.md).

The intended message encryption has no forward secrecy in this milestone
ladder. Internet relays see recipient keys, source addresses and ciphertext;
network providers can see that Beacon runs and the addresses it contacts.
Phones keep their keys and messages on the host computer, whose operator can
read them. These screens and protocol guarantees must be verified before the
corresponding features ship.

Dashboard changes require the local operator credential supplied by Beacon's
launcher or CLI, in addition to the origin/CSRF checks. A phone session or the
network PIN does not grant permission to change hosting or dashboard settings.
People now creates a single-use phone join QR, also available with
`beacon people phone-invite`. Connect both devices to the same local network,
scan the QR within ten minutes and enter a name. The Join screen explains that
keys/messages stay on the computer and its operator can read them. A phone gets
its own identity and session, with reload and logout support; the QR does not
unlock PIN-protected routes or dashboard controls. The phone's Reachable now
opens a conversation with the host; messages use the phone's signing identity,
and the desktop can reply from its private Joined phones list. Conversations
between identities held on this computer commit locally and say "On this
computer" after recipient confirmation. Keys, conversations, queued messages
and receipt work survive a restart. Phones can also message an already connected
Beacon host, receive its reply and exchange messages with a phone on another host
using phone-signed host bindings. The phone screen lists fresh public connections
without exposing the operator's private contact names. Local and connected-host
flows have focused browser/native smoke evidence. Encrypted offline files now
carry phone-owned work and return proofs. Introduced hosted-capable mailboxes
also recover phone messages using current phone-signed authorizations, under the
same shared source/traffic limits and cautious-mode permissions. Named In mailbox
requires a signed storage commitment; Delivered requires the recipient's signed
receipt. Approved WSS sources also carry phone messages and recover missed
packets after restart, through the same existing connections and shared limits.
A relay's public OK leaves a message Queued until its recipient confirms it.
These flows have focused smoke evidence; complete B3/network qualification
remains unfinished. See [ADR-106](docs/adr/106-phone-owned-encrypted-offline-transfer.md),
[ADR-107](docs/adr/107-phone-mailbox-recovery.md) and
[ADR-108](docs/adr/108-phone-internet-recovery.md).

Hosting runs local app code with the computer user's privileges, not inside a
security sandbox. Site folders are never written. Exposure beyond the LAN,
router mappings, lighthouse roles and OS trust installation require explicit,
specific consent in the current session. See [SECURITY.md](SECURITY.md).

## Footprint Measurements

For S4 footprint measurements, `make footprint-build` rebuilds the pre-integration
foreground CLI and current app with the same Go module versions and zero-CGO build
flags. Outputs and their hashes are in `bin/footprint/`. This is a source/dependency
comparison, not a historical release or a libp2p-only size delta.
The comparison build requires repository history containing commit `4c52a11`.
`make footprint-test` checks measurement admission and owned-process cleanup.

On Windows, measure the actual foreground executable with:

```powershell
$footprintBinary = (Resolve-Path bin/footprint/current-windows-amd64-cli.exe).Path
node scripts/footprint/measure.cjs --binary $footprintBinary --profile lan --seconds 300 --output bin/footprint/windows-lan.json
```

On Linux, pass the absolute path of `bin/footprint/current-linux-amd64` instead.
The tool creates fifty temporary sample sites, verifies real service/identity/store
readiness, exercises their HTTP paths and samples only the server process's RSS.
It checks that the sample sites were not changed. `loopback` measures the current
app with LAN discovery disabled; `skeleton` is only for the historical Sites-only
foreground CLI, whose runtime skeleton was not wired into that command yet.
Short runs report measurements without claiming five-minute acceptance. Full runs
retain the 60 MiB final-RSS floor. Windows working-set observation terminates its
owned foreground process afterward; it does not prove graceful Windows shutdown.
The original Sites-only five-minute memory check remains separate and unchanged.

## Release Verification

There are no downloadable Beacon binaries yet. The release design includes
SHA-256 checksums, SPDX SBOMs, provenance, Authenticode and Sigstore bundles.
For a future published asset and its matching bundle, verify with:

```sh
cosign verify-blob \
  --bundle "$ARTIFACT.sigstore.json" \
  --certificate-identity-regexp '^https://github.com/tanzir71/beacon/.github/workflows/release.yml@refs/tags/.*$' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  "$ARTIFACT"
```

This is an integrity check, not a guarantee of safety or SmartScreen reputation.
The current Windows installer build requires elevation: Windows asks once to
install into Program Files and register a private-network firewall rule. A new
self-signed build can show SmartScreen warnings; check its checksum and signing
identity rather than assuming a warning-free installer or turning protection off.
Development currently runs validation locally; automated workflows are not run
under the owner's current instruction.

## Contributing And License

Read [CONTRIBUTING.md](CONTRIBUTING.md), the current build ledger and the
authoritative Blackout Beacon handover before changing the code. This app is
MIT-licensed; existing notices and Git attribution are retained in [LICENSE](LICENSE).
