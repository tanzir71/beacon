# ADR-048: Contact Invites and Human Verification

Date: 2026-11-26. Status: QR/contact vertical flow implemented; full B4 and
native whole-suite acceptance remain open.

## Behavior and Ownership

People creates signed QR introductions, accepts decoded invite text, saves a
local petname and compares a two-identity safety number. Acceptance starts
unverified. Each computer must explicitly confirm the complete matching number;
confirmation on one does not verify the other. Signed key ownership, human
comparison, address expiry and current LAN reach remain separate. A saved contact
can open a conversation and queue a message with transport off. Imports never dial.

`links.ContactsService` owns `contacts.db` under the installation state directory.
The existing supervised Links entry owns this local worker alongside transport
and the monitor; there are still four peer services. Policy-disabled transport
leaves the local store available. Restart/shutdown cancels and joins contact
requests before closing the book; failures return through Links supervision.
Constructors perform no new I/O. Sixteen local request slots and one SQLite
connection do not alter transport admission, backend cleanup or WAN caps.

## Contacts and Encrypted Metadata

Warm records and accepted contacts are distinct. `Book.Import` cannot create a
contact. `Book.Accept` verifies the record and local name, then transactionally
updates the record and contact metadata. Rejection leaves no partial contact.
Names are valid UTF-8, at most 80 Unicode code points/320 bytes, without control
characters or surrounding whitespace. Empty names use a localized UI label.

Metadata contains the public-key binding, petname and explicit comparison time.
Use existing SDK NIP-44 self-encryption with `beacon/address-book/contact/v1:`.
Canonical metadata, its row/key binding and associated signed record must verify,
including on reopen. Corrupt or orphan metadata fails closed. Public-key indexes,
counts and file metadata remain visible locally; SQLite pages are not encrypted.
The existing 500-record/page/address/expiry bounds remain unchanged.

Address refresh and reacceptance preserve a comparison for the same key. A new
key starts unverified. Expiry withholds addresses from record consumers while
retaining the saved person/comparison. Human trust is a local decision and is
never imported from another node or inferred from a signature.

## QR Format

`beacon:invite:v1:` precedes unpadded strict base64url of one zlib stream holding
the complete SDK-signed ADR-047 event. Compression reduces repeated fields; it
does not replace the signature with a lookup, checksum, fetch or token service.
Text is bounded at 2200 characters; decompression stops at the existing 16 KiB
record limit plus one sentinel byte. Invalid encoding/zlib/checksum, trailing
compressed data, oversized expansion, invalid signatures/identity bindings and
expiry are rejected before acceptance. URI text is parsed and never navigated.

The producer captures its bounded current listeners, empty roles/bucket and a
24-hour record lifetime. No listeners means explicitly unavailable. Reuse the
selected go-qrcode encoder with medium correction and a 640 px PNG; CSS limits
display width on small screens. The private API returns text, expiry and base64
PNG, displayed as a data image. Standard external readers can copy text into the
receiver. A camera reader/phone guest session is not provided. Replays are safe
imports, distinct from B3's future single-use join token.

## Safety Number

Use standard-library SHA-256 for a public-key fingerprint. Validate distinct
lowercase x-only keys with the selected secp256k1 library, sort the raw 32-byte
keys, and hash `beacon/safety-number/v1\0 || smaller-key || larger-key`. Display
the entire digest as a zero-padded 78-digit decimal integer in thirteen six-digit
groups. No bits are truncated. Both sides get the same value; names, addresses,
transport and arrival order cannot change it. A key change changes the number.

Confirmation requires an accepted contact, `confirmed:true` and the full matching
number. ASCII grouping spaces are optional for numeric keyboards; other changes
fail. Its time is persisted once and confirmation is idempotent. This is an
in-person comparison fingerprint, not an authentication/PAKE/key-agreement
protocol. Libraries own every signature, curve, cipher and derivation. An
independent Python cryptography/hashlib vector pins the format for scalars 1/2.
No Go dependency, version, floor or cryptographic implementation is added.

## API, CLI and UI

Every `/_beacon/api/contacts` route uses the existing verified-loopback operator
capability, including reads/invite creation. Public People keeps identity/live
discovery without private names/trust. Accept/verify also require strict bounded
JSON, exact origin and current CSRF. Invalid input/comparison is 400, capacity
409, and unavailable/unverified storage 503. Reads are no-store; HEAD is empty.

