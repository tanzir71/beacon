# ADR-161: Measure Public Gift-Wrap Acceptance Separately From Retention

Date: 2026-12-04. Status: research probe implemented; bounded public observations
recorded. S7 offline recovery, a qualified three-to-five-relay proposal, approval
and shipped defaults remain open. Scope: B2/S7; no installed endpoint changes.

Follow-up ADR-162 adds a fresh encrypted-store recovery mode, actual Bitcoiner/
Ditto retained-set recovery, later NOS/Primal observations and a concrete draft
three-relay proposal. The original observations below remain unchanged.

## Result and limits

Three public relays accepted one SDK NIP-17/NIP-59 gift wrap each, addressed only
to a disposable recipient owned by this probe. Independent, later connections
retrieved and authenticated/decrypted the exact NOS and Primal events. The latest
recorded ages are 107 seconds after their positive publication acknowledgements.
Damus acknowledged its event, but its later completed exact query returned no
event. An earlier Damus connection was unavailable under the actual transport
guard; that failure is recorded separately from the completed negative query.

| Research candidate | Matching positive OK | Independent exact readback | Current decision |
| --- | --- | --- | --- |
| NOS | Yes | Verified at 29 and 107 seconds | Continue longer retention observation |
| Primal public | Yes | Verified at 28 and 107 seconds | Continue longer retention observation |
| Damus | Yes | Later query finished without the event | Not retention-qualified; investigate policy or replace |

These are observed points of retrievability, not an uninterrupted retention
guarantee, availability promise or proof of any particular future duration.
Event `created_at` is randomized by the SDK and is **not** used as the start of
retention measurement. Ages use the actual positive OK and revisit start times.
No plaintext message or secret key is included in the committed reports.

