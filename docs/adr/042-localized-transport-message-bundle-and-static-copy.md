# ADR-042: Localized Transport, Message, Bundle and Static Copy

Status: accepted, 2026-11-26. Advances U1/B1 presentation; whole-app, native
acceptance, milestone, distribution and field requirements remain open.

## Decision

Retain structured diagnostics in owned LAN transport/discovery, messages/relay,
bundle validation/publication, SQLite browsing and static path resolution. Move
128 distinct existing error formats into scoped catalogs without changing their
default English text, printf argument order, wrapped causes or sentinel identity.
Preserve error groups with i18n.Join. No upstream SDK source changes.

Add 142 matching keys: transport 27, message 37, bundle 49, storage 11 and static
18, giving 1163 per locale. These namespaces remain outside the initial dashboard
catalog. Human HTTP failures use the request language. Relay protocol strings
retain explicit English defaults, including NIP-11 naming and NIP-01 rejection
prefixes/reasons. Signed content, transport IDs, state labels and wire data do not
depend on the selected UI language.

Generated static directory/not-found pages use the request language, language/
Vary headers, viewport, wrapping and system color schemes. Escape owned text and
file data at the HTML boundary. Escape the URL-escaped filename again for its
HTML attribute: a literal ampersand followed by an entity-like name must not be
interpreted by the browser. Ordinary file content, ETags, root/symlink containment,
directory-listing opt-in, sort order, status and empty HEAD behavior stay intact.

Keep every cryptographic construction, signature/envelope/domain check, archive
bound/path/collision check, private-directory/ACL rule, cache publication policy,
message-store/query/row limit, delivery/ACK/retry behavior, relay origin/loopback
boundary and dial policy unchanged. This work changes diagnostic construction
and presentation, not their security or acceptance decisions.

## Evidence

- Real invalid-message, rejected signed-bundle cache, SQLite failure and generated
  static-page regressions failed first on English output. They now select owned
  copy without repairing a rejected cache, creating a missing database or SQLite
  sidecars, or changing site bytes.
- Transport oversized-payload rejection preserves ErrTooLarge and performs no
  dial. SQLite missing-file rejection preserves os.ErrNotExist and literal
  percent/braces/Bengali-script path data. The real UI database API preserves its
  422 response and foreign driver detail across alternating languages.
- A Banglish local relay HTTP refusal retains 403. An actual NIP-11 response
  requested with Banglish still identifies the relay using its existing protocol
  name. Protocol filter errors retain their existing English rejection string.
- A parsed listing-link round trip failed first because raw&copy.txt became
  raw©.txt and returned 404. The escaped attribute now opens the original file.
- The actual-renderer browser fixture also covers static directory/not-found
  pages, alongside command-app pages, in both languages/themes at 320px. Static
  Go tests retain status, HEAD, language-header and source-file assertions.
- The browser initially failed axe AA on dark directory-link contrast. Links
  now inherit the readable foreground while retaining their underline. Both
  languages/themes, 320px layout and axe on all stable generated pages passed;
  starting pages retain their real refresh. Inspected directory screenshots
  remain in the owned temporary validation artifacts.
- Native full lint passed with 0 issues. Affected races passed: command 12.387s,
  app 6.596s, links 67.667s, events 23.580s, bundle 8.790s, SQLite 1.577s,
  static 1.565s, UI 3.203s, dashboard 3.342s, i18n 3.287s, scripts 2.620s,
  demo 1.699s. These scoped results do not close native whole-suite acceptance.
- Source-binding and printf parity guards cover all new owned/tagged producers;
  maintained upstream SDK trees remain outside the owned-copy rewrite.
- Final isolated Linux whole gate exited 0: lint 0 issues; complete races
  (command 10.648s, app 4.198s, bundle 8.639s, events 21.157s, i18n 1.799s,
  links 63.296s, server 11.997s, SQLite 1.095s, static 1.088s, dashboard
  2.215s, scripts 1.951s), version injection, three zero-CGO builds, optional
  tray and shipped scan. Validated tree:
  `ee20375692212b180573c83e00e6f3b5452132c7`.

## Limits

The existing native
acceptance blocker and remaining access-control/platform/watcher/port/update copy,
human read-aloud and broader handover requirements remain open. No dependency,
privilege, remote configuration, Actions, PR, push, tag, release or publication.
