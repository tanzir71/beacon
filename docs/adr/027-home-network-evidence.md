# ADR-027: Home Network Cards From Fresh Authenticated Evidence

Status: accepted for B1 implementation, 2026-11-25. B1 and the full handover
remain incomplete.

The Home reference places On this network before the On this computer sidebar.
U1 supplied the latter; B1 now supplies the LAN group from the existing private
people API. No remote site, internet reach, ISP or saved-copy result is invented.
Local Sites continues to render independently when discovery fails.

## Evidence and lifetime

The people response distinguishes callback/identity availability from Links
discovery availability. Turning discovery off does not erase the installation's
public identity. The HTTP owner stamps observed_at from the server clock; it
does not accept a callback's cached observation clock.

A Home card requires a valid messaging key, nonempty authenticated peer ID,
reachable=true, LAN transport and last_seen less than sixty seconds old. Self,
legacy, disconnected, stale, malformed, non-LAN and excessively future-dated
entries cannot become reachable Home cards. Legacy observations instead get a
separate link to the unsigned People view and are never counted as reachable.

The age calculation uses the server's observed_at minus last_seen plus monotonic
browser time since request start. This conservatively includes the request's
full duration and avoids relying on the browser's wall clock. A separate timer
withdraws expired cards even while the next request is stalled. Request errors,
private-access refusal, invalid clocks and discovery-off responses immediately
withdraw cached reach claims and show an explicit state.

Home and People share one visible-area poller. Messages fetches only its chosen
conversation, inactive areas do not poll, and hidden documents stop polling.
Returning to Home rechecks age before fetching. Timestamp-only API changes do
not rebuild People rows. Home retains action focus across actual peer updates
and checks freshness again when Message is clicked. Names enter textContent,
never HTML; their visible text is not an identity-verification claim.

## Assets and proof

The existing checked-in asset generator now permits top-level variable-name
compaction while retaining named functions, translation tables and the existing
regression hooks. No production Node dependency is introduced. The complete
embedded dashboard remains 99,818 bytes under the unchanged 100 KB limit;
the local font, mark and license remain included.

The first full gate caught two warning-dismissal identifiers renamed by that
compaction. They are now explicitly reserved alongside the earlier regression
hooks. The original copy/dismissal assertions and the asset cap are unchanged.

Failing API/root/identity checks preceded implementation. Native dashboard race
tests and targeted runtime tests pass. The focused browser fixture covers the
sixty-second lease while a refresh stalls before its eight-second timeout,
explicit failures, discovery-off identity retention, hidden polling, focus, safe rendering and
conversation routing. Both languages/themes pass axe AA and no-overflow checks
at 320 and 1440 pixels; screenshots were also inspected.

An opt-in race-built application fixture starts two actual four-service runtimes
with temporary identities/databases/sites. Its browser follows Home -> Message
through the operator API, real authenticated Links, Events storage and delivery
ACK. The other node's API confirms the stored body and identities. Stopping its
Links owner withdraws the Home card without removing the local site. Short-lived
operator capabilities remain in an owned control file and browser memory; the
fixture removes the file and joins both runtimes and browser on completion.

Two initial live-browser expectations assumed later features: display-name
introductions and transport-specific delivery labels. The existing B1 contract
deliberately exposes the authenticated peer ID, and Events currently stores the
coarse beacon path. The fixture now asserts those exact existing facts; neither
production behavior nor an existing regression assertion was weakened. Signed
profiles and detailed path labels remain later milestone work.

This fixture introduces nodes with actual explicit LAN addresses to isolate the
UI/API/data flow. Automatic default UDP discovery was proved separately in
iteration 26. No Internet, NAT, physical phone, whole native gate, signing or
publication acceptance follows from either fixture.