`people invite`, `people accept --invite TEXT [--name NAME]` and
`people verify --peer HEX --safety-number TEXT` use the real local API. `people
list` retains discovery/identity and adds private contacts. Missing/null contact
arrays mean unavailable. Names, keys and flags remain data across languages.

The People module, stylesheet and catalog load lazily. Polling stops outside People/when hidden.
Keyed rows retain drafts, open details and focus across polling/language changes.
Names/diagnostics use text nodes. Private-loader failure has its own status and
cannot overwrite discovery status. Unpaired browsers get disabled private
controls. Added 43 scoped keys, totaling 1365 per locale; the initial catalog and
local fonts/themes remain unchanged. Static demo generation copies these assets;
its explicit local-catalog allowlist still refuses private contact actions.

The saved-contact message test exposed cached CSRF after config/UI publication.
The common mutation helper now obtains current status before each mutation and
sends once, without retrying rejected writes. Network/contact helpers retain
their existing fresh-token behavior. The full gate also reproduced server-side
rotation between status-read and POST during configuration publication. SiteView
now owns an opaque random token for one UI invocation, reusing it across snapshots
and replacing it on restart. A deterministic regression failed with 403 after a
publication and now verifies acceptance plus wrong-token/origin and different-
invocation rejection. This changes token ownership without relaxing origin,
operator or nonce checks. Transport policy and ACK meanings are intact.

## Verification and Remaining Work

The final full isolated Linux gate passed at source tree
`d81ca4dcc731f9e55366ea8c51c12ce08932a3ea`: lint zero issues; all races (command
18.616s, app 6.222s, server 27.358s, UI 2.341s, dashboard 4.396s; unchanged
packages use normal cache); version injection; three zero-CGO targets; optional
tray; shipped scan. Only STATE/ADR evidence changed after validation.

The actual two-serve/built-CLI proof passed reciprocal original-PNG decoding,
unverified acceptance, wrong comparison, independent confirmation, private guest
refusal, store persistence through policy restart, queued-message UI/CLI with no
path, fresh client CSRF, drafts/focus, both languages/themes, 320px and axe AA.
Existing Network and complete shell browser regressions passed. Screenshots
were inspected. Missing fixture mappings/Go PATH and public-loader status coupling
were corrected without removing assertions. Final native lint reported zero
issues; component races and targeted nonce/mode/contact races passed. The earlier
native affected-package restart timing failure remains separately open, as
recorded in its blocker. It was not retried unchanged to obtain green.

The new QR parser passed 444294 inputs over a 60-second native fuzz run, terminal
PASS at 61.114s, including valid signed input and bounded decompression. All
validation handles reached terminal results; stopped 0/1/0 fixture containers
were inspected without OOM and removed with their internal network. Shared
cache/log/archive/browser/decoder artifacts remain. No PR, Actions, push, tag,
release, publication, Go dependency, remote or installed-OS change. The first source gate
caught the CSRF race above and a 75-byte overrun of the original complete-initial
100 KB bound in Banglish. Moving People-only CSS into its lazy module restores
that unchanged bound; no font, catalog, assertion or budget is removed/relaxed.

OpenCV 4.12.0 did not consistently read the QR artifacts: one 320 px image decoded
after diagnostic scaling, and a different 640 px image escaped detection. The
product now compresses full records and renders 640 px PNGs. ZXing-C++ decoded
the latter original bytes. The browser proof uses pinned development-only
zxing-cpp 3.2.0/Pillow, without resizing, and compares decoded text with the UI
before import. See the [upstream wrapper](https://github.com/zxing-cpp/zxing-cpp/blob/master/wrappers/python/README.md)
and [pinned release](https://pypi.org/project/zxing-cpp/3.2.0/). These tools are not
shipped dependencies. Physical-phone/camera compatibility remains a field proof.

SMS/spoken invites, six-hour/address-change republication, automatic policy-tagged
record dialing, stale-address backoff, authenticated/quota-limited peer exchange,
seed bundles, USB merge, removal/revocation UI, phone guests and wider transport
remain open. This flow cannot establish full B4/I6, B5 or B9 acceptance.
