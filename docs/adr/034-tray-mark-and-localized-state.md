# ADR-034: Tray Mark And Localized Application State

Status: accepted, 2026-11-26. Advances U1/B1 presentation; native field acceptance,
remaining diagnostics, installer branding and milestone publication stay open.

## Decision

Replace the earlier letter glyph with the specified 120-unit beam triangle and
amber circle. Preserve the exact path vertices, circle center/radius and Night
primary/amber token colors. A flat rounded Night canvas provides contrast on
light and dark system trays. No state recolors the brand mark. Warning uses an
outlined triangle, public sharing an outward arrow, and pause two bars in the
otherwise empty lower-right corner. The running state uses the mark alone.
Each icon is paired with localized state words; running is not a reach claim.

The small fixed geometry is rasterized with 8x8 coverage sampling at 32 px using
only the Go standard library. Windows receives one 32-bit DIB ICO with alpha and
a correct bottom-up AND mask. Other backends receive the pixel-identical PNG.
The existing dependency explicitly supports these formats:
[systray v1.2.2 format contract](https://github.com/getlantern/systray/blob/v1.2.2/systray_darwin.go).
There is no image service, runtime file, external font or new module dependency.
The tray artwork stays outside the dashboard's initial asset bundle.

A stopped application takes priority over its last sharing observation. It must
show the pause shape and words rather than continue to advertise public sharing.
The adapter updates icon and tooltip together at existing state transitions.
Pause/resume still stop/start the same application services; the labels now name
Beacon rather than implying that hosting is the whole application.

All menu labels, hints, resume/release labels and state tooltips come from 23
`tray.` entries in the shared English/Banglish catalogs. Folder wording covers
both an existing configured folder and the fallback that opens Beacon to add one.
The seven actions, conditional update visibility, operator-aware navigation,
autostart opt-in and doctor behavior are retained. Version interpolation keeps
the supplied version as data.

After successful first run, desktop output/tray presentation adopts the language
just saved by setup. An explicit command prefix remains authoritative. Writers
are copied at this boundary; existing output metadata and raw bytes are not
mutated. Existing installations keep their initial selected command language.

## Verification and boundaries

The first regressions failed on the old 16px letter artwork, incorrect mark
colors/locations and hosting-centered action labels. Independent ICO decoding
checks canonical points, the bundled SVG geometry, PNG equality, transparency
mask bits and distinct state shapes. State changes cannot alter the brand's
region. The initial arrow stroke crossed that protected pixel region; moving
the badge down corrected the artwork without relaxing the assertion.

Windows LoadImageW loads all four real generated ICOs at 16 and 32 px, and each
native handle is destroyed. This validates native decoding, not a desktop
interaction/keyboard or macOS/Linux field claim. The actual Go-produced images
were also visually inspected on light/dark backgrounds at small and enlarged
sizes. Optional preview export is owned by the test's explicit directory.

Tests cover both languages, release labels, all state words, paused-over-sharing
priority, the tray adapter's state selection and setup-language handoff with an
explicit override. The existing menu/action and ICO-header contracts retain
their purpose; expected labels now describe the one application. Catalog-key
checks also resolve the adapter's local text bindings. Native affected-package
race tests, a tray-tagged state/copy test and native tray-tagged lint pass. Exact
final full-gate results are recorded in iteration 35 of STATE.md.

This does not localize doctor report fields, stored status warnings or remaining
platform/runtime/discovery diagnostics. Human Banglish read-aloud and full
native timing acceptance remain open. Executable/installer app-icon wiring and
real desktop/OS integration acceptance remain separate release work. No installed
trust, autostart, firewall, published feature ID, Action, PR, push, tag or release
is changed.
