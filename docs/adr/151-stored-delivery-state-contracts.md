# ADR-151: Stored Delivery State and Once-Only Multipath Contracts

Date: 2026-12-04. Status: focused delivery-contract implementation and UI repair;
broader I11/I12 platform/field acceptance remains open. Scope: B2, I11/I12.

The handover requires exact invariant entry points. Existing receipts, encrypted
state and multipath checks did not provide the named randomized displayed-state
contract, and the existing combined multipath test had another name. This change
reconciles meaningful assertions rather than adding assertion-free wrappers.

## Stored evidence through the actual renderer

`TestShownStateMatchesStoredState` advances eight messages through forty
deterministically randomized, interleaved transitions: no route, transport
acceptance, signed named mailbox retention or exhausted failures, recipient
commit/receipt and a late callback snapshot. It queries/decrypts the real SQLite
records, compares the retry index and authenticated state with its independent
transition expectations, then compares the Messages presentation. Mailbox
acceptance comes from the real mailbox owner; recipient receipts come from an
actual receiver commit. A store reopen must retain terminal delivery proof.

Sixty snapshots include initial states, exact mailbox expiry and reopened state.
A small Node DOM shim executes each complete source and checked-in shipped chat
module with the real English catalogs. It observes the production row renderer's
actual text and mailbox visibility. Rows and render-cache state persist between
snapshots; the expiry cases deliberately retain the identical API payload while
the clock advances. Attachment, Square and network work are inert in this
label-focused harness. It does not duplicate the production status expression.
Node is a test tool, not an application dependency; no browser/network is started.

The initial focused check failed: expired mailbox presentation correctly became
Queued, but the UI still appended the old Beacon network path. Inspection also
found the render-cache key omitted freshness, allowing an unchanged cached API
response to keep its old label/disclosure. The renderer now includes per-message
live-retention booleans in that key and clears the path when mailbox evidence
expires or is invalid. Its timestamp is captured once per render. Both readable
source and the shipped lazy module are updated using the existing minifier
settings and already installed developer tool; no dependency/config change.

## Both offers, one event, retained path details

The existing concurrent encrypted delivery, recipient deduplication and durable
first-path test is now `TestMultipathDeliversOnce`. Its original assertions remain:
both callbacks begin before either completes, offers are durable first, Internet
confirmation becomes visible while the Beacon offer continues, the second copy
creates no conversation duplicate and reopen preserves the first/all paths.
Additional assertions require one successful outcome/history entry on each lane
and prevent the later copy from replacing the first confirmed path. The existing
per-policy acceptance/filtering test remains a separate substantive contract.

The name inventory now guards twelve existing entry points, including I6,
offline-path I8, I9/I10 and these two delivery contracts. Its comments and the
full audit explicitly retain the missing I7 traffic-budget and I8 host-literal
contracts. Passing the inventory alone never certifies implementation coverage.

## Evidence and remaining work

Only focused smoke checks were run. The initial stored-renderer failure is
recorded above; the corrected stored-state/multipath pair passed (0.575s).
Current-source and shipped-module execution both check all sixty snapshots.
The final selected Events group, including existing policy filtering, passed
(0.821s); name/product-copy checks passed (0.310s), and the embedded UI budget
check passed (0.035s). STATE's current next-work section was reconciled against
the full audit so completed software is not still listed as missing. Its
historical checkpoint evidence remains intact.
This is a bounded fixed-seed check, not fuzzing, browser/platform qualification
or proof of every reach/site freshness rule. The broader I11, different-network
I12/GP-8, traffic/host-literal, S7, native/field and release requirements remain
open. The source inventory observed fixed update and optional-runtime download
URLs; the future host-literal contract must reconcile their authority rather than
ignore those whole packages. No endpoint/default is introduced here.

CONTRIBUTING now states the owner's current smoke-only policy instead of
instructing contributors to repeat a full gate at every iteration. Existing
assertions remain intact. No full gate, unchanged timing retry, platform/browser
matrix, installation, push, PR, Actions, product signing/tag, release, publication
or remote configuration change was performed. Full goal acceptance is unclaimed.
