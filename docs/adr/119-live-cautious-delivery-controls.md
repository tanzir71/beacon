# ADR-119: Live Cautious-delivery Controls

Date: 2026-12-03. Status: implemented with focused smoke checks. Squares and full
B8/native/field/release acceptance remain open.

The existing delivery policy already refuses direct contact dialing when
cautious/mailbox-only is selected. Safety now exposes that real setting through
the private operator/Origin/fresh-CSRF mutation boundary. It accepts exactly one
boolean `enabled` field; missing/null, duplicate, aliased and unknown fields are
refused. Enabling saves cautious, mailbox-only and Beacon delivery together.
Disabling clears cautious/mailbox-only and retains Beacon delivery, permitting
direct Beacon connections without silently restoring Internet delivery. The
existing config validation still refuses incompatible delivery-mode changes.

Delivery-mode and cautious mutations share one in-process read/modify/save owner,
preserving other saved profile/settings fields. The existing validated config
watcher remains the sole apply owner: it updates the policy, refreshes Internet
work and restarts Links to close superseded direct transports. No new service,
listener, transport, key, dependency or network source is introduced.

`network paths` now reports the saved policy separately from the active policy,
connection counts and implemented capability. Invalid/unreadable config edits do
not erase the last active policy or invent a saved choice. Safety shows both
choices, pending application and connections still closing. An HTTP 204 means
saved, never verified transport shutdown. Without a permitted mailbox, messages
stay queued. Live transport guards remain authoritative before/after a reload.

The same flow is available as `beacon network paths --cautious on|off [--state
PATH]`. The flag cannot be combined with `--mode`; localized help explains the
saved/active distinction and what disabling changes. The CLI uses the existing
bounded local API/operator transport and never edits another installation or
discovers servers. A failed save cannot claim that the requested choice is active.

The Safety module remains lazy with scoped English/Banglish copy and the supplied
Beacon design. Identity backups are hidden before a policy mutation. Local status
polling briefly accelerates after an explicit choice, then returns to its normal
interval; background/hidden navigation stops it. Original initial Home and all
message/network/resource ceilings remain unchanged. The generated demo carries
the module/catalog while retaining its inert, operator-free behavior.

The actual-main/CLI smoke passed malformed/duplicate choice refusal, enable,
persisted coherent settings, unrelated profile preservation, active mailbox-only
policy with no direct connections, incompatible mode refusal, disable and active
Beacon-only transport restoration (0.856s). Existing path-policy/mode-saver smoke
ran in the same focused selection. The first fixture incorrectly tried to decode
a deliberately plain HTTP error as JSON; its assertion now reads the actual
authenticated response status without changing product behavior. Browser smoke
passed both saved/active choices, backup/hiding, typed wipe, verified receipt,
real main exit, preserved source/config, 390px layout and no outside requests.
Catalog parity and initial Home budget passed. No full gate, broad matrix, push,
Actions, product tag, release or publication ran.
