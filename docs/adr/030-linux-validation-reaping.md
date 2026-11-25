# ADR-030: Reaping Init For Linux Validation Containers

Status: accepted, 2026-11-25. This corrects the local Linux validation fixture;
it does not change application process control or close U1 acceptance.

## Decision

Run Linux validation containers with Docker `--init` or an equivalent reaping
init. Keep the shutdown test's requirement that the descendant PID disappears,
its fifteen-second deadline and the full gate's normal package concurrency.
Add an independent fixture test that creates a short-lived orphan outside
Beacon and requires the operating system to reap it. A fixture failure reports
the PID's `/proc` status and the init requirement rather than misidentifying
an exited process as a running application leak.

Docker documents that `--init` installs an init process responsible for reaping
zombies. This is a validation-environment requirement, not a reason to make the
desktop application a global subreaper or to relax process-lifetime assertions.
See [Docker's init option](https://docs.docker.com/reference/cli/docker/container/run/#specify-an-init-process).

## Failure and controlled comparison

The fresh full baseline at ad51ce4 failed `TestShutdownLeavesNoCommandChild`:
child PID 1947 still existed after fifteen seconds. No localization code had
been changed. The container's PID 1 was a synchronous Node gate wrapper, and
Docker reported `HostConfig.Init` unset. The old failure text incorrectly said
five seconds; only that diagnostic and its misleading restart comment change.

A separate `/proc` observer then followed the actual npm/sh/node descendants
while the unchanged test ran in that fixture. Node PID 87 became `Z (zombie)`
with `PPid: 1`; the test failed on that same PID after 15.82 seconds. Its shell
parent PID 86 was also an adopted zombie. The processes had exited but PID 1
had not reaped them. This establishes the cause of this failure, rather than
inferring it from a successful retry.

With identical application source, image, resource limits, internal network,
cache and Node wrapper, a new container created with `--init` passed the
unchanged shutdown test in 1.56 seconds. The image was
`beacon-integration-check:20261125`, digest
`sha256:1dddb7a74fa03da7c162e2b30e686921de36ebdce13e3957b42bed8b4e49dd62`,
using Go 1.27.4, four CPUs, 6 GiB memory and executable temporary storage.

The new `TestCommandFixtureReapsOrphans` first failed in the original fixture
in 3.04 seconds: its independent `sleep` child PID 83 was `Z (zombie)`, parent 1.
With `--init` the same fixture check passed in 0.10 seconds. It has no Beacon
server, npm dependency, port or application shutdown path, so it distinguishes
the environment's reaping responsibility from the application's termination
responsibility. Its three-second fixture deadline does not replace or alter
the existing fifteen-second application shutdown assertion.

Ten consecutive race-enabled repetitions of the fixture check and real
shutdown test then passed together in 5.348 seconds. Individual shutdown tests
took 0.33–0.84 seconds, and fixture checks took 0.10–0.13 seconds. The subsequent
full gate caught a missing context on the new shell helper; it now uses the
test's context without changing the command, assertions or deadlines.

The final full isolated Linux gate passed: lint reported zero issues, the
race-enabled server suite completed in 12.741 seconds, and version injection,
all three zero-CGO cross-builds, the optional tray build and shipped-file scan
completed successfully. Other unchanged package results used the normal cache.

## Limits

This evidence does not resolve the separately recorded native Windows
whole-suite timing failures. Normal native Linux init behavior and container
init behavior are separate from Windows job-object process control. A passing
container fixture does not claim all milestone invariants, a Windows whole
gate, or release acceptance. No Action, push, tag or publication is needed.
