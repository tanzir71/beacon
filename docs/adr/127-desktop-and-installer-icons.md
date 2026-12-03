# ADR-127: Desktop And Installer Beam Icons

Date: 2026-12-03. Status: packaging implementation with focused artifact smoke.
Native installer/desktop/OS acceptance and the full handover remain unfinished.

The handover requires the same 120-unit Beam mark for favicon, tray and app icon.
The existing canonical `assets/favicon.svg` already contains its exact geometry,
Night canvas/primary and amber colors. The development-only app-icon generator
renders that SVG locally with the existing Playwright toolchain, then uses Pillow
to produce a seven-size Windows ICO (16/24/32/48/64/128/256), a high-DPI ICNS up to
1024px, a 256px PNG preview and an unchanged scalable SVG. It makes no network
request and redesigns no artwork. The tray's independent application-state badges
remain separate from the ordinary executable icon.

## Windows

A static neutral-language RC embeds icon group 1. LLVM windres produces icon-only
amd64/arm64 COFF resources with a normalized zero timestamp. They are checked in
as architecture-qualified `.syso` inputs, so plain Go builds, GUI/tray builds,
CLI builds and the existing GoReleaser builds include the same mark without CGO,
a C compiler, a generator download or a runtime asset file. Their sections contain
resources only, with no executable code. The generator verifies machine types.
Both objects are 25,646 bytes; no module, Go floor or checksum node changes.

Inno Setup selects the same ICO with SetupIconFile for Setup/Uninstall; existing
uninstall-display and shortcut paths inherit the executable's embedded icon. The
installer's file description now names Beacon without reducing it to site hosting.
The independent product identifiers, elevation, firewall/startup/trust and owned
data rules remain. See the [Windows ICON resource contract](https://learn.microsoft.com/en-us/windows/win32/menurc/icon-resource)
and [Inno Setup's SetupIconFile directive](https://jrsoftware.org/inno-setup/documentation/topic_setup_setupiconfile.htm).

## Linux and macOS

Linux DEB/RPM contents now include a standard non-terminal desktop entry and the
scalable hicolor app icon. Exec/TryExec select the existing `beacon` entry point;
there is no new launcher process, persistent service, default exposure or network
activity. The application name stays Beacon and the comment includes Banglish.

The macOS archive build writes its one executable into
`Beacon.app/Contents/MacOS/beacon`. A small standard-Go post-hook validates that
actual regular Mach-O executable and adds its versioned Info.plist and ICNS.
Bundle metadata identifies `dev.beacon.Beacon`, the exact executable/resource
names, numeric product version and full development/prerelease version. The app
is an LSUIElement agent for the existing browser interface; no artificial native
window or console is introduced. CLI commands remain available through the bundle
executable. Runtime/autostart/trust/session behavior is unchanged.

GoReleaser's existing free build hooks and archive support retain that nested
binary name, archive it once with executable mode and place the corresponding
Info.plist/icon beside it. The archive names and supported architectures remain.
This avoids a duplicate binary and requires no GoReleaser Pro feature. The post-hook
clears target GOOS/GOARCH for its own host-side Go tool. Linux package IDs now select
the separated Linux build; macOS metadata is staged separately per architecture.

## Focused evidence

Generated six source/resource outputs twice and compared all SHA-256 values:
byte-for-byte reproducibility passed. ICO/ICNS decoding, canonical SVG equality,
COFF machine types, zero timestamps and resource-only sections passed. The generated
artwork was inspected. It preserves the white beam and amber dot without text.

Built actual zero-CGO Windows GUI/tray amd64, CLI amd64 and GUI arm64 executables.
Windows LoadLibraryEx/LoadImageW loaded all three as resource data at all seven
sizes. Dimensions, opaque mark colors and handle cleanup passed. Every extracted
256px native preview exactly matches the original ICO pixels. No executable entry
point, tray window or installation was invoked for this check. The built CLI's
version command also returned the expected development version.

Cross-built the actual macOS arm64 executable, completed its bundle and verified
its unchanged SHA-256, correct plist/resource paths and identical ICNS bytes. The
pinned GoReleaser v2.20.3 binary was checksum-verified; its real configuration check
passed. Its single-target macOS arm64 build and host-side post-hook also passed
with isolated output paths and the expected 0.0.0-next snapshot metadata. The
binary artifact name retains the complete app-bundle path. This was a build,
not a release/package/publication command. Existing package/SBOM and independent
installation-identity smoke checks passed.

These checks do not establish an Inno Setup compile/install/uninstall, Windows
Explorer/shortcut/tray interaction, macOS Launch Services/Gatekeeper interaction,
Linux desktop/package installation, signing, or full B0/U1/B9 acceptance. Those
remain open. No full gate, broad matrix, Actions, push, product tag, release,
signing, trust/autostart/firewall change or publication occurred. Local main only.
