# ADR-031: Shared Interface Copy And Deferred Feature Scripts

Status: accepted, 2026-11-25. This advances interface localization; full B1
acceptance and publication remain open.

## Decision

Keep English and Banglish copy in `internal/i18n/en.json` and `bn.json` with
323 matching keys and numbered arguments. The dashboard and network-help source
templates contain bindings, not English fallback literals. Go renders complete
pages in the selected language before JavaScript, including accessible names.
An explicit supported `lang` query wins over weighted `Accept-Language` values.
Without JavaScript, links still select either language.

The shell consumes one compact active catalog in a non-executable JSON script
element. `json.Marshal` escapes HTML delimiters before its trusted JSON is
inserted; user titles use normal template escaping. The existing CSP remains
unchanged. Language changes load the other bundled table from the same origin,
validate key parity, remember the choice and update the URL for server-rendered
reloads. A failed catalog load retains the working language. Operator API
requests carry that language while retaining the existing capability, CSRF,
origin and redirect protections. No translation or font service is contacted.
Current status notices refresh independently when the language changes, so a
slow status owner does not block the language controls.

Chat loads after entering Messages. Its conversation controls stay disabled
until the actual chat handler is installed. Hosting controls load after entering
Sites; Home does not fetch their script or hidden command logs. Both scripts
keep using the shell's API boundary. They are classic scripts sharing explicit
shell bindings, so compaction mangles only function-local names. Static demo
generation uses the same Go page renderer, scripts, catalogs and fonts.

Keep the existing 100,000-byte aggregate core-asset test unchanged. A separate
test measures the fully rendered page, including the inline active catalog,
core script, CSS, mark and both fonts for each locale. Deferred feature scripts
are outside that initial load, and browser tests prove they are not requested
on Home. Splitting code does not excuse a larger first-load response.

## Regression coverage and boundaries

The first new HTTP tests failed on English-only fallback pages and mutation
errors. Catalog tests check key/argument parity, supported language selection,
immutability and interpolation without interpreting argument contents. Template
and CSS checks reject literal interface copy; source script keys must exist.
Prior interaction/copy tests now resolve keys actually referenced by shipped
scripts and inspect rendered pages rather than expecting English inside JS.
The permanent public-warning and persistent address-notice assertions retain
their meaning with the new localized-page representation. Sites containment is
checked on the rendered DOM, since Go templates discard HTML comments.

Browser fixtures obtain production-rendered pages from the development-only
`scripts/uifixture` command. Existing control, registration, privacy, message,
Home lifecycle and static-demo assertions remain. New checks cover lazy requests,
Banglish hosting controls and public confirmation, the local code font, and a
real JavaScript-disabled Banglish page. The real two-node browser proof continues
through authenticated LAN delivery and the receiving encrypted event store.

Screenshot inspection found cached sharing rows retaining their old language
after a hidden-panel toggle and a CSS-injected English hidden label. Opening
sharing now refreshes its facts/copy, the suffix comes from the catalog, and
regressions assert Banglish address/copy labels and reject CSS word literals.
Initial aggregate size failure was corrected by actual deferred loading, keeping
the original threshold. Early compile/lint/test-helper errors were repaired,
not accepted by weakening assertions or increasing deadlines.

This does not localize first-run or CLI workflows, all backend-supplied runtime
and discovery diagnostics, or future unimplemented screens. User names, messages,
site content and diagnostic output remain data rather than translated copy.
Banglish read-aloud approval remains human work. No milestone is closed and no
shipped feature ID, release metadata, Action, PR, push or publication changes.
Exact final checks and sizes are recorded with iteration 31 in STATE.md.

## Bundled code font

JetBrains Mono regular is subset from the project's pinned source commit
`19371302b95d218af43299bce79ddbddd0bc364d`:
[font source](https://github.com/JetBrains/JetBrainsMono/blob/19371302b95d218af43299bce79ddbddd0bc364d/fonts/ttf/JetBrainsMono-Regular.ttf),
[OFL license](https://github.com/JetBrains/JetBrainsMono/blob/19371302b95d218af43299bce79ddbddd0bc364d/OFL.txt).
The [project documents OFL-1.1](https://github.com/JetBrains/JetBrainsMono#license).
The full license is bundled beside the WOFF2 and served locally. Anek Latin and
its existing license remain bundled.

Reproduction with fontTools 4.63.0:

```text
python -m fontTools.subset JetBrainsMono-Regular.ttf --output-file=jetbrains-mono.woff2 --flavor=woff2 --unicodes=U+0020-007E,U+00A0,U+00B7,U+2190-2193 --layout-features= --no-hinting
```

The 4,656-byte subset covers ASCII codes/keys/addresses, non-breaking space,
middle dot and arrow keys. Other glyphs retain the CSS fallback. Removed layout
features prevent code ligatures. SHA-256 values:

| Input/output | SHA-256 |
|---|---|
| Original TTF | `e6fd0d7e91550b3ed2b735d4312474362c4716edc4fc0577a0f61ed782d5aed1` |
| Subset WOFF2 | `235c8b325407c0c4d2ae0a325bd89e904849a38550adbe00860bb11526f84c80` |
| Bundled OFL | `a76abf002c49097d146e86740a3105a5d00450b1592e820a1109a8c5680cd697` |

No application module or runtime tool dependency was added.
