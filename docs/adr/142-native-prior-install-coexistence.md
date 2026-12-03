# ADR-142: Native Per-User Coexistence With The Earlier Server

Status: focused native Windows per-user coexistence proved. Administrative,
certificate-trust, broader OS/desktop and full milestone acceptance remain open.
Date: 2026-12-03
Scope: B0/U1/B9; continues ADR-141.

ADR-141 preserved a foreign-directory canary but did not run the prior product.
The new smoke installs the actual frozen earlier-server baseline and keeps its actual
installed server running while Beacon installs and uninstalls.

## Use the real prior product without changing its checkout

Archived `1c1e433f118d5dd4b0aa356ad3b69bc181e958f7` from Git into an owned temporary
source directory. Built that unmodified source's zero-CGO Windows amd64 CLI and
GUI/tray executables with `-mod=readonly`, then compiled its original Inno Setup
definition. No earlier checkout, module file, installer definition or history was
edited. Beacon uses the current actual binaries/installer from ADR-141. Both are
unsigned local development artifacts; no release, signing or publication runs.

`scripts/smoke/testdata/windows-coexist.ps1` accepts the two actual installer paths. It
checks their product metadata and refuses any pre-existing files, process,
startup task, shortcut group or installation registration for either product.
It creates disposable per-user installations under separate temporary paths
containing spaces. All native process launches are hidden.

Both installed CLIs run actual servers using their normal default state paths.
Their owned real configuration files select loopback/random HTTP ports and turn
off discovery. The initial fixture mistakenly used `--listen`, which deliberately
suppresses default state persistence in the frozen legacy command. It now chooses
the random port in the configuration and uses neither `--listen` nor `--state`.
Both default state files exist, record distinct ports, and their own health CLIs
reach the correct live server.

## Preserve the original live owner

Before installing Beacon, the smoke captures the earlier server's process ID,
uninstall registration, startup task XML and SHA-256 of all installed files and
shortcuts, its actual loaded config, an existing local-data marker and its user
site file. Both actual startup tasks coexist after Beacon installs.

After silently uninstalling Beacon, the original earlier-server process is still
running and its default-state health command still returns `ok`. Its process ID,
task XML, registration and every captured file hash remain unchanged. Its firewall
query is also unchanged. Beacon's own process, installed files, task, registration
and default owned data retire independently.

The smoke then explicitly tears down its disposable earlier-server installation and
joins all cleanup. User site cleanup removes only the script-created file and
empty directories. Recursive deletion is confined to the verified absolute
temporary boundary and owned invocation prefix. Success is printed only after
cleanup, so a teardown error cannot leave a misleading passing transcript.

## Evidence and remaining scope

The final native flow passed in 10.983s, including joined cleanup and the explicit
default-state/port separation check. Separate post-run reads found no remaining
process for either product, task, install registration, shortcut group, default data
directory or script-created user Apps folder. `git diff --check` passed. Only this
focused coexistence smoke ran; no broad gate or OS/browser matrix ran.

This proves actual per-user installation coexistence, beyond a renamed binary or
foreign file canary. It does not qualify administrative/all-user installation,
firewall creation/private-LAN access, a previously installed OS trust certificate,
GUI/tray interaction, other platforms or signed distribution. Those and the
remaining handover requirements stay open. No Actions, push, tag, release,
signing, trust installation, publication or remote configuration change occurred.
