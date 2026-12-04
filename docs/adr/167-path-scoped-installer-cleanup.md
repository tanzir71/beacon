# ADR-167: Scope Installer Process and Firewall Cleanup to Its Executables

Date: 2026-12-04. Status: process helper and installer integration implemented;
focused native ownership smoke passed. Scope: U1/B0/B9. This does not establish
administrative/all-user uninstall acceptance or complete native child joining.

## Problem and resulting behavior

The Windows uninstaller used `taskkill /IM beacon.exe /T /F` and the equivalent
CLI image-name command. Those selectors can stop another installation's running
processes. Microsoft's [taskkill contract](https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/taskkill)
defines `/IM` by image name; it does not bind the operation to this install's
directory. The installer also deleted every firewall rule named Beacon before
adding its own, and used that same broad deletion during uninstall.

The uninstaller now invokes its own installed `beacon-cli.exe _stop-installation`.
This fixed maintenance entry runs before language/configuration loading, accepts
no target arguments, creates no app identity/state and is absent from ordinary
user command help. It derives the installation directory from its own native
process image and permits only a local, absolute diagnostics executable path.
It excludes itself and matches only sibling `beacon.exe`/`beacon-cli.exe` images.

The helper enumerates Windows processes, uses
[QueryFullProcessImageName](https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-queryfullprocessimagenamew)
to inspect the actual executable path, and requests termination rights only for
a matched image. It rechecks the path on the same held handle used to terminate
and wait. A stale PID or a shared executable basename cannot widen that authority.
An inaccessible process is never stopped through a name-based fallback. Foreign
paths are compared lexically, without resolving them through filesystem/UNC I/O.
The existing product privilege boundary still applies; this does not acquire
new privileges or form a sandbox for hosted user code.

The operation has a five-second context and waits on each matched process's
actual handle. Errors remain errors; it does not infer process completion from
an empty job counter. Killing a Beacon root still relies on its existing owned
job handles for hosted descendants. ADR-166's broader descendant-join limitation
and native scheduling acceptance remain open.

Both installer firewall deletion commands now include the exact
`program="{app}\beacon.exe"` filter as well as the Beacon rule name. Read-only
native `netsh ... delete rule help` confirmed that filter is supported. No
firewall policy was changed in this work. Existing per-user data deletion,
autostart/trust cleanup and user Apps-folder preservation were not broadened.

## Focused verification

The real Windows component smoke copied its own test executable into two
temporary directories with the same Beacon image name. A helper running as
`beacon-cli.exe` stopped the same-directory process, observed its actual process
handle signaled, preserved the other directory's process and survived to report
success. It passed in 0.517s; all fixture processes were joined during cleanup.
No installed user process was used as a target.

The existing installer-ownership check retains its prior data-preservation
assertions and now rejects global image-name stopping or firewall deletion
without a program filter. It passed with the shipped-source literal check
(combined scripts package 1.159s), and locale key/argument parity passed (0.044s).
Generated demo output is current. No full gate, platform/browser matrix or
unchanged timing retry ran. Actual compiled installer review follows this code
checkpoint; installation/UAC/firewall mutations, signing and publication remain
separate held or unverified acceptance work.

Iteration 172 compiled the actual maintained Inno script with the clean-source
fd20de4 Windows binaries and ran the real packaged diagnostics maintenance entry
successfully. The unsigned setup is 25,891,607 bytes; compilation took 30.54s.
Its SPDX document binds the actual setup, both payload executables, README and
license (283 packages/five hashed inputs). The [current review evidence](../measurements/release-review-current-2026-12-04.json)
also verifies the eight binary revisions and all archive/package hashes. This
is compilation and local maintenance-entry evidence; the installer was not run,
and administrative/all-user installation and OS mutation acceptance remain open.
