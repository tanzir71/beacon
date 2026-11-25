# ADR 023: Synchronize Nostr Subscription Shutdown

Status: Accepted for the current integration; whole B2 remains incomplete.

The isolated Linux race gate found a second upstream concurrency defect, beyond
ADR-021's SliceSet problem. `TestS2RealRelayPublishQuerySubscribeAndRestart`
reported a channel send in `Subscription.dispatchEvent` racing the `Events`
channel close in `Relay.PrepareSubscription`. The closer held `sub.mu`, but
dispatch did not acquire it. Retrying a passing smaller test is not a repair.

`go list -m -json fiatjaf.com/nostr@latest` still selected the pinned
`v0.0.0-20261109232600-26892fc52a80` on 2026-11-25. No dependency version or Go
floor changes are needed. The module declares Go 1.25; Beacon retains Go 1.26.

The root module now replaces this SDK with a maintained source subset under
`internal/events/upstream/nostr`: the non-test Go files of the 23 packages used
by Beacon and its root tests, plus the unchanged upstream module metadata,
README and Unlicense. `BEACON-PROVENANCE.json` records the original module sum
and SHA-256 of all 93 copied files. A byte comparison verified that only
`subscription.go` differs. All signatures, encryption, key derivation, NIP-44,
NIP-59, event serialization and khatru code remain byte-identical upstream code.
No code in the shared Go module cache was changed.

The patch acquires the existing subscription mutex during event sends, matching
the channel closer's mutex. A canceled subscription skips sends even if a late
dispatch worker acquires the mutex after closure. Stored-event wait accounting
is completed on that cancellation path. Pending sends observe the subscription
context, so cancellation releases their mutex before the closer proceeds.
This synchronizes channel use; it does not claim a new public join API for all
SDK goroutines or address every upstream lifetime or resource limit.

The existing real SDK publish/query/live-subscription/restart and concurrent
publish/unsubscribe tests remain enabled. Both passed 20 native Windows race
repetitions after the patch (39.872 seconds). The original Linux failure and the
final combined gate results belong in STATE.md. No test was serialized, skipped,
delayed or stripped of assertions to hide this race.

Review/remove this replacement when an upstream fix is available. If new SDK
packages are imported, copy their pinned upstream sources and extend provenance
deliberately. Root tests continue to exercise the maintained SDK; upstream's
internet-dependent test suite is not copied or claimed to have passed. The
ADR-021 fiatlib replacement remains separately necessary.
