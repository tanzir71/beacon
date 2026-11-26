# ADR-067: OS Activity and Battery Keepalive Owner

Date: 2026-11-26. Status: read-only OS monitor and Events ownership implemented;
native Linux desktop/macOS and physical power-transition qualification remain open.

## Policy and Lifecycle

The application supplies one activity monitor to its Events-owned Internet
runtime. Constructors allocate configuration only: no OS query, clock read,
worker, timer or helper process. On a supported Internet backend, the current
Events Run owns and joins one sampler for every source connection. An unsupported
backend starts no sampler. There is no fifth application service.

KeepaliveAllowed reads a cached observation only. Both power and activity must be
known, and the reading must be no older than ten seconds. Pause when idle on
battery; allow recent activity on battery and idle/active operation on AC power.
Unknown state, query failure, cancellation, restart, clock rollback and stale
readings cannot retain a previous allowance. Expiry checks use both elapsed and
wall-clock time so suspend or clock changes cannot preserve old positive facts.
Record the observation's start, not its completion, as its freshness timestamp.

The single sampler waits five seconds between probes. Each whole observation
has a one-second context bound, including its native helper queries. Windows and
macOS use five minutes without input as idle; Linux uses the OS's aggregate idle
hint and its configured session behavior. These choices live in the existing
value-copy Internet policy struct and appear with its existing live limit facts.
Do not reinterpret activity as path permission or a reason to dial a source.

Native query errors publish unknown state and keep messaging available. An
unexpected monitor Run failure/panic or healthy-context early return retires
its Events invocation through the existing supervisor boundary. Events cancels
and joins monitor work and source clients before closing its store. Conflicting
monitor and callback providers are refused. The original callback remains for
controlled embedding/tests; the real application installs the native monitor.

## Native Read-Only Providers

Windows calls GetSystemPowerStatus, GetLastInputInfo and GetTickCount through
system DLLs at sampling time. Share lazy process-lifetime bindings; constructing
them does not load a DLL, and repeated samples cannot accumulate loader references.
Validate the fixed 12-byte/eight-byte structures.
ACLineStatus 0/1 supplies battery/AC facts; unknown status stays unknown. Last
input is specific to the calling session. Unsigned DWORD subtraction handles
the 49-day tick wrap; future/ambiguous half-range input timestamps fail closed.
No key events, names, input hooks, power changes or OS registrations are retained.
See Microsoft's [power-status ABI](https://learn.microsoft.com/en-us/windows/win32/api/winbase/ns-winbase-system_power_status)
and [last-input contract](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-getlastinputinfo).

Linux uses /usr/bin/busctl with an explicit local Unix system-bus address and
read-only Properties.Get calls for UPower.OnBattery and login1.Manager.IdleHint.
Calls disable service activation and interactive authorization; do not launch or
configure UPower/logind. A minimal environment prevents DBUS_* redirection and
locale changes. Missing utility/services, refused queries or malformed variants
remain unknown. See [busctl call flags](https://www.freedesktop.org/software/systemd/man/latest/busctl.html),
[UPower.OnBattery](https://upower.freedesktop.org/docs/UPower/), and
[login1 idle facts](https://www.freedesktop.org/software/systemd/man/latest/org.freedesktop.login1.html).

macOS uses fixed /usr/bin/pmset -g batt and /usr/sbin/ioreg queries for native
power-source type and IOHIDSystem idle time. Accept only recognized AC/battery/UPS
source text and one canonical decimal nanosecond value. Reject missing, duplicate,
malformed and overflowing observations. No setting-changing pmset command is
reachable. Apple's [pmset implementation](https://github.com/apple-oss-distributions/PowerManagement/blob/main/pmset/pmset.m)
queries IOPowerSources; its [ioreg implementation](https://github.com/apple-oss-distributions/IOKitTools/blob/main/ioreg.tproj/ioreg.c)
supplies registry output. This provider does not enable the still-unsupported
macOS Internet trust/DNS backend or establish live macOS acceptance.

Unix helpers use fixed absolute executables/arguments, no shell or PATH lookup,
and one owned process group. Output is capped at 65,536 bytes and discarded on
failure. A 100 ms pipe-join allowance prevents inherited descriptors from blocking
cleanup. Deadline/cancellation/failure kills the owned group, waits the direct
child and closes its pipes; the process test also observes descendant retirement.
No native helper query is a WAN dial or approval mutation.

## Evidence and Limits

Failing tests first identified the missing monitor/state/parser APIs and missing
Events activity ownership. Tests cover constructor inactivity, cancellation and
joining, overlapping Run refusal, restart, failed-query invalidation, stale/future
samples, all AC/battery/activity combinations and bounded parser inputs.

Native Windows tests checked the actual ABI, tick wrap/future handling and real
power/input calls. The recorded host sample was PowerKnown=true, OnBattery=false,
ActivityKnown=true, Idle=false. It is a point observation, not a battery-unplug or
sleep/resume field test. Scoped monitor/native tests passed in 1.069s; owned Events
monitor start/stop/failure checks passed in 1.503s. Missing native facts never
authorize keepalive work.

The isolated Linux process tests passed in 2.220s, including poisoned bus
environment, oversized output, deadlines, inherited pipe cleanup and actual
descendant PID retirement. The controlled managed-WSS test passed natively in
32.765s: it uses actual Events stores, signed approvals, guarded TLS sockets and
the original 25-30 second jitter/31-second observation bounds. The active source
sends exactly one ping, the paused source sends none, both stay connected, and
Events joins each activity owner and socket. These controlled activity providers
verify wiring; they do not simulate or claim physical OS power changes.

Native parser fuzzing passed 545,598 cases in ten seconds with two workers. The
first complete gate stopped at five lint findings; explicit error-result checks,
checked numeric conversion and a justified test-only PID-path annotation repaired
them before the next complete run. No failed gate was rerun unchanged to obtain
green. Original socket, traffic, store, queue, frame, operation, jitter and
readiness limits are retained.

Review after the first green complete run found per-sample lazy DLL construction.
The final Windows provider instead reuses one bounded set of system bindings.
Actual native Windows ABI/input/power checks passed again in 1.075s and scoped
Windows lint reported zero issues. The complete gate was rerun for that source
change; the previous green run was not used as proof for unvalidated final source.

The final complete isolated Linux gate passed at source tree
b7f0160aa1b1fecb080887ec922792a28f0c2ad0: format, zero lint issues, default race
packages (command 23.375s, i18n 2.765s, server 16.130s, dashboard 2.853s; unchanged
successful packages cached), version injection, Windows/Linux/macOS zero-CGO
builds, tray and shipped scan. The earlier complete run independently passed
Events 79.772s, Links 89.748s, book 12.303s, transport 245.639s and activity 2.243s.
Only STATE and this evidence document changed after the final source snapshot.
Whole gates ran sequentially with unchanged default package concurrency and
four-CPU/six-GiB fixtures. All five exact owned containers reached terminal
results (four exit 0, one lint failure exit 1; no OOM) and were removed with both
generations of their sole internal network. Retained logs/archives/caches use
beacon-power68-*. No test or operation deadline was weakened to obtain green.

The Linux validation image lacks busctl/UPower/logind; native positive desktop
readings and hardware transitions need their actual hosts. macOS positive native
readings also remain unverified. Other platforms return unknown. S7 retention/
default approval, sustained backlog/fairness and wire measurements, macOS offline
trust/DNS, native whole-suite timing acceptance and full B2/I6/I7 stay open.
No dependency, SDK source, cryptographic construction, endpoint default,
publication, remote configuration, Actions, PR, push, tag or release changes.