The operator [NOS page](https://nos.lol/), [Primal public page](https://relay.primal.net/)
and [Damus page](https://relay.damus.io/) identify these services. They do not
establish a retention duration. The earlier bounded NIP-11 records likewise did
not advertise one. NOS links to operator terms on a separate site that was not
accessible in this research session; no terms-based guarantee is inferred.
The paid [nostr.wine inbox design](https://docs.nostr.wine/inbox/readme) requires
an active inbox recipient, so it does not establish unrestricted fresh-key
acceptance suitable for these defaults. No paid service was purchased.

## Resumable research owner

The separate development command `scripts/relayretention` accepts explicit input;
the existing `relayreview` command remains strictly read-only. Publish requires
a new research directory and creates two disposable SDK identities with the
existing protected identity-file owner. It creates a small random message for
each of at most five candidates, retains the keys locally, and stores only event
IDs, rumor IDs, body hashes, public keys and observations in its JSON manifest.
The CLI refuses an existing publish directory, including after a crash. It
persists the attempted boundary before I/O and cannot replay a publication by
rerunning the command on that state. NIP-42 may resend the identical event once
after successful authentication; it never creates an additional message.

Each simulated installation has its own encrypted source book and durable retry
ledger. Its disposable signer creates a reviewed, SDK-verified research list;
that signer is never represented as an installed default-list issuer. Before any
network attempt the fresh book's canonical signed routes bind the samples.
Recheck loads existing identities and existing approved routes. Editing the
observations cannot approve another endpoint. Expired or revoked approvals fail
closed; recheck cannot refresh them or send an EVENT.

All public I/O uses the existing guarded WSS client, native DNS/offline TLS,
source epochs and actual shared traffic/connection budget. A command runs one
connection at a time, with a 15-second candidate bound. One request/response has
bounded traffic admission; actual raw bytes retain the ordinary 59,000-byte cap.
Frames are text-only, at most 16 KiB each and 32 KiB total across at most 64
frames. At most one NIP-42 challenge is answered with the current recipient or
sender's SDK signer. Revisit history is bounded to 32 observations per sample;
reported failures are bounded. Shutdown cancels and joins the guarded socket
before reading the final byte/connection counters.

Readback uses a fresh connection and an exact event-ID, kind-1059, recipient-p
filter with limit one. A relay EVENT must have the expected ID, canonical hash,
outer signature and recipient tag. SDK unwrapping authenticates the seal and
decrypts the rumor; sender, rumor ID, kind and expected plaintext hash must all
match. Positive OK, EOSE without an event, protocol refusal, transport failure
and verified readback remain distinct outcomes. No cached local packet can
satisfy a readback. This is an SDK/guarded-transport research probe, not an Events
store, automatic receipt, dashboard or end-to-end product recovery proof.

Example usage, with a fresh local research directory outside installed state:

```powershell
go run ./scripts/relayretention -mode publish -candidates CANDIDATES.json -state NEW_RESEARCH_DIRECTORY
go run ./scripts/relayretention -mode recheck -state EXISTING_RESEARCH_DIRECTORY
```

Candidate input has the same version-one shape as the read-only probe: one to
five explicit distinct WSS URLs in `candidates`, bounded to 32 KiB. Reports go to
stdout; `observations.json` and protected identities stay under the selected
research directory. Commit only the public report, never keys or source books.
Revisit later without regenerating keys, approvals, events or retry ledgers.

## Focused evidence and remaining decision

The selected protocol smoke uses real SDK signing/encryption, independent
writer/reader fixtures and recipient NIP-42 verification. It checks remote exact
readback, completed empty queries, damaged signatures, a different decrypted body
and the wrong recipient. The selected input/state smoke checks bounded explicit
inputs, no fresh grants in recheck and refusal to publish into existing state.
The two selected smokes passed in 0.070s. No full gate or matrix was run.

Actual public results are in
[`s7-publish-2026-12-04.json`](../measurements/s7-publish-2026-12-04.json) and
[`s7-retention-2026-12-04.json`](../measurements/s7-retention-2026-12-04.json).
The publication run used 27,282 guarded socket bytes, the first readback run
25,248 and the later run 25,563. Each finished with zero connections, pending
bytes and waiting exchanges. These counters are not physical whole-wire data.

Longer observation, operator terms and a suitable third candidate remain needed.
All three previously disabled optional complete retained-set reconciliation
(ADR-153); the app currently preserves live delivery and retries known deferred
IDs, but does not recover unknown older events from these relays. Exact research
readback does not close that product gap or justify a complete-history claim.
Resolve bounded opportunistic offline retrieval or qualify compatible relays,
then prepare a three-to-five-relay default proposal. Obtain handover §13 human
approval before shipping the SDK-signed editable default list. Empty defaults
remain an unfinished requirement. Local main commits only; publication holds
remain active.

## Targeted longer-age follow-up, iteration 170

The research CLI now accepts `-endpoint EXISTING_ENDPOINT` for recheck/recover.
It matches the exact endpoint in the original identity-bound state, refuses an
unaccepted sample or unknown address before opening source stores, cannot be
used with publication, and skips all other samples without reindexing them.
Existing approved sources, retry history and observations remain in their
original state. This is a development-only selection control, not an app source
override. A focused invalid-selector/publication-boundary smoke passed (0.081s).

One revisit of each proposed relay returned its original authenticated event at
8,060 seconds for Bitcoiner, 8,081 for Ditto and 8,730 for NOS. Each appended one
observation and preserved all unselected histories, including previously failed
candidates; no failed candidate was retried by this targeted check. Connections,
pending bytes and active transfers all joined to zero. Raw metered socket bytes
were 9,765, 9,041 and 9,524 respectively, within the unchanged shared ordinary
59,000-byte window. These remain socket counters, not physical-wire measurements.

The [public evidence](../measurements/s7-targeted-retention-2026-12-04.json) keeps
the original event IDs, acceptance times, complete sample histories and actual
latest readback times. ADR-162 separately establishes real unknown-ID encrypted
store recovery on Bitcoiner/Ditto; NOS still does not supply that capability.
No future retention, approved default, day-scale measurement or broad acceptance
is inferred. ADR-165 implements default loading/editing; the compiled document
remains empty until the human approves the concrete proposal under §13.
