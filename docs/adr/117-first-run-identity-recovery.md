# ADR-117: First-run Identity Recovery

Date: 2026-12-03. Status: identity/first-run flow implemented with focused smoke
checks. Runtime Safety controls, panic wipe and full B8 acceptance remain open.

Identity backup uses the existing Nostr SDK's canonical NIP-19 `nsec` format.
The code is the full unencrypted installation secret, with the SDK's checksum.
There is no new cryptographic construction, dependency version or key derivation.
The UI explicitly says to keep it private, that its holder can use this identity,
and that Beacon cannot recover a lost code. This restores the computer's event
key and libp2p peer identity only. Messages, contacts, hosted phone identities and
other database contents are not included.

RecoveryCode serializes the existing libp2p scalar through its SDK and encodes it
with NIP-19. Raw byte copies are cleared when possible; immutable Go/browser
strings cannot be guaranteed erased from memory. Restore bounds input before SDK
decoding, accepts only the canonical private-key form, validates the scalar with
the existing identity rules, and publishes through the same protected temporary
file, sync and exclusive hard-link policy as identity creation. The ordinary
read-only loader rechecks file permissions and identity after publication.

An existing or competing key is never replaced or repaired. Exact equal-scalar
restore is idempotent; comparison uses the original scalar, not just its x-only
event key. This preserves the peer identity as well. Malformed codes fail before
creating state, and errors never echo the code. Secret key paths still come only
from trusted local startup options, never a form field.

First-run backup/restore is optional and script-free. A deliberate backup action
creates/loads only the identity and reveals its code in a read-only field; it
does not write config/state, enable autostart or touch a site. Restore into a
fresh installation imports that key, clears the submitted code from the next
page and leaves normal name/Start completion to the user. Language/theme actions
do not carry a revealed code forward. Ordinary initial GET/preferences still
create no key, and choosing Start without recovery keeps the existing flow.

Secret disclosure requires more than a forgeable loopback Origin. Run now opens
an invocation-specific random capability path `/setup/<random>/`; the document
and every mutation require that path, exact Host and the existing exact Origin/
cross-site checks. Public fixed font/mark/license assets reveal no capability.
An unprefixed request receives no document, token or recovery value. Forms retain
their 16 KiB bound, and secret values appear in POST bodies/responses only, never
URLs, hidden fields, config or state. Responses use no-store and a same-origin
referrer policy, so the private path is not sent to an outside origin.

The initial no-referrer policy was caught by the real browser smoke: it converts
ordinary form POST Origin to `null` and correctly hit our unchanged refusal. The
fix preserves strict Origin checking and uses same-origin referrers instead,
consistent with the [Fetch Standard's Origin-header algorithm](https://fetch.spec.whatwg.org/#append-a-request-origin-header).
No null-Origin exception or weakened assertion was introduced.

The existing Beacon resources/layout remain, with optional recovery details
outside the four primary setup choices and private fields wrapping at 390px.
English/Banglish copy stays scoped to setup/recovery and adds no initial dashboard
assets. Browser screenshots mask recovery codes; test output contains no code.

Focused identity smoke passed same event/peer identities, equal replay, different
existing-key refusal, malformed-code nonmutation and normal protected reload
(0.061s). Actual first-run smoke passed capability refusal, no state/config from
backup, fresh restore, secret clearing and both ordinary setup completions
(0.113s). Existing setup/name/preferences smoke passed (0.111s), and catalog
parity passed (0.055s). Browser smoke passed explicit backup, fresh restore, both
setups, exact identity comparison, cleared secret input, 390px layout and no
outside requests; its redacted render was inspected. No full gate, broad matrix,
push, Actions, tag, release or publication ran. Panic wipe, runtime Safety/provider
visibility, Squares and wider platform/field/release acceptance remain unfinished.
