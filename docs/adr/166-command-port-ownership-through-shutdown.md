# ADR-166: Retain Command Port Ownership Through Shutdown

Date: 2026-12-04. Status: reservation-order repair implemented and smoke checked.
Scope: U1/B0/B6. The broader Windows default-scheduling blocker remains open.

## Observable defect and repair

Manager.Close released its process-wide command-port claims before calling
Process.Close or joining monitor/notification workers. A different manager or
gateway could therefore claim a retiring command's persistent port while its
previous owner was still shutting down. This is a concrete ownership defect,
independent of whether a particular native run happened to hit that interval.

Claims now remain held through the existing close calls and worker joins and
are released afterward. No port preference, allocation range, startup policy,
process-stop timeout or native process-control API changed. Shutdown errors
remain reported; this ordering repair does not certify complete descendant
termination after an unsuccessful close.

A focused channel-barrier reproduction failed against the preceding code. The
final smoke observes allocator behavior: a competing owner cannot acquire the
one available port while process cleanup is blocked, but can acquire it after
shutdown returns. It passed in 0.042s. The existing real native
TestAssignedCommandPortPersistsAcrossBeaconRestart passed in 1.623s with its
original assertions/deadlines. No unchanged retry or full gate was used to
promote native acceptance. See the [public measurement](../measurements/windows-shutdown-ownership-2026-12-04.json).

## Child completion remains a distinct native issue

The existing Windows control closes a kill-on-close job and waits for its
launcher. Microsoft's [TerminateJobObject documentation](https://learn.microsoft.com/en-us/windows/win32/api/jobapi2/nf-jobapi2-terminatejobobject)
defines termination in terms of TerminateProcess for each associated member.
The [process-termination documentation](https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-terminateprocess)
explains that this request is asynchronous and a process handle can be waited
on to establish completion. These contracts do not make a launcher reap proof
of descendant completion.

A temporary, focused candidate retained the job handle, requested termination,
reaped the launcher and waited for its basic ActiveProcesses counter to become
zero. One real Windows helper/child check then returned WAIT_TIMEOUT (258) from
the child's process handle immediately after candidate Close returned. The
child was created only after its launcher was attached to the owned job; no
external application, Node installation or public endpoint was needed.

A diagnostic follow-up directly observed two job member IDs including the
reported child before termination, and zero afterward. Its additional queries
and output also allowed the child signal to complete before observation. That
passing diagnostic is not a fix for the earlier failure. The measurement
distinguishes the directly captured fields from those inferred from the candidate
code's successful branch. No whole-tree completion claim is made from either run.

The counter-only candidate was removed. No speculative native delay, weakened
assertion or enlarged timeout was retained. A future descendant-join repair must
establish actual completion of the owned processes, including membership changes,
within the existing stop bound. The reservation-order fix remains useful without
claiming it proves that larger contract. The full Windows scheduling criterion
and [existing blocker](../../BLOCKED-U1-native-package-parallel.md) remain open.
