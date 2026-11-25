# ADR-045: Live Message Delivery Path Controls

Status: accepted, 2026-11-26. Advances U1 CLI/Network integration; the full command
ladder, internet delivery and milestone acceptance remain incomplete.

## Decision

Implement `beacon network paths [--mode automatic|internet|beacon]` and the
Network card against the actual running application. Share family selection in
internal/app/delivery, including fail-closed invalid/cautious combinations. LAN
sending and path reporting consume the same policy; configuration remains the
existing validated schema. Capability, allowed policy, running transport and
confirmed message arrival are different facts.

GET/HEAD /_beacon/api/network/paths returns no-store machine facts: active policy,
optional validated saved mode, LAN and internet supported/allowed/running/count
fields. Missing owners return 503; an available empty LAN is not an outage. No
reach or delivery is inferred from service state, selected mode or a socket.
Internet capability/running remain false because that backend is unfinished.
Internet-only blocks LAN and keeps messages queued. Cautious mode requires
Beacon/mailbox-only and blocks direct connections.

POST accepts one bounded known-field mode object behind exact Origin, current
CSRF and loopback operator authorization. Saving returns 204, not an application
or delivery acknowledgment. The existing watcher applies valid delivery policy
and restarts Links before attempting Sites reconfiguration; stopped/failed Sites
cannot indefinitely block a message-policy change. Other config fields retain
their prior reload behavior. Rejected cautious changes leave saved bytes intact.

Keep saved and active evidence separate. A newer CLI change can supersede a
browser request between polls. The saved-mode field allows the view to retire
that pending request instead of waiting forever or claiming it applied. Invalid
or unreadable config does not erase the last active policy. Configuration/UI
publication can rotate CSRF, so the form reads the current token before saving.

The card loads its script/catalog only after entering Network. It retains draft
choice and keyboard focus through polling/language changes, disables conflicts
and non-operator controls, follows both themes, and hides prior live facts on a
real outage. Owned copy lives in paths. (outside the initial catalog); core
fallback headings and CLI help also remain localized. No new dependencies,
cryptography, retry, public host, dial, connection or size limit is introduced.
The demo copies the new lazy assets while keeping its explicit sample label.

## Evidence

- A fresh full isolated baseline passed at 4a58b2e. The new unavailable-owner
  regression failed first with 404 instead of 503. Policy/API/CLI tests cover
  invalid/cautious modes, unchanged machine fields, HEAD/no-store, JSON bounds,
  unknown/trailing data, operator/CSRF refusal, and nonmutation on rejection.
- The real serve/config-watcher test shows automatic -> internet -> beacon ->
  automatic affecting actual LAN readiness. A separate real Runtime test stops
  Sites and still applies policy/stops LAN while Events/UI answer normally.
  Overall StartupReady is intentionally false with Sites stopped; path evidence
  does not redefine application readiness.
- Browser validation initially timed out when a CLI request superseded a pending
  browser change between polls. Saved-mode evidence fixes that race without
  increasing the test deadline. The actual serve/built-CLI fixture passed both
  languages/themes at 320px, axe AA, focus/draft retention, mode save/reload,
  LAN block/restart, encrypted queued message, cautious rejection, capability
  scoping, lazy loading and an actual server shutdown. The prior complete shell
  browser also passed with its Network outage assertion updated to current
  implemented behavior; other assertions and bounds remain intact.
- Final affected native races passed: command 13.400s, app 5.543s, delivery
  1.086s, UI 2.303s, dashboard 3.149s, config 1.808s, i18n 3.939s, scripts 2.378s
  and demo 1.433s; full native lint zero issues. Existing native whole-suite
  timing acceptance remains open.
- Complete isolated Linux gate exited 0: lint zero issues; all races (command
  11.147s, app 3.245s, events 20.686s, links 63.590s, server 10.562s, dashboard
  1.896s), version injection, three zero-CGO builds, optional tray and shipped
  scan. Validated source tree: 5d3f8e79cd6eb46cdd0dfc5bad99c77a3991e4ce.
  Only evidence text changed afterward; STATE records terminal fixture cleanup.

Internet multipath, mailboxes, relay lists, inferred reach, contact sites/files,
address-book/invite/bundle flows, the native whole-suite timing blocker, human
read-aloud and field/release proofs remain open. No PR, Actions, push, tag,
release, publication, remote configuration or installed OS setting change.
