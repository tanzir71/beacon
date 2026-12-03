# ADR-141: Native Windows Per-User Installer Lifecycle

Status: native compile and per-user lifecycle smoke checked. Administrative
firewall, actual legacy-product coexistence and broader OS acceptance remain open.
Date: 2026-12-03
Scope: B0/U1/B9; continues ADR-127's artifact-only icon/packaging evidence.

## Keep firewall cleanup with its installation owner

The installer adds/removes its inbound private-profile rule only in administrative
install mode. Its uninstaller previously ran the firewall deletion unconditionally,
including after `/CURRENTUSER`, where that installation never owned a rule.
The uninstall entry now uses the same `IsAdminInstallMode` check. Administrative
cleanup remains configured; a per-user uninstall does not attempt to alter a rule
it did not create. No firewall rule, exposure default, signing or trust exception
is introduced.

Beacon's installer AppId remains `{49BAE7EA-599A-4F46-A24B-7905900A85E9}`. The
actual reused Dropserve baseline at `1c1e433` used
`{BC7032D9-0DC2-4CA8-B936-B0BF5E271450}`; the identifiers are distinct. No prior
checkout, installation or history was changed.

## Exercise the actual compiled product

Built current zero-CGO amd64 GUI/tray and CLI executables and compiled the actual
checked-in Inno Setup definition into an unsigned local development installer.
No release, signing, product tag or publication command ran.

The existing M10 script now chooses a temporary install path containing spaces
and quotes its native installer/server arguments accordingly. Preflight refuses
existing Beacon data directories, processes, install registrations, shortcuts or
Scheduled Task, so the smoke cannot adopt an unrelated Beacon installation.
Known-folder data targets are resolved and checked before use.

The native `/CURRENTUSER` flow installs both actual binaries, launches the installed
CLI server on loopback and observes its real health command. It creates the real
per-user startup task, then silently uninstalls. That stops the actual server,
removes installed files and the Beacon task, and removes the script-created
Beacon-owned local/roaming data. It preserves the user Apps marker and the hash
of a separate foreign Dropserve directory canary. In per-user mode the existing
firewall query must be byte-identical before/after; administrative mode retains
its separate exact-rule/removal checks.

Cleanup removes only its own marker and empty user Apps directories. It does not
prompt to recurse into newly added user files. Recursive temporary cleanup checks
both the absolute temporary boundary and this invocation's directory prefix.

The final native flow passed in 6.576s. The existing fixed uninstaller ownership
check passed in 0.024s. A separate post-run read found no remaining Beacon process,
HKCU/HKLM installation registration, Scheduled Task, shortcut group, owned default
data directory or script-created user Apps container. `git diff --check` passed.
The installer build remains a local unsigned development artifact, outside Git.

## Preserve the limits of this evidence

Uninstall still removes the two Beacon-owned default data directories by design;
this change does not redefine that behavior. Custom state/site directories and
the default user Apps folder remain outside those uninstall-delete entries.

The Dropserve canary is a foreign-files fixture, not a running legacy product
installation. The separate AppIds and native canary result do not establish all
coexistence, startup, certificate or administrative firewall behavior. This
session is not elevated, so administrative installation was not invoked. Actual
legacy-product coexistence, administrative/private-LAN access, Explorer/tray
interaction, macOS/Linux native lifecycle, signing and full B0/U1/B9 requirements
remain open. No broad gate/matrix ran, and no Actions, push, tag, release, signing,
publication or remote configuration change occurred.
